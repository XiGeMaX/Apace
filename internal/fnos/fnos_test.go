//go:build fnos

package fnos

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
