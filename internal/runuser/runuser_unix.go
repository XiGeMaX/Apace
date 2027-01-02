//go:build unix

package runuser

import (
	"fmt"
	"os"
	"syscall"
)

// EnsureUnprivileged refuses to run an application entrypoint as root.
func EnsureUnprivileged(app string) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("%s must not run as root; start it as an unprivileged user", app)
	}
	return nil
}

// HardenUmask restricts newly created files and directories to the current user.
func HardenUmask() {
	syscall.Umask(0o077)
}
