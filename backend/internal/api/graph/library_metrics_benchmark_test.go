package graph

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/99designs/gqlgen/graphql"

	"tsunagu/backend/internal/db"
	"tsunagu/backend/internal/db/sqlcgen"
)

// seedLibraryChapterMetricsBenchmark creates a disposable SQLite database with
// active sources, duplicate numbered chapters, read progress, bookmarks and
// file-backed downloads. It never opens or modifies a user's database.
func seedLibraryChapterMetricsBenchmark(b *testing.B, mediaCount, chaptersPerMedia int) (*sql.DB, []int64) {
	b.Helper()
	conn, err := db.Open(filepath.Join(b.TempDir(), "library-metrics.db"))
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		conn.Close()
		b.Fatal(err)
	}
	defer tx.Rollback()

	mediaStmt, err := tx.PrepareContext(ctx, `INSERT INTO media (external_id, content_type, title, added_at)
		VALUES (?, 'manga', ?, '2026-01-01 00:00:00')`)
	if err != nil {
		conn.Close()
		b.Fatal(err)
	}
	sourceStmt, err := tx.PrepareContext(ctx, `INSERT INTO media_sources (media_id, kind, external_id, title, priority)
		VALUES (?, 'extension', ?, ?, 0)`)
	if err != nil {
		mediaStmt.Close()
		conn.Close()
		b.Fatal(err)
	}
	chapterStmt, err := tx.PrepareContext(ctx, `INSERT INTO chapters
		(media_id, source_id, external_id, title, number, source_order, bookmarked)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		mediaStmt.Close()
		sourceStmt.Close()
		conn.Close()
		b.Fatal(err)
	}
	progressStmt, err := tx.PrepareContext(ctx, `INSERT INTO reading_progress (media_id, chapter_id, progress, completed)
		VALUES (?, ?, 1.0, TRUE)`)
	if err != nil {
		mediaStmt.Close()
		sourceStmt.Close()
		chapterStmt.Close()
		conn.Close()
		b.Fatal(err)
	}
	downloadStmt, err := tx.PrepareContext(ctx, `INSERT INTO downloads (chapter_id, status) VALUES (?, 'done')`)
	if err != nil {
		mediaStmt.Close()
		sourceStmt.Close()
		chapterStmt.Close()
		progressStmt.Close()
		conn.Close()
		b.Fatal(err)
	}
	pageStmt, err := tx.PrepareContext(ctx, `INSERT INTO manga_pages (chapter_id, page_number, local_path)
		VALUES (?, 1, ?)`)
	if err != nil {
		mediaStmt.Close()
		sourceStmt.Close()
		chapterStmt.Close()
		progressStmt.Close()
		downloadStmt.Close()
		conn.Close()
		b.Fatal(err)
	}

	keys := make([]int64, 0, mediaCount)
	for mediaIndex := 0; mediaIndex < mediaCount; mediaIndex++ {
		externalID := fmt.Sprintf("benchmark-media-%04d", mediaIndex)
		result, err := mediaStmt.ExecContext(ctx, externalID, fmt.Sprintf("Benchmark title %04d", mediaIndex))
		if err != nil {
			b.Fatal(err)
		}
		mediaID, err := result.LastInsertId()
		if err != nil {
			b.Fatal(err)
		}
		keys = append(keys, mediaID)

		result, err = sourceStmt.ExecContext(ctx, mediaID, externalID, fmt.Sprintf("Benchmark source %04d", mediaIndex))
		if err != nil {
			b.Fatal(err)
		}
		sourceID, err := result.LastInsertId()
		if err != nil {
			b.Fatal(err)
		}

		for chapterIndex := 0; chapterIndex < chaptersPerMedia; chapterIndex++ {
			// Two rows share each positive chapter number, reproducing common
			// duplicate/scanlator data. Completed progress is intentionally sparse.
			number := float64(chapterIndex/2 + 1)
			bookmarked := chapterIndex%17 == 0
			result, err = chapterStmt.ExecContext(ctx, mediaID, sourceID,
				fmt.Sprintf("chapter-%04d", chapterIndex),
				fmt.Sprintf("Chapter %04d", chapterIndex),
				number, chapterIndex+1, bookmarked)
			if err != nil {
				b.Fatal(err)
			}
			chapterID, err := result.LastInsertId()
			if err != nil {
				b.Fatal(err)
			}
			if chapterIndex%10 == 0 {
				if _, err := progressStmt.ExecContext(ctx, mediaID, chapterID); err != nil {
					b.Fatal(err)
				}
			}
			if chapterIndex%50 == 0 {
				if _, err := downloadStmt.ExecContext(ctx, chapterID); err != nil {
					b.Fatal(err)
				}
				if _, err := pageStmt.ExecContext(ctx, chapterID, fmt.Sprintf("/benchmark/pages/%d.jpg", chapterID)); err != nil {
					b.Fatal(err)
				}
			}
		}
	}

	for _, stmt := range []*sql.Stmt{mediaStmt, sourceStmt, chapterStmt, progressStmt, downloadStmt, pageStmt} {
		if err := stmt.Close(); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		conn.Close()
		b.Fatal(err)
	}
	return conn, keys
}

func runSeparateLibraryMetricQueries(ctx context.Context, q *sqlcgen.Queries, keys []int64) error {
	if _, err := q.CountChaptersByMediaIDs(ctx, keys); err != nil {
		return err
	}
	if _, err := q.CountUnreadChaptersByMediaIDs(ctx, keys); err != nil {
		return err
	}
	if _, err := q.CountBookmarkedChaptersByMediaIDs(ctx, keys); err != nil {
		return err
	}
	_, err := q.CountDownloadedChaptersByMediaIDs(ctx, keys)
	return err
}

// BenchmarkLibraryChapterMetrics compares the current GraphQL DataLoader query
// with the four independent aggregate queries it replaced. The fixture is local
// and synthetic; the benchmark measures SQLite/backend work, not UI rendering.
func BenchmarkLibraryChapterMetrics(b *testing.B) {
	b.StopTimer()
	conn, allKeys := seedLibraryChapterMetricsBenchmark(b, 100, 300)
	defer conn.Close()

	q := sqlcgen.New(conn)
	loader := libraryChapterMetricsByMediaFn(q)
	ctx := graphql.WithOperationContext(context.Background(), &graphql.OperationContext{OperationName: "Library"})

	for _, keyCount := range []int{12, 48, 100} {
		keys := allKeys[:keyCount]
		b.Run(fmt.Sprintf("batched_loader/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				metrics, errs := loader(ctx, keys)
				if len(metrics) != keyCount {
					b.Fatalf("loader returned %d metrics, want %d", len(metrics), keyCount)
				}
				for _, err := range errs {
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
		b.Run(fmt.Sprintf("four_query_baseline/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := runSeparateLibraryMetricQueries(ctx, q, keys); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}


// BenchmarkLatestChapterByMediaIDs measures the active-source latest-chapter
// lookup against the same disposable 100-title / 30,000-chapter fixture.
// The benchmark exercises the indexed SQL path, not GraphQL or UI rendering.
func BenchmarkLatestChapterByMediaIDs(b *testing.B) {
	b.StopTimer()
	conn, allKeys := seedLibraryChapterMetricsBenchmark(b, 100, 300)
	defer conn.Close()

	q := sqlcgen.New(conn)
	for _, keyCount := range []int{12, 48, 100} {
		keys := allKeys[:keyCount]
		b.Run(fmt.Sprintf("keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, err := q.LatestChapterByMediaIDs(context.Background(), keys)
				if err != nil {
					b.Fatal(err)
				}
				if len(rows) != keyCount {
					b.Fatalf("latest chapter query returned %d rows, want %d", len(rows), keyCount)
				}
			}
		})
	}
}


// BenchmarkLibraryChapterMetricsLibraryScale exercises the two chapter loaders
// selected by Moku's Library card query at approximately the imported library's
// size: 453 titles and 149 chapters per title (about 67.5k chapter rows).
// It measures file-backed SQLite with a warmed per-process cache on the CI
// runner. The fixture has one active source per title and does not model HDD
// latency, concurrent background work, Windows, or the user's exact database.
func BenchmarkLibraryChapterMetricsLibraryScale(b *testing.B) {
	b.StopTimer()
	conn, allKeys := seedLibraryChapterMetricsBenchmark(b, 453, 149)
	defer conn.Close()

	q := sqlcgen.New(conn)
	metricsLoader := libraryChapterMetricsByMediaFn(q)
	latestLoader := latestChapterByMediaFn(q)
	ctx := graphql.WithOperationContext(context.Background(), &graphql.OperationContext{OperationName: "Library"})

	for _, keyCount := range []int{188, 453} {
		keys := allKeys[:keyCount]

		b.Run(fmt.Sprintf("chapter_metrics/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, errs := metricsLoader(ctx, keys)
				if len(rows) != keyCount {
					b.Fatalf("chapter metrics loader returned %d rows, want %d", len(rows), keyCount)
				}
				for _, err := range errs {
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})

		b.Run(fmt.Sprintf("latest_chapter/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, errs := latestLoader(ctx, keys)
				if len(rows) != keyCount {
					b.Fatalf("latest chapter loader returned %d rows, want %d", len(rows), keyCount)
				}
				for _, err := range errs {
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}


// seedLibraryCardFieldRows gives the Library card-field loaders a non-empty
// synthetic workload. Each title receives two folder memberships and one
// AniList metadata link; a subset receives MAL/AniList tracker links. The
// distribution is intentionally fixed for repeatability, not an assertion
// about a user's personal library.
func seedLibraryCardFieldRows(b *testing.B, conn *sql.DB, mediaIDs []int64) {
	b.Helper()
	ctx := context.Background()

	trackerIDs := make([]int64, 0, 2)
	for _, trackerType := range []string{"anilist", "mal"} {
		result, err := conn.ExecContext(ctx,
			"INSERT INTO tracker_accounts (tracker_type, access_token) VALUES (?, ?)",
			trackerType, "benchmark-token")
		if err != nil {
			b.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			b.Fatal(err)
		}
		trackerIDs = append(trackerIDs, id)
	}

	folderIDs := make([]int64, 8)
	for i := range folderIDs {
		result, err := conn.ExecContext(ctx,
			"INSERT INTO folders (name, kind, sort_order) VALUES (?, 'custom', ?)",
			fmt.Sprintf("Benchmark folder %02d", i), i)
		if err != nil {
			b.Fatal(err)
		}
		folderIDs[i], err = result.LastInsertId()
		if err != nil {
			b.Fatal(err)
		}
	}

	folderStmt, err := conn.PrepareContext(ctx,
		"INSERT INTO media_folders (media_id, folder_id) VALUES (?, ?)")
	if err != nil {
		b.Fatal(err)
	}
	defer folderStmt.Close()

	metadataStmt, err := conn.PrepareContext(ctx, `
		INSERT INTO metadata_links
			(media_id, provider, provider_id, provider_url, cover_url, confidence, locked)
		VALUES (?, 'anilist', ?, '', ?, 0.9, 0)
	`)
	if err != nil {
		b.Fatal(err)
	}
	defer metadataStmt.Close()

	trackerStmt, err := conn.PrepareContext(ctx,
		"INSERT INTO tracker_links (media_id, tracker_account_id, external_tracker_id) VALUES (?, ?, ?)")
	if err != nil {
		b.Fatal(err)
	}
	defer trackerStmt.Close()

	for i, mediaID := range mediaIDs {
		firstFolder := folderIDs[i%len(folderIDs)]
		secondFolder := folderIDs[(i+3)%len(folderIDs)]
		if _, err := folderStmt.ExecContext(ctx, mediaID, firstFolder); err != nil {
			b.Fatal(err)
		}
		if _, err := folderStmt.ExecContext(ctx, mediaID, secondFolder); err != nil {
			b.Fatal(err)
		}

		if _, err := metadataStmt.ExecContext(ctx, mediaID,
			fmt.Sprintf("benchmark-metadata-%d", i),
			fmt.Sprintf("https://example.invalid/cover/%d.jpg", i)); err != nil {
			b.Fatal(err)
		}

		if i%3 == 0 {
			if _, err := trackerStmt.ExecContext(ctx, mediaID, trackerIDs[0],
				fmt.Sprintf("anilist-%d", i)); err != nil {
				b.Fatal(err)
			}
		}
		if i%5 == 0 {
			if _, err := trackerStmt.ExecContext(ctx, mediaID, trackerIDs[1],
				fmt.Sprintf("mal-%d", i)); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func validateLibraryLoaderBatch[T any](name string, rows []T, errs []error, want int) error {
	if len(rows) != want {
		return fmt.Errorf("%s loader returned %d rows, want %d", name, len(rows), want)
	}
	for _, err := range errs {
		if err != nil {
			return fmt.Errorf("%s loader: %w", name, err)
		}
	}
	return nil
}

// BenchmarkLibraryChapterMetricsCardFieldsLibraryScale fills out the other fields requested
// by Moku's Library cards. It measures folder memberships, tracker links and
// AniList metadata, then runs those together with chapter metrics/latest
// chapter in parallel to expose SQLite pool contention between GraphQL fields.
//
// Fixture: 453 titles / 67,497 chapters, eight folders, two memberships per
// title, one metadata link per title, and sparse tracker links. It uses a local
// temporary SQLite file with a warmed process cache and does not model the
// user's external HDD, exact tracker coverage, Windows, or background load.
func BenchmarkLibraryChapterMetricsCardFieldsLibraryScale(b *testing.B) {
	b.StopTimer()
	conn, allKeys := seedLibraryChapterMetricsBenchmark(b, 453, 149)
	seedLibraryCardFieldRows(b, conn, allKeys)
	defer conn.Close()

	q := sqlcgen.New(conn)
	ctx := graphql.WithOperationContext(context.Background(), &graphql.OperationContext{OperationName: "Library"})
	metricsLoader := libraryChapterMetricsByMediaFn(q)
	latestLoader := latestChapterByMediaFn(q)
	foldersLoader := foldersByMediaFn(q)
	trackLinksLoader := trackLinksByMediaFn(q)
	metadataLoader := metadataLinkByMediaFn(q)

	for _, keyCount := range []int{188, 453} {
		keys := allKeys[:keyCount]

		b.Run(fmt.Sprintf("folders/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, errs := foldersLoader(ctx, keys)
				if err := validateLibraryLoaderBatch("folders", rows, errs, keyCount); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("track_links/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, errs := trackLinksLoader(ctx, keys)
				if err := validateLibraryLoaderBatch("track links", rows, errs, keyCount); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("metadata/keys_%d", keyCount), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, errs := metadataLoader(ctx, keys)
				if err := validateLibraryLoaderBatch("metadata", rows, errs, keyCount); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(fmt.Sprintf("parallel_card_fields/keys_%d", keyCount), func(b *testing.B) {
			loaders := []struct {
				name string
				run  func() error
			}{
				{name: "chapter metrics", run: func() error {
					rows, errs := metricsLoader(ctx, keys)
					return validateLibraryLoaderBatch("chapter metrics", rows, errs, keyCount)
				}},
				{name: "latest chapter", run: func() error {
					rows, errs := latestLoader(ctx, keys)
					return validateLibraryLoaderBatch("latest chapter", rows, errs, keyCount)
				}},
				{name: "folders", run: func() error {
					rows, errs := foldersLoader(ctx, keys)
					return validateLibraryLoaderBatch("folders", rows, errs, keyCount)
				}},
				{name: "track links", run: func() error {
					rows, errs := trackLinksLoader(ctx, keys)
					return validateLibraryLoaderBatch("track links", rows, errs, keyCount)
				}},
				{name: "metadata", run: func() error {
					rows, errs := metadataLoader(ctx, keys)
					return validateLibraryLoaderBatch("metadata", rows, errs, keyCount)
				}},
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				errors := make(chan error, len(loaders))
				var wg sync.WaitGroup
				for _, loader := range loaders {
					loader := loader
					wg.Add(1)
					go func() {
						defer wg.Done()
						errors <- loader.run()
					}()
				}
				wg.Wait()
				close(errors)
				for err := range errors {
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
