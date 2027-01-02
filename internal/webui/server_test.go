package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	if !isSameOrigin(request) {
		t.Fatal("same-origin request was rejected")
	}
	request.Header.Set("Origin", "https://example.com")
	if isSameOrigin(request) {
		t.Fatal("cross-origin request was accepted")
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

func TestListenConflictsWithWeb(t *testing.T) {
	tests := []struct {
		name      string
		web       string
		candidate string
		conflict  bool
	}{
		{"same loopback address", "127.0.0.1:8080", "127.0.0.1:8080", true},
		{"equivalent numeric port", "127.0.0.1:8080", "127.0.0.1:08080", true},
		{"equivalent service port", "127.0.0.1:http", "127.0.0.1:80", true},
		{"web wildcard ipv4", "0.0.0.0:8080", "127.0.0.1:8080", true},
		{"web wildcard ipv6", "[::]:8080", "127.0.0.1:8080", true},
		{"web localhost", "localhost:8080", "127.0.0.1:8080", true},
		{"candidate ipv6 loopback", "127.0.0.1:8080", "[::1]:8080", true},
		{"different port", "127.0.0.1:8080", "127.0.0.1:17890", false},
		{"no web listener", "", "127.0.0.1:8080", false},
		{"stop listening", "127.0.0.1:8080", "", false},
		{"non-loopback web host", "192.168.1.10:8080", "127.0.0.1:8080", false},
		{"non-loopback candidate", "127.0.0.1:8080", "192.168.1.10:8080", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := listenConflictsWithWeb(test.web, test.candidate); got != test.conflict {
				t.Fatalf("listenConflictsWithWeb(%q, %q) = %v, want %v", test.web, test.candidate, got, test.conflict)
			}
		})
	}
}

func TestHandleRPCRejectsWebConsolePort(t *testing.T) {
	server := New(Options{Listen: "0.0.0.0:8080"})
	body := `{"method":"UpdateLocalInterfaceSettings","args":["127.0.0.1:8080"]}`
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/ui-api/rpc", strings.NewReader(body))
	request.Host = "127.0.0.1:8080"
	request.Header.Set("X-Apace-UI", "1")
	recorder := httptest.NewRecorder()

	server.handleRPC(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnprocessableEntity)
	}
	var payload errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Error.Code != "WEB_PORT_CONFLICT" {
		t.Fatalf("error code = %q, want WEB_PORT_CONFLICT", payload.Error.Code)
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
