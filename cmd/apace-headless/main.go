package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/version"
)

func main() {
	if err := run(); err != nil {
		slog.Error("headless server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		listen    string
		dataDir   string
		tokenFile string
	)
	flag.StringVar(&listen, "api-listen", "", "REST API listen address (default from settings or 127.0.0.1:17890)")
	flag.StringVar(&dataDir, "data-dir", "", "application data directory")
	flag.StringVar(&tokenFile, "token-file", "", "API bearer token file")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	if dataDir != "" {
		paths, err = config.PathsFromDataDir(dataDir)
		if err != nil {
			return err
		}
	}
	if tokenFile != "" {
		paths.TokenPath, err = filepath.Abs(tokenFile)
		if err != nil {
			return fmt.Errorf("resolving token file: %w", err)
		}
	}

	service, err := app.New(ctx, app.Options{Paths: paths, Version: version.String()})
	if err != nil {
		return err
	}
	defer service.Close()

	if listen == "" {
		settings, err := service.GetAPISettings(ctx)
		if err != nil {
			return err
		}
		listen = settings.Listen
	}
	if listen == "" {
		listen = "127.0.0.1:17890"
	}
	if _, err := service.UpdateAPISettings(ctx, true, listen); err != nil {
		return err
	}
	mcpSettings, err := service.GetMCPSettings(ctx)
	if err != nil {
		return err
	}

	manager := httpapi.NewManager(service, slog.Default())
	if err := manager.Apply(ctx, true, mcpSettings.Enabled, listen); err != nil {
		return err
	}
	slog.Info("Apace headless API ready", "address", listen, "tokenFile", paths.TokenPath)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	err = manager.Shutdown(shutdownCtx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
