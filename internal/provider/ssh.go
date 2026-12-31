package provider

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xigemax/apace/internal/domain"
	"golang.org/x/crypto/ssh"
)

var sshURL = regexp.MustCompile(`https://[A-Za-z0-9.-]+(?::\d+)?(?:/[^\s]*)?`)

const sshRemoteForwardAddress = "localhost:80"

// tcpipForwardRequest 是 RFC 4254 §7.1 的 tcpip-forward 全局请求负载。
type tcpipForwardRequest struct {
	Addr string
	Port uint32
}

// forwardedTCPIPPayload 是 RFC 4254 §7.2 的 forwarded-tcpip 通道负载。
type forwardedTCPIPPayload struct {
	Addr       string
	Port       uint32
	OriginAddr string
	OriginPort uint32
}

type SSHRunner struct {
	ProviderID domain.ProviderID
	Name       string
}

func (s SSHRunner) ID() domain.ProviderID {
	return s.ProviderID
}

func (s SSHRunner) Check(ctx context.Context, config domain.Provider) (domain.CoreStatus, error) {
	status := domain.CoreStatus{
		ProviderID: s.ProviderID,
		Mode:       domain.CoreModeBuiltin,
		Version:    "builtin",
		CheckedAt:  time.Now().UTC(),
	}
	host := config.SSHHost
	port := config.SSHPort
	if host == "" {
		status.Message = "SSH host is not configured"
		return status, nil
	}
	if port == 0 {
		port = 22
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	var connectErrors []error
	for _, candidatePort := range s.connectionPorts(port) {
		conn, err := dialer.DialContext(
			ctx,
			"tcp",
			net.JoinHostPort(host, strconv.Itoa(candidatePort)),
		)
		if err != nil {
			connectErrors = append(connectErrors, err)
			continue
		}
		_ = conn.Close()
		status.Available = true
		status.Message = "SSH endpoint is reachable"
		return status, nil
	}
	if err := errors.Join(connectErrors...); err != nil {
		status.Message = err.Error()
	} else {
		status.Message = "SSH endpoint is unreachable"
	}
	return status, nil
}

func (s SSHRunner) Start(ctx context.Context, request StartRequest) (Session, error) {
	host := strings.TrimSpace(request.Provider.SSHHost)
	port := request.Provider.SSHPort
	if host == "" {
		return nil, fmt.Errorf("%s SSH host is empty", s.Name)
	}
	if port == 0 {
		port = 22
	}
	local, err := targetAddress(request.Profile.LocalURL)
	if err != nil {
		return nil, err
	}
	session := newSession(ctx)
	config := &ssh.ClientConfig{
		User:    request.Provider.SSHUser,
		Timeout: 15 * time.Second,
		// Serveo and localhost.run accept anonymous sessions through
		// keyboard-interactive authentication with no credentials.
		Auth: []ssh.AuthMethod{
			ssh.KeyboardInteractive(func(
				_ string,
				_ string,
				questions []string,
				_ []bool,
			) ([]string, error) {
				return make([]string, len(questions)), nil
			}),
		},
	}
	if config.User == "" {
		config.User = "apace"
	}
	client, err := s.connect(session, host, port, config, request.VerifyHostKey)
	if err != nil {
		session.finish()
		return nil, err
	}
	session.log("INFO", "SSH connected")

	// 不用 (*ssh.Client).Listen：它把 forwarded-tcpip 的来源地址按 RFC 用
	// netip.ParseAddr 严格解析，而 serveo 会在 OriginAddr 里带上端口
	// （实测 "35.79.67.226:33448"，OriginPort 另有 80），x/crypto 于是直接
	// Reject 通道，公网访问只拿到 502。这里自行发 tcpip-forward，并接管
	// forwarded-tcpip 通道，对来源地址宽松解析（仅用于日志）。
	forwards := client.HandleChannelOpen("forwarded-tcpip")
	if forwards == nil {
		_ = client.Close()
		session.finish()
		return nil, fmt.Errorf("requesting remote forward: forwarded-tcpip channel already handled")
	}
	ok, _, err := client.SendRequest(
		"tcpip-forward",
		true,
		ssh.Marshal(&tcpipForwardRequest{Addr: "localhost", Port: 80}),
	)
	if err != nil {
		_ = client.Close()
		session.finish()
		return nil, fmt.Errorf("requesting remote forward: %w", err)
	}
	if !ok {
		_ = client.Close()
		session.finish()
		return nil, fmt.Errorf("requesting remote forward: tcpip-forward request denied by peer")
	}
	session.setStopFunc(func() {
		_ = client.Close()
	})
	session.log("INFO", "SSH remote forwarding created at "+sshRemoteForwardAddress)

	if !session.addWorker() {
		_ = client.Close()
		session.finish()
		return nil, fmt.Errorf("SSH session could not start")
	}
	go func() {
		defer session.wg.Done()
		s.readBanner(session, client)
	}()
	if !session.addWorker() {
		_ = client.Close()
		session.finish()
		return nil, fmt.Errorf("SSH session could not start")
	}
	go func() {
		s.acceptForwarded(session, forwards, local)
		_ = client.Close()
		session.wg.Done()
		session.finish()
	}()
	return session, nil
}

func (s SSHRunner) connect(
	session *session,
	host string,
	port int,
	config *ssh.ClientConfig,
	verify HostKeyVerifier,
) (*ssh.Client, error) {
	var connectErrors []error
	dialer := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	for _, candidatePort := range s.connectionPorts(port) {
		address := net.JoinHostPort(host, strconv.Itoa(candidatePort))
		session.log("INFO", fmt.Sprintf("Connecting to %s", address))
		conn, err := dialer.DialContext(session.ctx, "tcp", address)
		if err != nil {
			connectErrors = append(connectErrors, fmt.Errorf("%s: %w", address, err))
			continue
		}
		candidateConfig := *config
		candidateConfig.HostKeyCallback = hostKeyCallback(host, candidatePort, verify)
		clientConn, channels, requests, err := ssh.NewClientConn(conn, address, &candidateConfig)
		if err != nil {
			_ = conn.Close()
			if errors.Is(err, domain.ErrHostKeyMismatch) {
				return nil, fmt.Errorf("SSH handshake: %w", err)
			}
			connectErrors = append(connectErrors, fmt.Errorf("%s: %w", address, err))
			continue
		}
		return ssh.NewClient(clientConn, channels, requests), nil
	}
	return nil, fmt.Errorf("connecting to %s: %w", host, errors.Join(connectErrors...))
}

func (s SSHRunner) connectionPorts(port int) []int {
	ports := []int{port}
	// serveo.net 与 localhost.run 都在 443 端口提供 SSH；默认端口 22 被网络
	// 屏蔽时自动回退到 443，否则用户只能看到连接超时。
	if port == 22 {
		switch s.ProviderID {
		case domain.ProviderServeo, domain.ProviderLocalhostRun:
			ports = append(ports, 443)
		}
	}
	return ports
}

func (s SSHRunner) readBanner(session *session, client *ssh.Client) {
	sshSession, err := client.NewSession()
	if err != nil {
		session.log("WARN", "Could not read the server link output: "+err.Error())
		return
	}
	defer sshSession.Close()
	stdout, _ := sshSession.StdoutPipe()
	stderr, _ := sshSession.StderrPipe()
	_ = sshSession.RequestPty("xterm-256color", 40, 120, ssh.TerminalModes{})
	if err := sshSession.Shell(); err != nil {
		session.log("WARN", "Could not start the SSH session: "+err.Error())
		return
	}
	lines := make(chan string, 16)
	go scanSSHLines(session.ctx, stdout, lines)
	go scanSSHLines(session.ctx, stderr, lines)
	timeout := time.NewTimer(30 * time.Second)
	defer timeout.Stop()
	var found bool
	for !found {
		select {
		case <-session.ctx.Done():
			return
		case <-timeout.C:
			session.emit(Event{Type: EventError, Error: "SSH server did not return a public link within 30 seconds"})
			return
		case line := <-lines:
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			session.log("INFO", line)
			if match := sshURL.FindString(line); match != "" {
				found = true
				session.emit(Event{Type: EventURL, URL: strings.TrimRight(match, ".,)")})
			}
		}
	}
	_ = sshSession.Wait()
}

func (s SSHRunner) acceptForwarded(session *session, forwards <-chan ssh.NewChannel, local target) {
	for newChannel := range forwards {
		if newChannel.ChannelType() != "forwarded-tcpip" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "forwarded-tcpip required")
			continue
		}
		var payload forwardedTCPIPPayload
		if err := ssh.Unmarshal(newChannel.ExtraData(), &payload); err != nil {
			_ = newChannel.Reject(ssh.ConnectionFailed, "could not parse forwarded-tcpip payload: "+err.Error())
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			session.log("WARN", "Could not accept forwarded connection: "+err.Error())
			continue
		}
		go ssh.DiscardRequests(requests)
		if !session.addWorker() {
			_ = channel.Close()
			return
		}
		go func() {
			defer session.wg.Done()
			defer channel.Close()
			localConn, err := local.dial(session.ctx)
			if err != nil {
				session.log("WARN", "Local target is unreachable: "+err.Error())
				return
			}
			defer localConn.Close()
			done := make(chan struct{}, 2)
			go func() {
				_, _ = io.Copy(localConn, channel)
				done <- struct{}{}
			}()
			go func() {
				_, _ = io.Copy(channel, localConn)
				done <- struct{}{}
			}()
			<-done
		}()
	}
	if session.ctx.Err() == nil {
		session.emit(Event{Type: EventError, Error: "SSH forwarding connection ended"})
	}
}

func hostKeyCallback(host string, port int, verify HostKeyVerifier) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if verify == nil {
			return nil
		}
		if err := verify(host, port, fingerprint); err != nil {
			return err
		}
		return nil
	}
}

func scanSSHLines(ctx context.Context, reader io.Reader, lines chan<- string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 4096), 1024*1024)
	for scanner.Scan() {
		select {
		case lines <- scanner.Text():
		case <-ctx.Done():
			return
		}
	}
}
