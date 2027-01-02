//go:build darwin

package config

import (
	"os"
	"path/filepath"
)

// defaultDataRoot follows the macOS Application Support convention. Only the
// darwin build compiles this file.
func defaultDataRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support"), nil
}
