//go:build darwin

package main

import "testing"

func TestPlatformMenuEntriesDarwin(t *testing.T) {
	assertApplicationMenu(t, platformMenuEntries(), true, false)
}
