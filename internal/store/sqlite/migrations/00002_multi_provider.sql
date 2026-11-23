-- +goose Up
CREATE TABLE tunnel_profile_providers (
    profile_id TEXT NOT NULL REFERENCES tunnel_profiles(id) ON DELETE CASCADE,
    provider_id TEXT NOT NULL REFERENCES providers(id),
    sort_order INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (profile_id, provider_id)
);

CREATE INDEX tunnel_profile_providers_order
ON tunnel_profile_providers(profile_id, sort_order);

INSERT INTO tunnel_profile_providers(profile_id, provider_id, sort_order)
SELECT id, provider_id, 0
FROM tunnel_profiles;

DROP INDEX tunnel_runs_one_active;

CREATE UNIQUE INDEX tunnel_runs_one_active
ON tunnel_runs(profile_id, provider_id)
WHERE state IN ('STARTING', 'ONLINE', 'DEGRADED', 'STOPPING');

-- +goose Down
DROP INDEX tunnel_runs_one_active;

CREATE UNIQUE INDEX tunnel_runs_one_active
ON tunnel_runs(profile_id)
WHERE state IN ('STARTING', 'ONLINE', 'DEGRADED', 'STOPPING');

DROP TABLE tunnel_profile_providers;
