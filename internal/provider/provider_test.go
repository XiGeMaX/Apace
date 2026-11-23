package provider

import (
	"context"
	"testing"
	"time"
)

func TestTargetAddress(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		raw    string
		want   target
		hasErr bool
	}{
		{name: "http default port", raw: "http://127.0.0.1:8080", want: target{Host: "127.0.0.1", Port: "8080", ServerName: "127.0.0.1"}},
		{name: "https default port", raw: "https://localhost", want: target{Host: "localhost", Port: "443", UseTLS: true, ServerName: "localhost"}},
		{name: "invalid scheme", raw: "ftp://localhost", hasErr: true},
		{name: "missing host", raw: "http:///path", hasErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := targetAddress(test.raw)
			if test.hasErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("targetAddress(%q) = %+v, want %+v", test.raw, got, test.want)
			}
		})
	}
}

func TestSSHURLParser(t *testing.T) {
	t.Parallel()
	input := []byte("Forwarding HTTP traffic from https://apace-demo.serveo.net\n")
	if match := sshURL.Find(input); string(match) != "https://apace-demo.serveo.net" {
		t.Fatalf("parsed URL = %q", match)
	}
}

func TestSessionStopIsRaceSafe(t *testing.T) {
	session := newSession(context.Background())
	if !session.addWorker() {
		t.Fatal("could not add worker")
	}
	go func() {
		defer session.wg.Done()
		for {
			select {
			case <-session.ctx.Done():
				return
			default:
				session.emit(Event{Type: EventLog, Message: "tick"})
			}
		}
	}()
	go func() {
		session.finish()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	for range session.Events() {
	}
}

func TestQuickTunnelURL(t *testing.T) {
	t.Parallel()
	cases := []string{
		"https://alpha-demo.trycloudflare.com",
		"https://123abc.trycloudflare.com",
	}
	for _, value := range cases {
		if !quickTunnelURL.MatchString(value) {
			t.Fatalf("quick tunnel URL did not match: %s", value)
		}
	}
}
