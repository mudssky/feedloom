// Package media handles image validation, dimension decoding, content-addressed
// blob persistence via gocloud.dev/blob, and SSRF-guarded external image caching.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // register GIF decoder for image.DecodeConfig
	_ "image/jpeg" // register JPEG decoder for image.DecodeConfig
	_ "image/png"  // register PNG decoder for image.DecodeConfig
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	jl "github.com/mudssky/jobloom/go"
	_ "golang.org/x/image/webp" // register WebP decoder for image.DecodeConfig

	"github.com/mudssky/feedloom/internal/storage"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

const (
	defaultMaxBytes     = 20 << 20
	defaultFetchTimeout = 20 * time.Second
)

var (
	// ErrMediaTooLarge indicates an uploaded or fetched image exceeds max_media_bytes.
	ErrMediaTooLarge = errors.New("media payload exceeds size limit")
	// ErrUnsupportedMediaType indicates a non-image or unsupported MIME payload.
	ErrUnsupportedMediaType = errors.New("unsupported media content type")
	// ErrDisallowedURL indicates an SSRF-blocked or non-HTTP(S) URL.
	ErrDisallowedURL = errors.New("disallowed outbound media url")
)

var allowedImageMIME = map[string]struct{}{
	"image/jpeg": {},
	"image/png":  {},
	"image/gif":  {},
	"image/webp": {},
}

// FetchJobPayload is the JobLoom payload for media.fetch tasks.
type FetchJobPayload struct {
	EntryID      uuid.UUID `json:"entry_id"`
	EntryImageID uuid.UUID `json:"entry_image_id"`
	OriginURL    string    `json:"origin_url"`
	Referer      string    `json:"referer,omitempty"`
	IsCover      bool      `json:"is_cover"`
}

// Service validates, deduplicates, stores, and fetches cached media blobs.
type Service struct {
	store            *store.Store
	blobs            *storage.Store
	logger           *slog.Logger
	maxBytes         int64
	allowPrivateHTTP bool
	client           *http.Client
}

// Options configures a media Service.
type Options struct {
	MaxBytes         int64
	AllowPrivateHTTP bool
	Logger           *slog.Logger
	HTTPClient       *http.Client
}

// NewService constructs a media Service with explicit dependencies and SSRF-safe defaults.
func NewService(st *store.Store, blobs *storage.Store, opts Options) *Service {
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	client := opts.HTTPClient
	if client == nil {
		client = newSafeHTTPClient(opts.AllowPrivateHTTP, defaultFetchTimeout)
	}
	return &Service{
		store:            st,
		blobs:            blobs,
		logger:           logger,
		maxBytes:         maxBytes,
		allowPrivateHTTP: opts.AllowPrivateHTTP,
		client:           client,
	}
}

// MaxBytes returns the configured byte limit per image.
func (s *Service) MaxBytes() int64 {
	return s.maxBytes
}

// Save validates image bytes, decodes true dimensions, deduplicates in blob storage,
// and upserts the PostgreSQL media_blobs record.
func (s *Service) Save(ctx context.Context, data []byte) (sqlcgen.MediaBlob, error) {
	if int64(len(data)) == 0 {
		return sqlcgen.MediaBlob{}, fmt.Errorf("%w: empty payload", ErrUnsupportedMediaType)
	}
	if int64(len(data)) > s.maxBytes {
		return sqlcgen.MediaBlob{}, fmt.Errorf("%w: %d > %d", ErrMediaTooLarge, len(data), s.maxBytes)
	}

	mimeType := http.DetectContentType(data)
	if _, ok := allowedImageMIME[mimeType]; !ok {
		return sqlcgen.MediaBlob{}, fmt.Errorf("%w: %s", ErrUnsupportedMediaType, mimeType)
	}

	imgCfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return sqlcgen.MediaBlob{}, fmt.Errorf("%w: decode image dimensions: %w", ErrUnsupportedMediaType, err)
	}

	shaHex, objectKey, err := s.blobs.PutContent(ctx, data, mimeType)
	if err != nil {
		return sqlcgen.MediaBlob{}, err
	}

	id, err := store.NewID()
	if err != nil {
		return sqlcgen.MediaBlob{}, err
	}
	row, err := s.store.Queries.UpsertMediaBlob(ctx, sqlcgen.UpsertMediaBlobParams{
		ID:          id,
		Sha256:      shaHex,
		ObjectKey:   objectKey,
		ContentType: mimeType,
		SizeBytes:   int64(len(data)),
		Width:       int32(imgCfg.Width),
		Height:      int32(imgCfg.Height),
	})
	if err != nil {
		return sqlcgen.MediaBlob{}, fmt.Errorf("upsert media_blobs: %w", err)
	}
	return row, nil
}

// FetchAndSave downloads a public image URL using the SSRF-guarded client and saves it.
func (s *Service) FetchAndSave(ctx context.Context, rawURL, referer string) (sqlcgen.MediaBlob, error) {
	if err := ValidateOutboundURL(rawURL, s.allowPrivateHTTP); err != nil {
		return sqlcgen.MediaBlob{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return sqlcgen.MediaBlob{}, fmt.Errorf("build media request: %w", err)
	}
	req.Header.Set("User-Agent", "FeedLoom/0.1 (+https://github.com/mudssky/feedloom)")
	if strings.TrimSpace(referer) != "" {
		req.Header.Set("Referer", strings.TrimSpace(referer))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return sqlcgen.MediaBlob{}, fmt.Errorf("fetch external media: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return sqlcgen.MediaBlob{}, fmt.Errorf("fetch external media status %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, s.maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return sqlcgen.MediaBlob{}, fmt.Errorf("read external media: %w", err)
	}
	if int64(len(data)) > s.maxBytes {
		return sqlcgen.MediaBlob{}, fmt.Errorf("%w: remote media exceeded %d bytes", ErrMediaTooLarge, s.maxBytes)
	}
	return s.Save(ctx, data)
}

// HandleFetchJob processes a JobLoom media.fetch job for a single entry_image row.
func (s *Service) HandleFetchJob(ctx context.Context, job *jl.Job) error {
	var p FetchJobPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return jl.PermanentWithCode("invalid_payload", err)
	}
	blobRow, err := s.FetchAndSave(ctx, p.OriginURL, p.Referer)
	if err != nil {
		if errors.Is(err, ErrDisallowedURL) || errors.Is(err, ErrMediaTooLarge) || errors.Is(err, ErrUnsupportedMediaType) {
			_ = s.store.Queries.MarkEntryImageFailed(ctx, p.EntryImageID)
			return jl.PermanentWithCode("media_rejected", err)
		}
		return err
	}

	blobID := blobRow.ID
	if _, err := s.store.Queries.MarkEntryImageReady(ctx, sqlcgen.MarkEntryImageReadyParams{
		ID:          p.EntryImageID,
		MediaBlobID: &blobID,
		Width:       blobRow.Width,
		Height:      blobRow.Height,
	}); err != nil {
		return fmt.Errorf("mark entry image ready: %w", err)
	}

	if p.IsCover {
		if err := s.store.Queries.UpdateEntryCoverAndCounts(ctx, sqlcgen.UpdateEntryCoverAndCountsParams{
			EntryID:      p.EntryID,
			CoverMediaID: &blobID,
			CoverWidth:   blobRow.Width,
			CoverHeight:  blobRow.Height,
		}); err != nil {
			return fmt.Errorf("update entry cover dimensions: %w", err)
		}
	}
	return nil
}

// ValidateOutboundURL enforces http/https scheme and rejects private/loopback IP literals
// unless allowPrivate is true (for local test servers).
func ValidateOutboundURL(rawURL string, allowPrivate bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: invalid url", ErrDisallowedURL)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: scheme %q", ErrDisallowedURL, u.Scheme)
	}
	if allowPrivate {
		return nil
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".internal") {
		return fmt.Errorf("%w: blocked host %q", ErrDisallowedURL, host)
	}
	if ip := net.ParseIP(host); ip != nil && isPrivateIP(ip) {
		return fmt.Errorf("%w: private ip %s", ErrDisallowedURL, ip.String())
	}
	return nil
}

func isPrivateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func newSafeHTTPClient(allowPrivate bool, timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowPrivate {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ipAddr := range ips {
				if isPrivateIP(ipAddr.IP) {
					return nil, fmt.Errorf("%w: resolved private ip %s", ErrDisallowedURL, ipAddr.IP.String())
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("%w: no ip resolved for %s", ErrDisallowedURL, host)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return ValidateOutboundURL(req.URL.String(), allowPrivate)
		},
	}
}
