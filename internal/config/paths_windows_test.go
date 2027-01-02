//go:build windows

package config

import "testing"

func TestDefaultDataRootWindows(t *testing.T) {
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	root, err := defaultDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != appData {
		t.Fatalf("defaultDataRoot() = %q, want %q", root, appData)
	}

	t.Setenv("APPDATA", "")
	if _, err := defaultDataRoot(); err == nil {
		t.Fatal("defaultDataRoot() accepted a missing APPDATA")
	}
}
