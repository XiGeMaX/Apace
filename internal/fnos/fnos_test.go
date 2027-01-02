//go:build fnos

package fnos

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xigemax/apace/internal/webui"
)

func TestLoadPaths(t *testing.T) {
	for name, value := range map[string]string{
		"TRIM_APPDEST": t.TempDir() + "/app",
		"TRIM_PKGETC":  t.TempDir() + "/etc",
		"TRIM_PKGVAR":  t.TempDir() + "/var",
		"TRIM_PKGTMP":  t.TempDir() + "/tmp",
		"TRIM_PKGHOME": t.TempDir() + "/home",
	} {
		t.Setenv(name, value)
	}
	paths, err := LoadPaths()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths.SocketPath(), paths.AppDest+"/app.sock"; got != want {
		t.Fatalf("socket = %q, want %q", got, want)
	}
	if got, want := paths.DataDirectory(), paths.PkgHome+"/data"; got != want {
		t.Fatalf("data = %q, want %q", got, want)
	}
}

func TestLoadPathsRejectsRelativeDirectories(t *testing.T) {
	for name, value := range map[string]string{
		"TRIM_APPDEST": "/app",
		"TRIM_PKGETC":  "/etc",
		"TRIM_PKGVAR":  "relative/var",
		"TRIM_PKGTMP":  "/tmp",
		"TRIM_PKGHOME": "/home",
	} {
		t.Setenv(name, value)
	}
	if _, err := LoadPaths(); err == nil {
		t.Fatal("relative runtime path was accepted")
	}
}

func TestGatewayHandlerStripsIdentityHeaders(t *testing.T) {
	var got http.Header
	handler := gatewayHandler(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		got = request.Header.Clone()
	}))
	request := httptest.NewRequest(http.MethodGet, "http://gateway/app/apace/", nil)
	request.Header.Set("X-Trim-Userid", "1000")
	request.Header.Set("X-Trim-Isadmin", "true")
	request.Header.Set("X-Trim-Username", "alice")
	request.Header.Set("X-Request-Id", "keep")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	for name := range got {
		if len(name) >= 7 && (name[:7] == "X-Trim-" || name[:7] == "x-trim-") {
			t.Fatalf("identity header leaked to the shared handler: %s", name)
		}
	}
	if got.Get("X-Request-Id") != "keep" {
		t.Fatal("unrelated header was removed")
	}
	if request.Header.Get("X-Trim-Userid") != "1000" {
		t.Fatal("original request was mutated")
	}
}

func testWebHandler() http.Handler {
	return webui.New(webui.Options{
		Version: "test",
		Assets: fstest.MapFS{
			"index.html": &fstest.MapFile{Data: []byte("<html>apace</html>")},
		},
	}).Handler()
}

func TestGatewayRoutingAndFraming(t *testing.T) {
	shared := testWebHandler()
	handler := gatewayHandler(shared)

	tests := []struct {
		name     string
		method   string
		path     string
		status   int
		location string
	}{
		{"health below prefix", http.MethodGet, "/app/apace/healthz", http.StatusOK, ""},
		{"info below prefix", http.MethodGet, "/app/apace/ui-api/info", http.StatusOK, ""},
		{"index below prefix", http.MethodGet, "/app/apace/", http.StatusOK, ""},
		{"bare prefix redirects", http.MethodGet, "/app/apace", http.StatusPermanentRedirect, "/app/apace/"},
		{"root is outside the mount", http.MethodGet, "/healthz", http.StatusNotFound, ""},
		{"rest api is not proxied", http.MethodGet, "/app/apace/api/v1/tunnels", http.StatusNotFound, ""},
		{"mcp is not proxied", http.MethodPost, "/app/apace/mcp", http.StatusNotFound, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "http://gateway"+test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d, body = %s", response.Code, test.status, response.Body.String())
			}
			if test.location != "" && response.Header().Get("Location") != test.location {
				t.Fatalf("location = %q, want %q", response.Header().Get("Location"), test.location)
			}
			if test.status == http.StatusOK && test.path == "/app/apace/" {
				if response.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
					t.Fatalf("X-Frame-Options = %q", response.Header().Get("X-Frame-Options"))
				}
				if !strings.Contains(response.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
					t.Fatalf("CSP = %q", response.Header().Get("Content-Security-Policy"))
				}
			}
		})
	}

	raw := httptest.NewRecorder()
	shared.ServeHTTP(raw, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil))
	if raw.Code != http.StatusOK {
		t.Fatalf("shared handler status = %d", raw.Code)
	}
	if raw.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("shared handler X-Frame-Options = %q, want DENY", raw.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(raw.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("shared handler CSP = %q", raw.Header().Get("Content-Security-Policy"))
	}
}

func TestGatewaySameOriginUsesForwardedAuthority(t *testing.T) {
	shared := testWebHandler()
	handler := gatewayHandler(shared)
	newRequest := func(origin string) *http.Request {
		request := httptest.NewRequest(
			http.MethodPost,
			"http://gateway/app/apace/ui-api/rpc",
			strings.NewReader(`{}`),
		)
		request.Host = "gateway"
		request.Header.Set("X-Apace-UI", "1")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		request.Header.Set("X-Forwarded-Host", "nas.example")
		request.Header.Set("X-Forwarded-Proto", "https")
		request.Header.Set("X-Forwarded-Port", "5667")
		return request
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, newRequest("https://nas.example:5667"))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("matching gateway origin status = %d, want 400 from the shared RPC handler", response.Code)
	}

	for _, origin := range []string{"https://evil.example", "https://nas.example:9999", "null"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, newRequest(origin))
		if response.Code != http.StatusForbidden {
			t.Fatalf("origin %q status = %d, want 403", origin, response.Code)
		}
	}

	// fnOS currently reports X-Forwarded-Proto=http even for HTTPS visits. The
	// gateway host and port still identify the browser authority, so a stale
	// protocol value must not reject an otherwise same-host request.
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, newRequest("http://nas.example:5667"))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("origin with stale forwarded protocol status = %d, want 400", response.Code)
	}

	// The shared handler never trusts forwarded authority by itself: only the
	// fnOS adapter exposes the browser-visible Host to it.
	rawRequest := newRequest("https://nas.example:5667")
	rawRequest.URL.Path = "/ui-api/rpc"
	raw := httptest.NewRecorder()
	shared.ServeHTTP(raw, rawRequest)
	if raw.Code != http.StatusForbidden {
		t.Fatalf("shared handler status = %d, want 403 without the gateway adapter", raw.Code)
	}
}

func TestGatewaySameOriginRecoversPortDroppedByFnOSHost(t *testing.T) {
	shared := testWebHandler()
	handler := gatewayHandler(shared)
	newRequest := func(
		host string,
		origin string,
		sameOriginMetadata bool,
		uiHeader bool,
		forwardedHost string,
	) *http.Request {
		request := httptest.NewRequest(
			http.MethodPost,
			"http://gateway/app/apace/ui-api/rpc",
			strings.NewReader(`{}`),
		)
		request.Host = host
		if uiHeader {
			request.Header.Set("X-Apace-UI", "1")
		}
		request.Header.Set("Origin", origin)
		if sameOriginMetadata {
			request.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		if forwardedHost != "" {
			request.Header.Set("X-Forwarded-Host", forwardedHost)
		}
		return request
	}

	tests := []struct {
		name          string
		host          string
		origin        string
		sameOrigin    bool
		uiHeader      bool
		forwardedHost string
		wantStatus    int
	}{
		{
			name:       "custom port dropped from Host",
			host:       "nas.example",
			origin:     "http://nas.example:5666",
			sameOrigin: true,
			uiHeader:   true,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:          "custom port available through forwarded host",
			host:          "localhost",
			origin:        "https://nas.example:5667",
			uiHeader:      true,
			forwardedHost: "nas.example:5667",
			wantStatus:    http.StatusBadRequest,
		},
		{
			name:       "same origin after gateway rewrites Host",
			host:       "localhost",
			origin:     "https://fn.example:5667",
			sameOrigin: true,
			uiHeader:   true,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "different host is rejected",
			host:       "nas.example",
			origin:     "http://evil.example:5666",
			uiHeader:   true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "different explicit port is rejected",
			host:       "nas.example:9999",
			origin:     "http://nas.example:5666",
			uiHeader:   true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "missing port without browser evidence is rejected",
			host:       "nas.example",
			origin:     "http://nas.example:5666",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "missing port with RPC preflight evidence is recovered",
			host:       "nas.example",
			origin:     "http://nas.example:5666",
			uiHeader:   true,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, newRequest(
				test.host,
				test.origin,
				test.sameOrigin,
				test.uiHeader,
				test.forwardedHost,
			))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}
