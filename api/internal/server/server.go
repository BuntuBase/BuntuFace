// Package server berisi HTTP API publik (/v1) dan API admin (/api/admin).
package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/BuntuBase/BuntuFace/api/internal/config"
	"github.com/BuntuBase/BuntuFace/api/internal/inference"
	"github.com/BuntuBase/BuntuFace/api/internal/ratelimit"
	"github.com/BuntuBase/BuntuFace/api/internal/settings"
	"github.com/BuntuBase/BuntuFace/api/internal/store"
)

type Server struct {
	cfg       *config.Config
	settings  *settings.Manager
	store     *store.Store
	engine    *inference.Engine
	keyLimit  *ratelimit.Limiter
	ipLimit   *ratelimit.Limiter
	logs      *LogWriter
	startedAt time.Time
	version   string
}

func New(cfg *config.Config, sm *settings.Manager, st *store.Store, engine *inference.Engine, logs *LogWriter, version string) *Server {
	return &Server{
		cfg:       cfg,
		settings:  sm,
		store:     st,
		engine:    engine,
		keyLimit:  ratelimit.New(),
		ipLimit:   ratelimit.New(),
		logs:      logs,
		startedAt: time.Now(),
		version:   version,
	}
}

// rt mengembalikan pengaturan yang sedang berlaku (bisa berubah dari panel).
func (s *Server) rt() *settings.Values { return s.settings.Get() }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "not_ready", "database tidak bisa dihubungi")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	// API publik, dilindungi API key, rate limit, dan kuota.
	mux.Handle("POST /v1/embed", s.withAPIKey("embed", true, s.handleEmbed))
	mux.Handle("POST /v1/compare", s.withAPIKey("compare", true, s.handleCompare))
	mux.Handle("POST /v1/enroll", s.withAPIKey("enroll", true, s.handleEnroll))
	mux.Handle("GET /v1/usage", s.withAPIKey("usage", false, s.handleUsage))

	// API admin.
	mux.HandleFunc("POST /api/admin/auth/login", s.handleLogin)
	mux.Handle("GET /api/admin/auth/me", s.withAdmin(s.handleMe))
	mux.Handle("POST /api/admin/auth/password", s.withAdmin(s.handleChangePassword))

	mux.Handle("GET /api/admin/stats", s.withAdmin(s.handleStats))
	mux.Handle("GET /api/admin/system", s.withAdmin(s.handleSystem))
	mux.Handle("GET /api/admin/logs", s.withAdmin(s.handleLogs))

	mux.Handle("GET /api/admin/keys", s.withAdmin(s.handleListKeys))
	mux.Handle("POST /api/admin/keys", s.withAdmin(s.handleCreateKey))
	mux.Handle("GET /api/admin/keys/{id}", s.withAdmin(s.handleGetKey))
	mux.Handle("PATCH /api/admin/keys/{id}", s.withAdmin(s.handleUpdateKey))
	mux.Handle("DELETE /api/admin/keys/{id}", s.withAdmin(s.handleDeleteKey))
	mux.Handle("POST /api/admin/keys/{id}/rotate", s.withAdmin(s.handleRotateKey))
	mux.Handle("POST /api/admin/keys/{id}/reset-usage", s.withAdmin(s.handleResetUsage))

	mux.Handle("GET /api/admin/settings", s.withAdmin(s.handleGetSettings))
	mux.Handle("PATCH /api/admin/settings", s.withAdmin(s.handleUpdateSettings))
	mux.Handle("DELETE /api/admin/settings/{key}", s.withAdmin(s.handleResetSetting))

	mux.Handle("GET /api/admin/admins", s.withAdmin(s.handleListAdmins))
	mux.Handle("POST /api/admin/admins", s.withAdmin(s.handleCreateAdmin))
	mux.Handle("DELETE /api/admin/admins/{id}", s.withAdmin(s.handleDeleteAdmin))

	return s.recoverer(s.cors(s.accessLog(mux)))
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := s.rt().CORSOrigins
		if origin != "" && strings.HasPrefix(r.URL.Path, "/v1/") &&
			(slices.Contains(allowed, "*") || slices.Contains(allowed, origin)) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "X-RateLimit-Limit, X-RateLimit-Remaining, Retry-After, X-Quota-Limit, X-Quota-Remaining")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "path", r.URL.Path, "err", v)
				writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan di server")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			return
		}
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"ms", time.Since(start).Milliseconds(), "ip", s.clientIP(r))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	errMsg string
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	if rec, ok := w.(*statusRecorder); ok {
		rec.errMsg = code
	}
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errors.New("body terlalu besar")
		}
		return errors.New("JSON tidak valid: " + err.Error())
	}
	return nil
}
