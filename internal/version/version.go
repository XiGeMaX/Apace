package version

import (
	"fmt"
	"strings"
)

const DefaultVersion = "0.8.92"

var (
	Version = DefaultVersion
	Commit  = "unknown"
	Date    = "unknown"
)

func String() string {
	return Version
}

func Details() string {
	parts := []string{Version}
	if value := strings.TrimSpace(Commit); value != "" && value != "unknown" {
		parts = append(parts, "commit "+value)
	}
	if value := strings.TrimSpace(Date); value != "" && value != "unknown" {
		parts = append(parts, "built "+value)
	}
	return strings.Join(parts, ", ")
}

func Display(program string) string {
	return fmt.Sprintf("%s %s", program, Details())
}

func Requested(args []string) bool {
	if len(args) != 2 {
		return false
	}
	return args[1] == "--version" || args[1] == "-version"
}
