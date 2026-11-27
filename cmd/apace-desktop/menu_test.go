package main

import (
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestApplicationMenuEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		goos          string
		wantAppMenu   bool
		wantHelpAbout bool
	}{
		{name: "macOS", goos: "darwin", wantAppMenu: true},
		{name: "Windows", goos: "windows", wantHelpAbout: true},
		{name: "Linux", goos: "linux", wantHelpAbout: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			entries := applicationMenuEntries(tt.goos)
			if got := menuRoleCount(entries, application.AppMenu) > 0; got != tt.wantAppMenu {
				t.Fatalf("AppMenu present = %t, want %t", got, tt.wantAppMenu)
			}
			if got := menuRoleCount(entries, application.FileMenu); got != 1 {
				t.Fatalf("FileMenu count = %d, want 1", got)
			}
			if got := menuRoleCount(entries, application.EditMenu); got != 1 {
				t.Fatalf("EditMenu count = %d, want 1", got)
			}
			if got := menuRoleCount(entries, application.ViewMenu); got != 1 {
				t.Fatalf("ViewMenu count = %d, want 1", got)
			}
			if got := menuRoleCount(entries, application.WindowMenu); got != 1 {
				t.Fatalf("WindowMenu count = %d, want 1", got)
			}
			if got := menuRoleCount(entries, application.HelpMenu); got != 0 {
				t.Fatalf("HelpMenu count = %d, want 0 to avoid Wails default help", got)
			}

			help := findMenuEntry(entries, "Help")
			if help == nil {
				t.Fatal("Help menu is missing")
			}
			if help.role != application.NoRole || len(help.children) == 0 {
				t.Fatalf("Help must be a custom submenu, got role %d with %d children", help.role, len(help.children))
			}
			if got := menuActionCount(help.children, menuActionShowAbout) > 0; got != tt.wantHelpAbout {
				t.Fatalf("Help About present = %t, want %t", got, tt.wantHelpAbout)
			}
			if got := menuActionCount(help.children, menuActionOpenProject); got != 1 {
				t.Fatalf("project link count = %d, want 1", got)
			}
			if !strings.HasPrefix(apaceProjectHomepage, "https://github.com/xigemax/apace") {
				t.Fatalf("project link = %q, want the Apace GitHub repository", apaceProjectHomepage)
			}
		})
	}
}

func menuRoleCount(entries []applicationMenuEntry, role application.Role) int {
	count := 0
	for _, entry := range entries {
		if entry.role == role {
			count++
		}
		count += menuRoleCount(entry.children, role)
	}
	return count
}

func menuActionCount(entries []applicationMenuEntry, action menuAction) int {
	count := 0
	for _, entry := range entries {
		if entry.action == action {
			count++
		}
		count += menuActionCount(entry.children, action)
	}
	return count
}

func findMenuEntry(entries []applicationMenuEntry, label string) *applicationMenuEntry {
	for i := range entries {
		entry := &entries[i]
		if entry.label == label {
			return entry
		}
		if found := findMenuEntry(entry.children, label); found != nil {
			return found
		}
	}
	return nil
}
