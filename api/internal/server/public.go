package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/BuntuBase/BuntuFace/api/internal/inference"
	"github.com/BuntuBase/BuntuFace/api/internal/store"
)

const keyPrefixLen = 12

// newAPIKey membuat key acak berformat bf_<43 karakter base64url>. Yang disimpan hanya SHA-256-nya.
func newAPIKey() (plain, prefix string, hash []byte) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	plain = "bf_" + base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(plain))
	return plain, plain[:keyPrefixLen], sum[:]
}

func hashKey(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}

func extractKey(r *http.Request) string {
	if k := strings.TrimSpace(r.Header.Get("X-API-Key")); k != "" {
		return k
	}
	auth := r.Header.Get("Authorization")
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

type publicHandler func(w http.ResponseWriter, r *http.Request, key *store.APIKey)

// withAPIKey memeriksa API key, rate limit, dan kuota, lalu mencatat request ke log.
// Kalau charge true, satu unit kuota dipotong dan dikembalikan bila request gagal.
func (s *Server) withAPIKey(endpoint string, charge bool, h publicHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		ip := s.clientIP(r)
		var keyID *int64
		defer func() {
			s.logs.Add(store.LogEntry{
				APIKeyID:  keyID,
				Endpoint:  endpoint,
				Status:    rec.status,
				LatencyMS: int(time.Since(start).Milliseconds()),
				IP:        ip,
				Error:     rec.errMsg,
				CreatedAt: start,
			})
		}()

		plain := extractKey(r)
		if plain == "" {
			writeError(rec, http.StatusUnauthorized, "missing_api_key", "sertakan API key di header X-API-Key atau Authorization: Bearer")
			return
		}
		ctx := r.Context()
		period := store.Period(start, s.cfg.Location)
		key, err := s.store.KeyByHash(ctx, hashKey(plain), period)
		if errors.Is(err, store.ErrNotFound) {
			writeError(rec, http.StatusUnauthorized, "invalid_api_key", "API key tidak dikenal")
			return
		}
		if err != nil {
			slog.Error("cari api key", "err", err)
			writeError(rec, http.StatusInternalServerError, "internal_error", "terjadi kesalahan di server")
			return
		}
		id := key.ID
		keyID = &id
		if !key.Active {
			writeError(rec, http.StatusForbidden, "key_disabled", "API key dinonaktifkan")
			return
		}
		if key.Expired(start) {
			writeError(rec, http.StatusForbidden, "key_expired", "API key sudah kedaluwarsa")
			return
		}

		rl := s.keyLimit.Allow(fmt.Sprintf("key:%d", key.ID), key.RateLimitPerMinute)
		if rl.Limit > 0 {
			rec.Header().Set("X-RateLimit-Limit", strconv.Itoa(rl.Limit))
			rec.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rl.Remaining))
		}
		if !rl.Allowed {
			rec.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
			writeError(rec, http.StatusTooManyRequests, "rate_limited",
				fmt.Sprintf("batas %d request per menit terlampaui", rl.Limit))
			return
		}

		charged := false
		if charge {
			used, ok, err := s.store.ConsumeQuota(ctx, key.ID, period, key.MonthlyQuota)
			if err != nil {
				slog.Error("potong kuota", "err", err)
				writeError(rec, http.StatusInternalServerError, "internal_error", "terjadi kesalahan di server")
				return
			}
			if key.MonthlyQuota > 0 {
				rec.Header().Set("X-Quota-Limit", strconv.FormatInt(key.MonthlyQuota, 10))
				rec.Header().Set("X-Quota-Remaining", strconv.FormatInt(max(key.MonthlyQuota-used, 0), 10))
			}
			if !ok {
				writeError(rec, http.StatusTooManyRequests, "quota_exceeded", "kuota bulan ini sudah habis")
				return
			}
			charged = true
			key.UsedThisPeriod = used
		}

		h(rec, r, key)

		if charged && rec.status >= 400 {
			if err := s.store.RefundQuota(ctx, key.ID, period); err != nil {
				slog.Error("kembalikan kuota", "err", err)
			}
		}
	})
}

// readImages membaca gambar dari multipart/form-data atau JSON base64.
func (s *Server) readImages(w http.ResponseWriter, r *http.Request, fields ...string) (map[string][]byte, map[string][]float32, error) {
	limit := s.cfg.MaxUploadBytes*int64(len(fields)) + 1<<20
	images := map[string][]byte{}
	embeddings := map[string][]float32{}

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if err := r.ParseMultipartForm(limit); err != nil {
			return nil, nil, fmt.Errorf("form tidak valid atau terlalu besar (maks %d MB per gambar)", s.cfg.MaxUploadBytes>>20)
		}
		defer r.MultipartForm.RemoveAll()
		for _, f := range fields {
			fh := firstFile(r.MultipartForm, f)
			if fh == nil {
				return nil, nil, fmt.Errorf("field file %q wajib diisi", f)
			}
			if fh.Size > s.cfg.MaxUploadBytes {
				return nil, nil, fmt.Errorf("gambar %q melebihi %d MB", f, s.cfg.MaxUploadBytes>>20)
			}
			file, err := fh.Open()
			if err != nil {
				return nil, nil, err
			}
			data, err := io.ReadAll(file)
			file.Close()
			if err != nil {
				return nil, nil, err
			}
			images[f] = data
		}
		return images, embeddings, nil
	}

	var body map[string]any
	if err := decodeJSONAny(w, r, &body, limit*4/3+1<<20); err != nil {
		return nil, nil, err
	}
	for _, f := range fields {
		if raw, ok := body[f]; ok {
			str, ok := raw.(string)
			if !ok {
				return nil, nil, fmt.Errorf("field %q harus string base64", f)
			}
			if i := strings.Index(str, ","); strings.HasPrefix(str, "data:") && i > 0 {
				str = str[i+1:]
			}
			data, err := base64.StdEncoding.DecodeString(str)
			if err != nil {
				return nil, nil, fmt.Errorf("field %q bukan base64 yang valid", f)
			}
			if int64(len(data)) > s.cfg.MaxUploadBytes {
				return nil, nil, fmt.Errorf("gambar %q melebihi %d MB", f, s.cfg.MaxUploadBytes>>20)
			}
			images[f] = data
			continue
		}
		// Untuk /v1/compare, salah satu sisi boleh berupa embedding yang sudah disimpan.
		embField := strings.Replace(f, "image", "embedding", 1)
		if raw, ok := body[embField]; ok && len(fields) > 1 {
			vec, err := toVector(raw, s.engine.Dim())
			if err != nil {
				return nil, nil, fmt.Errorf("field %q: %v", embField, err)
			}
			embeddings[f] = vec
			continue
		}
		return nil, nil, fmt.Errorf("field %q wajib diisi", f)
	}
	return images, embeddings, nil
}

func firstFile(form *multipart.Form, name string) *multipart.FileHeader {
	if files := form.File[name]; len(files) > 0 {
		return files[0]
	}
	return nil
}

func toVector(raw any, dim int) ([]float32, error) {
	arr, ok := raw.([]any)
	if !ok || len(arr) != dim {
		return nil, fmt.Errorf("harus array %d angka", dim)
	}
	vec := make([]float32, dim)
	var norm float64
	for i, v := range arr {
		f, ok := v.(float64)
		if !ok {
			return nil, fmt.Errorf("harus array %d angka", dim)
		}
		vec[i] = float32(f)
		norm += f * f
	}
	if norm == 0 {
		return nil, errors.New("embedding nol")
	}
	// Normalisasi ulang supaya aman terhadap pembulatan di sisi klien.
	n := float32(math.Sqrt(norm))
	for i := range vec {
		vec[i] /= n
	}
	return vec, nil
}

func decodeJSONAny(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("gunakan multipart/form-data atau application/json")
	}
	return decodeJSON(w, r, v, limit)
}

func (s *Server) embed(w http.ResponseWriter, r *http.Request, data []byte) ([]float32, bool) {
	pixels, err := inference.Preprocess(data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad_image", err.Error())
		return nil, false
	}
	vec, err := s.engine.Embed(r.Context(), pixels)
	if err != nil {
		if r.Context().Err() != nil {
			writeError(w, 499, "canceled", "request dibatalkan klien")
			return nil, false
		}
		slog.Error("inferensi", "err", err)
		writeError(w, http.StatusInternalServerError, "inference_failed", "inferensi gagal")
		return nil, false
	}
	return vec, true
}

func (s *Server) handleEmbed(w http.ResponseWriter, r *http.Request, key *store.APIKey) {
	start := time.Now()
	images, _, err := s.readImages(w, r, "image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	vec, ok := s.embed(w, r, images["image"])
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"embedding":  vec,
		"dim":        len(vec),
		"latency_ms": time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request, key *store.APIKey) {
	start := time.Now()
	images, embeddings, err := s.readImages(w, r, "image_a", "image_b")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	vecs := map[string][]float32{}
	for _, f := range []string{"image_a", "image_b"} {
		if v, ok := embeddings[f]; ok {
			vecs[f] = v
			continue
		}
		v, ok := s.embed(w, r, images[f])
		if !ok {
			return
		}
		vecs[f] = v
	}
	sim := inference.Similarity(vecs["image_a"], vecs["image_b"])
	writeJSON(w, http.StatusOK, map[string]any{
		"similarity": sim,
		"match":      sim >= s.cfg.MatchThreshold,
		"threshold":  s.cfg.MatchThreshold,
		"latency_ms": time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request, key *store.APIKey) {
	var remaining any
	if key.MonthlyQuota > 0 {
		remaining = max(key.MonthlyQuota-key.UsedThisPeriod, 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":                  key.Name,
		"prefix":                key.Prefix,
		"rate_limit_per_minute": key.RateLimitPerMinute,
		"monthly_quota":         key.MonthlyQuota,
		"used_this_period":      key.UsedThisPeriod,
		"remaining":             remaining,
		"period":                store.Period(time.Now(), s.cfg.Location).Format("2006-01"),
		"expires_at":            key.ExpiresAt,
	})
}
