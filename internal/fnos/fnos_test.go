//go:build fnos

package fnos

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func TestLoadPathsRejectsUnsafeRuntimePaths(t *testing.T) {
	valid := map[string]string{
		"TRIM_APPDEST": t.TempDir() + "/app",
		"TRIM_PKGETC":  t.TempDir() + "/etc",
		"TRIM_PKGVAR":  t.TempDir() + "/var",
		"TRIM_PKGTMP":  t.TempDir() + "/tmp",
		"TRIM_PKGHOME": t.TempDir() + "/home",
	}
	for name, value := range valid {
		t.Setenv(name, value)
	}
	for name, value := range map[string]string{
		"TRIM_PKGETC":  "/",
		"TRIM_PKGVAR":  "////",
		"TRIM_PKGTMP":  "/tmp/../shared",
		"TRIM_PKGHOME": "/home/./shared",
		"TRIM_APPDEST": "relative/app",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, err := LoadPaths(); err == nil {
				t.Fatalf("LoadPaths accepted %s=%q", name, value)
			}
		})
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

func TestParseProcessStatHandlesComplexCommandNames(t *testing.T) {
	fields := []string{"R"}
	for len(fields) < 19 {
		fields = append(fields, "0")
	}
	fields = append(fields, "987654")
	state, ticks, err := parseProcessStat([]byte("123 (apace worker) ) " + strings.Join(fields, " ")))
	if err != nil {
		t.Fatal(err)
	}
	if state != 'R' || ticks != 987654 {
		t.Fatalf("parseProcessStat = state %q, ticks %d", state, ticks)
	}
}

func TestDecodeProcessArgsAndServiceIdentity(t *testing.T) {
	t.Setenv("TRIM_UID", "")
	args := decodeProcessArgs([]byte("/old/path/apace-fnos-x86\x00serve\x00"))
	if len(args) != 2 || args[0] != "/old/path/apace-fnos-x86" || args[1] != "serve" {
		t.Fatalf("decodeProcessArgs = %#v", args)
	}
	identity := processIdentity{
		PID:        123,
		UID:        uint32(os.Geteuid()),
		State:      'R',
		StartTicks: 42,
		Args:       args,
	}
	if !isServiceIdentity(identity, "/new/path/apace-fnos-x86") {
		t.Fatal("upgraded service process was not recognized by its command line")
	}
	identity.State = 'Z'
	if isServiceIdentity(identity, "/new/path/apace-fnos-x86") {
		t.Fatal("zombie process was recognized as a running service")
	}
	identity.State = 'R'
	identity.UID++
	if isServiceIdentity(identity, "/new/path/apace-fnos-x86") {
		t.Fatal("process owned by another user was recognized as the service")
	}
}

func TestServiceIdentityUsesFnOSApplicationUser(t *testing.T) {
	t.Setenv("TRIM_UID", "12345")
	identity := processIdentity{
		PID:   123,
		UID:   12345,
		State: 'R',
		Args:  []string{"/old/path/apace-fnos-arm", "serve"},
	}
	if !isServiceIdentity(identity, "/new/path/apace-fnos-arm") {
		t.Fatal("application user process was not recognized while lifecycle ran as another user")
	}
	identity.UID = 54321
	if isServiceIdentity(identity, "/new/path/apace-fnos-arm") {
		t.Fatal("process owner did not match TRIM_UID")
	}
	t.Setenv("TRIM_UID", "not-a-number")
	identity.UID = 12345
	if isServiceIdentity(identity, "/new/path/apace-fnos-arm") {
		t.Fatal("malformed TRIM_UID matched an arbitrary process owner")
	}
	t.Setenv("TRIM_UID", "0")
	identity.UID = 0
	if isServiceIdentity(identity, "/new/path/apace-fnos-arm") {
		t.Fatal("root-owned process was recognized as the fnOS service")
	}
}

func TestSelectCoreDirectoryUsesExecutableFallback(t *testing.T) {
	paths := Paths{PkgVar: t.TempDir(), AppDest: t.TempDir()}
	preferred := filepath.Join(t.TempDir(), "preferred")
	if got := selectCoreDirectory(paths, preferred); got != preferred {
		t.Fatalf("selectCoreDirectory = %q, want executable preferred directory %q", got, preferred)
	}
	entries, err := os.ReadDir(preferred)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("core directory probe was not cleaned up: %v", entries)
	}

	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := filepath.Join(paths.PkgVar, "cores")
	if got := selectCoreDirectory(paths, blocked); got != fallback {
		t.Fatalf("selectCoreDirectory fallback = %q, want %q", got, fallback)
	}
}

func TestRemoveSocketIfUnchangedProtectsReplacementListener(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "apace-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	path := filepath.Join(directory, "app.sock")
	first, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	firstUnix := first.(*net.UnixListener)
	firstUnix.SetUnlinkOnClose(false)
	firstInfo := socketFileInfo(path)
	if firstInfo == nil {
		t.Fatal("first socket was not found")
	}
	defer firstInfo.Close()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	second, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	secondUnix := second.(*net.UnixListener)
	secondUnix.SetUnlinkOnClose(false)
	defer second.Close()
	if err := removeSocketIfUnchanged(path, firstInfo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("replacement socket was removed: %v", err)
	}
	secondInfo := socketFileInfo(path)
	if secondInfo == nil {
		t.Fatal("replacement socket was not found")
	}
	defer secondInfo.Close()
	if err := removeSocketIfUnchanged(path, secondInfo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("owned socket still exists: %v", err)
	}
}

func TestListenGatewayRefusesHealthySocket(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "apace-gw-live-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socketPath := filepath.Join(directory, "app.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})}
	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
		<-served
	})

	if replacement, err := listenGateway(socketPath); err == nil {
		_ = replacement.Close()
		t.Fatal("listenGateway replaced a healthy gateway socket")
	} else if !strings.Contains(err.Error(), "already served") {
		t.Fatalf("listenGateway error = %v, want active-listener refusal", err)
	}
}

func TestListenGatewayReplacesStaleSocket(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "apace-gw-stale-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socketPath := filepath.Join(directory, "app.sock")
	stale, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := stale.Close(); err != nil {
		t.Fatal(err)
	}

	replacement, err := listenGateway(socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	info, err := os.Lstat(socketPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("%s mode = %s, want socket", socketPath, info.Mode())
	}
}

func TestUpgradeScriptsStopTheInstalledService(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	repository := filepath.Clean("../../")
	for _, name := range []string{"upgrade_init", "upgrade_callback"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			appDest := filepath.Join(root, "app")
			callLog := filepath.Join(root, "calls")
			if err := os.MkdirAll(appDest, 0o755); err != nil {
				t.Fatal(err)
			}
			fakeBinary := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_CALL_LOG}\"\n"
			if err := os.WriteFile(filepath.Join(appDest, "apace-fnos-x86"), []byte(fakeBinary), 0o755); err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(repository, "packaging", "fnos", "template", "cmd", name)
			command := exec.Command("bash", script)
			command.Env = append(os.Environ(),
				"TRIM_APPDEST="+appDest,
				"TRIM_PKGETC="+filepath.Join(root, "etc"),
				"TRIM_PKGVAR="+filepath.Join(root, "var"),
				"TRIM_PKGTMP="+filepath.Join(root, "tmp"),
				"TRIM_PKGHOME="+filepath.Join(root, "home"),
				"TRIM_SYS_ARCH=x86_64",
				"TEST_CALL_LOG="+callLog,
			)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("%s failed: %v\n%s", name, err, output)
			}
			calls, err := os.ReadFile(callLog)
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(calls)) != "lifecycle stop" {
				t.Fatalf("%s calls = %q, want lifecycle stop", name, calls)
			}
		})
	}
}

func TestMainAcceptsFnOSArmArchitectureName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	if err := os.MkdirAll(appDest, 0o755); err != nil {
		t.Fatal(err)
	}
	callLog := filepath.Join(root, "calls")
	armBinary := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_CALL_LOG}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "apace-fnos-arm"), []byte(armBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"main",
	)
	command := exec.Command("bash", script, "status")
	command.Env = append(
		os.Environ(),
		"TRIM_APPDEST="+appDest,
		"TRIM_SYS_ARCH=arm",
		"TEST_CALL_LOG="+callLog,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("main failed for fnOS arm architecture: %v\n%s", err, output)
	}
	calls, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "lifecycle status" {
		t.Fatalf("arm lifecycle calls = %q", calls)
	}
}

func TestUpgradeInitUsesNewPackageLifecycleBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	packageRoot := filepath.Join(root, "package")
	if err := os.MkdirAll(filepath.Join(packageRoot, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(packageRoot, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	scriptSource := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"upgrade_init",
	)
	scriptData, err := os.ReadFile(scriptSource)
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(packageRoot, "cmd", "upgrade_init")
	if err := os.WriteFile(script, scriptData, 0o755); err != nil {
		t.Fatal(err)
	}

	packageCalls := filepath.Join(root, "package-calls")
	packageBinary := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_PACKAGE_CALLS}\"\n"
	if err := os.WriteFile(
		filepath.Join(packageRoot, "app", "apace-fnos-x86"),
		[]byte(packageBinary),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	installedApp := filepath.Join(root, "installed")
	if err := os.MkdirAll(installedApp, 0o755); err != nil {
		t.Fatal(err)
	}
	installedCalls := filepath.Join(root, "installed-calls")
	installedBinary := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_INSTALLED_CALLS}\"\n"
	if err := os.WriteFile(
		filepath.Join(installedApp, "apace-fnos-x86"),
		[]byte(installedBinary),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	tools := filepath.Join(root, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(tools, "id"),
		[]byte("#!/usr/bin/env bash\nprintf '1000\\n'\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_PACKAGE_CALLS", packageCalls)
	t.Setenv("TEST_INSTALLED_CALLS", installedCalls)
	for key, value := range map[string]string{
		"TRIM_APPDEST":  installedApp,
		"TRIM_PKGETC":   filepath.Join(root, "etc"),
		"TRIM_PKGVAR":   filepath.Join(root, "var"),
		"TRIM_PKGTMP":   filepath.Join(root, "tmp"),
		"TRIM_PKGHOME":  filepath.Join(root, "home"),
		"TRIM_SYS_ARCH": "x86_64",
	} {
		t.Setenv(key, value)
	}

	output, err := exec.Command("bash", script).CombinedOutput()
	if err != nil {
		t.Fatalf("upgrade_init failed: %v\n%s", err, output)
	}
	calls, err := os.ReadFile(packageCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "lifecycle stop" {
		t.Fatalf("upgrade_init package calls = %q, want package lifecycle stop", calls)
	}
	if _, err := os.Stat(installedCalls); !os.IsNotExist(err) {
		t.Fatalf("upgrade_init used the installed lifecycle instead of the new package: %v", err)
	}

	legacyUninstall := filepath.Join(root, "legacy-uninstall-init")
	legacyScript := "#!/usr/bin/env bash\nset -euo pipefail\n" +
		"\"${TRIM_APPDEST}/cmd/main\" stop\n"
	if err := os.WriteFile(legacyUninstall, []byte(legacyScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("bash", legacyUninstall).CombinedOutput(); err != nil {
		t.Fatalf("legacy uninstall_init failed after upgrade_init: %v\n%s", err, output)
	}
	calls, err = os.ReadFile(packageCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "lifecycle stop\nlifecycle stop" {
		t.Fatalf("legacy uninstall bridge calls = %q, want two lifecycle stops", calls)
	}
	bridge, err := os.ReadFile(filepath.Join(installedApp, "cmd", "main"))
	if err != nil {
		t.Fatalf("upgrade_init did not install the legacy uninstall bridge: %v", err)
	}
	if !strings.Contains(string(bridge), "# apace-fnos legacy-upgrade-bridge") {
		t.Fatalf("legacy uninstall bridge = %q", bridge)
	}

	if err := os.WriteFile(
		filepath.Join(installedApp, "cmd", "main"),
		[]byte("#!/usr/bin/env bash\n# apace-fnos legacy-upgrade-bridge\nexit 1\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("repeated upgrade_init failed: %v\n%s", err, output)
	}
	if output, err := exec.Command("bash", legacyUninstall).CombinedOutput(); err != nil {
		t.Fatalf("legacy uninstall_init failed after bridge refresh: %v\n%s", err, output)
	}
	calls, err = os.ReadFile(packageCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) !=
		strings.Repeat("lifecycle stop\n", 3)+"lifecycle stop" {
		t.Fatalf("bridge refresh calls = %q, want four lifecycle stops", calls)
	}
	if err := os.Remove(filepath.Join(packageRoot, "app", "apace-fnos-x86")); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("bash", legacyUninstall).CombinedOutput(); err != nil {
		t.Fatalf("legacy uninstall bridge fallback failed: %v\n%s", err, output)
	}
	installedCallsData, err := os.ReadFile(installedCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(installedCallsData)) != "lifecycle stop" {
		t.Fatalf("installed lifecycle fallback calls = %q", installedCallsData)
	}
}

func TestUpgradeInitFallsBackToLegacyWhenInstalledBinaryCannotExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	installedDir := filepath.Join(appDest, "app")
	if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(installedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(installedDir, "apace-fnos-x86"),
		[]byte("#!/usr/bin/env bash\nexit 126\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	callLog := filepath.Join(root, "legacy-calls")
	if err := os.WriteFile(
		filepath.Join(appDest, "cmd", "main"),
		[]byte("#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_LEGACY_CALLS}\"\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(root, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(tools, "id"),
		[]byte("#!/usr/bin/env bash\nprintf '1000\\n'\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_LEGACY_CALLS", callLog)
	for key, value := range map[string]string{
		"TRIM_APPDEST":  appDest,
		"TRIM_PKGETC":   filepath.Join(root, "etc"),
		"TRIM_PKGVAR":   filepath.Join(root, "var"),
		"TRIM_PKGTMP":   filepath.Join(root, "tmp"),
		"TRIM_PKGHOME":  filepath.Join(root, "home"),
		"TRIM_SYS_ARCH": "x86_64",
	} {
		t.Setenv(key, value)
	}
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"upgrade_init",
	)
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("upgrade_init failed to fall back to the legacy entrypoint: %v\n%s", err, output)
	}
	calls, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "stop" {
		t.Fatalf("legacy lifecycle calls = %q, want stop", calls)
	}
}

func TestUninstallInitPrefersLifecycleBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	binaryCalls := filepath.Join(root, "binary-calls")
	binary := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_BINARY_CALLS}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "apace-fnos-x86"), []byte(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	mainCalls := filepath.Join(root, "main-calls")
	main := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_MAIN_CALLS}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "cmd", "main"), []byte(main), 0o755); err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(root, "var")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_BINARY_CALLS", binaryCalls)
	t.Setenv("TEST_MAIN_CALLS", mainCalls)
	t.Setenv("TRIM_APPDEST", appDest)
	t.Setenv("TRIM_PKGVAR", runtimeDir)
	t.Setenv("TRIM_SYS_ARCH", "x86_64")
	t.Setenv("wizard_keep_data", "keep")

	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"uninstall_init",
	)
	output, err := exec.Command("bash", script).CombinedOutput()
	if err != nil {
		t.Fatalf("uninstall_init failed: %v\n%s", err, output)
	}
	calls, err := os.ReadFile(binaryCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "lifecycle stop" {
		t.Fatalf("uninstall_init binary calls = %q, want lifecycle stop", calls)
	}
	if _, err := os.Stat(mainCalls); !os.IsNotExist(err) {
		t.Fatalf("uninstall_init unnecessarily invoked cmd/main: %v", err)
	}
}

func TestUninstallInitUsesUpgradeBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	runtimeDir := filepath.Join(root, "var")
	if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	binaryCalls := filepath.Join(root, "binary-calls")
	binary := "#!/usr/bin/env bash\nprintf 'binary\\n' >> \"${TEST_BINARY_CALLS}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "apace-fnos-x86"), []byte(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	bridgeCalls := filepath.Join(root, "bridge-calls")
	bridge := "#!/usr/bin/env bash\n# apace-fnos legacy-upgrade-bridge\nprintf 'bridge\\n' >> \"${TEST_BRIDGE_CALLS}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "cmd", "main"), []byte(bridge), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_BINARY_CALLS", binaryCalls)
	t.Setenv("TEST_BRIDGE_CALLS", bridgeCalls)
	t.Setenv("TRIM_APPDEST", appDest)
	t.Setenv("TRIM_PKGVAR", runtimeDir)
	t.Setenv("TRIM_SYS_ARCH", "x86_64")
	t.Setenv("TRIM_APP_STATUS", "UPGRADE")
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"uninstall_init",
	)
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("uninstall_init failed: %v\n%s", err, output)
	}
	calls, err := os.ReadFile(bridgeCalls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(calls)) != "bridge" {
		t.Fatalf("upgrade bridge calls = %q", calls)
	}
	if _, err := os.Stat(binaryCalls); !os.IsNotExist(err) {
		t.Fatalf("uninstall_init bypassed the upgrade bridge: %v", err)
	}
	choice, err := os.ReadFile(filepath.Join(runtimeDir, "uninstall-choice"))
	if err != nil {
		t.Fatal(err)
	}
	if string(choice) != "keep\n" {
		t.Fatalf("upgrade uninstall choice = %q, want keep", choice)
	}
}

func TestUninstallInitRequiresEntrypointDuringUpgrade(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	for _, test := range []struct {
		name      string
		appStatus string
	}{
		{name: "upgrade", appStatus: "UPGRADE"},
		{name: "uninstall", appStatus: "UNINSTALL"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			appDest := filepath.Join(root, "app")
			runtimeDir := filepath.Join(root, "var")
			if err := os.MkdirAll(appDest, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TRIM_APPDEST", appDest)
			t.Setenv("TRIM_PKGVAR", runtimeDir)
			t.Setenv("TRIM_APP_STATUS", test.appStatus)
			t.Setenv("wizard_keep_data", "delete")
			script := filepath.Join(
				filepath.Clean("../../"),
				"packaging",
				"fnos",
				"template",
				"cmd",
				"uninstall_init",
			)
			output, err := exec.Command("bash", script).CombinedOutput()
			if err == nil {
				t.Fatalf("uninstall_init succeeded without an entrypoint during %s", test.appStatus)
			}
			if !strings.Contains(string(output), "lifecycle entrypoint is unavailable") {
				t.Fatalf("uninstall_init output = %q", output)
			}
			if _, err := os.Stat(filepath.Join(runtimeDir, "uninstall-choice")); !os.IsNotExist(err) {
				t.Fatalf("uninstall_init wrote a data policy without stopping the service: %v", err)
			}
		})
	}
}

func TestUpgradeCallbackRemovesTemporaryLifecycleBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(appDest, "apace-fnos-x86"),
		[]byte("#!/usr/bin/env bash\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	bridge := filepath.Join(appDest, "cmd", "main")
	if err := os.WriteFile(
		bridge,
		[]byte("#!/usr/bin/env bash\n# apace-fnos legacy-upgrade-bridge\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRIM_APPDEST", appDest)
	t.Setenv("TRIM_PKGETC", filepath.Join(root, "etc"))
	t.Setenv("TRIM_PKGVAR", filepath.Join(root, "var"))
	t.Setenv("TRIM_PKGTMP", filepath.Join(root, "tmp"))
	t.Setenv("TRIM_PKGHOME", filepath.Join(root, "home"))
	t.Setenv("TRIM_SYS_ARCH", "x86_64")
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"upgrade_callback",
	)
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("upgrade_callback failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(appDest, "cmd")); !os.IsNotExist(err) {
		t.Fatalf("temporary lifecycle bridge was not removed: %v", err)
	}
}

func TestLifecycleOwnershipRepairCoversExistingData(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	repository := filepath.Clean("../../")
	for _, name := range []string{"install_callback", "upgrade_init", "upgrade_callback"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			appDest := filepath.Join(root, "app")
			if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
				t.Fatal(err)
			}
			fakeMain := "#!/usr/bin/env bash\nexit 0\n"
			if err := os.WriteFile(filepath.Join(appDest, "cmd", "main"), []byte(fakeMain), 0o755); err != nil {
				t.Fatal(err)
			}

			tools := filepath.Join(root, "tools")
			if err := os.MkdirAll(tools, 0o755); err != nil {
				t.Fatal(err)
			}
			chownLog := filepath.Join(root, "chown.log")
			writeTool := func(name, contents string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(tools, name), []byte(contents), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeTool("id", "#!/usr/bin/env bash\nprintf '0\\n'\n")
			writeTool("chown", "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"${TEST_CHOWN_LOG}\"\n")

			t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("TEST_CHOWN_LOG", chownLog)
			paths := map[string]string{
				"TRIM_APPDEST": appDest,
				"TRIM_PKGETC":  filepath.Join(root, "etc"),
				"TRIM_PKGVAR":  filepath.Join(root, "var"),
				"TRIM_PKGTMP":  filepath.Join(root, "tmp"),
				"TRIM_PKGHOME": filepath.Join(root, "home"),
				"TRIM_UID":     "12345",
				"TRIM_GID":     "23456",
			}
			for key, value := range paths {
				t.Setenv(key, value)
			}

			script := filepath.Join(repository, "packaging", "fnos", "template", "cmd", name)
			if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
				t.Fatalf("%s failed: %v\n%s", name, err, output)
			}
			calls, err := os.ReadFile(chownLog)
			if err != nil {
				t.Fatal(err)
			}
			line := strings.TrimSpace(string(calls))
			if !strings.HasPrefix(line, "-R -- 12345:23456 ") {
				t.Fatalf("%s chown calls = %q, want recursive application-user ownership", name, line)
			}
			for _, key := range []string{"TRIM_PKGETC", "TRIM_PKGVAR", "TRIM_PKGTMP", "TRIM_PKGHOME"} {
				if !strings.Contains(line, paths[key]) {
					t.Fatalf("%s chown calls = %q, missing %s=%s", name, line, key, paths[key])
				}
			}
		})
	}
}

func TestStopIgnoresStaleSocketCleanupFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle requires Unix sockets")
	}
	if os.Geteuid() == 0 {
		t.Skip("permission failure test requires a non-root test user")
	}
	root, err := os.MkdirTemp("/tmp", "apace-stop-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	appDest := filepath.Join(root, "app")
	pkgVar := filepath.Join(root, "var")
	if err := os.MkdirAll(appDest, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pkgVar, 0o700); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join(appDest, "app.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(appDest, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(appDest, 0o700) })

	if err := Stop(Paths{AppDest: appDest, PkgVar: pkgVar}); err != nil {
		t.Fatalf("Stop() returned an error after the service stopped: %v", err)
	}
}

func TestLifecycleLockRejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle requires Unix permissions")
	}
	runtimeDir := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("do not touch"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(runtimeDir, ".lifecycle.lock")); err != nil {
		t.Fatal(err)
	}

	unlock, err := lockLifecycle(Paths{PkgVar: runtimeDir})
	if err == nil {
		unlock()
		t.Fatal("lockLifecycle accepted a symlink")
	}
	data, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != "do not touch" {
		t.Fatalf("symlink target changed to %q", data)
	}
}

func TestInstallCallbackRejectsRootOwnership(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	tools := filepath.Join(root, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tools, "id"), []byte("#!/usr/bin/env bash\nprintf '0\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(filepath.Clean("../../"), "packaging", "fnos", "template", "cmd", "install_callback")
	for _, test := range []struct {
		name  string
		uid   string
		gid   string
		user  string
		group string
	}{
		{name: "canonical root", uid: "0", gid: "0"},
		{name: "zero padded root", uid: "0000", gid: "0"},
		{name: "signed root", uid: "+0", gid: "0"},
		{name: "root account", user: "root", group: "apace_group"},
		{name: "numeric root account", user: "0", group: "apace_group"},
		{name: "signed root account", user: "+0", group: "apace_group"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
			for key, value := range map[string]string{
				"TRIM_PKGETC":    filepath.Join(root, "etc"),
				"TRIM_PKGVAR":    filepath.Join(root, "var"),
				"TRIM_PKGTMP":    filepath.Join(root, "tmp"),
				"TRIM_PKGHOME":   filepath.Join(root, "home"),
				"TRIM_UID":       test.uid,
				"TRIM_GID":       test.gid,
				"TRIM_USERNAME":  test.user,
				"TRIM_GROUPNAME": test.group,
			} {
				t.Setenv(key, value)
			}
			output, err := exec.Command("bash", script).CombinedOutput()
			if err == nil {
				t.Fatalf("install_callback accepted root ownership: %s", output)
			}
			if !strings.Contains(string(output), "refuses to assign runtime files to root") {
				t.Fatalf("install_callback output = %q", output)
			}
		})
	}
}

func TestLifecycleCallbacksRejectUnsafeRuntimePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	repository := filepath.Clean("../../")
	for _, scriptName := range []string{"install_callback", "upgrade_init", "upgrade_callback"} {
		for _, test := range []struct {
			name  string
			value string
		}{
			{name: "root", value: "/"},
			{name: "repeated slash root", value: "////"},
			{name: "parent traversal", value: "/tmp/../etc"},
			{name: "current traversal", value: "/tmp/./shared"},
		} {
			t.Run(scriptName+"/"+test.name, func(t *testing.T) {
				root := t.TempDir()
				tools := filepath.Join(root, "tools")
				if err := os.MkdirAll(tools, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(tools, "id"),
					[]byte("#!/usr/bin/env bash\nprintf '0\\n'\n"),
					0o755,
				); err != nil {
					t.Fatal(err)
				}
				chownLog := filepath.Join(root, "chown.log")
				if err := os.WriteFile(
					filepath.Join(tools, "chown"),
					[]byte("#!/usr/bin/env bash\nprintf 'called\\n' >> \"${TEST_CHOWN_LOG}\"\n"),
					0o755,
				); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
				t.Setenv("TEST_CHOWN_LOG", chownLog)
				for key, value := range map[string]string{
					"TRIM_APPDEST":      filepath.Join(root, "app"),
					"TRIM_PKGETC":       filepath.Join(root, "etc"),
					"TRIM_PKGVAR":       filepath.Join(root, "var"),
					"TRIM_PKGTMP":       filepath.Join(root, "tmp"),
					"TRIM_PKGHOME":      filepath.Join(root, "home"),
					"TRIM_UID":          "12345",
					"TRIM_GID":          "23456",
					"TRIM_TEMP_LOGFILE": filepath.Join(root, "callback.log"),
				} {
					t.Setenv(key, value)
				}
				t.Setenv("TRIM_PKGVAR", test.value)
				script := filepath.Join(repository, "packaging", "fnos", "template", "cmd", scriptName)
				output, err := exec.Command("bash", script).CombinedOutput()
				if err == nil {
					t.Fatalf("%s accepted unsafe runtime path %q: %s", scriptName, test.value, output)
				}
				if _, statErr := os.Stat(chownLog); !os.IsNotExist(statErr) {
					t.Fatal("callback invoked chown before rejecting unsafe runtime path")
				}
			})
		}
	}
}

func TestUninstallInitRejectsUnsafeRuntimePathBeforeStoppingService(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	appDest := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(appDest, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	called := filepath.Join(root, "main-called")
	fakeMain := "#!/usr/bin/env bash\nprintf 'called\\n' > \"${TEST_MAIN_CALLED}\"\n"
	if err := os.WriteFile(filepath.Join(appDest, "cmd", "main"), []byte(fakeMain), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRIM_APPDEST", appDest)
	t.Setenv("TRIM_PKGVAR", "/tmp/..")
	t.Setenv("TEST_MAIN_CALLED", called)
	t.Setenv("TRIM_TEMP_LOGFILE", filepath.Join(root, "callback.log"))
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"uninstall_init",
	)
	output, err := exec.Command("bash", script).CombinedOutput()
	if err == nil {
		t.Fatalf("uninstall_init accepted an unsafe runtime path: %s", output)
	}
	if _, statErr := os.Stat(called); !os.IsNotExist(statErr) {
		t.Fatal("uninstall_init invoked the lifecycle entrypoint before validating its runtime path")
	}
}

func TestLifecycleScriptsRejectUnsafeApplicationDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	repository := filepath.Clean("../../")
	for _, scriptName := range []string{"main", "upgrade_init", "upgrade_callback", "uninstall_init"} {
		for _, test := range []struct {
			name  string
			value string
		}{
			{name: "relative", value: "app"},
			{name: "root", value: "/"},
			{name: "traversal", value: "/tmp/../app"},
		} {
			t.Run(scriptName+"/"+test.name, func(t *testing.T) {
				root := t.TempDir()
				tools := filepath.Join(root, "tools")
				if err := os.MkdirAll(tools, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(tools, "id"),
					[]byte("#!/usr/bin/env bash\nprintf '1000\\n'\n"),
					0o755,
				); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
				for key, value := range map[string]string{
					"TRIM_APPDEST":      test.value,
					"TRIM_PKGETC":       filepath.Join(root, "etc"),
					"TRIM_PKGVAR":       filepath.Join(root, "var"),
					"TRIM_PKGTMP":       filepath.Join(root, "tmp"),
					"TRIM_PKGHOME":      filepath.Join(root, "home"),
					"TRIM_TEMP_LOGFILE": filepath.Join(root, "callback.log"),
				} {
					t.Setenv(key, value)
				}
				script := filepath.Join(repository, "packaging", "fnos", "template", "cmd", scriptName)
				output, err := exec.Command("bash", script).CombinedOutput()
				if err == nil {
					t.Fatalf("%s accepted unsafe application directory %q: %s", scriptName, test.value, output)
				}
				for _, name := range []string{"etc", "var", "tmp", "home"} {
					if _, statErr := os.Stat(filepath.Join(root, name)); !os.IsNotExist(statErr) {
						t.Fatalf("%s modified %s before rejecting the application directory", scriptName, name)
					}
				}
			})
		}
	}
}

func TestUninstallCallbackPreservesDataForTraversalPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	runtimeDir := filepath.Join(root, "var")
	for _, directory := range []string{home, runtimeDir, filepath.Join(root, "data")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "data", "sentinel"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "uninstall-choice"), []byte("delete\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "callback.log")
	t.Setenv("TRIM_PKGHOME", home+"/..")
	t.Setenv("TRIM_PKGVAR", runtimeDir)
	t.Setenv("TRIM_TEMP_LOGFILE", logPath)
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"uninstall_callback",
	)
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("uninstall_callback failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "sentinel")); err != nil {
		t.Fatalf("unsafe traversal path deleted preserved data: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runtimeDir, "uninstall-choice")); err != nil {
		t.Fatalf("callback changed runtime files after rejecting unsafe path: %v", err)
	}
	message, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(message), "Refusing to clean an unsafe data directory") {
		t.Fatalf("callback log = %q", message)
	}
}

func TestUninstallCallbackPreservesDataDuringUpgrade(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fnOS lifecycle scripts require bash")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	runtimeDir := filepath.Join(root, "var")
	if err := os.MkdirAll(filepath.Join(home, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(home, "data", "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(runtimeDir, "uninstall-choice"),
		[]byte("delete\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRIM_APP_STATUS", "UPGRADE")
	t.Setenv("TRIM_PKGHOME", home)
	t.Setenv("TRIM_PKGVAR", runtimeDir)
	t.Setenv("TRIM_TEMP_LOGFILE", filepath.Join(root, "callback.log"))
	script := filepath.Join(
		filepath.Clean("../../"),
		"packaging",
		"fnos",
		"template",
		"cmd",
		"uninstall_callback",
	)
	if output, err := exec.Command("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("uninstall_callback failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("upgrade cleanup deleted application data: %v", err)
	}
}
