package version

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRepositoryVersionIsConsistent(t *testing.T) {
	t.Parallel()

	versionPattern := `[0-9]+\.[0-9]+\.[0-9]+`
	if !regexp.MustCompile(`^` + versionPattern + `$`).MatchString(DefaultVersion) {
		t.Fatalf("DefaultVersion %q is not semantic versioning", DefaultVersion)
	}

	root := filepath.Join("..", "..")
	versionFile, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(versionFile)); got != DefaultVersion {
		t.Fatalf("VERSION = %q, want %q", got, DefaultVersion)
	}

	checks := map[string]string{
		".env.example":          `(?m)^APACE_VERSION=(` + versionPattern + `)$`,
		"Dockerfile":            `(?m)^ARG VERSION=(` + versionPattern + `)$`,
		"compose.yaml":          `(?m)^[ \t]+VERSION: \$\{APACE_VERSION:-(` + versionPattern + `)\}$`,
		"frontend/package.json": `"version": "(` + versionPattern + `)"`,
		"api/openapi.yaml":      `(?m)^  version: (` + versionPattern + `)$`,
	}

	for name, pattern := range checks {
		content, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if readErr != nil {
			t.Errorf("%s: %v", name, readErr)
			continue
		}
		match := regexp.MustCompile(pattern).FindStringSubmatch(string(content))
		if len(match) != 2 {
			t.Errorf("%s does not contain a parseable version", name)
			continue
		}
		if match[1] != DefaultVersion {
			t.Errorf("%s version = %q, want %q", name, match[1], DefaultVersion)
		}
	}
}

func TestDetailsAndDisplay(t *testing.T) {
	previousVersion, previousCommit, previousDate := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = previousVersion, previousCommit, previousDate
	})

	Version = "0.8.92"
	Commit = "9abcdef"
	Date = "2026-11-26T00:00:00Z"

	if got, want := Details(), "0.8.92, commit 9abcdef, built 2026-11-26T00:00:00Z"; got != want {
		t.Fatalf("Details() = %q, want %q", got, want)
	}
	if got, want := Display("apace-web"), "apace-web 0.8.92, commit 9abcdef, built 2026-11-26T00:00:00Z"; got != want {
		t.Fatalf("Display() = %q, want %q", got, want)
	}
}

func TestRequested(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"apace-web", "--version"},
		{"apace-web", "-version"},
	} {
		if !Requested(args) {
			t.Errorf("Requested(%v) = false", args)
		}
	}
	for _, args := range [][]string{
		{"apace-web"},
		{"apace-web", "--version", "extra"},
		{"apace-web", "version"},
	} {
		if Requested(args) {
			t.Errorf("Requested(%v) = true", args)
		}
	}
}
