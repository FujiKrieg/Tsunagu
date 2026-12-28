package rest

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func captureCoverCandidateLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &output
}

func TestRemoteCoverFailureCacheSuppressesRepeatedFetchWindow(t *testing.T) {
	h := &RemoteCoverProxyHandler{}
	now := time.Now()
	h.markFailed("hashed-url", now)
	if !h.recentlyFailed("hashed-url", now.Add(remoteImageRetryAfter-time.Second)) {
		t.Fatal("failed URL was not suppressed inside retry window")
	}
	if h.recentlyFailed("hashed-url", now.Add(remoteImageRetryAfter+time.Second)) {
		t.Fatal("failed URL remained suppressed after retry window")
	}
}

func TestRemoteCoverFailureCachePrunesExpiredEntriesAndClearsSuccess(t *testing.T) {
	h := &RemoteCoverProxyHandler{}
	now := time.Now()
	h.markFailed("expired", now.Add(-remoteImageRetryAfter-time.Second))
	h.markFailed("active", now)
	if !h.recentlyFailed("active", now) {
		t.Fatal("active failure was not found")
	}
	h.markFailed("next", now.Add(time.Second))
	if _, ok := h.failures["expired"]; ok {
		t.Fatal("expired failure was not pruned")
	}
	h.clearFailed("active")
	if h.recentlyFailed("active", now.Add(time.Second)) {
		t.Fatal("successful URL remained in failure cache")
	}
}

func TestLogCoverCandidatePerfIdentifiesSourceWithoutLeakingURL(t *testing.T) {
	output := captureCoverCandidateLog(t)
	candidate := coverCandidate{
		kind: "media.cover_path",
		url:  "https://user:password@127.0.0.1/media/private-cover.jpg?token=secret",
	}

	logCoverCandidatePerf(42, candidate, 125*time.Millisecond, errors.New("connection refused"))
	message := output.String()
	for _, expected := range []string{
		"cover_candidate_perf",
		"media_id=42",
		"candidate=media.cover_path",
		"scheme=https",
		"host=127.0.0.1",
		"duration_ms=125",
		"status=error",
	} {
		if !strings.Contains(message, expected) {
			t.Fatalf("expected log to contain %q, got %q", expected, message)
		}
	}
	for _, private := range []string{
		"user:password",
		"/media/private-cover.jpg",
		"token=secret",
	} {
		if strings.Contains(message, private) {
			t.Fatalf("cover candidate log leaked %q: %q", private, message)
		}
	}
}

func TestLogCoverCandidatePerfOmitsFastSuccessfulCandidates(t *testing.T) {
	output := captureCoverCandidateLog(t)
	logCoverCandidatePerf(42, coverCandidate{kind: "metadata.cover_url", url: "https://covers.example/image.jpg"}, time.Millisecond, nil)
	if output.Len() != 0 {
		t.Fatalf("fast successful candidate should not log, got %q", output.String())
	}
}


func TestPublicCoverCandidatesRejectsLocalAndPrivateTargets(t *testing.T) {
	input := []coverCandidate{
		{kind: "loopback", url: "https://127.0.0.1/media/cover.jpg"},
		{kind: "localhost", url: "http://localhost:6007/media/cover.jpg"},
		{kind: "private", url: "http://192.168.1.10/cover.jpg"},
		{kind: "unsupported", url: "ftp://cdn.example/cover.jpg"},
		{kind: "public", url: "https://cdn.example/cover.jpg"},
	}
	got := publicCoverCandidates(input)
	if len(got) != 1 {
		t.Fatalf("got %d public candidates, want 1: %+v", len(got), got)
	}
	if got[0].kind != "public" || got[0].url != "https://cdn.example/cover.jpg" {
		t.Fatalf("unexpected public candidate: %+v", got[0])
	}
}

func TestPublicCoverCandidatesNormalizesSchemeRelativeAndSchemeLessURLs(t *testing.T) {
	got := publicCoverCandidates([]coverCandidate{
		{kind: "scheme-relative", url: "//cdn.example/cover.jpg"},
		{kind: "scheme-less", url: "cdn.example/cover.jpg"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d candidates, want 2: %+v", len(got), got)
	}
	for _, candidate := range got {
		if !strings.HasPrefix(candidate.url, "https://") {
			t.Errorf("candidate URL was not normalized: %+v", candidate)
		}
	}
}


func TestLogCoverSourcePerfIdentifiesOriginWithoutLeakingURL(t *testing.T) {
	output := captureCoverCandidateLog(t)
	started := time.Now().Add(-125 * time.Millisecond)
	logCoverSourcePerf(42, "cover_override", "downloaded_direct", started)
	message := output.String()
	for _, expected := range []string{
		"cover_source_perf",
		"media_id=42",
		"source=cover_override",
		"status=downloaded_direct",
		"duration_ms=",
	} {
		if !strings.Contains(message, expected) {
			t.Fatalf("expected log to contain %q, got %q", expected, message)
		}
	}
	for _, private := range []string{"https://", "cover title", "token="} {
		if strings.Contains(message, private) {
			t.Fatalf("cover source log leaked %q: %q", private, message)
		}
	}
}


func TestCoverRequestLockSerializesSameMedia(t *testing.T) {
	h := &CoverProxyHandler{}
	releaseFirst := h.lockCover(42)
	acquiredSecond := make(chan struct{})
	go func() {
		unlock := h.lockCover(42)
		close(acquiredSecond)
		unlock()
	}()

	select {
	case <-acquiredSecond:
		t.Fatal("second request acquired the same media lock before the first released it")
	case <-time.After(25 * time.Millisecond):
	}

	releaseFirst()
	select {
	case <-acquiredSecond:
	case <-time.After(time.Second):
		t.Fatal("second request did not acquire the media lock after release")
	}
}

func TestCoverRequestLockDoesNotSerializeDifferentMedia(t *testing.T) {
	h := &CoverProxyHandler{}
	releaseFirst := h.lockCover(1)
	defer releaseFirst()

	unlockSecond := h.lockCover(2)
	unlockSecond()
}

func openCoverSnapshotDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
CREATE TABLE media (
  id INTEGER PRIMARY KEY,
  cover_override TEXT,
  cover_path TEXT,
  cover_local_path TEXT
);
CREATE TABLE metadata_links (
  media_id INTEGER NOT NULL,
  cover_url TEXT,
  confidence REAL NOT NULL DEFAULT 0
);
CREATE TABLE media_sources (
  id INTEGER PRIMARY KEY,
  media_id INTEGER NOT NULL,
  kind TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 0,
  cover_url TEXT,
  legacy_source_id INTEGER
);`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestUpdateCoverLocalPathRejectsChangedSourceSnapshot(t *testing.T) {
	cases := []struct {
		name         string
		initial      coverSourceSnapshot
		changedField string
		changedValue string
		wantUpdated  bool
	}{
		{name: "unchanged source state", initial: coverSourceSnapshot{coverPath: "https://covers.example/old.jpg"}, wantUpdated: true},
		{name: "override changed during fetch", initial: coverSourceSnapshot{override: "https://covers.example/old-override.jpg", coverPath: "https://covers.example/source.jpg"}, changedField: "cover_override", changedValue: "https://covers.example/new-override.jpg"},
		{name: "source cover changed during fetch", initial: coverSourceSnapshot{coverPath: "https://covers.example/old.jpg"}, changedField: "cover_path", changedValue: "https://covers.example/new.jpg"},
		{name: "metadata candidate changed during fetch", initial: coverSourceSnapshot{metadataCover: "https://covers.example/old-metadata.jpg"}, changedField: "metadata", changedValue: "https://covers.example/new-metadata.jpg"},
		{name: "active source cover changed during fetch", initial: coverSourceSnapshot{sourceCover: "https://covers.example/old-source.jpg"}, changedField: "source", changedValue: "https://covers.example/new-source.jpg"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openCoverSnapshotDB(t)
			if _, err := db.Exec(`INSERT INTO media(id, cover_override, cover_path) VALUES(1, ?, ?)`,
				nullableCoverValue(tc.initial.override), nullableCoverValue(tc.initial.coverPath)); err != nil {
				t.Fatal(err)
			}
			if tc.initial.metadataCover != "" {
				if _, err := db.Exec(`INSERT INTO metadata_links(media_id, cover_url, confidence) VALUES(1, ?, 1)`, tc.initial.metadataCover); err != nil {
					t.Fatal(err)
				}
			}
			if tc.initial.sourceCover != "" {
				if _, err := db.Exec(`INSERT INTO media_sources(media_id, kind, priority, cover_url) VALUES(1, 'extension', 0, ?)`, tc.initial.sourceCover); err != nil {
					t.Fatal(err)
				}
			}
			if tc.changedField != "" {
				switch tc.changedField {
				case "cover_override", "cover_path":
					if _, err := db.Exec(`UPDATE media SET `+tc.changedField+` = ? WHERE id = 1`, tc.changedValue); err != nil {
						t.Fatal(err)
					}
				case "metadata":
					if _, err := db.Exec(`UPDATE metadata_links SET cover_url = ? WHERE media_id = 1`, tc.changedValue); err != nil {
						t.Fatal(err)
					}
				case "source":
					if _, err := db.Exec(`UPDATE media_sources SET cover_url = ? WHERE media_id = 1`, tc.changedValue); err != nil {
						t.Fatal(err)
					}
				}
			}
			updated, err := updateCoverLocalPathIfUnchanged(context.Background(), db, 1, "cache/cover.jpg", tc.initial)
			if err != nil {
				t.Fatal(err)
			}
			if updated != tc.wantUpdated {
				t.Fatalf("updated = %v, want %v", updated, tc.wantUpdated)
			}
			var cached sql.NullString
			if err := db.QueryRow(`SELECT cover_local_path FROM media WHERE id = 1`).Scan(&cached); err != nil {
				t.Fatal(err)
			}
			if cached.Valid != tc.wantUpdated {
				t.Fatalf("cached path validity = %v, want %v", cached.Valid, tc.wantUpdated)
			}
		})
	}
}

func nullableCoverValue(value string) any {
	if value == "" {
		return nil
	}
	return value
}


func TestReadCachedCoverPreservesSVGContentType(t *testing.T) {
	svg := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"></svg>`)
	for _, name := range []string{"extension.svg", "legacy-extension.jpg"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, svg, 0o600); err != nil {
				t.Fatal(err)
			}
			data, contentType, ok := readCachedCover(path)
			if !ok {
				t.Fatal("readCachedCover rejected SVG")
			}
			if contentType != "image/svg+xml" {
				t.Fatalf("content type = %q, want image/svg+xml", contentType)
			}
			if string(data) != string(svg) {
				t.Fatal("cached SVG bytes changed")
			}
		})
	}
}


func TestActiveMediaSourceCoverUsesOnlyTheActiveSource(t *testing.T) {
	db := openCoverSnapshotDB(t)
	if _, err := db.Exec(`
		INSERT INTO media_sources(media_id, kind, priority, cover_url, legacy_source_id)
		VALUES
			(1, 'extension', 0, 'https://covers.example/active.jpg', 22002),
			(1, 'extension', 1, 'https://covers.example/inactive.jpg', 11001),
			(2, 'local', 0, 'https://covers.example/local.jpg', NULL)
	`); err != nil {
		t.Fatal(err)
	}

	active, sourceID, err := activeMediaSourceCover(context.Background(), db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if active != "https://covers.example/active.jpg" || sourceID != 22002 {
		t.Fatalf("active cover/source = %q/%d, want active cover and PT-BR Source.id 22002", active, sourceID)
	}
	none, noSourceID, err := activeMediaSourceCover(context.Background(), db, 2)
	if err != nil {
		t.Fatal(err)
	}
	if none != "" || noSourceID != 0 {
		t.Fatalf("local source cover/ID = %q/%d, want no extension cover", none, noSourceID)
	}
}


func TestCoverProxyFailureCacheCanBeClearedAfterWarmupSuccess(t *testing.T) {
	h := &CoverProxyHandler{}
	key := "42\\x00https://covers.invalid/42.jpg"
	h.markFailed(key)
	if !h.recentlyFailed(key) {
		t.Fatal("failure cache did not retain the initial failure")
	}
	h.clearFailed(key)
	if h.recentlyFailed(key) {
		t.Fatal("successful warmup did not clear the stale failure marker")
	}
}

func TestCoverWarmupRequestHasDedicatedContextMarker(t *testing.T) {
	if isCoverWarmupRequest(context.Background()) {
		t.Fatal("ordinary cover requests were marked as startup warmups")
	}
	if !isCoverWarmupRequest(withCoverWarmupRequest(context.Background())) {
		t.Fatal("startup warmup context marker was not retained")
	}
}
