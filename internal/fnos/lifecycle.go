//go:build fnos

package fnos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type processRecord struct {
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
}

func Start(paths Paths) error {
	if err := os.MkdirAll(paths.PkgVar, 0o700); err != nil {
		return fmt.Errorf("creating fnOS runtime directory: %w", err)
	}
	if err := os.MkdirAll(paths.DataDirectory(), 0o700); err != nil {
		return fmt.Errorf("creating fnOS data directory: %w", err)
	}
	executable, err := currentExecutable()
	if err != nil {
		return err
	}
	if record, ok := readPID(paths.PIDPath()); ok && processMatches(record.PID, executable) {
		return nil
	}
	_ = os.Remove(paths.PIDPath())
	if err := removeSocket(paths.SocketPath()); err != nil {
		return fmt.Errorf("removing stale gateway socket: %w", err)
	}

	logFile, err := os.OpenFile(paths.LogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("opening application log: %w", err)
	}
	defer logFile.Close()
	nullInput, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer nullInput.Close()

	command := exec.Command(executable, "serve")
	command.Env = os.Environ()
	command.Stdin = nullInput
	command.Stdout = logFile
	command.Stderr = logFile
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return fmt.Errorf("starting fnOS service: %w", err)
	}
	pid := command.Process.Pid
	_ = command.Process.Release()
	if err := writePID(paths.PIDPath(), processRecord{
		PID:       pid,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		return fmt.Errorf("writing fnOS service PID: %w", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if healthCheck(paths.SocketPath()) == nil {
			return nil
		}
		if !processMatches(pid, executable) {
			_ = os.Remove(paths.PIDPath())
			return errors.New("fnOS service exited during startup; inspect the application log")
		}
		time.Sleep(250 * time.Millisecond)
	}
	_ = terminate(pid, executable, 2*time.Second)
	_ = os.Remove(paths.PIDPath())
	return errors.New("timed out waiting for the fnOS gateway socket; inspect the application log")
}

func Stop(paths Paths) error {
	executable, err := currentExecutable()
	if err != nil {
		return err
	}
	record, ok := readPID(paths.PIDPath())
	if !ok {
		if healthCheck(paths.SocketPath()) == nil {
			return errors.New("Apace fnOS service is reachable but its PID file is missing; refusing to remove the gateway socket")
		}
		return removeSocket(paths.SocketPath())
	}
	if !processAlive(record.PID) {
		_ = os.Remove(paths.PIDPath())
		return removeSocket(paths.SocketPath())
	}
	if !processMatches(record.PID, executable) {
		return fmt.Errorf("refusing to stop PID %d: it is not this Apace fnOS service", record.PID)
	}
	if err := terminate(record.PID, executable, 12*time.Second); err != nil {
		return err
	}
	_ = os.Remove(paths.PIDPath())
	return removeSocket(paths.SocketPath())
}

func Status(paths Paths) int {
	executable, err := currentExecutable()
	if err != nil {
		return 1
	}
	record, ok := readPID(paths.PIDPath())
	if !ok {
		return 3
	}
	if processMatches(record.PID, executable) {
		return 0
	}
	return 3
}

func currentExecutable() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locating fnOS executable: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("resolving fnOS executable: %w", err)
	}
	return resolved, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func processMatches(pid int, executable string) bool {
	if !processAlive(pid) {
		return false
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return false
	}
	exe = strings.TrimSuffix(exe, " (deleted)")
	if filepath.Clean(exe) != filepath.Clean(executable) {
		return false
	}
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return false
	}
	args := strings.Split(string(cmdline), "\x00")
	return len(args) > 1 && args[1] == "serve"
}

func terminate(pid int, executable string, timeout time.Duration) error {
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("stopping fnOS service PID %d: %w", pid, err)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processMatches(pid, executable) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	killDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(killDeadline) {
		if !processMatches(pid, executable) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("fnOS service PID %d did not stop", pid)
}

func healthCheck(socketPath string) error {
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		},
	}
	response, err := client.Get("http://apace" + GatewayPrefix + "/healthz")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned %d", response.StatusCode)
	}
	return nil
}

func readPID(path string) (processRecord, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return processRecord{}, false
	}
	var record processRecord
	if err := json.Unmarshal(data, &record); err != nil || record.PID <= 0 {
		return processRecord{}, false
	}
	return record, true
}

func writePID(path string, record processRecord) error {
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temporary, err := os.CreateTemp(filepath.Dir(path), ".apace.pid.*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	remove = false
	return nil
}
