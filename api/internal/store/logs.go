package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type LogEntry struct {
	ID        int64     `json:"id"`
	APIKeyID  *int64    `json:"api_key_id"`
	KeyName   *string   `json:"key_name"`
	KeyPrefix *string   `json:"key_prefix"`
	Endpoint  string    `json:"endpoint"`
	Status    int       `json:"status"`
	LatencyMS int       `json:"latency_ms"`
	IP        string    `json:"ip"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) InsertLogs(ctx context.Context, entries []LogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"request_logs"},
		[]string{"api_key_id", "endpoint", "status", "latency_ms", "ip", "error", "created_at"},
		pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
			e := entries[i]
			return []any{e.APIKeyID, e.Endpoint, e.Status, e.LatencyMS, e.IP, e.Error, e.CreatedAt}, nil
		}))
	return err
}

func (s *Store) TouchKeys(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = ANY($1)`, ids)
	return err
}

func (s *Store) PruneLogs(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM request_logs WHERE created_at < $1`, before)
	return tag.RowsAffected(), err
}

type LogFilter struct {
	KeyID    int64
	Endpoint string
	Status   string // "success", "error", "rate_limited", "quota", "unauthorized" atau kode angka
	Page     int
	PageSize int
}

type LogPage struct {
	Items    []LogEntry `json:"items"`
	Total    int64      `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

func (s *Store) ListLogs(ctx context.Context, f LogFilter) (*LogPage, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.KeyID > 0 {
		add("l.api_key_id = $%d", f.KeyID)
	}
	if f.Endpoint != "" {
		add("l.endpoint = $%d", f.Endpoint)
	}
	switch f.Status {
	case "":
	case "success":
		where = append(where, "l.status < 400")
	case "error":
		where = append(where, "l.status >= 400 AND l.status <> 429")
	case "rate_limited":
		where = append(where, "l.status = 429 AND l.error = 'rate_limited'")
	case "quota":
		where = append(where, "l.status = 429 AND l.error = 'quota_exceeded'")
	case "unauthorized":
		where = append(where, "l.status = 401")
	default:
		var code int
		if _, err := fmt.Sscanf(f.Status, "%d", &code); err == nil {
			add("l.status = $%d", code)
		}
	}
	cond := ""
	if len(where) > 0 {
		cond = "WHERE " + strings.Join(where, " AND ")
	}

	page := &LogPage{Items: []LogEntry{}, Page: f.Page, PageSize: f.PageSize}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM request_logs l `+cond, args...).Scan(&page.Total); err != nil {
		return nil, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
SELECT l.id, l.api_key_id, k.name, k.prefix, l.endpoint, l.status, l.latency_ms, l.ip, l.error, l.created_at
FROM request_logs l LEFT JOIN api_keys k ON k.id = l.api_key_id
%s ORDER BY l.created_at DESC, l.id DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e LogEntry
		if err := rows.Scan(&e.ID, &e.APIKeyID, &e.KeyName, &e.KeyPrefix, &e.Endpoint, &e.Status, &e.LatencyMS, &e.IP, &e.Error, &e.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, e)
	}
	return page, rows.Err()
}
