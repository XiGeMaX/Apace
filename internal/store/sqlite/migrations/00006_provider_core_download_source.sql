-- +goose Up
ALTER TABLE providers
ADD COLUMN core_download_source TEXT NOT NULL DEFAULT 'auto';

-- +goose Down
ALTER TABLE providers
DROP COLUMN core_download_source;
