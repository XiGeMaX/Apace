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
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/direct/latest/download/"+assetName:
			http.Error(writer, "GitHub unavailable", http.StatusServiceUnavailable)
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
			writer.Header().Set("Location", serverURL+"/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.HasSuffix(request.URL.Path, "/expanded_assets/2026.11.2"):
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet &&
			strings.HasPrefix(request.URL.Path, "/mirror/") &&
			strings.Contains(request.URL.Path, "/releases/download/2026.11.2/"):
			mirrorDownloadCalled.Store(true)
			_, _ = writer.Write(payload)
		case request.Method == http.MethodGet && strings.Contains(request.URL.Path, "/direct/"):
			directDownloadCalled.Store(true)
			http.NotFound(writer, request)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	manager := CloudflareManager{
		Client:             server.Client(),
		CoreDir:            t.TempDir(),
		releaseWebURL:      server.URL + "/direct",
		releaseProxyAPIURL: server.URL + "/fallback-api",
		releaseProxyWebURL: server.URL + "/fallback-web",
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
		},
	}
	results, err := manager.TestDownloadSources(context.Background())
	if err != nil {
		t.Fatalf("TestDownloadSources() error = %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("TestDownloadSources() returned %d results, want 3", len(results))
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
	if byID["fast"].LatencyMs >= byID["slow"].LatencyMs {
		t.Fatalf("fast latency = %d ms, slow latency = %d ms", byID["fast"].LatencyMs, byID["slow"].LatencyMs)
	}
}

func TestCloudflareManagerInstallWithProxyFallback(t *testing.T) {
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

	var directCalled atomic.Bool
	var proxyAPIUsed atomic.Bool
	var proxyWebUsed atomic.Bool
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodHead && request.URL.Path == "/direct/latest/download/"+assetName:
			directCalled.Store(true)
			http.Error(writer, "unavailable", http.StatusServiceUnavailable)
		case request.Method == http.MethodGet && request.URL.Path == "/proxy-api/releases/latest":
			proxyAPIUsed.Store(true)
			_ = json.NewEncoder(writer).Encode(release{
				TagName: "2026.11.2",
				Assets: []asset{{
					Name:   assetName,
					URL:    serverURL + "/proxy-api/download/2026.11.2/" + assetName,
					Digest: "sha256:" + digestHex,
				}},
			})
		case request.Method == http.MethodHead && request.URL.Path == "/proxy-web/latest/download/"+assetName:
			proxyWebUsed.Store(true)
			writer.Header().Set("Location", serverURL+"/proxy-web/releases/download/2026.11.2/"+assetName)
			writer.WriteHeader(http.StatusFound)
		case request.Method == http.MethodGet && request.URL.Path == "/proxy-web/expanded_assets/2026.11.2":
			fmt.Fprintf(writer, `<clipboard-copy aria-label="Copy to clipboard digest for %s" value="sha256:%s"></clipboard-copy>`, assetName, digestHex)
		case request.Method == http.MethodGet && request.URL.Path == "/proxy-api/download/2026.11.2/"+assetName:
			_, _ = writer.Write(payload)
		case request.Method == http.MethodGet && request.URL.Path == "/proxy-web/releases/download/2026.11.2/"+assetName:
			_, _ = writer.Write(payload)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	manager := CloudflareManager{
		Client:             server.Client(),
		CoreDir:            t.TempDir(),
		releaseWebURL:      server.URL + "/direct",
		releaseProxyAPIURL: server.URL + "/proxy-api/releases/latest",
		releaseProxyWebURL: server.URL + "/proxy-web",
		downloadSources:    []domain.CoreDownloadSource{},
	}
	status, err := manager.Install(context.Background(), domain.Provider{
		Endpoint: defaultCloudflareReleaseAPI,
	})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if !directCalled.Load() || !proxyAPIUsed.Load() || !proxyWebUsed.Load() {
		t.Fatalf("release lookup calls = direct:%t api:%t web:%t", directCalled.Load(), proxyAPIUsed.Load(), proxyWebUsed.Load())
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
}

func TestReconcileProxyReleases(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)
	tests := []struct {
		name       string
		candidates []resolvedRelease
		wantErr    string
	}{
		{
			name: "matching metadata",
			candidates: []resolvedRelease{
				{TagName: "2026.11.2", Asset: asset{Digest: "sha256:" + digest}},
				{TagName: "2026.11.2", Asset: asset{Digest: digest}},
			},
		},
		{
			name: "digest mismatch",
			candidates: []resolvedRelease{
				{TagName: "2026.11.2", Asset: asset{Digest: digest}},
				{TagName: "2026.11.2", Asset: asset{Digest: strings.Repeat("b", 64)}},
			},
			wantErr: "metadata mismatch",
		},
		{
			name: "version mismatch",
			candidates: []resolvedRelease{
				{TagName: "2026.11.2", Asset: asset{Digest: digest}},
				{TagName: "2026.11.1", Asset: asset{Digest: digest}},
			},
			wantErr: "metadata mismatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := reconcileProxyReleases(tt.candidates)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("reconcileProxyReleases() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("reconcileProxyReleases() error = %v", err)
			}
			if got.Asset.Digest != digest {
				t.Fatalf("reconcileProxyReleases() digest = %q, want %q", got.Asset.Digest, digest)
			}
		})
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
		CoreDir:       t.TempDir(),
		releaseWebURL: "http://127.0.0.1:1/releases",
	}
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
