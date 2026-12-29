package db

import (
	"fmt"
	"strings"
)

// repositoryIdentityV2RebuildScript rebuilds extension/source identities while
// preserving existing row IDs and every dependent local relation. The legacy
// schema mode is retained for test-only migration prototypes; production runs
// it against the schema after migration 0046.
func repositoryIdentityV2RebuildScript(repoKeys map[int64]string, repositoryProvenanceExists bool) string {
	var script []string
	if !repositoryProvenanceExists {
		script = append(script,
			"ALTER TABLE repositories ADD COLUMN repository_key TEXT;",
			"ALTER TABLE repositories ADD COLUMN archived_at TIMESTAMP;",
			"ALTER TABLE extension_source_variants ADD COLUMN repository_key TEXT;",
		)
	}
	for id, key := range repoKeys {
		script = append(script, fmt.Sprintf("UPDATE repositories SET repository_key = %s WHERE id = %d;", repositoryIdentitySQLString(key), id))
	}
	if !repositoryProvenanceExists {
		script = append(script, "CREATE UNIQUE INDEX idx_repositories_repository_key ON repositories(repository_key);")
	}
	script = append(script,
		"DROP TRIGGER IF EXISTS extension_source_variant_relink;",
		"DROP TRIGGER IF EXISTS extension_source_variant_removed;",
		"DROP TRIGGER IF EXISTS extension_source_default_insert;",
		"DROP TRIGGER IF EXISTS extension_source_default_update;",
		"DROP TRIGGER IF EXISTS extension_source_variant_relink_update;",
		"DROP TRIGGER IF EXISTS mihon_source_relink_insert;",
		"DROP TRIGGER IF EXISTS mihon_source_relink_source_id;",
		"DROP TRIGGER IF EXISTS title_sources_relink;",
		`CREATE TABLE extensions_new (
			id INTEGER PRIMARY KEY,
			-- Legacy SQL callers may omit runtime_id; the insert trigger below
			-- assigns a persistent UUID before the INSERT statement completes.
			runtime_id TEXT UNIQUE,
			repository_id INTEGER NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
			package_name TEXT NOT NULL,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			content_type TEXT NOT NULL CHECK (content_type IN ('manga', 'novel', 'anime')),
			lang TEXT NOT NULL,
			icon_url TEXT,
			icon_local_path TEXT,
			apk_url TEXT NOT NULL,
			jar_url TEXT,
			jar_path TEXT,
			installed BOOLEAN NOT NULL DEFAULT FALSE,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			discovered_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			installed_at TIMESTAMP,
			installed_version TEXT,
			needs_update BOOLEAN GENERATED ALWAYS AS (
				installed AND installed_version IS NOT NULL AND installed_version != version
			) STORED,
			is_nsfw BOOLEAN NOT NULL DEFAULT FALSE,
			supports_latest BOOLEAN NOT NULL DEFAULT TRUE,
			source_id INTEGER NOT NULL DEFAULT 0,
			base_url TEXT NOT NULL DEFAULT '',
			UNIQUE(repository_id, package_name)
		);`,
		`INSERT INTO extensions_new (
			id, runtime_id, repository_id, package_name, name, version, content_type, lang,
			icon_url, icon_local_path, apk_url, jar_url, jar_path, installed, enabled,
			discovered_at, installed_at, installed_version, is_nsfw, supports_latest, source_id, base_url
		)
		SELECT id,
			lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) || '-4' ||
			substr(lower(hex(randomblob(2))), 2) || '-' ||
			substr('89ab', abs(random()) % 4 + 1, 1) || substr(lower(hex(randomblob(2))), 2) || '-' ||
			lower(hex(randomblob(6))),
			repository_id, package_name, name, version, content_type, lang,
			icon_url, icon_local_path, apk_url, jar_url, jar_path, installed, enabled,
			discovered_at, installed_at, installed_version, is_nsfw, supports_latest, source_id, base_url
		FROM extensions;`,
		"DROP TABLE extensions;",
		"ALTER TABLE extensions_new RENAME TO extensions;",
		"CREATE INDEX idx_extensions_repository_id ON extensions(repository_id);",
		"CREATE INDEX idx_extensions_installed ON extensions(installed) WHERE installed = TRUE;",
		`CREATE TRIGGER extensions_assign_runtime_id
		AFTER INSERT ON extensions
		WHEN NEW.runtime_id IS NULL OR NEW.runtime_id = ''
		BEGIN
			UPDATE extensions SET runtime_id =
				lower(hex(randomblob(4))) || '-' ||
				lower(hex(randomblob(2))) || '-4' ||
				substr(lower(hex(randomblob(2))), 2) || '-' ||
				substr('89ab', abs(random()) % 4 + 1, 1) ||
				substr(lower(hex(randomblob(2))), 2) || '-' ||
				lower(hex(randomblob(6)))
			WHERE id = NEW.id;
		END;`,
		`CREATE TABLE extension_source_variants_new (
			repository_key TEXT,
			package_name TEXT NOT NULL,
			source_id INTEGER NOT NULL,
			extension_id INTEGER REFERENCES extensions(id) ON DELETE SET NULL,
			name TEXT NOT NULL DEFAULT '',
			lang TEXT NOT NULL DEFAULT 'all',
			icon_url TEXT,
			content_type TEXT NOT NULL DEFAULT 'manga',
			supports_latest BOOLEAN NOT NULL DEFAULT TRUE,
			base_url TEXT NOT NULL DEFAULT '',
			is_preferred BOOLEAN NOT NULL DEFAULT FALSE,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			available BOOLEAN NOT NULL DEFAULT TRUE CHECK (available IN (TRUE, FALSE)),
			PRIMARY KEY(repository_key, package_name, source_id)
		);`,
		`INSERT INTO extension_source_variants_new (
			rowid, repository_key, package_name, source_id, extension_id, name, lang, icon_url,
			content_type, supports_latest, base_url, is_preferred, updated_at, available
		)
		SELECT v.rowid,
			COALESCE(v.repository_key,
				CASE WHEN r.index_url = 'local:sideload' AND e.apk_url != '' THEN NULL ELSE r.repository_key END),
			v.package_name, v.source_id, v.extension_id, v.name, v.lang, v.icon_url,
			v.content_type, v.supports_latest, v.base_url, v.is_preferred, v.updated_at, v.available
		FROM extension_source_variants v
		LEFT JOIN extensions e ON e.id = v.extension_id AND e.package_name = v.package_name
		LEFT JOIN repositories r ON r.id = e.repository_id;`,
		"DROP TABLE extension_source_variants;",
		"ALTER TABLE extension_source_variants_new RENAME TO extension_source_variants;",
		"CREATE INDEX idx_extension_source_variants_extension ON extension_source_variants(extension_id);",
		"CREATE INDEX idx_extension_source_variants_source_id ON extension_source_variants(source_id);",
		`CREATE UNIQUE INDEX idx_extension_source_variants_unknown_identity
			ON extension_source_variants(package_name, source_id)
			WHERE repository_key IS NULL;`,
	)
	if !repositoryProvenanceExists {
		script = append(script,
			"ALTER TABLE media_sources ADD COLUMN repository_key TEXT;",
			"ALTER TABLE media_sources ADD COLUMN repository_name TEXT;",
		)
	}
	script = append(script,
		`UPDATE media_sources
		SET repository_key = COALESCE(repository_key, (
			SELECT CASE WHEN r.index_url = 'local:sideload' AND e.apk_url != '' THEN NULL ELSE r.repository_key END
			FROM extensions e JOIN repositories r ON r.id = e.repository_id
			WHERE e.id = media_sources.extension_id
			  AND media_sources.kind = 'extension'
			  AND media_sources.package_name != ''
			  AND media_sources.package_name = e.package_name
		)),
		repository_name = COALESCE(repository_name, (
			SELECT CASE
				WHEN r.index_url = 'local:sideload' AND e.apk_url != '' THEN NULL
				WHEN r.index_url = 'local:sideload' THEN 'Sideloaded'
				ELSE COALESCE(NULLIF(r.name, ''), r.index_url)
			END
			FROM extensions e JOIN repositories r ON r.id = e.repository_id
			WHERE e.id = media_sources.extension_id
			  AND media_sources.kind = 'extension'
			  AND media_sources.package_name != ''
			  AND media_sources.package_name = e.package_name
		))
		WHERE extension_id IS NOT NULL;`,
		"DROP INDEX IF EXISTS idx_media_sources_identity;",
		"DROP INDEX IF EXISTS idx_media_sources_repository_identity;",
		`CREATE UNIQUE INDEX idx_media_sources_repository_identity
			ON media_sources(repository_key, package_name, COALESCE(legacy_source_id, 0), external_id)
			WHERE kind = 'extension' AND repository_key IS NOT NULL AND package_name != '';`,
		`CREATE UNIQUE INDEX idx_media_sources_unknown_identity
			ON media_sources(package_name, COALESCE(legacy_source_id, 0), external_id)
			WHERE kind = 'extension' AND repository_key IS NULL AND package_name != '';`,
		`CREATE TRIGGER extension_source_variant_relink_insert_v2
		AFTER INSERT ON extension_source_variants
		WHEN NEW.extension_id IS NOT NULL AND NEW.available = TRUE AND NEW.package_name != ''
		 AND EXISTS (
			SELECT 1 FROM extensions owner_extension
			WHERE owner_extension.id = NEW.extension_id
			  AND owner_extension.package_name = NEW.package_name
			  AND (
				  NEW.repository_key IS NULL
				  OR owner_extension.repository_id = (
					  SELECT id FROM repositories WHERE repository_key = NEW.repository_key
				  )
			  )
		 )
		BEGIN
			UPDATE media_sources
			SET extension_id = NEW.extension_id,
				extension_name = NEW.name,
				extension_removed_at = NULL
			WHERE kind = 'extension'
			  AND (
			  repository_key = NEW.repository_key
			  OR (
				  repository_key IS NULL
				  AND (
					  extension_id = NEW.extension_id
					  OR (SELECT COUNT(*) FROM extensions candidate WHERE candidate.package_name = NEW.package_name) = 1
				  )
			  )
		  )
			  AND package_name = NEW.package_name
			  AND legacy_source_id = NEW.source_id
			  AND (extension_id IS NULL OR extension_id = NEW.extension_id);
		END;`,
		`CREATE TRIGGER extension_source_variant_relink_update_v2
		AFTER UPDATE OF extension_id, available ON extension_source_variants
		WHEN NEW.extension_id IS NOT NULL AND NEW.available = TRUE AND NEW.package_name != ''
		 AND EXISTS (
			SELECT 1 FROM extensions owner_extension
			WHERE owner_extension.id = NEW.extension_id
			  AND owner_extension.package_name = NEW.package_name
			  AND (
				  NEW.repository_key IS NULL
				  OR owner_extension.repository_id = (
					  SELECT id FROM repositories WHERE repository_key = NEW.repository_key
				  )
			  )
		 )
		BEGIN
			UPDATE media_sources
			SET extension_id = NEW.extension_id,
				extension_name = NEW.name,
				extension_removed_at = NULL
			WHERE kind = 'extension'
			  AND (
			  repository_key = NEW.repository_key
			  OR (
				  repository_key IS NULL
				  AND (
					  extension_id = NEW.extension_id
					  OR (SELECT COUNT(*) FROM extensions candidate WHERE candidate.package_name = NEW.package_name) = 1
				  )
			  )
		  )
			  AND package_name = NEW.package_name
			  AND legacy_source_id = NEW.source_id
			  AND (extension_id IS NULL OR extension_id = NEW.extension_id);
		END;`,
		`CREATE TRIGGER extension_source_variant_removed_v2
		AFTER DELETE ON extension_source_variants
		WHEN OLD.extension_id IS NOT NULL
		BEGIN
			UPDATE media_sources
			SET extension_id = NULL,
				extension_removed_at = CURRENT_TIMESTAMP
			WHERE kind = 'extension'
			  AND repository_key IS OLD.repository_key
			  AND package_name = OLD.package_name
			  AND legacy_source_id = OLD.source_id
			  AND extension_id = OLD.extension_id;
		END;`,
		`CREATE TRIGGER extension_source_default_insert_v2
		AFTER INSERT ON extensions
		WHEN NEW.source_id != 0 AND NEW.package_name != ''
		  AND NOT EXISTS (
			SELECT 1 FROM repositories r
			WHERE r.id = NEW.repository_id
			  AND r.index_url = 'local:sideload'
			  AND NEW.apk_url != ''
		  )
		BEGIN
			INSERT INTO extension_source_variants
				(repository_key, package_name, source_id, extension_id, name, lang, icon_url,
				 content_type, supports_latest, base_url, is_preferred, available)
			SELECT r.repository_key, NEW.package_name, NEW.source_id, NEW.id, NEW.name, NEW.lang,
				NEW.icon_url, NEW.content_type, NEW.supports_latest, NEW.base_url, TRUE, TRUE
			FROM repositories r
			WHERE r.id = NEW.repository_id AND r.repository_key IS NOT NULL
			ON CONFLICT(repository_key, package_name, source_id) DO UPDATE SET
				extension_id = excluded.extension_id,
				name = excluded.name,
				lang = excluded.lang,
				icon_url = excluded.icon_url,
				content_type = excluded.content_type,
				supports_latest = excluded.supports_latest,
				base_url = excluded.base_url,
				is_preferred = TRUE,
				available = TRUE,
				updated_at = CURRENT_TIMESTAMP;
		END;`,
		`CREATE TRIGGER extension_source_default_update_v2
		AFTER UPDATE OF source_id ON extensions
		WHEN NEW.source_id != 0 AND OLD.source_id IS NOT NEW.source_id AND NEW.package_name != ''
		  AND NOT EXISTS (
			SELECT 1 FROM repositories r
			WHERE r.id = NEW.repository_id
			  AND r.index_url = 'local:sideload'
			  AND NEW.apk_url != ''
		  )
		BEGIN
			UPDATE extension_source_variants
			SET is_preferred = FALSE, updated_at = CURRENT_TIMESTAMP
			WHERE repository_key = (SELECT repository_key FROM repositories WHERE id = NEW.repository_id)
			  AND package_name = NEW.package_name;
			INSERT INTO extension_source_variants
				(repository_key, package_name, source_id, extension_id, name, lang, icon_url,
				 content_type, supports_latest, base_url, is_preferred, available)
			SELECT r.repository_key, NEW.package_name, NEW.source_id, NEW.id, NEW.name, NEW.lang,
				NEW.icon_url, NEW.content_type, NEW.supports_latest, NEW.base_url, TRUE, TRUE
			FROM repositories r
			WHERE r.id = NEW.repository_id AND r.repository_key IS NOT NULL
			ON CONFLICT(repository_key, package_name, source_id) DO UPDATE SET
				extension_id = excluded.extension_id,
				name = excluded.name,
				lang = excluded.lang,
				icon_url = excluded.icon_url,
				content_type = excluded.content_type,
				supports_latest = excluded.supports_latest,
				base_url = excluded.base_url,
				is_preferred = TRUE,
				available = TRUE,
				updated_at = CURRENT_TIMESTAMP;
		END;`,
	)
	script = append(script,
		`CREATE TRIGGER mihon_source_relink_insert_v2
		AFTER INSERT ON extensions
		WHEN NEW.source_id != 0 AND NEW.package_name != ''
		 AND EXISTS (
			SELECT 1 FROM repositories owner_repo
			WHERE owner_repo.id = NEW.repository_id
			  AND (owner_repo.index_url != 'local:sideload' OR NEW.apk_url = '')
		 )
		BEGIN
			UPDATE media_sources
			SET extension_id = NEW.id,
				extension_name = NEW.name,
				package_name = NEW.package_name,
				repository_key = COALESCE(repository_key, (
					SELECT r.repository_key FROM repositories r WHERE r.id = NEW.repository_id
				)),
				repository_name = COALESCE(repository_name, (
					SELECT COALESCE(NULLIF(r.name, ''), r.index_url)
					FROM repositories r WHERE r.id = NEW.repository_id
				)),
				extension_removed_at = NULL
			WHERE kind = 'extension'
			  AND package_name = NEW.package_name
			  AND extension_id IS NULL
			  AND legacy_source_id = NEW.source_id
			  AND (
				  repository_key = (SELECT repository_key FROM repositories WHERE id = NEW.repository_id)
				  OR (
					  repository_key IS NULL
					  AND (SELECT COUNT(*) FROM extensions candidate WHERE candidate.package_name = NEW.package_name) = 1
				  )
			  )
			  AND NOT EXISTS (
				  SELECT 1 FROM media_sources existing
				  WHERE existing.id != media_sources.id
					AND existing.kind = 'extension'
					AND existing.package_name = NEW.package_name
					AND existing.external_id = media_sources.external_id
					AND COALESCE(existing.legacy_source_id, 0) = COALESCE(media_sources.legacy_source_id, 0)
					AND (
						existing.repository_key = (SELECT repository_key FROM repositories WHERE id = NEW.repository_id)
						OR (existing.repository_key IS NULL AND media_sources.repository_key IS NULL)
					)
			  );
		END;`,
		`CREATE TRIGGER mihon_source_relink_source_id_v2
		AFTER UPDATE OF source_id ON extensions
		WHEN NEW.source_id != 0 AND NEW.source_id IS NOT OLD.source_id AND NEW.package_name != ''
		 AND EXISTS (
			SELECT 1 FROM repositories owner_repo
			WHERE owner_repo.id = NEW.repository_id
			  AND (owner_repo.index_url != 'local:sideload' OR NEW.apk_url = '')
		 )
		BEGIN
			UPDATE media_sources
			SET extension_id = NEW.id,
				extension_name = NEW.name,
				package_name = NEW.package_name,
				repository_key = COALESCE(repository_key, (
					SELECT r.repository_key FROM repositories r WHERE r.id = NEW.repository_id
				)),
				repository_name = COALESCE(repository_name, (
					SELECT COALESCE(NULLIF(r.name, ''), r.index_url)
					FROM repositories r WHERE r.id = NEW.repository_id
				)),
				extension_removed_at = NULL
			WHERE kind = 'extension'
			  AND package_name = NEW.package_name
			  AND extension_id IS NULL
			  AND legacy_source_id = NEW.source_id
			  AND (
				  repository_key = (SELECT repository_key FROM repositories WHERE id = NEW.repository_id)
				  OR (
					  repository_key IS NULL
					  AND (SELECT COUNT(*) FROM extensions candidate WHERE candidate.package_name = NEW.package_name) = 1
				  )
			  )
			  AND NOT EXISTS (
				  SELECT 1 FROM media_sources existing
				  WHERE existing.id != media_sources.id
					AND existing.kind = 'extension'
					AND existing.package_name = NEW.package_name
					AND existing.external_id = media_sources.external_id
					AND COALESCE(existing.legacy_source_id, 0) = COALESCE(media_sources.legacy_source_id, 0)
					AND (
						existing.repository_key = (SELECT repository_key FROM repositories WHERE id = NEW.repository_id)
						OR (existing.repository_key IS NULL AND media_sources.repository_key IS NULL)
					)
			  );
		END;`,

	)

	return strings.Join(script, "\n")
}


func repositoryIdentitySQLString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
