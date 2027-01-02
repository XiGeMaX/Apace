package config

import (
	"fmt"
	"os"
	"path/filepath"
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
	root, err := defaultDataRoot()
	if err != nil {
		return Paths{}, err
	}
	return PathsFromDataDir(filepath.Join(root, "Apace"))
}

func PathsFromDataDir(dataDir string) (Paths, error) {
	if strings.TrimSpace(dataDir) == "" {
		return Paths{}, fmt.Errorf("data directory is required")
	}
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Paths{}, fmt.Errorf("resolving data directory: %w", err)
	}
	filesystemRoot := filepath.Clean(
		filepath.VolumeName(dataDir) + string(filepath.Separator),
	)
	if dataDir == filesystemRoot {
		return Paths{}, fmt.Errorf("data directory must not be the filesystem root")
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
		if err := os.Chmod(dir, 0o700); err != nil && os.PathSeparator == '/' {
			return Paths{}, fmt.Errorf("tightening permissions on %s: %w", dir, err)
		}
	}
	return paths, nil
}
