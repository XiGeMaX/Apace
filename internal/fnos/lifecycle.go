//go:build fnos

package fnos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/xigemax/apace/internal/runuser"
)

const procRoot = "/proc"

type processRecord struct {
	PID        int    `json:"pid"`
	StartedAt  string `json:"startedAt"`
	StartTicks uint64 `json:"startTicks,omitempty"`
	Binary     string `json:"binary,omitempty"`
}

type processIdentity struct {
	PID        int
	UID        uint32
	State      byte
	StartTicks uint64
	Executable string
	Args       []string
}

func Start(paths Paths) error {
	if err := runuser.EnsureUnprivileged("apace-fnos"); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.PkgVar, 0o700); err != nil {
		return fmt.Errorf("creating fnOS runtime directory: %w", err)
	}
	if err := os.MkdirAll(paths.DataDirectory(), 0o700); err != nil {
		return fmt.Errorf("creating fnOS data directory: %w", err)
	}
	unlock, err := lockLifecycle(paths)
	if err != nil {
		return err
	}
	defer unlock()

	executable, err := currentExecutable()
	if err != nil {
		return err
	}
	socketInfo := socketFileInfo(paths.SocketPath())
	defer socketInfo.Close()
	healthyPID := 0
	var healthyRecord processRecord
	if record, ok := readPID(paths.PIDPath()); ok && processMatches(record, executable) {
		healthyPID = record.PID
		healthyRecord = record
	}
	processes, err := findServiceProcesses(executable)
	if err != nil {
		return fmt.Errorf("scanning existing fnOS service processes: %w", err)
	}
	for _, process := range processes {
		if process.PID == os.Getpid() || process.PID == healthyPID {
			continue
		}
		if err := terminate(process.PID, executable, process.StartTicks, 12*time.Second); err != nil {
			return fmt.Errorf("stopping stale fnOS service PID %d: %w", process.PID, err)
		}
	}
	if healthyPID != 0 {
		if healthCheck(paths.SocketPath()) == nil {
			return nil
		}
		if err := terminate(
			healthyPID,
			executable,
			healthyRecord.StartTicks,
			12*time.Second,
		); err != nil {
			return fmt.Errorf("stopping unhealthy fnOS service: %w", err)
		}
	}
	if healthCheck(paths.SocketPath()) == nil {
		return errors.New("fnOS gateway socket is reachable but no matching service process could be identified; refusing to replace it")
	}
	_ = os.Remove(paths.PIDPath())
	if err := removeSocketIfUnchanged(paths.SocketPath(), socketInfo); err != nil {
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
	startTicks, err := processStartTicks(pid)
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Process.Release()
		return fmt.Errorf("reading started fnOS service identity: %w", err)
	}
	_ = command.Process.Release()
	if err := writePID(paths.PIDPath(), processRecord{
		PID:        pid,
		StartedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		StartTicks: startTicks,
		Binary:     filepath.Base(executable),
	}); err != nil {
		_ = terminate(pid, executable, startTicks, 2*time.Second)
		return fmt.Errorf("writing fnOS service PID: %w", err)
	}

	record, _ := readPID(paths.PIDPath())
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if healthCheck(paths.SocketPath()) == nil {
			return nil
		}
		if !processMatches(record, executable) {
			_ = os.Remove(paths.PIDPath())
			return errors.New("fnOS service exited during startup; inspect the application log")
		}
		time.Sleep(250 * time.Millisecond)
	}
	_ = terminate(pid, executable, record.StartTicks, 2*time.Second)
	_ = os.Remove(paths.PIDPath())
	return errors.New("timed out waiting for the fnOS gateway socket; inspect the application log")
}

func Stop(paths Paths) error {
	if err := os.MkdirAll(paths.PkgVar, 0o700); err != nil {
		return fmt.Errorf("creating fnOS runtime directory: %w", err)
	}
	unlock, err := lockLifecycle(paths)
	if err != nil {
		return err
	}
	defer unlock()

	executable, err := currentExecutable()
	if err != nil {
		return err
	}
	socketInfo := socketFileInfo(paths.SocketPath())
	defer socketInfo.Close()
	candidates := make(map[int]uint64)
	record, ok := readPID(paths.PIDPath())
	if ok && processMatches(record, executable) {
		candidates[record.PID] = record.StartTicks
	}
	processes, err := findServiceProcesses(executable)
	if err != nil {
		return fmt.Errorf("scanning fnOS service processes: %w", err)
	}
	for _, process := range processes {
		candidates[process.PID] = process.StartTicks
	}
	if len(candidates) == 0 {
		if ok && processAlive(record.PID) && !processMatches(record, executable) {
			_ = os.Remove(paths.PIDPath())
		}
		if healthCheck(paths.SocketPath()) == nil {
			return errors.New("Apace fnOS service is reachable but no matching process could be identified; refusing to remove the gateway socket")
		}
		_ = os.Remove(paths.PIDPath())
		_ = removeSocketIfUnchanged(paths.SocketPath(), socketInfo)
		return nil
	}
	for pid, startTicks := range candidates {
		if err := terminate(pid, executable, startTicks, 12*time.Second); err != nil {
			return err
		}
	}
	if healthCheck(paths.SocketPath()) == nil {
		return errors.New("Apace fnOS service is still reachable after stopping matching processes; refusing to remove the gateway socket")
	}
	_ = os.Remove(paths.PIDPath())
	_ = removeSocketIfUnchanged(paths.SocketPath(), socketInfo)
	return nil
}

func Status(paths Paths) int {
	executable, err := currentExecutable()
	if err != nil {
		return 1
	}
	record, ok := readPID(paths.PIDPath())
	if ok && processMatches(record, executable) {
		return 0
	}
	processes, err := findServiceProcesses(executable)
	if err == nil && len(processes) > 0 {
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

func processMatches(record processRecord, executable string) bool {
	identity, err := readProcessIdentity(record.PID)
	if err != nil || !isServiceIdentity(identity, executable) {
		return false
	}
	if record.StartTicks != 0 && identity.StartTicks != record.StartTicks {
		return false
	}
	if record.Binary != "" {
		name := filepath.Base(strings.TrimSuffix(identity.Args[0], " (deleted)"))
		if name != record.Binary {
			return false
		}
	}
	return true
}

func readProcessIdentity(pid int) (processIdentity, error) {
	directory := filepath.Join(procRoot, strconv.Itoa(pid))
	info, err := os.Stat(directory)
	if err != nil {
		return processIdentity{}, err
	}
	statInfo, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return processIdentity{}, errors.New("process directory has no Unix owner")
	}
	statData, err := os.ReadFile(filepath.Join(directory, "stat"))
	if err != nil {
		return processIdentity{}, err
	}
	state, startTicks, err := parseProcessStat(statData)
	if err != nil {
		return processIdentity{}, err
	}
	cmdline, err := os.ReadFile(filepath.Join(directory, "cmdline"))
	if err != nil {
		return processIdentity{}, err
	}
	args := decodeProcessArgs(cmdline)
	executable, _ := os.Readlink(filepath.Join(directory, "exe"))
	return processIdentity{
		PID:        pid,
		UID:        statInfo.Uid,
		State:      state,
		StartTicks: startTicks,
		Executable: strings.TrimSuffix(executable, " (deleted)"),
		Args:       args,
	}, nil
}

func processStartTicks(pid int) (uint64, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, err
	}
	_, ticks, err := parseProcessStat(data)
	return ticks, err
}

func parseProcessStat(data []byte) (byte, uint64, error) {
	end := bytes.LastIndexByte(data, ')')
	if end < 0 || end+2 >= len(data) {
		return 0, 0, errors.New("malformed process stat")
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) <= 19 || len(fields[0]) != 1 {
		return 0, 0, errors.New("incomplete process stat")
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parsing process start time: %w", err)
	}
	return fields[0][0], ticks, nil
}

func decodeProcessArgs(data []byte) []string {
	parts := bytes.Split(data, []byte{0})
	for len(parts) > 0 && len(parts[len(parts)-1]) == 0 {
		parts = parts[:len(parts)-1]
	}
	args := make([]string, 0, len(parts))
	for _, part := range parts {
		args = append(args, string(part))
	}
	return args
}

func isServiceIdentity(identity processIdentity, executable string) bool {
	if identity.State == 'Z' || identity.State == 'X' || !processOwnerAllowed(identity.UID) {
		return false
	}
	if len(identity.Args) != 2 || identity.Args[1] != "serve" {
		return false
	}
	name := filepath.Base(strings.TrimSuffix(identity.Args[0], " (deleted)"))
	return name == filepath.Base(executable) || name == "apace-fnos-x86" || name == "apace-fnos-arm"
}

func processOwnerAllowed(uid uint32) bool {
	expected, ok := serviceOwnerUID()
	return ok && uid == expected
}

func serviceOwnerUID() (uint32, bool) {
	if raw := strings.TrimSpace(os.Getenv("TRIM_UID")); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || parsed == 0 {
			return 0, false
		}
		return uint32(parsed), true
	}
	if current := os.Geteuid(); current != 0 {
		return uint32(current), true
	}
	for _, name := range []string{os.Getenv("TRIM_RUN_USERNAME"), os.Getenv("TRIM_USERNAME")} {
		name = strings.TrimSpace(name)
		if name == "" || name == "root" {
			continue
		}
		account, err := user.Lookup(name)
		if err != nil {
			continue
		}
		parsed, err := strconv.ParseUint(account.Uid, 10, 32)
		if err != nil || parsed == 0 {
			continue
		}
		return uint32(parsed), true
	}
	return 0, false
}

func findServiceProcesses(executable string) ([]processIdentity, error) {
	entries, err := os.ReadDir(procRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	processes := make([]processIdentity, 0, 1)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || pid == os.Getpid() {
			continue
		}
		identity, err := readProcessIdentity(pid)
		if err == nil && isServiceIdentity(identity, executable) {
			processes = append(processes, identity)
		}
	}
	return processes, nil
}

func terminate(pid int, executable string, startTicks uint64, timeout time.Duration) error {
	if !processMatches(processRecord{PID: pid, StartTicks: startTicks}, executable) {
		return nil
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("stopping fnOS service PID %d: %w", pid, err)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processMatches(processRecord{PID: pid, StartTicks: startTicks}, executable) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	killDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(killDeadline) {
		if !processMatches(processRecord{PID: pid, StartTicks: startTicks}, executable) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("fnOS service PID %d did not stop", pid)
}

func lockLifecycle(paths Paths) (func(), error) {
	file, err := openLifecycleLock(paths.PkgVar)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("locking fnOS lifecycle: %w", err)
	}
	if os.Geteuid() == 0 {
		if uid, ok := serviceOwnerUID(); ok {
			info, statErr := file.Stat()
			if statErr != nil {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
				return nil, fmt.Errorf("inspecting fnOS lifecycle lock ownership: %w", statErr)
			}
			if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uid {
				if err := file.Chown(int(uid), -1); err != nil {
					_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
					_ = file.Close()
					return nil, fmt.Errorf("assigning fnOS lifecycle lock ownership: %w", err)
				}
			}
		}
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}

func openLifecycleLock(directory string) (*os.File, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, fmt.Errorf("opening fnOS runtime directory: %w", err)
	}
	defer root.Close()

	file, err := root.OpenFile(".lifecycle.lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening fnOS lifecycle lock: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("inspecting fnOS lifecycle lock: %w", err)
	}
	current, err := root.Lstat(".lifecycle.lock")
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("verifying fnOS lifecycle lock: %w", err)
	}
	if current.Mode()&os.ModeSymlink != 0 || !os.SameFile(info, current) || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, errors.New("fnOS lifecycle lock must be a regular file")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink != 1 {
		_ = file.Close()
		return nil, errors.New("fnOS lifecycle lock must not be hard-linked")
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("securing fnOS lifecycle lock: %w", err)
	}
	return file, nil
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
