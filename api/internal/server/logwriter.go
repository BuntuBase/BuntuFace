package server

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BuntuBase/BuntuFace/api/internal/store"
)

// LogWriter menulis log request ke database secara batch di background,
// supaya request API tidak menunggu insert.
type LogWriter struct {
	st      *store.Store
	ch      chan store.LogEntry
	dropped atomic.Int64
	wg      sync.WaitGroup
}

func NewLogWriter(st *store.Store) *LogWriter {
	w := &LogWriter{st: st, ch: make(chan store.LogEntry, 8192)}
	w.wg.Add(1)
	go w.run()
	return w
}

func (w *LogWriter) Add(e store.LogEntry) {
	select {
	case w.ch <- e:
	default:
		w.dropped.Add(1)
	}
}

func (w *LogWriter) Dropped() int64 { return w.dropped.Load() }

// Close menulis sisa log lalu berhenti.
func (w *LogWriter) Close() {
	close(w.ch)
	w.wg.Wait()
}

func (w *LogWriter) run() {
	defer w.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	batch := make([]store.LogEntry, 0, 500)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := w.st.InsertLogs(ctx, batch); err != nil {
			slog.Error("simpan log request", "err", err, "count", len(batch))
		}
		seen := map[int64]bool{}
		var ids []int64
		for _, e := range batch {
			if e.APIKeyID != nil && e.Status < 400 && !seen[*e.APIKeyID] {
				seen[*e.APIKeyID] = true
				ids = append(ids, *e.APIKeyID)
			}
		}
		if err := w.st.TouchKeys(ctx, ids); err != nil {
			slog.Error("update last_used_at", "err", err)
		}
		batch = batch[:0]
	}
	for {
		select {
		case e, ok := <-w.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, e)
			if len(batch) >= cap(batch) {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}
