//go:build linux

package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultDataRootLinux(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	root, err := defaultDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != xdg {
		t.Fatalf("defaultDataRoot() = %q, want %q", root, xdg)
	}

	t.Setenv("XDG_DATA_HOME", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, err = defaultDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); root != want {
		t.Fatalf("defaultDataRoot() = %q, want %q", root, want)
	}
}
