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
				// gateway adapter has established that the request is
				// same-origin in the browser.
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
	if err != nil || parsed.Host == "" || parsed.User != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	originHost, originPort := splitAuthority(parsed.Host)
	originPort = portOrDefault(originPort, parsed.Scheme)
	sameOriginMetadata := strings.EqualFold(
		strings.TrimSpace(request.Header.Get("Sec-Fetch-Site")),
		"same-origin",
	)

	requestHost, requestPort := splitAuthority(request.Host)
	if gatewayAuthorityMatches(requestHost, requestPort, originHost, originPort, parsed.Scheme, false, false) {
		return true
	}
	if sameOriginMetadata {
		return true
	}
	rpcEvidence := request.Method == http.MethodPost && request.Header.Get("X-Apace-UI") == "1"
	host := firstForwarded(request.Header.Get("X-Forwarded-Host"))
	if host != "" {
		candidateHost, candidatePort := splitAuthority(host)
		if candidatePort == "" {
			candidatePort = firstForwarded(request.Header.Get("X-Forwarded-Port"))
		}
		return gatewayAuthorityMatches(
			candidateHost,
			candidatePort,
			originHost,
			originPort,
			parsed.Scheme,
			true,
			rpcEvidence,
		)
	}
	return gatewayAuthorityMatches(
		requestHost,
		requestPort,
		originHost,
		originPort,
		parsed.Scheme,
		true,
		rpcEvidence,
	)
}

func gatewayVisibleHost(request *http.Request) string {
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	if origin == "" {
		return ""
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Host
}

// The fnOS gateway forwards Host from nginx $host, which drops a non-default
// browser port. It also currently reports X-Forwarded-Proto as http for HTTPS
// visits, so the adapter must not reconstruct the Origin from that header.
func gatewayAuthorityMatches(
	candidateHost string,
	candidatePort string,
	originHost string,
	originPort string,
	scheme string,
	portMayBeMissing bool,
	evidence bool,
) bool {
	if !strings.EqualFold(candidateHost, originHost) {
		return false
	}
	if portOrDefault(candidatePort, scheme) == originPort {
		return true
	}
	return portMayBeMissing && candidatePort == "" && evidence
}

func portOrDefault(port string, scheme string) string {
	if port != "" {
		return port
	}
	return defaultPort(scheme)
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
