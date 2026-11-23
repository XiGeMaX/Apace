package token

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const envName = "APACE_API_TOKEN"

func LoadOrCreate(path string) (string, string, error) {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value, "environment", nil
	}
	value, err := os.ReadFile(path)
	if err == nil && strings.TrimSpace(string(value)) != "" {
		return strings.TrimSpace(string(value)), "file", nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", "", fmt.Errorf("reading API token: %w", err)
	}
	generated, err := Generate()
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(path, []byte(generated+"\n"), 0o600); err != nil {
		return "", "", fmt.Errorf("writing API token: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil && os.PathSeparator == '/' {
		return "", "", fmt.Errorf("securing API token: %w", err)
	}
	return generated, "generated", nil
}

func Generate() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating API token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func Rotate(path string) (string, error) {
	value, err := Generate()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil && os.PathSeparator == '/' {
		return "", err
	}
	return value, nil
}

func Hash(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

func Equal(expectedHash [32]byte, value string) bool {
	actual := Hash(value)
	return subtle.ConstantTimeCompare(expectedHash[:], actual[:]) == 1
}

func Match(expected, presented string) bool {
	return Equal(Hash(expected), presented)
}

func Mask(value string) string {
	if len(value) <= 8 {
		return "••••••••"
	}
	return value[:4] + "••••" + value[len(value)-4:]
}
