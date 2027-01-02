//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyPlatformOptions is the Windows profile hook. Windows-only Wails options
// belong in this file and do not compile into the macOS or Linux binaries.
func applyPlatformOptions(*application.Options) {}
