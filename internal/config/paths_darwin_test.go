//go:build darwin

package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultDataRootDarwin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, err := defaultDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "Library", "Application Support"); root != want {
		t.Fatalf("defaultDataRoot() = %q, want %q", root, want)
	}
}
