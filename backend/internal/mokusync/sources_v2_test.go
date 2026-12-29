package mokusync

import (
	"errors"
	"testing"
)

func TestRepositoryAwareChapterResolutionKeepsLanguageVariantsSeparate(t *testing.T) {
	n := newNode(t, "local", []int{0})
	n.exec("UPDATE extensions SET source_id = 11111 WHERE id = 1")
	n.exec("UPDATE media_sources SET legacy_source_id = 11111 WHERE extension_id = 1 AND external_id = ?", mediaExt(0))

	// The same package and entry can expose a second language Source ID. V1
	// cannot tell these rows apart; V2 must resolve each chapter to its own row.
	n.exec("INSERT INTO media_sources (media_id, kind, extension_id, extension_name, package_name, external_id, title, priority, legacy_source_id) VALUES (?, 'extension', 1, 'Example', 'example.source', ?, 'Example PT-BR', 1, 22222)",
		n.mediaID(0), mediaExt(0))
	var englishSourceRow, portugueseSourceRow int64
	if err := n.db.QueryRowContext(n.ctx, "SELECT id FROM media_sources WHERE media_id = ? AND legacy_source_id = 11111", n.mediaID(0)).Scan(&englishSourceRow); err != nil {
		t.Fatal(err)
	}
	if err := n.db.QueryRowContext(n.ctx, "SELECT id FROM media_sources WHERE media_id = ? AND legacy_source_id = 22222", n.mediaID(0)).Scan(&portugueseSourceRow); err != nil {
		t.Fatal(err)
	}
	n.exec("INSERT INTO chapters (media_id, source_id, external_id, title, number) VALUES (?, ?, '/chapter/shared', 'English chapter', 1), (?, ?, '/chapter/shared', 'Capítulo em português', 1)",
		n.mediaID(0), englishSourceRow, n.mediaID(0), portugueseSourceRow)

	englishIdentity, ok, err := sourceIdentityForMediaSourceV2(n.ctx, n.db, englishSourceRow)
	if err != nil || !ok {
		t.Fatalf("resolve English source identity: ok=%v err=%v", ok, err)
	}
	portugueseIdentity, ok, err := sourceIdentityForMediaSourceV2(n.ctx, n.db, portugueseSourceRow)
	if err != nil || !ok {
		t.Fatalf("resolve Portuguese source identity: ok=%v err=%v", ok, err)
	}
	if englishIdentity.RepositoryKey != portugueseIdentity.RepositoryKey ||
		englishIdentity.PackageName != portugueseIdentity.PackageName ||
		englishIdentity.ExternalID != portugueseIdentity.ExternalID ||
		englishIdentity.SourceID == portugueseIdentity.SourceID {
		t.Fatalf("fixture must differ only by exact Source ID: EN=%+v PT-BR=%+v", englishIdentity, portugueseIdentity)
	}

	englishKey, err := encodeSourceIdentityV2(englishIdentity)
	if err != nil {
		t.Fatal(err)
	}
	portugueseKey, err := encodeSourceIdentityV2(portugueseIdentity)
	if err != nil {
		t.Fatal(err)
	}
	englishChapterKey, err := encodeChapterIdentityV2(englishKey, "/chapter/shared")
	if err != nil {
		t.Fatal(err)
	}
	portugueseChapterKey, err := encodeChapterIdentityV2(portugueseKey, "/chapter/shared")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []struct {
		sourceKey  string
		chapterKey string
		sourceRow  int64
		chapter    string
	}{
		{sourceKey: englishKey, chapterKey: englishChapterKey, sourceRow: englishSourceRow, chapter: "English chapter"},
		{sourceKey: portugueseKey, chapterKey: portugueseChapterKey, sourceRow: portugueseSourceRow, chapter: "Capítulo em português"},
	} {
		gotSourceRow, gotMediaID, found, err := resolveSourceIdentityV2(n.ctx, n.db, want.sourceKey)
		if err != nil || !found || gotSourceRow != want.sourceRow || gotMediaID != n.mediaID(0) {
			t.Fatalf("resolve V2 source row: got=(%d,%d,%v,%v), want row=%d media=%d",
				gotSourceRow, gotMediaID, found, err, want.sourceRow, n.mediaID(0))
		}
		chapterID, mediaID, found, err := resolveChapter(n.ctx, n.db, want.chapterKey)
		if err != nil || !found || mediaID != n.mediaID(0) {
			t.Fatalf("resolve V2 chapter: got=(%d,%d,%v,%v), want title media %d",
				chapterID, mediaID, found, err, n.mediaID(0))
		}
		var rowSourceID int64
		var title string
		if err := n.db.QueryRowContext(n.ctx, "SELECT source_id, title FROM chapters WHERE id = ?", chapterID).
			Scan(&rowSourceID, &title); err != nil {
			t.Fatal(err)
		}
		if rowSourceID != want.sourceRow || title != want.chapter {
			t.Fatalf("V2 chapter resolved to source row %d/title %q, want %d/%q",
				rowSourceID, title, want.sourceRow, want.chapter)
		}
	}

	legacyKey := "example.source" + KeySep + mediaExt(0)
	if _, _, err := mediaBySource(n.ctx, n.db, legacyKey); !errors.Is(err, ErrAmbiguousLegacySourceIdentity) {
		t.Fatalf("ambiguous V1 source lookup error = %v, want ErrAmbiguousLegacySourceIdentity", err)
	}
	legacyChapterKey := legacyKey + KeySep + "/chapter/shared"
	if _, _, _, err := resolveChapter(n.ctx, n.db, legacyChapterKey); !errors.Is(err, ErrAmbiguousLegacySourceIdentity) {
		t.Fatalf("ambiguous V1 chapter lookup error = %v, want ErrAmbiguousLegacySourceIdentity", err)
	}
}

func TestRepositoryAwareSourceResolutionSurvivesExtensionRemoval(t *testing.T) {
	n := newNode(t, "local", []int{0})
	n.exec("UPDATE extensions SET source_id = 4242 WHERE id = 1")
	sourceRow := mediaSourceIDForTitle(n, 0)
	n.exec("UPDATE media_sources SET legacy_source_id = 4242 WHERE id = ?", sourceRow)
	identity, ok, err := sourceIdentityForMediaSourceV2(n.ctx, n.db, sourceRow)
	if err != nil || !ok {
		t.Fatalf("resolve source identity before removal: ok=%v err=%v", ok, err)
	}
	key, err := encodeSourceIdentityV2(identity)
	if err != nil {
		t.Fatal(err)
	}

	// Provenance is retained on the source row when its extension owner goes away.
	n.exec("UPDATE media_sources SET extension_id = NULL, extension_removed_at = CURRENT_TIMESTAMP WHERE id = ?", sourceRow)
	gotSource, gotMedia, ok, err := resolveSourceIdentityV2(n.ctx, n.db, key)
	if err != nil || !ok || gotSource != sourceRow || gotMedia != n.mediaID(0) {
		t.Fatalf("detached V2 source resolved to (%d,%d,%v,%v), want row=%d media=%d",
			gotSource, gotMedia, ok, err, sourceRow, n.mediaID(0))
	}

	chapterKey, err := encodeChapterIdentityV2(key, chapterExt(0))
	if err != nil {
		t.Fatal(err)
	}
	chapterID, mediaID, ok, err := resolveChapter(n.ctx, n.db, chapterKey)
	if err != nil || !ok || mediaID != n.mediaID(0) {
		t.Fatalf("detached V2 chapter resolved to (%d,%d,%v,%v)", chapterID, mediaID, ok, err)
	}
}
