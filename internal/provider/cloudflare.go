package provider

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

var quickTunnelURL = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

type Cloudflare struct{}

func (Cloudflare) ID() domain.ProviderID {
	return domain.ProviderCloudflare
}

func (Cloudflare) Check(ctx context.Context, config domain.Provider) (domain.CoreStatus, error) {
	status := domain.CoreStatus{
		ProviderID: domain.ProviderCloudflare,
		Mode:       config.CoreMode,
		Path:       config.CorePath,
		Version:    config.CoreVersion,
		SHA256:     config.CoreSHA256,
		CheckedAt:  time.Now().UTC(),
	}
	path := strings.TrimSpace(config.CorePath)
	if path == "" {
		found, err := exec.LookPath("cloudflared")
		if err != nil {
			status.Message = "cloudflared is not installed"
			return status, nil
		}
		path = found
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(cmdCtx, path, "version").CombinedOutput()
	if err != nil {
		status.Message = strings.TrimSpace(string(output))
		if status.Message == "" {
			status.Message = err.Error()
		}
		return status, nil
	}
	status.Available = true
	status.Path = path
	status.Version = firstLine(string(output))
	status.Message = "cloudflared is available"
	return status, nil
}

func (Cloudflare) Start(ctx context.Context, request StartRequest) (Session, error) {
	path := strings.TrimSpace(request.Provider.CorePath)
	if path == "" {
		found, err := exec.LookPath("cloudflared")
		if err != nil {
			return nil, fmt.Errorf("cloudflared is not installed")
		}
		path = found
	}
	s := newSession(ctx)
	command := exec.CommandContext(s.ctx, path, "tunnel", "--url", request.Profile.LocalURL, "--no-autoupdate")
	reader, writer := io.Pipe()
	command.Stdout = writer
	command.Stderr = writer
	if err := command.Start(); err != nil {
		_ = writer.Close()
		s.finish()
		return nil, fmt.Errorf("starting cloudflared: %w", err)
	}
	s.setStopFunc(func() {
		if command.Process != nil {
			_ = command.Process.Kill()
		}
	})
	s.log("INFO", "cloudflared started")

	var urlOnce sync.Once
	if !s.addWorker() {
		s.finish()
		return nil, fmt.Errorf("cloudflared session could not start")
	}
	go func() {
		defer s.wg.Done()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 0, 4096), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			if match := quickTunnelURL.FindString(line); match != "" {
				urlOnce.Do(func() {
					s.emit(Event{Type: EventURL, URL: match})
				})
			}
			s.log(levelForLine(line), line)
		}
		_ = writer.Close()
	}()
	if !s.addWorker() {
		s.finish()
		return nil, fmt.Errorf("cloudflared session could not start")
	}
	go func() {
		err := command.Wait()
		if err != nil && !errors.Is(s.ctx.Err(), context.Canceled) {
			s.emit(Event{Type: EventError, Error: fmt.Sprintf("cloudflared exited: %v", err)})
		}
		s.emit(Event{Type: EventExited, Error: errString(err)})
		s.wg.Done()
		s.finish()
	}()
	return s, nil
}

func levelForLine(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "error"), strings.Contains(lower, "failed"):
		return "ERROR"
	case strings.Contains(lower, "warn"):
		return "WARN"
	default:
		return "INFO"
	}
}

func firstLine(value string) string {
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		return strings.TrimSpace(value[:index])
	}
	return strings.TrimSpace(value)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
