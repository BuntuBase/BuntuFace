package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/mail"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/BuntuBase/BuntuFace/api/internal/settings"
	"github.com/BuntuBase/BuntuFace/api/internal/store"
)

type adminCtxKey struct{}

func adminFrom(ctx context.Context) *store.Admin {
	a, _ := ctx.Value(adminCtxKey{}).(*store.Admin)
	return a
}

func (s *Server) issueToken(a *store.Admin) (string, time.Time, error) {
	exp := time.Now().Add(s.cfg.JWTTTL)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(a.ID, 10),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(exp),
		Issuer:    "buntuface",
	})
	signed, err := tok.SignedString(s.cfg.JWTSecret)
	return signed, exp, err
}

func (s *Server) withAdmin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if len(auth) < 8 || !strings.EqualFold(auth[:7], "bearer ") {
			writeError(w, http.StatusUnauthorized, "unauthorized", "silakan login")
			return
		}
		claims := &jwt.RegisteredClaims{}
		_, err := jwt.ParseWithClaims(auth[7:], claims, func(t *jwt.Token) (any, error) {
			return s.cfg.JWTSecret, nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("buntuface"), jwt.WithExpirationRequired())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "sesi tidak valid atau kedaluwarsa")
			return
		}
		id, _ := strconv.ParseInt(claims.Subject, 10, 64)
		admin, err := s.store.AdminByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "akun admin tidak ditemukan")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), adminCtxKey{}, admin)))
	})
}

// dummyHash dipakai saat email tidak ada supaya waktu respons login tetap sama.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("buntuface-dummy"), bcrypt.DefaultCost)

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	rl := s.ipLimit.Allow("login:"+s.clientIP(r), s.rt().LoginPerMinute)
	if !rl.Allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "terlalu banyak percobaan login, coba lagi sebentar")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	admin, err := s.store.AdminByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("login", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan di server")
		return
	}
	hash := dummyHash
	if admin != nil {
		hash = []byte(admin.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || admin == nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email atau password salah")
		return
	}
	token, exp, err := s.issueToken(admin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal membuat sesi")
		return
	}
	_ = s.store.TouchAdminLogin(r.Context(), admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expires_at": exp, "admin": admin})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, adminFrom(r.Context()))
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	admin := adminFrom(r.Context())
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(in.Current)) != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", "password saat ini salah")
		return
	}
	if msg := checkPassword(in.New); msg != "" {
		writeError(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	hash, err := HashPassword(in.New)
	if err == nil {
		err = s.store.SetAdminPassword(r.Context(), admin.ID, hash)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal menyimpan password")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func checkPassword(p string) string {
	if len(p) < 8 {
		return "password minimal 8 karakter"
	}
	if len(p) > 72 {
		return "password maksimal 72 karakter"
	}
	return ""
}

func HashPassword(p string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > 365 {
		days = 30
	}
	st, err := s.store.Stats(r.Context(), days, s.rt().Location, time.Now())
	if err != nil {
		slog.Error("stats", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memuat statistik")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":                       s.version,
		"go_version":                    runtime.Version(),
		"started_at":                    s.startedAt,
		"uptime_seconds":                int64(time.Since(s.startedAt).Seconds()),
		"timezone":                      s.rt().Location.String(),
		"match_threshold":               s.rt().MatchThreshold,
		"max_upload_mb":                 s.rt().MaxUploadMB,
		"default_rate_limit_per_minute": s.rt().DefaultRateLimit,
		"default_monthly_quota":         s.rt().DefaultMonthlyQuota,
		"log_retention_days":            s.rt().LogRetentionDays,
		"logs_dropped":                  s.logs.Dropped(),
		"model":                         s.engine.Info(),
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.LogFilter{Endpoint: q.Get("endpoint"), Status: q.Get("status")}
	f.KeyID, _ = strconv.ParseInt(q.Get("key_id"), 10, 64)
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PageSize, _ = strconv.Atoi(q.Get("page_size"))
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 200 {
		f.PageSize = 25
	}
	page, err := s.store.ListLogs(r.Context(), f)
	if err != nil {
		slog.Error("logs", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memuat log")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// ---- API keys ----

func (s *Server) period() time.Time { return store.Period(time.Now(), s.rt().Location) }

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) keyResult(w http.ResponseWriter, status int, key *store.APIKey, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
	case err != nil:
		slog.Error("api key", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan di server")
	default:
		writeJSON(w, status, key)
	}
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.store.ListKeys(r.Context(), s.period())
	if err != nil {
		slog.Error("list keys", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memuat API key")
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) handleGetKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
		return
	}
	key, err := s.store.GetKey(r.Context(), id, s.period())
	s.keyResult(w, http.StatusOK, key, err)
}

type keyBody struct {
	Name               *string    `json:"name"`
	RateLimitPerMinute *int       `json:"rate_limit_per_minute"`
	MonthlyQuota       *int64     `json:"monthly_quota"`
	Active             *bool      `json:"active"`
	Note               *string    `json:"note"`
	ExpiresAt          *time.Time `json:"expires_at"`
	ClearExpiry        bool       `json:"clear_expiry"`
}

func (b *keyBody) validate() string {
	if b.Name != nil {
		n := strings.TrimSpace(*b.Name)
		if n == "" || len(n) > 100 {
			return "nama wajib diisi (maks 100 karakter)"
		}
		b.Name = &n
	}
	if b.RateLimitPerMinute != nil && (*b.RateLimitPerMinute < 0 || *b.RateLimitPerMinute > 100000) {
		return "rate limit harus 0 sampai 100000 per menit (0 = tanpa batas)"
	}
	if b.MonthlyQuota != nil && *b.MonthlyQuota < 0 {
		return "kuota tidak boleh negatif (0 = tanpa batas)"
	}
	if b.Note != nil && len(*b.Note) > 500 {
		return "catatan maksimal 500 karakter"
	}
	return ""
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	var in keyBody
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if in.Name == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "nama wajib diisi")
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ki := store.KeyInput{Name: *in.Name, RateLimitPerMinute: s.rt().DefaultRateLimit, MonthlyQuota: s.rt().DefaultMonthlyQuota, ExpiresAt: in.ExpiresAt}
	if in.RateLimitPerMinute != nil {
		ki.RateLimitPerMinute = *in.RateLimitPerMinute
	}
	if in.MonthlyQuota != nil {
		ki.MonthlyQuota = *in.MonthlyQuota
	}
	if in.Note != nil {
		ki.Note = *in.Note
	}
	plain, prefix, hash := newAPIKey()
	key, err := s.store.CreateKey(r.Context(), ki, prefix, hash, s.period())
	if err != nil {
		s.keyResult(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "secret": plain})
}

func (s *Server) handleUpdateKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
		return
	}
	var in keyBody
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	p := store.KeyPatch{Name: in.Name, RateLimitPerMinute: in.RateLimitPerMinute, MonthlyQuota: in.MonthlyQuota, Active: in.Active, Note: in.Note}
	if in.ClearExpiry {
		var none *time.Time
		p.ExpiresAt = &none
	} else if in.ExpiresAt != nil {
		p.ExpiresAt = &in.ExpiresAt
	}
	key, err := s.store.UpdateKey(r.Context(), id, p, s.period())
	s.keyResult(w, http.StatusOK, key, err)
}

func (s *Server) handleDeleteKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
		return
	}
	if err := s.store.DeleteKey(r.Context(), id); err != nil {
		s.keyResult(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRotateKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
		return
	}
	plain, prefix, hash := newAPIKey()
	key, err := s.store.RotateKey(r.Context(), id, prefix, hash, s.period())
	if err != nil {
		s.keyResult(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "secret": plain})
}

func (s *Server) handleResetUsage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "API key tidak ditemukan")
		return
	}
	if err := s.store.ResetUsage(r.Context(), id, s.period()); err != nil {
		s.keyResult(w, 0, nil, err)
		return
	}
	key, err := s.store.GetKey(r.Context(), id, s.period())
	s.keyResult(w, http.StatusOK, key, err)
}

// ---- Admin ----

func (s *Server) handleListAdmins(w http.ResponseWriter, r *http.Request) {
	admins, err := s.store.ListAdmins(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memuat admin")
		return
	}
	writeJSON(w, http.StatusOK, admins)
}

func (s *Server) handleCreateAdmin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "email tidak valid")
		return
	}
	if msg := checkPassword(in.Password); msg != "" {
		writeError(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal membuat admin")
		return
	}
	admin, err := s.store.CreateAdmin(r.Context(), email, strings.TrimSpace(in.Name), hash)
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "duplicate", "email sudah terdaftar")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal membuat admin")
		return
	}
	writeJSON(w, http.StatusCreated, admin)
}

func (s *Server) handleDeleteAdmin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "admin tidak ditemukan")
		return
	}
	if id == adminFrom(r.Context()).ID {
		writeError(w, http.StatusBadRequest, "bad_request", "tidak bisa menghapus akun sendiri")
		return
	}
	if err := s.store.DeleteAdmin(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "admin tidak ditemukan")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal menghapus admin")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- Pengaturan ----

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	updated, err := s.store.SettingsUpdatedAt(r.Context())
	if err != nil {
		slog.Error("settings", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memuat pengaturan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": s.settings.Fields(updated)})
}

func (s *Server) settingsResult(w http.ResponseWriter, r *http.Request, err error) {
	var ve *settings.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, "invalid_setting", ve.Msg)
	case err != nil:
		slog.Error("simpan pengaturan", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal menyimpan pengaturan")
	default:
		s.handleGetSettings(w, r)
	}
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Values map[string]any `json:"values"`
	}
	if err := decodeJSON(w, r, &in, 1<<16); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	values := make(map[string]string, len(in.Values))
	for k, v := range in.Values {
		switch t := v.(type) {
		case string:
			values[k] = t
		case float64:
			values[k] = strconv.FormatFloat(t, 'f', -1, 64)
		case bool:
			values[k] = strconv.FormatBool(t)
		case nil:
			values[k] = ""
		default:
			writeError(w, http.StatusBadRequest, "invalid_setting", "nilai "+k+" harus angka atau teks")
			return
		}
	}
	admin := adminFrom(r.Context())
	err := s.settings.Update(r.Context(), values, admin.ID)
	if err == nil {
		slog.Info("pengaturan diubah", "admin", admin.Email, "keys", len(values))
	}
	s.settingsResult(w, r, err)
}

func (s *Server) handleResetSetting(w http.ResponseWriter, r *http.Request) {
	err := s.settings.Reset(r.Context(), r.PathValue("key"))
	if err == nil {
		slog.Info("pengaturan dikembalikan ke default", "admin", adminFrom(r.Context()).Email, "key", r.PathValue("key"))
	}
	s.settingsResult(w, r, err)
}
