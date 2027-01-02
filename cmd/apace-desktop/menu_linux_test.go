//go:build linux

package main

import "testing"

func TestPlatformMenuEntriesLinux(t *testing.T) {
	assertApplicationMenu(t, platformMenuEntries(), false, true)
}
