package provider

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
	"golang.org/x/crypto/ssh"
)

type forwardedPortRequest struct {
	Address string
	Port    uint32
}

func TestSSHRunnerRequestsLocalhostRemoteForward(t *testing.T) {
	host, port, requests := startForwardTestServer(t)
	runner := SSHRunner{ProviderID: domain.ProviderServeo, Name: "Serveo"}
	session, err := runner.Start(context.Background(), StartRequest{
		Profile: domain.TunnelProfile{LocalURL: "http://127.0.0.1:8080"},
		Provider: domain.Provider{
			ID:      domain.ProviderServeo,
			SSHHost: host,
			SSHPort: port,
			SSHUser: "apace-test",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = session.Stop(ctx)
	}()

	select {
	case request := <-requests:
		if request.Address != "localhost" || request.Port != 80 {
			t.Fatalf(
				"remote forward request = %s:%d, want localhost:80",
				request.Address,
				request.Port,
			)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SSH server did not receive a tcpip-forward request")
	}

	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case event, ok := <-session.Events():
			if !ok {
				t.Fatal("SSH session ended before returning a public URL")
			}
			if event.Type == EventURL {
				if event.URL != "https://apace-test.serveo.net" {
					t.Fatalf("public URL = %q", event.URL)
				}
				return
			}
		case <-timeout.C:
			t.Fatal("SSH session did not return its public URL")
		}
	}
}

func TestSSHRunnerSupportsAnonymousKeyboardInteractiveAuth(t *testing.T) {
	host, port, requests := startKeyboardInteractiveForwardTestServer(t)
	runner := SSHRunner{ProviderID: domain.ProviderLocalhostRun, Name: "localhost.run"}
	session, err := runner.Start(context.Background(), StartRequest{
		Profile: domain.TunnelProfile{LocalURL: "http://127.0.0.1:8080"},
		Provider: domain.Provider{
			ID:      domain.ProviderLocalhostRun,
			SSHHost: host,
			SSHPort: port,
			SSHUser: "nokey",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = session.Stop(ctx)
	}()

	select {
	case <-requests:
	case <-time.After(2 * time.Second):
		t.Fatal("SSH server did not receive a tcpip-forward request")
	}
}

func startForwardTestServer(t *testing.T) (string, int, <-chan forwardedPortRequest) {
	t.Helper()
	return startForwardTestServerWithConfig(t, &ssh.ServerConfig{NoClientAuth: true})
}

func startKeyboardInteractiveForwardTestServer(t *testing.T) (string, int, <-chan forwardedPortRequest) {
	t.Helper()
	return startForwardTestServerWithConfig(t, &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(
			ssh.ConnMetadata,
			ssh.KeyboardInteractiveChallenge,
		) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil
		},
	})
}

func startForwardTestServerWithConfig(
	t *testing.T,
	config *ssh.ServerConfig,
) (string, int, <-chan forwardedPortRequest) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
	})
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	requests := make(chan forwardedPortRequest, 1)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go serveForwardTestConnection(conn, config, requests)
		}
	}()
	return host, port, requests
}

func serveForwardTestConnection(
	conn net.Conn,
	config *ssh.ServerConfig,
	requests chan<- forwardedPortRequest,
) {
	defer conn.Close()
	serverConn, channels, globalRequests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go serveForwardTestChannels(channels)
	for request := range globalRequests {
		if request.Type != "tcpip-forward" {
			_ = request.Reply(false, nil)
			continue
		}
		var payload forwardedPortRequest
		if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
			_ = request.Reply(false, nil)
			continue
		}
		select {
		case requests <- payload:
		default:
		}
		_ = request.Reply(true, nil)
	}
}

func serveForwardTestChannels(channels <-chan ssh.NewChannel) {
	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "session required")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer channel.Close()
			for request := range requests {
				switch request.Type {
				case "pty-req":
					_ = request.Reply(true, nil)
				case "shell":
					_ = request.Reply(true, nil)
					_, _ = channel.Write([]byte(
						"Forwarding HTTP traffic from https://apace-test.serveo.net\r\n",
					))
				default:
					_ = request.Reply(false, nil)
				}
			}
		}()
	}
}

// TestSSHRunnerAcceptsForwardedChannelWithPortInOriginAddress 回归：serveo 在
// forwarded-tcpip 的 OriginAddr 里带着 ":port"（实测 "35.79.67.226:33448"），
// x/crypto 自带的 (*ssh.Client).Listen 会用 netip.ParseAddr 解析失败并 Reject
// 通道，公网访问只能拿到 502。客户端必须容忍这种负载并把连接转给本地目标。
func TestSSHRunnerAcceptsForwardedChannelWithPortInOriginAddress(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = target.Close() })
	go func() {
		for {
			conn, acceptErr := target.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buffer := make([]byte, 1024)
				_, _ = conn.Read(buffer)
				_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhello"))
			}(conn)
		}
	}()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	serverConfig := &ssh.ServerConfig{NoClientAuth: true}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	responses := make(chan string, 1)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				serverConn, channels, globalRequests, handshakeErr := ssh.NewServerConn(conn, serverConfig)
				if handshakeErr != nil {
					return
				}
				defer serverConn.Close()
				go serveForwardTestChannels(channels)
				for request := range globalRequests {
					if request.Type != "tcpip-forward" {
						_ = request.Reply(false, nil)
						continue
					}
					_ = request.Reply(true, nil)
					go func() {
						payload := ssh.Marshal(&forwardedTCPIPPayload{
							Addr:       "localhost",
							Port:       80,
							OriginAddr: "203.0.113.5:44321",
							OriginPort: 80,
						})
						channel, requests, openErr := serverConn.OpenChannel("forwarded-tcpip", payload)
						if openErr != nil {
							responses <- "open: " + openErr.Error()
							return
						}
						go ssh.DiscardRequests(requests)
						_, _ = channel.Write([]byte("GET / HTTP/1.1\r\nHost: apace.test\r\n\r\n"))
						reply, _ := io.ReadAll(io.LimitReader(channel, 4096))
						_ = channel.Close()
						responses <- string(reply)
					}()
				}
			}(conn)
		}
	}()

	runner := SSHRunner{ProviderID: domain.ProviderServeo, Name: "Serveo"}
	session, err := runner.Start(context.Background(), StartRequest{
		Profile: domain.TunnelProfile{LocalURL: "http://" + target.Addr().String()},
		Provider: domain.Provider{
			ID:      domain.ProviderServeo,
			SSHHost: host,
			SSHPort: port,
			SSHUser: "apace-test",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = session.Stop(ctx)
	}()

	select {
	case response := <-responses:
		if !strings.Contains(response, "hello") {
			t.Fatalf("forwarded channel response = %q, want the local target body", response)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("forwarded-tcpip channel was not accepted by the client")
	}
}

func TestSSHRunnerConnectionPortsFallBackTo443(t *testing.T) {
	cases := []struct {
		provider domain.ProviderID
		port     int
		want     []int
	}{
		{domain.ProviderServeo, 22, []int{22, 443}},
		{domain.ProviderLocalhostRun, 22, []int{22, 443}},
		{domain.ProviderServeo, 2222, []int{2222}},
	}
	for _, testCase := range cases {
		got := SSHRunner{ProviderID: testCase.provider}.connectionPorts(testCase.port)
		if len(got) != len(testCase.want) {
			t.Fatalf("%s:%d ports = %v, want %v", testCase.provider, testCase.port, got, testCase.want)
		}
		for index := range got {
			if got[index] != testCase.want[index] {
				t.Fatalf("%s:%d ports = %v, want %v", testCase.provider, testCase.port, got, testCase.want)
			}
		}
	}
}
