package sync

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/repository"
	sandboxv1 "tsunagu/backend/internal/sandbox/gen/sandbox/v1"
)

func openAtomicExtensionFixture(t *testing.T) (*Syncer, *sql.DB, *sqlcgen.Queries, context.Context, string) {
	t.Helper()
	root := t.TempDir()
	conn, err := db.Open(filepath.Join(root, "atomic-extension.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := context.Background()
	repoURL := "https://atomic-extension.example/index.min.json"
	repoKey, err := repository.RepositoryIdentityKey(repoURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx,
		"INSERT INTO repositories (id, index_url, name, repository_key) VALUES (1, ?, 'Atomic lifecycle', ?)",
		repoURL, repoKey,
	); err != nil {
		t.Fatal(err)
	}
	q := sqlcgen.New(conn)
	s := New(conn, q, filepath.Join(root, "cache"), filepath.Join(root, "media"))
	return s, conn, q, ctx, root
}

func seedAtomicExtension(t *testing.T, q *sqlcgen.Queries, ctx context.Context, apkURL string) sqlcgen.Extension {
	t.Helper()
	if _, err := q.UpsertExtension(ctx, sqlcgen.UpsertExtensionParams{
		RepositoryID: 1,
		PackageName:  "eu.example.atomic.reader",
		Name:         "Atomic Reader",
		Version:      "1.0",
		ContentType:  "manga",
		Lang:         "pt-br",
		ApkUrl:       apkURL,
	}); err != nil {
		t.Fatal(err)
	}
	ext, err := q.GetExtensionByPackageName(ctx, "eu.example.atomic.reader")
	if err != nil {
		t.Fatal(err)
	}
	return ext
}

func atomicLoadedSource(ext sqlcgen.Extension, sourceID int64) []*sandboxv1.Extension {
	return []*sandboxv1.Extension{{
		Id:             RuntimeExtensionBaseID(ext),
		SourceId:       sourceID,
		Name:           "Atomic Reader PT-BR",
		Lang:           "pt-BR",
		SupportsLatest: true,
	}}
}

func TestPrepareAndCommitExtensionArtifactKeepsOldVersionUntilRuntimeValidation(t *testing.T) {
	var version2Requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/reader-v2.apk":
			version2Requests++
			_, _ = w.Write([]byte("reader-v2-content"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	s, conn, q, ctx, root := openAtomicExtensionFixture(t)
	ext := seedAtomicExtension(t, q, ctx, server.URL+"/reader-v2.apk")

	oldPath := filepath.Join(root, "last-known-good.apk")
	if err := os.WriteFile(oldPath, []byte("reader-v1-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := q.MarkExtensionInstalled(ctx, sqlcgen.MarkExtensionInstalledParams{
		JarPath: sql.NullString{String: oldPath, Valid: true},
		ID:      ext.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "UPDATE extensions SET version = '2.0' WHERE id = ?", ext.ID); err != nil {
		t.Fatal(err)
	}

	prepared, err := s.PrepareExtensionArtifactByID(ctx, ext.ID)
	if err != nil {
		t.Fatalf("prepare update artifact: %v", err)
	}
	if !prepared.Previous.Installed || !prepared.Previous.JarPath.Valid || prepared.Previous.JarPath.String != oldPath {
		t.Fatalf("previous installation snapshot changed: %+v", prepared.Previous)
	}
	if !prepared.Extension.JarPath.Valid || prepared.Extension.JarPath.String == oldPath {
		t.Fatalf("candidate does not have a distinct staged artifact path: %+v", prepared.Extension)
	}
	current, err := q.GetExtension(ctx, ext.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !current.Installed || !current.JarPath.Valid || current.JarPath.String != oldPath {
		t.Fatalf("preparing update modified the working DB record: %+v", current)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("preparing update removed the working artifact: %v", err)
	}
	if version2Requests != 1 {
		t.Fatalf("requested candidate artifact %d times, want once", version2Requests)
	}

	updated, err := s.CommitExtensionArtifact(ctx, prepared, atomicLoadedSource(prepared.Extension, 22002))
	if err != nil {
		t.Fatalf("commit validated extension update: %v", err)
	}
	if !updated.Installed || !updated.InstalledVersion.Valid || updated.InstalledVersion.String != "2.0" {
		t.Fatalf("updated extension was not committed: %+v", updated)
	}
	if !updated.JarPath.Valid || updated.JarPath.String != prepared.Extension.JarPath.String {
		t.Fatalf("committed JarPath = %+v, want %q", updated.JarPath, prepared.Extension.JarPath.String)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old artifact should be removed only after successful commit; stat error=%v", err)
	}
	variant, err := q.GetExtensionSourceVariantByExtensionID(ctx, ext.ID, 22002)
	if err != nil {
		t.Fatalf("saved source variant: %v", err)
	}
	if !variant.Available || !variant.IsPreferred || variant.Lang != "pt-br" {
		t.Fatalf("committed source variant is incomplete: %+v", variant)
	}
}

func TestFailedAtomicExtensionCommitLeavesPreviousInstallAndVariantsUntouched(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("reader-v2-content"))
	}))
	defer server.Close()

	s, conn, q, ctx, root := openAtomicExtensionFixture(t)
	ext := seedAtomicExtension(t, q, ctx, server.URL+"/reader-v2.apk")
	oldPath := filepath.Join(root, "last-known-good.apk")
	if err := os.WriteFile(oldPath, []byte("reader-v1-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	installed, err := q.MarkExtensionInstalled(ctx, sqlcgen.MarkExtensionInstalledParams{
		JarPath: sql.NullString{String: oldPath, Valid: true},
		ID:      ext.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	oldVariant := sqlcgen.ExtensionSourceVariant{
		PackageName:    installed.PackageName,
		SourceID:       22002,
		ExtensionID:    sql.NullInt64{Int64: installed.ID, Valid: true},
		Name:           "Atomic Reader PT-BR",
		Lang:           "pt-br",
		ContentType:    "manga",
		SupportsLatest: true,
		IsPreferred:    true,
	}
	if err := q.UpsertExtensionSourceVariant(ctx, oldVariant); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "UPDATE extensions SET version = '2.0' WHERE id = ?", installed.ID); err != nil {
		t.Fatal(err)
	}

	prepared, err := s.PrepareExtensionArtifactByID(ctx, installed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.GetExtension(ctx, installed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "CREATE TRIGGER reject_atomic_variant BEFORE INSERT ON extension_source_variants WHEN NEW.source_id = 11001 BEGIN SELECT RAISE(ABORT, 'forced atomic lifecycle failure'); END"); err != nil {
		t.Fatal(err)
	}

	_, commitErr := s.CommitExtensionArtifact(ctx, prepared, []*sandboxv1.Extension{
		{Id: RuntimeExtensionBaseID(prepared.Extension), SourceId: 11001, Name: "Atomic Reader EN", Lang: "en"},
		{Id: RuntimeExtensionBaseID(prepared.Extension), SourceId: 22002, Name: "Atomic Reader PT-BR", Lang: "pt-BR"},
	})
	if commitErr == nil {
		t.Fatal("atomic extension commit succeeded despite a forced variant write failure")
	}

	current, err := q.GetExtension(ctx, installed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !current.Installed || !current.JarPath.Valid || current.JarPath.String != oldPath ||
		!current.InstalledVersion.Valid || current.InstalledVersion.String != "1.0" {
		t.Fatalf("failed atomic commit changed the working install: %+v", current)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("failed atomic commit removed the working artifact: %v", err)
	}
	variant, err := q.GetExtensionSourceVariantByExtensionID(ctx, installed.ID, 22002)
	if err != nil {
		t.Fatalf("old source variant should survive transaction rollback: %v", err)
	}
	if !variant.Available || !variant.IsPreferred || variant.Lang != "pt-br" {
		t.Fatalf("old source variant changed after rollback: %+v", variant)
	}
	if _, err := q.GetExtensionSourceVariantByExtensionID(ctx, installed.ID, 11001); err == nil {
		t.Fatal("failed transaction left a partial English variant")
	}
}
