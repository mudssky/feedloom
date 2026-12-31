package api

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mudssky/feedloom/internal/api/oapigen"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

var (
	metricKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	errInvalidMetric = errors.New("sort_metric must match ^[a-z][a-z0-9_]{0,31}$")
)

const entrySelectColumns = `
SELECT
	e.id, e.source_id, e.subscription_id, e.external_id, e.url,
	e.title, e.author, e.summary,
	e.cover_media_id, e.cover_width, e.cover_height,
	e.image_count, e.resource_count, e.comment_count,
	e.published_at, e.last_reply_at, e.fetched_at,
	e.heat_score, e.metrics_json, e.detail_state, e.tags, e.extra_json,
	e.lock_kind, e.lock_unlocked, e.lock_cost, e.lock_currency, e.lock_currency_label,
	e.is_read, e.read_at, e.is_starred, e.is_ignored,
	e.created_at, e.updated_at
FROM entries e
JOIN subscriptions s ON s.id = e.subscription_id
`

type entryQueryResult struct {
	Rows       []sqlcgen.ListEntriesByTimeRow
	HasMore    bool
	NextCursor *string
	TotalCount *int
	Page       *int
	PageSize   *int
}

type sqlBuilder struct {
	where []string
	args  []any
}

func (b *sqlBuilder) addArg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *sqlBuilder) addWhere(cond string) {
	b.where = append(b.where, cond)
}

func (b *sqlBuilder) whereClause() string {
	return strings.Join(b.where, " AND ")
}

func validateMetricKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", nil
	}
	if !metricKeyPattern.MatchString(key) {
		return "", errInvalidMetric
	}
	return key, nil
}

func collectSourceFilters(single *string, multi *string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 4)
	add := func(raw string) {
		v := strings.TrimSpace(raw)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if single != nil {
		add(*single)
	}
	if multi != nil {
		for part := range strings.SplitSeq(*multi, ",") {
			add(part)
		}
	}
	return out
}

func buildEntryFilters(p oapigen.ListEntriesParams) *sqlBuilder {
	b := &sqlBuilder{
		where: []string{"e.is_ignored = FALSE"},
		args:  make([]any, 0, 12),
	}
	if sources := collectSourceFilters(p.SourceId, p.SourceIds); len(sources) > 0 {
		b.addWhere(fmt.Sprintf("e.source_id = ANY(%s::text[])", b.addArg(sources)))
	}
	if p.SubscriptionId != nil {
		b.addWhere(fmt.Sprintf("e.subscription_id = %s", b.addArg(*p.SubscriptionId)))
	}
	if p.GroupName != nil && strings.TrimSpace(*p.GroupName) != "" {
		b.addWhere(fmt.Sprintf("s.group_name = %s", b.addArg(strings.TrimSpace(*p.GroupName))))
	}
	if p.UnreadOnly != nil && *p.UnreadOnly {
		b.addWhere("e.is_read = FALSE")
	}
	if p.StarredOnly != nil && *p.StarredOnly {
		b.addWhere("e.is_starred = TRUE")
	}
	if p.HasResources != nil && *p.HasResources {
		b.addWhere("e.resource_count > 0")
	}
	if p.Since != nil {
		b.addWhere(fmt.Sprintf("e.published_at >= %s", b.addArg(*p.Since)))
	}
	if p.Until != nil {
		b.addWhere(fmt.Sprintf("e.published_at <= %s", b.addArg(*p.Until)))
	}
	if p.LockKind != nil {
		b.addWhere(fmt.Sprintf("e.lock_kind = %s", b.addArg(string(*p.LockKind))))
	}
	if p.LockUnlocked != nil {
		b.addWhere(fmt.Sprintf("e.lock_unlocked = %s", b.addArg(*p.LockUnlocked)))
	}
	if p.Query != nil && strings.TrimSpace(*p.Query) != "" {
		qArg := b.addArg(strings.TrimSpace(*p.Query))
		b.addWhere(fmt.Sprintf("(e.title ILIKE '%%' || %s || '%%' OR e.author ILIKE '%%' || %s || '%%')", qArg, qArg))
	}
	return b
}

func buildOrderClause(b *sqlBuilder, sortMetric string, sortHeat bool, sortAsc bool) (orderBySQL string, cmpOp string) {
	dirSQL := "DESC"
	cmpOp = "<"
	if sortAsc {
		dirSQL = "ASC"
		cmpOp = ">"
	}
	switch {
	case sortMetric != "":
		keyParam := b.addArg(sortMetric)
		metricExpr := fmt.Sprintf(
			"CASE WHEN jsonb_typeof(e.metrics_json -> %s) = 'number' THEN (e.metrics_json ->> %s)::double precision WHEN jsonb_typeof(e.extra_json -> %s) = 'number' THEN (e.extra_json ->> %s)::double precision ELSE NULL END",
			keyParam, keyParam, keyParam, keyParam,
		)
		return fmt.Sprintf("ORDER BY %s %s NULLS LAST, e.published_at DESC, e.id DESC", metricExpr, dirSQL), cmpOp
	case sortHeat:
		return fmt.Sprintf("ORDER BY e.heat_score %s, e.published_at %s, e.id %s", dirSQL, dirSQL, dirSQL), cmpOp
	default:
		return fmt.Sprintf("ORDER BY e.published_at %s, e.id %s", dirSQL, dirSQL), cmpOp
	}
}

func (s *Server) queryEntriesDynamic(
	ctx context.Context,
	p oapigen.ListEntriesParams,
	limit int,
	sortMetric string,
	cur pageCursor,
	hasCursor bool,
) (entryQueryResult, error) {
	b := buildEntryFilters(p)

	var totalCount *int
	if p.Page != nil || (p.IncludeTotal != nil && *p.IncludeTotal) {
		countSQL := "SELECT COUNT(*)::bigint FROM entries e JOIN subscriptions s ON s.id = e.subscription_id WHERE " + b.whereClause()
		var total int64
		if err := s.store.Pool().QueryRow(ctx, countSQL, b.args...).Scan(&total); err != nil {
			return entryQueryResult{}, fmt.Errorf("count entries: %w", err)
		}
		totalInt := int(total)
		totalCount = &totalInt
	}

	sortAsc := p.SortDir != nil && *p.SortDir == oapigen.Asc
	sortHeat := p.Sort != nil && *p.Sort == oapigen.Heat
	orderBySQL, cmpOp := buildOrderClause(b, sortMetric, sortHeat, sortAsc)

	if p.Page != nil {
		return s.queryEntriesPage(ctx, b, orderBySQL, max(1, *p.Page), limit, totalCount)
	}
	return s.queryEntriesCursor(ctx, b, orderBySQL, cmpOp, sortMetric, sortHeat, cur, hasCursor, limit, totalCount)
}

func (s *Server) queryEntriesPage(
	ctx context.Context,
	b *sqlBuilder,
	orderBySQL string,
	pageNum int,
	pageSize int,
	totalCount *int,
) (entryQueryResult, error) {
	offset := (pageNum - 1) * pageSize
	limitArg := b.addArg(pageSize)
	offsetArg := b.addArg(offset)
	querySQL := fmt.Sprintf("%s WHERE %s %s LIMIT %s OFFSET %s",
		entrySelectColumns, b.whereClause(), orderBySQL, limitArg, offsetArg)

	rows, err := s.scanEntrySummaryRows(ctx, querySQL, b.args...)
	if err != nil {
		return entryQueryResult{}, err
	}
	hasMore := totalCount != nil && offset+len(rows) < *totalCount
	return entryQueryResult{
		Rows:       rows,
		HasMore:    hasMore,
		TotalCount: totalCount,
		Page:       &pageNum,
		PageSize:   &pageSize,
	}, nil
}

func (s *Server) queryEntriesCursor(
	ctx context.Context,
	b *sqlBuilder,
	orderBySQL string,
	cmpOp string,
	sortMetric string,
	sortHeat bool,
	cur pageCursor,
	hasCursor bool,
	limit int,
	totalCount *int,
) (entryQueryResult, error) {
	var querySQL string
	cursorOffset := 0

	if sortMetric != "" {
		if hasCursor && cur.Offset != nil && *cur.Offset > 0 {
			cursorOffset = *cur.Offset
		}
		limitArg := b.addArg(limit + 1)
		offsetArg := b.addArg(cursorOffset)
		querySQL = fmt.Sprintf("%s WHERE %s %s LIMIT %s OFFSET %s",
			entrySelectColumns, b.whereClause(), orderBySQL, limitArg, offsetArg)
	} else {
		if hasCursor {
			appendKeysetCursor(b, cur, sortHeat, cmpOp)
		}
		limitArg := b.addArg(limit + 1)
		querySQL = fmt.Sprintf("%s WHERE %s %s LIMIT %s",
			entrySelectColumns, b.whereClause(), orderBySQL, limitArg)
	}

	rows, err := s.scanEntrySummaryRows(ctx, querySQL, b.args...)
	if err != nil {
		return entryQueryResult{}, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	var nextCursor *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nc := pageCursor{PublishedAt: last.PublishedAt, ID: last.ID}
		if sortMetric != "" {
			nextOff := cursorOffset + len(rows)
			nc.Offset = &nextOff
		} else if sortHeat {
			h := last.HeatScore
			nc.Heat = &h
		}
		encoded, encErr := encodeCursor(nc)
		if encErr != nil {
			return entryQueryResult{}, encErr
		}
		nextCursor = &encoded
	}

	return entryQueryResult{
		Rows:       rows,
		HasMore:    hasMore,
		NextCursor: nextCursor,
		TotalCount: totalCount,
	}, nil
}

func appendKeysetCursor(b *sqlBuilder, cur pageCursor, sortHeat bool, cmpOp string) {
	if sortHeat && cur.Heat != nil {
		hArg := b.addArg(*cur.Heat)
		tArg := b.addArg(cur.PublishedAt)
		idArg := b.addArg(cur.ID)
		b.addWhere(fmt.Sprintf("(e.heat_score, e.published_at, e.id) %s (%s, %s, %s)", cmpOp, hArg, tArg, idArg))
		return
	}
	tArg := b.addArg(cur.PublishedAt)
	idArg := b.addArg(cur.ID)
	b.addWhere(fmt.Sprintf("(e.published_at, e.id) %s (%s, %s)", cmpOp, tArg, idArg))
}

func (s *Server) scanEntrySummaryRows(ctx context.Context, query string, args ...any) ([]sqlcgen.ListEntriesByTimeRow, error) {
	pgRows, err := s.store.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query entries: %w", err)
	}
	defer pgRows.Close()

	out := make([]sqlcgen.ListEntriesByTimeRow, 0, 64)
	for pgRows.Next() {
		var r sqlcgen.ListEntriesByTimeRow
		if err := pgRows.Scan(
			&r.ID, &r.SourceID, &r.SubscriptionID, &r.ExternalID, &r.Url,
			&r.Title, &r.Author, &r.Summary,
			&r.CoverMediaID, &r.CoverWidth, &r.CoverHeight,
			&r.ImageCount, &r.ResourceCount, &r.CommentCount,
			&r.PublishedAt, &r.LastReplyAt, &r.FetchedAt,
			&r.HeatScore, &r.MetricsJson, &r.DetailState, &r.Tags, &r.ExtraJson,
			&r.LockKind, &r.LockUnlocked, &r.LockCost, &r.LockCurrency, &r.LockCurrencyLabel,
			&r.IsRead, &r.ReadAt, &r.IsStarred, &r.IsIgnored,
			&r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan entry row: %w", err)
		}
		out = append(out, r)
	}
	if err := pgRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entry rows: %w", err)
	}
	return out, nil
}
