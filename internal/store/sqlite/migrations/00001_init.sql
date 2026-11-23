-- +goose Up
CREATE TABLE providers (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    core_mode TEXT NOT NULL,
    core_path TEXT NOT NULL DEFAULT '',
    core_version TEXT NOT NULL DEFAULT '',
    core_sha256 TEXT NOT NULL DEFAULT '',
    endpoint TEXT NOT NULL DEFAULT '',
    ssh_host TEXT NOT NULL DEFAULT '',
    ssh_port INTEGER NOT NULL DEFAULT 22,
    ssh_user TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'UNKNOWN',
    last_checked_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

CREATE TABLE tunnel_profiles (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    local_url TEXT NOT NULL,
    provider_id TEXT NOT NULL REFERENCES providers(id),
    is_enabled INTEGER NOT NULL DEFAULT 1,
    auto_start INTEGER NOT NULL DEFAULT 0,
    health_path TEXT NOT NULL DEFAULT '/',
    health_interval_seconds INTEGER NOT NULL DEFAULT 30,
    expected_status_min INTEGER NOT NULL DEFAULT 200,
    expected_status_max INTEGER NOT NULL DEFAULT 399,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE tunnel_runs (
    id TEXT PRIMARY KEY,
    profile_id TEXT NOT NULL REFERENCES tunnel_profiles(id) ON DELETE CASCADE,
    provider_id TEXT NOT NULL REFERENCES providers(id),
    public_url TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL,
    health_score INTEGER NOT NULL DEFAULT 0,
    health_state TEXT NOT NULL DEFAULT 'UNKNOWN',
    latency_ms INTEGER NOT NULL DEFAULT 0,
    local_reachable INTEGER NOT NULL DEFAULT 0,
    public_reachable INTEGER NOT NULL DEFAULT 0,
    last_health_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    ended_at TEXT
);

CREATE UNIQUE INDEX tunnel_runs_one_active
ON tunnel_runs(profile_id)
WHERE state IN ('STARTING', 'ONLINE', 'DEGRADED', 'STOPPING');

CREATE INDEX tunnel_runs_profile_started
ON tunnel_runs(profile_id, started_at DESC);

CREATE TABLE logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id TEXT NOT NULL DEFAULT '',
    provider_id TEXT NOT NULL DEFAULT '',
    level TEXT NOT NULL,
    message TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX logs_run_created ON logs(run_id, id DESC);

CREATE TABLE app_settings (
    key TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE provider_host_keys (
    provider_id TEXT PRIMARY KEY REFERENCES providers(id),
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    fingerprint TEXT NOT NULL,
    verified_at TEXT NOT NULL
);

CREATE TABLE operations (
    id TEXT PRIMARY KEY,
    type TEXT NOT NULL,
    target_resource_id TEXT NOT NULL,
    state TEXT NOT NULL,
    progress INTEGER NOT NULL DEFAULT 0,
    result_json TEXT NOT NULL DEFAULT '',
    error_text TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE idempotency_records (
    key TEXT PRIMARY KEY,
    request_hash TEXT NOT NULL,
    response_status INTEGER NOT NULL,
    response_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE audit_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL,
    detail_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE audit_events;
DROP TABLE idempotency_records;
DROP TABLE operations;
DROP TABLE provider_host_keys;
DROP TABLE app_settings;
DROP TABLE logs;
DROP TABLE tunnel_runs;
DROP TABLE tunnel_profiles;
DROP TABLE providers;

