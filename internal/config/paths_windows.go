//go:build windows

package config

import (
	"fmt"
	"os"
)

// defaultDataRoot follows the Windows roaming AppData convention. Only the
// windows build compiles this file.
func defaultDataRoot() (string, error) {
	root := os.Getenv("APPDATA")
	if root == "" {
		return "", fmt.Errorf("APPDATA is not set")
	}
	return root, nil
}
