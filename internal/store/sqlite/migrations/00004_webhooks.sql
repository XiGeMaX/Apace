-- +goose Up
CREATE TABLE webhook_subscriptions (
    id TEXT PRIMARY KEY,
    tunnel_id TEXT NOT NULL REFERENCES tunnel_profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    state TEXT NOT NULL,
    url_template TEXT NOT NULL,
    body_template TEXT NOT NULL DEFAULT '',
    headers_json TEXT NOT NULL DEFAULT '{}',
    event_types_json TEXT NOT NULL DEFAULT '[]',
    signing_secret TEXT NOT NULL,
    allow_private_targets INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL DEFAULT 1,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_delivery_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX webhook_subscriptions_tunnel
ON webhook_subscriptions(tunnel_id, created_at);

CREATE TABLE webhook_deliveries (
    id TEXT PRIMARY KEY,
    webhook_id TEXT NOT NULL REFERENCES webhook_subscriptions(id) ON DELETE CASCADE,
    tunnel_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    event_json TEXT NOT NULL,
    request_url TEXT NOT NULL,
    request_headers_json TEXT NOT NULL,
    request_body TEXT NOT NULL,
    state TEXT NOT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT NOT NULL,
    last_attempt_at TEXT,
    response_status INTEGER NOT NULL DEFAULT 0,
    response_body TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    claim_token TEXT NOT NULL DEFAULT '',
    claimed_until TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX webhook_deliveries_once
ON webhook_deliveries(webhook_id, event_id);

CREATE INDEX webhook_deliveries_due
ON webhook_deliveries(state, next_attempt_at);

CREATE INDEX webhook_deliveries_webhook_created
ON webhook_deliveries(webhook_id, created_at DESC);

CREATE INDEX webhook_deliveries_event
ON webhook_deliveries(event_id);

-- +goose Down
DROP INDEX webhook_deliveries_event;
DROP INDEX webhook_deliveries_webhook_created;
DROP INDEX webhook_deliveries_due;
DROP INDEX webhook_deliveries_once;
DROP TABLE webhook_deliveries;
DROP INDEX webhook_subscriptions_tunnel;
DROP TABLE webhook_subscriptions;
