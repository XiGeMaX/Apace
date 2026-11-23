-- +goose Up
CREATE TABLE static_sites (
    id TEXT PRIMARY KEY,
    entry_path TEXT NOT NULL,
    file_count INTEGER NOT NULL,
    total_size INTEGER NOT NULL,
    files_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

ALTER TABLE tunnel_profiles
ADD COLUMN source_type TEXT NOT NULL DEFAULT 'LOCAL';

ALTER TABLE tunnel_profiles
ADD COLUMN static_site_id TEXT;

CREATE UNIQUE INDEX tunnel_profiles_static_site
ON tunnel_profiles(static_site_id)
WHERE static_site_id IS NOT NULL;

-- +goose Down
DROP INDEX tunnel_profiles_static_site;

ALTER TABLE tunnel_profiles DROP COLUMN static_site_id;
ALTER TABLE tunnel_profiles DROP COLUMN source_type;

DROP TABLE static_sites;
