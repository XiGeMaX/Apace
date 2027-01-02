//go:build darwin

package main

// platformMenuEntries is the macOS profile: a standard application menu and an
// About item provided by the system application menu.
func platformMenuEntries() []applicationMenuEntry {
	return applicationMenuEntries(platformMenuSpec{appMenu: true})
}
