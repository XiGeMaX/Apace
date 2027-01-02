package httpapi

import (
	"context"
	"errors"
	"testing"
)

func TestManagerApplyDoesNotStartWithCanceledContext(t *testing.T) {
	service, _ := newTestService(t)
	defer service.Close()

	manager := NewManager(service, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := manager.Apply(ctx, true, true, "127.0.0.1:0"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Apply() error = %v, want context canceled", err)
	}
	if manager.server != nil {
		t.Fatal("Apply() started a server with a canceled context")
	}
}
