package mokusync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tsunagu/backend/internal/titles"
)

const (
	KindTitleSource = "title_source" // set keyed by title key, elements are source keys
	KindTitleOrder  = "title_order"  // key: title key; field "order", a JSON list of source keys, active first
)

func resolveMedia(ctx context.Context, q querier, key string) (int64, bool, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM media WHERE sync_key = ?1
		UNION ALL SELECT media_id FROM media_sync_aliases WHERE key = ?1 LIMIT 1`, key).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if id, ok, err := mediaBySource(ctx, q, key); err != nil || ok {
		return id, ok, err
	}
	elements, err := titleSourceKeys(ctx, q, key)
	if err != nil {
		return 0, false, err
	}
	for _, src := range elements {
		if id, ok, err := mediaBySource(ctx, q, src); err != nil || ok {
			return id, ok, err
		}
	}
	return 0, false, nil
}

// ErrAmbiguousLegacySourceIdentity means a protocol-v1 key cannot identify
// one repository-owned source without guessing. The operation stays pending until
// both peers can exchange repository-aware identities.
var ErrAmbiguousLegacySourceIdentity = errors.New("legacy Moku Sync source identity is ambiguous; paired devices need repository-aware sync")

// resolveSourceIdentityV2 resolves a source by the complete repository/package/
// SourceID/entry tuple. A retained repository snapshot remains valid after the
// extension is uninstalled; a NULL snapshot may use only its exact live owner.
func resolveSourceIdentityV2(ctx context.Context, q querier, key string) (sourceRowID, mediaID int64, ok bool, err error) {
	identity, err := decodeSourceIdentityV2(key)
	if err != nil {
		return 0, 0, false, fmt.Errorf("decode repository-aware source key: %w", err)
	}
	query := "SELECT s.id, s.media_id FROM media_sources s " +
		"WHERE s.kind = 'extension' AND s.package_name = ? AND s.external_id = ? " +
		"AND (s.legacy_source_id = ? OR (s.legacy_source_id IS NULL AND EXISTS (" +
		"SELECT 1 FROM extensions e WHERE e.id = s.extension_id AND e.package_name = s.package_name AND e.source_id = ?))) " +
		"AND (s.repository_key = ? OR (s.repository_key IS NULL AND EXISTS (" +
		"SELECT 1 FROM extensions e JOIN repositories r ON r.id = e.repository_id " +
		"WHERE e.id = s.extension_id AND e.package_name = s.package_name AND r.repository_key = ?))) " +
		"ORDER BY s.id LIMIT 2"
	rows, err := q.QueryContext(ctx, query,
		identity.PackageName, identity.ExternalID, identity.SourceID, identity.SourceID,
		identity.RepositoryKey, identity.RepositoryKey)
	if err != nil {
		return 0, 0, false, fmt.Errorf("look up repository-aware source: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		if err := rows.Scan(&sourceRowID, &mediaID); err != nil {
			return 0, 0, false, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, 0, false, err
	}
	switch count {
	case 0:
		return 0, 0, false, nil
	case 1:
		return sourceRowID, mediaID, true, nil
	default:
		return 0, 0, false, fmt.Errorf("%w: V2 source tuple matched multiple local rows", ErrAmbiguousLegacySourceIdentity)
	}
}

// resolveLegacySourceRow keeps protocol-v1 readable only while the package and
// source entry identify exactly one installed extension and one retained row.
// It never picks the first candidate after repository/source variants diverge.
func resolveLegacySourceRow(ctx context.Context, q querier, packageName, externalID string) (sourceRowID, mediaID int64, ok bool, err error) {
	var packageOwners int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM extensions WHERE package_name = ?", packageName).Scan(&packageOwners); err != nil {
		return 0, 0, false, err
	}
	if packageOwners > 1 {
		return 0, 0, false, fmt.Errorf("%w: package %q is published by %d repositories", ErrAmbiguousLegacySourceIdentity, packageName, packageOwners)
	}
	if packageOwners == 0 {
		// Without a live exact owner, a V1 key contains insufficient provenance
		// to relink a detached row safely.
		return 0, 0, false, nil
	}
	query := "SELECT s.id, s.media_id FROM media_sources s " +
		"JOIN extensions e ON e.id = s.extension_id AND e.package_name = s.package_name " +
		"JOIN repositories r ON r.id = e.repository_id " +
		"WHERE s.kind = 'extension' AND s.package_name = ? AND s.external_id = ? " +
		"AND (s.repository_key IS NULL OR s.repository_key = r.repository_key) " +
		"ORDER BY s.id LIMIT 2"
	rows, err := q.QueryContext(ctx, query, packageName, externalID)
	if err != nil {
		return 0, 0, false, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		if err := rows.Scan(&sourceRowID, &mediaID); err != nil {
			return 0, 0, false, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, 0, false, err
	}
	switch count {
	case 0:
		return 0, 0, false, nil
	case 1:
		return sourceRowID, mediaID, true, nil
	default:
		return 0, 0, false, fmt.Errorf("%w: package %q entry %q matches multiple source variants", ErrAmbiguousLegacySourceIdentity, packageName, externalID)
	}
}

// mediaBySource finds the title that has the exact source identity named by a key.
func mediaBySource(ctx context.Context, q querier, key string) (int64, bool, error) {
	if strings.HasPrefix(key, sourceIdentityV2Prefix) {
		_, mediaID, ok, err := resolveSourceIdentityV2(ctx, q, key)
		return mediaID, ok, err
	}
	p, ok := splitKey(key, 2)
	if !ok {
		return 0, false, nil
	}
	_, mediaID, found, err := resolveLegacySourceRow(ctx, q, p[0], p[1])
	return mediaID, found, err
}

// resolveChapter resolves V2 chapter keys through the complete source tuple;
// V1 remains readable only when its package/entry still names one local source.
func resolveChapter(ctx context.Context, q querier, key string) (chapterID, mediaID int64, ok bool, err error) {
	var sourceRowID int64
	var chapterExternalID string
	if strings.HasPrefix(key, chapterIdentityV2Prefix) {
		var sourceKey string
		sourceKey, chapterExternalID, err = decodeChapterIdentityV2(key)
		if err != nil {
			return 0, 0, false, fmt.Errorf("decode repository-aware chapter key: %w", err)
		}
		sourceRowID, mediaID, ok, err = resolveSourceIdentityV2(ctx, q, sourceKey)
		if err != nil || !ok {
			return 0, 0, false, err
		}
	} else {
		p, valid := splitKey(key, 3)
		if !valid {
			return 0, 0, false, nil
		}
		chapterExternalID = p[2]
		sourceRowID, mediaID, ok, err = resolveLegacySourceRow(ctx, q, p[0], p[1])
		if err != nil || !ok {
			return 0, 0, false, err
		}
	}
	err = q.QueryRowContext(ctx, "SELECT id FROM chapters WHERE source_id = ? AND external_id = ?",
		sourceRowID, chapterExternalID).Scan(&chapterID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return chapterID, mediaID, err == nil, err
}

func titleSourceKeys(ctx context.Context, q querier, key string) ([]string, error) {
	var order []string
	if v, _, ok, err := register(ctx, q, KindTitleOrder, key, "order"); err != nil {
		return nil, err
	} else if ok {
		_ = json.Unmarshal(v, &order)
	}
	members, err := setElements(ctx, q, KindTitleSource, key)
	if err != nil {
		return nil, err
	}
	live := make(map[string]bool, len(members))
	for _, m := range members {
		in, err := present(ctx, q, KindTitleSource, key, m)
		if err != nil {
			return nil, err
		}
		live[m] = in
	}
	seen := map[string]bool{}
	var out []string
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, k := range order {
		if in, member := live[k]; member && !in {
			continue // removed after the order was shared
		}
		add(k)
	}
	for _, m := range members {
		if live[m] {
			add(m)
		}
	}
	return out, nil
}

func setElements(ctx context.Context, q querier, kind, key string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT element FROM sync_set_adds WHERE kind = ? AND key = ? ORDER BY element`, kind, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func projectTitleSource(ctx context.Context, tx *sql.Tx, t target) (bool, error) {
	if strings.HasPrefix(t.field, sourceIdentityV2Prefix) {
		return projectTitleSourceV2(ctx, tx, t)
	}
	p, ok := splitKey(t.field, 2)
	if !ok {
		return true, nil
	}
	if split, err := splitIfMovedOut(ctx, tx, p[0], p[1]); err != nil || split {
		return err == nil, err
	}
	mediaID, ok, err := resolveMedia(ctx, tx, t.key)
	if err != nil || !ok {
		return false, err
	}
	in, err := present(ctx, tx, KindTitleSource, t.key, t.field)
	if err != nil {
		return false, err
	}
	if in {
		if _, err := titles.AttachIdentityTx(ctx, tx, mediaID, p[0], p[1]); err != nil {
			return false, fmt.Errorf("attach %s to title %d: %w", t.field, mediaID, err)
		}
		return true, nil
	}
	var sourceID, owner int64
	err = tx.QueryRowContext(ctx, `SELECT id, media_id FROM media_sources WHERE kind = 'extension'
		AND package_name = ? AND external_id = ?`, p[0], p[1]).Scan(&sourceID, &owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner != mediaID) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := titles.DetachTx(ctx, tx, sourceID); err != nil {
		return false, err
	}
	return true, nil
}

func projectTitleSourceV2(ctx context.Context, tx *sql.Tx, t target) (bool, error) {
	identity, err := decodeSourceIdentityV2(t.field)
	if err != nil {
		return false, fmt.Errorf("decode title-source membership: %w", err)
	}
	if split, err := splitRepositorySourceIfMovedOut(ctx, tx, t.key, t.field); err != nil || split {
		return err == nil, err
	}
	mediaID, ok, err := resolveMedia(ctx, tx, t.key)
	if err != nil || !ok {
		return false, err
	}
	in, err := present(ctx, tx, KindTitleSource, t.key, t.field)
	if err != nil {
		return false, err
	}
	if in {
		if _, err := titles.AttachRepositorySourceTx(ctx, tx, mediaID,
			identity.RepositoryKey, identity.PackageName, identity.SourceID, identity.ExternalID); err != nil {
			return false, fmt.Errorf("attach exact source %s to title %d: %w", t.field, mediaID, err)
		}
		return true, nil
	}
	if _, err := titles.DetachRepositorySourceTx(ctx, tx,
		identity.RepositoryKey, identity.PackageName, identity.SourceID, identity.ExternalID); err != nil {
		return false, fmt.Errorf("detach exact source %s: %w", t.field, err)
	}
	return true, nil
}

// splitRepositorySourceIfMovedOut preserves chapters/progress when a V2 source
// is moved to a different title. Both membership and owner are resolved by the
// full repository-aware tuple, never by package/external ID alone.
func splitRepositorySourceIfMovedOut(ctx context.Context, tx *sql.Tx, titleKey, sourceKey string) (bool, error) {
	sourceRowID, ownerMediaID, ok, err := resolveSourceIdentityV2(ctx, tx, sourceKey)
	if err != nil || !ok {
		return false, err
	}
	var ownerKey sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT sync_key FROM media WHERE id = ?", ownerMediaID).Scan(&ownerKey); err != nil {
		return false, err
	}
	if !ownerKey.Valid || ownerKey.String == titleKey {
		return false, nil
	}
	ownerStillHas, err := present(ctx, tx, KindTitleSource, ownerKey.String, sourceKey)
	if err != nil || ownerStillHas {
		return false, err
	}
	targetHas, err := present(ctx, tx, KindTitleSource, titleKey, sourceKey)
	if err != nil || !targetHas {
		return false, err
	}
	if _, err := titles.SplitTx(ctx, tx, sourceRowID); err != nil {
		if errors.Is(err, titles.ErrLastSource) {
			return false, nil
		}
		return false, fmt.Errorf("split moved repository source %s: %w", sourceKey, err)
	}
	return true, nil
}

// Splitting rather than removing keeps the source's chapters and progress.
func splitIfMovedOut(ctx context.Context, tx *sql.Tx, pkg, ext string) (bool, error) {
	var sourceID int64
	var ownerKey sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT s.id, m.sync_key FROM media_sources s JOIN media m ON m.id = s.media_id
		WHERE s.kind = 'extension' AND s.package_name = ? AND s.external_id = ?`, pkg, ext).Scan(&sourceID, &ownerKey)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ownerKey.Valid) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	src := titles.Key(pkg, ext)
	stays, err := present(ctx, tx, KindTitleSource, ownerKey.String, src)
	if err != nil || stays {
		return false, err
	}
	for _, k := range []string{src, src + titles.SplitSuffix} {
		if k == ownerKey.String {
			return false, nil // already the title of its own that key names
		}
		moved, err := present(ctx, tx, KindTitleSource, k, src)
		if err != nil {
			return false, err
		}
		if !moved {
			continue
		}
		if _, err := titles.SplitTx(ctx, tx, sourceID); err != nil {
			if errors.Is(err, titles.ErrLastSource) {
				return false, nil // nothing to split it from here
			}
			return false, fmt.Errorf("split %s off: %w", src, err)
		}
		return true, nil
	}
	return false, nil
}

// projectTitleOrder puts a title's sources in the order another device has them.
func projectTitleOrder(ctx context.Context, tx *sql.Tx, t target) (bool, error) {
	v, _, hasOrder, err := register(ctx, tx, KindTitleOrder, t.key, "order")
	if err != nil {
		return false, err
	}
	if hasOrder {
		var keys []string
		if err := json.Unmarshal(v, &keys); err != nil {
			return true, nil
		}
		v2 := false
		for _, key := range keys {
			if strings.HasPrefix(key, sourceIdentityV2Prefix) {
				v2 = true
				break
			}
		}
		if v2 {
			mediaID, ok, err := resolveMedia(ctx, tx, t.key)
			if err != nil || !ok {
				return false, err
			}
			rowIDs := make([]int64, 0, len(keys))
			for _, key := range keys {
				if strings.HasPrefix(key, sourceIdentityV2Prefix) {
					rowID, _, found, err := resolveSourceIdentityV2(ctx, tx, key)
					if err != nil {
						return false, err
					}
					if found {
						rowIDs = append(rowIDs, rowID)
					}
					continue
				}
				p, valid := splitKey(key, 2)
				if !valid {
					return false, fmt.Errorf("%w: malformed legacy title order entry", ErrAmbiguousLegacySourceIdentity)
				}
				rowID, _, found, err := resolveLegacySourceRow(ctx, tx, p[0], p[1])
				if err != nil {
					return false, err
				}
				if found {
					rowIDs = append(rowIDs, rowID)
				}
			}
			if err := titles.OrderSourceRowsTx(ctx, tx, mediaID, rowIDs); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	mediaID, ok, err := resolveMedia(ctx, tx, t.key)
	if err != nil || !ok {
		return false, err
	}
	v, _, ok, err := register(ctx, tx, KindTitleOrder, t.key, "order")
	if err != nil || !ok {
		return err == nil, err
	}
	var order []string
	if err := json.Unmarshal(v, &order); err != nil {
		return true, nil
	}
	return true, titles.OrderTx(ctx, tx, mediaID, order)
}

// readTitleOrder returns a title's sources as keys, active first.
func readTitleOrder(ctx context.Context, q querier, key string) (json.RawMessage, bool, error) {
	mediaID, ok, err := resolveMedia(ctx, q, key)
	if err != nil || !ok {
		return nil, false, err
	}
	rows, err := q.QueryContext(ctx, `SELECT package_name || char(31) || external_id FROM media_sources
		WHERE media_id = ? AND kind = 'extension' AND package_name != '' ORDER BY priority, id`, mediaID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	order := []string{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, false, err
		}
		order = append(order, k)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return mustJSON(order), true, nil
}

func (e *Engine) captureTitleOrder(ctx context.Context, tx *sql.Tx, d dirtyRow, wall int64) (int, error) {
	v, ok, err := readTitleOrder(ctx, tx, d.key)
	if err != nil || !ok {
		return 0, err
	}
	return e.emitSet(ctx, tx, KindTitleOrder, d.key, "order", v, wall)
}
