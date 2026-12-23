package settings

import (
	"context"
	"testing"
)

type memStore struct{ m map[string]string }

func (s *memStore) LoadSettings(context.Context) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range s.m {
		out[k] = v
	}
	return out, nil
}

func (s *memStore) SaveSettings(_ context.Context, values map[string]string, _ int64) error {
	for k, v := range values {
		s.m[k] = v
	}
	return nil
}

func (s *memStore) DeleteSetting(_ context.Context, key string) error {
	delete(s.m, key)
	return nil
}

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestPrecedenceBuiltinEnvPanel(t *testing.T) {
	st := &memStore{m: map[string]string{"default_monthly_quota": "500"}}
	m, err := NewManager(context.Background(), st, env(map[string]string{"MATCH_THRESHOLD": "0.42", "DEFAULT_MONTHLY_QUOTA": "999"}))
	if err != nil {
		t.Fatal(err)
	}
	v := m.Get()
	if v.MatchThreshold != 0.42 {
		t.Fatalf("env harus dipakai sebagai nilai awal, dapat %v", v.MatchThreshold)
	}
	if v.DefaultMonthlyQuota != 500 {
		t.Fatalf("nilai dari panel harus menang atas env, dapat %v", v.DefaultMonthlyQuota)
	}
	if v.DefaultRateLimit != 60 || v.Location.String() != "Asia/Jakarta" {
		t.Fatalf("nilai bawaan salah: %+v", v)
	}
}

func TestUpdateResetAndOnChange(t *testing.T) {
	st := &memStore{m: map[string]string{}}
	m, err := NewManager(context.Background(), st, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	m.OnChange(func(old, next *Values) { calls++ })

	if err := m.Update(context.Background(), map[string]string{"match_threshold": "0.6", "app_timezone": "Asia/Makassar"}, 1); err != nil {
		t.Fatal(err)
	}
	if m.Get().MatchThreshold != 0.6 || m.Get().Location.String() != "Asia/Makassar" || calls != 1 {
		t.Fatalf("update tidak berlaku: %+v calls=%d", m.Get(), calls)
	}
	if err := m.Reset(context.Background(), "match_threshold"); err != nil {
		t.Fatal(err)
	}
	if m.Get().MatchThreshold != 0.5 || st.m["match_threshold"] != "" {
		t.Fatalf("reset harus kembali ke bawaan, dapat %v", m.Get().MatchThreshold)
	}
}

func TestUpdateRejectsInvalidAtomically(t *testing.T) {
	st := &memStore{m: map[string]string{}}
	m, _ := NewManager(context.Background(), st, env(nil))
	err := m.Update(context.Background(), map[string]string{"match_threshold": "0.7", "max_upload_mb": "999"}, 1)
	if err == nil {
		t.Fatal("seharusnya ditolak")
	}
	if m.Get().MatchThreshold != 0.5 || len(st.m) != 0 {
		t.Fatal("nilai lain tidak boleh tersimpan kalau ada yang tidak valid")
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]struct {
		raw string
		ok  bool
	}{
		"match_threshold":      {"1.5", false},
		"app_timezone":         {"Mars/Base", false},
		"cors_allowed_origins": {"https://a.id, https://b.id", true},
		"log_retention_days":   {"abc", false},
		"inference_workers":    {"0", false},
	}
	for key, c := range cases {
		d, _ := defByKey(key)
		_, err := d.Normalize(c.raw)
		if (err == nil) != c.ok {
			t.Errorf("%s=%q: err=%v", key, c.raw, err)
		}
	}
	d, _ := defByKey("cors_allowed_origins")
	if got, _ := d.Normalize(" https://a.id ,https://b.id,"); got != "https://a.id,https://b.id" {
		t.Errorf("normalisasi daftar: %q", got)
	}
}

func TestInvalidEnvFailsStartup(t *testing.T) {
	_, err := NewManager(context.Background(), &memStore{m: map[string]string{}}, env(map[string]string{"MATCH_THRESHOLD": "abc"}))
	if err == nil {
		t.Fatal("env tidak valid seharusnya membuat start gagal")
	}
}
