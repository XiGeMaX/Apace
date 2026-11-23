package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type IdempotencyRecord struct {
	RequestHash string
	Status      int
	ContentType string
	Body        []byte
}

type idempotencyPayload struct {
	ContentType string `json:"contentType"`
	Body        []byte `json:"body"`
}

func (s *Store) ClaimIdempotency(ctx context.Context, key, requestHash string) (IdempotencyRecord, bool, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM idempotency_records WHERE expires_at <= ?`, timeText(time.Now().UTC())); err != nil {
		return IdempotencyRecord{}, false, fmt.Errorf("cleaning expired idempotency records: %w", err)
	}
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `
INSERT INTO idempotency_records(key, request_hash, response_status, response_json, created_at, expires_at)
VALUES (?, ?, 0, '', ?, ?)
ON CONFLICT(key) DO NOTHING`,
		key, requestHash, timeText(now), timeText(now.Add(24*time.Hour)),
	)
	if err != nil {
		return IdempotencyRecord{}, false, fmt.Errorf("claiming idempotency key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	if affected == 1 {
		return IdempotencyRecord{RequestHash: requestHash}, true, nil
	}
	return s.idempotencyRecord(ctx, key)
}

func (s *Store) CompleteIdempotency(ctx context.Context, key string, status int, contentType string, body []byte) error {
	payload, err := json.Marshal(idempotencyPayload{ContentType: contentType, Body: body})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE idempotency_records SET response_status = ?, response_json = ?
WHERE key = ? AND response_status = 0`, status, string(payload), key)
	return err
}

func (s *Store) ReleaseIdempotency(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM idempotency_records WHERE key = ? AND response_status = 0`, key)
	return err
}

func (s *Store) idempotencyRecord(ctx context.Context, key string) (IdempotencyRecord, bool, error) {
	var record IdempotencyRecord
	var raw string
	err := s.db.QueryRowContext(ctx, `
SELECT request_hash, response_status, response_json
FROM idempotency_records WHERE key = ?`, key).Scan(&record.RequestHash, &record.Status, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	if raw != "" {
		var payload idempotencyPayload
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return IdempotencyRecord{}, false, fmt.Errorf("decoding idempotency response: %w", err)
		}
		record.ContentType = payload.ContentType
		record.Body = payload.Body
	}
	return record, false, nil
}
