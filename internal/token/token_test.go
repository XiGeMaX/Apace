package token

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	t.Parallel()

	const expected = "apace-secret-token"
	tests := []struct {
		name      string
		presented string
		want      bool
	}{
		{name: "exact token", presented: expected, want: true},
		{name: "wrong token", presented: "wrong", want: false},
		{name: "hashed token", presented: strings.Repeat("0", 64), want: false},
		{name: "empty token", presented: "", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := Match(expected, test.presented); got != test.want {
				t.Fatalf("Match() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestLoadOrCreate(t *testing.T) {
	t.Setenv(envName, "")
	t.Setenv(mcpEnvName, "")
	path := filepath.Join(t.TempDir(), "api-token")
	first, source, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if source != "generated" {
		t.Fatalf("source = %q, want generated", source)
	}
	if len(first) < 40 {
		t.Fatalf("generated token is too short: %d", len(first))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token mode = %o, want 600", info.Mode().Perm())
	}
	second, source, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if source != "file" || second != first {
		t.Fatalf("token did not persist: source=%q equal=%v", source, second == first)
	}
}

func TestLoadOrCreateMCPUsesIndependentEnvironment(t *testing.T) {
	t.Setenv(envName, "rest-token")
	t.Setenv(mcpEnvName, "mcp-token")

	path := filepath.Join(t.TempDir(), "mcp-token")
	value, source, err := LoadOrCreateMCP(path)
	if err != nil {
		t.Fatal(err)
	}
	if value != "mcp-token" || source != "environment" {
		t.Fatalf("MCP token = %q source=%q, want environment token", value, source)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("environment MCP token unexpectedly wrote a file: %v", err)
	}
}
