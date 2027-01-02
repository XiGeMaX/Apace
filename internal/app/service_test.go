package app

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/instance"
	"github.com/xigemax/apace/internal/provider"
)

func TestMCPSettingsDefaultsAndRiskAcknowledgement(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	settings, err := service.GetMCPSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Enabled || settings.Permission != domain.MCPPermissionBasic {
		t.Fatalf("default MCP settings = %+v, want disabled basic", settings)
	}
	if _, err := service.UpdateMCPSettings(ctx, true, "ROOT", false); !errors.Is(
		err,
		domain.ErrInvalidInput,
	) {
		t.Fatalf("invalid permission error = %v, want invalid input", err)
	}
	if _, err := service.UpdateMCPSettings(
		ctx,
		true,
		domain.MCPPermissionFull,
		false,
	); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("unacknowledged full permission error = %v, want invalid input", err)
	}

	settings, err = service.UpdateMCPSettings(
		ctx,
		true,
		domain.MCPPermissionFull,
		true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled ||
		settings.Permission != domain.MCPPermissionFull ||
		settings.RiskAcknowledgedAt == nil {
		t.Fatalf("full MCP settings = %+v, want acknowledged full access", settings)
	}

	settings, err = service.UpdateMCPSettings(
		ctx,
		false,
		domain.MCPPermissionAdvanced,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Enabled ||
		settings.Permission != domain.MCPPermissionAdvanced ||
		settings.RiskAcknowledgedAt != nil {
		t.Fatalf("advanced MCP settings = %+v, want disabled without risk record", settings)
	}
}

func TestSnapshotUsesEmptyCollections(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()

	snapshot, err := service.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Providers == nil || snapshot.Tunnels == nil {
		t.Fatalf("snapshot collections must be initialized: %+v", snapshot)
	}
}

func TestNewRejectsDuplicateDataDirectory(t *testing.T) {
	paths := newTestPaths(t)
	first, err := New(context.Background(), Options{Paths: paths, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = first.Close()
		}
	})

	if _, err := New(context.Background(), Options{Paths: paths, Version: "test"}); !errors.Is(err, instance.ErrInUse) {
		t.Fatalf("second New() error = %v, want ErrInUse", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true

	second, err := New(context.Background(), Options{Paths: paths, Version: "test"})
	if err != nil {
		t.Fatalf("New() after release failed: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRESTAndMCPTokensAreIndependent(t *testing.T) {
	t.Setenv("APACE_API_TOKEN", "")
	t.Setenv("APACE_MCP_TOKEN", "")
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	apiToken := service.APIToken()
	mcpToken := service.MCPToken()
	if apiToken == "" || mcpToken == "" {
		t.Fatal("generated tokens must not be empty")
	}
	if apiToken == mcpToken {
		t.Fatal("REST and MCP tokens must be independent")
	}
	settings, err := service.GetMCPSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.TokenMasked == "" || settings.TokenMasked == mcpToken {
		t.Fatalf("masked MCP token = %q, want non-revealing mask", settings.TokenMasked)
	}

	rotated, err := service.RotateMCPToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if service.MCPToken() == mcpToken {
		t.Fatal("MCP token was not rotated")
	}
	if service.APIToken() != apiToken {
		t.Fatal("rotating MCP token changed the REST token")
	}
	if rotated.LastRotated == nil || rotated.TokenMasked == "" {
		t.Fatalf("rotated MCP settings = %+v", rotated)
	}
}

func TestAPIListenRequiresLoopbackAddress(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	initial, err := service.GetLocalInterfaceSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if initial.API.Enabled || initial.MCP.Enabled || initial.API.Listen != "" {
		t.Fatalf("default local interface settings = %+v, want no TCP listener", initial)
	}
	if _, err := service.UpdateAPISettings(ctx, true, ""); !errors.Is(
		err,
		domain.ErrInvalidInput,
	) {
		t.Fatalf("enabled API without listen address error = %v, want invalid input", err)
	}
	if _, err := service.UpdateAPISettings(ctx, true, "0.0.0.0:17890"); !errors.Is(
		err,
		domain.ErrInvalidInput,
	) {
		t.Fatalf("non-loopback API listen error = %v, want invalid input", err)
	}
	settings, err := service.UpdateAPISettings(ctx, true, "127.0.0.1:17890")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.Listen != "127.0.0.1:17890" {
		t.Fatalf("API settings = %+v, want enabled loopback listener", settings)
	}
}

func TestUpdateLocalInterfaceSettingsSynchronizesRESTAndMCP(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	settings, err := service.UpdateLocalInterfaceSettings(ctx, " 127.0.0.1:17890 ")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.API.Enabled ||
		!settings.MCP.Enabled ||
		settings.API.Listen != "127.0.0.1:17890" {
		t.Fatalf("shared listener settings = %+v, want REST and MCP enabled", settings)
	}

	if _, err := service.UpdateLocalInterfaceSettings(ctx, "0.0.0.0:17890"); !errors.Is(
		err,
		domain.ErrInvalidInput,
	) {
		t.Fatalf("non-loopback shared listener error = %v, want invalid input", err)
	}
	settings, err = service.GetLocalInterfaceSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.API.Enabled ||
		!settings.MCP.Enabled ||
		settings.API.Listen != "127.0.0.1:17890" {
		t.Fatalf("settings after rejected address = %+v, want prior listener", settings)
	}

	settings, err = service.UpdateLocalInterfaceSettings(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if settings.API.Enabled || settings.MCP.Enabled || settings.API.Listen != "" {
		t.Fatalf("cleared listener settings = %+v, want REST and MCP disabled", settings)
	}
}

func TestBackupDataCreatesReadableSnapshot(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	if _, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "备份验证",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	}); err != nil {
		t.Fatal(err)
	}

	backup, err := service.BackupData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if backup.Path == "" || backup.Size <= 0 {
		t.Fatalf("backup info = %+v, want a non-empty file", backup)
	}
	info, err := os.Stat(backup.Path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("backup permissions = %o, want no group or other access", info.Mode().Perm())
	}

	db, err := sql.Open("sqlite", backup.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var providers int
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers`).Scan(&providers); err != nil {
		t.Fatal(err)
	}
	if providers != 5 {
		t.Fatalf("backup provider count = %d, want 5", providers)
	}
	var tunnelName string
	if err := db.QueryRow(`SELECT name FROM tunnel_profiles LIMIT 1`).Scan(&tunnelName); err != nil {
		t.Fatal(err)
	}
	if tunnelName != "备份验证" {
		t.Fatalf("backup tunnel name = %q, want 备份验证", tunnelName)
	}
}

func TestRestoreDataReplacesDatabaseAndCreatesSafetySnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source := newTestService(t)
	defer source.Close()

	if _, err := source.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "恢复来源",
		LocalURL:              "http://127.0.0.1:8091",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	}); err != nil {
		t.Fatal(err)
	}
	backup, err := source.BackupData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(backup.Path)
	if err != nil {
		t.Fatal(err)
	}

	target := newTestService(t)
	defer target.Close()
	if _, err := target.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "恢复前数据",
		LocalURL:              "http://127.0.0.1:8092",
		ProviderID:            domain.ProviderServeo,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	}); err != nil {
		t.Fatal(err)
	}

	info, err := target.RestoreData(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if info.RestoredAt.IsZero() || info.SourceSize != int64(len(data)) || info.SchemaVersion < 1 {
		t.Fatalf("restore info = %+v, want populated metadata", info)
	}
	if info.SafetyBackup.Path == "" || info.SafetyBackup.Size <= 0 {
		t.Fatalf("safety backup = %+v, want a readable snapshot", info.SafetyBackup)
	}

	snapshot, err := target.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Tunnels) != 1 || snapshot.Tunnels[0].Name != "恢复来源" {
		t.Fatalf("tunnels after restore = %+v, want only restored source tunnel", snapshot.Tunnels)
	}

	safetyDB, err := sql.Open("sqlite", info.SafetyBackup.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer safetyDB.Close()
	var safetyTunnel string
	if err := safetyDB.QueryRow(`SELECT name FROM tunnel_profiles LIMIT 1`).Scan(&safetyTunnel); err != nil {
		t.Fatal(err)
	}
	if safetyTunnel != "恢复前数据" {
		t.Fatalf("safety backup tunnel = %q, want 恢复前数据", safetyTunnel)
	}
}

func TestRestoreDataRejectsInvalidFileWithoutChangingCurrentDatabase(t *testing.T) {
	t.Parallel()
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	if _, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "保留当前数据",
		LocalURL:              "http://127.0.0.1:8093",
		ProviderID:            domain.ProviderLocaltunnel,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.RestoreData(ctx, []byte("not a sqlite database")); !errors.Is(
		err,
		domain.ErrInvalidInput,
	) {
		t.Fatalf("invalid restore error = %v, want invalid input", err)
	}
	if _, err := service.RestoreData(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty restore error = %v, want invalid input", err)
	}

	snapshot, err := service.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Tunnels) != 1 || snapshot.Tunnels[0].Name != "保留当前数据" {
		t.Fatalf("tunnels after rejected restore = %+v, want current data intact", snapshot.Tunnels)
	}
}

func TestStartTunnelStartsProvidersConcurrentlyAndToleratesPartialFailure(t *testing.T) {
	service := newTestService(t)
	defer service.Close()

	entered := make(chan domain.ProviderID, 4)
	release := make(chan struct{})
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare:   blockedRunner{id: domain.ProviderCloudflare, entered: entered, release: release, startErr: errors.New("cloudflare unavailable")},
		domain.ProviderLocaltunnel:  blockedRunner{id: domain.ProviderLocaltunnel, entered: entered, release: release},
		domain.ProviderServeo:       blockedRunner{id: domain.ProviderServeo, entered: entered, release: release},
		domain.ProviderLocalhostRun: blockedRunner{id: domain.ProviderLocalhostRun, entered: entered, release: release},
	}

	profile, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:       "并发四路",
		LocalURL:   "http://127.0.0.1:8080",
		ProviderID: domain.ProviderCloudflare,
		ProviderIDs: []domain.ProviderID{
			domain.ProviderCloudflare,
			domain.ProviderLocaltunnel,
			domain.ProviderServeo,
			domain.ProviderLocalhostRun,
		},
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		_, startErr := service.StartTunnel(context.Background(), profile.ID, domain.StartTunnelInput{})
		result <- startErr
	}()

	enteredProviders := make(map[domain.ProviderID]struct{}, 4)
	for range 4 {
		select {
		case providerID := <-entered:
			enteredProviders[providerID] = struct{}{}
		case <-time.After(2 * time.Second):
			t.Fatalf("providers started sequentially; only %v entered Start", enteredProviders)
		}
	}
	close(release)

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("partial provider failure returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StartTunnel did not return")
	}

	saved, err := service.GetTunnel(context.Background(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.ProviderRuns) != 4 {
		t.Fatalf("provider run count = %d, want 4", len(saved.ProviderRuns))
	}
	for _, run := range saved.ProviderRuns {
		if run.ProviderID == domain.ProviderCloudflare {
			if run.State != domain.RunError {
				t.Fatalf("cloudflare state = %s, want ERROR", run.State)
			}
			continue
		}
		if run.State != domain.RunStarting {
			t.Fatalf("%s state = %s, want STARTING", run.ProviderID, run.State)
		}
	}

	if err := service.StopTunnel(context.Background(), profile.ID); err != nil {
		t.Fatal(err)
	}
	stopped, err := service.GetTunnel(context.Background(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range stopped.ProviderRuns {
		if run.ProviderID == domain.ProviderCloudflare {
			continue
		}
		if run.State != domain.RunStopped {
			t.Fatalf("%s state after stop = %s, want STOPPED", run.ProviderID, run.State)
		}
	}
}

func TestStartTunnelStopsProviderWhenNoLinkArrivesBeforeTimeout(t *testing.T) {
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	service.providerTimeout = 40 * time.Millisecond

	session := &silentSession{
		events:  make(chan provider.Event),
		stopped: make(chan struct{}),
		done:    make(chan struct{}),
	}
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare: silentRunner{
			id:      domain.ProviderCloudflare,
			session: session,
		},
	}
	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "link timeout",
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
	if _, err := service.StartTunnel(ctx, profile.ID, domain.StartTunnelInput{}); err != nil {
		t.Fatal(err)
	}

	select {
	case <-session.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("provider session was not stopped after the link timeout")
	}
	select {
	case <-session.done:
	case <-time.After(2 * time.Second):
		t.Fatal("provider run did not settle after the link timeout")
	}

	updated, err := service.GetTunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	run := runForProvider(updated.ProviderRuns, domain.ProviderCloudflare)
	if run == nil {
		t.Fatal("timed out provider run is missing")
	}
	if run.State != domain.RunError || run.EndedAt == nil {
		t.Fatalf("timed out run = %+v, want ended ERROR run", run)
	}
	if !strings.Contains(run.LastError, "did not generate a public link") {
		t.Fatalf("timed out run error = %q, want clear link timeout message", run.LastError)
	}
}

func TestProviderDisableIsGlobalAndRejectsActiveRoutes(t *testing.T) {
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	disabled := false
	serveo, err := service.UpdateProvider(ctx, domain.ProviderServeo, domain.UpdateProviderInput{
		IsEnabled: &disabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	if serveo.Enabled {
		t.Fatal("serveo remained enabled")
	}
	if _, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "disabled provider",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderServeo,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("create with disabled provider error = %v, want invalid input", err)
	}

	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "multi provider",
		LocalURL:              "http://127.0.0.1:8081",
		ProviderID:            domain.ProviderCloudflare,
		ProviderIDs:           []domain.ProviderID{domain.ProviderCloudflare, domain.ProviderLocaltunnel},
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	providerNames := profile.ProviderIDs
	providerNames = append(providerNames, domain.ProviderServeo)
	profile.ProviderIDs = providerNames
	profile.ProviderID = providerNames[0]
	if _, err := service.UpdateTunnel(ctx, profile.ID, domain.UpdateTunnelInput{
		ProviderIDs: providerNames,
		Version:     profile.Version,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("adding disabled provider error = %v, want invalid input", err)
	}

	entered := make(chan domain.ProviderID, 1)
	release := make(chan struct{})
	close(release)
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare: blockedRunner{
			id: domain.ProviderCloudflare, entered: entered, release: release,
		},
	}
	profile.ProviderIDs = []domain.ProviderID{domain.ProviderCloudflare}
	profile.ProviderID = domain.ProviderCloudflare
	updated, err := service.UpdateTunnel(ctx, profile.ID, domain.UpdateTunnelInput{
		ProviderIDs: profile.ProviderIDs,
		Version:     profile.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartTunnel(ctx, updated.ID, domain.StartTunnelInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateProvider(ctx, domain.ProviderCloudflare, domain.UpdateProviderInput{
		IsEnabled: &disabled,
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("disable active provider error = %v, want conflict", err)
	}
}

func TestUpdateTunnelAllowsAddingProviderWhileRouteIsActive(t *testing.T) {
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	entered := make(chan domain.ProviderID, 1)
	release := make(chan struct{})
	close(release)
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare: blockedRunner{
			id: domain.ProviderCloudflare, entered: entered, release: release,
		},
	}
	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "active provider addition",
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
	if _, err := service.StartTunnel(ctx, profile.ID, domain.StartTunnelInput{}); err != nil {
		t.Fatal(err)
	}

	active, err := service.GetTunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	added, err := service.UpdateTunnel(ctx, profile.ID, domain.UpdateTunnelInput{
		ProviderIDs: []domain.ProviderID{
			domain.ProviderCloudflare,
			domain.ProviderServeo,
		},
		Version: active.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sameProviderIDs(
		added.ProviderIDs,
		[]domain.ProviderID{domain.ProviderCloudflare, domain.ProviderServeo},
	) {
		t.Fatalf("providerIds after addition = %v", added.ProviderIDs)
	}
	if run := runForProvider(added.ProviderRuns, domain.ProviderCloudflare); !isActive(run) {
		t.Fatalf("active cloudflare route changed during provider addition: %+v", added.ProviderRuns)
	}

	if _, err := service.UpdateTunnel(ctx, profile.ID, domain.UpdateTunnelInput{
		ProviderIDs: []domain.ProviderID{domain.ProviderServeo},
		Version:     added.Version,
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("removing active provider error = %v, want conflict", err)
	}
}

func TestRefreshTunnelProviderLinkOnlyRestartsSelectedRoute(t *testing.T) {
	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	entered := make(chan domain.ProviderID, 8)
	release := make(chan struct{})
	close(release)
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare: blockedRunner{
			id: domain.ProviderCloudflare, entered: entered, release: release,
		},
		domain.ProviderServeo: blockedRunner{
			id: domain.ProviderServeo, entered: entered, release: release,
		},
	}
	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "independent refresh",
		LocalURL:              "http://127.0.0.1:8082",
		ProviderID:            domain.ProviderCloudflare,
		ProviderIDs:           []domain.ProviderID{domain.ProviderCloudflare, domain.ProviderServeo},
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartTunnel(ctx, profile.ID, domain.StartTunnelInput{}); err != nil {
		t.Fatal(err)
	}
	initial, err := service.GetTunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	initialCloudflare := runForProvider(initial.ProviderRuns, domain.ProviderCloudflare)
	initialServeo := runForProvider(initial.ProviderRuns, domain.ProviderServeo)
	if initialCloudflare == nil || initialServeo == nil {
		t.Fatalf("initial runs = %+v, want both providers", initial.ProviderRuns)
	}

	refreshed, err := service.RefreshTunnelProviderLink(ctx, profile.ID, domain.ProviderServeo)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.ProviderID != domain.ProviderServeo {
		t.Fatalf("refreshed provider = %s, want serveo", refreshed.ProviderID)
	}
	updated, err := service.GetTunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	updatedCloudflare := runForProvider(updated.ProviderRuns, domain.ProviderCloudflare)
	updatedServeo := runForProvider(updated.ProviderRuns, domain.ProviderServeo)
	if updatedCloudflare == nil || updatedCloudflare.ID != initialCloudflare.ID {
		t.Fatalf("cloudflare run changed during serveo refresh: before=%+v after=%+v", initialCloudflare, updatedCloudflare)
	}
	if updatedServeo == nil || updatedServeo.ID == initialServeo.ID {
		t.Fatalf("serveo run was not replaced: before=%+v after=%+v", initialServeo, updatedServeo)
	}

	if err := service.StopTunnel(ctx, profile.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetTunnelEnabled(ctx, profile.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RefreshTunnelProviderLink(
		ctx,
		profile.ID,
		domain.ProviderServeo,
	); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("refresh disabled tunnel error = %v, want conflict", err)
	}
}

func TestRemoveTunnelProviderStopsOnlySelectedRoute(t *testing.T) {
	service := newTestService(t)
	defer service.Close()

	entered := make(chan domain.ProviderID, 4)
	release := make(chan struct{})
	close(release)
	service.runners = map[domain.ProviderID]provider.Runner{
		domain.ProviderCloudflare:   blockedRunner{id: domain.ProviderCloudflare, entered: entered, release: release},
		domain.ProviderLocaltunnel:  blockedRunner{id: domain.ProviderLocaltunnel, entered: entered, release: release},
		domain.ProviderServeo:       blockedRunner{id: domain.ProviderServeo, entered: entered, release: release},
		domain.ProviderLocalhostRun: blockedRunner{id: domain.ProviderLocalhostRun, entered: entered, release: release},
	}

	profile, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:       "独立移除路由",
		LocalURL:   "http://127.0.0.1:8080",
		ProviderID: domain.ProviderCloudflare,
		ProviderIDs: []domain.ProviderID{
			domain.ProviderCloudflare,
			domain.ProviderLocaltunnel,
			domain.ProviderServeo,
			domain.ProviderLocalhostRun,
		},
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetTunnelEnabled(context.Background(), profile.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartTunnel(context.Background(), profile.ID, domain.StartTunnelInput{}); err != nil {
		t.Fatal(err)
	}

	updated, err := service.RemoveTunnelProvider(context.Background(), profile.ID, domain.ProviderServeo)
	if err != nil {
		t.Fatal(err)
	}
	wantProviders := []domain.ProviderID{
		domain.ProviderCloudflare,
		domain.ProviderLocaltunnel,
		domain.ProviderLocalhostRun,
	}
	if !sameProviderIDs(updated.ProviderIDs, wantProviders) {
		t.Fatalf("providerIds after remove = %v, want %v", updated.ProviderIDs, wantProviders)
	}
	if len(updated.ProviderRuns) != len(wantProviders) {
		t.Fatalf("provider run count after remove = %d, want %d", len(updated.ProviderRuns), len(wantProviders))
	}

	runs, err := service.ListRuns(context.Background(), profile.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	stateByProvider := make(map[domain.ProviderID]domain.RunState, len(runs))
	for _, run := range runs {
		stateByProvider[run.ProviderID] = run.State
	}
	if stateByProvider[domain.ProviderServeo] != domain.RunStopped {
		t.Fatalf("serveo state = %s, want STOPPED", stateByProvider[domain.ProviderServeo])
	}
	for _, providerID := range wantProviders {
		if stateByProvider[providerID] != domain.RunStarting {
			t.Fatalf("%s state = %s, want STARTING", providerID, stateByProvider[providerID])
		}
	}
}

func TestRemoveTunnelProviderRequiresAnotherRoute(t *testing.T) {
	service := newTestService(t)
	defer service.Close()

	profile, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:                  "最后一条路由",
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
	if _, err := service.RemoveTunnelProvider(
		context.Background(),
		profile.ID,
		domain.ProviderCloudflare,
	); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("last provider removal error = %v, want conflict", err)
	}
}

func TestStaticSiteTunnelLifecycle(t *testing.T) {
	service := newTestService(t)
	defer service.Close()

	draft, err := service.BeginStaticSite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddStaticSiteFile(
		context.Background(),
		draft.ID,
		"index.html",
		[]byte("<!doctype html><title>Static Apace</title>"),
	); err != nil {
		t.Fatal(err)
	}
	site, err := service.CompleteStaticSite(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	tunnel, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:         "静态站点",
		SourceType:   domain.SourceStatic,
		StaticSiteID: site.ID,
		ProviderID:   domain.ProviderCloudflare,
		HealthPath:   "/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if tunnel.SourceType != domain.SourceStatic || tunnel.StaticSite == nil {
		t.Fatalf("static tunnel metadata missing: %+v", tunnel)
	}
	if !strings.HasPrefix(tunnel.LocalURL, "http://127.0.0.1:") || !strings.HasSuffix(tunnel.LocalURL, "/") {
		t.Fatalf("static local URL = %q", tunnel.LocalURL)
	}
	response, err := http.Get(tunnel.LocalURL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "Static Apace") {
		t.Fatalf("static site response status=%d body=%q", response.StatusCode, body)
	}
	if err := service.DeleteStaticSite(context.Background(), site.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("DeleteStaticSite() error = %v, want conflict", err)
	}
	if err := service.DeleteTunnel(context.Background(), tunnel.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetStaticSite(context.Background(), site.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("static site after tunnel delete error = %v, want not found", err)
	}
}

func TestStaticSiteTunnelURLRefreshesOnRestart(t *testing.T) {
	paths := newTestPaths(t)
	service := newTestServiceWithPaths(t, paths)

	draft, err := service.BeginStaticSite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddStaticSiteFile(
		context.Background(),
		draft.ID,
		"index.html",
		[]byte("<!doctype html><title>Persistent site</title>"),
	); err != nil {
		t.Fatal(err)
	}
	site, err := service.CompleteStaticSite(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	tunnel, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:         "重启静态站点",
		SourceType:   domain.SourceStatic,
		StaticSiteID: site.ID,
		ProviderID:   domain.ProviderCloudflare,
		HealthPath:   "/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	service = newTestServiceWithPaths(t, paths)
	defer service.Close()
	reloaded, err := service.GetTunnel(context.Background(), tunnel.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.LocalURL == "" {
		t.Fatalf("refreshed static local URL = %q (previous %q)", reloaded.LocalURL, tunnel.LocalURL)
	}
	response, err := http.Get(reloaded.LocalURL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "Persistent site") {
		t.Fatalf("reloaded static response status=%d body=%q", response.StatusCode, body)
	}
}

type blockedRunner struct {
	id       domain.ProviderID
	entered  chan<- domain.ProviderID
	release  <-chan struct{}
	startErr error
}

type silentRunner struct {
	id      domain.ProviderID
	session provider.Session
}

func (r silentRunner) ID() domain.ProviderID {
	return r.id
}

func (silentRunner) Check(context.Context, domain.Provider) (domain.CoreStatus, error) {
	return domain.CoreStatus{}, nil
}

func (r silentRunner) Start(context.Context, provider.StartRequest) (provider.Session, error) {
	return r.session, nil
}

type silentSession struct {
	events   chan provider.Event
	stopped  chan struct{}
	done     chan struct{}
	stopOnce sync.Once
	doneOnce sync.Once
}

func (s *silentSession) Events() <-chan provider.Event {
	return s.events
}

func (s *silentSession) Stop(context.Context) error {
	s.stopOnce.Do(func() {
		if s.stopped != nil {
			close(s.stopped)
		}
		close(s.events)
		if s.done != nil {
			s.doneOnce.Do(func() { close(s.done) })
		}
	})
	return nil
}

func (r blockedRunner) ID() domain.ProviderID {
	return r.id
}

func (blockedRunner) Check(context.Context, domain.Provider) (domain.CoreStatus, error) {
	return domain.CoreStatus{}, nil
}

func (r blockedRunner) Start(context.Context, provider.StartRequest) (provider.Session, error) {
	r.entered <- r.id
	<-r.release
	if r.startErr != nil {
		return nil, r.startErr
	}
	return &testSession{events: make(chan provider.Event)}, nil
}

type testSession struct {
	events   chan provider.Event
	stopOnce sync.Once
}

func (s *testSession) Events() <-chan provider.Event {
	return s.events
}

func (s *testSession) Stop(context.Context) error {
	s.stopOnce.Do(func() {
		close(s.events)
	})
	return nil
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	return newTestServiceWithPaths(t, newTestPaths(t))
}

func newTestPaths(t *testing.T) config.Paths {
	t.Helper()
	root := t.TempDir()
	paths := config.Paths{
		DataDir:   root,
		DBPath:    filepath.Join(root, "apace.db"),
		LogDir:    filepath.Join(root, "logs"),
		TokenPath: filepath.Join(root, "api-token"),
		CoreDir:   filepath.Join(root, "cores"),
	}
	for _, directory := range []string{paths.LogDir, paths.CoreDir} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func newTestServiceWithPaths(t *testing.T, paths config.Paths) *Service {
	t.Helper()
	service, err := New(context.Background(), Options{Paths: paths, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return service
}
