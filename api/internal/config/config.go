// Package config membaca konfigurasi dari environment variable.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr        string
	DatabaseURL string

	ModelPath        string
	ORTLibPath       string
	InferenceWorkers int
	IntraOpThreads   int
	MatchThreshold   float32
	MaxUploadBytes   int64

	JWTSecret     []byte
	JWTTTL        time.Duration
	AdminEmail    string
	AdminPassword string

	DefaultRateLimit    int
	DefaultMonthlyQuota int64
	LoginPerMinute      int

	Location         *time.Location
	LogRetentionDays int
	TrustProxy       bool
	CORSOrigins      []string
}

func Load() (*Config, error) {
	c := &Config{
		Addr:                env("ADDR", ":8000"),
		DatabaseURL:         env("DATABASE_URL", "postgres://buntuface:buntuface@localhost:5432/buntuface?sslmode=disable"),
		ModelPath:           env("MODEL_PATH", "/models/buntuface.onnx"),
		ORTLibPath:          env("ORT_LIB_PATH", "/usr/local/lib/libonnxruntime.so"),
		InferenceWorkers:    envInt("INFERENCE_WORKERS", 2),
		IntraOpThreads:      envInt("INTRA_OP_THREADS", 1),
		MatchThreshold:      float32(envFloat("MATCH_THRESHOLD", 0.5)),
		MaxUploadBytes:      int64(envInt("MAX_UPLOAD_MB", 5)) << 20,
		JWTTTL:              time.Duration(envInt("JWT_TTL_HOURS", 12)) * time.Hour,
		AdminEmail:          strings.ToLower(strings.TrimSpace(env("ADMIN_EMAIL", "admin@buntuface.local"))),
		AdminPassword:       os.Getenv("ADMIN_PASSWORD"),
		DefaultRateLimit:    envInt("DEFAULT_RATE_LIMIT_PER_MINUTE", 60),
		DefaultMonthlyQuota: int64(envInt("DEFAULT_MONTHLY_QUOTA", 10000)),
		LoginPerMinute:      envInt("LOGIN_RATE_LIMIT_PER_MINUTE", 10),
		LogRetentionDays:    envInt("LOG_RETENTION_DAYS", 90),
		TrustProxy:          env("TRUST_PROXY", "false") == "true",
	}
	if origins := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			if o = strings.TrimSpace(o); o != "" {
				c.CORSOrigins = append(c.CORSOrigins, o)
			}
		}
	}

	loc, err := time.LoadLocation(env("APP_TIMEZONE", "Asia/Jakarta"))
	if err != nil {
		return nil, fmt.Errorf("APP_TIMEZONE: %w", err)
	}
	c.Location = loc

	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		if len(secret) < 32 {
			return nil, fmt.Errorf("JWT_SECRET minimal 32 karakter")
		}
		c.JWTSecret = []byte(secret)
	} else {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		c.JWTSecret = []byte(hex.EncodeToString(buf))
		slog.Warn("JWT_SECRET kosong: memakai secret acak, sesi admin hilang setiap restart")
	}
	if c.InferenceWorkers < 1 {
		c.InferenceWorkers = 1
	}
	if c.IntraOpThreads < 1 {
		c.IntraOpThreads = 1
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return def
	}
	return v
}

func envFloat(key string, def float64) float64 {
	v, err := strconv.ParseFloat(os.Getenv(key), 64)
	if err != nil {
		return def
	}
	return v
}
