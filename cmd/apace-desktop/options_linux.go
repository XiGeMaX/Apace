//go:build linux

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyPlatformOptions is the Linux profile hook. Linux-only Wails options
// belong in this file and do not compile into the macOS or Windows binaries.
func applyPlatformOptions(*application.Options) {}
