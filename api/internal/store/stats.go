package store

import (
	"context"
	"time"
)

type Summary struct {
	Total        int64   `json:"total"`
	Success      int64   `json:"success"`
	Errors       int64   `json:"errors"`
	RateLimited  int64   `json:"rate_limited"`
	QuotaBlocked int64   `json:"quota_blocked"`
	Unauthorized int64   `json:"unauthorized"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
	P95LatencyMS float64 `json:"p95_latency_ms"`
}

type DayPoint struct {
	Date        string `json:"date"`
	Success     int64  `json:"success"`
	Errors      int64  `json:"errors"`
	RateLimited int64  `json:"rate_limited"`
}

type EndpointStat struct {
	Endpoint     string  `json:"endpoint"`
	Total        int64   `json:"total"`
	Success      int64   `json:"success"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
}

type TopKey struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Prefix       string `json:"prefix"`
	Total        int64  `json:"total"`
	Errors       int64  `json:"errors"`
	MonthlyQuota int64  `json:"monthly_quota"`
	Used         int64  `json:"used_this_period"`
}

type Stats struct {
	Days       int            `json:"days"`
	Timezone   string         `json:"timezone"`
	Summary    Summary        `json:"summary"`
	Today      Summary        `json:"today"`
	Series     []DayPoint     `json:"series"`
	Endpoints  []EndpointStat `json:"endpoints"`
	TopKeys    []TopKey       `json:"top_keys"`
	KeysTotal  int64          `json:"keys_total"`
	KeysActive int64          `json:"keys_active"`
	QuotaUsed  int64          `json:"quota_used_this_period"`
}

const summarySQL = `
SELECT count(*),
       count(*) FILTER (WHERE status < 400),
       count(*) FILTER (WHERE status >= 400 AND status <> 429),
       count(*) FILTER (WHERE status = 429 AND error = 'rate_limited'),
       count(*) FILTER (WHERE status = 429 AND error = 'quota_exceeded'),
       count(*) FILTER (WHERE status = 401),
       COALESCE(avg(latency_ms) FILTER (WHERE status < 400), 0)::float8,
       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms) FILTER (WHERE status < 400), 0)::float8
FROM request_logs WHERE created_at >= $1`

func (s *Store) summary(ctx context.Context, from time.Time) (Summary, error) {
	var m Summary
	err := s.pool.QueryRow(ctx, summarySQL, from).Scan(&m.Total, &m.Success, &m.Errors, &m.RateLimited,
		&m.QuotaBlocked, &m.Unauthorized, &m.AvgLatencyMS, &m.P95LatencyMS)
	return m, err
}

// Stats merangkum lalu lintas days hari terakhir (termasuk hari ini) pada zona waktu loc.
func (s *Store) Stats(ctx context.Context, days int, loc *time.Location, now time.Time) (*Stats, error) {
	local := now.In(loc)
	todayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	from := todayStart.AddDate(0, 0, -(days - 1))
	st := &Stats{Days: days, Timezone: loc.String(), Series: []DayPoint{}, Endpoints: []EndpointStat{}, TopKeys: []TopKey{}}

	var err error
	if st.Summary, err = s.summary(ctx, from); err != nil {
		return nil, err
	}
	if st.Today, err = s.summary(ctx, todayStart); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
WITH agg AS (
    SELECT (created_at AT TIME ZONE $3)::date AS day,
           count(*) FILTER (WHERE status < 400) AS ok,
           count(*) FILTER (WHERE status >= 400 AND status <> 429) AS err,
           count(*) FILTER (WHERE status = 429) AS limited
    FROM request_logs WHERE created_at >= $4 GROUP BY 1
)
SELECT to_char(d, 'YYYY-MM-DD'), COALESCE(agg.ok, 0), COALESCE(agg.err, 0), COALESCE(agg.limited, 0)
FROM generate_series($1::date, $2::date, interval '1 day') d
LEFT JOIN agg ON agg.day = d::date
ORDER BY d`, from.Format("2006-01-02"), todayStart.Format("2006-01-02"), loc.String(), from)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p DayPoint
		if err := rows.Scan(&p.Date, &p.Success, &p.Errors, &p.RateLimited); err != nil {
			rows.Close()
			return nil, err
		}
		st.Series = append(st.Series, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx, `
SELECT endpoint, count(*), count(*) FILTER (WHERE status < 400),
       COALESCE(avg(latency_ms) FILTER (WHERE status < 400), 0)::float8
FROM request_logs WHERE created_at >= $1 GROUP BY endpoint ORDER BY 2 DESC`, from)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e EndpointStat
		if err := rows.Scan(&e.Endpoint, &e.Total, &e.Success, &e.AvgLatencyMS); err != nil {
			rows.Close()
			return nil, err
		}
		st.Endpoints = append(st.Endpoints, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	period := Period(now, loc)
	rows, err = s.pool.Query(ctx, `
SELECT k.id, k.name, k.prefix, count(l.id), count(l.id) FILTER (WHERE l.status >= 400 AND l.status <> 429),
       k.monthly_quota, COALESCE(u.used, 0)
FROM request_logs l
JOIN api_keys k ON k.id = l.api_key_id
LEFT JOIN key_usage u ON u.api_key_id = k.id AND u.period = $2
WHERE l.created_at >= $1
GROUP BY k.id, u.used ORDER BY 4 DESC LIMIT 5`, from, period)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t TopKey
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &t.Total, &t.Errors, &t.MonthlyQuota, &t.Used); err != nil {
			rows.Close()
			return nil, err
		}
		st.TopKeys = append(st.TopKeys, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	err = s.pool.QueryRow(ctx, `
SELECT count(*),
       count(*) FILTER (WHERE active AND (expires_at IS NULL OR expires_at > now())),
       COALESCE((SELECT sum(used) FROM key_usage WHERE period = $1), 0)::bigint
FROM api_keys`, period).Scan(&st.KeysTotal, &st.KeysActive, &st.QuotaUsed)
	if err != nil {
		return nil, err
	}
	return st, nil
}
