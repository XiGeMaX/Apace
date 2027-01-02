//go:build fnos

package fnos

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// gatewayHandler adapts the shared web handler to the fnOS unified gateway.
// All fnOS-specific transport behavior lives behind this build tag: the shared
// webui handler keeps its default routes, strict framing, and strict Origin
// check in every other build.
func gatewayHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		if path == GatewayPrefix {
			target := GatewayPrefix + "/"
			if request.URL.RawQuery != "" {
				target += "?" + request.URL.RawQuery
			}
			http.Redirect(writer, request, target, http.StatusPermanentRedirect)
			return
		}
		if !strings.HasPrefix(path, GatewayPrefix+"/") {
			http.NotFound(writer, request)
			return
		}

		// The gateway exposes the web console only. Loopback REST and MCP
		// listeners stay reachable to local processes but are never proxied.
		relative := strings.TrimPrefix(path, GatewayPrefix)
		if relative == "/api" || strings.HasPrefix(relative, "/api/") ||
			relative == "/mcp" || strings.HasPrefix(relative, "/mcp/") {
			http.NotFound(writer, request)
			return
		}

		cloned := request.Clone(request.Context())
		cloned.URL.Path = relative
		cloned.URL.RawPath = ""
		if gatewayOriginAllowed(request) {
			if visible := gatewayVisibleHost(request); visible != "" {
				// The shared handler compares Origin against request.Host.
				// Expose the browser-visible authority to it only when the
				// forwarded authority actually matches the Origin.
				cloned.Host = visible
			}
		}
		for name := range cloned.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-trim-") {
				cloned.Header.Del(name)
			}
		}

		wrapped := &gatewayResponseWriter{ResponseWriter: writer}
		next.ServeHTTP(wrapped, cloned)
	})
}

// gatewayOriginAllowed validates a gateway request the same way the shared
// handler will, but against the authority the browser actually used.
func gatewayOriginAllowed(request *http.Request) bool {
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
	host := firstForwarded(request.Header.Get("X-Forwarded-Host"))
	if host == "" {
		return false
	}
	proto := strings.ToLower(firstForwarded(request.Header.Get("X-Forwarded-Proto")))
	if proto != "" && proto != parsed.Scheme {
		return false
	}
	candidateHost, candidatePort := splitAuthority(host)
	if candidatePort == "" {
		candidatePort = firstForwarded(request.Header.Get("X-Forwarded-Port"))
	}
	if candidatePort == "" {
		candidatePort = defaultPort(proto)
	}
	originHost, originPort := splitAuthority(parsed.Host)
	if originPort == "" {
		originPort = defaultPort(parsed.Scheme)
	}
	return strings.EqualFold(candidateHost, originHost) && candidatePort == originPort
}

func gatewayVisibleHost(request *http.Request) string {
	host := firstForwarded(request.Header.Get("X-Forwarded-Host"))
	if host == "" {
		return ""
	}
	proto := strings.ToLower(firstForwarded(request.Header.Get("X-Forwarded-Proto")))
	port := firstForwarded(request.Header.Get("X-Forwarded-Port"))
	candidateHost, candidatePort := splitAuthority(host)
	if candidatePort == "" {
		candidatePort = port
	}
	if candidatePort == "" || candidatePort == defaultPort(proto) {
		if strings.Contains(candidateHost, ":") {
			return "[" + candidateHost + "]"
		}
		return candidateHost
	}
	return net.JoinHostPort(candidateHost, candidatePort)
}

func firstForwarded(value string) string {
	if comma := strings.IndexByte(value, ','); comma >= 0 {
		value = value[:comma]
	}
	return strings.TrimSpace(value)
}

func splitAuthority(value string) (string, string) {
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

// gatewayResponseWriter lets the fnOS WebUI frame the page on the same NAS
// origin without changing the shared handler's strict CSP and DENY defaults.
type gatewayResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *gatewayResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	rewriteGatewayHeaders(w.Header())
	w.ResponseWriter.WriteHeader(status)
}

func (w *gatewayResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *gatewayResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *gatewayResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func rewriteGatewayHeaders(header http.Header) {
	header.Set("X-Frame-Options", "SAMEORIGIN")
	constraint := header.Get("Content-Security-Policy")
	if strings.Contains(constraint, "frame-ancestors 'none'") {
		header.Set(
			"Content-Security-Policy",
			strings.ReplaceAll(constraint, "frame-ancestors 'none'", "frame-ancestors 'self'"),
		)
	}
}
