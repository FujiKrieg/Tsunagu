package rest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	coverWarmupWorkers     = 4
	coverWarmupBatch       = 128
	coverWarmupTimeout     = 45 * time.Second
	coverWarmupMaxAttempts = 3
)

var coverWarmupRetryDelays = [...]time.Duration{250 * time.Millisecond, time.Second}

type coverWarmupHTTPError struct {
	status int
}

func (e coverWarmupHTTPError) Error() string {
	return fmt.Sprintf("cover proxy returned HTTP %d", e.status)
}

func (e coverWarmupHTTPError) Retryable() bool {
	return e.status == 408 || e.status == 425 || e.status == 429 || e.status >= 500
}

type coverWarmupContextKey struct{}

func withCoverWarmupRequest(ctx context.Context) context.Context {
	return context.WithValue(ctx, coverWarmupContextKey{}, true)
}

func isCoverWarmupRequest(ctx context.Context) bool {
	value, _ := ctx.Value(coverWarmupContextKey{}).(bool)
	return value
}

type coverWarmTarget interface {
	Warm(context.Context, int64) error
}

// CoverWarmup keeps only media IDs in its queue. Workers are deliberately few:
// cover downloads should happen while the server starts, without competing
// heavily with SQLite, the reader, or normal browsing.
type coverWarmState struct {
	running bool
	dirty   bool
}

type CoverWarmup struct {
	db      *sql.DB
	target  coverWarmTarget
	workers int

	mu               sync.Mutex
	queue            []int64
	pending          map[int64]coverWarmState
	wake             chan struct{}
	stateChanged     chan struct{}
	start            sync.Once
	initialScanOnce  sync.Once
	initialScanDone  chan struct{}
	initialScanErr   error
	queued            int
	warmed            int
	failed            int
	missingCandidates int
	wg                sync.WaitGroup
}

func NewCoverWarmup(db *sql.DB, target coverWarmTarget, workers int) *CoverWarmup {
	if workers < 1 {
		workers = coverWarmupWorkers
	}
	if workers > 4 {
		workers = 4
	}
	return &CoverWarmup{
		db: db, target: target, workers: workers,
		pending: make(map[int64]coverWarmState),
		wake: make(chan struct{}, workers),
		stateChanged: make(chan struct{}, 1),
		initialScanDone: make(chan struct{}),
	}
}

// Start launches bounded workers and scans every saved title with a known cover
// candidate. Use WaitInitial to keep the UI closed until the startup scan and
// its bounded retry policy have drained.
func (w *CoverWarmup) Start(ctx context.Context) {
	if w == nil || w.db == nil || w.target == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	w.start.Do(func() {
		for i := 0; i < w.workers; i++ {
			w.wg.Add(1)
			go func() {
				defer w.wg.Done()
				w.run(ctx)
			}()
		}
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.preload(ctx)
		}()
	})
}

// Wait joins every worker and the startup scan. It is primarily useful to
// callers/tests that own the context and must avoid work escaping its lifetime.
func (w *CoverWarmup) Wait() {
	if w != nil {
		w.wg.Wait()
	}
}

// WaitInitial returns after the startup scan and all bounded retry attempts
// have drained. Permanent upstream failures remain visible in Stats/logs and
// are not reported as a complete local cache.
func (w *CoverWarmup) WaitInitial(ctx context.Context) error {
	if w == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-w.initialScanDone:
	case <-ctx.Done():
		return ctx.Err()
	}

	for {
		w.mu.Lock()
		pending := len(w.pending)
		scanErr := w.initialScanErr
		w.mu.Unlock()

		if scanErr != nil {
			return scanErr
		}
		if pending == 0 {
			return nil
		}
		select {
		case <-w.stateChanged:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Stats returns aggregate counts for the startup log without exposing URLs or
// media titles.
func (w *CoverWarmup) Stats() (queued, warmed, failed, pending, missingCandidates int) {
	if w == nil {
		return 0, 0, 0, 0, 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.queued, w.warmed, w.failed, len(w.pending), w.missingCandidates
}

func (w *CoverWarmup) signalStateChanged() {
	select {
	case w.stateChanged <- struct{}{}:
	default:
	}
}

func (w *CoverWarmup) finishInitialScan(err error) {
	w.initialScanOnce.Do(func() {
		w.mu.Lock()
		w.initialScanErr = err
		w.mu.Unlock()
		close(w.initialScanDone)
		w.signalStateChanged()
	})
}

// Queue schedules a newly saved title or a title whose cover was changed.
// Duplicate pending/in-flight IDs are collapsed.
func (w *CoverWarmup) Queue(mediaID int64) {
	if w == nil || mediaID <= 0 {
		return
	}
	w.mu.Lock()
	if state, exists := w.pending[mediaID]; exists {
		// If a cover changes during a fetch, make one fresh pass after the
		// in-flight request completes. A queued-but-not-started ID already
		// observes the newest database value and needs no duplicate entry.
		if state.running {
			state.dirty = true
			w.pending[mediaID] = state
		}
		w.mu.Unlock()
		return
	}
	w.pending[mediaID] = coverWarmState{}
	w.queue = append(w.queue, mediaID)
	w.queued++
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *CoverWarmup) next(ctx context.Context) (int64, bool) {
	for {
		if ctx.Err() != nil {
			return 0, false
		}
		w.mu.Lock()
		if len(w.queue) > 0 {
			id := w.queue[0]
			w.queue[0] = 0
			w.queue = w.queue[1:]
			state := w.pending[id]
			state.running = true
			w.pending[id] = state
			w.mu.Unlock()
			return id, true
		}
		w.mu.Unlock()

		select {
		case <-ctx.Done():
			return 0, false
		case <-w.wake:
		}
	}
}

func (w *CoverWarmup) run(ctx context.Context) {
	for {
		mediaID, ok := w.next(ctx)
		if !ok {
			return
		}
		var err error
		for attempt := 1; attempt <= coverWarmupMaxAttempts; attempt++ {
			requestCtx, cancel := context.WithTimeout(ctx, coverWarmupTimeout)
			err = w.target.Warm(requestCtx, mediaID)
			cancel()
			if err == nil {
				break
			}
			var retryable interface{ Retryable() bool }
			if attempt >= coverWarmupMaxAttempts || !errors.As(err, &retryable) || !retryable.Retryable() || ctx.Err() != nil {
				break
			}
			delay := coverWarmupRetryDelays[min(attempt-1, len(coverWarmupRetryDelays)-1)]
			log.Printf("cover_warmup media_id=%d status=retry attempt=%d next_attempt=%d", mediaID, attempt, attempt+1)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				err = ctx.Err()
			case <-timer.C:
			}
			if ctx.Err() != nil {
				err = ctx.Err()
				break
			}
		}
		if err != nil {
			log.Printf("cover_warmup media_id=%d status=error error=%v", mediaID, err)
		} else {
			log.Printf("cover_warmup media_id=%d status=saved", mediaID)
		}
		w.mu.Lock()
		state := w.pending[mediaID]
		if state.dirty {
			state.running = false
			state.dirty = false
			w.pending[mediaID] = state
			w.queue = append(w.queue, mediaID)
			w.mu.Unlock()
			select {
			case w.wake <- struct{}{}:
			default:
			}
			continue
		}
		if err != nil {
			w.failed++
		} else {
			w.warmed++
		}
		delete(w.pending, mediaID)
		w.mu.Unlock()
		w.signalStateChanged()
	}
}

func (w *CoverWarmup) preload(ctx context.Context) {
	var scanErr error
	defer func() { w.finishInitialScan(scanErr) }()
	lastID := int64(0)
	for {
		rows, err := w.db.QueryContext(ctx, `
			SELECT m.id,
				CASE WHEN
					COALESCE(m.cover_local_path, '') != ''
					OR COALESCE(m.cover_override, '') != ''
					OR COALESCE(m.cover_path, '') != ''
					OR EXISTS (
					  SELECT 1 FROM media_sources ms
					  WHERE ms.media_id = m.id
					    AND ms.kind = 'extension'
					    AND ms.priority = 0
					    AND COALESCE(ms.cover_url, '') != ''
					)
					OR EXISTS (
					  SELECT 1 FROM metadata_links ml
					  WHERE ml.media_id = m.id
					    AND COALESCE(ml.cover_url, '') != ''
					)
				THEN 1 ELSE 0 END AS has_cover_candidate
			FROM media m
			WHERE m.id > ?
			  AND m.added_at IS NOT NULL
			ORDER BY m.id
			LIMIT ?
		`, lastID, coverWarmupBatch)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("cover_warmup startup scan failed: %v", err)
				scanErr = err
			}
			return
		}

		type candidate struct {
			id int64
			hasCover bool
		}
		batch := make([]candidate, 0, coverWarmupBatch)
		for rows.Next() {
			var item candidate
			var available int
			if err := rows.Scan(&item.id, &available); err != nil {
				_ = rows.Close()
				log.Printf("cover_warmup startup scan failed: %v", err)
				scanErr = err
				return
			}
			item.hasCover = available != 0
			batch = append(batch, item)
		}
		rowsErr := rows.Err()
		_ = rows.Close()
		if rowsErr != nil {
			log.Printf("cover_warmup startup scan failed: %v", rowsErr)
			scanErr = rowsErr
			return
		}
		if len(batch) == 0 {
			return
		}
		for _, item := range batch {
			if ctx.Err() != nil {
				return
			}
			if item.hasCover {
				w.Queue(item.id)
			} else {
				w.mu.Lock()
				w.missingCandidates++
				w.mu.Unlock()
				log.Printf("cover_warmup media_id=%d status=missing-candidate", item.id)
			}
			lastID = item.id
		}
		if len(batch) < coverWarmupBatch {
			return
		}
	}
}
