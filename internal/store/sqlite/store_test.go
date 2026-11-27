package sqlite

import (
	"context"
	"errors"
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
	if len(providers) != 4 {
		t.Fatalf("provider count = %d, want 4", len(providers))
	}
	if providers[0].ID != domain.ProviderCloudflare {
		t.Fatalf("first provider = %s, want cloudflare", providers[0].ID)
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
		Name:       "四路预览",
		LocalURL:   "http://127.0.0.1:8080",
		ProviderID: domain.ProviderCloudflare,
		ProviderIDs: []domain.ProviderID{
			domain.ProviderLocalhostRun,
			domain.ProviderServeo,
			domain.ProviderCloudflare,
			domain.ProviderLocaltunnel,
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
	if len(saved.ProviderRuns) != 4 {
		t.Fatalf("provider run count = %d, want 4", len(saved.ProviderRuns))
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
