//go:build !darwin && !windows && !linux

package main

// platformMenuEntries keeps non-targeted systems buildable with the same
// explicit Help menu, without sharing the macOS, Windows, or Linux files.
func platformMenuEntries() []applicationMenuEntry {
	return applicationMenuEntries(platformMenuSpec{aboutInHelp: true})
}
