package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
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
