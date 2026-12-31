package sync

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/repository"
	sandboxv1 "tsunagu/backend/internal/sandbox/gen/sandbox/v1"
)

func TestExtensionSourceVariantAvailabilityIsScopedToLocalExtensionRow(t *testing.T) {
	root := t.TempDir()
	conn, err := db.Open(filepath.Join(root, "variants.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := context.Background()
	repoAKey, err := repository.RepositoryIdentityKey("https://repo-a.invalid/index.json")
	if err != nil {
		t.Fatal(err)
	}
	repoBKey, err := repository.RepositoryIdentityKey("https://repo-b.invalid/index.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name, repository_key)
		VALUES (1, 'https://repo-a.invalid/index.json', 'Repo A', ?),
		       (2, 'https://repo-b.invalid/index.json', 'Repo B', ?)
	`, repoAKey, repoBKey); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		id  int64
		pkg string
	}{
		{1, "eu.example.reader.a"},
		{2, "eu.example.reader.b"},
	} {
		if _, err := conn.ExecContext(ctx, `
			INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url)
			VALUES (?, ?, ?, ?, '1.0', 'manga', 'en', 'https://example.invalid/reader.apk')
		`, row.id, row.id, row.pkg, row.pkg); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(conn)
	for _, row := range []struct {
		id  int64
		pkg string
	}{
		{1, "eu.example.reader.a"},
		{2, "eu.example.reader.b"},
	} {
		err := q.UpsertExtensionSourceVariant(ctx, sqlcgen.ExtensionSourceVariant{
			PackageName: row.pkg,
			SourceID:    123,
			ExtensionID: sql.NullInt64{Int64: row.id, Valid: true},
			Name:        row.pkg,
			Lang:        "en",
			ContentType: "manga",
			IsPreferred: true,
			Available: true,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	if err := q.MarkExtensionSourceVariantsUnavailableByExtensionID(ctx, 1); err != nil {
		t.Fatal(err)
	}
	rowOne, err := q.GetExtensionSourceVariantByExtensionID(ctx, 1, 123)
	if err != nil {
		t.Fatalf("row 1 metadata should remain available for display: %v", err)
	}
	if !rowOne.ExtensionID.Valid || rowOne.ExtensionID.Int64 != 1 || rowOne.IsPreferred {
		t.Fatalf("row 1 unavailable metadata lost its owner/preference state: %+v", rowOne)
	}
	remaining, err := q.GetExtensionSourceVariantByExtensionID(ctx, 2, 123)
	if err != nil {
		t.Fatalf("row 2 variant lookup: %v", err)
	}
	if !remaining.ExtensionID.Valid || remaining.ExtensionID.Int64 != 2 {
		t.Fatalf("row 2 variant was affected by row 1 refresh: %+v", remaining)
	}

	var rowOneAvailable, rowTwoAvailable, rowOneCount, rowTwoCount int
	if err := conn.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(MAX(available), 0) FROM extension_source_variants WHERE extension_id = 1 AND package_name = 'eu.example.reader.a'",
	).Scan(&rowOneCount, &rowOneAvailable); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(MAX(available), 0) FROM extension_source_variants WHERE extension_id = 2 AND package_name = 'eu.example.reader.b'",
	).Scan(&rowTwoCount, &rowTwoAvailable); err != nil {
		t.Fatal(err)
	}
	if rowOneCount != 1 || rowOneAvailable != 0 || rowTwoCount != 1 || rowTwoAvailable != 1 {
		t.Fatalf("variant availability after row 1 refresh: row1=(%d,%d) row2=(%d,%d), want (1,0)/(1,1)",
			rowOneCount, rowOneAvailable, rowTwoCount, rowTwoAvailable)
	}

	s := New(conn, q, filepath.Join(root, "cache"), filepath.Join(root, "media"))
	staleSource := sqlcgen.MediaSource{
		Kind: "extension",
		ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
		LegacySourceID: sql.NullInt64{Int64: 123, Valid: true},
	}
	if _, _, err := s.extensionForMediaSource(ctx, staleSource); err == nil {
		t.Fatal("library refresh accepted a source variant marked unavailable")
	}
	staleExtension, err := q.GetExtension(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveMediaForExtension(ctx, nil, staleExtension, 123, "/stale-entry", false); err == nil {
		t.Fatal("media resolution accepted a source variant marked unavailable")
	}
}


func TestLegacySourceDetailsRefreshOnlyForMissingVariantIdentity(t *testing.T) {
	legacy := sqlcgen.MediaSource{Kind: "extension"}
	if !legacySourceNeedsVariantDetailsRefresh(legacy, 22002, 11001) {
		t.Fatal("legacy source with an explicit variant must refresh and bind its listing")
	}
	if legacySourceNeedsVariantDetailsRefresh(legacy, 11001, 11001) {
		t.Fatal("the library's initial default-language resolve must leave room for the UI to select its preferred variant")
	}
	identified := legacy
	identified.LegacySourceID = sql.NullInt64{Int64: 22002, Valid: true}
	if legacySourceNeedsVariantDetailsRefresh(identified, 22002, 11001) {
		t.Fatal("an already identified variant must not refresh details on every open")
	}
	local := legacy
	local.Kind = "local"
	if legacySourceNeedsVariantDetailsRefresh(local, 22002, 11001) {
		t.Fatal("local sources cannot be rebound to extension variants")
	}
}



func TestPersistExtensionVariantsReturnsWriteFailureAndRollsBackPreviousMetadata(t *testing.T) {
	root := t.TempDir()
	conn, err := db.Open(filepath.Join(root, "variant-write-failure.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := context.Background()
	repoKey, err := repository.RepositoryIdentityKey("https://variant-write-failure.invalid/index.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name, repository_key)
		VALUES (1, 'https://variant-write-failure.invalid/index.json', 'Variant Failure', ?)
	`, repoKey); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url)
		VALUES (1, 1, 'eu.example.variantfailure', 'Variant Failure', '1.0', 'manga', 'pt-br', 'https://variant-write-failure.invalid/reader.apk')
	`); err != nil {
		t.Fatal(err)
	}

	q := sqlcgen.New(conn)
	ext, err := q.GetExtension(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := New(conn, q, filepath.Join(root, "cache"), filepath.Join(root, "media"))

	initial, err := s.PersistExtensionVariants(ctx, ext, []*sandboxv1.Extension{
		{Id: RuntimeExtensionBaseID(ext), SourceId: 22002, Name: "Reader PT-BR", Lang: "pt-BR", SupportsLatest: true},
	})
	if err != nil {
		t.Fatalf("persist initial Portuguese variant: %v", err)
	}
	if initial.SourceID != 22002 || initial.Lang != "pt-br" {
		t.Fatalf("initial selected variant = source %d / %q, want 22002 / pt-br", initial.SourceID, initial.Lang)
	}

	if _, err := conn.ExecContext(ctx, `
		CREATE TRIGGER reject_english_variant
		BEFORE INSERT ON extension_source_variants
		WHEN NEW.source_id = 11001
		BEGIN
			SELECT RAISE(ABORT, 'forced source variant persistence failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	_, persistErr := s.PersistExtensionVariants(ctx, initial, []*sandboxv1.Extension{
		{Id: RuntimeExtensionBaseID(initial), SourceId: 11001, Name: "Reader EN", Lang: "en", SupportsLatest: true},
		{Id: RuntimeExtensionBaseID(initial), SourceId: 22002, Name: "Reader PT-BR", Lang: "pt-BR", SupportsLatest: true},
	})
	if persistErr == nil {
		t.Fatal("source variant persistence failure was reported as success")
	}

	current, err := q.GetExtension(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if current.SourceID != 22002 || current.Lang != "pt-br" {
		t.Fatalf("failed persistence changed preferred extension identity: source=%d lang=%q", current.SourceID, current.Lang)
	}
	portuguese, err := q.GetExtensionSourceVariantByExtensionID(ctx, 1, 22002)
	if err != nil {
		t.Fatalf("previous Portuguese source should remain readable after rollback: %v", err)
	}
	if !portuguese.Available || !portuguese.IsPreferred || portuguese.Lang != "pt-br" {
		t.Fatalf("previous Portuguese source changed after rollback: %+v", portuguese)
	}
	if _, err := q.GetExtensionSourceVariantByExtensionID(ctx, 1, 11001); err == nil {
		t.Fatal("failed English source write left a partial variant row")
	}
}

func TestPersistExtensionVariantsAllowsNovelRuntimeWithoutSourceIDs(t *testing.T) {
	root := t.TempDir()
	conn, err := db.Open(filepath.Join(root, "novel-variant-free.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := context.Background()
	repoKey, err := repository.RepositoryIdentityKey("https://novel-variant-free.invalid/index.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name, repository_key)
		VALUES (1, 'https://novel-variant-free.invalid/index.json', 'Novel Source', ?)
	`, repoKey); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url)
		VALUES (1, 1, 'eu.example.novel', 'Novel', '1.0', 'novel', 'en', '')
	`); err != nil {
		t.Fatal(err)
	}
	q := sqlcgen.New(conn)
	ext, err := q.GetExtension(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := New(conn, q, filepath.Join(root, "cache"), filepath.Join(root, "media"))
	updated, err := s.PersistExtensionVariants(ctx, ext, []*sandboxv1.Extension{
		{Id: RuntimeExtensionBaseID(ext), SourceId: 0, Name: "Novel", Lang: "en"},
	})
	if err != nil {
		t.Fatalf("novel extension without Tachiyomi Source IDs should remain valid: %v", err)
	}
	if updated.ID != ext.ID || updated.ContentType != "novel" {
		t.Fatalf("novel extension changed unexpectedly: %+v", updated)
	}
}

func TestPersistExtensionVariantsUsesRuntimeLanguageAsPreferredExtensionLanguage(t *testing.T) {
	root := t.TempDir()
	conn, err := db.Open(filepath.Join(root, "runtime-language.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := context.Background()
	repoKey, err := repository.RepositoryIdentityKey("https://xcomic.invalid/index.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name, repository_key)
		VALUES (1, 'https://xcomic.invalid/index.json', 'X Comic', ?)
	`, repoKey); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url)
		VALUES (1, 1, 'eu.example.xcomic', 'X Comic', '1.0', 'manga', 'pt-br', 'https://xcomic.invalid/xcomic.apk')
	`); err != nil {
		t.Fatal(err)
	}

	q := sqlcgen.New(conn)
	ext, err := q.GetExtension(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := New(conn, q, filepath.Join(root, "cache"), filepath.Join(root, "media"))
	updated, err := s.PersistExtensionVariants(ctx, ext, []*sandboxv1.Extension{
		{Id: RuntimeExtensionBaseID(ext), SourceId: 11001, Name: "X Comic", Lang: "en", SupportsLatest: true},
		{Id: RuntimeExtensionBaseID(ext), SourceId: 22002, Name: "X Comic Português", Lang: "pt-BR", SupportsLatest: true},
	})
	if err != nil {
		t.Fatalf("persist source variants: %v", err)
	}

	if updated.Lang != "en" {
		t.Fatalf("parent extension language = %q; want runtime-preferred language en", updated.Lang)
	}
	if updated.SourceID != 11001 {
		t.Fatalf("preferred source ID = %d; want English runtime source 11001", updated.SourceID)
	}
	portuguese, err := q.GetExtensionSourceVariantByExtensionID(ctx, 1, 22002)
	if err != nil {
		t.Fatal(err)
	}
	if portuguese.Lang != "pt-br" || portuguese.Name != "X Comic Português" || portuguese.IsPreferred {
		t.Fatalf("Portuguese source metadata = lang:%q name:%q preferred:%v; want pt-br / source name / false",
			portuguese.Lang, portuguese.Name, portuguese.IsPreferred)
	}
	english, err := q.GetExtensionSourceVariantByExtensionID(ctx, 1, 11001)
	if err != nil {
		t.Fatal(err)
	}
	if english.Lang != "en" || !english.IsPreferred {
		t.Fatalf("English source metadata = lang:%q preferred:%v; want en / true", english.Lang, english.IsPreferred)
	}
}
