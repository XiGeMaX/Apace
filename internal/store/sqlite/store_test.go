package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

func TestOpenSeedsProvidersInCloudflareFirstOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	providers, err := store.Providers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 5 {
		t.Fatalf("provider count = %d, want 5", len(providers))
	}
	if providers[0].ID != domain.ProviderCloudflare {
		t.Fatalf("first provider = %s, want cloudflare", providers[0].ID)
	}
	if providers[4].ID != domain.ProviderSrvUS {
		t.Fatalf("last provider = %s, want srv.us", providers[4].ID)
	}
}

func TestOpenTightensDatabasePermissions(t *testing.T) {
	t.Parallel()
	if os.PathSeparator != '/' {
		t.Skip("POSIX file permissions are not available on Windows")
	}
	path := filepath.Join(t.TempDir(), "apace.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("database mode = %o, want 600", got)
	}
}

func TestTimeTextUsesFixedWidthChronologicalEncoding(t *testing.T) {
	t.Parallel()
	earlier := time.Date(2026, time.January, 2, 3, 4, 5, 123400000, time.UTC)
	later := earlier.Add(50 * time.Microsecond)
	if earlier.Format(time.RFC3339Nano) < later.Format(time.RFC3339Nano) {
		t.Fatal("regression inputs do not reproduce variable-width lexical ordering")
	}

	earlierText := timeText(earlier)
	laterText := timeText(later)
	if earlierText >= laterText {
		t.Fatalf("timeText(%s) = %q is not before %q", earlier.Format(time.RFC3339Nano), earlierText, laterText)
	}
	if len(earlierText) != len(sqliteTimeLayout) || len(laterText) != len(sqliteTimeLayout) {
		t.Fatalf("timeText lengths = %d and %d, want %d", len(earlierText), len(laterText), len(sqliteTimeLayout))
	}
	parsed, err := time.Parse(time.RFC3339Nano, earlierText)
	if err != nil {
		t.Fatal(err)
	}
	if !parsed.Equal(earlier) {
		t.Fatalf("parsed timeText = %s, want %s", parsed, earlier)
	}
}

func TestCanonicalTimestampMigrationNormalizesExistingRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "apace.db")
	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `
UPDATE providers SET updated_at = ?, last_checked_at = ? WHERE id = ?`,
		"2026-01-02T03:04:05.1234Z",
		"2026-01-02T03:04:05Z",
		domain.ProviderCloudflare,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(
		ctx,
		`DELETE FROM goose_db_version WHERE version_id >= 7`,
	); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var updatedAt, checkedAt string
	if err := store.db.QueryRowContext(
		ctx,
		`SELECT updated_at, last_checked_at FROM providers WHERE id = ?`,
		domain.ProviderCloudflare,
	).Scan(&updatedAt, &checkedAt); err != nil {
		t.Fatal(err)
	}
	if updatedAt != "2026-01-02T03:04:05.123400000Z" {
		t.Fatalf("migrated updated_at = %q", updatedAt)
	}
	if checkedAt != "2026-01-02T03:04:05.000000000Z" {
		t.Fatalf("migrated last_checked_at = %q", checkedAt)
	}
}

func TestUpdateRunHealthDoesNotOverwriteStoppingRun(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	profile, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "health race",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.CreateRun(ctx, profile, domain.ProviderCloudflare)
	if err != nil {
		t.Fatal(err)
	}
	run.PublicURL = "https://example.trycloudflare.com"
	run.State = domain.RunOnline
	if err := store.UpdateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	run.State = domain.RunStopping
	if err := store.UpdateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	stale := run
	stale.State = domain.RunOnline
	stale.HealthScore = 100
	stale.HealthState = domain.HealthHealthy
	stale.PublicReachable = true
	updated, err := store.UpdateRunHealth(ctx, stale)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("UpdateRunHealth() updated a stopping run")
	}
	stored, err := store.Run(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != domain.RunStopping || stored.HealthScore != 0 {
		t.Fatalf("stored run = %+v, want unchanged STOPPING run", stored)
	}
}

func TestOpenEnablesWAL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var mode string
	if err := store.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
}

func TestMarkInterruptedOperationsFailsOnlyUnfinishedWork(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	operations := []domain.AsyncOperation{
		{ID: "queued", Type: "PROVIDER_CORE_INSTALL", TargetResourceID: "cloudflare", State: "QUEUED"},
		{ID: "running", Type: "PROVIDER_CORE_ROLLBACK", TargetResourceID: "cloudflare", State: "RUNNING"},
		{ID: "complete", Type: "PROVIDER_CORE_INSTALL", TargetResourceID: "cloudflare", State: "SUCCEEDED"},
	}
	for _, operation := range operations {
		if err := store.CreateOperation(ctx, operation); err != nil {
			t.Fatal(err)
		}
	}

	if err := store.MarkInterruptedOperations(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"queued", "running"} {
		operation, err := store.Operation(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if operation.State != "FAILED" || operation.Progress != 100 ||
			operation.Error != "Application exited before the operation completed" {
			t.Fatalf("interrupted operation %s = %+v", id, operation)
		}
	}
	complete, err := store.Operation(ctx, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if complete.State != "SUCCEEDED" || complete.Error != "" {
		t.Fatalf("completed operation was changed: %+v", complete)
	}
}

func TestProviderEnabledStateAndSSHDefaultsPersist(t *testing.T) {
	ctx := context.Background()
	t.Setenv("USER", "legacy-user")
	t.Setenv("USERNAME", "legacy-user")
	dbPath := filepath.Join(t.TempDir(), "apace.db")
	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}

	localhostRun, err := store.Provider(ctx, domain.ProviderLocalhostRun)
	if err != nil {
		t.Fatal(err)
	}
	if localhostRun.SSHUser != "nokey" {
		t.Fatalf("localhost.run SSH user = %q, want nokey", localhostRun.SSHUser)
	}
	if !localhostRun.Enabled {
		t.Fatal("localhost.run should be enabled by default")
	}
	localhostRun.SSHUser = "custom-localhost-run-user"
	localhostRun.Enabled = false
	if err := store.UpdateProvider(ctx, localhostRun); err != nil {
		t.Fatal(err)
	}
	localhostRun, err = store.Provider(ctx, domain.ProviderLocalhostRun)
	if err != nil {
		t.Fatal(err)
	}
	if localhostRun.Enabled {
		t.Fatal("provider enabled state was not persisted")
	}
	if localhostRun.SSHUser != "custom-localhost-run-user" {
		t.Fatalf("localhost.run SSH user = %q, want custom value", localhostRun.SSHUser)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	localhostRun, err = store.Provider(ctx, domain.ProviderLocalhostRun)
	if err != nil {
		t.Fatal(err)
	}
	if localhostRun.SSHUser != "custom-localhost-run-user" {
		t.Fatalf("reopen overwrote localhost.run SSH user with %q", localhostRun.SSHUser)
	}
	if localhostRun.Enabled {
		t.Fatal("reopen overwrote the persisted provider enabled state")
	}
}

func TestTunnelVersionConflictAndLastLocalURL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	profile, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "开发服务",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	var lastLocalURL string
	if err := store.Setting(ctx, "lastLocalUrl", &lastLocalURL); err != nil {
		t.Fatal(err)
	}
	if lastLocalURL != profile.LocalURL {
		t.Fatalf("lastLocalUrl = %q, want %q", lastLocalURL, profile.LocalURL)
	}

	profile.Name = "开发服务 2"
	if err := store.UpdateTunnel(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateTunnel(ctx, profile); !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("second stale update error = %v, want version conflict", err)
	}
}

func TestTunnelProviderSetAndConcurrentRuns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	profile, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:       "五路预览",
		LocalURL:   "http://127.0.0.1:8080",
		ProviderID: domain.ProviderCloudflare,
		ProviderIDs: []domain.ProviderID{
			domain.ProviderLocalhostRun,
			domain.ProviderServeo,
			domain.ProviderCloudflare,
			domain.ProviderLocaltunnel,
			domain.ProviderSrvUS,
		},
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantProviders := []domain.ProviderID{
		domain.ProviderCloudflare,
		domain.ProviderLocaltunnel,
		domain.ProviderServeo,
		domain.ProviderLocalhostRun,
		domain.ProviderSrvUS,
	}
	if len(profile.ProviderIDs) != len(wantProviders) {
		t.Fatalf("providerIds = %v, want %v", profile.ProviderIDs, wantProviders)
	}
	for index, providerID := range wantProviders {
		if profile.ProviderIDs[index] != providerID {
			t.Fatalf("providerIds = %v, want %v", profile.ProviderIDs, wantProviders)
		}
		if _, err := store.CreateRun(ctx, profile, providerID); err != nil {
			t.Fatalf("creating run for %s: %v", providerID, err)
		}
	}
	if _, err := store.CreateRun(ctx, profile, domain.ProviderCloudflare); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate active run error = %v, want conflict", err)
	}

	saved, err := store.Tunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.ProviderRuns) != 5 {
		t.Fatalf("provider run count = %d, want 5", len(saved.ProviderRuns))
	}
	for index, run := range saved.ProviderRuns {
		if run.ProviderID != wantProviders[index] {
			t.Fatalf("providerRuns order = %+v, want %v", saved.ProviderRuns, wantProviders)
		}
	}
}

func TestLegacyProviderIDCreatesSingleRoute(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	profile, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "兼容客户端",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderServeo,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.ProviderIDs) != 1 || profile.ProviderIDs[0] != domain.ProviderServeo {
		t.Fatalf("providerIds = %v, want [serveo]", profile.ProviderIDs)
	}
}

func TestIdempotencyClaim(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	record, claimed, err := store.ClaimIdempotency(ctx, "create-tunnel-1", "hash-a")
	if err != nil {
		t.Fatal(err)
	}
	if !claimed || record.RequestHash != "hash-a" {
		t.Fatalf("first claim = %+v claimed=%v", record, claimed)
	}
	record, claimed, err = store.ClaimIdempotency(ctx, "create-tunnel-1", "hash-a")
	if err != nil {
		t.Fatal(err)
	}
	if claimed || record.Status != 0 {
		t.Fatalf("duplicate claim = %+v claimed=%v", record, claimed)
	}
	if err := store.CompleteIdempotency(ctx, "create-tunnel-1", 201, "application/json", []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	record, claimed, err = store.ClaimIdempotency(ctx, "create-tunnel-1", "hash-a")
	if err != nil {
		t.Fatal(err)
	}
	if claimed || record.Status != 201 || string(record.Body) != `{"ok":true}` {
		t.Fatalf("completed record = %+v claimed=%v", record, claimed)
	}
}

func TestRecentDataQueriesApplyWindowInDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	recentTunnel, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "最近隧道",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	oldTunnel, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "历史隧道",
		LocalURL:              "http://127.0.0.1:8081",
		ProviderID:            domain.ProviderServeo,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	oldTime := now.Add(-40 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)
	if _, err := store.db.ExecContext(
		ctx,
		`UPDATE tunnel_profiles SET updated_at = ? WHERE id = ?`,
		timeText(oldTime),
		oldTunnel.ID,
	); err != nil {
		t.Fatal(err)
	}

	recentRun, err := store.CreateRun(ctx, recentTunnel, domain.ProviderCloudflare)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLog(ctx, domain.LogEntry{
		RunID:      recentRun.ID,
		ProviderID: domain.ProviderCloudflare,
		Level:      "INFO",
		Message:    "最近日志",
	}); err != nil {
		t.Fatal(err)
	}
	recentRun.State = domain.RunStopped
	if err := store.UpdateRun(ctx, recentRun); err != nil {
		t.Fatal(err)
	}
	oldRun, err := store.CreateRun(ctx, recentTunnel, domain.ProviderCloudflare)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLog(ctx, domain.LogEntry{
		RunID:      oldRun.ID,
		ProviderID: domain.ProviderCloudflare,
		Level:      "INFO",
		Message:    "历史日志",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(
		ctx,
		`UPDATE tunnel_runs SET started_at = ? WHERE id = ?`,
		timeText(oldTime),
		oldRun.ID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(
		ctx,
		`UPDATE logs SET created_at = ? WHERE run_id = ?`,
		timeText(oldTime),
		oldRun.ID,
	); err != nil {
		t.Fatal(err)
	}

	tunnels, hasMore, err := store.TunnelsSince(ctx, cutoff, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore || len(tunnels) != 1 || tunnels[0].ID != recentTunnel.ID {
		t.Fatalf("recent tunnels = %+v hasMore=%v, want only %s", tunnels, hasMore, recentTunnel.ID)
	}
	if _, err := store.TunnelSince(ctx, oldTunnel.ID, cutoff); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("old tunnel lookup error = %v, want not found", err)
	}

	runs, hasMore, err := store.RunsSince(ctx, recentTunnel.ID, cutoff, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore || len(runs) != 1 || runs[0].ID != recentRun.ID {
		t.Fatalf("recent runs = %+v hasMore=%v, want only %s", runs, hasMore, recentRun.ID)
	}
	logs, hasMore, err := store.LogsSince(ctx, recentTunnel.ID, cutoff, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore || len(logs) != 1 || logs[0].Message != "最近日志" {
		t.Fatalf("recent logs = %+v hasMore=%v, want only recent log", logs, hasMore)
	}
}

func TestTunnelSinceFiltersNestedWebhooks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	profile, err := store.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "Webhook 窗口",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	recent, err := store.CreateWebhook(ctx, domain.Webhook{
		TunnelID:    profile.ID,
		Name:        "recent",
		State:       domain.WebhookStateActive,
		URLTemplate: "https://recent.example.test/hook",
		EventTypes:  []string{domain.WebhookEventTunnelStateChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	old, err := store.CreateWebhook(ctx, domain.Webhook{
		TunnelID:    profile.ID,
		Name:        "old",
		State:       domain.WebhookStatePaused,
		URLTemplate: "https://old.example.test/hook",
		EventTypes:  []string{domain.WebhookEventTunnelStateChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().UTC().Add(-40 * 24 * time.Hour)
	if _, err := store.db.ExecContext(
		ctx,
		`UPDATE webhook_subscriptions SET created_at = ?, updated_at = ? WHERE id = ?`,
		timeText(oldTime),
		timeText(oldTime),
		old.ID,
	); err != nil {
		t.Fatal(err)
	}

	cutoff := time.Now().UTC().Add(-30 * 24 * time.Hour)
	recentWebhooks, err := store.WebhooksSince(ctx, profile.ID, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if len(recentWebhooks) != 1 || recentWebhooks[0].ID != recent.ID {
		t.Fatalf("recent webhooks = %+v, want only %s", recentWebhooks, recent.ID)
	}

	windowed, err := store.TunnelSince(ctx, profile.ID, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if len(windowed.Webhooks) != 1 || windowed.Webhooks[0].ID != recent.ID {
		t.Fatalf("windowed tunnel webhooks = %+v, want only %s", windowed.Webhooks, recent.ID)
	}
}
