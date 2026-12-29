package sync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/repository"
)

func TestArchivedRepositoryKeepsInstalledExtensionOwnership(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = conn.Close() })
	q := sqlcgen.New(conn)
	s := New(conn, q, dir, dir)
	ctx := context.Background()
	repoA, err := s.ensureRepository(ctx, "https://a/index.min.json", "A", "manga")
	if err != nil { t.Fatal(err) }
	repoB, err := s.ensureRepository(ctx, "https://b/index.min.json", "B", "manga")
	if err != nil { t.Fatal(err) }
	const pkg = "eu.kanade.tachiyomi.extension.en.x"
	index := func(name, apk string) []repository.ParsedExtension {
		return []repository.ParsedExtension{{PackageName:pkg, Name:name, VersionName:"1", Lang:"en", ApkURL:apk, SourceID:101}}
	}
	if err := s.applyRepoIndex(ctx, repoA.ID, index("X from A", "https://a/x.apk")); err != nil { t.Fatal(err) }
	if err := s.applyRepoIndex(ctx, repoB.ID, index("X from B", "https://b/x.apk")); err != nil {
		t.Fatalf("composite identity should allow same package in another repository: %v", err)
	}
	type owner struct { id int64; name, apk string }
	readOwner := func(repositoryID int64) owner {
		t.Helper()
		var got owner
		if err := conn.QueryRowContext(ctx, "SELECT id, name, apk_url FROM extensions WHERE repository_id = ? AND package_name = ?", repositoryID, pkg).Scan(&got.id, &got.name, &got.apk); err != nil { t.Fatal(err) }
		return got
	}
	a, b := readOwner(repoA.ID), readOwner(repoB.ID)
	if a.id == b.id || a.name != "X from A" || a.apk != "https://a/x.apk" || b.name != "X from B" || b.apk != "https://b/x.apk" {
		t.Fatalf("same package rows were not independently owned: A=%+v B=%+v", a, b)
	}
	if _, err := conn.ExecContext(ctx, "UPDATE extensions SET installed = TRUE, installed_version = '1' WHERE id = ?", a.id); err != nil { t.Fatal(err) }
	if err := s.DeleteRepository(ctx, repoA.ID); err != nil { t.Fatal(err) }
	a = readOwner(repoA.ID)
	if a.name != "X from A" || a.apk != "https://a/x.apk" { t.Fatalf("archiving A changed its retained owner: %+v", a) }
	if err := s.applyRepoIndex(ctx, repoB.ID, []repository.ParsedExtension{{PackageName:pkg, Name:"X from B updated", VersionName:"2", Lang:"en", ApkURL:"https://b/x-v2.apk", SourceID:101}}); err != nil { t.Fatal(err) }
	a, b = readOwner(repoA.ID), readOwner(repoB.ID)
	var aInstalled bool
	if err := conn.QueryRowContext(ctx, "SELECT installed FROM extensions WHERE id = ?", a.id).Scan(&aInstalled); err != nil { t.Fatal(err) }
	if !aInstalled || a.apk != "https://a/x.apk" || b.apk != "https://b/x-v2.apk" || b.name != "X from B updated" {
		t.Fatalf("updating B crossed repository ownership: A=%+v installed=%v B=%+v", a, aInstalled, b)
	}
	if active, err := q.ListExtensionsByRepository(ctx, repoA.ID); err != nil || len(active) != 0 {
		t.Fatalf("archived repository exposed catalog entries: %d, %v", len(active), err)
	}
}

func TestApplyRepoIndexAllowsSamePackageAcrossRepositories(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "repository-package-coexistence.db"))
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = conn.Close() })
	q := sqlcgen.New(conn)
	s := New(conn, q, dir, dir)
	ctx := context.Background()
	repoA, err := s.ensureRepository(ctx, "https://conflict-a.example/index.min.json", "A", "manga")
	if err != nil { t.Fatal(err) }
	repoB, err := s.ensureRepository(ctx, "https://conflict-b.example/index.min.json", "B", "manga")
	if err != nil { t.Fatal(err) }
	const sharedPackage = "org.example.shared.reader"
	const repoBOnlyPackage = "org.example.repo-b.only"
	if err := s.applyRepoIndex(ctx, repoA.ID, []repository.ParsedExtension{{
		PackageName:sharedPackage, Name:"Reader A", VersionName:"1.0", Lang:"en",
		ApkURL:"https://conflict-a.example/reader.apk", SourceID:101,
	}}); err != nil { t.Fatal(err) }
	if err := s.applyRepoIndex(ctx, repoB.ID, []repository.ParsedExtension{
		{PackageName:sharedPackage, Name:"Reader B", VersionName:"2.0", Lang:"pt-br", ApkURL:"https://conflict-b.example/reader.apk", SourceID:202},
		{PackageName:repoBOnlyPackage, Name:"B-only", VersionName:"1.0", Lang:"en", ApkURL:"https://conflict-b.example/only.apk", SourceID:303},
	}); err != nil { t.Fatalf("repository B composite sync: %v", err) }

	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM extensions WHERE package_name = ?", sharedPackage).Scan(&count); err != nil { t.Fatal(err) }
	if count != 2 { t.Fatalf("same package in two repositories produced %d rows, want 2", count) }
	var aName, aAPK, bName, bAPK string
	if err := conn.QueryRowContext(ctx, "SELECT name, apk_url FROM extensions WHERE repository_id = ? AND package_name = ?", repoA.ID, sharedPackage).Scan(&aName,&aAPK); err != nil { t.Fatal(err) }
	if err := conn.QueryRowContext(ctx, "SELECT name, apk_url FROM extensions WHERE repository_id = ? AND package_name = ?", repoB.ID, sharedPackage).Scan(&bName,&bAPK); err != nil { t.Fatal(err) }
	if aName != "Reader A" || aAPK != "https://conflict-a.example/reader.apk" || bName != "Reader B" || bAPK != "https://conflict-b.example/reader.apk" {
		t.Fatalf("repository extension metadata crossed owners: A=%q/%q B=%q/%q", aName,aAPK,bName,bAPK)
	}
	if _, err := q.GetExtensionByPackageName(ctx, sharedPackage); !errors.Is(err, ErrAmbiguousExtensionPackageName) {
		t.Fatalf("legacy package-only lookup error = %v, want explicit ambiguity", err)
	}
	var bOnlyCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM extensions WHERE repository_id = ? AND package_name = ?", repoB.ID, repoBOnlyPackage).Scan(&bOnlyCount); err != nil { t.Fatal(err) }
	if bOnlyCount != 1 { t.Fatal("non-conflicting repository B entry was not retained") }
	var lastSynced sql.NullTime
	if err := conn.QueryRowContext(ctx, "SELECT last_synced_at FROM repositories WHERE id = ?", repoB.ID).Scan(&lastSynced); err != nil { t.Fatal(err) }
	if !lastSynced.Valid { t.Fatal("repository B with fully applied composite index was not marked synced") }
}

func TestSyncAllRepositoriesFetchesIndexesConcurrentlyAndPreservesOrder(t *testing.T) {
	const repoCount = repositoryIndexConcurrency * 2
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "repos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	started := make(chan struct{}, repoCount)
	release := make(chan struct{})
	var active int32
	var maxActive int32
	indexBody := `[{"name":"Shared Extension","pkg":"eu.kanade.tachiyomi.extension.en.shared-%s","apk":"https://example.com/shared-%s.apk","lang":"en","version":"1.0"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&active, 1)
		for {
			observed := atomic.LoadInt32(&maxActive)
			if current <= observed || atomic.CompareAndSwapInt32(&maxActive, observed, current) {
				break
			}
		}
		started <- struct{}{}
		<-release
		atomic.AddInt32(&active, -1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, indexBody, r.URL.Query().Get("index"), r.URL.Query().Get("index"))
	}))
	defer srv.Close()

	q := sqlcgen.New(conn)
	s := New(conn, q, dir, dir)
	ctx := context.Background()
	for i := 0; i < repoCount; i++ {
		url := fmt.Sprintf("%s/repo-%d/index.pb?index=%d", srv.URL, i, i)
		if _, err := s.ensureRepository(ctx, url, fmt.Sprintf("Repo %d", i), "manga"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.getOrCreateSideloadRepo(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := q.ListRepositories(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var got []sqlcgen.Repository
	var syncErr error
	done := make(chan struct{})
	go func() {
		got, syncErr = s.SyncAllRepositories(ctx)
		close(done)
	}()

	for i := 0; i < repositoryIndexConcurrency; i++ {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("repository index fetches did not reach the configured concurrency")
		}
	}
	close(release)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("SyncAllRepositories did not finish after index requests were released")
	}
	if syncErr != nil {
		t.Fatalf("SyncAllRepositories returned an error: %v", syncErr)
	}
	if len(got) != len(before) {
		t.Fatalf("returned %d repositories, want %d", len(got), len(before))
	}
	for i := range before {
		if got[i].ID != before[i].ID || got[i].IndexUrl != before[i].IndexUrl {
			t.Fatalf("repository order changed at index %d: got id/url %d/%q, want %d/%q", i, got[i].ID, got[i].IndexUrl, before[i].ID, before[i].IndexUrl)
		}
	}
	if maximum := atomic.LoadInt32(&maxActive); maximum != repositoryIndexConcurrency {
		t.Fatalf("maximum concurrent index requests = %d, want %d", maximum, repositoryIndexConcurrency)
	}

	repoZeroURL := fmt.Sprintf("%s/repo-0/index.pb?index=0", srv.URL)
	repoZero, err := q.GetRepositoryByURL(ctx, repoZeroURL)
	if err != nil {
		t.Fatalf("get repository zero after sync: %v", err)
	}
	owner, err := q.GetExtensionByPackageName(ctx, "eu.kanade.tachiyomi.extension.en.shared-0")
	if err != nil {
		t.Fatalf("get extension after sync: %v", err)
	}
	if owner.RepositoryID != repoZero.ID {
		t.Fatalf("package owner = %d, want its publishing repository %d", owner.RepositoryID, repoZero.ID)
	}
}
