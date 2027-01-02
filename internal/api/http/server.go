package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi "github.com/xigemax/apace/api"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/staticweb"
	"github.com/xigemax/apace/internal/token"
)

const serverShutdownTimeout = 8 * time.Second

type Server struct {
	service    *app.Service
	logger     *slog.Logger
	server     *http.Server
	listen     string
	onError    func(error)
	mcpHandler http.Handler
}

func New(service *app.Service, listen string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	server := &Server{service: service, listen: listen, logger: logger}
	server.mcpHandler = newMCPHandler(service, service.Version(), logger)
	server.server = &http.Server{
		Addr:              listen,
		Handler:           server.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return server
}

func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.listen)
	if err != nil {
		return err
	}
	s.logger.Info("local interfaces listening", "address", listener.Addr().String())
	go func() {
		if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error("API server stopped unexpectedly", "error", err)
			if s.onError != nil {
				s.onError(err)
			}
		}
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *Server) SetErrorHandler(handler func(error)) {
	s.onError = handler
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	api := http.NewServeMux()

	api.HandleFunc("GET /api/v1/health", s.handleHealth)
	api.HandleFunc("GET /api/v1/openapi.json", s.handleOpenAPI)
	api.HandleFunc("GET /api/v1/docs", s.handleDocs)

	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/v1/providers", s.handleProviders)
	protected.HandleFunc("GET /api/v1/providers/{providerId}", s.handleProvider)
	protected.HandleFunc("PATCH /api/v1/providers/{providerId}", s.handleUpdateProvider)
	protected.HandleFunc("POST /api/v1/providers/{providerId}/core-checks", s.handleCheckProvider)
	protected.HandleFunc("POST /api/v1/providers/{providerId}/core-installations", s.handleInstallCore)
	protected.HandleFunc("POST /api/v1/providers/{providerId}/core-rollbacks", s.handleRollbackCore)
	protected.HandleFunc(
		"POST /api/v1/providers/{providerId}/core-download-source-optimizations",
		s.handleOptimizeProviderCoreDownloadSource,
	)
	protected.HandleFunc("GET /api/v1/providers/{providerId}/host-key", s.handleGetHostKey)
	protected.HandleFunc("DELETE /api/v1/providers/{providerId}/host-key", s.handleResetHostKey)

	protected.HandleFunc("GET /api/v1/variables", s.handleVariables)
	protected.HandleFunc("POST /api/v1/variables/previews", s.handleVariablePreview)
	protected.HandleFunc("GET /api/v1/webhook-events", s.handleWebhookEvents)
	protected.HandleFunc("GET /api/v1/webhook-settings", s.handleWebhookSettings)
	protected.HandleFunc("PATCH /api/v1/webhook-settings", s.handleUpdateWebhookSettings)

	protected.HandleFunc("POST /api/v1/static-sites", s.handleCreateStaticSite)
	protected.HandleFunc("GET /api/v1/static-sites", s.handleStaticSites)
	protected.HandleFunc("GET /api/v1/static-sites/{siteId}", s.handleStaticSite)
	protected.HandleFunc("DELETE /api/v1/static-sites/{siteId}", s.handleDeleteStaticSite)

	protected.HandleFunc("GET /api/v1/tunnels", s.handleTunnels)
	protected.HandleFunc("POST /api/v1/tunnels", s.handleCreateTunnel)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}", s.handleTunnel)
	protected.HandleFunc("PATCH /api/v1/tunnels/{tunnelId}", s.handleUpdateTunnel)
	protected.HandleFunc("DELETE /api/v1/tunnels/{tunnelId}", s.handleDeleteTunnel)
	protected.HandleFunc(
		"DELETE /api/v1/tunnels/{tunnelId}/providers/{providerId}",
		s.handleRemoveTunnelProvider,
	)
	protected.HandleFunc(
		"POST /api/v1/tunnels/{tunnelId}/providers/{providerId}/refreshes",
		s.handleRefreshTunnelProvider,
	)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/runs", s.handleRuns)
	protected.HandleFunc("POST /api/v1/tunnels/{tunnelId}/runs", s.handleStartRun)
	protected.HandleFunc("POST /api/v1/tunnels/{tunnelId}/health-checks", s.handleHealthCheck)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/logs", s.handleLogs)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/webhooks", s.handleWebhooks)
	protected.HandleFunc("POST /api/v1/tunnels/{tunnelId}/webhooks", s.handleCreateWebhook)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}", s.handleWebhook)
	protected.HandleFunc("PATCH /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}", s.handleUpdateWebhook)
	protected.HandleFunc("DELETE /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}", s.handleDeleteWebhook)
	protected.HandleFunc("POST /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/test-events", s.handleWebhookTest)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries", s.handleWebhookDeliveries)
	protected.HandleFunc("GET /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries/{deliveryId}", s.handleWebhookDelivery)
	protected.HandleFunc("POST /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries/{deliveryId}/replays", s.handleReplayWebhookDelivery)
	protected.HandleFunc("GET /api/v1/runs/{runId}", s.handleRun)
	protected.HandleFunc("DELETE /api/v1/runs/{runId}", s.handleStopRun)
	protected.HandleFunc("GET /api/v1/operations/{operationId}", s.handleOperation)

	api.Handle("/api/v1/", s.authenticate(s.service.APIToken, s.idempotency(protected)))
	mux.Handle("/api/v1/", s.requireAPIEnabled(api))
	if s.mcpHandler != nil {
		protection := http.NewCrossOriginProtection()
		mux.Handle(
			"/mcp",
			s.authenticate(
				s.service.MCPToken,
				s.requireMCPEnabled(protection.Handler(s.mcpHandler)),
			),
		)
	}
	return s.withCommon(mux)
}

func (s *Server) requireAPIEnabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		settings, err := s.service.GetAPISettings(request.Context())
		if err != nil {
			s.problem(
				writer,
				request,
				http.StatusServiceUnavailable,
				"API_UNAVAILABLE",
				"API settings are unavailable",
				"",
			)
			return
		}
		if !settings.Enabled {
			s.problem(writer, request, http.StatusNotFound, "API_DISABLED", "API is disabled", "")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (s *Server) requireMCPEnabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		settings, err := s.service.GetMCPSettings(request.Context())
		if err != nil {
			s.problem(
				writer,
				request,
				http.StatusServiceUnavailable,
				"MCP_UNAVAILABLE",
				"MCP settings are unavailable",
				"",
			)
			return
		}
		if !settings.Enabled || !settings.Permission.Valid() {
			s.problem(writer, request, http.StatusNotFound, "MCP_DISABLED", "MCP is disabled", "")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (s *Server) withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic in API handler", "panic", recovered)
				s.problem(writer, request, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error", "")
			}
		}()
		requestID := safeRequestID(request.Header.Get("X-Request-ID"))
		if requestID == "" {
			id, _ := uuid.NewV7()
			requestID = id.String()
		}
		writer.Header().Set("X-Request-ID", requestID)
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), requestIDKey{}, requestID)))
	})
}

func (s *Server) authenticate(expectedToken func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		header := strings.TrimSpace(request.Header.Get("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			s.problem(writer, request, http.StatusUnauthorized, "UNAUTHORIZED", "Bearer token is required", "")
			return
		}
		presented := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if !token.Match(expectedToken(), presented) {
			s.problem(writer, request, http.StatusUnauthorized, "UNAUTHORIZED", "Bearer token is invalid", "")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (s *Server) idempotency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
		if key == "" || request.Method == http.MethodGet || request.Method == http.MethodHead || request.Method == http.MethodOptions {
			next.ServeHTTP(writer, request)
			return
		}
		if requestHasMediaType(request, "multipart/form-data") {
			next.ServeHTTP(writer, request)
			return
		}
		if len(key) > 128 || !validIdempotencyKey(key) {
			s.problem(writer, request, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is invalid", "")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, 1024*1024))
		if err != nil {
			s.problem(writer, request, http.StatusBadRequest, "INVALID_REQUEST_BODY", "Request body could not be read", "")
			return
		}
		_ = request.Body.Close()
		request.Body = io.NopCloser(bytes.NewReader(body))
		requestHash := idempotencyHash(request.Method, request.URL.Path, body)
		record, claimed, err := s.service.ClaimIdempotency(request.Context(), key, requestHash)
		if err != nil {
			s.fail(writer, request, err)
			return
		}
		if !claimed {
			if record.RequestHash != requestHash {
				s.problem(writer, request, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "Idempotency-Key was reused with a different request", "")
				return
			}
			if record.Status == 0 {
				s.problem(writer, request, http.StatusConflict, "IDEMPOTENCY_IN_PROGRESS", "A request with this Idempotency-Key is still in progress", "")
				return
			}
			writer.Header().Set("Idempotency-Replayed", "true")
			if record.ContentType != "" {
				writer.Header().Set("Content-Type", record.ContentType)
			}
			writer.WriteHeader(record.Status)
			if request.Method != http.MethodHead {
				_, _ = writer.Write(record.Body)
			}
			return
		}

		buffer := &bufferedResponse{header: make(http.Header)}
		next.ServeHTTP(buffer, request)
		if buffer.status == 0 {
			buffer.status = http.StatusOK
		}
		persistCtx, cancelPersist := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelPersist()
		if buffer.status >= http.StatusInternalServerError {
			if err := s.service.ReleaseIdempotency(persistCtx, key); err != nil {
				s.logger.Error("releasing idempotency claim", "key", key, "error", err)
			}
		} else {
			if err := s.service.CompleteIdempotency(
				persistCtx,
				key,
				buffer.status,
				buffer.header.Get("Content-Type"),
				buffer.body.Bytes(),
			); err != nil {
				s.logger.Error("completing idempotency claim", "key", key, "error", err)
			}
		}
		copyHeader(writer.Header(), buffer.header)
		writer.WriteHeader(buffer.status)
		_, _ = writer.Write(buffer.body.Bytes())
	})
}

func (s *Server) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	s.data(writer, http.StatusOK, map[string]any{
		"status": "ok", "version": s.service.Version(), "apiVersion": "v1",
	})
}

func (s *Server) handleOpenAPI(writer http.ResponseWriter, _ *http.Request) {
	document, err := openapi.JSON()
	if err != nil {
		http.Error(writer, "OpenAPI document is unavailable", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(document)
}

func (s *Server) handleDocs(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Apace API</title><style>body{font:16px/1.6 system-ui;max-width:760px;margin:48px auto;padding:0 24px;color:#17313c}a{color:#087f75}code{background:#eef4f3;padding:2px 6px;border-radius:4px}</style></head><body><h1>Apace REST API</h1><p>OpenAPI 3.1 contract: <a href="/api/v1/openapi.json"><code>/api/v1/openapi.json</code></a></p><p>All resource endpoints require the REST token as <code>Authorization: Bearer &lt;token&gt;</code>.</p><p>Base path: <code>/api/v1</code></p><p>MCP Streamable HTTP endpoint: <code>/mcp</code>. It uses a separate Bearer token and the permission level configured in Settings.</p></body></html>`))
}

func (s *Server) handleProviders(writer http.ResponseWriter, request *http.Request) {
	providers, err := s.service.ListProviders(request.Context())
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedData(writer, request, providers)
}

func (s *Server) handleProvider(writer http.ResponseWriter, request *http.Request) {
	providerID := domain.ProviderID(request.PathValue("providerId"))
	providerConfig, err := s.service.GetProvider(request.Context(), providerID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, providerConfig)
}

func (s *Server) handleUpdateProvider(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.UpdateProviderInput
	if !s.decode(writer, request, &input) {
		return
	}
	providerID := domain.ProviderID(request.PathValue("providerId"))
	providerConfig, err := s.service.UpdateProvider(request.Context(), providerID, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, providerConfig)
}

func (s *Server) handleCheckProvider(writer http.ResponseWriter, request *http.Request) {
	status, err := s.service.CheckProvider(request.Context(), domain.ProviderID(request.PathValue("providerId")))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, status)
}

func (s *Server) handleInstallCore(writer http.ResponseWriter, request *http.Request) {
	op, err := s.service.StartCoreInstall(request.Context(), domain.ProviderID(request.PathValue("providerId")))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set("Location", "/api/v1/operations/"+op.ID)
	s.data(writer, http.StatusAccepted, op)
}

func (s *Server) handleRollbackCore(writer http.ResponseWriter, request *http.Request) {
	op, err := s.service.StartCoreRollback(request.Context(), domain.ProviderID(request.PathValue("providerId")))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set("Location", "/api/v1/operations/"+op.ID)
	s.data(writer, http.StatusAccepted, op)
}

func (s *Server) handleOptimizeProviderCoreDownloadSource(writer http.ResponseWriter, request *http.Request) {
	result, err := s.service.OptimizeProviderCoreDownloadSource(
		request.Context(),
		domain.ProviderID(request.PathValue("providerId")),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, result)
}

func (s *Server) handleGetHostKey(writer http.ResponseWriter, request *http.Request) {
	fingerprint, found, err := s.service.GetHostKey(request.Context(), domain.ProviderID(request.PathValue("providerId")))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, map[string]any{"fingerprint": fingerprint, "isTrusted": found})
}

func (s *Server) handleResetHostKey(writer http.ResponseWriter, request *http.Request) {
	if err := s.service.ResetHostKey(request.Context(), domain.ProviderID(request.PathValue("providerId"))); err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleVariables(writer http.ResponseWriter, request *http.Request) {
	catalog := s.service.ListVariableCatalog(request.Context())
	s.paginatedData(writer, request, catalog)
}

func (s *Server) handleVariablePreview(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.VariablePreviewInput
	if !s.decode(writer, request, &input) {
		return
	}
	result, err := s.service.PreviewVariableTemplate(request.Context(), input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, result)
}

func (s *Server) handleWebhookEvents(writer http.ResponseWriter, request *http.Request) {
	s.paginatedData(writer, request, domain.WebhookEventCatalog())
}

func (s *Server) handleWebhookSettings(writer http.ResponseWriter, request *http.Request) {
	settings, err := s.service.GetWebhookSettings(request.Context())
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, settings)
}

func (s *Server) handleUpdateWebhookSettings(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.UpdateWebhookSettingsInput
	if !s.decode(writer, request, &input) {
		return
	}
	settings, err := s.service.PatchWebhookSettings(request.Context(), input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, settings)
}

func (s *Server) handleWebhooks(writer http.ResponseWriter, request *http.Request) {
	webhooks, err := s.service.ListWebhooks(request.Context(), request.PathValue("tunnelId"))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedData(writer, request, webhooks)
}

func (s *Server) handleWebhook(writer http.ResponseWriter, request *http.Request) {
	webhook, err := s.service.GetWebhook(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, webhook)
}

func (s *Server) handleCreateWebhook(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.CreateWebhookInput
	if !s.decode(writer, request, &input) {
		return
	}
	tunnelID := request.PathValue("tunnelId")
	webhook, err := s.service.CreateWebhook(request.Context(), tunnelID, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set(
		"Location",
		"/api/v1/tunnels/"+tunnelID+"/webhooks/"+webhook.ID,
	)
	s.data(writer, http.StatusCreated, webhook)
}

func (s *Server) handleUpdateWebhook(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.UpdateWebhookInput
	if !s.decode(writer, request, &input) {
		return
	}
	webhook, err := s.service.UpdateWebhook(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
		input,
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, webhook)
}

func (s *Server) handleDeleteWebhook(writer http.ResponseWriter, request *http.Request) {
	if err := s.service.DeleteWebhook(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
	); err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleWebhookTest(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		EventType string `json:"eventType,omitempty"`
	}
	if request.ContentLength != 0 {
		if !s.requireJSON(writer, request) {
			return
		}
		if !s.decode(writer, request, &input) {
			return
		}
	}
	delivery, err := s.service.SendWebhookTest(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
		input.EventType,
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set(
		"Location",
		"/api/v1/tunnels/"+request.PathValue("tunnelId")+"/webhooks/"+
			request.PathValue("webhookId")+"/deliveries/"+delivery.ID,
	)
	s.data(writer, http.StatusAccepted, delivery)
}

func (s *Server) handleWebhookDeliveries(writer http.ResponseWriter, request *http.Request) {
	deliveries, err := s.service.ListWebhookDeliveries(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
		100,
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedData(writer, request, deliveries)
}

func (s *Server) handleWebhookDelivery(writer http.ResponseWriter, request *http.Request) {
	delivery, err := s.service.GetWebhookDelivery(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
		request.PathValue("deliveryId"),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, delivery)
}

func (s *Server) handleReplayWebhookDelivery(writer http.ResponseWriter, request *http.Request) {
	delivery, err := s.service.ReplayWebhookDelivery(
		request.Context(),
		request.PathValue("tunnelId"),
		request.PathValue("webhookId"),
		request.PathValue("deliveryId"),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set(
		"Location",
		"/api/v1/tunnels/"+request.PathValue("tunnelId")+"/webhooks/"+
			request.PathValue("webhookId")+"/deliveries/"+delivery.ID,
	)
	s.data(writer, http.StatusAccepted, delivery)
}

func (s *Server) handleCreateStaticSite(writer http.ResponseWriter, request *http.Request) {
	if !s.requireMultipart(writer, request) {
		return
	}
	const multipartOverhead = 2 << 20
	request.Body = http.MaxBytesReader(writer, request.Body, staticweb.MaxTotalBytes+multipartOverhead)
	if err := request.ParseMultipartForm(8 << 20); err != nil {
		s.problem(
			writer,
			request,
			http.StatusBadRequest,
			"INVALID_MULTIPART",
			"Static site upload is invalid or exceeds the 100 MiB limit",
			"",
		)
		return
	}
	defer request.MultipartForm.RemoveAll()
	files := request.MultipartForm.File["files"]
	paths := request.MultipartForm.Value["paths"]
	if len(files) == 0 {
		s.problem(writer, request, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "At least one file is required", "")
		return
	}
	if len(paths) != 0 && len(paths) != len(files) {
		s.problem(writer, request, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "paths must match files one-to-one", "")
		return
	}

	draft, err := s.service.BeginStaticSite(request.Context())
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	completed := false
	defer func() {
		if !completed {
			_ = s.service.DiscardStaticSiteDraft(context.Background(), draft.ID)
		}
	}()
	for index, header := range files {
		filePath := header.Filename
		if len(paths) != 0 {
			filePath = paths[index]
		}
		part, err := header.Open()
		if err != nil {
			s.problem(writer, request, http.StatusBadRequest, "INVALID_MULTIPART", "Static file could not be opened", "")
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(part, staticweb.MaxFileBytes+1))
		_ = part.Close()
		if readErr != nil {
			s.problem(writer, request, http.StatusBadRequest, "INVALID_MULTIPART", "Static file could not be read", "")
			return
		}
		if _, err := s.service.AddStaticSiteFile(request.Context(), draft.ID, filePath, data); err != nil {
			s.fail(writer, request, err)
			return
		}
	}
	site, err := s.service.CompleteStaticSite(request.Context(), draft.ID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	completed = true
	writer.Header().Set("Location", "/api/v1/static-sites/"+site.ID)
	s.data(writer, http.StatusCreated, site)
}

func (s *Server) handleStaticSites(writer http.ResponseWriter, request *http.Request) {
	limit, offset, err := pageParameters(request)
	if err != nil {
		s.problem(
			writer,
			request,
			http.StatusBadRequest,
			"INVALID_CURSOR",
			"Pagination parameters are invalid",
			err.Error(),
		)
		return
	}
	sites, hasMore, err := s.service.ListStaticSites(request.Context(), limit, offset)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedPage(writer, request, sites, limit, offset, hasMore)
}

func (s *Server) handleStaticSite(writer http.ResponseWriter, request *http.Request) {
	site, err := s.service.GetStaticSite(request.Context(), request.PathValue("siteId"))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, site)
}

func (s *Server) handleDeleteStaticSite(writer http.ResponseWriter, request *http.Request) {
	if err := s.service.DeleteStaticSite(request.Context(), request.PathValue("siteId")); err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTunnels(writer http.ResponseWriter, request *http.Request) {
	tunnels, err := s.service.ListTunnels(request.Context())
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedData(writer, request, tunnels)
}

func (s *Server) handleCreateTunnel(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.CreateTunnelInput
	if !s.decode(writer, request, &input) {
		return
	}
	tunnel, err := s.service.CreateTunnel(request.Context(), input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set("Location", "/api/v1/tunnels/"+tunnel.ID)
	s.data(writer, http.StatusCreated, tunnel)
}

func (s *Server) handleTunnel(writer http.ResponseWriter, request *http.Request) {
	tunnel, err := s.service.GetTunnel(request.Context(), request.PathValue("tunnelId"))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, tunnel)
}

func (s *Server) handleUpdateTunnel(writer http.ResponseWriter, request *http.Request) {
	if !s.requireJSON(writer, request) {
		return
	}
	var input domain.UpdateTunnelInput
	if !s.decode(writer, request, &input) {
		return
	}
	tunnel, err := s.service.UpdateTunnel(request.Context(), request.PathValue("tunnelId"), input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, tunnel)
}

func (s *Server) handleDeleteTunnel(writer http.ResponseWriter, request *http.Request) {
	if err := s.service.DeleteTunnel(request.Context(), request.PathValue("tunnelId")); err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoveTunnelProvider(writer http.ResponseWriter, request *http.Request) {
	tunnel, err := s.service.RemoveTunnelProvider(
		request.Context(),
		request.PathValue("tunnelId"),
		domain.ProviderID(request.PathValue("providerId")),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, tunnel)
}

func (s *Server) handleRefreshTunnelProvider(writer http.ResponseWriter, request *http.Request) {
	run, err := s.service.RefreshTunnelProviderLink(
		request.Context(),
		request.PathValue("tunnelId"),
		domain.ProviderID(request.PathValue("providerId")),
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusAccepted, run)
}

func (s *Server) handleRuns(writer http.ResponseWriter, request *http.Request) {
	limit, offset, err := pageParameters(request)
	if err != nil {
		s.problem(writer, request, http.StatusBadRequest, "INVALID_CURSOR", "Pagination parameters are invalid", err.Error())
		return
	}
	runs, hasMore, err := s.service.ListRunsPage(
		request.Context(),
		request.PathValue("tunnelId"),
		limit,
		offset,
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedPage(writer, request, runs, limit, offset, hasMore)
}

func (s *Server) handleStartRun(writer http.ResponseWriter, request *http.Request) {
	if request.ContentLength != 0 && !s.requireJSON(writer, request) {
		return
	}
	var input domain.StartTunnelInput
	if request.ContentLength != 0 && !s.decode(writer, request, &input) {
		return
	}
	run, err := s.service.StartTunnel(request.Context(), request.PathValue("tunnelId"), input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.Header().Set("Location", "/api/v1/runs/"+run.ID)
	s.data(writer, http.StatusAccepted, run)
}

func (s *Server) handleRun(writer http.ResponseWriter, request *http.Request) {
	run, err := s.service.GetRun(request.Context(), request.PathValue("runId"))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, run)
}

func (s *Server) handleStopRun(writer http.ResponseWriter, request *http.Request) {
	if err := s.service.StopRun(request.Context(), request.PathValue("runId")); err != nil {
		s.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHealthCheck(writer http.ResponseWriter, request *http.Request) {
	tunnelID := request.PathValue("tunnelId")
	runID := strings.TrimSpace(request.URL.Query().Get("runId"))
	var (
		health domain.HealthSnapshot
		err    error
	)
	if runID == "" {
		health, err = s.service.CheckTunnelHealth(request.Context(), tunnelID)
	} else {
		health, err = s.service.CheckTunnelRunHealth(request.Context(), tunnelID, runID)
	}
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, health)
}

func (s *Server) handleLogs(writer http.ResponseWriter, request *http.Request) {
	limit, offset, err := pageParameters(request)
	if err != nil {
		s.problem(writer, request, http.StatusBadRequest, "INVALID_CURSOR", "Pagination parameters are invalid", err.Error())
		return
	}
	logs, hasMore, err := s.service.ListLogsPage(
		request.Context(),
		request.PathValue("tunnelId"),
		limit,
		offset,
	)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.paginatedPage(writer, request, logs, limit, offset, hasMore)
}

func (s *Server) handleOperation(writer http.ResponseWriter, request *http.Request) {
	op, err := s.service.Operation(request.Context(), request.PathValue("operationId"))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.data(writer, http.StatusOK, op)
}

func (s *Server) decode(writer http.ResponseWriter, request *http.Request, target any) bool {
	defer request.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		s.problem(writer, request, http.StatusBadRequest, "INVALID_JSON", "Request body is invalid JSON", err.Error())
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		s.problem(writer, request, http.StatusBadRequest, "INVALID_JSON", "Request body must contain one JSON value", "")
		return false
	}
	return true
}

func (s *Server) requireJSON(writer http.ResponseWriter, request *http.Request) bool {
	if !requestHasMediaType(request, "application/json") {
		s.problem(writer, request, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json", "")
		return false
	}
	return true
}

func (s *Server) requireMultipart(writer http.ResponseWriter, request *http.Request) bool {
	if !requestHasMediaType(request, "multipart/form-data") {
		s.problem(writer, request, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be multipart/form-data", "")
		return false
	}
	return true
}

func requestHasMediaType(request *http.Request, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	return err == nil && strings.EqualFold(mediaType, expected)
}

func (s *Server) data(writer http.ResponseWriter, status int, data any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{"data": data})
}

type pageMetadata struct {
	NextCursor string `json:"nextCursor,omitempty"`
	HasMore    bool   `json:"hasMore"`
}

func (s *Server) paginatedData(writer http.ResponseWriter, request *http.Request, values any) {
	items, err := toAnySlice(values)
	if err != nil {
		s.problem(writer, request, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error", "")
		return
	}
	limit, offset, err := pageParameters(request)
	if err != nil {
		s.problem(writer, request, http.StatusBadRequest, "INVALID_CURSOR", "Pagination parameters are invalid", err.Error())
		return
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	page := items[start:end]
	meta := pageMetadata{HasMore: end < len(items)}
	if meta.HasMore {
		meta.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(end)))
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(map[string]any{"data": page, "pagination": meta})
}

func (s *Server) paginatedPage(
	writer http.ResponseWriter,
	request *http.Request,
	values any,
	limit int,
	offset int,
	hasMore bool,
) {
	items, err := toAnySlice(values)
	if err != nil {
		s.problem(writer, request, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error", "")
		return
	}
	meta := pageMetadata{HasMore: hasMore}
	if hasMore {
		nextOffset := offset + len(items)
		meta.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(nextOffset)))
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(map[string]any{"data": items, "pagination": meta})
}

func toAnySlice(value any) ([]any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var items []any
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []any{}
	}
	return items, nil
}

func pageParameters(request *http.Request) (int, int, error) {
	limit := 20
	if raw := request.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, fmt.Errorf("limit must be between 1 and 100")
		}
		limit = parsed
	}
	offset := 0
	if raw := request.URL.Query().Get("cursor"); raw != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return 0, 0, fmt.Errorf("cursor is malformed")
		}
		offset, err = strconv.Atoi(string(decoded))
		if err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("cursor is malformed")
		}
	}
	return limit, offset, nil
}

type bufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (b *bufferedResponse) Header() http.Header {
	return b.header
}

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(data []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(data)
}

func copyHeader(destination, source http.Header) {
	for key, values := range source {
		destination[key] = append([]string(nil), values...)
	}
}

func idempotencyHash(method, path string, body []byte) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte(method))
	_, _ = hash.Write([]byte{'\n'})
	_, _ = hash.Write([]byte(path))
	_, _ = hash.Write([]byte{'\n'})
	_, _ = hash.Write(body)
	return hex.EncodeToString(hash.Sum(nil))
}

func validIdempotencyKey(value string) bool {
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.' || char == ':' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) fail(writer http.ResponseWriter, request *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "INTERNAL_ERROR"
	detail := "Internal server error"
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status, code, detail = http.StatusNotFound, "NOT_FOUND", "Resource not found"
	case errors.Is(err, domain.ErrVersionConflict):
		status, code, detail = http.StatusConflict, "VERSION_CONFLICT", "Resource version does not match"
	case errors.Is(err, domain.ErrConflict):
		status, code, detail = http.StatusConflict, "CONFLICT", err.Error()
	case errors.Is(err, domain.ErrInvalidInput):
		status, code, detail = http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error()
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		status, code, detail = http.StatusGatewayTimeout, "OPERATION_TIMEOUT", "Operation timed out"
	}
	if status >= 500 {
		s.logger.Error("API request failed", "error", err, "path", request.URL.Path)
	}
	s.problem(writer, request, status, code, detail, "")
}

func (s *Server) problem(writer http.ResponseWriter, request *http.Request, status int, code, detail, extra string) {
	requestID, _ := request.Context().Value(requestIDKey{}).(string)
	writer.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	writer.WriteHeader(status)
	body := map[string]any{
		"type":      "https://apace.local/problems/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		"title":     http.StatusText(status),
		"status":    status,
		"detail":    detail,
		"instance":  request.URL.Path,
		"code":      code,
		"requestId": requestID,
	}
	if extra != "" {
		body["errors"] = extra
	}
	_ = json.NewEncoder(writer).Encode(body)
}

func safeRequestID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 128 {
		return ""
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.' {
			continue
		}
		return ""
	}
	return value
}

type requestIDKey struct{}
