package app

import (
	"context"
	"errors"
	"testing"

	"github.com/xigemax/apace/internal/domain"
)

func TestCloudflareCoreDownloadSourceIsValidatedAndPersisted(t *testing.T) {
	t.Parallel()

	service := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	source := "gh-proxy"
	updated, err := service.UpdateProvider(ctx, domain.ProviderCloudflare, domain.UpdateProviderInput{
		CoreDownloadSource: &source,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.CoreDownloadSource != source {
		t.Fatalf("updated download source = %q, want %q", updated.CoreDownloadSource, source)
	}
	persisted, err := service.GetProvider(ctx, domain.ProviderCloudflare)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.CoreDownloadSource != source {
		t.Fatalf("persisted download source = %q, want %q", persisted.CoreDownloadSource, source)
	}

	invalid := "not-a-configured-source"
	if _, err := service.UpdateProvider(ctx, domain.ProviderCloudflare, domain.UpdateProviderInput{
		CoreDownloadSource: &invalid,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("invalid download source error = %v, want invalid input", err)
	}

	snapshot, err := service.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.CoreDownloadSources) < 4 {
		t.Fatalf("snapshot download sources = %+v, want presets", snapshot.CoreDownloadSources)
	}
}
