//go:build windows

package main

import "testing"

func TestPlatformMenuEntriesWindows(t *testing.T) {
	assertApplicationMenu(t, platformMenuEntries(), false, true)
}
