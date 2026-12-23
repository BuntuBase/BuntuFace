package store

import (
	"context"
	"time"
)

type APIKey struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Prefix             string     `json:"prefix"`
	RateLimitPerMinute int        `json:"rate_limit_per_minute"`
	MonthlyQuota       int64      `json:"monthly_quota"`
	Active             bool       `json:"active"`
	Note               string     `json:"note"`
	ExpiresAt          *time.Time `json:"expires_at"`
	LastUsedAt         *time.Time `json:"last_used_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	UsedThisPeriod     int64      `json:"used_this_period"`
}

// Expired memberi tahu apakah key sudah lewat masa berlaku.
func (k *APIKey) Expired(now time.Time) bool {
	return k.ExpiresAt != nil && !now.Before(*k.ExpiresAt)
}

type KeyInput struct {
	Name               string
	RateLimitPerMinute int
	MonthlyQuota       int64
	Note               string
	ExpiresAt          *time.Time
}

type KeyPatch struct {
	Name               *string
	RateLimitPerMinute *int
	MonthlyQuota       *int64
	Active             *bool
	Note               *string
	ExpiresAt          **time.Time
}

const keySelect = `
SELECT k.id, k.name, k.prefix, k.rate_limit_per_minute, k.monthly_quota, k.active, k.note,
       k.expires_at, k.last_used_at, k.created_at, k.updated_at, COALESCE(u.used, 0)
FROM api_keys k
LEFT JOIN key_usage u ON u.api_key_id = k.id AND u.period = $1`

func scanKey(row interface{ Scan(...any) error }) (*APIKey, error) {
	k := &APIKey{}
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.RateLimitPerMinute, &k.MonthlyQuota, &k.Active, &k.Note,
		&k.ExpiresAt, &k.LastUsedAt, &k.CreatedAt, &k.UpdatedAt, &k.UsedThisPeriod)
	if err != nil {
		return nil, notFound(err)
	}
	return k, nil
}

func (s *Store) CreateKey(ctx context.Context, in KeyInput, prefix string, hash []byte, period time.Time) (*APIKey, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO api_keys (name, prefix, key_hash, rate_limit_per_minute, monthly_quota, note, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		in.Name, prefix, hash, in.RateLimitPerMinute, in.MonthlyQuota, in.Note, in.ExpiresAt).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetKey(ctx, id, period)
}

func (s *Store) GetKey(ctx context.Context, id int64, period time.Time) (*APIKey, error) {
	return scanKey(s.pool.QueryRow(ctx, keySelect+` WHERE k.id = $2`, period, id))
}

func (s *Store) KeyByHash(ctx context.Context, hash []byte, period time.Time) (*APIKey, error) {
	return scanKey(s.pool.QueryRow(ctx, keySelect+` WHERE k.key_hash = $2`, period, hash))
}

func (s *Store) ListKeys(ctx context.Context, period time.Time) ([]APIKey, error) {
	rows, err := s.pool.Query(ctx, keySelect+` ORDER BY k.created_at DESC`, period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}

func (s *Store) UpdateKey(ctx context.Context, id int64, p KeyPatch, period time.Time) (*APIKey, error) {
	var expiresSet bool
	var expires *time.Time
	if p.ExpiresAt != nil {
		expiresSet, expires = true, *p.ExpiresAt
	}
	tag, err := s.pool.Exec(ctx, `
UPDATE api_keys SET
    name = COALESCE($2, name),
    rate_limit_per_minute = COALESCE($3, rate_limit_per_minute),
    monthly_quota = COALESCE($4, monthly_quota),
    active = COALESCE($5, active),
    note = COALESCE($6, note),
    expires_at = CASE WHEN $7 THEN $8 ELSE expires_at END,
    updated_at = now()
WHERE id = $1`, id, p.Name, p.RateLimitPerMinute, p.MonthlyQuota, p.Active, p.Note, expiresSet, expires)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetKey(ctx, id, period)
}

func (s *Store) RotateKey(ctx context.Context, id int64, prefix string, hash []byte, period time.Time) (*APIKey, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE api_keys SET prefix = $2, key_hash = $3, updated_at = now() WHERE id = $1`, id, prefix, hash)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetKey(ctx, id, period)
}

func (s *Store) DeleteKey(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM api_keys WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ResetUsage(ctx context.Context, id int64, period time.Time) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM key_usage WHERE api_key_id = $1 AND period = $2`, id, period)
	return err
}

// ConsumeQuota menambah pemakaian satu unit secara atomik. ok bernilai false
// kalau kuota bulan ini sudah habis. quota 0 berarti tanpa batas.
func (s *Store) ConsumeQuota(ctx context.Context, id int64, period time.Time, quota int64) (used int64, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `
INSERT INTO key_usage (api_key_id, period, used) VALUES ($1, $2, 1)
ON CONFLICT (api_key_id, period) DO UPDATE SET used = key_usage.used + 1
WHERE $3 = 0 OR key_usage.used < $3
RETURNING used`, id, period, quota).Scan(&used)
	if err != nil {
		if notFound(err) == ErrNotFound {
			return quota, false, nil
		}
		return 0, false, err
	}
	return used, true, nil
}

// RefundQuota mengembalikan satu unit, dipakai kalau request gagal setelah kuota dipotong.
func (s *Store) RefundQuota(ctx context.Context, id int64, period time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE key_usage SET used = used - 1 WHERE api_key_id = $1 AND period = $2 AND used > 0`, id, period)
	return err
}
