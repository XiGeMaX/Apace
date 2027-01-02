package config

import (
	"os"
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

func TestPathsFromDataDirTightensExistingDirectoryPermissions(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("POSIX directory permissions are not available on Windows")
	}
	root := filepath.Join(t.TempDir(), "apace-data")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	paths, err := PathsFromDataDir(root)
	if err != nil {
		t.Fatalf("PathsFromDataDir() error = %v", err)
	}
	for _, dir := range []string{paths.DataDir, paths.LogDir, paths.CoreDir, paths.StaticDir} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o700 {
			t.Fatalf("%s mode = %o, want 700", dir, got)
		}
	}
}

func TestPathsFromDataDirRejectsFilesystemRoot(t *testing.T) {
	if _, err := PathsFromDataDir(string(filepath.Separator)); err == nil {
		t.Fatal("PathsFromDataDir accepted the filesystem root")
	}
	if _, err := PathsFromDataDir(" \t "); err == nil {
		t.Fatal("PathsFromDataDir accepted an empty path")
	}
}
