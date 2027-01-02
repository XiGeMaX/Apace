package core

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/domain"
	"golang.org/x/net/html"
)

const (
	defaultCloudflareReleaseAPI      = "https://api.github.com/repos/cloudflare/cloudflared/releases/latest"
	defaultCloudflareReleaseWeb      = "https://github.com/cloudflare/cloudflared/releases"
	defaultCloudflareReleaseAPIProxy = "https://gh-proxy.com/" + defaultCloudflareReleaseAPI
	defaultCloudflareReleaseWebProxy = "https://ghfast.top/" + defaultCloudflareReleaseWeb
	cloudflareMetadataTimeout        = 20 * time.Second
	cloudflareSourceTestTimeout      = 8 * time.Second
)

var defaultCloudflareDownloadSources = []domain.CoreDownloadSource{
	{ID: "github", Name: "GitHub 官方", BaseURL: "https://github.com/"},
	{ID: "gh-proxy", Name: "gh-proxy.com", BaseURL: "https://gh-proxy.com/"},
	{ID: "ghfast", Name: "ghfast.top", BaseURL: "https://ghfast.top/"},
	{ID: "ghproxy", Name: "ghproxy.net", BaseURL: "https://ghproxy.net/"},
	{ID: "gh-proxy-org", Name: "gh-proxy.org", BaseURL: "https://gh-proxy.org/"},
}

type CloudflareManager struct {
	Client             *http.Client
	CoreDir            string
	releaseWebURL      string
	releaseProxyAPIURL string
	releaseProxyWebURL string
	downloadSources    []domain.CoreDownloadSource
}

type release struct {
	TagName string  `json:"tag_name"`
	Assets  []asset `json:"assets"`
}

type resolvedRelease struct {
	TagName  string
	Asset    asset
	Official bool
}

type releaseMirrorProbe struct {
	label   string
	apiURL  string
	webBase string
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

func CloudflareDownloadSources() []domain.CoreDownloadSource {
	return append([]domain.CoreDownloadSource(nil), defaultCloudflareDownloadSources...)
}

func NormalizeCloudflareDownloadSource(value string) (string, bool) {
	return normalizeCloudflareDownloadSource(value, defaultCloudflareDownloadSources)
}

func normalizeCloudflareDownloadSource(
	value string,
	sources []domain.CoreDownloadSource,
) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == domain.CoreDownloadSourceAuto {
		return domain.CoreDownloadSourceAuto, true
	}
	for _, source := range sources {
		if source.ID == value {
			return value, true
		}
	}
	return "", false
}

func (m CloudflareManager) sources() []domain.CoreDownloadSource {
	if m.downloadSources != nil {
		return append([]domain.CoreDownloadSource(nil), m.downloadSources...)
	}
	return CloudflareDownloadSources()
}

func (m CloudflareManager) Install(ctx context.Context, provider domain.Provider) (domain.CoreStatus, error) {
	client := m.client()
	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	resolved, err := m.resolveRelease(
		ctx,
		client,
		provider.Endpoint,
		assetName,
		provider.CoreDownloadSource,
	)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	expected, err := normalizeSHA256(resolved.Asset.Digest)
	if err != nil {
		return domain.CoreStatus{}, fmt.Errorf("official release asset %s has no valid SHA-256 digest: %w", resolved.Asset.Name, err)
	}

	tempRoot, err := os.MkdirTemp(m.CoreDir, "cloudflared-install-*")
	if err != nil {
		return domain.CoreStatus{}, err
	}
	defer os.RemoveAll(tempRoot)
	archivePath := filepath.Join(tempRoot, resolved.Asset.Name)
	hash, err := m.downloadRelease(ctx, client, resolved, provider.CoreDownloadSource, expected, archivePath)
	if err != nil {
		return domain.CoreStatus{}, err
	}

	binaryPath := archivePath
	if strings.HasSuffix(resolved.Asset.Name, ".tgz") {
		binaryPath = filepath.Join(tempRoot, executableName())
		if err := extractTarball(archivePath, binaryPath, executableName()); err != nil {
			return domain.CoreStatus{}, err
		}
	}
	if err := os.Chmod(binaryPath, 0o755); err != nil {
		return domain.CoreStatus{}, err
	}

	versionDir := filepath.Join(m.CoreDir, "cloudflared", sanitizeVersion(resolved.TagName))
	if err := os.MkdirAll(versionDir, 0o700); err != nil {
		return domain.CoreStatus{}, err
	}
	destination := filepath.Join(versionDir, executableName())
	if err := replaceFile(binaryPath, destination); err != nil {
		return domain.CoreStatus{}, err
	}
	status := domain.CoreStatus{
		ProviderID: domain.ProviderCloudflare,
		Mode:       domain.CoreModeManaged,
		Path:       destination,
		Version:    resolved.TagName,
		SHA256:     hash,
		Available:  true,
		Message:    "cloudflared installed",
		CheckedAt:  time.Now().UTC(),
	}
	return status, nil
}

func (m CloudflareManager) Rollback(ctx context.Context, provider domain.Provider) (domain.CoreStatus, error) {
	root := filepath.Join(m.CoreDir, "cloudflared")
	entries, err := os.ReadDir(root)
	if err != nil {
		return domain.CoreStatus{}, fmt.Errorf("reading cloudflared versions: %w", err)
	}
	var versions []string
	for _, entry := range entries {
		if entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(versions)))
	if len(versions) < 2 {
		return domain.CoreStatus{}, fmt.Errorf("no previous cloudflared version to roll back to")
	}
	target := filepath.Join(root, versions[1], executableName())
	hash, err := fileHash(target)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	return domain.CoreStatus{
		ProviderID: domain.ProviderCloudflare,
		Mode:       domain.CoreModeManaged,
		Path:       target,
		Version:    versions[1],
		SHA256:     hash,
		Available:  true,
		Message:    "cloudflared rolled back",
		CheckedAt:  time.Now().UTC(),
	}, nil
}

func (m CloudflareManager) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (m CloudflareManager) resolveRelease(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	assetName string,
	sourceID string,
) (resolvedRelease, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if endpoint != "" && !strings.EqualFold(endpoint, defaultCloudflareReleaseAPI) {
		return m.resolveAPIRelease(ctx, client, endpoint, assetName, false)
	}

	releaseBase := strings.TrimRight(strings.TrimSpace(m.releaseWebURL), "/")
	if releaseBase == "" {
		releaseBase = defaultCloudflareReleaseWeb
	}
	directCtx, cancelDirect := context.WithTimeout(ctx, cloudflareMetadataTimeout)
	direct, directErr := m.resolveWebRelease(directCtx, client, releaseBase, assetName)
	cancelDirect()
	if directErr == nil {
		return direct, nil
	}

	// Public mirrors are only used after GitHub is unreachable. When multiple
	// mirror protocols work, their version and digest must agree before use.
	proxyAPIURL := strings.TrimSpace(m.releaseProxyAPIURL)
	if proxyAPIURL == "" {
		proxyAPIURL = defaultCloudflareReleaseAPIProxy
	}
	proxyWebURL := strings.TrimRight(strings.TrimSpace(m.releaseProxyWebURL), "/")
	if proxyWebURL == "" {
		proxyWebURL = defaultCloudflareReleaseWebProxy
	}
	probes := []releaseMirrorProbe{
		{
			label:   "proxy",
			apiURL:  proxyAPIURL,
			webBase: proxyWebURL,
		},
	}
	sources := m.sources()
	normalizedSource, valid := normalizeCloudflareDownloadSource(sourceID, sources)
	if !valid {
		return resolvedRelease{}, fmt.Errorf(
			"%w: unknown Cloudflare download source %q",
			domain.ErrInvalidInput,
			sourceID,
		)
	}
	if normalizedSource != domain.CoreDownloadSourceAuto && normalizedSource != "github" {
		for _, source := range sources {
			if source.ID != normalizedSource {
				continue
			}
			probes = append(probes, releaseMirrorProbe{
				label:   source.Name,
				apiURL:  mirroredURL(source.BaseURL, defaultCloudflareReleaseAPI),
				webBase: mirroredURL(source.BaseURL, defaultCloudflareReleaseWeb),
			})
			break
		}
	}

	var candidates []resolvedRelease
	var failures []error
	for _, probe := range probes {
		apiCtx, cancelAPI := context.WithTimeout(ctx, cloudflareMetadataTimeout)
		apiRelease, apiErr := m.resolveAPIRelease(apiCtx, client, probe.apiURL, assetName, true)
		cancelAPI()
		if apiErr == nil {
			candidates = append(candidates, apiRelease)
		} else {
			failures = append(failures, fmt.Errorf("%s release API: %w", probe.label, apiErr))
		}
		webCtx, cancelWeb := context.WithTimeout(ctx, cloudflareMetadataTimeout)
		webRelease, webErr := m.resolveWebRelease(webCtx, client, probe.webBase, assetName)
		cancelWeb()
		if webErr == nil {
			candidates = append(candidates, webRelease)
		} else {
			failures = append(failures, fmt.Errorf("%s release page: %w", probe.label, webErr))
		}
	}
	if len(candidates) == 0 {
		failures = append([]error{fmt.Errorf("official release page: %w", directErr)}, failures...)
		return resolvedRelease{}, fmt.Errorf("resolving cloudflared release failed: %w", errors.Join(failures...))
	}
	return reconcileProxyReleases(candidates)
}

func (m CloudflareManager) resolveAPIRelease(ctx context.Context, client *http.Client, endpoint, assetName string, official bool) (resolvedRelease, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return resolvedRelease{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Apace/0.1")
	response, err := client.Do(request)
	if err != nil {
		return resolvedRelease{}, fmt.Errorf("querying cloudflared release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return resolvedRelease{}, fmt.Errorf("cloudflared release API returned %s", response.Status)
	}
	var release release
	if err := json.NewDecoder(io.LimitReader(response.Body, 2*1024*1024)).Decode(&release); err != nil {
		return resolvedRelease{}, fmt.Errorf("decoding cloudflared release: %w", err)
	}
	selected, err := selectNamedAsset(release.Assets, assetName)
	if err != nil {
		return resolvedRelease{}, err
	}
	return resolvedRelease{TagName: release.TagName, Asset: selected, Official: official}, nil
}

func (m CloudflareManager) resolveWebRelease(ctx context.Context, client *http.Client, releaseBase, assetName string) (resolvedRelease, error) {
	latestURL := releaseBase + "/latest/download/" + url.PathEscape(assetName)

	request, err := http.NewRequestWithContext(ctx, http.MethodHead, latestURL, nil)
	if err != nil {
		return resolvedRelease{}, err
	}
	request.Header.Set("Accept", "text/html")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	request.Header.Set("User-Agent", "Apace/0.1")

	noRedirects := *client
	noRedirects.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := noRedirects.Do(request)
	if err != nil {
		return resolvedRelease{}, fmt.Errorf("resolving latest cloudflared release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusMultipleChoices || response.StatusCode >= http.StatusBadRequest {
		return resolvedRelease{}, fmt.Errorf("resolving latest cloudflared release returned %s", response.Status)
	}
	location := strings.TrimSpace(response.Header.Get("Location"))
	if location == "" {
		return resolvedRelease{}, fmt.Errorf("latest cloudflared release did not provide a download location")
	}
	latest, err := url.Parse(latestURL)
	if err != nil {
		return resolvedRelease{}, err
	}
	downloadURL, err := url.Parse(location)
	if err != nil {
		return resolvedRelease{}, err
	}
	downloadURL = latest.ResolveReference(downloadURL)
	version, err := releaseVersionFromURL(downloadURL, assetName)
	if err != nil {
		return resolvedRelease{}, err
	}
	digest, err := m.webAssetDigest(ctx, client, releaseBase, version, assetName)
	if err != nil {
		return resolvedRelease{}, err
	}
	return resolvedRelease{
		TagName: version,
		Asset: asset{
			Name:   assetName,
			URL:    downloadURL.String(),
			Digest: digest,
		},
		Official: true,
	}, nil
}

func reconcileProxyReleases(candidates []resolvedRelease) (resolvedRelease, error) {
	chosen := candidates[0]
	chosenDigest, err := normalizeSHA256(chosen.Asset.Digest)
	if err != nil {
		return resolvedRelease{}, fmt.Errorf("proxy release API returned an invalid SHA-256 digest: %w", err)
	}
	chosen.Asset.Digest = chosenDigest
	if strings.TrimSpace(chosen.TagName) == "" {
		return resolvedRelease{}, fmt.Errorf("proxy release API returned an empty version")
	}

	for _, candidate := range candidates[1:] {
		digest, err := normalizeSHA256(candidate.Asset.Digest)
		if err != nil {
			return resolvedRelease{}, fmt.Errorf("proxy release page returned an invalid SHA-256 digest: %w", err)
		}
		if candidate.TagName != chosen.TagName || digest != chosenDigest {
			return resolvedRelease{}, fmt.Errorf(
				"cloudflared proxy release metadata mismatch: %s/%s versus %s/%s",
				chosen.TagName,
				chosenDigest,
				candidate.TagName,
				digest,
			)
		}
	}
	return chosen, nil
}

func (m CloudflareManager) downloadRelease(
	ctx context.Context,
	client *http.Client,
	release resolvedRelease,
	sourceID string,
	expected string,
	destination string,
) (string, error) {
	sources, err := m.downloadURLs(release, sourceID)
	if err != nil {
		return "", err
	}
	var failures []error
	for _, source := range sources {
		hash, err := download(ctx, client, source, destination)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", downloadSourceLabel(source), err))
			continue
		}
		if strings.EqualFold(hash, expected) {
			return hash, nil
		}
		failures = append(failures, fmt.Errorf(
			"%s: checksum mismatch: got %s, want %s",
			downloadSourceLabel(source),
			hash,
			expected,
		))
	}
	return "", fmt.Errorf("all cloudflared download sources failed: %w", errors.Join(failures...))
}

func (m CloudflareManager) TestDownloadSources(ctx context.Context) ([]domain.CoreDownloadSourceTest, error) {
	assetName, err := cloudflareAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	latestURL := "https://github.com/cloudflare/cloudflared/releases/latest/download/" +
		url.PathEscape(assetName)
	sources := m.sources()
	results := make([]domain.CoreDownloadSourceTest, len(sources))
	client := m.client()
	var waitGroup sync.WaitGroup
	for index, source := range sources {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			testURL := latestURL
			if source.ID != "github" {
				testURL = mirroredURL(source.BaseURL, latestURL)
			}
			latency, testErr := testDownloadURL(ctx, client, testURL)
			result := domain.CoreDownloadSourceTest{
				ID:        source.ID,
				Name:      source.Name,
				BaseURL:   source.BaseURL,
				Available: testErr == nil,
				LatencyMs: latency,
			}
			if testErr != nil {
				result.Error = testErr.Error()
			}
			results[index] = result
		}()
	}
	waitGroup.Wait()
	return results, nil
}

func testDownloadURL(ctx context.Context, client *http.Client, source string) (int64, error) {
	testCtx, cancel := context.WithTimeout(ctx, cloudflareSourceTestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(testCtx, http.MethodGet, source, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("User-Agent", "Apace/0.1")
	request.Header.Set("Range", "bytes=0-0")
	started := time.Now()
	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("request failed: %w", err)
	}
	defer response.Body.Close()
	latency := time.Since(started).Milliseconds()
	if latency < 1 {
		latency = 1
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return latency, fmt.Errorf("HTTP %s", response.Status)
	}
	contentType := strings.ToLower(response.Header.Get("Content-Type"))
	if strings.Contains(contentType, "text/html") {
		return latency, errors.New("received an HTML error page")
	}
	var firstByte [1]byte
	if _, err := response.Body.Read(firstByte[:]); err != nil && !errors.Is(err, io.EOF) {
		return latency, fmt.Errorf("reading response: %w", err)
	}
	return latency, nil
}

func (m CloudflareManager) downloadURLs(release resolvedRelease, sourceID string) ([]string, error) {
	if !release.Official {
		return uniqueURLs([]string{release.Asset.URL}), nil
	}
	sources := m.sources()
	sourceID, valid := normalizeCloudflareDownloadSource(sourceID, sources)
	if !valid {
		return nil, fmt.Errorf("%w: unknown Cloudflare download source %q", domain.ErrInvalidInput, sourceID)
	}
	canonical := "https://github.com/cloudflare/cloudflared/releases/download/" +
		url.PathEscape(release.TagName) + "/" + url.PathEscape(release.Asset.Name)
	urls := make([]string, 0, len(sources)+3)
	switch sourceID {
	case domain.CoreDownloadSourceAuto:
		urls = append(urls, release.Asset.URL, canonical)
		for _, source := range sources {
			if source.ID == "github" {
				continue
			}
			urls = append(urls, mirroredURL(source.BaseURL, canonical))
		}
	default:
		var source domain.CoreDownloadSource
		for _, candidate := range sources {
			if candidate.ID == sourceID {
				source = candidate
				break
			}
		}
		if source.ID == "github" {
			urls = append(urls, canonical)
		} else {
			urls = append(urls, mirroredURL(source.BaseURL, canonical))
		}
	}
	return uniqueURLs(urls), nil
}

func uniqueURLs(urls []string) []string {
	seen := make(map[string]struct{}, len(urls))
	unique := make([]string, 0, len(urls))
	for _, item := range urls {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		unique = append(unique, item)
	}
	return unique
}

func mirroredURL(baseURL, target string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/" + target
}

func downloadSourceLabel(source string) string {
	parsed, err := url.Parse(source)
	if err != nil || parsed.Hostname() == "" {
		return "cloudflared download source"
	}
	return parsed.Hostname()
}

func (m CloudflareManager) webAssetDigest(ctx context.Context, client *http.Client, releaseBase, version, assetName string) (string, error) {
	endpoint := releaseBase + "/expanded_assets/" + url.PathEscape(version)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "text/html")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	request.Header.Set("User-Agent", "Apace/0.1")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("querying cloudflared release assets: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cloudflared release assets returned %s", response.Status)
	}
	return parseAssetDigest(io.LimitReader(response.Body, 4*1024*1024), assetName)
}

func selectNamedAsset(assets []asset, name string) (asset, error) {
	for _, item := range assets {
		if item.Name == name {
			return item, nil
		}
	}
	return asset{}, fmt.Errorf("cloudflared release does not contain %s", name)
}

func cloudflareAssetName(goos, goarch string) (string, error) {
	names := map[string]string{
		"darwin/arm64":  "cloudflared-darwin-arm64.tgz",
		"darwin/amd64":  "cloudflared-darwin-amd64.tgz",
		"linux/arm64":   "cloudflared-linux-arm64",
		"linux/amd64":   "cloudflared-linux-amd64",
		"windows/amd64": "cloudflared-windows-amd64.exe",
		"windows/arm64": "cloudflared-windows-amd64.exe",
	}
	name := names[goos+"/"+goarch]
	if name == "" {
		return "", fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}
	return name, nil
}

func releaseVersionFromURL(downloadURL *url.URL, assetName string) (string, error) {
	parts := strings.Split(strings.Trim(downloadURL.Path, "/"), "/")
	for index := 0; index+3 < len(parts); index++ {
		if parts[index] != "releases" || parts[index+1] != "download" {
			continue
		}
		version, err := url.PathUnescape(parts[index+2])
		if err != nil {
			return "", err
		}
		asset, err := url.PathUnescape(parts[index+3])
		if err != nil {
			return "", err
		}
		if asset != assetName {
			return "", fmt.Errorf("latest cloudflared release resolved %s instead of %s", asset, assetName)
		}
		if strings.TrimSpace(version) == "" {
			return "", fmt.Errorf("latest cloudflared release has an empty version")
		}
		return version, nil
	}
	return "", fmt.Errorf("latest cloudflared release URL does not contain a version: %s", downloadURL)
}

func parseAssetDigest(source io.Reader, assetName string) (string, error) {
	tokenizer := html.NewTokenizer(source)
	wantedLabel := "Copy to clipboard digest for " + assetName
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if errors.Is(tokenizer.Err(), io.EOF) {
				return "", fmt.Errorf("official release page does not expose a SHA-256 digest for %s", assetName)
			}
			return "", fmt.Errorf("parsing cloudflared release assets: %w", tokenizer.Err())
		case html.StartTagToken, html.SelfClosingTagToken:
			tagName, _ := tokenizer.TagName()
			if string(tagName) != "clipboard-copy" {
				continue
			}
			var label, value string
			for {
				key, attributeValue, more := tokenizer.TagAttr()
				switch string(key) {
				case "aria-label":
					label = string(attributeValue)
				case "value":
					value = string(attributeValue)
				}
				if !more {
					break
				}
			}
			if label != wantedLabel && !strings.Contains(label, assetName) {
				continue
			}
			digest, err := normalizeSHA256(value)
			if err != nil {
				return "", fmt.Errorf("invalid SHA-256 digest for %s: %w", assetName, err)
			}
			return digest, nil
		}
	}
}

func normalizeSHA256(value string) (string, error) {
	value = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "sha256:")
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return "", fmt.Errorf("expected 64 hexadecimal characters")
	}
	return value, nil
}

func download(ctx context.Context, client *http.Client, source, destination string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "Apace/0.1")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("downloading cloudflared: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading cloudflared: %s", response.Status)
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, 250*1024*1024))
	closeErr := file.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func extractTarball(archivePath, destination, wanted string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if filepath.Base(header.Name) != wanted {
			continue
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, io.LimitReader(reader, 250*1024*1024))
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		return nil
	}
	return fmt.Errorf("archive does not contain %s", wanted)
}

func replaceFile(source, destination string) error {
	temp := destination + ".tmp"
	if err := os.Rename(source, temp); err != nil {
		return err
	}
	if err := os.Chmod(temp, 0o755); err != nil {
		return err
	}
	return os.Rename(temp, destination)
}

func sanitizeVersion(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "/", "-")
	value = strings.ReplaceAll(value, "\\", "-")
	if value == "" {
		return "unknown"
	}
	return value
}

func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
