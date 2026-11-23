package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	frontendassets "github.com/xigemax/apace/frontend"
	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/version"
)

func main() {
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

	ui := &ApaceUI{ctx: ctx, service: service, api: httpapi.NewManager(service, slog.Default())}
	wailsApp := application.New(application.Options{
		Name:        "Apace快速隧道",
		Description: "Local-first temporary tunnel control plane",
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
	ui.app = wailsApp
	service.SetEventSink(func(name string, payload any) {
		wailsApp.Event.Emit(name, payload)
	})
	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Apace快速隧道",
		Width:     1280,
		Height:    820,
		MinWidth:  900,
		MinHeight: 620,
		URL:       "/",
	})

	if settings, settingsErr := service.GetAPISettings(ctx); settingsErr == nil && settings.Enabled {
		go func() {
			if applyErr := ui.api.Apply(ctx, true, settings.Listen); applyErr != nil {
				slog.Error("starting desktop REST API failed", "error", applyErr)
			}
		}()
	}

	var closeOnce sync.Once
	wailsApp.OnShutdown(func() {
		closeOnce.Do(func() {
			cancel()
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer shutdownCancel()
			_ = ui.api.Shutdown(shutdownCtx)
			_ = service.Close()
		})
	})
	return wailsApp.Run()
}

type ApaceUI struct {
	ctx     context.Context
	app     *application.App
	service *app.Service
	api     *httpapi.Manager
}

func (u *ApaceUI) Snapshot() (domain.AppSnapshot, error) {
	return u.service.Snapshot(u.ctx)
}

func (u *ApaceUI) LastLocalURL() string {
	return u.service.LastLocalURL(u.ctx)
}

func (u *ApaceUI) OpenExternalURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("unsupported URL")
	}
	if u.app == nil {
		return errors.New("application is not ready")
	}
	return u.app.Browser.OpenURL(parsed.String())
}
