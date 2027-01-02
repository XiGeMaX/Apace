-- +goose Up
-- Earlier releases used RFC3339Nano, whose variable fractional width makes
-- lexical timestamp comparisons incorrect within the same second.

CREATE TEMP TABLE canonical_timestamps (
    old_value TEXT PRIMARY KEY,
    normalized_value TEXT NOT NULL
);

INSERT OR IGNORE INTO canonical_timestamps(old_value, normalized_value)
SELECT raw_value, raw_value
FROM (
    SELECT updated_at AS raw_value FROM providers
    UNION SELECT last_checked_at FROM providers
    UNION SELECT created_at FROM tunnel_profiles
    UNION SELECT updated_at FROM tunnel_profiles
    UNION SELECT last_health_at FROM tunnel_runs
    UNION SELECT started_at FROM tunnel_runs
    UNION SELECT ended_at FROM tunnel_runs
    UNION SELECT created_at FROM logs
    UNION SELECT updated_at FROM app_settings
    UNION SELECT verified_at FROM provider_host_keys
    UNION SELECT created_at FROM operations
    UNION SELECT updated_at FROM operations
    UNION SELECT expires_at FROM operations
    UNION SELECT created_at FROM idempotency_records
    UNION SELECT expires_at FROM idempotency_records
    UNION SELECT created_at FROM audit_events
    UNION SELECT created_at FROM static_sites
    UNION SELECT updated_at FROM static_sites
    UNION SELECT last_delivery_at FROM webhook_subscriptions
    UNION SELECT created_at FROM webhook_subscriptions
    UNION SELECT updated_at FROM webhook_subscriptions
    UNION SELECT next_attempt_at FROM webhook_deliveries
    UNION SELECT last_attempt_at FROM webhook_deliveries
    UNION SELECT claimed_until FROM webhook_deliveries
    UNION SELECT created_at FROM webhook_deliveries
    UNION SELECT updated_at FROM webhook_deliveries
) AS timestamps
WHERE raw_value IS NOT NULL AND raw_value <> '';

UPDATE canonical_timestamps
SET normalized_value = CASE
    WHEN instr(old_value, '.') = 0 THEN substr(old_value, 1, 19) || '.000000000Z'
    ELSE substr(old_value, 1, 20) ||
         substr(substr(old_value, 21, length(old_value) - 21) || '000000000', 1, 9) || 'Z'
END;

UPDATE providers
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = providers.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';
UPDATE providers
SET last_checked_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = providers.last_checked_at),
    last_checked_at
)
WHERE last_checked_at IS NOT NULL AND last_checked_at <> '';

UPDATE tunnel_profiles
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = tunnel_profiles.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE tunnel_profiles
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = tunnel_profiles.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';

UPDATE tunnel_runs
SET last_health_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = tunnel_runs.last_health_at),
    last_health_at
)
WHERE last_health_at IS NOT NULL AND last_health_at <> '';
UPDATE tunnel_runs
SET started_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = tunnel_runs.started_at),
    started_at
)
WHERE started_at IS NOT NULL AND started_at <> '';
UPDATE tunnel_runs
SET ended_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = tunnel_runs.ended_at),
    ended_at
)
WHERE ended_at IS NOT NULL AND ended_at <> '';

UPDATE logs
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = logs.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE app_settings
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = app_settings.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';
UPDATE provider_host_keys
SET verified_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = provider_host_keys.verified_at),
    verified_at
)
WHERE verified_at IS NOT NULL AND verified_at <> '';

UPDATE operations
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = operations.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE operations
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = operations.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';
UPDATE operations
SET expires_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = operations.expires_at),
    expires_at
)
WHERE expires_at IS NOT NULL AND expires_at <> '';

UPDATE idempotency_records
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = idempotency_records.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE idempotency_records
SET expires_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = idempotency_records.expires_at),
    expires_at
)
WHERE expires_at IS NOT NULL AND expires_at <> '';

UPDATE audit_events
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = audit_events.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';

UPDATE static_sites
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = static_sites.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE static_sites
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = static_sites.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';

UPDATE webhook_subscriptions
SET last_delivery_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_subscriptions.last_delivery_at),
    last_delivery_at
)
WHERE last_delivery_at IS NOT NULL AND last_delivery_at <> '';
UPDATE webhook_subscriptions
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_subscriptions.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE webhook_subscriptions
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_subscriptions.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';

UPDATE webhook_deliveries
SET next_attempt_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_deliveries.next_attempt_at),
    next_attempt_at
)
WHERE next_attempt_at IS NOT NULL AND next_attempt_at <> '';
UPDATE webhook_deliveries
SET last_attempt_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_deliveries.last_attempt_at),
    last_attempt_at
)
WHERE last_attempt_at IS NOT NULL AND last_attempt_at <> '';
UPDATE webhook_deliveries
SET claimed_until = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_deliveries.claimed_until),
    claimed_until
)
WHERE claimed_until IS NOT NULL AND claimed_until <> '';
UPDATE webhook_deliveries
SET created_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_deliveries.created_at),
    created_at
)
WHERE created_at IS NOT NULL AND created_at <> '';
UPDATE webhook_deliveries
SET updated_at = COALESCE(
    (SELECT normalized_value FROM canonical_timestamps WHERE old_value = webhook_deliveries.updated_at),
    updated_at
)
WHERE updated_at IS NOT NULL AND updated_at <> '';

DROP TABLE canonical_timestamps;

-- +goose Down
SELECT 1;
