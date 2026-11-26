package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Paths struct {
	DataDir        string
	DBPath         string
	LogDir         string
	TokenPath      string
	MCPTokenPath   string
	CoreDir        string
	StaticDir      string
	WebhookKeyPath string
}

func DefaultPaths() (Paths, error) {
	if dataDir := strings.TrimSpace(os.Getenv("APACE_DATA_DIR")); dataDir != "" {
		return PathsFromDataDir(dataDir)
	}
	root, err := dataRoot()
	if err != nil {
		return Paths{}, err
	}
	return PathsFromDataDir(filepath.Join(root, "Apace"))
}

func PathsFromDataDir(dataDir string) (Paths, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Paths{}, fmt.Errorf("resolving data directory: %w", err)
	}
	paths := Paths{
		DataDir:        dataDir,
		DBPath:         filepath.Join(dataDir, "apace.db"),
		LogDir:         filepath.Join(dataDir, "logs"),
		TokenPath:      filepath.Join(dataDir, "api-token"),
		MCPTokenPath:   filepath.Join(dataDir, "mcp-token"),
		CoreDir:        filepath.Join(dataDir, "cores"),
		StaticDir:      filepath.Join(dataDir, "static"),
		WebhookKeyPath: filepath.Join(dataDir, "webhook.key"),
	}
	for _, dir := range []string{paths.DataDir, paths.LogDir, paths.CoreDir, paths.StaticDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return Paths{}, fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	return paths, nil
}

func dataRoot() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support"), nil
	case "windows":
		root := os.Getenv("APPDATA")
		if root == "" {
			return "", fmt.Errorf("APPDATA is not set")
		}
		return root, nil
	default:
		if root := os.Getenv("XDG_DATA_HOME"); root != "" {
			return root, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share"), nil
	}
}
