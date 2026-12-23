package store

// Migrasi dijalankan berurutan saat server start. Jangan ubah migrasi yang
// sudah ada; tambahkan yang baru di akhir.
var migrations = []string{
	`
CREATE TABLE admins (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ
);

CREATE TABLE api_keys (
    id                    BIGSERIAL PRIMARY KEY,
    name                  TEXT NOT NULL,
    prefix                TEXT NOT NULL,
    key_hash              BYTEA NOT NULL UNIQUE,
    rate_limit_per_minute INTEGER NOT NULL DEFAULT 60,
    monthly_quota         BIGINT NOT NULL DEFAULT 0,
    active                BOOLEAN NOT NULL DEFAULT true,
    note                  TEXT NOT NULL DEFAULT '',
    expires_at            TIMESTAMPTZ,
    last_used_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE key_usage (
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    period     DATE NOT NULL,
    used       BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (api_key_id, period)
);

CREATE TABLE request_logs (
    id         BIGSERIAL PRIMARY KEY,
    api_key_id BIGINT REFERENCES api_keys(id) ON DELETE SET NULL,
    endpoint   TEXT NOT NULL,
    status     INTEGER NOT NULL,
    latency_ms INTEGER NOT NULL,
    ip         TEXT NOT NULL DEFAULT '',
    error      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX request_logs_created_at_idx ON request_logs (created_at DESC);
CREATE INDEX request_logs_key_created_idx ON request_logs (api_key_id, created_at DESC);
`,
	`
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_by BIGINT REFERENCES admins(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Rahasia yang dibuat server sendiri (misalnya secret JWT), tidak tampil di panel.
CREATE TABLE app_secrets (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`,
}
