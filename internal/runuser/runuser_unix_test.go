//go:build unix

package runuser

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestHardenUmaskRestrictsNewFiles(t *testing.T) {
	previous := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(previous) })

	HardenUmask()

	path := filepath.Join(t.TempDir(), "private-file")
	if err := os.WriteFile(path, []byte("secret"), 0o666); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("created file mode = %o, want 600", got)
	}
}
