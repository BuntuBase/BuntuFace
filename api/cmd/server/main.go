// Command server menjalankan API BuntuFace.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/BuntuBase/BuntuFace/api/internal/config"
	"github.com/BuntuBase/BuntuFace/api/internal/inference"
	"github.com/BuntuBase/BuntuFace/api/internal/server"
	"github.com/BuntuBase/BuntuFace/api/internal/settings"
	"github.com/BuntuBase/BuntuFace/api/internal/store"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server berhenti", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL, 60*time.Second)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if err := seedAdmin(ctx, cfg, st); err != nil {
		return err
	}
	if len(cfg.JWTSecret) == 0 {
		secret, err := st.Secret(ctx, "jwt_secret", func() string {
			buf := make([]byte, 32)
			_, _ = rand.Read(buf)
			return base64.RawURLEncoding.EncodeToString(buf)
		})
		if err != nil {
			return err
		}
		cfg.JWTSecret = []byte(secret)
	}

	// Pengaturan dari panel; env hanya dipakai sebagai nilai awal.
	sm, err := settings.NewManager(ctx, st, os.LookupEnv)
	if err != nil {
		return err
	}
	rt := sm.Get()

	engine, err := inference.New(cfg.ORTLibPath, cfg.ModelPath, cfg.DetectorPath, rt.InferenceWorkers, rt.IntraOpThreads)
	if err != nil {
		return err
	}
	defer engine.Close()
	info := engine.Info()
	slog.Info("model dimuat", "path", info.Path, "sha256", info.SHA256, "onnxruntime", info.ORTVersion, "dim", info.EmbeddingDim)
	sm.OnChange(func(old, next *settings.Values) {
		if old.InferenceWorkers == next.InferenceWorkers && old.IntraOpThreads == next.IntraOpThreads {
			return
		}
		if err := engine.Reconfigure(next.InferenceWorkers, next.IntraOpThreads); err != nil {
			slog.Error("ubah konfigurasi inferensi", "err", err)
			return
		}
		slog.Info("konfigurasi inferensi diubah", "workers", next.InferenceWorkers, "intra_op_threads", next.IntraOpThreads)
	})

	logs := server.NewLogWriter(st)
	go pruneLogs(ctx, st, sm)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(cfg, sm, st, engine, logs, version).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("API berjalan", "addr", cfg.Addr, "version", version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	slog.Info("mematikan server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	logs.Close()
	return err
}

// healthcheck dipakai HEALTHCHECK Docker karena image runtime tidak punya curl/wget.
func healthcheck() int {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8000"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// seedAdmin membuat admin pertama kalau tabel admin masih kosong.
func seedAdmin(ctx context.Context, cfg *config.Config, st *store.Store) error {
	n, err := st.CountAdmins(ctx)
	if err != nil || n > 0 {
		return err
	}
	password := cfg.AdminPassword
	generated := password == ""
	if generated {
		buf := make([]byte, 12)
		_, _ = rand.Read(buf)
		password = base64.RawURLEncoding.EncodeToString(buf)
	}
	hash, err := server.HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := st.CreateAdmin(ctx, cfg.AdminEmail, "Admin", hash); err != nil {
		return err
	}
	if generated {
		slog.Warn("admin pertama dibuat dengan password acak; segera ganti di panel",
			"email", cfg.AdminEmail, "password", password)
	} else {
		slog.Info("admin pertama dibuat dari ADMIN_EMAIL/ADMIN_PASSWORD", "email", cfg.AdminEmail)
	}
	return nil
}

// pruneLogs menghapus log lama secara berkala. Masa simpan dibaca ulang setiap
// putaran supaya perubahan dari panel langsung berlaku.
func pruneLogs(ctx context.Context, st *store.Store, sm *settings.Manager) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if days := sm.Get().LogRetentionDays; days > 0 {
			n, err := st.PruneLogs(ctx, time.Now().AddDate(0, 0, -days))
			if err != nil && ctx.Err() == nil {
				slog.Error("hapus log lama", "err", err)
			} else if n > 0 {
				slog.Info("log lama dihapus", "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
