package core

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func verifyCoreExecutable(parent context.Context, path string) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "version").CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message != "" {
			return fmt.Errorf("installed cloudflared cannot execute: %w: %s", err, message)
		}
		return fmt.Errorf("installed cloudflared cannot execute: %w", err)
	}
	return nil
}
