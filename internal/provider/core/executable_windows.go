//go:build windows

package core

// executableName is the Windows cloudflared binary name.
func executableName() string {
	return "cloudflared.exe"
}
