package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"reflect"
	"strings"
	"time"

	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/uiapi"
)

const (
	rpcBodyLimit   = 64 << 20
	eventHeartbeat = 16 * time.Second
)

var errorType = reflect.TypeFor[error]()

type Options struct {
	Listen  string
	Version string
	Service *app.Service
	Facade  *uiapi.Facade
	Assets  fs.FS
	Events  *EventHub
	Logger  *slog.Logger
	// BasePath mounts every route below a path prefix such as "/app/apace".
	BasePath string
	// Gateway selects the trusted-gateway transport profile: the listener is
	// reachable only through an authenticating reverse proxy on a Unix socket,
	// the page may be framed by the gateway UI, and loopback REST/MCP routes
	// are not proxied.
	Gateway bool
}

type Server struct {
	version  string
	service  *app.Service
	facade   *uiapi.Facade
	assets   fs.FS
	events   *EventHub
	logger   *slog.Logger
	basePath string
	gateway  bool
	server   *http.Server
}

func New(options Options) *Server {
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	events := options.Events
	if events == nil {
		events = NewEventHub()
	}
	server := &Server{
		version:  options.Version,
		service:  options.Service,
		facade:   options.Facade,
		assets:   options.Assets,
		events:   events,
		logger:   logger,
		basePath: strings.TrimSuffix(options.BasePath, "/"),
		gateway:  options.Gateway,
	}
	server.server = &http.Server{
		Addr:              options.Listen,
		Handler:           server.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      0,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return server
}

func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return err
	}
	s.logger.Info("web application listening", "address", listener.Addr().String())
	go func() {
		if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error("web application stopped unexpectedly", "error", err)
		}
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.events.Close()
	return s.server.Shutdown(ctx)
}

// Handler returns the HTTP handler served by Start. Platform entries such as
// the fnOS gateway mount it on their own listener.
func (s *Server) Handler() http.Handler {
	return s.server.Handler
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /ui-api/info", s.handleInfo)
	mux.HandleFunc("POST /ui-api/rpc", s.handleRPC)
	mux.HandleFunc("GET /ui-api/events", s.handleEvents)
	if !s.gateway {
		mux.HandleFunc("/api/v1/", s.handleAPISettingsProxy(s.handleAPIProxy))
		mux.HandleFunc("/mcp", s.handleMCPProxy)
		mux.HandleFunc("/mcp/", s.handleMCPProxy)
	}
	mux.HandleFunc("/", s.handleUI)

	var handler http.Handler = mux
	if s.gateway {
		handler = gatewayRoutes(handler)
	}
	if s.basePath != "" {
		handler = mountAt(s.basePath, handler)
	}
	return s.withCommon(handler)
}

func gatewayRoutes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		if path == "/api" || strings.HasPrefix(path, "/api/") ||
			path == "/mcp" || strings.HasPrefix(path, "/mcp/") {
			http.NotFound(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func mountAt(basePath string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		if path == basePath {
			target := basePath + "/"
			if request.URL.RawQuery != "" {
				target += "?" + request.URL.RawQuery
			}
			http.Redirect(writer, request, target, http.StatusPermanentRedirect)
			return
		}
		if !strings.HasPrefix(path, basePath+"/") {
			http.NotFound(writer, request)
			return
		}
		cloned := request.Clone(request.Context())
		cloned.URL.Path = strings.TrimPrefix(path, basePath)
		cloned.URL.RawPath = ""
		next.ServeHTTP(writer, cloned)
	})
}

func (s *Server) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": s.version,
	})
}

func (s *Server) handleInfo(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{
		"transport": "web",
		"version":   s.version,
	})
}

func (s *Server) handleRPC(writer http.ResponseWriter, request *http.Request) {
	if !s.isSameOrigin(request) || request.Header.Get("X-Apace-UI") != "1" {
		writeError(writer, http.StatusForbidden, "FORBIDDEN", "UI request origin is not allowed")
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, rpcBodyLimit)
	var payload rpcRequest
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		writeError(writer, http.StatusBadRequest, "INVALID_REQUEST", "request body is invalid")
		return
	}
	if payload.Method == "" {
		writeError(writer, http.StatusBadRequest, "INVALID_REQUEST", "method is required")
		return
	}
	if !allowedUIMethod(payload.Method) {
		writeError(writer, http.StatusNotFound, "METHOD_NOT_FOUND", "method is not available")
		return
	}

	result, err := callMethod(s.facade, payload.Method, payload.Args)
	if err != nil {
		status, code, message := uiError(err)
		if status >= http.StatusInternalServerError {
			s.logger.Error("UI RPC failed", "method", payload.Method, "error", err)
		}
		writeError(writer, status, code, message)
		return
	}
	writeJSON(writer, http.StatusOK, rpcResponse{Result: result})
}

func (s *Server) handleEvents(writer http.ResponseWriter, request *http.Request) {
	if !s.isSameOrigin(request) {
		writeError(writer, http.StatusForbidden, "FORBIDDEN", "event stream origin is not allowed")
		return
	}
	flusher, ok := writer.(http.Flusher)
	if !ok {
		writeError(writer, http.StatusInternalServerError, "EVENT_STREAM_UNAVAILABLE", "event streaming is unavailable")
		return
	}

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.WriteHeader(http.StatusOK)
	flusher.Flush()

	events, unsubscribe := s.events.Subscribe()
	defer unsubscribe()
	heartbeat := time.NewTicker(eventHeartbeat)
	defer heartbeat.Stop()

	for {
		select {
		case <-request.Context().Done():
			return
		case event, open := <-events:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", event.Name, event.Data); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(writer, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleAPISettingsProxy(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		settings, err := s.service.GetAPISettings(request.Context())
		if err != nil {
			writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "API settings are unavailable")
			return
		}
		if !settings.Enabled {
			writeError(writer, http.StatusNotFound, "API_DISABLED", "API is disabled")
			return
		}
		request = request.WithContext(context.WithValue(request.Context(), proxyListenKey{}, settings.Listen))
		next(writer, request)
	}
}

func (s *Server) handleAPIProxy(writer http.ResponseWriter, request *http.Request) {
	listen, _ := request.Context().Value(proxyListenKey{}).(string)
	s.proxyLocal(writer, request, listen)
}

func (s *Server) handleMCPProxy(writer http.ResponseWriter, request *http.Request) {
	if !s.isSameOrigin(request) {
		writeError(writer, http.StatusForbidden, "FORBIDDEN", "MCP request origin is not allowed")
		return
	}
	settings, err := s.service.GetMCPSettings(request.Context())
	if err != nil {
		writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "MCP settings are unavailable")
		return
	}
	if !settings.Enabled {
		writeError(writer, http.StatusNotFound, "MCP_DISABLED", "MCP is disabled")
		return
	}
	apiSettings, err := s.service.GetAPISettings(request.Context())
	if err != nil {
		writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "API settings are unavailable")
		return
	}
	s.proxyLocal(writer, request, apiSettings.Listen)
}

func (s *Server) proxyLocal(writer http.ResponseWriter, request *http.Request, listen string) {
	target, err := url.Parse("http://" + listen)
	if err != nil || target.Host == "" {
		writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "local interface address is invalid")
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	originalDirector := proxy.Director
	proxy.Director = func(outbound *http.Request) {
		originalDirector(outbound)
		outbound.Host = target.Host
		if outbound.Header.Get("Origin") != "" {
			outbound.Header.Set("Origin", target.Scheme+"://"+target.Host)
		}
	}
	proxy.ErrorHandler = func(outWriter http.ResponseWriter, _ *http.Request, proxyErr error) {
		s.logger.Error("local interface proxy failed", "error", proxyErr)
		writeError(outWriter, http.StatusBadGateway, "PROXY_UNAVAILABLE", "local interface is unavailable")
	}
	proxy.ServeHTTP(writer, request)
}

func (s *Server) handleUI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		writeError(writer, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method is not allowed")
		return
	}
	if s.assets == nil {
		writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "frontend assets are unavailable")
		return
	}

	assetPath := strings.TrimPrefix(path.Clean("/"+request.URL.Path), "/")
	if assetPath == "" || assetPath == "." {
		assetPath = "index.html"
	}
	content, err := fs.ReadFile(s.assets, assetPath)
	if err != nil {
		if path.Ext(assetPath) != "" {
			http.NotFound(writer, request)
			return
		}
		assetPath = "index.html"
		content, err = fs.ReadFile(s.assets, assetPath)
		if err != nil {
			writeError(writer, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "frontend entrypoint is unavailable")
			return
		}
	}

	if assetPath == "index.html" {
		writer.Header().Set("Cache-Control", "no-cache")
	} else {
		writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if contentType := mime.TypeByExtension(path.Ext(assetPath)); contentType != "" {
		writer.Header().Set("Content-Type", contentType)
	}
	http.ServeContent(writer, request, assetPath, time.Time{}, bytes.NewReader(content))
}

func (s *Server) withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic in web handler", "panic", recovered)
				writeError(writer, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
			}
		}()
		frameAncestors := "frame-ancestors 'none'"
		frameOptions := "DENY"
		if s.gateway {
			// The fnOS WebUI frames the gateway page on the same NAS origin.
			frameAncestors = "frame-ancestors 'self'"
			frameOptions = "SAMEORIGIN"
		}
		writer.Header().Set("Content-Security-Policy",
			"default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; "+
				"font-src 'self' data:; script-src 'self'; object-src 'none'; base-uri 'none'; "+frameAncestors)
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", frameOptions)
		next.ServeHTTP(writer, request)
	})
}

type proxyListenKey struct{}

type rpcRequest struct {
	Method string            `json:"method"`
	Args   []json.RawMessage `json:"args"`
}

type rpcResponse struct {
	Result any `json:"result"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

var errUnknownMethod = errors.New("method is not available")

func uiError(err error) (int, string, string) {
	switch {
	case errors.Is(err, errUnknownMethod):
		return http.StatusNotFound, "METHOD_NOT_FOUND", "method is not available"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND", "resource not found"
	case errors.Is(err, domain.ErrVersionConflict):
		return http.StatusConflict, "VERSION_CONFLICT", "resource version does not match"
	case errors.Is(err, domain.ErrHostKeyMismatch):
		return http.StatusConflict, "HOST_KEY_MISMATCH", "SSH host key changed"
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "CONFLICT", "resource conflict"
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "invalid input"
	case errors.Is(err, domain.ErrPermissionDenied):
		return http.StatusForbidden, "PERMISSION_DENIED", "permission denied"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return http.StatusGatewayTimeout, "OPERATION_TIMEOUT", "operation timed out"
	default:
		return http.StatusInternalServerError, "UI_METHOD_FAILED", "operation failed"
	}
}

var uiMethods = map[string]struct{}{
	"AddStaticSiteFile":            {},
	"BackupData":                   {},
	"BeginStaticSite":              {},
	"ChangeTunnelProvider":         {},
	"CheckProvider":                {},
	"CheckTunnelHealth":            {},
	"CheckTunnelRunHealth":         {},
	"CompleteStaticSite":           {},
	"CreateTunnel":                 {},
	"CreateWebhook":                {},
	"DeleteStaticSite":             {},
	"DeleteTunnel":                 {},
	"DeleteWebhook":                {},
	"DiscardStaticSiteDraft":       {},
	"GetAPISettings":               {},
	"GetHostKey":                   {},
	"GetMCPSettings":               {},
	"GetOperation":                 {},
	"GetProvider":                  {},
	"GetStaticSite":                {},
	"GetTunnel":                    {},
	"GetWebhookSettings":           {},
	"InstallProviderCore":          {},
	"LastLocalURL":                 {},
	"ListLogs":                     {},
	"ListProviders":                {},
	"ListRuns":                     {},
	"ListStaticSites":              {},
	"ListTunnels":                  {},
	"ListVariables":                {},
	"ListWebhookDeliveries":        {},
	"ListWebhooks":                 {},
	"OpenExternalURL":              {},
	"PreviewVariable":              {},
	"RefreshTunnelLink":            {},
	"RefreshTunnelProviderLink":    {},
	"RemoveTunnelProvider":         {},
	"ReplayWebhookDelivery":        {},
	"ResetHostKey":                 {},
	"RestoreData":                  {},
	"RevealAPIToken":               {},
	"RevealMCPToken":               {},
	"RollbackProviderCore":         {},
	"RotateAPIToken":               {},
	"RotateMCPToken":               {},
	"SendWebhookTest":              {},
	"SetTunnelEnabled":             {},
	"Snapshot":                     {},
	"StartTunnel":                  {},
	"StopTunnel":                   {},
	"UpdateAPISettings":            {},
	"UpdateLocalInterfaceSettings": {},
	"UpdateMCPSettings":            {},
	"UpdateProvider":               {},
	"UpdateTunnel":                 {},
	"UpdateWebhook":                {},
	"UpdateWebhookSettings":        {},
}

func allowedUIMethod(name string) bool {
	_, ok := uiMethods[name]
	return ok
}

func callMethod(target any, name string, args []json.RawMessage) (any, error) {
	method := reflect.ValueOf(target).MethodByName(name)
	if !method.IsValid() {
		return nil, fmt.Errorf("%w: %s", errUnknownMethod, name)
	}
	methodType := method.Type()
	if methodType.IsVariadic() || methodType.NumIn() != len(args) {
		return nil, fmt.Errorf("invalid arguments for %s", name)
	}

	values := make([]reflect.Value, len(args))
	for index, raw := range args {
		valueType := methodType.In(index)
		value := reflect.New(valueType)
		if err := json.Unmarshal(raw, value.Interface()); err != nil {
			return nil, fmt.Errorf("invalid argument %d for %s: %w", index, name, err)
		}
		values[index] = value.Elem()
	}

	results := method.Call(values)
	if len(results) > 0 && results[len(results)-1].Type().Implements(errorType) {
		last := results[len(results)-1]
		results = results[:len(results)-1]
		if !last.IsNil() {
			return nil, last.Interface().(error)
		}
	}
	switch len(results) {
	case 0:
		return nil, nil
	case 1:
		return results[0].Interface(), nil
	default:
		return nil, fmt.Errorf("method %s returned an unsupported result", name)
	}
}

func (s *Server) isSameOrigin(request *http.Request) bool {
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	if parsed.Host == request.Host {
		return true
	}
	if !s.gateway {
		return false
	}
	return forwardedAuthorityMatches(parsed, request)
}

// forwardedAuthorityMatches trusts X-Forwarded-* only in the gateway profile.
// The fnOS gateway forwards the browser-visible authority while the socket
// request itself carries the gateway's internal Host value.
func forwardedAuthorityMatches(origin *url.URL, request *http.Request) bool {
	host := firstForwarded(request.Header.Get("X-Forwarded-Host"))
	if host == "" {
		return false
	}
	proto := strings.ToLower(firstForwarded(request.Header.Get("X-Forwarded-Proto")))
	if proto != "" && proto != origin.Scheme {
		return false
	}
	candidateHost, candidatePort := splitHostPort(host)
	if candidatePort == "" {
		candidatePort = firstForwarded(request.Header.Get("X-Forwarded-Port"))
	}
	if candidatePort == "" {
		candidatePort = defaultPort(proto)
	}
	originHost, originPort := splitHostPort(origin.Host)
	if originPort == "" {
		originPort = defaultPort(origin.Scheme)
	}
	return strings.EqualFold(candidateHost, originHost) && candidatePort == originPort
}

func firstForwarded(value string) string {
	if comma := strings.IndexByte(value, ','); comma >= 0 {
		value = value[:comma]
	}
	return strings.TrimSpace(value)
}

func splitHostPort(value string) (string, string) {
	if host, port, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]"), port
	}
	return strings.Trim(strings.TrimSpace(value), "[]"), ""
}

func defaultPort(scheme string) string {
	switch scheme {
	case "https":
		return "443"
	case "http":
		return "80"
	default:
		return ""
	}
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, status int, code string, message string) {
	writeJSON(writer, status, errorResponse{
		Error: errorDetail{Code: code, Message: message},
	})
}
