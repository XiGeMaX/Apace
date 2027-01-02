//go:build darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyPlatformOptions contains macOS-only window and application behavior.
func applyPlatformOptions(options *application.Options) {
	options.Mac.ApplicationShouldTerminateAfterLastWindowClosed = true
}
