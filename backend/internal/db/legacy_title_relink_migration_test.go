package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/repository"
)

func TestLegacyPackageOnlyTitleRelinkIsRemoved(t *testing.T) {
	db := openAt(t, filepath.Join(t.TempDir(), "legacy-title-relink.db"), "0040_require_source_package_provenance.sql")

	if got := scalar[int](t, db, `SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'trigger' AND name = 'title_sources_relink'`); got != 1 {
		t.Fatalf("fixture must contain the legacy package-only trigger before migration, got %d", got)
	}

	mustExec(t, db, `INSERT INTO repositories (id, index_url, name) VALUES
		(1, 'https://repo-a.example/index.min.json', 'Repository A'),
		(2, 'https://repo-b.example/index.min.json', 'Repository B')`)
	mustExec(t, db, `INSERT INTO media (id, extension_name, external_id, content_type, title) VALUES
		(1, 'Detached A', '/detached-a', 'manga', 'Detached source A'),
		(2, 'Detached B', '/detached-b', 'manga', 'Detached source B')`)
	mustExec(t, db, `INSERT INTO media_sources
		(id, media_id, kind, extension_name, package_name, external_id, title, priority, legacy_source_id)
	VALUES
		(101, 1, 'extension', 'Detached A', 'org.example.shared', '/detached-a', 'Detached source A', 0, 101),
		(102, 2, 'extension', 'Detached B', 'org.example.shared', '/detached-b', 'Detached source B', 0, 202)`)

	if err := migrate(db); err != nil {
		t.Fatalf("apply migrations including legacy-trigger removal: %v", err)
	}

	if got := scalar[int](t, db, `SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'trigger' AND name = 'title_sources_relink'`); got != 0 {
		t.Fatalf("legacy package-only trigger survived migration: %d", got)
	}

	repoBKey, err := repository.RepositoryIdentityKey("https://repo-b.example/index.min.json")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO extensions
		(id, repository_id, package_name, name, version, content_type, lang, apk_url, source_id)
	VALUES
		(20, 2, 'org.example.shared', 'Shared from B', '1', 'manga', 'pt-br',
		 'https://repo-b.example/shared.apk', 202)`)

	// Same package, but a different Source ID: the old trigger would have claimed
	// this source anyway. Its owner is not provable, so it must remain detached.
	if got := scalar[sql.NullInt64](t, db, "SELECT extension_id FROM media_sources WHERE id = 101"); got.Valid {
		t.Fatalf("source with mismatched Source ID was claimed by extension %d", got.Int64)
	}
	if got := scalar[sql.NullString](t, db, "SELECT repository_key FROM media_sources WHERE id = 101"); got.Valid {
		t.Fatalf("ambiguous source received guessed repository provenance %q", got.String)
	}

	// Exact Source ID can still be relinked by the newer provenance-aware triggers.
	if got := scalar[sql.NullInt64](t, db, "SELECT extension_id FROM media_sources WHERE id = 102"); !got.Valid || got.Int64 != 20 {
		t.Fatalf("exact source was not relinked to extension 20: %+v", got)
	}
	if got := scalar[string](t, db, "SELECT repository_key FROM media_sources WHERE id = 102"); got != repoBKey {
		t.Fatalf("exact source repository key = %q, want %q", got, repoBKey)
	}

	if err := migrate(db); err != nil {
		t.Fatalf("second migration pass must be idempotent: %v", err)
	}
	if got := scalar[int](t, db, "SELECT COUNT(*) FROM schema_migrations WHERE name = '0046_drop_legacy_package_only_title_relink.sql'"); got != 1 {
		t.Fatalf("migration recorded %d times, want exactly once", got)
	}
}
