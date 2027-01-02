package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

func TestParseAssetDigest(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)
	tests := []struct {
		name    string
		html    string
		asset   string
		want    string
		wantErr string
	}{
		{
			name:  "matching asset",
			html:  fmt.Sprintf(`<clipboard-copy aria-label="Copy to clipboard digest for cloudflared-darwin-arm64.tgz" value="sha256:%s"></clipboard-copy>`, digest),
			asset: "cloudflared-darwin-arm64.tgz",
			want:  digest,
		},
		{
			name:  "localized label",
			html:  fmt.Sprintf("<clipboard-copy aria-label=\"\u590d\u5236 cloudflared-darwin-arm64.tgz \u7684\u6458\u8981\" value=\"sha256:%s\"></clipboard-copy>", digest),
			asset: "cloudflared-darwin-arm64.tgz",
			want:  digest,
		},
		{
			name:    "missing asset",
			html:    fmt.Sprintf(`<clipboard-copy aria-label="Copy to clipboard digest for another-asset" value="sha256:%s"></clipboard-copy>`, digest),
			asset:   "cloudflared-darwin-arm64.tgz",
			wantErr: "does not expose a SHA-256 digest",
		},
		{
			name:    "invalid digest",
			html:    `<clipboard-copy aria-label="Copy to clipboard digest for cloudflared-darwin-arm64.tgz" value="sha256:not-a-digest"></clipboard-copy>`,
			asset:   "cloudflared-darwin-arm64.tgz",
			wantErr: "invalid SHA-256 digest",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseAssetDigest(strings.NewReader(tt.html), tt.asset)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseAssetDigest() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAssetDigest() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("parseAssetDigest() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReleaseVersionFromURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rawURL  string
		asset   string
		want    string
		wantErr string
	}{
		{
			name:   "absolute release URL",
			rawURL: "https://github.com/cloudflare/cloudflared/releases/download/2026.11.2/cloudflared-darwin-arm64.tgz",
			asset:  "cloudflared-darwin-arm64.tgz",
			want:   "2026.11.2",
		},
		{
			name:   "relative release URL",
			rawURL: "/cloudflare/cloudflared/releases/download/2026.11.2/cloudflared-linux-amd64",
			asset:  "cloudflared-linux-amd64",
			want:   "2026.11.2",
		},
		{
			name:    "asset mismatch",
			rawURL:  "https://github.com/cloudflare/cloudflared/releases/download/2026.11.2/cloudflared-linux-amd64",
			asset:   "cloudflared-darwin-arm64.tgz",
			wantErr: "instead of",
		},
		{
			name:    "not a release URL",
			rawURL:  "https://github.com/cloudflare/cloudflared",
			asset:   "cloudflared-darwin-arm64.tgz",
			wantErr: "does not contain a version",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			downloadURL, err := url.Parse(tt.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			got, err := releaseVersionFromURL(downloadURL, tt.asset)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("releaseVersionFromURL() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("releaseVersionFromURL() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("releaseVersionFromURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCloudflareAssetName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		goos    string
		goarch  string
		want    string
		wantErr bool
	}{
		{goos: "darwin", goarch: "arm64", want: "cloudflared-darwin-arm64.tgz"},
		{goos: "linux", goarch: "amd64", want: "cloudflared-linux-amd64"},
		{goos: "windows", goarch: "amd64", want: "cloudflared-windows-amd64.exe"},
		{goos: "windows", goarch: "arm64", want: "cloudflared-windows-arm64.exe"},
		{goos: "plan9", goarch: "amd64", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.goos+"/"+test.goarch, func(t *testing.T) {
			t.Parallel()
			got, err := cloudflareAssetName(test.goos, test.goarch)
			if test.wantErr {
				if err == nil {
					t.Fatalf("cloudflareAssetName() = %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("cloudflareAssetName() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("cloudflareAssetName() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCloudflareRollbackSelectsPreviousRelease(t *testing.T) {
	t.Parallel()

	coreDir := t.TempDir()
	root := filepath.Join(coreDir, "cloudflared")
	for _, version := range []string{"2026.9.0", "2026.10.0", "2026.11.0"} {
		directory := filepath.Join(root, version)
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, executableName()), []byte(version), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	status, err := (CloudflareManager{CoreDir: coreDir}).Rollback(context.Background(), domain.Provider{
		CoreMode:    domain.CoreModeManaged,
		CoreVersion: "2026.10.0",
	})
	if err != nil {
		t.Fatalf("Rollback() error = %v", err)
	}
	if status.Version != "2026.9.0" {
		t.Fatalf("Rollback() version = %q, want 2026.9.0", status.Version)
	}
}

func TestCloudflareRollbackRejectsMissingCurrentVersion(t *testing.T) {
	t.Parallel()

	coreDir := t.TempDir()
	directory := filepath.Join(coreDir, "cloudflared", "2026.9.0")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, executableName()), []byte("previous"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := (CloudflareManager{CoreDir: coreDir}).Rollback(
		context.Background(),
		domain.Provider{CoreMode: domain.CoreModeManaged},
	); err == nil {
		t.Fatal("Rollback() succeeded without a current managed version")
	}
}

func TestCloudflareManagerInstallWithoutGitHubAPI(t *testing.T) {
	t.Parallel()

	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	binary := []byte("#!/bin/sh\necho cloudflared\n")
	payload := binary
	if strings.HasSuffix(assetName, ".tgz") {
		payload = tarball(t, executableName(), binary)
	}
	digest := sha256.Sum256(payload)
	digestHex := hex.EncodeToString(digest[:])

	var apiCalled atomic.Bool
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/latest/download/"+assetName:
			writer.Header().Set("Location", serverURL+"/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet && request.URL.Path == "/expanded_assets/2026.11.2":
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet && request.URL.Path == "/releases/download/2026.11.2/"+assetName:
			_, _ = writer.Write(payload)
		case strings.HasPrefix(request.URL.Path, "/repos/"):
			apiCalled.Store(true)
			http.Error(writer, "rate limited", http.StatusForbidden)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	coreDir := t.TempDir()
	manager := CloudflareManager{
		Client:        server.Client(),
		CoreDir:       coreDir,
		releaseWebURL: server.URL,
	}
	status, err := manager.Install(context.Background(), domain.Provider{
		Endpoint: defaultCloudflareReleaseAPI,
	})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if apiCalled.Load() {
		t.Fatal("Install() used the rate-limited GitHub API for the official endpoint")
	}
	if status.Version != "2026.11.2" || status.SHA256 != digestHex || !status.Available {
		t.Fatalf("Install() status = %+v", status)
	}
	installed, err := os.ReadFile(status.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, binary) {
		t.Fatalf("installed binary = %q, want %q", installed, binary)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(status.Path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Fatalf("installed mode = %o, want 755", info.Mode().Perm())
		}
	}
}

func TestCloudflareManagerInstallVerifiesBeforeReplacing(t *testing.T) {
	t.Parallel()

	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	binary := []byte("#!/bin/sh\necho broken >&2\nexit 1\n")
	if runtime.GOOS == "windows" {
		binary = []byte("not a Windows executable")
	}
	payload := binary
	if strings.HasSuffix(assetName, ".tgz") {
		payload = tarball(t, executableName(), binary)
	}
	digest := sha256.Sum256(payload)
	digestHex := hex.EncodeToString(digest[:])

	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/latest/download/"+assetName:
			writer.Header().Set("Location", serverURL+"/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet && request.URL.Path == "/expanded_assets/2026.11.2":
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet && request.URL.Path == "/releases/download/2026.11.2/"+assetName:
			_, _ = writer.Write(payload)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	coreDir := t.TempDir()
	versionDir := filepath.Join(coreDir, "cloudflared", "2026.11.2")
	if err := os.MkdirAll(versionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(versionDir, executableName())
	previous := []byte("existing working core")
	if err := os.WriteFile(destination, previous, 0o755); err != nil {
		t.Fatal(err)
	}

	manager := CloudflareManager{
		Client:        server.Client(),
		CoreDir:       coreDir,
		releaseWebURL: server.URL,
	}
	if _, err := manager.Install(context.Background(), domain.Provider{
		Endpoint: defaultCloudflareReleaseAPI,
	}); err == nil || !strings.Contains(err.Error(), "cannot execute") {
		t.Fatalf("Install() error = %v, want executable verification failure", err)
	}
	installed, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, previous) {
		t.Fatalf("failed verification replaced the existing core with %q", installed)
	}
}

func TestCloudflareManagerInstallUsesSelectedDownloadSource(t *testing.T) {
	t.Parallel()

	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	binary := []byte("#!/bin/sh\necho cloudflared\n")
	payload := binary
	if strings.HasSuffix(assetName, ".tgz") {
		payload = tarball(t, executableName(), binary)
	}
	digest := sha256.Sum256(payload)
	digestHex := hex.EncodeToString(digest[:])

	var directDownloadCalled atomic.Bool
	var mirrorDownloadCalled atomic.Bool
	var mirrorMetadataCalled atomic.Bool
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/direct/latest/download/"+assetName:
			writer.Header().Set("Location", serverURL+"/direct/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet && request.URL.Path == "/direct/expanded_assets/2026.11.2":
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/https://api.github.com/repos/cloudflare/cloudflared/releases/latest"):
			mirrorMetadataCalled.Store(true)
			_ = json.NewEncoder(writer).Encode(release{
				TagName: "2026.11.2",
				Assets: []asset{{
					Name:   assetName,
					URL:    serverURL + "/mirror-asset/" + assetName,
					Digest: "sha256:" + digestHex,
				}},
			})
		case request.Method == http.MethodHead &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.Contains(request.URL.Path, "/latest/download/"+assetName):
			writer.Header().Set("Location", serverURL+"/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.HasSuffix(request.URL.Path, "/expanded_assets/2026.11.2"):
			mirrorMetadataCalled.Store(true)
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.Contains(request.URL.Path, "/releases/download/2026.11.2/"):
			mirrorDownloadCalled.Store(true)
			_, _ = writer.Write(payload)
		case request.Method == http.MethodGet && strings.Contains(request.URL.Path, "/direct/"):
			directDownloadCalled.Store(true)
			_, _ = writer.Write(payload)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	manager := CloudflareManager{
		Client:        server.Client(),
		CoreDir:       t.TempDir(),
		releaseWebURL: server.URL + "/direct",
		downloadSources: []domain.CoreDownloadSource{{
			ID:      "gh-proxy",
			Name:    "Test mirror",
			BaseURL: server.URL + "/mirror/",
		}},
	}
	status, err := manager.Install(context.Background(), domain.Provider{
		Endpoint:           defaultCloudflareReleaseAPI,
		CoreDownloadSource: "gh-proxy",
	})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if directDownloadCalled.Load() {
		t.Fatal("Install() downloaded from the official source despite a selected mirror")
	}
	if mirrorMetadataCalled.Load() {
		t.Fatal("Install() trusted release metadata from a download mirror")
	}
	if !mirrorDownloadCalled.Load() {
		t.Fatal("Install() did not download from the selected mirror")
	}
	if status.SHA256 != digestHex {
		t.Fatalf("Install() SHA-256 = %q, want %q", status.SHA256, digestHex)
	}
}

func TestCloudflareManagerTestDownloadSources(t *testing.T) {
	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.Contains(request.URL.Path, "/releases/latest/download/"+assetName) {
			http.NotFound(writer, request)
			return
		}
		switch {
		case strings.HasPrefix(request.URL.Path, "/slow/"):
			time.Sleep(60 * time.Millisecond)
			writer.Header().Set("Content-Type", "application/octet-stream")
			writer.WriteHeader(http.StatusPartialContent)
			_, _ = writer.Write([]byte("x"))
		case strings.HasPrefix(request.URL.Path, "/fast/"):
			writer.Header().Set("Content-Type", "application/octet-stream")
			writer.WriteHeader(http.StatusPartialContent)
			_, _ = writer.Write([]byte("x"))
		case strings.HasPrefix(request.URL.Path, "/down/"):
			http.Error(writer, "unavailable", http.StatusServiceUnavailable)
		case strings.HasPrefix(request.URL.Path, "/empty/"):
			writer.Header().Set("Content-Type", "application/octet-stream")
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	manager := CloudflareManager{
		Client: server.Client(),
		downloadSources: []domain.CoreDownloadSource{
			{ID: "slow", Name: "Slow", BaseURL: server.URL + "/slow/"},
			{ID: "fast", Name: "Fast", BaseURL: server.URL + "/fast/"},
			{ID: "down", Name: "Down", BaseURL: server.URL + "/down/"},
			{ID: "empty", Name: "Empty", BaseURL: server.URL + "/empty/"},
		},
	}
	results, err := manager.TestDownloadSources(context.Background())
	if err != nil {
		t.Fatalf("TestDownloadSources() error = %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("TestDownloadSources() returned %d results, want 4", len(results))
	}
	byID := make(map[string]domain.CoreDownloadSourceTest, len(results))
	for _, result := range results {
		byID[result.ID] = result
	}
	if !byID["fast"].Available || !byID["slow"].Available {
		t.Fatalf("working sources were marked unavailable: %+v", results)
	}
	if byID["down"].Available || byID["down"].Error == "" {
		t.Fatalf("failing source result = %+v, want unavailable with an error", byID["down"])
	}
	if byID["empty"].Available || byID["empty"].Error == "" {
		t.Fatalf("empty source result = %+v, want unavailable with an error", byID["empty"])
	}
	if byID["fast"].LatencyMs >= byID["slow"].LatencyMs {
		t.Fatalf("fast latency = %d ms, slow latency = %d ms", byID["fast"].LatencyMs, byID["slow"].LatencyMs)
	}
}

func TestCloudflareManagerInstallRejectsMirrorOnlyMetadata(t *testing.T) {
	t.Parallel()

	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	binary := []byte("#!/bin/sh\necho cloudflared\n")
	payload := binary
	if strings.HasSuffix(assetName, ".tgz") {
		payload = tarball(t, executableName(), binary)
	}
	digest := sha256.Sum256(payload)
	digestHex := hex.EncodeToString(digest[:])

	var downloadCalled atomic.Bool
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/direct/latest/download/"+assetName:
			http.Error(writer, "unavailable", http.StatusServiceUnavailable)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/https://api.github.com/repos/cloudflare/cloudflared/releases/latest"):
			_ = json.NewEncoder(writer).Encode(release{
				TagName: "2026.11.2",
				Assets: []asset{{
					Name:   assetName,
					URL:    serverURL + "/mirror-asset/" + assetName,
					Digest: "sha256:" + digestHex,
				}},
			})
		case request.Method == http.MethodHead &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.Contains(request.URL.Path, "/latest/download/"+assetName):
			writer.Header().Set("Location", serverURL+"/mirror/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.HasSuffix(request.URL.Path, "/expanded_assets/2026.11.2"):
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.Contains(request.URL.Path, "/releases/download/2026.11.2/"):
			downloadCalled.Store(true)
			_, _ = writer.Write(payload)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	manager := CloudflareManager{
		Client:        server.Client(),
		CoreDir:       t.TempDir(),
		releaseWebURL: server.URL + "/direct",
		downloadSources: []domain.CoreDownloadSource{{
			ID:      "mirror",
			Name:    "Test mirror",
			BaseURL: server.URL + "/mirror/",
		}},
	}
	_, err = manager.Install(context.Background(), domain.Provider{
		Endpoint:           defaultCloudflareReleaseAPI,
		CoreDownloadSource: "mirror",
	})
	if err == nil || !strings.Contains(err.Error(), "mirrors cannot authenticate") {
		t.Fatalf("Install() error = %v, want untrusted mirror metadata rejection", err)
	}
	if downloadCalled.Load() {
		t.Fatal("Install() downloaded an asset authenticated only by mirror metadata")
	}
}

func TestCloudflareManagerInstallLive(t *testing.T) {
	if os.Getenv("APACE_LIVE_CLOUDFLARE_TEST") != "1" {
		t.Skip("set APACE_LIVE_CLOUDFLARE_TEST=1 to exercise the official Cloudflare release")
	}

	manager := CloudflareManager{CoreDir: t.TempDir()}
	status, err := manager.Install(context.Background(), domain.Provider{
		Endpoint: defaultCloudflareReleaseAPI,
	})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if !status.Available || status.Version == "" || len(status.SHA256) != sha256.Size*2 {
		t.Fatalf("Install() status = %+v", status)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, status.Path, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("installed cloudflared --version failed: %v\n%s", err, output)
	}
	t.Logf("installed %s (%s): %s", status.Version, status.SHA256, bytes.TrimSpace(output))
}

func TestCloudflareManagerInstallProxyLive(t *testing.T) {
	if os.Getenv("APACE_LIVE_CLOUDFLARE_PROXY_TEST") != "1" {
		t.Skip("set APACE_LIVE_CLOUDFLARE_PROXY_TEST=1 to exercise Cloudflare release proxies")
	}

	manager := CloudflareManager{
		CoreDir: t.TempDir(),
	}
	status, err := manager.Install(context.Background(), domain.Provider{
		Endpoint:           defaultCloudflareReleaseAPI,
		CoreDownloadSource: "gh-proxy",
	})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if !status.Available || status.Version == "" || len(status.SHA256) != sha256.Size*2 {
		t.Fatalf("Install() status = %+v", status)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, status.Path, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("installed cloudflared --version failed: %v\n%s", err, output)
	}
	t.Logf("installed via proxy %s (%s): %s", status.Version, status.SHA256, bytes.TrimSpace(output))
}

func tarball(t *testing.T, name string, contents []byte) []byte {
	t.Helper()

	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(contents)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(contents); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
