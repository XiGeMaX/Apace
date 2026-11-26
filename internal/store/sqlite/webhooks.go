package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
)

func (s *Store) Webhooks(ctx context.Context, tunnelID string) ([]domain.Webhook, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, tunnel_id, name, state, url_template, body_template, headers_json,
       event_types_json, signing_secret, allow_private_targets, version,
       consecutive_failures, last_delivery_at, last_error, created_at, updated_at
FROM webhook_subscriptions
WHERE tunnel_id = ?
ORDER BY created_at, id`, tunnelID)
	if err != nil {
		return nil, fmt.Errorf("querying webhooks: %w", err)
	}
	defer rows.Close()
	result := make([]domain.Webhook, 0)
	for rows.Next() {
		webhook, scanErr := scanWebhook(rows, true)
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, webhook)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating webhooks: %w", err)
	}
	return result, nil
}

func (s *Store) WebhooksSince(
	ctx context.Context,
	tunnelID string,
	since time.Time,
) ([]domain.Webhook, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, tunnel_id, name, state, url_template, body_template, headers_json,
       event_types_json, signing_secret, allow_private_targets, version,
       consecutive_failures, last_delivery_at, last_error, created_at, updated_at
FROM webhook_subscriptions
WHERE tunnel_id = ? AND updated_at >= ?
ORDER BY created_at, id`, tunnelID, timeText(since))
	if err != nil {
		return nil, fmt.Errorf("querying recent webhooks: %w", err)
	}
	defer rows.Close()
	result := make([]domain.Webhook, 0)
	for rows.Next() {
		webhook, scanErr := scanWebhook(rows, true)
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, webhook)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating recent webhooks: %w", err)
	}
	return result, nil
}

func (s *Store) Webhook(ctx context.Context, id string) (domain.Webhook, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, tunnel_id, name, state, url_template, body_template, headers_json,
       event_types_json, signing_secret, allow_private_targets, version,
       consecutive_failures, last_delivery_at, last_error, created_at, updated_at
FROM webhook_subscriptions
WHERE id = ?`, id)
	webhook, err := scanWebhook(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Webhook{}, domain.ErrNotFound
	}
	return webhook, err
}

func (s *Store) CreateWebhook(ctx context.Context, webhook domain.Webhook) (domain.Webhook, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return domain.Webhook{}, fmt.Errorf("creating webhook id: %w", err)
	}
	now := time.Now().UTC()
	webhook.ID = id.String()
	webhook.Version = 1
	webhook.CreatedAt = now
	webhook.UpdatedAt = now
	if webhook.State == "" {
		webhook.State = domain.WebhookStateActive
	}
	headers, err := json.Marshal(webhook.Headers)
	if err != nil {
		return domain.Webhook{}, fmt.Errorf("encoding webhook headers: %w", err)
	}
	eventTypes, err := json.Marshal(webhook.EventTypes)
	if err != nil {
		return domain.Webhook{}, fmt.Errorf("encoding webhook event types: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO webhook_subscriptions(
    id, tunnel_id, name, state, url_template, body_template, headers_json,
    event_types_json, signing_secret, allow_private_targets, version,
    consecutive_failures, last_error, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?, ?)`,
		webhook.ID, webhook.TunnelID, webhook.Name, webhook.State, webhook.URLTemplate,
		webhook.BodyTemplate, string(headers), string(eventTypes), webhook.SigningSecretValue(),
		webhook.AllowPrivateTargets, webhook.Version, timeText(webhook.CreatedAt), timeText(webhook.UpdatedAt),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			return domain.Webhook{}, domain.ErrNotFound
		}
		return domain.Webhook{}, fmt.Errorf("creating webhook: %w", err)
	}
	return webhook, nil
}

func (s *Store) UpdateWebhook(ctx context.Context, webhook domain.Webhook) error {
	headers, err := json.Marshal(webhook.Headers)
	if err != nil {
		return fmt.Errorf("encoding webhook headers: %w", err)
	}
	eventTypes, err := json.Marshal(webhook.EventTypes)
	if err != nil {
		return fmt.Errorf("encoding webhook event types: %w", err)
	}
	result, err := s.db.ExecContext(ctx, `
UPDATE webhook_subscriptions
SET name = ?, state = ?, url_template = ?, body_template = ?, headers_json = ?,
    event_types_json = ?, signing_secret = ?, allow_private_targets = ?,
    version = version + 1, last_error = ?, updated_at = ?
WHERE id = ? AND version = ?`,
		webhook.Name, webhook.State, webhook.URLTemplate, webhook.BodyTemplate,
		string(headers), string(eventTypes), webhook.SigningSecretValue(),
		webhook.AllowPrivateTargets, webhook.LastError, timeText(time.Now().UTC()),
		webhook.ID, webhook.Version,
	)
	if err != nil {
		return fmt.Errorf("updating webhook %s: %w", webhook.ID, err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

func (s *Store) DeleteWebhook(ctx context.Context, tunnelID, id string) error {
	result, err := s.db.ExecContext(ctx, `
DELETE FROM webhook_subscriptions WHERE id = ? AND tunnel_id = ?`, id, tunnelID)
	if err != nil {
		return fmt.Errorf("deleting webhook: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) EnqueueWebhookDeliveries(
	ctx context.Context,
	deliveries []domain.WebhookDelivery,
) (int, error) {
	if len(deliveries) == 0 {
		return 0, nil
	}
	inserted := 0
	for _, delivery := range deliveries {
		eventJSON, err := json.Marshal(delivery.Event)
		if err != nil {
			return inserted, fmt.Errorf("encoding webhook event: %w", err)
		}
		headersJSON, err := json.Marshal(delivery.RequestHeaders)
		if err != nil {
			return inserted, fmt.Errorf("encoding webhook request headers: %w", err)
		}
		result, err := s.db.ExecContext(ctx, `
INSERT OR IGNORE INTO webhook_deliveries(
    id, webhook_id, tunnel_id, event_id, event_type, event_json,
    request_url, request_headers_json, request_body, state, attempt_count,
    next_attempt_at, response_status, response_body, last_error, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', '', ?, ?)`,
			delivery.ID, delivery.WebhookID, delivery.TunnelID, delivery.EventID,
			delivery.EventType, string(eventJSON), delivery.RequestURL,
			string(headersJSON), delivery.RequestBody, delivery.State,
			delivery.AttemptCount, timeText(delivery.NextAttemptAt),
			timeText(delivery.CreatedAt), timeText(delivery.UpdatedAt),
		)
		if err != nil {
			return inserted, fmt.Errorf("enqueueing webhook delivery: %w", err)
		}
		affected, _ := result.RowsAffected()
		inserted += int(affected)
	}
	return inserted, nil
}

func (s *Store) LeaseDueWebhookDeliveries(
	ctx context.Context,
	now time.Time,
	limit int,
	lease time.Duration,
) ([]domain.WebhookDelivery, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	tokenID, err := uuid.NewV7()
	if err != nil {
		return nil, "", err
	}
	token := tokenID.String()
	rows, err := s.db.QueryContext(ctx, `
SELECT d.id, d.webhook_id, d.tunnel_id, d.event_id, d.event_type, d.event_json,
       d.request_url, d.request_headers_json, d.request_body, d.state,
       d.attempt_count, d.next_attempt_at, d.last_attempt_at, d.response_status,
       d.response_body, d.last_error, d.created_at, d.updated_at
FROM webhook_deliveries d
JOIN webhook_subscriptions w ON w.id = d.webhook_id
WHERE d.state IN ('PENDING', 'RETRYING')
  AND d.next_attempt_at <= ?
  AND w.state = 'ACTIVE'
  AND (d.claimed_until IS NULL OR d.claimed_until <= ?)
ORDER BY d.next_attempt_at, d.created_at
LIMIT ?`, timeText(now), timeText(now), limit)
	if err != nil {
		return nil, "", fmt.Errorf("querying due webhook deliveries: %w", err)
	}
	candidates := make([]domain.WebhookDelivery, 0, limit)
	for rows.Next() {
		delivery, scanErr := scanWebhookDelivery(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, "", scanErr
		}
		candidates = append(candidates, delivery)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, "", fmt.Errorf("iterating due webhook deliveries: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, "", err
	}

	claimed := make([]domain.WebhookDelivery, 0, len(candidates))
	for _, delivery := range candidates {
		result, claimErr := s.db.ExecContext(ctx, `
UPDATE webhook_deliveries
SET claim_token = ?, claimed_until = ?, updated_at = ?
WHERE id = ? AND state IN ('PENDING', 'RETRYING')
  AND (claimed_until IS NULL OR claimed_until <= ?)`,
			token, timeText(now.Add(lease)), timeText(now), delivery.ID, timeText(now),
		)
		if claimErr != nil {
			return nil, "", fmt.Errorf("claiming webhook delivery %s: %w", delivery.ID, claimErr)
		}
		affected, _ := result.RowsAffected()
		if affected == 1 {
			claimed = append(claimed, delivery)
		}
	}
	return claimed, token, nil
}

func (s *Store) UpdateWebhookDelivery(
	ctx context.Context,
	delivery domain.WebhookDelivery,
	claimToken string,
) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE webhook_deliveries
SET state = ?, attempt_count = ?, next_attempt_at = ?, last_attempt_at = ?,
    response_status = ?, response_body = ?, last_error = ?, claim_token = '',
    claimed_until = NULL, updated_at = ?
WHERE id = ? AND claim_token = ?`,
		delivery.State, delivery.AttemptCount, timeText(delivery.NextAttemptAt),
		timePtrText(delivery.LastAttemptAt), delivery.ResponseStatus,
		delivery.ResponseBody, delivery.LastError, timeText(time.Now().UTC()),
		delivery.ID, claimToken,
	)
	if err != nil {
		return fmt.Errorf("updating webhook delivery %s: %w", delivery.ID, err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrConflict
	}
	return nil
}

func (s *Store) ReleaseWebhookDeliveryClaim(
	ctx context.Context,
	id string,
	claimToken string,
) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE webhook_deliveries
SET claim_token = '', claimed_until = NULL, updated_at = ?
WHERE id = ? AND claim_token = ?`, timeText(time.Now().UTC()), id, claimToken)
	if err != nil {
		return fmt.Errorf("releasing webhook delivery claim: %w", err)
	}
	return nil
}

func (s *Store) CompleteWebhookDelivery(
	ctx context.Context,
	delivery domain.WebhookDelivery,
	claimToken string,
	terminal bool,
	success bool,
	failureThreshold int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting webhook delivery transaction: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
UPDATE webhook_deliveries
SET state = ?, attempt_count = ?, next_attempt_at = ?, last_attempt_at = ?,
    response_status = ?, response_body = ?, last_error = ?, claim_token = '',
    claimed_until = NULL, updated_at = ?
WHERE id = ? AND claim_token = ?`,
		delivery.State, delivery.AttemptCount, timeText(delivery.NextAttemptAt),
		timePtrText(delivery.LastAttemptAt), delivery.ResponseStatus,
		delivery.ResponseBody, delivery.LastError, timeText(time.Now().UTC()),
		delivery.ID, claimToken,
	)
	if err != nil {
		return fmt.Errorf("updating webhook delivery %s: %w", delivery.ID, err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrConflict
	}
	if success {
		_, err = tx.ExecContext(ctx, `
UPDATE webhook_subscriptions
SET consecutive_failures = 0, last_delivery_at = ?, last_error = '', updated_at = ?
WHERE id = ?`, timeText(time.Now().UTC()), timeText(time.Now().UTC()), delivery.WebhookID)
	} else if terminal {
		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `
UPDATE webhook_subscriptions
SET consecutive_failures = consecutive_failures + 1,
    state = CASE WHEN consecutive_failures + 1 >= ? THEN 'DISABLED' ELSE state END,
    last_delivery_at = ?, last_error = ?, updated_at = ?
WHERE id = ?`, failureThreshold, timeText(now), delivery.LastError, timeText(now), delivery.WebhookID)
	}
	if err != nil {
		return fmt.Errorf("updating webhook health: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing webhook delivery: %w", err)
	}
	return nil
}

func (s *Store) WebhookDelivery(ctx context.Context, id string) (domain.WebhookDelivery, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, webhook_id, tunnel_id, event_id, event_type, event_json,
       request_url, request_headers_json, request_body, state,
       attempt_count, next_attempt_at, last_attempt_at, response_status,
       response_body, last_error, created_at, updated_at
FROM webhook_deliveries WHERE id = ?`, id)
	delivery, err := scanWebhookDelivery(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WebhookDelivery{}, domain.ErrNotFound
	}
	return delivery, err
}

func (s *Store) WebhookDeliveries(
	ctx context.Context,
	tunnelID string,
	webhookID string,
	limit int,
) ([]domain.WebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	result, _, err := s.WebhookDeliveriesPage(ctx, tunnelID, webhookID, limit, 0)
	return result, err
}

func (s *Store) WebhookDeliveriesPage(
	ctx context.Context,
	tunnelID string,
	webhookID string,
	limit int,
	offset int,
) ([]domain.WebhookDelivery, bool, error) {
	limit, offset = normalizePage(limit, offset)
	query := `
SELECT id, webhook_id, tunnel_id, event_id, event_type, event_json,
       request_url, request_headers_json, request_body, state,
       attempt_count, next_attempt_at, last_attempt_at, response_status,
       response_body, last_error, created_at, updated_at
FROM webhook_deliveries
WHERE tunnel_id = ?`
	args := []any{tunnelID}
	if webhookID != "" {
		query += ` AND webhook_id = ?`
		args = append(args, webhookID)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, limit+1, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("querying webhook deliveries: %w", err)
	}
	defer rows.Close()
	result := make([]domain.WebhookDelivery, 0, limit)
	for rows.Next() {
		delivery, scanErr := scanWebhookDelivery(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		result = append(result, delivery)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating webhook deliveries: %w", err)
	}
	hasMore := len(result) > limit
	if hasMore {
		result = result[:limit]
	}
	return result, hasMore, nil
}

func scanWebhook(row scanner, includeSecret bool) (domain.Webhook, error) {
	var webhook domain.Webhook
	var headersJSON, eventTypesJSON, secret, created, updated string
	var lastDelivery sql.NullString
	err := row.Scan(
		&webhook.ID, &webhook.TunnelID, &webhook.Name, &webhook.State,
		&webhook.URLTemplate, &webhook.BodyTemplate, &headersJSON,
		&eventTypesJSON, &secret, &webhook.AllowPrivateTargets, &webhook.Version,
		&webhook.ConsecutiveFailures, &lastDelivery, &webhook.LastError,
		&created, &updated,
	)
	if err != nil {
		return domain.Webhook{}, err
	}
	if err := json.Unmarshal([]byte(headersJSON), &webhook.Headers); err != nil {
		return domain.Webhook{}, fmt.Errorf("decoding webhook headers: %w", err)
	}
	webhook.HeadersMasked = maskWebhookHeaders(webhook.Headers)
	if err := json.Unmarshal([]byte(eventTypesJSON), &webhook.EventTypes); err != nil {
		return domain.Webhook{}, fmt.Errorf("decoding webhook event types: %w", err)
	}
	if includeSecret {
		webhook.SetSigningSecret(secret)
		webhook.SigningSecretMasked = maskSecret(secret)
	}
	webhook.LastDeliveryAt = parseNullableTime(lastDelivery)
	webhook.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	webhook.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return webhook, nil
}

func scanWebhookDelivery(row scanner) (domain.WebhookDelivery, error) {
	var delivery domain.WebhookDelivery
	var eventJSON, headersJSON, next, created, updated string
	var lastAttempt sql.NullString
	err := row.Scan(
		&delivery.ID, &delivery.WebhookID, &delivery.TunnelID, &delivery.EventID,
		&delivery.EventType, &eventJSON, &delivery.RequestURL, &headersJSON,
		&delivery.RequestBody, &delivery.State, &delivery.AttemptCount, &next,
		&lastAttempt, &delivery.ResponseStatus, &delivery.ResponseBody,
		&delivery.LastError, &created, &updated,
	)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if err := json.Unmarshal([]byte(eventJSON), &delivery.Event); err != nil {
		return domain.WebhookDelivery{}, fmt.Errorf("decoding webhook event: %w", err)
	}
	if err := json.Unmarshal([]byte(headersJSON), &delivery.RequestHeaders); err != nil {
		return domain.WebhookDelivery{}, fmt.Errorf("decoding webhook request headers: %w", err)
	}
	delivery.RequestHeaderMasked = maskWebhookHeaders(delivery.RequestHeaders)
	delivery.NextAttemptAt, _ = time.Parse(time.RFC3339Nano, next)
	delivery.LastAttemptAt = parseNullableTime(lastAttempt)
	delivery.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	delivery.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return delivery, nil
}

func maskSecret(secret string) string {
	if secret == "" {
		return ""
	}
	if strings.HasPrefix(secret, "enc:v1:") {
		return "whsec_••••••••"
	}
	if len(secret) <= 12 {
		return "••••••••"
	}
	return secret[:6] + "••••••••" + secret[len(secret)-4:]
}

func maskWebhookHeaders(headers map[string]string) map[string]string {
	masked := make(map[string]string, len(headers))
	for name, value := range headers {
		lower := strings.ToLower(name)
		if lower == "authorization" || lower == "proxy-authorization" ||
			lower == "cookie" || strings.Contains(lower, "api-key") ||
			strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			masked[name] = "••••••••"
			continue
		}
		masked[name] = value
	}
	return masked
}
