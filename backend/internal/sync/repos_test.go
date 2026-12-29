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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	q := sqlcgen.New(conn)
	s := New(conn, q, dir, dir)
	ctx := context.Background()
	repoA, err := s.ensureRepository(ctx, "https://a/index.min.json", "A", "manga")
	if err != nil {
		t.Fatal(err)
	}
	repoB, err := s.ensureRepository(ctx, "https://b/index.min.json", "B", "manga")
	if err != nil {
		t.Fatal(err)
	}
	pkg := "eu.kanade.tachiyomi.extension.en.x"
	index := func(apk string) []repository.ParsedExtension {
		return []repository.ParsedExtension{{PackageName: pkg, Name: "X", VersionName: "1", Lang: "en", ApkURL: apk}}
	}

	if err := s.applyRepoIndex(ctx, repoA.ID, index("https://a/x.apk")); err != nil {
		t.Fatal(err)
	}
	if err := s.applyRepoIndex(ctx, repoB.ID, index("https://b/x.apk")); !errors.Is(err, ErrExtensionPackageOwnedByAnotherRepository) {
		t.Fatalf("second repository package collision error = %v, want explicit ownership conflict", err)
	}
	ext, err := q.GetExtensionByPackageName(ctx, pkg)
	if err != nil || ext.RepositoryID != repoA.ID || ext.ApkUrl != "https://a/x.apk" {
		t.Fatalf("mirror overwrote the owning repo's row: %+v %v", ext, err)
	}

	if _, err := conn.Exec(`UPDATE extensions SET installed = TRUE, installed_version = '1' WHERE id = ?`, ext.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRepository(ctx, repoA.ID); err != nil {
		t.Fatal(err)
	}
	ext, err = q.GetExtensionByPackageName(ctx, pkg)
	if err != nil || ext.RepositoryID != repoA.ID || !ext.Installed {
		t.Fatalf("archiving changed installed extension ownership/state: %+v %v", ext, err)
	}

	// A still-active mirror must not silently take over an extension whose source
	// repository was archived. Re-link/reinstall belongs to a later explicit step.
	if err := s.applyRepoIndex(ctx, repoB.ID, index("https://b/updated.apk")); !errors.Is(err, ErrExtensionPackageOwnedByAnotherRepository) {
		t.Fatalf("archived-owner conflict error = %v, want explicit ownership conflict", err)
	}
	ext, err = q.GetExtensionByPackageName(ctx, pkg)
	if err != nil || ext.RepositoryID != repoA.ID || ext.ApkUrl != "https://a/x.apk" || !ext.Installed {
		t.Fatalf("active mirror silently took over an archived repository's extension: %+v %v", ext, err)
	}
	if active, err := q.ListExtensionsByRepository(ctx, repoA.ID); err != nil || len(active) != 0 {
		t.Fatalf("archived repository still exposed catalog entries: %d, %v", len(active), err)
	}
}

func TestApplyRepoIndexReportsPackageConflictAndPreservesExistingOwner(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "repository-package-conflict.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	q := sqlcgen.New(conn)
	s := New(conn, q, dir, dir)
	ctx := context.Background()

	repoA, err := s.ensureRepository(ctx, "https://conflict-a.example/index.min.json", "A", "manga")
	if err != nil {
		t.Fatal(err)
	}
	repoB, err := s.ensureRepository(ctx, "https://conflict-b.example/index.min.json", "B", "manga")
	if err != nil {
		t.Fatal(err)
	}

	const sharedPackage = "org.example.shared.reader"
	const repoBOnlyPackage = "org.example.repo-b.only"
	if err := s.applyRepoIndex(ctx, repoA.ID, []repository.ParsedExtension{{
		PackageName: sharedPackage, Name: "Reader A", VersionName: "1.0",
		Lang: "en", ApkURL: "https://conflict-a.example/reader.apk",
	}}); err != nil {
		t.Fatal(err)
	}

	err = s.applyRepoIndex(ctx, repoB.ID, []repository.ParsedExtension{
		{PackageName: sharedPackage, Name: "Reader B", VersionName: "2.0", Lang: "pt-br", ApkURL: "https://conflict-b.example/reader.apk"},
		{PackageName: repoBOnlyPackage, Name: "B-only", VersionName: "1.0", Lang: "en", ApkURL: "https://conflict-b.example/only.apk"},
	})
	if !errors.Is(err, ErrExtensionPackageOwnedByAnotherRepository) {
		t.Fatalf("repository B sync error = %v, want package ownership conflict", err)
	}
	if !strings.Contains(err.Error(), sharedPackage) {
		t.Fatalf("conflict error does not identify package %q: %v", sharedPackage, err)
	}

	shared, err := q.GetExtensionByPackageName(ctx, sharedPackage)
	if err != nil {
		t.Fatal(err)
	}
	if shared.RepositoryID != repoA.ID || shared.Name != "Reader A" || shared.ApkUrl != "https://conflict-a.example/reader.apk" {
		t.Fatalf("conflicting repository replaced existing owner: %+v", shared)
	}
	bOnly, err := q.GetExtensionByPackageName(ctx, repoBOnlyPackage)
	if err != nil {
		t.Fatalf("non-conflicting entry from partial index was not retained: %v", err)
	}
	if bOnly.RepositoryID != repoB.ID {
		t.Fatalf("non-conflicting entry belongs to repository %d, want %d", bOnly.RepositoryID, repoB.ID)
	}

	var lastSynced sql.NullTime
	if err := conn.QueryRowContext(ctx, "SELECT last_synced_at FROM repositories WHERE id = ?", repoB.ID).Scan(&lastSynced); err != nil {
		t.Fatal(err)
	}
	if lastSynced.Valid {
		t.Fatalf("repository with an unhandled package conflict was marked synced at %v", lastSynced.Time)
	}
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
