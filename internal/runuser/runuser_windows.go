//go:build windows

package runuser

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// EnsureUnprivileged refuses to run an application entrypoint with an elevated token.
func EnsureUnprivileged(app string) error {
	if windows.GetCurrentProcessToken().IsElevated() {
		return fmt.Errorf("%s must not run elevated; start it as a standard user", app)
	}
	return nil
}

// HardenUmask is a no-op on Windows; private files rely on user-profile ACLs.
func HardenUmask() {}
