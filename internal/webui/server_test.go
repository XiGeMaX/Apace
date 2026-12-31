package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type rpcFixture struct{}

func (*rpcFixture) Echo(name string, count int) (map[string]any, error) {
	return map[string]any{"name": name, "count": count}, nil
}

func (*rpcFixture) Fail() error {
	return errors.New("fixture failure")
}

func TestCallMethodDecodesArguments(t *testing.T) {
	result, err := callMethod(
		&rpcFixture{},
		"Echo",
		[]json.RawMessage{json.RawMessage(`"apace"`), json.RawMessage(`3`)},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := result.(map[string]any)
	if value["name"] != "apace" || value["count"] != 3 {
		t.Fatalf("result = %#v", value)
	}
}

func TestCallMethodRejectsUnknownAndFailedMethods(t *testing.T) {
	if _, err := callMethod(&rpcFixture{}, "Missing", nil); !errors.Is(err, errUnknownMethod) {
		t.Fatalf("unknown method error = %v", err)
	}
	if _, err := callMethod(&rpcFixture{}, "Fail", nil); err == nil || err.Error() != "fixture failure" {
		t.Fatalf("failed method error = %v", err)
	}
}

func TestSameOriginValidation(t *testing.T) {
	request := httptest.NewRequest("POST", "http://127.0.0.1:8080/ui-api/rpc", nil)
	request.Host = "127.0.0.1:8080"
	request.Header.Set("Origin", "http://127.0.0.1:8080")
	server := New(Options{})
	if !server.isSameOrigin(request) {
		t.Fatal("same-origin request was rejected")
	}
	request.Header.Set("Origin", "https://example.com")
	if server.isSameOrigin(request) {
		t.Fatal("cross-origin request was accepted")
	}
}

func TestGatewayMountRouting(t *testing.T) {
	assets := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>apace</html>")},
	}
	server := New(Options{
		Version:  "test",
		Assets:   assets,
		BasePath: "/app/apace",
		Gateway:  true,
	})
	handler := server.Handler()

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
}

func TestDefaultProfileKeepsStrictFraming(t *testing.T) {
	assets := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>apace</html>")},
	}
	server := New(Options{Version: "test", Assets: assets})
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if response.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q", response.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("CSP = %q", response.Header().Get("Content-Security-Policy"))
	}
}

func TestGatewaySameOriginUsesForwardedAuthority(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://gateway/app/apace/ui-api/rpc", nil)
	request.Host = "gateway"
	request.Header.Set("Origin", "https://nas.example:5667")
	request.Header.Set("X-Forwarded-Host", "nas.example")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Port", "5667")

	gateway := New(Options{Gateway: true})
	if !gateway.isSameOrigin(request) {
		t.Fatal("gateway forwarded authority was rejected")
	}
	defaultProfile := New(Options{})
	if defaultProfile.isSameOrigin(request) {
		t.Fatal("default profile trusted forwarded authority")
	}

	request.Header.Set("Origin", "https://evil.example")
	if gateway.isSameOrigin(request) {
		t.Fatal("cross-origin request with forwarded authority was accepted")
	}
	request.Header.Set("Origin", "null")
	if gateway.isSameOrigin(request) {
		t.Fatal("opaque origin was accepted")
	}
}

func TestUIErrorMapping(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{"not found", fmt.Errorf("lookup: %w", domain.ErrNotFound), http.StatusNotFound, "NOT_FOUND", "resource not found"},
		{"version conflict", fmt.Errorf("update: %w", domain.ErrVersionConflict), http.StatusConflict, "VERSION_CONFLICT", "resource version does not match"},
		{"host key mismatch", domain.ErrHostKeyMismatch, http.StatusConflict, "HOST_KEY_MISMATCH", "SSH host key changed"},
		{"invalid input", fmt.Errorf("field: %w", domain.ErrInvalidInput), http.StatusUnprocessableEntity, "VALIDATION_ERROR", "invalid input"},
		{"permission denied", domain.ErrPermissionDenied, http.StatusForbidden, "PERMISSION_DENIED", "permission denied"},
		{"unknown", errors.New("raw backend secret"), http.StatusInternalServerError, "UI_METHOD_FAILED", "operation failed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, code, message := uiError(test.err)
			if status != test.status || code != test.code || message != test.message {
				t.Fatalf(
					"uiError() = (%d, %q, %q), want (%d, %q, %q)",
					status,
					code,
					message,
					test.status,
					test.code,
					test.message,
				)
			}
		})
	}
}

func TestUIMethodAllowlist(t *testing.T) {
	if !allowedUIMethod("Snapshot") {
		t.Fatal("Snapshot should be available to the browser UI")
	}
	if !allowedUIMethod("UpdateLocalInterfaceSettings") {
		t.Fatal("UpdateLocalInterfaceSettings should be available to the browser UI")
	}
	if !allowedUIMethod("RemoveTunnelProvider") {
		t.Fatal("RemoveTunnelProvider should be available to the browser UI")
	}
	if !allowedUIMethod("RefreshTunnelProviderLink") {
		t.Fatal("RefreshTunnelProviderLink should be available to the browser UI")
	}
	if !allowedUIMethod("ListStaticSites") {
		t.Fatal("ListStaticSites should be available to the browser UI")
	}
	for _, name := range []string{"Shutdown", "SetURLHandler", "ApplyLocalInterfaces"} {
		if allowedUIMethod(name) {
			t.Fatalf("%s should not be exposed to the browser UI", name)
		}
	}
}

func TestEventHubPublishesAndClosesSubscribers(t *testing.T) {
	hub := NewEventHub()
	events, unsubscribe := hub.Subscribe()
	defer unsubscribe()

	hub.Publish("tunnel:state", map[string]string{"state": "ONLINE"})
	select {
	case event := <-events:
		if event.Name != "tunnel:state" || string(event.Data) != `{"state":"ONLINE"}` {
			t.Fatalf("event = %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("event was not published")
	}

	hub.Close()
	if _, open := <-events; open {
		t.Fatal("subscriber channel remained open")
	}
}
