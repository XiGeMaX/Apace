package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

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
