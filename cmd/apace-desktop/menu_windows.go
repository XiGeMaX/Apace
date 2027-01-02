//go:build windows

package main

// platformMenuEntries is the Windows profile: no global application menu and
// an explicit About item under Help.
func platformMenuEntries() []applicationMenuEntry {
	return applicationMenuEntries(platformMenuSpec{aboutInHelp: true})
}
