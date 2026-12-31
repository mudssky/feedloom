package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/mudssky/feedloom/internal/api/oapigen"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

func writeProblem(w http.ResponseWriter, status int, code, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	p := oapigen.Problem{
		Type:   "https://feedloom.dev/problems/" + code,
		Title:  title,
		Status: status,
		Code:   code,
	}
	if detail != "" {
		p.Detail = &detail
	}
	if b, err := json.Marshal(p); err == nil {
		_, _ = w.Write(b)
	}
}

func problemPayload(status int, code, title, detail string) oapigen.Problem {
	p := oapigen.Problem{
		Type:   "https://feedloom.dev/problems/" + code,
		Title:  title,
		Status: status,
		Code:   code,
	}
	if detail != "" {
		p.Detail = &detail
	}
	return p
}

func decodeJSONObject(raw []byte) map[string]any {
	out := make(map[string]any)
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func decodeJSONArray(raw []byte) []map[string]any {
	out := make([]map[string]any, 0)
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func encodeJSONObject(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func mapSource(row sqlcgen.Source) oapigen.Source {
	return oapigen.Source{
		Id:           row.ID,
		Kind:         oapigen.SourceKind(row.Kind),
		DisplayName:  row.DisplayName,
		AuthMode:     oapigen.AuthMode(row.AuthMode),
		WorkerStatus: oapigen.SourceWorkerStatus(row.WorkerStatus),
		Capabilities: decodeJSONObject(row.CapabilitiesJson),
		ConfigSchema: decodeJSONObject(row.ConfigSchemaJson),
		DisplayHints: decodeJSONObject(row.DisplayHintsJson),
		LastSeenAt:   row.LastSeenAt,
	}
}

func mapAccount(row sqlcgen.Account) oapigen.Account {
	return oapigen.Account{
		Id:             row.ID,
		SourceId:       row.SourceID,
		Label:          row.Label,
		Status:         oapigen.AccountStatus(row.Status),
		Balances:       decodeJSONObject(row.BalancesJson),
		CheckinEnabled: row.CheckinEnabled,
		CheckinCron:    row.CheckinCron,
		LastCheckinAt:  row.LastCheckinAt,
		NextCheckinAt:  row.NextCheckinAt,
		StatusMessage:  row.StatusMessage,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func mapSubscription(row sqlcgen.Subscription) oapigen.Subscription {
	return oapigen.Subscription{
		Id:              row.ID,
		SourceId:        row.SourceID,
		AccountId:       row.AccountID,
		GroupName:       row.GroupName,
		Title:           row.Title,
		Config:          decodeJSONObject(row.ConfigJson),
		ScheduleCron:    row.ScheduleCron,
		DefaultView:     oapigen.ViewMode(row.DefaultView),
		FetchDetailMode: oapigen.DetailFetchMode(row.FetchDetailMode),
		UnlockPolicy:    decodeJSONObject(row.UnlockPolicyJson),
		Watermark:       decodeJSONObject(row.WatermarkJson),
		Paused:          row.Paused,
		PauseReason:     row.PauseReason,
		LastSyncedAt:    row.LastSyncedAt,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func mediaURLFor(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	u := "/api/v1/media/" + id.String()
	return &u
}

func mapEntryImage(row sqlcgen.EntryImage) oapigen.EntryImage {
	return oapigen.EntryImage{
		Id:          row.ID,
		MediaBlobId: row.MediaBlobID,
		MediaUrl:    mediaURLFor(row.MediaBlobID),
		OriginUrl:   row.OriginUrl,
		Position:    int(row.Position),
		IsCover:     row.IsCover,
		Width:       int(row.Width),
		Height:      int(row.Height),
		FetchStatus: oapigen.EntryImageFetchStatus(row.FetchStatus),
	}
}

func mapEntryResource(row sqlcgen.EntryResource) oapigen.EntryResource {
	return oapigen.EntryResource{
		Id:             row.ID,
		Kind:           oapigen.ResourceKind(row.Kind),
		Label:          row.Label,
		Url:            row.Url,
		AccessCode:     row.AccessCode,
		SizeBytes:      row.SizeBytes,
		SourceLocation: oapigen.EntryResourceSourceLocation(row.SourceLocation),
		Handled:        row.Handled,
		Extra:          decodeJSONObject(row.ExtraJson),
	}
}

func mapEntrySummaryFromTimeRow(row sqlcgen.ListEntriesByTimeRow, imgs []oapigen.EntryImage, res []oapigen.EntryResource) oapigen.EntrySummary {
	if imgs == nil {
		imgs = []oapigen.EntryImage{}
	}
	if res == nil {
		res = []oapigen.EntryResource{}
	}
	tags := row.Tags
	if tags == nil {
		tags = []string{}
	}
	return oapigen.EntrySummary{
		Id:             row.ID,
		SourceId:       row.SourceID,
		SubscriptionId: row.SubscriptionID,
		ExternalId:     row.ExternalID,
		Url:            row.Url,
		Title:          row.Title,
		Author:         row.Author,
		Summary:        row.Summary,
		CoverMediaId:   row.CoverMediaID,
		CoverUrl:       mediaURLFor(row.CoverMediaID),
		CoverWidth:     int(row.CoverWidth),
		CoverHeight:    int(row.CoverHeight),
		ImageCount:     int(row.ImageCount),
		ResourceCount:  int(row.ResourceCount),
		CommentCount:   int(row.CommentCount),
		PublishedAt:    row.PublishedAt,
		LastReplyAt:    row.LastReplyAt,
		FetchedAt:      row.FetchedAt,
		HeatScore:      row.HeatScore,
		Metrics:        decodeJSONObject(row.MetricsJson),
		DetailState:    oapigen.DetailState(row.DetailState),
		Tags:           tags,
		Extra:          decodeJSONObject(row.ExtraJson),
		Lock: oapigen.LockInfo{
			Kind:          oapigen.LockKind(row.LockKind),
			Unlocked:      row.LockUnlocked,
			Cost:          int(row.LockCost),
			Currency:      row.LockCurrency,
			CurrencyLabel: row.LockCurrencyLabel,
		},
		IsRead:        row.IsRead,
		ReadAt:        row.ReadAt,
		IsStarred:     row.IsStarred,
		IsIgnored:     row.IsIgnored,
		PreviewImages: imgs,
		Resources:     res,
	}
}

func mapEntrySummaryFromFull(row sqlcgen.Entry, imgs []oapigen.EntryImage, res []oapigen.EntryResource) oapigen.EntrySummary {
	if imgs == nil {
		imgs = []oapigen.EntryImage{}
	}
	if res == nil {
		res = []oapigen.EntryResource{}
	}
	tags := row.Tags
	if tags == nil {
		tags = []string{}
	}
	return oapigen.EntrySummary{
		Id:             row.ID,
		SourceId:       row.SourceID,
		SubscriptionId: row.SubscriptionID,
		ExternalId:     row.ExternalID,
		Url:            row.Url,
		Title:          row.Title,
		Author:         row.Author,
		Summary:        row.Summary,
		CoverMediaId:   row.CoverMediaID,
		CoverUrl:       mediaURLFor(row.CoverMediaID),
		CoverWidth:     int(row.CoverWidth),
		CoverHeight:    int(row.CoverHeight),
		ImageCount:     int(row.ImageCount),
		ResourceCount:  int(row.ResourceCount),
		CommentCount:   int(row.CommentCount),
		PublishedAt:    row.PublishedAt,
		LastReplyAt:    row.LastReplyAt,
		FetchedAt:      row.FetchedAt,
		HeatScore:      row.HeatScore,
		Metrics:        decodeJSONObject(row.MetricsJson),
		DetailState:    oapigen.DetailState(row.DetailState),
		Tags:           tags,
		Extra:          decodeJSONObject(row.ExtraJson),
		Lock: oapigen.LockInfo{
			Kind:          oapigen.LockKind(row.LockKind),
			Unlocked:      row.LockUnlocked,
			Cost:          int(row.LockCost),
			Currency:      row.LockCurrency,
			CurrencyLabel: row.LockCurrencyLabel,
		},
		IsRead:        row.IsRead,
		ReadAt:        row.ReadAt,
		IsStarred:     row.IsStarred,
		IsIgnored:     row.IsIgnored,
		PreviewImages: imgs,
		Resources:     res,
	}
}

type pageCursor struct {
	PublishedAt time.Time `json:"t"`
	ID          uuid.UUID `json:"id"`
	Heat        *float64  `json:"h,omitempty"`
	Offset      *int      `json:"o,omitempty"`
}

func encodeCursor(c pageCursor) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeCursor(raw string) (pageCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return pageCursor{}, fmt.Errorf("decode cursor: %w", err)
	}
	var c pageCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return pageCursor{}, fmt.Errorf("unmarshal cursor: %w", err)
	}
	return c, nil
}
