package uiapi

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
)

func TestUpdateLocalInterfaceSettingsStartsAndStopsSharedListener(t *testing.T) {
	t.Setenv("APACE_API_TOKEN", "")
	t.Setenv("APACE_MCP_TOKEN", "")
	ctx := context.Background()
	paths, err := config.PathsFromDataDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service, err := app.New(ctx, app.Options{Paths: paths, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = service.Close()
	})
	manager := httpapi.NewManager(
		service,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	t.Cleanup(func() {
		_ = manager.Shutdown(context.Background())
	})
	facade := New(ctx, service, manager, nil)

	listen := availableLoopbackAddress(t)
	settings, err := facade.UpdateLocalInterfaceSettings(listen)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.API.Enabled ||
		!settings.MCP.Enabled ||
		settings.API.State != "RUNNING" ||
		settings.MCP.State != "RUNNING" {
		t.Fatalf("enabled shared interface settings = %+v, want running REST and MCP", settings)
	}

	settings, err = facade.UpdateLocalInterfaceSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if settings.API.Enabled ||
		settings.MCP.Enabled ||
		settings.API.Listen != "" ||
		settings.API.State != "DISABLED" ||
		settings.MCP.State != "DISABLED" {
		t.Fatalf("disabled shared interface settings = %+v, want stopped REST and MCP", settings)
	}
}

func availableLoopbackAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}
