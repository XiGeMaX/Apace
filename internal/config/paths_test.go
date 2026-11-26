package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultPathsUsesExplicitDataDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "apace-data")
	t.Setenv("APACE_DATA_DIR", root)

	paths, err := DefaultPaths()
	if err != nil {
		t.Fatalf("DefaultPaths() error = %v", err)
	}
	if paths.DataDir != root {
		t.Fatalf("DataDir = %q, want %q", paths.DataDir, root)
	}
	if paths.DBPath != filepath.Join(root, "apace.db") {
		t.Fatalf("DBPath = %q", paths.DBPath)
	}
}
