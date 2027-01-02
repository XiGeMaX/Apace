package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	frontendassets "github.com/xigemax/apace/frontend"
	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/runuser"
	"github.com/xigemax/apace/internal/uiapi"
	"github.com/xigemax/apace/internal/version"
	"github.com/xigemax/apace/internal/webui"
)

func main() {
	if version.Requested(os.Args) {
		fmt.Println(version.Display("apace-web"))
		return
	}
	runuser.HardenUmask()
	if err := runuser.EnsureUnprivileged("apace-web"); err != nil {
		slog.Error("web application refused to start", "error", err)
		os.Exit(1)
	}
	if err := run(); err != nil {
		slog.Error("web application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	service, err := app.New(ctx, app.Options{Paths: paths, Version: version.String()})
	if err != nil {
		return err
	}
	apiManager := httpapi.NewManager(service, logger)
	facade := uiapi.New(ctx, service, apiManager, nil)
	events := webui.NewEventHub()
	service.SetEventSink(events.Publish)

	server := webui.New(webui.Options{
		Listen:  envOrDefault("APACE_WEB_LISTEN", "127.0.0.1:8080"),
		Version: version.String(),
		Service: service,
		Facade:  facade,
		Assets:  frontendassets.Dist(),
		Events:  events,
		Logger:  logger,
	})
	if err := server.Start(); err != nil {
		_ = apiManager.Shutdown(context.Background())
		_ = service.Close()
		return err
	}
	// The web console binds first so a REST/MCP listen address that overlaps
	// the console port (persisted from an earlier save) can never block web
	// access; local interfaces simply report their bind error in Settings.
	if err := uiapi.ApplyLocalInterfaces(ctx, service, apiManager); err != nil {
		logger.Error("starting local interfaces failed", "error", err)
	}

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	serverErr := server.Shutdown(shutdownCtx)
	apiErr := apiManager.Shutdown(shutdownCtx)
	serviceErr := service.Close()
	return errors.Join(serverErr, apiErr, serviceErr)
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
