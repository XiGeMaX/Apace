//go:build !darwin && !windows && !linux

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyPlatformOptions keeps non-targeted systems buildable.
func applyPlatformOptions(*application.Options) {}
