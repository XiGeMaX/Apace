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
	api     bool
	mcp     bool
}

func NewManager(service *app.Service, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{service: service, logger: logger}
}

func (m *Manager) Apply(ctx context.Context, apiEnabled bool, mcpEnabled bool, listen string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	if m.server != nil {
		shutdownCtx, cancel := context.WithTimeout(ctx, serverShutdownTimeout)
		err := m.server.Shutdown(shutdownCtx)
		cancel()
		m.server = nil
		if err != nil {
			return err
		}
	}
	m.api = apiEnabled
	m.mcp = mcpEnabled
	m.listen = listen
	if !apiEnabled && !mcpEnabled {
		m.setStates("DISABLED", "")
		return nil
	}

	server := New(m.service, listen, m.logger)
	server.SetErrorHandler(func(err error) {
		m.handleServerError(server, err)
	})
	if err := server.Start(); err != nil {
		m.setStates("ERROR", err.Error())
		return err
	}
	m.server = server
	m.setStates("RUNNING", "")
	return nil
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server == nil {
		m.setStates("STOPPED", "")
		return nil
	}
	err := m.server.Shutdown(ctx)
	m.server = nil
	m.setStates("STOPPED", "")
	return err
}

func (m *Manager) handleServerError(server *Server, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != server {
		return
	}
	m.setStates("ERROR", err.Error())
}

func (m *Manager) setStates(state string, lastError string) {
	if m.api {
		m.service.SetAPIState(state, lastError)
	} else {
		m.service.SetAPIState("DISABLED", "")
	}
	if m.mcp {
		m.service.SetMCPState(state, lastError)
	} else {
		m.service.SetMCPState("DISABLED", "")
	}
}
