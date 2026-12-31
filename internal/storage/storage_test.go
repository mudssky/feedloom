package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/mudssky/feedloom/internal/config"
	"github.com/mudssky/feedloom/internal/storage"
)

func TestPutContentAndReadBackFileAndMemory(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.StorageConfig
	}{
		{name: "memory", cfg: config.StorageConfig{Driver: "memory"}},
		{name: "file", cfg: config.StorageConfig{Driver: "file", LocalDir: t.TempDir()}},
	}

	payload := []byte("sample-image-bytes")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st, err := storage.Open(ctx, tc.cfg)
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}
			defer st.Close()

			sha1, key1, err := st.PutContent(ctx, payload, "image/png")
			if err != nil {
				t.Fatalf("PutContent() error = %v", err)
			}
			sha2, key2, err := st.PutContent(ctx, payload, "image/png")
			if err != nil {
				t.Fatalf("PutContent() duplicate error = %v", err)
			}
			if sha1 != sha2 || key1 != key2 {
				t.Fatalf("expected idempotent dedup: (%s,%s) vs (%s,%s)", sha1, key1, sha2, key2)
			}

			r, err := st.OpenReader(ctx, key1)
			if err != nil {
				t.Fatalf("OpenReader() error = %v", err)
			}
			defer r.Close()
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("ReadAll() error = %v", err)
			}
			if !bytes.Equal(got, payload) {
				t.Fatalf("read back %q, want %q", got, payload)
			}

			if _, err := st.OpenReader(ctx, "blobs/00/00/missing"); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("expected ErrNotFound, got %v", err)
			}
		})
	}
}
