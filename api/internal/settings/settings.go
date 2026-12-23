// Package settings menyimpan pengaturan yang bisa diubah dari panel admin.
//
// Nilai efektif sebuah pengaturan adalah nilai yang disimpan di database
// (diubah lewat panel). Kalau belum pernah diubah, dipakai nilai awal dari
// environment variable, lalu nilai bawaan aplikasi. Perubahan langsung berlaku
// tanpa restart.
package settings

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Values adalah pengaturan yang sedang berlaku.
type Values struct {
	MatchThreshold      float32
	FaceDetection       bool
	FaceMinScore        float32
	FlipAugmentation    bool
	MaxUploadMB         int
	DefaultRateLimit    int
	DefaultMonthlyQuota int64
	LoginPerMinute      int
	LogRetentionDays    int
	CORSOrigins         []string
	Timezone            string
	Location            *time.Location
	InferenceWorkers    int
	IntraOpThreads      int
}

func (v *Values) MaxUploadBytes() int64 { return int64(v.MaxUploadMB) << 20 }

// Kind menentukan cara nilai divalidasi dan ditampilkan di panel.
type Kind string

const (
	KindFloat    Kind = "float"
	KindInt      Kind = "int"
	KindTimezone Kind = "timezone"
	KindList     Kind = "list"
	KindBool     Kind = "bool"
)

// Def mendefinisikan satu pengaturan.
type Def struct {
	Key         string  `json:"key"`
	Env         string  `json:"env"`
	Group       string  `json:"group"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	Kind        Kind    `json:"kind"`
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	Step        float64 `json:"step,omitempty"`
	Unit        string  `json:"unit,omitempty"`
	Builtin     string  `json:"-"`
	apply       func(v *Values, raw string)
}

// Defs adalah daftar pengaturan yang bisa diubah dari panel, sesuai urutan tampil.
var Defs = []Def{
	{
		Key: "match_threshold", Env: "MATCH_THRESHOLD", Group: "Pencocokan wajah", Label: "Ambang kecocokan",
		Description: "Nilai similarity minimal agar /v1/compare menjawab match = true. Rentang -1 sampai 1.",
		Kind:        KindFloat, Min: -1, Max: 1, Step: 0.01, Builtin: "0.4",
		apply: func(v *Values, raw string) { f, _ := strconv.ParseFloat(raw, 32); v.MatchThreshold = float32(f) },
	},
	{
		Key: "face_detection", Env: "FACE_DETECTION", Group: "Pencocokan wajah", Label: "Deteksi dan luruskan wajah",
		Description: "Cari wajah di foto lalu luruskan posisi mata sebelum masuk model. Matikan hanya kalau klien sudah mengirim wajah 112x112 yang diluruskan.",
		Kind:        KindBool, Builtin: "true",
		apply: func(v *Values, raw string) { v.FaceDetection = raw == "true" },
	},
	{
		Key: "face_min_score", Env: "FACE_MIN_SCORE", Group: "Pencocokan wajah", Label: "Keyakinan deteksi minimal",
		Description: "Skor minimal detektor agar sebuah area dianggap wajah. Naikkan kalau benda lain sering terbaca sebagai wajah.",
		Kind:        KindFloat, Min: 0.3, Max: 0.99, Step: 0.01, Builtin: "0.6",
		apply: func(v *Values, raw string) { f, _ := strconv.ParseFloat(raw, 32); v.FaceMinScore = float32(f) },
	},
	{
		Key: "flip_augmentation", Env: "FLIP_AUGMENTATION", Group: "Pencocokan wajah", Label: "Rata-rata dengan foto cermin",
		Description: "Embedding foto asli dirata-rata dengan versi cerminnya. Skor lebih stabil, tetapi inferensi dua kali.",
		Kind:        KindBool, Builtin: "true",
		apply: func(v *Values, raw string) { v.FlipAugmentation = raw == "true" },
	},
	{
		Key: "default_rate_limit_per_minute", Env: "DEFAULT_RATE_LIMIT_PER_MINUTE", Group: "API key baru", Label: "Rate limit awal",
		Description: "Rate limit untuk API key yang baru dibuat. Key lama tidak berubah. 0 berarti tanpa batas.",
		Kind:        KindInt, Min: 0, Max: 100000, Unit: "request/menit", Builtin: "60",
		apply: func(v *Values, raw string) { v.DefaultRateLimit, _ = strconv.Atoi(raw) },
	},
	{
		Key: "default_monthly_quota", Env: "DEFAULT_MONTHLY_QUOTA", Group: "API key baru", Label: "Kuota bulanan awal",
		Description: "Kuota untuk API key yang baru dibuat. Key lama tidak berubah. 0 berarti tanpa batas.",
		Kind:        KindInt, Min: 0, Max: 1e12, Unit: "request/bulan", Builtin: "10000",
		apply: func(v *Values, raw string) { v.DefaultMonthlyQuota, _ = strconv.ParseInt(raw, 10, 64) },
	},
	{
		Key: "max_upload_mb", Env: "MAX_UPLOAD_MB", Group: "Batas dan keamanan", Label: "Ukuran gambar maksimal",
		Description: "Ukuran maksimal per gambar yang dikirim ke /v1/embed dan /v1/compare.",
		Kind:        KindInt, Min: 1, Max: 20, Unit: "MB", Builtin: "5",
		apply: func(v *Values, raw string) { v.MaxUploadMB, _ = strconv.Atoi(raw) },
	},
	{
		Key: "login_rate_limit_per_minute", Env: "LOGIN_RATE_LIMIT_PER_MINUTE", Group: "Batas dan keamanan", Label: "Batas percobaan login",
		Description: "Percobaan login admin per menit dari satu IP.",
		Kind:        KindInt, Min: 1, Max: 1000, Unit: "percobaan/menit", Builtin: "10",
		apply: func(v *Values, raw string) { v.LoginPerMinute, _ = strconv.Atoi(raw) },
	},
	{
		Key: "cors_allowed_origins", Env: "CORS_ALLOWED_ORIGINS", Group: "Batas dan keamanan", Label: "Origin CORS",
		Description: "Origin yang boleh memanggil /v1 dari browser, pisahkan dengan koma, misalnya https://app.sekolah.id. Kosong berarti CORS mati, * berarti semua origin.",
		Kind:        KindList, Builtin: "",
		apply: func(v *Values, raw string) { v.CORSOrigins = splitList(raw) },
	},
	{
		Key: "inference_workers", Env: "INFERENCE_WORKERS", Group: "Inferensi", Label: "Inferensi bersamaan",
		Description: "Jumlah inferensi yang boleh berjalan bersamaan. Request lain menunggu giliran.",
		Kind:        KindInt, Min: 1, Max: 64, Builtin: "2",
		apply: func(v *Values, raw string) { v.InferenceWorkers, _ = strconv.Atoi(raw) },
	},
	{
		Key: "intra_op_threads", Env: "INTRA_OP_THREADS", Group: "Inferensi", Label: "Thread per inferensi",
		Description: "Thread CPU yang dipakai onnxruntime untuk satu inferensi. Mengubah ini memuat ulang model.",
		Kind:        KindInt, Min: 1, Max: 64, Builtin: "1",
		apply: func(v *Values, raw string) { v.IntraOpThreads, _ = strconv.Atoi(raw) },
	},
	{
		Key: "app_timezone", Env: "APP_TIMEZONE", Group: "Lainnya", Label: "Zona waktu",
		Description: "Dipakai untuk grafik dashboard dan pergantian kuota bulanan (tanggal 1 pukul 00.00).",
		Kind:        KindTimezone, Builtin: "Asia/Jakarta",
		apply: func(v *Values, raw string) {
			v.Timezone = raw
			v.Location, _ = time.LoadLocation(raw)
		},
	},
	{
		Key: "log_retention_days", Env: "LOG_RETENTION_DAYS", Group: "Lainnya", Label: "Simpan log request",
		Description: "Log request yang lebih tua dari ini dihapus otomatis. 0 berarti tidak pernah dihapus.",
		Kind:        KindInt, Min: 0, Max: 3650, Unit: "hari", Builtin: "90",
		apply: func(v *Values, raw string) { v.LogRetentionDays, _ = strconv.Atoi(raw) },
	},
}

func defByKey(key string) (*Def, bool) {
	for i := range Defs {
		if Defs[i].Key == key {
			return &Defs[i], true
		}
	}
	return nil, false
}

func splitList(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Normalize memvalidasi nilai mentah dan mengembalikan bentuk bakunya.
func (d *Def) Normalize(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	switch d.Kind {
	case KindFloat:
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("%s harus angka", d.Label)
		}
		if f < d.Min || f > d.Max {
			return "", fmt.Errorf("%s harus antara %g dan %g", d.Label, d.Min, d.Max)
		}
		return strconv.FormatFloat(f, 'f', -1, 64), nil
	case KindInt:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return "", fmt.Errorf("%s harus bilangan bulat", d.Label)
		}
		if float64(n) < d.Min || float64(n) > d.Max {
			return "", fmt.Errorf("%s harus antara %s dan %s", d.Label, fmtNum(d.Min), fmtNum(d.Max))
		}
		return strconv.FormatInt(n, 10), nil
	case KindTimezone:
		if raw == "" {
			return "", fmt.Errorf("%s wajib diisi", d.Label)
		}
		if _, err := time.LoadLocation(raw); err != nil {
			return "", fmt.Errorf("zona waktu %q tidak dikenal", raw)
		}
		return raw, nil
	case KindBool:
		switch strings.ToLower(raw) {
		case "true", "1", "yes", "on":
			return "true", nil
		case "false", "0", "no", "off":
			return "false", nil
		}
		return "", fmt.Errorf("%s harus true atau false", d.Label)
	case KindList:
		items := splitList(raw)
		for _, it := range items {
			if it != "*" && !strings.HasPrefix(it, "http://") && !strings.HasPrefix(it, "https://") {
				return "", fmt.Errorf("origin %q harus diawali http:// atau https://", it)
			}
			if strings.HasSuffix(it, "/") {
				return "", fmt.Errorf("origin %q tidak boleh diakhiri garis miring", it)
			}
		}
		return strings.Join(items, ","), nil
	}
	return "", fmt.Errorf("jenis pengaturan tidak dikenal")
}

func fmtNum(f float64) string { return strconv.FormatInt(int64(f), 10) }

// Store adalah penyimpanan nilai yang diubah lewat panel.
type Store interface {
	LoadSettings(ctx context.Context) (map[string]string, error)
	SaveSettings(ctx context.Context, values map[string]string, adminID int64) error
	DeleteSetting(ctx context.Context, key string) error
}

// Field adalah satu pengaturan beserta nilainya, untuk ditampilkan di panel.
type Field struct {
	Def
	Value      string     `json:"value"`
	Default    string     `json:"default"`
	DefaultSrc string     `json:"default_source"` // "env" atau "builtin"
	Overridden bool       `json:"overridden"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// Manager memegang pengaturan yang berlaku dan memberi tahu bagian lain saat berubah.
type Manager struct {
	store     Store
	defaults  map[string]string
	envSource map[string]bool

	mu        sync.Mutex
	overrides map[string]string
	current   atomic.Pointer[Values]
	onChange  []func(old, new *Values)
}

// NewManager membaca nilai awal dari env (lookup) lalu menerapkan nilai dari database.
func NewManager(ctx context.Context, st Store, lookup func(string) (string, bool)) (*Manager, error) {
	m := &Manager{store: st, defaults: map[string]string{}, envSource: map[string]bool{}}
	for i := range Defs {
		d := &Defs[i]
		m.defaults[d.Key] = d.Builtin
		if raw, ok := lookup(d.Env); ok && strings.TrimSpace(raw) != "" {
			norm, err := d.Normalize(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", d.Env, err)
			}
			m.defaults[d.Key] = norm
			m.envSource[d.Key] = true
		}
	}
	stored, err := st.LoadSettings(ctx)
	if err != nil {
		return nil, err
	}
	m.overrides = map[string]string{}
	for k, v := range stored {
		d, ok := defByKey(k)
		if !ok {
			continue // pengaturan lama yang sudah tidak dipakai
		}
		if norm, err := d.Normalize(v); err == nil {
			m.overrides[k] = norm
		}
	}
	m.current.Store(m.build())
	return m, nil
}

func (m *Manager) build() *Values {
	v := &Values{}
	for i := range Defs {
		d := &Defs[i]
		raw, ok := m.overrides[d.Key]
		if !ok {
			raw = m.defaults[d.Key]
		}
		d.apply(v, raw)
	}
	return v
}

// Get mengembalikan pengaturan yang sedang berlaku. Jangan diubah.
func (m *Manager) Get() *Values { return m.current.Load() }

// OnChange mendaftarkan fungsi yang dipanggil setiap pengaturan berubah.
func (m *Manager) OnChange(fn func(old, new *Values)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onChange = append(m.onChange, fn)
}

// Fields mengembalikan semua pengaturan untuk panel.
func (m *Manager) Fields(updated map[string]time.Time) []Field {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Field, 0, len(Defs))
	for _, d := range Defs {
		f := Field{Def: d, Default: m.defaults[d.Key], DefaultSrc: "builtin"}
		if m.envSource[d.Key] {
			f.DefaultSrc = "env"
		}
		if v, ok := m.overrides[d.Key]; ok {
			f.Value, f.Overridden = v, true
			if t, ok := updated[d.Key]; ok {
				f.UpdatedAt = &t
			}
		} else {
			f.Value = f.Default
		}
		out = append(out, f)
	}
	return out
}

// ValidationError dipakai untuk nilai yang ditolak, supaya bisa dijawab 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Update menyimpan beberapa nilai sekaligus. Kalau satu nilai tidak valid, tidak ada yang disimpan.
func (m *Manager) Update(ctx context.Context, values map[string]string, adminID int64) error {
	clean := map[string]string{}
	for k, raw := range values {
		d, ok := defByKey(k)
		if !ok {
			return &ValidationError{Msg: fmt.Sprintf("pengaturan %q tidak dikenal", k)}
		}
		norm, err := d.Normalize(raw)
		if err != nil {
			return &ValidationError{Msg: err.Error()}
		}
		clean[k] = norm
	}
	if len(clean) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.SaveSettings(ctx, clean, adminID); err != nil {
		return err
	}
	for k, v := range clean {
		m.overrides[k] = v
	}
	m.swap()
	return nil
}

// Reset menghapus nilai dari panel sehingga kembali ke nilai awal (env atau bawaan).
func (m *Manager) Reset(ctx context.Context, key string) error {
	if _, ok := defByKey(key); !ok {
		return &ValidationError{Msg: fmt.Sprintf("pengaturan %q tidak dikenal", key)}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.DeleteSetting(ctx, key); err != nil {
		return err
	}
	delete(m.overrides, key)
	m.swap()
	return nil
}

// swap dipanggil dengan m.mu terkunci.
func (m *Manager) swap() {
	old := m.current.Load()
	next := m.build()
	m.current.Store(next)
	for _, fn := range m.onChange {
		fn(old, next)
	}
}
