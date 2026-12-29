package graph

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/api/graph/model"
	"tsunagu/backend/internal/sandbox"
	syncpkg "tsunagu/backend/internal/sync"
)

func TestInstalledExtensionsDoesNotWaitForSandboxStartup(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "installed.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	for _, statement := range []string{
		`INSERT INTO repositories (id, index_url, name) VALUES (1, 'https://example.invalid/index.json', 'Test')`,
		`INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url, installed, source_id)
			VALUES (1, 1, 'eu.kanade.tachiyomi.extension.en.reader', 'Reader', '1.0', 'manga', 'en', 'https://example.invalid/reader.apk', TRUE, 12345)`,
	} {
		if _, err := conn.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(conn)
	if err := q.UpsertExtensionSourceVariant(context.Background(), sqlcgen.ExtensionSourceVariant{
		PackageName: "eu.kanade.tachiyomi.extension.en.reader",
		SourceID: 12345,
		ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
		Name: "Reader",
		Lang: "en",
		ContentType: "manga",
		Available: true,
		IsPreferred: true,
	}); err != nil {
		t.Fatal(err)
	}
	sy := syncpkg.New(conn, q, dir, dir)
	sc := sandbox.NewSupervised(sandbox.SupervisedConfig{
		Addr: "127.0.0.1:1",
		External: true,
	})
	defer sc.Shutdown()

	resolver := &Resolver{Sy: sy, Sc: sc, Q: q, MediaDir: dir}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := time.Now()
	installed, err := resolver.Query().InstalledExtensions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].Name != "Reader" {
		t.Fatalf("installed extensions = %+v, want the persisted Reader entry", installed)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("InstalledExtensions waited %s for a sandbox that was not ready", elapsed)
	}
	if sc.ReadyClient() != nil {
		t.Fatal("test unexpectedly started the sandbox")
	}
}

func TestInstalledExtensionsAndResolverIgnoreUnavailableVariants(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "variant-availability.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name)
		VALUES (1, 'https://example.invalid/multilang/index.json', 'Test')
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO extensions
			(id, repository_id, package_name, name, version, content_type, lang, apk_url, installed, enabled, source_id)
		VALUES (1, 1, 'eu.kanade.tachiyomi.extension.multilang.reader',
		        'Multi-language Reader', '1.0', 'manga', 'en',
		        'https://example.invalid/reader.apk', TRUE, TRUE, 101)
	`); err != nil {
		t.Fatal(err)
	}

	q := sqlcgen.New(conn)
	for _, variant := range []sqlcgen.ExtensionSourceVariant{
		{
			PackageName: "eu.kanade.tachiyomi.extension.multilang.reader",
			SourceID: 101,
			ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
			Name: "Multi-language Reader",
			Lang: "en",
			ContentType: "manga",
			IsPreferred: true,
			Available: true,
		},
		{
			PackageName: "eu.kanade.tachiyomi.extension.multilang.reader",
			SourceID: 202,
			ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
			Name: "Multi-language Reader",
			Lang: "pt-BR",
			ContentType: "manga",
			IsPreferred: false,
			Available: true,
		},
	} {
		if err := q.UpsertExtensionSourceVariant(ctx, variant); err != nil {
			t.Fatalf("upsert source variant %d: %v", variant.SourceID, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `
		UPDATE extension_source_variants
		SET available = FALSE
		WHERE extension_id = 1 AND source_id = 202
	`); err != nil {
		t.Fatal(err)
	}

	sy := syncpkg.New(conn, q, dir, dir)
	sc := sandbox.NewSupervised(sandbox.SupervisedConfig{
		Addr: "127.0.0.1:1",
		External: true,
	})
	defer sc.Shutdown()
	resolver := &Resolver{Sy: sy, Sc: sc, Q: q, MediaDir: dir}

	installed, err := resolver.Query().InstalledExtensions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].ID != "1" || installed[0].Lang != "en" {
		t.Fatalf("installed extension variants = %+v, want only the available preferred EN variant", installed)
	}
	if _, err := resolver.resolveExtension(ctx, "1@202"); err == nil {
		t.Fatal("unavailable PT-BR variant was resolved for a stale source ID")
	}
	if resolved, err := resolver.resolveExtension(ctx, "1"); err != nil || resolved.SourceID != 101 {
		t.Fatalf("preferred available variant resolution = %+v, %v", resolved, err)
	}
}


func TestInstalledExtensionsExposeRuntimeLanguageVariantsWithExactSourceIDs(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "xcomic-variants.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO repositories (id, index_url, name)
		VALUES (1, 'https://xcomic.invalid/index.json', 'X Comic')
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO extensions
			(id, repository_id, package_name, name, version, content_type, lang, apk_url, installed, enabled, source_id)
		VALUES (1, 1, 'eu.example.xcomic', 'X Comic', '1.0', 'manga', 'en',
		        'https://xcomic.invalid/xcomic.apk', TRUE, TRUE, 11001)
	`); err != nil {
		t.Fatal(err)
	}

	q := sqlcgen.New(conn)
	variants := []sqlcgen.ExtensionSourceVariant{
		{
			PackageName: "eu.example.xcomic",
			SourceID: 11001,
			ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
			Name: "X Comic",
			Lang: "en",
			ContentType: "manga",
			Available: true,
			IsPreferred: true,
		},
		{
			PackageName: "eu.example.xcomic",
			SourceID: 22002,
			ExtensionID: sql.NullInt64{Int64: 1, Valid: true},
			Name: "X Comic Português",
			Lang: "pt-br",
			ContentType: "manga",
			Available: true,
			IsPreferred: false,
		},
	}
	for _, variant := range variants {
		if err := q.UpsertExtensionSourceVariant(ctx, variant); err != nil {
			t.Fatalf("upsert runtime source variant %d: %v", variant.SourceID, err)
		}
	}

	sy := syncpkg.New(conn, q, dir, dir)
	resolver := &Resolver{Sy: sy, Q: q, MediaDir: dir}
	installed, err := resolver.Query().InstalledExtensions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 {
		t.Fatalf("installed source variants = %+v; want separate EN and PT-BR entries", installed)
	}
	byID := make(map[string]*model.Extension, len(installed))
	for _, item := range installed {
		byID[item.ID] = item
	}
	// The preferred source preserves the pre-existing row ID for compatibility;
	// non-default language variants get their exact @Source.id suffix.
	english := byID["1"]
	portuguese := byID["1@22002"]
	if english == nil || english.Lang != "en" {
		t.Fatalf("English source entry = %+v; want compatibility ID 1 with lang en", english)
	}
	if portuguese == nil || portuguese.Lang != "pt-br" || portuguese.Name != "X Comic Português" {
		t.Fatalf("Portuguese source entry = %+v; want ID 1@22002, pt-br, runtime Source.name", portuguese)
	}

	resolved, err := resolver.resolveExtension(ctx, "1@22002")
	if err != nil {
		t.Fatalf("resolve explicit PT-BR source ID: %v", err)
	}
	if resolved.SourceID != 22002 || resolved.Lang != "pt-br" {
		t.Fatalf("resolved PT-BR source = ID %d lang %q; want ID 22002 lang pt-br", resolved.SourceID, resolved.Lang)
	}
}
