package graph

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
)

func TestChaptersByStoredMediaSourceIDWhenExtensionUnavailable(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "stored-source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	ctx := context.Background()
	for _, query := range []string{
		`INSERT INTO repositories (id, index_url) VALUES (1, 'https://example.com/index.json')`,
		`INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url, installed)
			VALUES (1, 1, 'src.a', 'A', '1', 'manga', 'pt-br', 'a.apk', 1),
			       (2, 1, 'src.b', 'B', '1', 'manga', 'en', 'b.apk', 1)`,
		`INSERT INTO media (id, extension_id, external_id, content_type, title)
			VALUES (1, 1, '/a', 'manga', 'Shared title'),
			       (2, 1, '/other', 'manga', 'Other title')`,
		`INSERT INTO media_sources (id, media_id, kind, extension_id, package_name, external_id, priority)
			VALUES (1, 1, 'extension', 1, 'src.a', '/a', 0),
			       (2, 1, 'extension', 2, 'src.b', '/b', 1)`,
		`INSERT INTO chapters (id, media_id, source_id, external_id, number, source_order)
			VALUES (10, 1, 1, '/a/1', 1, 0),
			       (20, 1, 2, '/b/1', 1, 0),
			       (21, 1, 2, '/b/2', 2, 1)`,
		`UPDATE media_sources SET extension_id = NULL, extension_removed_at = CURRENT_TIMESTAMP WHERE id = 2`,
	} {
		if _, err := conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(conn)
	resolver := &queryResolver{&Resolver{DB: conn, Q: q}}
	// Simulate a database opened by a newer Moku build. These columns were
	// appended after the approved #28 schema; source readers must project only
	// the columns they understand instead of scanning SELECT *.
	for _, query := range []string{
		`ALTER TABLE media_sources ADD COLUMN repository_key TEXT`,
			`ALTER TABLE media_sources ADD COLUMN repository_name TEXT`,
	} {
		if _, err := conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	storedSource, err := q.GetMediaSourceByIdentity(ctx, sqlcgen.GetMediaSourceByIdentityParams{PackageName: "src.a", ExternalID: "/a"})
	if err != nil || storedSource.ID != 1 {
		t.Fatalf("GetMediaSourceByIdentity() = (%+v, %v), want source row 1 without forward-schema Scan errors", storedSource, err)
	}

	listedSources, err := q.ListSourcesOfTitles(ctx, []int64{1})
	if err != nil || len(listedSources) != 2 {
		t.Fatalf("ListSourcesOfTitles() = (%+v, %v), want two source rows without forward-schema Scan errors", listedSources, err)
	}

	_, err = q.UpdateMediaSourceListing(ctx, sqlcgen.UpdateMediaSourceListingParams{
		ExtensionID:   sql.NullInt64{Int64: 1, Valid: true},
		ExtensionName: "A",
		PackageName:   "src.a",
		Title:         "Updated title",
		ID:            1,
	})
	if err != nil {
		t.Fatalf("UpdateMediaSourceListing() failed against forward-added columns: %v", err)
	}

	createdSource, err := q.CreateMediaSource(ctx, sqlcgen.CreateMediaSourceParams{
		MediaID:       2,
		Kind:          "extension",
		ExtensionID:   sql.NullInt64{Int64: 1, Valid: true},
		ExtensionName: "A",
		PackageName:   "src.a",
		ExternalID:    "/popular-new",
		Title:         "Popular result",
		Priority:      0,
	})
	if err != nil || createdSource.ID == 0 {
		t.Fatalf("CreateMediaSource() failed against forward-added columns: (%+v, %v)", createdSource, err)
	}

	storedSourceRoute := "media-source-id:2"
	emptyExternalID := ""

	chapters, err := resolver.Chapters(ctx, "1", &storedSourceRoute, &emptyExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 || chapters[0].ID != "20" || chapters[1].ID != "21" {
		t.Fatalf("stored source chapters = %+v, want only chapters 20 and 21", chapters)
	}
	for _, chapter := range chapters {
		if chapter.SourceID != "2" {
			t.Fatalf("chapter %s source ID = %q, want exact stored source row 2", chapter.ID, chapter.SourceID)
		}
	}

	foreignMediaChapters, err := resolver.Chapters(ctx, "2", &storedSourceRoute, &emptyExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if len(foreignMediaChapters) != 0 {
		t.Fatalf("stored source route leaked chapters into another media: %+v", foreignMediaChapters)
	}
}
