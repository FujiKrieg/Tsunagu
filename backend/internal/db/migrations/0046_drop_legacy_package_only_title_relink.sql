-- The 0026 trigger reattaches detached sources using package_name alone.
-- Later migrations introduced source/repository-aware relink triggers, but did not
-- remove this legacy trigger. It can override those safeguards on extension insert.
DROP TRIGGER IF EXISTS title_sources_relink;
