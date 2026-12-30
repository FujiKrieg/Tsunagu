package graph

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
	syncpkg "tsunagu/backend/internal/sync"
)

// A client that reads a title through one of its sources (Moku on Android reads through extensions on
// the phone) asks for that source's chapters and progress, not the title's chapter list.
func TestChaptersAndProgressOfOneSource(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO repositories (id, index_url) VALUES (1, 'https://example.com/index.json')`,
		`INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url, installed)
			VALUES (1, 1, 'src.a', 'A', '1', 'manga', 'en', 'a.apk', 1), (2, 1, 'src.b', 'B', '1', 'manga', 'en', 'b.apk', 1)`,
		`INSERT INTO media (id, extension_id, external_id, content_type, title) VALUES (1, 1, '/a', 'manga', 'T')`,
		`INSERT INTO media_sources (id, media_id, extension_id, package_name, external_id, priority)
			VALUES (1, 1, 1, 'src.a', '/a', 0), (2, 1, 2, 'src.b', '/b', 1)`,
		`INSERT INTO chapters (id, media_id, source_id, external_id, number, source_order)
			VALUES (10, 1, 1, '/a/1', 1, 0), (20, 1, 2, '/b/1', 1, 0), (21, 1, 2, '/b/2', 2, 1)`,
		// Read on source a's chapter 1, and on source b's chapter 2 (read through b on a phone).
		`INSERT INTO reading_progress (media_id, chapter_id, progress, completed) VALUES (1, 10, 1, 1), (1, 21, 1, 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	q := sqlcgen.New(conn)
	r := &queryResolver{&Resolver{DB: conn, Q: q}}
	b, entry := "src.b", "/b"

	title, err := r.Chapters(ctx, "1", nil, nil)
	if err != nil || len(title) != 1 || title[0].ExternalID != "/a/1" {
		t.Fatalf("title chapter list (the active source's): %+v %v", title, err)
	}
	onB, err := r.Chapters(ctx, "1", &b, &entry)
	if err != nil || len(onB) != 2 || onB[0].ExternalID != "/b/1" || onB[0].SourceID != "2" {
		t.Fatalf("source b's chapters: %+v %v", onB, err)
	}
	progress, err := r.ReadingProgress(ctx, "1", &b, &entry)
	if err != nil || len(progress) != 1 || progress[0].ChapterID != "21" || !progress[0].Completed {
		t.Fatalf("source b's progress: %+v %v", progress, err)
	}
	onTitle, err := r.ReadingProgress(ctx, "1", nil, nil)
	if err != nil || len(onTitle) != 1 || onTitle[0].ChapterID != "10" {
		t.Fatalf("title progress (the active source's): %+v %v", onTitle, err)
	}
	other := "/not-this-title"
	if got, err := r.Chapters(ctx, "1", &b, &other); err != nil || len(got) != 0 {
		t.Fatalf("an entry that isn't a source of the title: %+v %v", got, err)
	}
}


type splitCoverQueueRecorder struct {
	ids []int64
}

func (r *splitCoverQueueRecorder) Queue(id int64) {
	r.ids = append(r.ids, id)
}

// Splitting a source inherits the source title's library state. When that
// source is saved, the new title must enter the durable cover warmup queue.
func TestSplitMediaSourceQueuesCoverOnlyForSavedSplitTitle(t *testing.T) {
	for _, saved := range []bool{true, false} {
		name := "not-in-library"
		if saved {
			name = "in-library"
		}
		t.Run(name, func(t *testing.T) {
			conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			ctx := context.Background()
			statements := []struct {
				query string
				args  []any
			}{
				{query: `INSERT INTO repositories (id, index_url) VALUES (1, 'https://example.com/index.json')`},
				{query: `INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url, installed)
					VALUES (1, 1, 'src.a', 'A', '1', 'manga', 'en', 'a.apk', 1),
					       (2, 1, 'src.b', 'B', '1', 'manga', 'en', 'b.apk', 1)`},
				{query: `INSERT INTO media (id, extension_id, extension_name, external_id, content_type, title, added_at)
					VALUES (1, 1, 'A', '/a', 'manga', 'A and B', CASE WHEN ? THEN CURRENT_TIMESTAMP END)`, args: []any{saved}},
				{query: `INSERT INTO media_sources
					(id, media_id, kind, extension_id, extension_name, package_name, external_id, title, cover_url, priority)
					VALUES (1, 1, 'extension', 1, 'A', 'src.a', '/a', 'Source A', 'https://covers.invalid/a.jpg', 0),
					       (2, 1, 'extension', 2, 'B', 'src.b', '/b', 'Source B', 'https://covers.invalid/b.jpg', 1)`},
			}
			for _, statement := range statements {
				if _, err := conn.ExecContext(ctx, statement.query, statement.args...); err != nil {
					t.Fatal(err)
				}
			}

			q := sqlcgen.New(conn)
			queue := &splitCoverQueueRecorder{}
			syncer := syncpkg.New(conn, q, t.TempDir(), t.TempDir())
			mutation := &mutationResolver{&Resolver{
				Sy:          syncer,
				Q:           q,
				CoverWarmer: queue,
			}}

			result, err := mutation.SplitMediaSource(ctx, "2")
			if err != nil {
				t.Fatal(err)
			}
			splitID, err := parseID(result.ID)
			if err != nil {
				t.Fatal(err)
			}
			split, err := q.GetMedia(ctx, splitID)
			if err != nil {
				t.Fatal(err)
			}
			if split.AddedAt.Valid != saved {
				t.Fatalf("split title saved state = %v, want %v", split.AddedAt.Valid, saved)
			}
			if saved {
				if len(queue.ids) != 2 || queue.ids[0] != 1 || queue.ids[1] != splitID {
					t.Fatalf("queued cover IDs = %v, want original title 1 and split title %d", queue.ids, splitID)
				}
			} else if len(queue.ids) != 0 {
				t.Fatalf("unsaved split title unexpectedly queued cover IDs %v", queue.ids)
			}
		})
	}
}


func TestQueueAllLibraryCoversOnlySavedMediaWithCoverCandidates(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	ctx := context.Background()
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO media (id, extension_name, external_id, content_type, title, added_at, cover_path)
		VALUES
			(1, 'Tracker', 'saved-with-cover', 'manga', 'Saved with cover', CURRENT_TIMESTAMP, 'https://covers.invalid/one.jpg'),
			(2, 'Tracker', 'saved-without-cover', 'manga', 'Saved without cover', CURRENT_TIMESTAMP, NULL),
			(3, 'Tracker', 'not-saved-with-cover', 'manga', 'Not saved with cover', NULL, 'https://covers.invalid/three.jpg')
	`); err != nil {
		t.Fatal(err)
	}

	queue := &splitCoverQueueRecorder{}
	r := &Resolver{DB: conn, CoverWarmer: queue}
	if err := r.queueAllLibraryCovers(ctx); err != nil {
		t.Fatal(err)
	}
	if len(queue.ids) != 1 || queue.ids[0] != 1 {
		t.Fatalf("queued cover IDs = %v, want only saved title 1 with a cover candidate", queue.ids)
	}
}


// Merging a saved title into an unsaved destination transfers its library date
// to the destination; the surviving title must then enter cover warmup.
func TestMergeMediaQueuesCoverWhenSavedTitleIsMerged(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO repositories (id, index_url) VALUES (1, 'https://example.com/index.json')`,
		`INSERT INTO extensions (id, repository_id, package_name, name, version, content_type, lang, apk_url, installed)
			VALUES (1, 1, 'src.a', 'A', '1', 'manga', 'en', 'a.apk', 1),
			       (2, 1, 'src.b', 'B', '1', 'manga', 'en', 'b.apk', 1)`,
		`INSERT INTO media (id, extension_id, extension_name, external_id, content_type, title)
			VALUES (1, 1, 'A', '/a', 'manga', 'Destination'),
			       (2, 2, 'B', '/b', 'manga', 'Saved source')`,
		`INSERT INTO media_sources
			(id, media_id, kind, extension_id, extension_name, package_name, external_id, title, priority)
			VALUES (1, 1, 'extension', 1, 'A', 'src.a', '/a', 'Destination', 0),
			       (2, 2, 'extension', 2, 'B', 'src.b', '/b', 'Saved source', 0)`,
		`UPDATE media SET added_at = CURRENT_TIMESTAMP WHERE id = 2`,
	} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(conn)
	queue := &splitCoverQueueRecorder{}
	syncer := syncpkg.New(conn, q, t.TempDir(), t.TempDir())
	mutation := &mutationResolver{&Resolver{
		Sy:          syncer,
		Q:           q,
		CoverWarmer: queue,
	}}

	result, err := mutation.MergeMedia(ctx, "1", "2", nil)
	if err != nil {
		t.Fatal(err)
	}
	targetID, err := parseID(result.ID)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := q.GetMedia(ctx, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if targetID != 1 || !merged.AddedAt.Valid {
		t.Fatalf("merged target id=%d added_at=%v, want target 1 saved in Library", targetID, merged.AddedAt.Valid)
	}
	if len(queue.ids) != 1 || queue.ids[0] != targetID {
		t.Fatalf("queued cover IDs = %v, want [%d]", queue.ids, targetID)
	}
	if _, err := q.GetMedia(ctx, 2); err == nil {
		t.Fatal("merged source title still exists")
	}
}


func TestRefreshLibraryCoverInvalidatesSavedCacheBeforeQueue(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	coverPath := filepath.Join(t.TempDir(), "old-cover.jpg")
	if err := os.WriteFile(coverPath, []byte("old cover"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO media (id, extension_name, external_id, content_type, title, added_at, cover_path, cover_local_path)
		VALUES (1, 'A', '/a', 'manga', 'Title', CURRENT_TIMESTAMP, 'https://covers.invalid/new.jpg', ?)
	`, coverPath); err != nil {
		t.Fatal(err)
	}

	queue := &splitCoverQueueRecorder{}
	q := sqlcgen.New(conn)
	r := &Resolver{Q: q, CoverWarmer: queue}
	if err := r.refreshLibraryCover(ctx, 1); err != nil {
		t.Fatal(err)
	}
	media, err := q.GetMedia(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if media.CoverLocalPath.Valid && media.CoverLocalPath.String != "" {
		t.Fatalf("stale local cover path remains: %q", media.CoverLocalPath.String)
	}
	if _, err := os.Stat(coverPath); !os.IsNotExist(err) {
		t.Fatalf("obsolete local cover file still exists (stat err=%v)", err)
	}
	if len(queue.ids) != 1 || queue.ids[0] != 1 {
		t.Fatalf("queued cover IDs = %v, want [1]", queue.ids)
	}
}

// A stored source's chapter inventory remains readable by its database row ID
// even after its extension has been detached. The lookup must not use another
// source of the same title and must not leak chapters to a different media ID.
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
		`INSERT INTO media_sources (id, media_id, extension_id, package_name, external_id, priority)
			VALUES (1, 1, 1, 'src.a', '/a', 0), (2, 1, 2, 'src.b', '/b', 1)`,
		`INSERT INTO chapters (id, media_id, source_id, external_id, number, source_order)
			VALUES (10, 1, 1, '/a/1', 1, 0), (20, 1, 2, '/b/1', 1, 0), (21, 1, 2, '/b/2', 2, 1)`,
		`UPDATE media_sources SET extension_id = NULL, extension_removed_at = CURRENT_TIMESTAMP WHERE id = 2`,
	} {
		if _, err := conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(conn)
	r := &queryResolver{&Resolver{DB: conn, Q: q}}
	storedSourceRoute := "media-source-id:2"
	noExternalID := ""
	chapters, err := r.Chapters(ctx, "1", &storedSourceRoute, &noExternalID)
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

	foreignMediaChapters, err := r.Chapters(ctx, "2", &storedSourceRoute, &noExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if len(foreignMediaChapters) != 0 {
		t.Fatalf("stored source route leaked chapters into another media: %+v", foreignMediaChapters)
	}
}
