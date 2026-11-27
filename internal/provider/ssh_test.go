package provider

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strconv"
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
