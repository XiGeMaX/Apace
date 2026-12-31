//go:build fnos

package fnos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	frontendassets "github.com/xigemax/apace/frontend"
	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/uiapi"
	"github.com/xigemax/apace/internal/version"
	"github.com/xigemax/apace/internal/webui"
)

func Run(ctx context.Context, paths Paths) error {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	dataPaths, err := config.PathsFromDataDir(paths.DataDirectory())
	if err != nil {
		return err
	}
	service, err := app.New(ctx, app.Options{Paths: dataPaths, Version: version.String()})
	if err != nil {
		return err
	}
	apiManager := httpapi.NewManager(service, logger)
	facade := uiapi.New(ctx, service, apiManager, nil)
	events := webui.NewEventHub()
	service.SetEventSink(events.Publish)

	if err := uiapi.ApplyLocalInterfaces(ctx, service, apiManager); err != nil {
		logger.Error("starting local interfaces failed", "error", err)
	}

	web := webui.New(webui.Options{
		Version:  version.String(),
		Service:  service,
		Facade:   facade,
		Assets:   frontendassets.Dist(),
		Events:   events,
		Logger:   logger,
		BasePath: GatewayPrefix,
		Gateway:  true,
	})

	listener, err := listenGateway(paths.SocketPath())
	if err != nil {
		_ = apiManager.Shutdown(context.Background())
		_ = service.Close()
		return err
	}
	defer func() {
		_ = listener.Close()
		_ = removeSocket(paths.SocketPath())
	}()

	server := &http.Server{
		Handler:           gatewayHandler(web.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()
	logger.Info("Apace fnOS gateway started", "socket", paths.SocketPath(), "prefix", GatewayPrefix)

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-serveErr:
		logger.Error("fnOS gateway listener stopped", "error", runErr)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	webErr := web.Shutdown(shutdownCtx)
	apiErr := apiManager.Shutdown(shutdownCtx)
	serviceErr := service.Close()
	return errors.Join(runErr, shutdownErr, webErr, apiErr, serviceErr)
}

func listenGateway(socketPath string) (net.Listener, error) {
	if info, err := os.Lstat(socketPath); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("gateway socket path exists and is not a socket: %s", socketPath)
		}
		if err := os.Remove(socketPath); err != nil {
			return nil, fmt.Errorf("removing stale gateway socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("checking gateway socket: %w", err)
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("opening fnOS gateway socket: %w", err)
	}
	if err := os.Chmod(socketPath, 0o660); err != nil {
		_ = listener.Close()
		_ = os.Remove(socketPath)
		return nil, fmt.Errorf("securing fnOS gateway socket: %w", err)
	}
	return listener, nil
}

func removeSocket(socketPath string) error {
	info, err := os.Lstat(socketPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return nil
	}
	return os.Remove(socketPath)
}
