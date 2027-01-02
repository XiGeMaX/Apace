-- +goose Up
-- Earlier releases seeded a loopback REST/MCP address even though both
-- interfaces started disabled. Treat that untouched seed as "no listener"
-- so upgraded installations do not hold a TCP port by default.
UPDATE app_settings
SET value_json = '""'
WHERE key = 'apiListen'
  AND value_json = '"127.0.0.1:17890"'
  AND COALESCE(
      (SELECT value_json FROM app_settings WHERE key = 'apiEnabled'),
      'false'
  ) = 'false'
  AND COALESCE(
      (SELECT value_json FROM app_settings WHERE key = 'mcpEnabled'),
      'false'
  ) = 'false';

-- +goose Down
SELECT 1;
