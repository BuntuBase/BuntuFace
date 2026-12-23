package ratelimit

import "testing"

func TestAllowBurstThenBlock(t *testing.T) {
	l := New()
	for i := 0; i < 3; i++ {
		if r := l.Allow("k", 3); !r.Allowed {
			t.Fatalf("request %d seharusnya lolos", i+1)
		}
	}
	r := l.Allow("k", 3)
	if r.Allowed || r.RetryAfter <= 0 {
		t.Fatalf("request ke-4 seharusnya ditolak dengan Retry-After, dapat %+v", r)
	}
	if !l.Allow("lain", 3).Allowed {
		t.Fatal("key lain tidak boleh ikut terbatas")
	}
}

func TestUnlimited(t *testing.T) {
	l := New()
	for i := 0; i < 1000; i++ {
		if !l.Allow("k", 0).Allowed {
			t.Fatal("0 berarti tanpa batas")
		}
	}
}

func TestLimitChangeResetsBucket(t *testing.T) {
	l := New()
	l.Allow("k", 1)
	if l.Allow("k", 1).Allowed {
		t.Fatal("seharusnya ditolak")
	}
	if !l.Allow("k", 10).Allowed {
		t.Fatal("batas baru seharusnya membuat bucket baru")
	}
}
