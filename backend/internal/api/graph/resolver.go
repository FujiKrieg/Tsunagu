package graph

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"tsunagu/backend/internal/api/graph/model"
	"tsunagu/backend/internal/auth"
	"tsunagu/backend/internal/automation"
	"tsunagu/backend/internal/config"
	"tsunagu/backend/internal/contentfilter"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/download"
	"tsunagu/backend/internal/flaresolverr"
	"tsunagu/backend/internal/localsource"
	"tsunagu/backend/internal/metadata"
	"tsunagu/backend/internal/mokusync"
	"tsunagu/backend/internal/sandbox"
	"tsunagu/backend/internal/streamresolve"
	syncpkg "tsunagu/backend/internal/sync"
	"tsunagu/backend/internal/titles"
	"tsunagu/backend/internal/tracker"
	"tsunagu/backend/internal/webui"
)

type Resolver struct {
	Sy  *syncpkg.Syncer
	Sc  *sandbox.SupervisedClient
	Dm  *download.Manager
	Ls  *localsource.Scanner
	Tk  *tracker.Manager
	Md  *metadata.Manager
	Sr  *streamresolve.Resolver
	Q   *sqlcgen.Queries
	DB  *sql.DB
	Fs  *flaresolverr.Manager
	Cfg *config.Store
	Cf  *contentfilter.Manager
	Au  *automation.Manager
	Am  *auth.Manager
	Ms  *mokusync.Engine
	Wu  *webui.Manager
	// Sv picks which of a title's sources serves a chapter, falling back when one can't.
	Sv *titles.Serving
	// CoverWarmer persists saved-title covers before the user scrolls into them.
	CoverWarmer interface{ Queue(int64) }

	migrationsOnce      sync.Once
	migrationsState     *migrations
	downloadsMovesOnce  sync.Once
	downloadsMovesState *downloadsMoves
	MediaDir            string
	Name                string
	Version             string
	BuildTime           string

	storageInfoMu      sync.Mutex
	storageInfoCache   *model.StorageInfo
	storageInfoCacheAt time.Time

}

func logExtensionPerf(operation, stage string, started time.Time, err error) {
	status := "success"
	if err != nil {
		status = "error"
	}
	log.Printf("extension_perf operation=%s stage=%s duration_ms=%d status=%s",
		operation, stage, time.Since(started).Milliseconds(), status)
}

func (r *Resolver) validateChapterMedia(ctx context.Context, mediaID, chapterID int64) (sqlcgen.Chapter, error) {
	ch, err := r.Q.GetChapter(ctx, chapterID)
	if err != nil {
		return ch, fmt.Errorf("chapter %d: %w", chapterID, err)
	}
	if ch.MediaID != mediaID {
		return ch, fmt.Errorf("chapter %d does not belong to media %d", chapterID, mediaID)
	}
	return ch, nil
}

func (r *mutationResolver) refreshMediaFull(ctx context.Context, c *sandbox.Client, id int64, syncChapters bool) (sqlcgen.Medium, error) {
	entry, err := r.Sy.RefreshMetadata(ctx, c, id, syncChapters)
	if err != nil {
		return sqlcgen.Medium{}, err
	}
	if enriched, mErr := r.Md.Refresh(ctx, id); mErr == nil {
		entry = enriched
	}
	r.Tk.SyncMediaProgress(ctx, id)
	if m, mErr := r.Q.GetMedia(ctx, id); mErr == nil {
		entry = m
	}
	r.queueLibraryCover(entry)
	return entry, nil
}

func (r *Resolver) serving() *titles.Serving {
	if r.Sv == nil {
		return titles.NewServing(r.Q)
	}
	return r.Sv
}


// queueLibraryCover schedules a durable cover fetch only for saved titles.
func (r *Resolver) queueLibraryCover(media sqlcgen.Medium) {
	if r.CoverWarmer != nil && media.AddedAt.Valid {
		r.CoverWarmer.Queue(media.ID)
	}
}

// refreshLibraryCover invalidates a saved title's old local image after a source
// mutation, then schedules the cover belonging to its new active source.
func (r *Resolver) refreshLibraryCover(ctx context.Context, mediaID int64) error {
	if r.CoverWarmer == nil {
		return nil
	}
	media, err := r.Q.GetMedia(ctx, mediaID)
	if err != nil {
		return fmt.Errorf("read media %d before refreshing its cover: %w", mediaID, err)
	}
	if !media.AddedAt.Valid {
		return nil
	}
	if media.CoverLocalPath.Valid && media.CoverLocalPath.String != "" {
		oldPath := media.CoverLocalPath.String
		if err := r.Q.UpdateMediaCoverLocalPath(ctx, sqlcgen.UpdateMediaCoverLocalPathParams{
			ID: mediaID, CoverLocalPath: sql.NullString{},
		}); err != nil {
			return fmt.Errorf("invalidate cached cover for media %d: %w", mediaID, err)
		}
		if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
			log.Printf("cover %d: remove obsolete local image %q: %v", mediaID, oldPath, err)
		}
	}
	r.CoverWarmer.Queue(mediaID)
	return nil
}

func (r *Resolver) queueAllLibraryCovers(ctx context.Context) error {
	if r.CoverWarmer == nil || r.DB == nil {
		return nil
	}
	const batchSize = 128
	var lastID int64
	for {
		rows, err := r.DB.QueryContext(ctx, `
			SELECT m.id
			FROM media m
			WHERE m.id > ?
			  AND m.added_at IS NOT NULL
			  AND (
			    COALESCE(m.cover_local_path, '') != ''
			    OR COALESCE(m.cover_override, '') != ''
			    OR COALESCE(m.cover_path, '') != ''
			    OR EXISTS (
			      SELECT 1 FROM media_sources ms
			      WHERE ms.media_id = m.id
			        AND ms.kind = 'extension'
			        AND ms.priority = 0
			        AND COALESCE(ms.cover_url, '') != ''
			    )
			    OR EXISTS (
			      SELECT 1 FROM metadata_links ml
			      WHERE ml.media_id = m.id
			        AND COALESCE(ml.cover_url, '') != ''
			    )
			  )
			ORDER BY m.id
			LIMIT ?
		`, lastID, batchSize)
		if err != nil {
			return fmt.Errorf("list saved media for cover warmup: %w", err)
		}
		ids := make([]int64, 0, batchSize)
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return fmt.Errorf("read saved media ID for cover warmup: %w", err)
			}
			ids = append(ids, id)
		}
		rowsErr := rows.Err()
		closeErr := rows.Close()
		if rowsErr != nil {
			return fmt.Errorf("scan saved media for cover warmup: %w", rowsErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close saved media cover warmup scan: %w", closeErr)
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			r.CoverWarmer.Queue(id)
			lastID = id
		}
		if len(ids) < batchSize {
			return nil
		}
	}
}
