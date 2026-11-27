package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/xigemax/apace/brand/logo"
	frontendassets "github.com/xigemax/apace/frontend"
	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/uiapi"
	"github.com/xigemax/apace/internal/version"
)

func main() {
	if version.Requested(os.Args) {
		fmt.Println(version.Display("apace-desktop"))
		return
	}
	if err := run(); err != nil {
		slog.Error("desktop application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	service, err := app.New(ctx, app.Options{Paths: paths, Version: version.String()})
	if err != nil {
		return err
	}

	apiManager := httpapi.NewManager(service, slog.Default())
	var wailsApp *application.App
	ui := uiapi.New(ctx, service, apiManager, func(raw string) error {
		return wailsApp.Browser.OpenURL(raw)
	})
	wailsApp = application.New(application.Options{
		Name:        "Apace Quick Tunnels",
		Description: "Local-first temporary tunnel control plane",
		Icon:        logo.Icon,
		Services: []application.Service{
			application.NewService(ui),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontendassets.Dist()),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	service.SetEventSink(func(name string, payload any) {
		wailsApp.Event.Emit(name, payload)
	})
	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Apace Quick Tunnels",
		Width:     1280,
		Height:    820,
		MinWidth:  900,
		MinHeight: 620,
		URL:       "/",
	})

	go func() {
		if applyErr := uiapi.ApplyLocalInterfaces(ctx, service, apiManager); applyErr != nil {
			slog.Error("starting desktop local interfaces failed", "error", applyErr)
		}
	}()

	var closeOnce sync.Once
	wailsApp.OnShutdown(func() {
		closeOnce.Do(func() {
			cancel()
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer shutdownCancel()
			_ = apiManager.Shutdown(shutdownCtx)
			_ = service.Close()
		})
	})
	return wailsApp.Run()
}
