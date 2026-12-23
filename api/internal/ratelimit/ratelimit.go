// Package ratelimit membatasi request per kunci (API key atau IP) dengan token bucket di memori.
//
// Limiter ini berlaku per instance API. Kalau API dijalankan lebih dari satu
// replika, batas efektifnya dikali jumlah replika.
package ratelimit

import (
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type entry struct {
	limiter  *rate.Limiter
	perMin   int
	lastSeen time.Time
}

type Limiter struct {
	mu      sync.Mutex
	entries map[string]*entry
	idleTTL time.Duration
}

type Result struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
}

func New() *Limiter {
	l := &Limiter{entries: map[string]*entry{}, idleTTL: 10 * time.Minute}
	go l.cleanup()
	return l
}

// Allow mengambil satu token untuk key dengan batas perMin request per menit.
// perMin <= 0 berarti tanpa batas. Bucket penuh di awal, jadi burst maksimal perMin.
func (l *Limiter) Allow(key string, perMin int) Result {
	if perMin <= 0 {
		return Result{Allowed: true, Limit: 0, Remaining: -1}
	}
	now := time.Now()
	l.mu.Lock()
	e, ok := l.entries[key]
	if !ok || e.perMin != perMin {
		e = &entry{limiter: rate.NewLimiter(rate.Limit(float64(perMin)/60), perMin), perMin: perMin}
		l.entries[key] = e
	}
	e.lastSeen = now
	lim := e.limiter
	l.mu.Unlock()

	r := lim.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return Result{Allowed: false, Limit: perMin, Remaining: 0, RetryAfter: delay}
	}
	remaining := int(math.Floor(lim.TokensAt(now)))
	if remaining < 0 {
		remaining = 0
	}
	return Result{Allowed: true, Limit: perMin, Remaining: remaining}
}

func (l *Limiter) cleanup() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		cutoff := time.Now().Add(-l.idleTTL)
		l.mu.Lock()
		for k, e := range l.entries {
			if e.lastSeen.Before(cutoff) {
				delete(l.entries, k)
			}
		}
		l.mu.Unlock()
	}
}
