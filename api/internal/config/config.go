// Package config membaca konfigurasi yang dibutuhkan sebelum server bisa
// menyambung ke database. Pengaturan lain bisa diubah dari panel admin
// (lihat package settings).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr         string
	DatabaseURL  string
	ModelPath    string
	DetectorPath string
	ORTLibPath   string
	TrustProxy   bool

	// JWTSecret boleh kosong; server lalu membuat secret sendiri dan menyimpannya di database.
	JWTSecret     []byte
	JWTTTL        time.Duration
	AdminEmail    string
	AdminPassword string
}

func Load() (*Config, error) {
	c := &Config{
		Addr:          env("ADDR", ":8000"),
		DatabaseURL:   env("DATABASE_URL", "postgres://buntuface:buntuface@localhost:5432/buntuface?sslmode=disable"),
		ModelPath:     env("MODEL_PATH", "/models/buntuface.onnx"),
		DetectorPath:  env("DETECTOR_PATH", "/models/face_detection_yunet_2023mar.onnx"),
		ORTLibPath:    env("ORT_LIB_PATH", "/usr/local/lib/libonnxruntime.so"),
		TrustProxy:    env("TRUST_PROXY", "false") == "true",
		JWTTTL:        time.Duration(envInt("JWT_TTL_HOURS", 12)) * time.Hour,
		AdminEmail:    strings.ToLower(strings.TrimSpace(env("ADMIN_EMAIL", "admin@buntuface.local"))),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		if len(secret) < 32 {
			return nil, fmt.Errorf("JWT_SECRET minimal 32 karakter (atau kosongkan supaya dibuat otomatis)")
		}
		c.JWTSecret = []byte(secret)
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
