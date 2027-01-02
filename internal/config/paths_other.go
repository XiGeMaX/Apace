//go:build !darwin && !windows && !linux

package config

import (
	"os"
	"path/filepath"
)

// defaultDataRoot keeps non-targeted Unix systems buildable without sharing
// code with the macOS, Windows, or Linux profiles.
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
