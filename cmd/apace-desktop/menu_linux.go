//go:build linux

package main

// platformMenuEntries is the Linux profile: no global application menu and an
// explicit About item under Help.
func platformMenuEntries() []applicationMenuEntry {
	return applicationMenuEntries(platformMenuSpec{aboutInHelp: true})
}
