package rest

import (
	"context"
	"database/sql"
	"net/http"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type recordingCoverWarmer struct {
	mu    sync.Mutex
	calls map[int64]int
	seen  chan int64
}

func (w *recordingCoverWarmer) Warm(_ context.Context, id int64) error {
	w.mu.Lock()
	if w.calls == nil {
		w.calls = make(map[int64]int)
	}
	w.calls[id]++
	w.mu.Unlock()
	w.seen <- id
	return nil
}

func TestCoverWarmupPreloadsEverySavedCoverAndDeduplicatesQueue(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (
			media_id INTEGER NOT NULL,
			cover_url TEXT
		);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg');
		INSERT INTO media (id, added_at, cover_local_path)
			VALUES (2, CURRENT_TIMESTAMP, '/saved/covers/two.jpg');
		INSERT INTO media (id, added_at, cover_path)
			VALUES (3, NULL, 'https://covers.invalid/not-in-library.jpg');
		INSERT INTO media (id, added_at)
			VALUES (4, CURRENT_TIMESTAMP);
		INSERT INTO media (id, added_at)
			VALUES (5, CURRENT_TIMESTAMP);
		INSERT INTO metadata_links (media_id, cover_url)
			VALUES (5, 'https://metadata.invalid/five.jpg');
		INSERT INTO media (id, added_at)
			VALUES (6, CURRENT_TIMESTAMP);
		INSERT INTO media_sources (media_id, kind, priority, cover_url)
			VALUES (6, 'extension', 0, 'https://source.invalid/six.jpg');
	`); err != nil {
		t.Fatal(err)
	}

	fake := &recordingCoverWarmer{seen: make(chan int64, 8)}
	warmup := NewCoverWarmup(db, fake, 2)
	warmup.Queue(99)
	warmup.Queue(99)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		warmup.Wait()
	})
	warmup.Start(ctx)

	got := make(map[int64]int)
	deadline := time.After(3 * time.Second)
	for len(got) < 5 {
		select {
		case id := <-fake.seen:
			got[id]++
		case <-deadline:
			t.Fatalf("cover warmup timed out, received=%v", got)
		}
	}

	want := map[int64]int{1: 1, 2: 1, 5: 1, 6: 1, 99: 1}
	for id, count := range want {
		if got[id] != count {
			t.Errorf("warm calls for %d = %d, want %d (all=%v)", id, got[id], count, got)
		}
	}
	for id := range got {
		if _, ok := want[id]; !ok {
			t.Errorf("unexpected cover warm for %d (all=%v)", id, got)
		}
	}
}


type blockingCoverWarmer struct {
	started chan int64
	release chan struct{}
}

func (w *blockingCoverWarmer) Warm(_ context.Context, id int64) error {
	w.started <- id
	<-w.release
	return nil
}

func TestCoverWarmupStartsConfiguredWorkersConcurrently(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (media_id INTEGER NOT NULL, cover_url TEXT);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg'),
			       (2, CURRENT_TIMESTAMP, 'https://covers.invalid/two.jpg');
	`); err != nil {
		t.Fatal(err)
	}

	fake := &blockingCoverWarmer{
		started: make(chan int64, 2),
		release: make(chan struct{}, 2),
	}
	warmup := NewCoverWarmup(db, fake, 2)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		// Unblock both workers even when an assertion fails before receiving
		// their start notifications, then wait for all goroutines to exit.
		fake.release <- struct{}{}
		fake.release <- struct{}{}
		cancel()
		warmup.Wait()
	})
	warmup.Start(ctx)

	started := make([]int64, 0, 2)
	deadline := time.After(3 * time.Second)
	for len(started) < 2 {
		select {
		case id := <-fake.started:
			started = append(started, id)
		case <-deadline:
			t.Fatalf("only %d warmup workers started concurrently; IDs=%v", len(started), started)
		}
	}
	// Cleanup releases both handlers and joins the workers.
}


type recordingCoverQueue struct {
	ids []int64
}

func (q *recordingCoverQueue) Queue(id int64) {
	q.ids = append(q.ids, id)
}

func TestBackupImportQueuesSavedCoverCandidates(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (
			media_id INTEGER NOT NULL,
			cover_url TEXT
		);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg');
		INSERT INTO media (id, added_at)
			VALUES (2, CURRENT_TIMESTAMP);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (3, NULL, 'https://covers.invalid/not-saved.jpg');
		INSERT INTO media (id, added_at)
			VALUES (4, CURRENT_TIMESTAMP);
		INSERT INTO metadata_links (media_id, cover_url)
			VALUES (4, 'https://metadata.invalid/four.jpg');
		INSERT INTO media (id, added_at)
			VALUES (5, CURRENT_TIMESTAMP);
		INSERT INTO media_sources (media_id, kind, priority, cover_url)
			VALUES (5, 'extension', 0, 'https://source.invalid/five.jpg');
	`); err != nil {
		t.Fatal(err)
	}

	queue := &recordingCoverQueue{}
	handler := &BackupImportHandler{DB: db, CoverWarmer: queue}
	if err := handler.queueSavedLibraryCovers(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []int64{1, 4, 5}
	if len(queue.ids) != len(want) {
		t.Fatalf("queued cover IDs = %v, want %v", queue.ids, want)
	}
	for i, id := range want {
		if queue.ids[i] != id {
			t.Fatalf("queued cover IDs = %v, want %v", queue.ids, want)
		}
	}
}


func TestCoverWarmupWaitDeadlineDoesNotStopBackgroundWorkers(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (media_id INTEGER NOT NULL, cover_url TEXT);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg');
	`); err != nil {
		t.Fatal(err)
	}

	fake := &blockingCoverWarmer{
		started: make(chan int64, 1),
		release: make(chan struct{}, 1),
	}
	warmup := NewCoverWarmup(db, fake, 1)
	lifeCtx, cancelLife := context.WithCancel(context.Background())
	t.Cleanup(func() {
		select {
		case fake.release <- struct{}{}:
		default:
		}
		cancelLife()
		warmup.Wait()
	})
	warmup.Start(lifeCtx)

	select {
	case id := <-fake.started:
		if id != 1 {
			t.Fatalf("started media ID = %d, want 1", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cover worker did not start")
	}

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancelWait()
	if err := warmup.WaitInitial(waitCtx); err != context.DeadlineExceeded {
		t.Fatalf("WaitInitial error = %v, want deadline exceeded", err)
	}
	_, _, _, pending, _ := warmup.Stats()
	if pending != 1 {
		t.Fatalf("pending after startup wait deadline = %d, want 1", pending)
	}

	// Releasing the in-flight request must still drain the queue: the startup
	// wait context is independent from the server lifetime context used by workers.
	fake.release <- struct{}{}
	completeCtx, cancelComplete := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelComplete()
	if err := warmup.WaitInitial(completeCtx); err != nil {
		t.Fatalf("background warmup did not finish after the startup wait expired: %v", err)
	}
	queued, warmed, failed, pending, missing := warmup.Stats()
	if queued != 1 || warmed != 1 || failed != 0 || pending != 0 || missing != 0 {
		t.Fatalf("warmup stats after background completion = queued:%d warmed:%d failed:%d pending:%d missing:%d; want 1/1/0/0/0",
			queued, warmed, failed, pending, missing)
	}
}

func TestCoverWarmupWaitInitialWaitsForScanAndEveryAttempt(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (media_id INTEGER NOT NULL, cover_url TEXT);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg'),
			       (2, CURRENT_TIMESTAMP, 'https://covers.invalid/two.jpg'),
			       (3, CURRENT_TIMESTAMP, 'https://covers.invalid/three.jpg');
	`); err != nil {
		t.Fatal(err)
	}

	fake := &recordingCoverWarmer{seen: make(chan int64, 8)}
	warmup := NewCoverWarmup(db, fake, 2)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		warmup.Wait()
	})
	warmup.Start(ctx)

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer waitCancel()
	if err := warmup.WaitInitial(waitCtx); err != nil {
		t.Fatalf("WaitInitial returned before startup warmup drained: %v", err)
	}

	queued, warmed, failed, pending, missing := warmup.Stats()
	if queued != 3 || warmed != 3 || failed != 0 || pending != 0 || missing != 0 {
		t.Fatalf("warmup stats = queued:%d warmed:%d failed:%d pending:%d missing_candidates:%d; want 3/3/0/0/0",
			queued, warmed, failed, pending, missing)
	}
}


type retryingCoverWarmer struct {
	mu sync.Mutex
	calls map[int64]int
}

func (w *retryingCoverWarmer) Warm(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.calls == nil {
		w.calls = make(map[int64]int)
	}
	w.calls[id]++
	switch id {
	case 1:
		if w.calls[id] <= 2 {
			return coverWarmupHTTPError{status: 502}
		}
	case 2:
		return coverWarmupHTTPError{status: 404}
	}
	return nil
}

func TestCoverWarmupRetriesTransientFailuresButNotPermanentMissingCovers(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE media (
			id INTEGER PRIMARY KEY,
			added_at TEXT,
			cover_local_path TEXT,
			cover_override TEXT,
			cover_path TEXT
		);
		CREATE TABLE metadata_links (media_id INTEGER NOT NULL, cover_url TEXT);
		CREATE TABLE media_sources (
			id INTEGER PRIMARY KEY,
			media_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT
		);
		INSERT INTO media (id, added_at, cover_path)
			VALUES (1, CURRENT_TIMESTAMP, 'https://covers.invalid/retry.jpg'),
			       (2, CURRENT_TIMESTAMP, 'https://covers.invalid/missing.jpg'),
			       (3, CURRENT_TIMESTAMP, NULL);
	`); err != nil {
		t.Fatal(err)
	}

	fake := &retryingCoverWarmer{}
	warmup := NewCoverWarmup(db, fake, 2)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		warmup.Wait()
	})
	warmup.Start(ctx)
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer waitCancel()
	if err := warmup.WaitInitial(waitCtx); err != nil {
		t.Fatalf("WaitInitial did not drain bounded retries: %v", err)
	}

	fake.mu.Lock()
	retryCalls, permanentCalls := fake.calls[1], fake.calls[2]
	fake.mu.Unlock()
	if retryCalls != 3 {
		t.Fatalf("transient media cover attempts = %d; want 3 (initial + 2 retries)", retryCalls)
	}
	if permanentCalls != 1 {
		t.Fatalf("permanent 404 media cover attempts = %d; want 1", permanentCalls)
	}
	queued, warmed, failed, pending, missing := warmup.Stats()
	if queued != 2 || warmed != 1 || failed != 1 || pending != 0 || missing != 1 {
		t.Fatalf("warmup stats = queued:%d warmed:%d failed:%d pending:%d missing_candidates:%d; want 2/1/1/0/1",
			queued, warmed, failed, pending, missing)
	}
}

func TestCoverWarmupHTTPErrorRetryClassification(t *testing.T) {
	for status, want := range map[int]bool{
		http.StatusRequestTimeout: true,
		http.StatusTooEarly: true,
		http.StatusTooManyRequests: true,
		http.StatusBadGateway: true,
		http.StatusServiceUnavailable: true,
		http.StatusNotFound: false,
		http.StatusBadRequest: false,
	} {
		if got := (coverWarmupHTTPError{status: status}).Retryable(); got != want {
			t.Errorf("HTTP %d retryable=%v; want %v", status, got, want)
		}
	}
}
