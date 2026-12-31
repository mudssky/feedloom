// Package internalapi serves Worker-only internal endpoints protected by X-Feedloom-Worker-Token:
// live credential resolution and authenticated/hotlink-protected media uploads.
package internalapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/mudssky/feedloom/internal/media"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/vault"
)

// Handler exposes the protected /internal/v1 routes consumed by external Workers.
type Handler struct {
	store  *store.Store
	vault  *vault.Vault
	media  *media.Service
	logger *slog.Logger
}

// NewHandler constructs an internal Worker API handler.
func NewHandler(st *store.Store, v *vault.Vault, m *media.Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		store:  st,
		vault:  v,
		media:  m,
		logger: logger,
	}
}

// Router returns the sub-router intended to be mounted under /internal/v1.
func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Post("/credentials/resolve", h.handleResolveCredentials)
	r.Post("/media", h.handleUploadMedia)
	return r
}

type resolveCredReq struct {
	AccountID uuid.UUID `json:"account_id"`
}

type resolveCredResp struct {
	AccountID uuid.UUID      `json:"account_id"`
	SourceID  string         `json:"source_id"`
	Status    string         `json:"status"`
	Secret    map[string]any `json:"secret"`
}

func (h *Handler) handleResolveCredentials(w http.ResponseWriter, r *http.Request) {
	var req resolveCredReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "malformed json payload")
		return
	}
	if req.AccountID == uuid.Nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "account_id is required")
		return
	}

	acc, err := h.store.Queries.GetAccount(r.Context(), req.AccountID)
	if err != nil {
		if store.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, "not_found", "account not found")
			return
		}
		h.logger.Error("resolve_credentials_db_failed", "account_id", req.AccountID.String(), "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal_error", "failed to load account")
		return
	}
	if acc.Status == "disabled" {
		writeJSONError(w, http.StatusForbidden, "account_disabled", "account is disabled")
		return
	}

	plain, err := h.vault.Decrypt(acc.EncryptedSecret, []byte(acc.ID.String()))
	if err != nil {
		h.logger.Error("resolve_credentials_decrypt_failed", "account_id", acc.ID.String())
		writeJSONError(w, http.StatusInternalServerError, "decrypt_failed", "failed to decrypt credentials")
		return
	}

	secretObj := make(map[string]any)
	if err := json.Unmarshal(plain, &secretObj); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "corrupt_secret", "stored secret is not valid json")
		return
	}

	// Audit access without ever logging secret contents.
	h.logger.Info("worker_credentials_resolved", "account_id", acc.ID.String(), "source_id", acc.SourceID)
	writeJSON(w, http.StatusOK, resolveCredResp{
		AccountID: acc.ID,
		SourceID:  acc.SourceID,
		Status:    acc.Status,
		Secret:    secretObj,
	})
}

type uploadMediaResp struct {
	MediaID     uuid.UUID `json:"media_id"`
	SHA256      string    `json:"sha256"`
	Width       int32     `json:"width"`
	Height      int32     `json:"height"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
}

func (h *Handler) handleUploadMedia(w http.ResponseWriter, r *http.Request) {
	maxBytes := h.media.MaxBytes()
	var data []byte
	var err error

	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1<<20)
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(ct), "multipart/form-data") {
		if err = r.ParseMultipartForm(maxBytes); err != nil { //nolint:gosec // request body already bounded by http.MaxBytesReader above
			writeJSONError(w, http.StatusBadRequest, "invalid_multipart", "failed to parse multipart upload")
			return
		}
		file, _, fErr := r.FormFile("file")
		if fErr != nil {
			writeJSONError(w, http.StatusBadRequest, "missing_file", "multipart field 'file' is required")
			return
		}
		defer func() {
			_ = file.Close()
		}()
		data, err = io.ReadAll(io.LimitReader(file, maxBytes+1))
	} else {
		data, err = io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "read_failed", "failed to read upload payload")
		return
	}

	blobRow, err := h.media.Save(r.Context(), data)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrMediaTooLarge):
			writeJSONError(w, http.StatusRequestEntityTooLarge, "media_too_large", err.Error())
		case errors.Is(err, media.ErrUnsupportedMediaType):
			writeJSONError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", err.Error())
		default:
			h.logger.Error("internal_media_upload_failed", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "internal_error", "failed to store media")
		}
		return
	}

	writeJSON(w, http.StatusOK, uploadMediaResp{
		MediaID:     blobRow.ID,
		SHA256:      blobRow.Sha256,
		Width:       blobRow.Width,
		Height:      blobRow.Height,
		ContentType: blobRow.ContentType,
		SizeBytes:   blobRow.SizeBytes,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if b, err := json.Marshal(payload); err == nil {
		_, _ = w.Write(b)
	}
}

func writeJSONError(w http.ResponseWriter, status int, code, detail string) {
	writeJSON(w, status, map[string]any{
		"code":   code,
		"detail": detail,
	})
}
