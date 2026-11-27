-- +goose Up
ALTER TABLE providers ADD COLUMN is_enabled INTEGER NOT NULL DEFAULT 1;

-- Releases before 0.8.5 used the desktop login name for localhost.run.
-- Its anonymous endpoint expects "nokey". This correction is intentionally
-- one-shot so later user edits to ssh_user are preserved.
UPDATE providers
SET ssh_user = 'nokey'
WHERE id = 'localhost.run' AND ssh_user <> 'nokey';

-- +goose Down
ALTER TABLE providers DROP COLUMN is_enabled;
