// Package storage wraps gocloud.dev/blob to provide a uniform content-addressed
// blob store backed by local fileblob, S3-compatible s3blob (RustFS/MinIO/R2),
// or in-memory memblob for unit tests.
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"gocloud.dev/blob"
	"gocloud.dev/blob/fileblob"
	"gocloud.dev/blob/memblob"
	"gocloud.dev/blob/s3blob"
	"gocloud.dev/gcerrors"

	"github.com/mudssky/feedloom/internal/config"
)

// ErrNotFound is returned when an object key does not exist in the bucket.
var ErrNotFound = errors.New("blob not found")

// Store manages binary media blobs under a unified gocloud.dev/blob bucket.
type Store struct {
	bucket *blob.Bucket
}

// Open initializes a Store according to StorageConfig.
func Open(ctx context.Context, cfg config.StorageConfig) (*Store, error) {
	switch cfg.Driver {
	case "memory":
		return &Store{bucket: memblob.OpenBucket(nil)}, nil
	case "file":
		dir, err := filepath.Abs(cfg.LocalDir)
		if err != nil {
			return nil, fmt.Errorf("resolve local storage dir: %w", err)
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create local storage dir: %w", err)
		}
		// Skip sidecar .attrs files; FeedLoom persists MIME and dimensions in PostgreSQL media_blobs.
		b, err := fileblob.OpenBucket(dir, &fileblob.Options{Metadata: fileblob.MetadataDontWrite})
		if err != nil {
			return nil, fmt.Errorf("open fileblob bucket: %w", err)
		}
		return &Store{bucket: b}, nil
	case "s3":
		return openS3(ctx, cfg)
	default:
		return nil, fmt.Errorf("unsupported storage driver: %q", cfg.Driver)
	}
}

func openS3(ctx context.Context, cfg config.StorageConfig) (*Store, error) {
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.S3Region),
	}
	if cfg.S3AccessKeyID != "" || cfg.S3SecretKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.S3AccessKeyID, cfg.S3SecretKey, ""),
		))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if strings.TrimSpace(cfg.S3Endpoint) != "" {
			endpoint := strings.TrimSpace(cfg.S3Endpoint)
			o.BaseEndpoint = &endpoint
		}
		o.UsePathStyle = cfg.S3UsePathStyle
	})

	b, err := s3blob.OpenBucketV2(ctx, client, cfg.S3Bucket, nil)
	if err != nil {
		return nil, fmt.Errorf("open s3blob bucket: %w", err)
	}
	if prefix := strings.Trim(cfg.S3KeyPrefix, "/"); prefix != "" {
		b = blob.PrefixedBucket(b, prefix+"/")
	}
	return &Store{bucket: b}, nil
}

// NewMemory creates an in-memory Store for unit tests.
func NewMemory() *Store {
	return &Store{bucket: memblob.OpenBucket(nil)}
}

// Close releases underlying bucket resources.
func (s *Store) Close() error {
	if s == nil || s.bucket == nil {
		return nil
	}
	return s.bucket.Close()
}

// ContentKey builds a deterministic content-addressed object key from a hex SHA-256 digest.
func ContentKey(sha256Hex string) string {
	clean := strings.ToLower(strings.TrimSpace(sha256Hex))
	if len(clean) < 4 {
		return "blobs/" + clean
	}
	return fmt.Sprintf("blobs/%s/%s/%s", clean[:2], clean[2:4], clean)
}

// PutContent hashes data, deduplicates by SHA-256 object key, and stores the blob if absent.
func (s *Store) PutContent(ctx context.Context, data []byte, contentType string) (shaHex, objectKey string, err error) {
	sum := sha256.Sum256(data)
	shaHex = hex.EncodeToString(sum[:])
	objectKey = ContentKey(shaHex)

	exists, err := s.bucket.Exists(ctx, objectKey)
	if err != nil {
		return "", "", fmt.Errorf("check blob exists: %w", err)
	}
	if exists {
		return shaHex, objectKey, nil
	}

	if err := s.bucket.WriteAll(ctx, objectKey, data, &blob.WriterOptions{ContentType: contentType}); err != nil {
		return "", "", fmt.Errorf("write blob: %w", err)
	}
	return shaHex, objectKey, nil
}

// OpenReader opens a streaming reader for an object key.
func (s *Store) OpenReader(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	r, err := s.bucket.NewReader(ctx, objectKey, nil)
	if err != nil {
		if gcerrors.Code(err) == gcerrors.NotFound {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open blob reader: %w", err)
	}
	return r, nil
}
