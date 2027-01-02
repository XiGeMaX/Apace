package main

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	appName              = "Apace Quick Tunnels"
	appDescription       = "Local-first temporary tunnel control plane"
	apaceProjectHomepage = "https://github.com/xigemax/apace"
)

type menuAction uint8

const (
	menuActionNone menuAction = iota
	menuActionShowAbout
	menuActionOpenProject
)

type applicationMenuEntry struct {
	label    string
	role     application.Role
	action   menuAction
	children []applicationMenuEntry
}

// platformMenuSpec describes the only menu traits that differ between OS
// profiles. Each OS file in this package selects its own spec with a build
// tag, so a macOS, Windows, or Linux menu change cannot leak into another
// platform's binary.
type platformMenuSpec struct {
	appMenu     bool
	aboutInHelp bool
}

func applicationMenuEntries(spec platformMenuSpec) []applicationMenuEntry {
	entries := make([]applicationMenuEntry, 0, 6)
	if spec.appMenu {
		entries = append(entries, applicationMenuEntry{role: application.AppMenu})
	}

	entries = append(entries,
		applicationMenuEntry{role: application.FileMenu},
		applicationMenuEntry{role: application.EditMenu},
		applicationMenuEntry{role: application.ViewMenu},
		applicationMenuEntry{role: application.WindowMenu},
	)

	helpItems := []applicationMenuEntry{
		{label: "Apace on GitHub", action: menuActionOpenProject},
	}
	if spec.aboutInHelp {
		helpItems = append([]applicationMenuEntry{
			{label: "About " + appName + "...", action: menuActionShowAbout},
		}, helpItems...)
	}
	entries = append(entries, applicationMenuEntry{label: "Help", children: helpItems})
	return entries
}

func installApplicationMenu(app *application.App) {
	menu := application.NewMenu()
	appendApplicationMenuEntries(menu, platformMenuEntries(), app)
	app.Menu.Set(menu)
}

func appendApplicationMenuEntries(menu *application.Menu, entries []applicationMenuEntry, app *application.App) {
	for _, entry := range entries {
		if entry.role != application.NoRole {
			menu.AddRole(entry.role)
			continue
		}
		if len(entry.children) > 0 {
			appendApplicationMenuEntries(menu.AddSubmenu(entry.label), entry.children, app)
			continue
		}

		item := menu.Add(entry.label)
		switch entry.action {
		case menuActionShowAbout:
			item.OnClick(func(*application.Context) {
				app.Menu.ShowAbout()
			})
		case menuActionOpenProject:
			item.OnClick(func(*application.Context) {
				if err := app.Browser.OpenURL(apaceProjectHomepage); err != nil {
					slog.Error("opening Apace project page failed", "error", err)
				}
			})
		}
	}
}
