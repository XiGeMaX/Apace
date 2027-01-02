package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/xigemax/apace/internal/domain"
	sqliteDriver "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db    *sql.DB
	runMu sync.Mutex
}

const sqliteTimeLayout = "2006-01-02T15:04:05.000000000Z"

type restoreDriver interface {
	NewRestore(string) (*sqliteDriver.Backup, error)
}

func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", sqliteConnectionString(path))
	if err != nil {
		return nil, fmt.Errorf("opening sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := enableWAL(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := tightenDatabasePermissions(path); err != nil {
		_ = db.Close()
		return nil, err
	}

	store := &Store{db: db}
	if err := store.seed(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func tightenDatabasePermissions(path string) error {
	if os.PathSeparator != '/' {
		return nil
	}
	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(name, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("tightening permissions on %s: %w", name, err)
		}
	}
	return nil
}

func sqliteConnectionString(path string) string {
	separator := "?"
	if strings.Contains(path, separator) {
		separator = "&"
	}
	return path + separator +
		"_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=synchronous(NORMAL)"
}

func enableWAL(ctx context.Context, db *sql.DB) error {
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return fmt.Errorf("enabling sqlite WAL: %w", err)
	}
	if !strings.EqualFold(mode, "wal") {
		return fmt.Errorf("enabling sqlite WAL: journal mode is %q", mode)
	}
	return nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	migrationFS, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("opening embedded migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrationFS)
	if err != nil {
		return fmt.Errorf("configuring migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) seed(ctx context.Context) error {
	now := timeText(time.Now())
	providers := []domain.Provider{
		{
			ID: domain.ProviderCloudflare, Name: "Cloudflare Quick Tunnel",
			Description: "Official temporary tunnel using the managed cloudflared core.",
			CoreMode:    domain.CoreModeManaged, CoreDownloadSource: domain.CoreDownloadSourceAuto,
			Endpoint: "https://api.github.com/repos/cloudflare/cloudflared/releases/latest",
			Enabled:  true, Priority: 0, Status: domain.HealthUnknown,
		},
		{
			ID: domain.ProviderLocaltunnel, Name: "localtunnel",
			Description: "Built-in Go client that creates a temporary link through the localtunnel public proxy.",
			CoreMode:    domain.CoreModeBuiltin, Endpoint: "https://localtunnel.me",
			Enabled: true, Priority: 1, Status: domain.HealthUnknown,
		},
		{
			ID: domain.ProviderServeo, Name: "Serveo",
			Description: "Built-in SSH client that creates a temporary link through serveo.net.",
			CoreMode:    domain.CoreModeBuiltin, Endpoint: "https://serveo.net",
			SSHHost: "serveo.net", SSHPort: 22, SSHUser: currentUser(),
			Enabled: true, Priority: 2, Status: domain.HealthUnknown,
		},
		{
			ID: domain.ProviderLocalhostRun, Name: "localhost.run",
			Description: "Built-in SSH client that creates a temporary link through localhost.run.",
			CoreMode:    domain.CoreModeBuiltin, Endpoint: "https://localhost.run",
			SSHHost: "localhost.run", SSHPort: 22, SSHUser: "nokey",
			Enabled: true, Priority: 3, Status: domain.HealthUnknown,
		},
		{
			ID: domain.ProviderSrvUS, Name: "srv.us",
			Description: "Built-in SSH client that creates a temporary link through srv.us.",
			CoreMode:    domain.CoreModeBuiltin, Endpoint: "https://srv.us",
			SSHHost: "srv.us", SSHPort: 22, SSHUser: "nomatch",
			Enabled: true, Priority: 4, Status: domain.HealthUnknown,
		},
	}
	for _, p := range providers {
		_, err := s.db.ExecContext(ctx, `
INSERT INTO providers (
    id, name, description, core_mode, core_path, core_version, core_sha256, core_download_source,
    endpoint, ssh_host, ssh_port, ssh_user, priority, status, last_error, updated_at,
    is_enabled
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING`,
			p.ID, p.Name, p.Description, p.CoreMode, p.CorePath, p.CoreVersion, p.CoreSHA256,
			p.CoreDownloadSource, p.Endpoint, p.SSHHost, p.SSHPort, p.SSHUser, p.Priority,
			p.Status, "", now, p.Enabled,
		)
		if err != nil {
			return fmt.Errorf("seeding provider %s: %w", p.ID, err)
		}
	}
	defaults := map[string]any{
		"apiEnabled":            false,
		"apiListen":             "127.0.0.1:17890",
		"mcpEnabled":            false,
		"mcpPermission":         domain.MCPPermissionBasic,
		"mcpRiskAcknowledgedAt": nil,
		"lastLocalUrl":          "http://127.0.0.1:8080",
		"closeStopsTunnels":     true,
		"runRetentionDays":      30,
		"webhookSettings": domain.WebhookSettings{
			Enabled: false, TimeoutSeconds: 10, MaxAttempts: 8,
			RetryBaseSeconds: 300, FailureThreshold: 8, MaxConcurrency: 4,
			UserAgent: "Apace-Webhooks/1",
		},
	}
	for key, value := range defaults {
		encoded, _ := json.Marshal(value)
		_, err := s.db.ExecContext(ctx, `
INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO NOTHING`, key, string(encoded), now)
		if err != nil {
			return fmt.Errorf("seeding setting %s: %w", key, err)
		}
	}
	return nil
}

func (s *Store) MarkInterruptedRuns(ctx context.Context) error {
	now := timeText(time.Now())
	_, err := s.db.ExecContext(ctx, `
UPDATE tunnel_runs
SET state = ?, ended_at = ?, last_error = CASE WHEN last_error = '' THEN 'Application exited; run was interrupted' ELSE last_error END
WHERE state IN ('STARTING', 'ONLINE', 'DEGRADED', 'STOPPING')`,
		domain.RunInterrupted, now,
	)
	return err
}

func (s *Store) MarkInterruptedOperations(ctx context.Context) error {
	now := timeText(time.Now())
	_, err := s.db.ExecContext(ctx, `
UPDATE operations
SET state = 'FAILED',
    progress = 100,
    error_text = CASE
        WHEN error_text = '' THEN 'Application exited before the operation completed'
        ELSE error_text
    END,
    updated_at = ?
WHERE state IN ('QUEUED', 'RUNNING')`,
		now,
	)
	return err
}

func (s *Store) Providers(ctx context.Context) ([]domain.Provider, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, description, core_mode, core_path, core_version, core_sha256, core_download_source,
       endpoint, ssh_host, ssh_port, ssh_user, is_enabled, priority, status, last_checked_at,
       last_error, updated_at
FROM providers
ORDER BY priority, name`)
	if err != nil {
		return nil, fmt.Errorf("querying providers: %w", err)
	}
	defer rows.Close()

	var result []domain.Provider
	for rows.Next() {
		provider, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, provider)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating providers: %w", err)
	}
	return result, nil
}

func (s *Store) Provider(ctx context.Context, id domain.ProviderID) (domain.Provider, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, description, core_mode, core_path, core_version, core_sha256, core_download_source,
       endpoint, ssh_host, ssh_port, ssh_user, is_enabled, priority, status, last_checked_at,
       last_error, updated_at
FROM providers WHERE id = ?`, id)
	provider, err := scanProvider(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Provider{}, domain.ErrNotFound
	}
	return provider, err
}

func (s *Store) UpdateProvider(ctx context.Context, provider domain.Provider) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE providers
SET core_mode = ?, core_path = ?, core_version = ?, core_sha256 = ?, core_download_source = ?, endpoint = ?,
    ssh_host = ?, ssh_port = ?, ssh_user = ?, is_enabled = ?, priority = ?, status = ?,
    last_checked_at = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
		provider.CoreMode, provider.CorePath, provider.CoreVersion, provider.CoreSHA256,
		provider.CoreDownloadSource, provider.Endpoint,
		provider.SSHHost, provider.SSHPort, provider.SSHUser, provider.Enabled, provider.Priority, provider.Status,
		timePtrText(provider.LastCheckedAt), provider.LastError, timeText(provider.UpdatedAt), provider.ID,
	)
	if err != nil {
		return fmt.Errorf("updating provider %s: %w", provider.ID, err)
	}
	return nil
}

func (s *Store) Tunnels(ctx context.Context) ([]domain.TunnelProfile, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, source_type, local_url, static_site_id, provider_id, is_enabled, auto_start, health_path,
       health_interval_seconds, expected_status_min, expected_status_max, version,
       created_at, updated_at
FROM tunnel_profiles
ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("querying tunnels: %w", err)
	}
	defer rows.Close()

	var result []domain.TunnelProfile
	for rows.Next() {
		profile, err := scanTunnel(rows)
		if err != nil {
			return nil, err
		}
		if err := s.decorateTunnel(ctx, &profile); err != nil {
			return nil, err
		}
		result = append(result, profile)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating tunnels: %w", err)
	}
	return result, nil
}

func (s *Store) TunnelsSince(
	ctx context.Context,
	since time.Time,
	limit int,
	offset int,
) ([]domain.TunnelProfile, bool, error) {
	limit, offset = normalizePage(limit, offset)
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, source_type, local_url, static_site_id, provider_id, is_enabled, auto_start, health_path,
       health_interval_seconds, expected_status_min, expected_status_max, version,
       created_at, updated_at
FROM tunnel_profiles
WHERE updated_at >= ?
ORDER BY updated_at DESC, id DESC
LIMIT ? OFFSET ?`, timeText(since), limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("querying recent tunnels: %w", err)
	}
	defer rows.Close()

	result := make([]domain.TunnelProfile, 0, limit)
	for rows.Next() {
		profile, scanErr := scanTunnel(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		if err := s.decorateTunnelSince(ctx, &profile, since); err != nil {
			return nil, false, err
		}
		result = append(result, profile)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating recent tunnels: %w", err)
	}
	hasMore := len(result) > limit
	if hasMore {
		result = result[:limit]
	}
	return result, hasMore, nil
}

func (s *Store) Tunnel(ctx context.Context, id string) (domain.TunnelProfile, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, source_type, local_url, static_site_id, provider_id, is_enabled, auto_start, health_path,
       health_interval_seconds, expected_status_min, expected_status_max, version,
       created_at, updated_at
FROM tunnel_profiles WHERE id = ?`, id)
	profile, err := scanTunnel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TunnelProfile{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if err := s.decorateTunnel(ctx, &profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	return profile, nil
}

func (s *Store) TunnelSince(ctx context.Context, id string, since time.Time) (domain.TunnelProfile, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, source_type, local_url, static_site_id, provider_id, is_enabled, auto_start, health_path,
       health_interval_seconds, expected_status_min, expected_status_max, version,
       created_at, updated_at
FROM tunnel_profiles
WHERE id = ? AND updated_at >= ?`, id, timeText(since))
	profile, err := scanTunnel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TunnelProfile{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if err := s.decorateTunnelSince(ctx, &profile, since); err != nil {
		return domain.TunnelProfile{}, err
	}
	return profile, nil
}

func (s *Store) CreateTunnel(ctx context.Context, input domain.CreateTunnelInput) (domain.TunnelProfile, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return domain.TunnelProfile{}, fmt.Errorf("creating tunnel id: %w", err)
	}
	now := time.Now().UTC()
	providerIDs := domain.CanonicalProviderIDs(input.ProviderIDs)
	if len(providerIDs) == 0 && input.ProviderID.Valid() {
		providerIDs = []domain.ProviderID{input.ProviderID}
	}
	primaryProviderID := input.ProviderID
	if len(providerIDs) > 0 {
		primaryProviderID = providerIDs[0]
	}
	sourceType := input.SourceType
	if sourceType == "" {
		sourceType = domain.SourceLocal
	}
	profile := domain.TunnelProfile{
		ID: id.String(), Name: input.Name, SourceType: sourceType, LocalURL: input.LocalURL,
		StaticSiteID: input.StaticSiteID, ProviderID: primaryProviderID,
		ProviderIDs: providerIDs,
		Enabled:     true, AutoStart: input.AutoStart, HealthPath: input.HealthPath,
		HealthIntervalSeconds: input.HealthIntervalSeconds, ExpectedStatusMin: input.ExpectedStatusMin,
		ExpectedStatusMax: input.ExpectedStatusMax, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.TunnelProfile{}, fmt.Errorf("starting tunnel transaction: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
INSERT INTO tunnel_profiles (
    id, name, source_type, local_url, static_site_id, provider_id, is_enabled, auto_start, health_path,
    health_interval_seconds, expected_status_min, expected_status_max, version,
    created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		profile.ID, profile.Name, profile.SourceType, profile.LocalURL, nullableString(profile.StaticSiteID),
		primaryProviderID, profile.Enabled,
		profile.AutoStart, profile.HealthPath, profile.HealthIntervalSeconds,
		profile.ExpectedStatusMin, profile.ExpectedStatusMax, profile.Version,
		timeText(profile.CreatedAt), timeText(profile.UpdatedAt),
	)
	if err != nil {
		return domain.TunnelProfile{}, fmt.Errorf("creating tunnel: %w", err)
	}
	if err := insertProfileProviders(ctx, tx, profile.ID, providerIDs); err != nil {
		return domain.TunnelProfile{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TunnelProfile{}, fmt.Errorf("committing tunnel: %w", err)
	}
	if profile.SourceType == domain.SourceLocal {
		_ = s.SetSetting(ctx, "lastLocalUrl", profile.LocalURL)
	}
	return profile, nil
}

func (s *Store) UpdateTunnel(ctx context.Context, profile domain.TunnelProfile) error {
	if profile.SourceType == "" {
		profile.SourceType = domain.SourceLocal
	}
	providerIDs := domain.CanonicalProviderIDs(profile.ProviderIDs)
	if len(providerIDs) == 0 && profile.ProviderID.Valid() {
		providerIDs = []domain.ProviderID{profile.ProviderID}
	}
	profile.ProviderIDs = providerIDs
	if len(providerIDs) > 0 {
		profile.ProviderID = providerIDs[0]
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting tunnel update transaction: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
UPDATE tunnel_profiles
SET name = ?, source_type = ?, local_url = ?, static_site_id = ?, provider_id = ?, is_enabled = ?, auto_start = ?,
    health_path = ?, health_interval_seconds = ?, expected_status_min = ?,
    expected_status_max = ?, version = version + 1, updated_at = ?
WHERE id = ? AND version = ?`,
		profile.Name, profile.SourceType, profile.LocalURL, nullableString(profile.StaticSiteID),
		profile.ProviderID, profile.Enabled, profile.AutoStart,
		profile.HealthPath, profile.HealthIntervalSeconds, profile.ExpectedStatusMin,
		profile.ExpectedStatusMax, timeText(time.Now()), profile.ID, profile.Version,
	)
	if err != nil {
		return fmt.Errorf("updating tunnel %s: %w", profile.ID, err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrVersionConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tunnel_profile_providers WHERE profile_id = ?`, profile.ID); err != nil {
		return fmt.Errorf("replacing tunnel providers: %w", err)
	}
	if err := insertProfileProviders(ctx, tx, profile.ID, providerIDs); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing tunnel update: %w", err)
	}
	if profile.SourceType == domain.SourceLocal {
		_ = s.SetSetting(ctx, "lastLocalUrl", profile.LocalURL)
	}
	return nil
}

func (s *Store) DeleteTunnel(ctx context.Context, id string) error {
	active, err := s.HasActiveRuns(ctx, id)
	if err != nil {
		return err
	}
	if active {
		return domain.ErrConflict
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM tunnel_profiles WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting tunnel: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) CreateStaticSite(ctx context.Context, site domain.StaticSite) error {
	files, err := json.Marshal(site.Files)
	if err != nil {
		return fmt.Errorf("encoding static site files: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO static_sites(
    id, entry_path, file_count, total_size, files_json, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		site.ID, site.EntryPath, site.FileCount, site.TotalSize, string(files),
		timeText(site.CreatedAt), timeText(site.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("creating static site: %w", err)
	}
	return nil
}

func (s *Store) StaticSite(ctx context.Context, id string) (domain.StaticSite, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, entry_path, file_count, total_size, files_json, created_at, updated_at
FROM static_sites WHERE id = ?`, id)
	site, err := scanStaticSite(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.StaticSite{}, domain.ErrNotFound
	}
	return site, err
}

func (s *Store) StaticSiteUsage(ctx context.Context, id string) (string, bool, error) {
	var profileID string
	err := s.db.QueryRowContext(ctx, `
SELECT id FROM tunnel_profiles WHERE static_site_id = ? LIMIT 1`, id).Scan(&profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("checking static site usage: %w", err)
	}
	return profileID, true, nil
}

func (s *Store) StaticSites(ctx context.Context, limit int, offset int) ([]domain.StaticSite, bool, error) {
	limit, offset = normalizePage(limit, offset)
	rows, err := s.db.QueryContext(ctx, `
SELECT id, entry_path, file_count, total_size, files_json, created_at, updated_at
FROM static_sites
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("querying static sites: %w", err)
	}
	defer rows.Close()
	result := make([]domain.StaticSite, 0, limit)
	for rows.Next() {
		site, scanErr := scanStaticSite(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		result = append(result, site)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating static sites: %w", err)
	}
	hasMore := len(result) > limit
	if hasMore {
		result = result[:limit]
	}
	return result, hasMore, nil
}

func (s *Store) DeleteStaticSite(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM static_sites WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting static site: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) UpdateStaticTunnelURLs(
	ctx context.Context,
	resolve func(siteID string) (string, error),
) error {
	if resolve == nil {
		return fmt.Errorf("refreshing static tunnel URLs: resolver is required")
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, static_site_id
FROM tunnel_profiles
WHERE source_type = ? AND static_site_id IS NOT NULL AND static_site_id != ''`,
		domain.SourceStatic,
	)
	if err != nil {
		return fmt.Errorf("querying static tunnels: %w", err)
	}
	defer rows.Close()

	type update struct {
		profileID string
		localURL  string
	}
	updates := make([]update, 0)
	for rows.Next() {
		var item update
		var siteID string
		if err := rows.Scan(&item.profileID, &siteID); err != nil {
			return fmt.Errorf("scanning static tunnel: %w", err)
		}
		item.localURL, err = resolve(siteID)
		if err != nil {
			return fmt.Errorf("resolving static site %s: %w", siteID, err)
		}
		if item.localURL == "" {
			return fmt.Errorf("resolving static site %s: no local URL available", siteID)
		}
		updates = append(updates, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterating static tunnels: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("closing static tunnel query: %w", err)
	}
	if len(updates) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting static tunnel URL transaction: %w", err)
	}
	defer tx.Rollback()
	for _, item := range updates {
		if _, err := tx.ExecContext(ctx, `
UPDATE tunnel_profiles SET local_url = ? WHERE id = ?`, item.localURL, item.profileID); err != nil {
			return fmt.Errorf("updating static tunnel %s URL: %w", item.profileID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing static tunnel URLs: %w", err)
	}
	return nil
}

func (s *Store) CreateRun(ctx context.Context, profile domain.TunnelProfile, providerID domain.ProviderID) (domain.TunnelRun, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return domain.TunnelRun{}, err
	}
	run := domain.TunnelRun{
		ID: id.String(), ProfileID: profile.ID, ProviderID: providerID,
		State: domain.RunStarting, HealthState: domain.HealthUnknown, StartedAt: time.Now().UTC(),
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO tunnel_runs (
    id, profile_id, provider_id, public_url, state, health_score, health_state,
    latency_ms, local_reachable, public_reachable, last_error, started_at
) VALUES (?, ?, ?, '', ?, 0, ?, 0, 0, 0, '', ?)`,
		run.ID, run.ProfileID, run.ProviderID, run.State, run.HealthState, timeText(run.StartedAt),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return domain.TunnelRun{}, domain.ErrConflict
		}
		return domain.TunnelRun{}, fmt.Errorf("creating run: %w", err)
	}
	return run, nil
}

func (s *Store) UpdateRun(ctx context.Context, run domain.TunnelRun) error {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	_, err := s.db.ExecContext(ctx, `
UPDATE tunnel_runs
SET public_url = ?, state = ?, health_score = ?, health_state = ?, latency_ms = ?,
    local_reachable = ?, public_reachable = ?, last_health_at = ?, last_error = ?, ended_at = ?
WHERE id = ?`,
		run.PublicURL, run.State, run.HealthScore, run.HealthState, run.LatencyMS,
		run.LocalReachable, run.PublicReachable, timePtrText(run.LastHealthAt),
		run.LastError, timePtrText(run.EndedAt), run.ID,
	)
	if err != nil {
		return fmt.Errorf("updating run %s: %w", run.ID, err)
	}
	return nil
}

func (s *Store) UpdateRunHealth(ctx context.Context, run domain.TunnelRun) (bool, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	result, err := s.db.ExecContext(ctx, `
UPDATE tunnel_runs
SET state = ?, health_score = ?, health_state = ?, latency_ms = ?,
    local_reachable = ?, public_reachable = ?, last_health_at = ?, last_error = ?
WHERE id = ? AND state IN ('STARTING', 'ONLINE', 'DEGRADED')`,
		run.State, run.HealthScore, run.HealthState, run.LatencyMS,
		run.LocalReachable, run.PublicReachable, timePtrText(run.LastHealthAt),
		run.LastError, run.ID,
	)
	if err != nil {
		return false, fmt.Errorf("updating run health %s: %w", run.ID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (s *Store) Run(ctx context.Context, id string) (domain.TunnelRun, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, profile_id, provider_id, public_url, state, health_score, health_state,
       latency_ms, local_reachable, public_reachable, last_health_at, last_error,
       started_at, ended_at
FROM tunnel_runs WHERE id = ?`, id)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TunnelRun{}, domain.ErrNotFound
	}
	return run, err
}

func (s *Store) Runs(ctx context.Context, profileID string, limit int) ([]domain.TunnelRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, profile_id, provider_id, public_url, state, health_score, health_state,
       latency_ms, local_reachable, public_reachable, last_health_at, last_error,
       started_at, ended_at
FROM tunnel_runs WHERE profile_id = ? ORDER BY started_at DESC LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, fmt.Errorf("querying runs: %w", err)
	}
	defer rows.Close()
	var result []domain.TunnelRun
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, run)
	}
	return result, rows.Err()
}

func (s *Store) RunsPage(
	ctx context.Context,
	profileID string,
	limit int,
	offset int,
) ([]domain.TunnelRun, bool, error) {
	return s.runsPage(ctx, profileID, time.Time{}, limit, offset)
}

func (s *Store) RunsSince(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.TunnelRun, bool, error) {
	return s.runsPage(ctx, profileID, since, limit, offset)
}

func (s *Store) runsPage(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.TunnelRun, bool, error) {
	limit, offset = normalizePage(limit, offset)
	query := `
SELECT id, profile_id, provider_id, public_url, state, health_score, health_state,
       latency_ms, local_reachable, public_reachable, last_health_at, last_error,
       started_at, ended_at
FROM tunnel_runs
WHERE profile_id = ?`
	args := []any{profileID}
	if !since.IsZero() {
		query += ` AND started_at >= ?`
		args = append(args, timeText(since))
	}
	query += ` ORDER BY started_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, limit+1, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("querying recent runs: %w", err)
	}
	defer rows.Close()
	result := make([]domain.TunnelRun, 0, limit)
	for rows.Next() {
		run, scanErr := scanRun(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		result = append(result, run)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating recent runs: %w", err)
	}
	hasMore := len(result) > limit
	if hasMore {
		result = result[:limit]
	}
	return result, hasMore, nil
}

func (s *Store) HasActiveRuns(ctx context.Context, profileID string) (bool, error) {
	var active int
	err := s.db.QueryRowContext(ctx, `
SELECT 1
FROM tunnel_runs
WHERE profile_id = ?
  AND state IN ('STARTING', 'ONLINE', 'DEGRADED', 'STOPPING')
LIMIT 1`, profileID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking active runs for tunnel %s: %w", profileID, err)
	}
	return true, nil
}

func (s *Store) decorateTunnel(ctx context.Context, profile *domain.TunnelProfile) error {
	if profile.SourceType == domain.SourceStatic && profile.StaticSiteID != "" {
		site, err := s.StaticSite(ctx, profile.StaticSiteID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil {
			profile.StaticSite = &site
		}
	}
	providerIDs, err := s.profileProviderIDs(ctx, profile.ID)
	if err != nil {
		return err
	}
	if len(providerIDs) == 0 && profile.ProviderID.Valid() {
		providerIDs = []domain.ProviderID{profile.ProviderID}
	}
	providerIDs = domain.CanonicalProviderIDs(providerIDs)
	if len(providerIDs) > 0 {
		profile.ProviderID = providerIDs[0]
	}
	profile.ProviderIDs = providerIDs

	runs := make([]domain.TunnelRun, 0, len(providerIDs))
	for _, providerID := range providerIDs {
		run, err := s.latestRunForProvider(ctx, profile.ID, providerID)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		runs = append(runs, run)
	}
	profile.ProviderRuns = runs
	profile.CurrentRun = chooseCurrentRun(profile.ProviderID, runs)
	webhooks, err := s.Webhooks(ctx, profile.ID)
	if err != nil {
		return err
	}
	profile.Webhooks = webhooks
	return nil
}

func (s *Store) decorateTunnelSince(ctx context.Context, profile *domain.TunnelProfile, since time.Time) error {
	if profile.SourceType == domain.SourceStatic && profile.StaticSiteID != "" {
		site, err := s.StaticSite(ctx, profile.StaticSiteID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil {
			profile.StaticSite = &site
		}
	}
	providerIDs, err := s.profileProviderIDs(ctx, profile.ID)
	if err != nil {
		return err
	}
	if len(providerIDs) == 0 && profile.ProviderID.Valid() {
		providerIDs = []domain.ProviderID{profile.ProviderID}
	}
	providerIDs = domain.CanonicalProviderIDs(providerIDs)
	if len(providerIDs) > 0 {
		profile.ProviderID = providerIDs[0]
	}
	profile.ProviderIDs = providerIDs

	runs := make([]domain.TunnelRun, 0, len(providerIDs))
	for _, providerID := range providerIDs {
		run, runErr := s.latestRunForProviderSince(ctx, profile.ID, providerID, since)
		if errors.Is(runErr, domain.ErrNotFound) {
			continue
		}
		if runErr != nil {
			return runErr
		}
		runs = append(runs, run)
	}
	profile.ProviderRuns = runs
	profile.CurrentRun = chooseCurrentRun(profile.ProviderID, runs)
	webhooks, err := s.WebhooksSince(ctx, profile.ID, since)
	if err != nil {
		return err
	}
	profile.Webhooks = webhooks
	return nil
}

func (s *Store) profileProviderIDs(ctx context.Context, profileID string) ([]domain.ProviderID, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT provider_id
FROM tunnel_profile_providers
WHERE profile_id = ?
ORDER BY sort_order, provider_id`, profileID)
	if err != nil {
		return nil, fmt.Errorf("querying tunnel providers: %w", err)
	}
	defer rows.Close()

	var result []domain.ProviderID
	for rows.Next() {
		var providerID domain.ProviderID
		if err := rows.Scan(&providerID); err != nil {
			return nil, err
		}
		result = append(result, providerID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating tunnel providers: %w", err)
	}
	return result, nil
}

func (s *Store) latestRunForProvider(ctx context.Context, profileID string, providerID domain.ProviderID) (domain.TunnelRun, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, profile_id, provider_id, public_url, state, health_score, health_state,
       latency_ms, local_reachable, public_reachable, last_health_at, last_error,
       started_at, ended_at
FROM tunnel_runs
WHERE profile_id = ? AND provider_id = ?
ORDER BY started_at DESC
LIMIT 1`, profileID, providerID)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TunnelRun{}, domain.ErrNotFound
	}
	return run, err
}

func (s *Store) latestRunForProviderSince(
	ctx context.Context,
	profileID string,
	providerID domain.ProviderID,
	since time.Time,
) (domain.TunnelRun, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, profile_id, provider_id, public_url, state, health_score, health_state,
       latency_ms, local_reachable, public_reachable, last_health_at, last_error,
       started_at, ended_at
FROM tunnel_runs
WHERE profile_id = ? AND provider_id = ? AND started_at >= ?
ORDER BY started_at DESC
LIMIT 1`, profileID, providerID, timeText(since))
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TunnelRun{}, domain.ErrNotFound
	}
	return run, err
}

func chooseCurrentRun(primaryProviderID domain.ProviderID, runs []domain.TunnelRun) *domain.TunnelRun {
	for index := range runs {
		if runs[index].ProviderID == primaryProviderID && isActiveRunState(runs[index].State) {
			run := runs[index]
			return &run
		}
	}
	for index := range runs {
		if isActiveRunState(runs[index].State) {
			run := runs[index]
			return &run
		}
	}
	for index := range runs {
		if runs[index].ProviderID == primaryProviderID {
			run := runs[index]
			return &run
		}
	}
	if len(runs) == 0 {
		return nil
	}
	run := runs[0]
	return &run
}

func isActiveRunState(state domain.RunState) bool {
	switch state {
	case domain.RunStarting, domain.RunOnline, domain.RunDegraded, domain.RunStopping:
		return true
	default:
		return false
	}
}

func (s *Store) AddLog(ctx context.Context, entry domain.LogEntry) (domain.LogEntry, error) {
	now := time.Now().UTC()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	result, err := s.db.ExecContext(ctx, `
INSERT INTO logs(run_id, provider_id, level, message, created_at) VALUES (?, ?, ?, ?, ?)`,
		entry.RunID, entry.ProviderID, entry.Level, entry.Message, timeText(entry.CreatedAt),
	)
	if err != nil {
		return domain.LogEntry{}, fmt.Errorf("adding log: %w", err)
	}
	entry.ID, _ = result.LastInsertId()
	return entry, nil
}

func (s *Store) Logs(ctx context.Context, profileID string, limit int) ([]domain.LogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT l.id, l.run_id, l.provider_id, l.level, l.message, l.created_at
FROM logs l
JOIN tunnel_runs r ON r.id = l.run_id
WHERE r.profile_id = ?
ORDER BY l.id DESC LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, fmt.Errorf("querying logs: %w", err)
	}
	defer rows.Close()
	var result []domain.LogEntry
	for rows.Next() {
		var entry domain.LogEntry
		var created string
		if err := rows.Scan(&entry.ID, &entry.RunID, &entry.ProviderID, &entry.Level, &entry.Message, &created); err != nil {
			return nil, err
		}
		entry.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		result = append(result, entry)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID > result[j].ID })
	return result, rows.Err()
}

func (s *Store) LogsPage(
	ctx context.Context,
	profileID string,
	limit int,
	offset int,
) ([]domain.LogEntry, bool, error) {
	return s.logsPage(ctx, profileID, time.Time{}, limit, offset)
}

func (s *Store) LogsSince(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.LogEntry, bool, error) {
	return s.logsPage(ctx, profileID, since, limit, offset)
}

func (s *Store) logsPage(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.LogEntry, bool, error) {
	limit, offset = normalizePage(limit, offset)
	query := `
SELECT l.id, l.run_id, l.provider_id, l.level, l.message, l.created_at
FROM logs l
JOIN tunnel_runs r ON r.id = l.run_id
WHERE r.profile_id = ?`
	args := []any{profileID}
	if !since.IsZero() {
		query += ` AND l.created_at >= ?`
		args = append(args, timeText(since))
	}
	query += ` ORDER BY l.created_at DESC, l.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit+1, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("querying recent logs: %w", err)
	}
	defer rows.Close()
	result := make([]domain.LogEntry, 0, limit)
	for rows.Next() {
		var entry domain.LogEntry
		var created string
		if err := rows.Scan(&entry.ID, &entry.RunID, &entry.ProviderID, &entry.Level, &entry.Message, &created); err != nil {
			return nil, false, err
		}
		entry.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		result = append(result, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating recent logs: %w", err)
	}
	hasMore := len(result) > limit
	if hasMore {
		result = result[:limit]
	}
	return result, hasMore, nil
}

func (s *Store) Setting(ctx context.Context, key string, target any) error {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		return fmt.Errorf("decoding setting %s: %w", key, err)
	}
	return nil
}

func (s *Store) SetSetting(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		key, string(raw), timeText(time.Now()),
	)
	return err
}

func (s *Store) SetSettings(ctx context.Context, values map[string]any) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting settings transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	now := timeText(time.Now())
	for key, value := range values {
		raw, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encoding setting %s: %w", key, err)
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
			key, string(raw), now,
		); err != nil {
			return fmt.Errorf("writing setting %s: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing settings transaction: %w", err)
	}
	return nil
}

func (s *Store) HostKey(ctx context.Context, providerID domain.ProviderID) (string, bool, error) {
	var fingerprint string
	err := s.db.QueryRowContext(ctx, `SELECT fingerprint FROM provider_host_keys WHERE provider_id = ?`, providerID).Scan(&fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return fingerprint, true, nil
}

func (s *Store) SaveHostKey(ctx context.Context, providerID domain.ProviderID, host string, port int, fingerprint string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO provider_host_keys(provider_id, host, port, fingerprint, verified_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(provider_id) DO UPDATE SET host = excluded.host, port = excluded.port,
    fingerprint = excluded.fingerprint, verified_at = excluded.verified_at`,
		providerID, host, port, fingerprint, timeText(time.Now()),
	)
	return err
}

func (s *Store) ClearHostKey(ctx context.Context, providerID domain.ProviderID) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM provider_host_keys WHERE provider_id = ?`, providerID)
	return err
}

func (s *Store) BackupTo(ctx context.Context, path string) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("creating database backup: %w", err)
	}
	return nil
}

func (s *Store) SchemaVersion(ctx context.Context) (int64, error) {
	return schemaVersion(ctx, s.db)
}

func (s *Store) ValidateRestoreFile(ctx context.Context, path string) (int64, error) {
	if err := validateSQLiteHeader(path); err != nil {
		return 0, err
	}
	db, err := sql.Open("sqlite", sqliteFileURI(path, "rw"))
	if err != nil {
		return 0, fmt.Errorf("%w: opening backup database: %v", domain.ErrInvalidInput, err)
	}
	defer db.Close()

	if err := checkSQLiteIntegrity(ctx, db); err != nil {
		return 0, err
	}
	sourceVersion, err := schemaVersion(ctx, db)
	if err != nil {
		return 0, fmt.Errorf("%w: reading backup schema version: %v", domain.ErrInvalidInput, err)
	}
	currentVersion, err := s.SchemaVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("reading current schema version: %w", err)
	}
	if sourceVersion > currentVersion {
		return 0, fmt.Errorf(
			"%w: backup schema version %d is newer than supported version %d",
			domain.ErrInvalidInput,
			sourceVersion,
			currentVersion,
		)
	}
	if sourceVersion < currentVersion {
		if err := migrate(ctx, db); err != nil {
			return 0, fmt.Errorf("%w: upgrading backup database: %v", domain.ErrInvalidInput, err)
		}
	}
	if err := checkRestoreDatabase(ctx, db); err != nil {
		return 0, err
	}
	return currentVersion, nil
}

func (s *Store) RestoreFrom(ctx context.Context, path string) error {
	if _, err := s.ValidateRestoreFile(ctx, path); err != nil {
		return err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("opening restore connection: %w", err)
	}
	defer conn.Close()

	if err := conn.Raw(func(driverConn any) error {
		restorer, ok := driverConn.(restoreDriver)
		if !ok {
			return errors.New("sqlite driver does not support online restore")
		}
		backup, err := restorer.NewRestore(sqliteFileURI(path, "ro"))
		if err != nil {
			return fmt.Errorf("starting database restore: %w", err)
		}
		for {
			if err := ctx.Err(); err != nil {
				_ = backup.Finish()
				return err
			}
			more, stepErr := backup.Step(64)
			if stepErr != nil {
				_ = backup.Finish()
				return fmt.Errorf("copying database pages: %w", stepErr)
			}
			if !more {
				return backup.Finish()
			}
		}
	}); err != nil {
		return err
	}
	if err := checkSQLiteIntegrity(ctx, s.db); err != nil {
		return fmt.Errorf("verifying restored database: %w", err)
	}
	return nil
}

func validateSQLiteHeader(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: opening backup file: %v", domain.ErrInvalidInput, err)
	}
	defer file.Close()

	var header [16]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return fmt.Errorf("%w: backup file is too small", domain.ErrInvalidInput)
	}
	if string(header[:]) != "SQLite format 3\x00" {
		return fmt.Errorf("%w: file is not a SQLite database", domain.ErrInvalidInput)
	}
	return nil
}

func checkSQLiteIntegrity(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return fmt.Errorf("%w: checking SQLite integrity: %v", domain.ErrInvalidInput, err)
	}
	defer rows.Close()

	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			return fmt.Errorf("%w: reading SQLite integrity result: %v", domain.ErrInvalidInput, err)
		}
		if result != "ok" {
			return fmt.Errorf("%w: SQLite integrity check failed: %s", domain.ErrInvalidInput, result)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: checking SQLite integrity: %v", domain.ErrInvalidInput, err)
	}
	return nil
}

func checkRestoreDatabase(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("%w: checking backup relationships: %v", domain.ErrInvalidInput, err)
	}
	defer rows.Close()
	if rows.Next() {
		return fmt.Errorf("%w: backup contains broken relationships", domain.ErrInvalidInput)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: checking backup relationships: %v", domain.ErrInvalidInput, err)
	}

	var providers int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM providers`).Scan(&providers); err != nil {
		return fmt.Errorf("%w: backup is missing Apace data: %v", domain.ErrInvalidInput, err)
	}
	if providers == 0 {
		return fmt.Errorf("%w: backup contains no provider configuration", domain.ErrInvalidInput)
	}
	return checkSQLiteIntegrity(ctx, db)
}

func schemaVersion(ctx context.Context, db *sql.DB) (int64, error) {
	var version int64
	err := db.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = 1`,
	).Scan(&version)
	if err != nil {
		return 0, err
	}
	return version, nil
}

func sqliteFileURI(path, mode string) string {
	absolute, err := filepath.Abs(path)
	if err == nil {
		path = absolute
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	query := uri.Query()
	query.Set("mode", mode)
	uri.RawQuery = query.Encode()
	return uri.String()
}

func (s *Store) CreateOperation(ctx context.Context, op domain.AsyncOperation) error {
	now := time.Now().UTC()
	if op.CreatedAt.IsZero() {
		op.CreatedAt = now
	}
	if op.UpdatedAt.IsZero() {
		op.UpdatedAt = op.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO operations(
    id, type, target_resource_id, state, progress, result_json, error_text,
    created_at, updated_at, expires_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		op.ID, op.Type, op.TargetResourceID, op.State, op.Progress, string(op.Result),
		op.Error, timeText(op.CreatedAt), timeText(op.UpdatedAt),
		timeText(now.Add(24*time.Hour)),
	)
	return err
}

func (s *Store) UpdateOperation(ctx context.Context, op domain.AsyncOperation) error {
	op.UpdatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
UPDATE operations SET state = ?, progress = ?, result_json = ?, error_text = ?, updated_at = ?
WHERE id = ?`, op.State, op.Progress, string(op.Result), op.Error, timeText(op.UpdatedAt), op.ID)
	return err
}

func (s *Store) Operation(ctx context.Context, id string) (domain.AsyncOperation, error) {
	var op domain.AsyncOperation
	var created, updated, result string
	err := s.db.QueryRowContext(ctx, `
SELECT id, type, target_resource_id, state, progress, result_json, error_text, created_at, updated_at
FROM operations WHERE id = ?`, id).Scan(
		&op.ID, &op.Type, &op.TargetResourceID, &op.State, &op.Progress, &result,
		&op.Error, &created, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AsyncOperation{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	op.Result = json.RawMessage(result)
	op.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	op.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return op, nil
}

type scanner interface {
	Scan(dest ...any) error
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func insertProfileProviders(ctx context.Context, tx execer, profileID string, providerIDs []domain.ProviderID) error {
	if len(providerIDs) == 0 {
		return fmt.Errorf("creating tunnel providers: at least one provider is required")
	}
	for index, providerID := range providerIDs {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO tunnel_profile_providers(profile_id, provider_id, sort_order)
VALUES (?, ?, ?)`, profileID, providerID, index); err != nil {
			return fmt.Errorf("adding tunnel provider %s: %w", providerID, err)
		}
	}
	return nil
}

func scanProvider(row scanner) (domain.Provider, error) {
	var provider domain.Provider
	var lastChecked sql.NullString
	var updated string
	err := row.Scan(
		&provider.ID, &provider.Name, &provider.Description, &provider.CoreMode,
		&provider.CorePath, &provider.CoreVersion, &provider.CoreSHA256, &provider.CoreDownloadSource,
		&provider.Endpoint,
		&provider.SSHHost, &provider.SSHPort, &provider.SSHUser, &provider.Enabled, &provider.Priority,
		&provider.Status, &lastChecked, &provider.LastError, &updated,
	)
	if err != nil {
		return domain.Provider{}, err
	}
	provider.LastCheckedAt = parseNullableTime(lastChecked)
	provider.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return provider, nil
}

func scanTunnel(row scanner) (domain.TunnelProfile, error) {
	var profile domain.TunnelProfile
	var staticSiteID sql.NullString
	var created, updated string
	err := row.Scan(
		&profile.ID, &profile.Name, &profile.SourceType, &profile.LocalURL, &staticSiteID,
		&profile.ProviderID, &profile.Enabled,
		&profile.AutoStart, &profile.HealthPath, &profile.HealthIntervalSeconds,
		&profile.ExpectedStatusMin, &profile.ExpectedStatusMax, &profile.Version, &created, &updated,
	)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	profile.StaticSiteID = staticSiteID.String
	if profile.SourceType == "" {
		profile.SourceType = domain.SourceLocal
	}
	profile.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	profile.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return profile, nil
}

func scanStaticSite(row scanner) (domain.StaticSite, error) {
	var site domain.StaticSite
	var filesJSON, created, updated string
	err := row.Scan(
		&site.ID, &site.EntryPath, &site.FileCount, &site.TotalSize, &filesJSON, &created, &updated,
	)
	if err != nil {
		return domain.StaticSite{}, err
	}
	if err := json.Unmarshal([]byte(filesJSON), &site.Files); err != nil {
		return domain.StaticSite{}, fmt.Errorf("decoding static site files: %w", err)
	}
	site.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	site.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return site, nil
}

func scanRun(row scanner) (domain.TunnelRun, error) {
	var run domain.TunnelRun
	var lastHealth sql.NullString
	var started string
	var ended sql.NullString
	err := row.Scan(
		&run.ID, &run.ProfileID, &run.ProviderID, &run.PublicURL, &run.State,
		&run.HealthScore, &run.HealthState, &run.LatencyMS, &run.LocalReachable,
		&run.PublicReachable, &lastHealth, &run.LastError, &started, &ended,
	)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	run.StartedAt, _ = time.Parse(time.RFC3339Nano, started)
	run.LastHealthAt = parseNullableTime(lastHealth)
	run.EndedAt = parseNullableTime(ended)
	return run, nil
}

func timeText(value time.Time) string {
	return value.UTC().Format(sqliteTimeLayout)
}

func timePtrText(value *time.Time) any {
	if value == nil {
		return nil
	}
	return timeText(*value)
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func normalizePage(limit int, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func parseNullableTime(value sql.NullString) *time.Time {
	if !value.Valid || value.String == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value.String)
	if err != nil {
		return nil
	}
	return &parsed
}

func currentUser() string {
	if value := strings.TrimSpace(os.Getenv("USER")); value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv("USERNAME"))
}
