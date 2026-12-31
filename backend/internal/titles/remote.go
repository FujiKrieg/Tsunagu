package titles

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"fmt"

	"tsunagu/backend/internal/db/sqlcgen"
)

// What another device did to a title's sources, applied by Moku Sync inside the transaction it holds.

func MergeTx(ctx context.Context, db sqlcgen.DBTX, intoID, fromID int64) error {
	return merge(ctx, db, intoID, fromID, true)
}

func AttachIdentityTx(ctx context.Context, db sqlcgen.DBTX, mediaID int64, packageName, externalID string) (sqlcgen.MediaSource, error) {
	q := sqlcgen.New(db)
	existing, err := q.GetMediaSourceByIdentity(ctx, sqlcgen.GetMediaSourceByIdentityParams{PackageName: packageName, ExternalID: externalID})
	switch {
	case err == nil && existing.MediaID == mediaID:
		return existing, nil
	case err == nil:
		if err := MergeTx(ctx, db, mediaID, existing.MediaID); err != nil {
			return existing, err
		}
		return q.GetMediaSource(ctx, existing.ID)
	case !errors.Is(err, sql.ErrNoRows):
		return existing, err
	}
	var extID sql.NullInt64
	name := packageName
	if ext, err := q.GetExtensionByPackageName(ctx, packageName); err == nil {
		extID, name = sql.NullInt64{Int64: ext.ID, Valid: true}, ext.Name
	}
	next, err := q.NextMediaSourcePriority(ctx, mediaID)
	if err != nil {
		return sqlcgen.MediaSource{}, err
	}
	return q.CreateMediaSource(ctx, sqlcgen.CreateMediaSourceParams{
		MediaID: mediaID, Kind: "extension", ExtensionID: extID, ExtensionName: name,
		PackageName: packageName, ExternalID: externalID, Priority: next,
	})
}

// AttachRepositorySourceTx attaches a source by its complete repository/package/SourceID/entry identity.
func AttachRepositorySourceTx(ctx context.Context, db sqlcgen.DBTX, mediaID int64,
	repositoryKey, packageName string, sourceID int64, externalID string) (sqlcgen.MediaSource, error) {
	if repositoryKey == "" || packageName == "" || sourceID <= 0 || externalID == "" {
		return sqlcgen.MediaSource{}, errors.New("incomplete repository-aware source identity")
	}
	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.media_id
		FROM media_sources s
		WHERE s.kind = 'extension' AND s.package_name = ? AND s.external_id = ?
		  AND s.legacy_source_id = ?
		  AND (s.repository_key = ? OR (s.repository_key IS NULL AND EXISTS (
			SELECT 1 FROM extensions e JOIN repositories r ON r.id = e.repository_id
			WHERE e.id = s.extension_id AND e.package_name = s.package_name
			  AND e.source_id = ? AND r.repository_key = ?
		  )))
		ORDER BY s.id LIMIT 2
	`, packageName, externalID, sourceID, repositoryKey, sourceID, repositoryKey)
	if err != nil {
		return sqlcgen.MediaSource{}, fmt.Errorf("find exact repository source: %w", err)
	}
	type match struct { id, owner int64 }
	matches := make([]match, 0, 2)
	for rows.Next() {
		var item match
		if err := rows.Scan(&item.id, &item.owner); err != nil { _ = rows.Close(); return sqlcgen.MediaSource{}, err }
		matches = append(matches, item)
	}
	if err := rows.Err(); err != nil { _ = rows.Close(); return sqlcgen.MediaSource{}, err }
	if err := rows.Close(); err != nil { return sqlcgen.MediaSource{}, err }
	if len(matches) > 1 {
		return sqlcgen.MediaSource{}, errors.New("repository-aware source identity matched multiple local rows")
	}
	q := sqlcgen.New(db)
	if len(matches) == 1 {
		item := matches[0]
		if item.owner != mediaID {
			if err := MergeTx(ctx, db, mediaID, item.owner); err != nil {
				return sqlcgen.MediaSource{}, fmt.Errorf("merge title for exact repository source: %w", err)
			}
		}
		if _, err := db.ExecContext(ctx, "UPDATE media_sources SET repository_key = COALESCE(repository_key, ?) WHERE id = ? AND (repository_key IS NULL OR repository_key = ?)",
			repositoryKey, item.id, repositoryKey); err != nil {
			return sqlcgen.MediaSource{}, fmt.Errorf("retain repository snapshot on source %d: %w", item.id, err)
		}
		return q.GetMediaSource(ctx, item.id)
	}
	var repositoryName string
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(name, '') FROM repositories WHERE repository_key = ?", repositoryKey).Scan(&repositoryName); err != nil {
		return sqlcgen.MediaSource{}, fmt.Errorf("resolve repository snapshot %q: %w", repositoryKey, err)
	}
	var extensionID sql.NullInt64
	extensionName := packageName
	var variantName sql.NullString
	err = db.QueryRowContext(ctx, `
		SELECT e.id, e.name, v.name
		FROM extensions e
		JOIN repositories r ON r.id = e.repository_id
		LEFT JOIN extension_source_variants v
		  ON v.repository_key = r.repository_key AND v.package_name = e.package_name
		 AND v.source_id = ? AND (v.extension_id IS NULL OR v.extension_id = e.id)
		 AND v.available = TRUE
		WHERE r.repository_key = ? AND e.package_name = ?
		  AND (e.source_id = ? OR v.source_id IS NOT NULL)
		ORDER BY e.id LIMIT 1
	`, sourceID, repositoryKey, packageName, sourceID).Scan(&extensionID, &extensionName, &variantName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return sqlcgen.MediaSource{}, fmt.Errorf("resolve exact extension owner: %w", err)
	}
	if variantName.Valid && variantName.String != "" { extensionName = variantName.String }
	next, err := q.NextMediaSourcePriority(ctx, mediaID)
	if err != nil { return sqlcgen.MediaSource{}, err }
	removedAt := sql.NullTime{}
	if !extensionID.Valid { removedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true} }
	result, err := db.ExecContext(ctx, `
		INSERT INTO media_sources (
			media_id, kind, extension_id, extension_name, package_name, external_id,
			title, priority, legacy_source_id, repository_key, repository_name, extension_removed_at
		) VALUES (?, 'extension', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, mediaID, extensionID, extensionName, packageName, externalID,
		extensionName, next, sourceID, repositoryKey, nullIfEmpty(repositoryName), removedAt)
	if err != nil { return sqlcgen.MediaSource{}, fmt.Errorf("create repository-aware source placeholder: %w", err) }
	id, err := result.LastInsertId()
	if err != nil { return sqlcgen.MediaSource{}, err }
	return q.GetMediaSource(ctx, id)
}

// DetachRepositorySourceTx removes only the row matching the complete source tuple.
func DetachRepositorySourceTx(ctx context.Context, db sqlcgen.DBTX, repositoryKey, packageName string,
	sourceID int64, externalID string) (bool, error) {
	var sourceRowID int64
	err := db.QueryRowContext(ctx, `
		SELECT id FROM media_sources
		WHERE kind = 'extension' AND repository_key = ? AND package_name = ?
		  AND legacy_source_id = ? AND external_id = ?
	`, repositoryKey, packageName, sourceID, externalID).Scan(&sourceRowID)
	if errors.Is(err, sql.ErrNoRows) { return false, nil }
	if err != nil { return false, err }
	return DetachTx(ctx, db, sourceRowID)
}

// OrderSourceRowsTx applies a source order using already-resolved local source-row IDs.
func OrderSourceRowsTx(ctx context.Context, db sqlcgen.DBTX, mediaID int64, sourceRows []int64) error {
	q := sqlcgen.New(db)
	sources, err := q.ListMediaSources(ctx, mediaID)
	if err != nil { return err }
	seen := make(map[int64]bool, len(sourceRows))
	order := make([]int64, 0, len(sources))
	for _, id := range sourceRows {
		for _, source := range sources {
			if source.ID == id && !seen[id] { order = append(order, id); seen[id] = true; break }
		}
	}
	for _, source := range sources { if !seen[source.ID] { order = append(order, source.ID) } }
	return setOrder(ctx, q, order)
}

func nullIfEmpty(value string) sql.NullString {
	if value == "" { return sql.NullString{} }
	return sql.NullString{String: value, Valid: true}
}

func SplitTx(ctx context.Context, db sqlcgen.DBTX, sourceID int64) (sqlcgen.Medium, error) {
	return split(ctx, db, sourceID)
}

func DetachTx(ctx context.Context, db sqlcgen.DBTX, sourceID int64) (bool, error) {
	q := sqlcgen.New(db)
	src, err := q.GetMediaSource(ctx, sourceID)
	if err != nil {
		return false, err
	}
	sources, err := q.ListMediaSources(ctx, src.MediaID)
	if err != nil || len(sources) <= 1 {
		return false, err
	}
	downloaded, err := q.ListDownloadedChapterIDsBySource(ctx, sourceID)
	if err != nil || len(downloaded) > 0 {
		return false, err
	}
	if err := detach(ctx, db, sourceID); err != nil {
		return false, err
	}
	return true, setOrder(ctx, q, without(sources, sourceID))
}

func OrderTx(ctx context.Context, db sqlcgen.DBTX, mediaID int64, keys []string) error {
	q := sqlcgen.New(db)
	sources, err := q.ListMediaSources(ctx, mediaID)
	if err != nil {
		return err
	}
	byKey := map[string]int64{}
	for _, s := range sources {
		byKey[Key(s.PackageName, s.ExternalID)] = s.ID
	}
	var order []int64
	placed := map[int64]bool{}
	for _, k := range keys {
		if id, ok := byKey[k]; ok && !placed[id] {
			order = append(order, id)
			placed[id] = true
		}
	}
	for _, s := range sources {
		if !placed[s.ID] {
			order = append(order, s.ID)
		}
	}
	return setOrder(ctx, q, order)
}
