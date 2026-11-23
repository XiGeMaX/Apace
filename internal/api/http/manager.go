package httpapi

import (
	"context"
	"log/slog"
	"sync"

	"github.com/xigemax/apace/internal/app"
)

type Manager struct {
	mu      sync.Mutex
	service *app.Service
	logger  *slog.Logger
	server  *Server
	listen  string
}

func NewManager(service *app.Service, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{service: service, logger: logger}
}

func (m *Manager) Apply(ctx context.Context, enabled bool, listen string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.server != nil {
		shutdownCtx, cancel := context.WithTimeout(ctx, serverShutdownTimeout)
		err := m.server.Shutdown(shutdownCtx)
		cancel()
		m.server = nil
		if err != nil {
			return err
		}
	}
	if !enabled {
		m.service.SetAPIState("DISABLED", "")
		return nil
	}

	server := New(m.service, listen, m.logger)
	if err := server.Start(); err != nil {
		return err
	}
	m.server = server
	m.listen = listen
	return nil
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server == nil {
		m.service.SetAPIState("STOPPED", "")
		return nil
	}
	err := m.server.Shutdown(ctx)
	m.server = nil
	return err
}
