-- Cover bookmark reads in the same ordered active-source chapter index.
-- This preserves the existing index name and prefix while avoiding table lookups
-- for the bookmarked value in LibraryChapterMetricsByMediaIDs.
DROP INDEX IF EXISTS idx_chapters_media_source_number;
CREATE INDEX idx_chapters_media_source_number
    ON chapters(media_id, source_id, number, bookmarked);
