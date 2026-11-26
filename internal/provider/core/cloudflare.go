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
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type CloudflareManager struct {
	Client  *http.Client
	CoreDir string
}

type release struct {
	TagName string  `json:"tag_name"`
	Assets  []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

func (m CloudflareManager) Install(ctx context.Context, provider domain.Provider) (domain.CoreStatus, error) {
	client := m.client()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.Endpoint, nil)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Apace/0.1")
	response, err := client.Do(request)
	if err != nil {
		return domain.CoreStatus{}, fmt.Errorf("querying cloudflared release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return domain.CoreStatus{}, fmt.Errorf("cloudflared release API returned %s", response.Status)
	}
	var release release
	if err := json.NewDecoder(io.LimitReader(response.Body, 2*1024*1024)).Decode(&release); err != nil {
		return domain.CoreStatus{}, fmt.Errorf("decoding cloudflared release: %w", err)
	}
	selected, err := selectAsset(release.Assets)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	expected := strings.TrimPrefix(strings.ToLower(selected.Digest), "sha256:")
	if expected == "" {
		return domain.CoreStatus{}, fmt.Errorf("official release asset %s has no SHA-256 digest", selected.Name)
	}

	tempRoot, err := os.MkdirTemp(m.CoreDir, "cloudflared-install-*")
	if err != nil {
		return domain.CoreStatus{}, err
	}
	defer os.RemoveAll(tempRoot)
	archivePath := filepath.Join(tempRoot, selected.Name)
	hash, err := download(ctx, client, selected.URL, archivePath)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	if !strings.EqualFold(hash, expected) {
		return domain.CoreStatus{}, fmt.Errorf("cloudflared checksum mismatch: got %s, want %s", hash, expected)
	}

	binaryPath := archivePath
	if strings.HasSuffix(selected.Name, ".tgz") {
		binaryPath = filepath.Join(tempRoot, executableName())
		if err := extractTarball(archivePath, binaryPath, executableName()); err != nil {
			return domain.CoreStatus{}, err
		}
	}
	if err := os.Chmod(binaryPath, 0o755); err != nil {
		return domain.CoreStatus{}, err
	}

	versionDir := filepath.Join(m.CoreDir, "cloudflared", sanitizeVersion(release.TagName))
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
		Version:    release.TagName,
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

func selectAsset(assets []asset) (asset, error) {
	names := map[string]string{
		"darwin/arm64":  "cloudflared-darwin-arm64.tgz",
		"darwin/amd64":  "cloudflared-darwin-amd64.tgz",
		"linux/arm64":   "cloudflared-linux-arm64",
		"linux/amd64":   "cloudflared-linux-amd64",
		"windows/amd64": "cloudflared-windows-amd64.exe",
		"windows/arm64": "cloudflared-windows-amd64.exe",
	}
	name := names[runtime.GOOS+"/"+runtime.GOARCH]
	if name == "" {
		return asset{}, fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	for _, item := range assets {
		if item.Name == name {
			return item, nil
		}
	}
	return asset{}, fmt.Errorf("cloudflared release does not contain %s", name)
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

func executableName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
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
