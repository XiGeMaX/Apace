//go:build linux

package config

import (
	"os"
	"path/filepath"
)

// defaultDataRoot follows the XDG Base Directory convention. Only the linux
// build compiles this file.
func defaultDataRoot() (string, error) {
	if root := os.Getenv("XDG_DATA_HOME"); root != "" {
		return root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}
