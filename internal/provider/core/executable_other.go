//go:build !windows

package core

// executableName is the cloudflared binary name on macOS, Linux, and Unix.
func executableName() string {
	return "cloudflared"
}
