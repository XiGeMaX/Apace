package health

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type rewriteTransport struct {
	base http.RoundTripper
	url  string
}

func (transport rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = strings.TrimPrefix(transport.url, "http://")
	return transport.base.RoundTrip(clone)
}

func TestCheckerCheck(t *testing.T) {
	t.Parallel()

	target := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/ready" {
				http.NotFound(writer, request)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
		}),
	}
	listener := newLocalListener(t)
	go func() {
		_ = target.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = target.Close()
	})

	base := &http.Transport{}
	t.Cleanup(base.CloseIdleConnections)
	checker := Checker{
		Client: &http.Client{
			Timeout:   time.Second,
			Transport: rewriteTransport{base: base, url: "http://" + listener.Addr().String()},
		},
	}
	snapshot := checker.Check(
		context.Background(),
		"http://127.0.0.1:1",
		"https://apace-demo.loca.lt",
		"/ready",
		http.StatusOK,
		http.StatusNoContent,
	)
	if !snapshot.LocalReachable || !snapshot.PublicReachable {
		t.Fatalf("expected both probes to pass, got %+v", snapshot)
	}
	if snapshot.State != domain.HealthHealthy || snapshot.Score < 85 {
		t.Fatalf("health = %s/%d, want HEALTHY/85+", snapshot.State, snapshot.Score)
	}
}

func TestAllowedPublicURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "cloudflare", url: "https://demo.trycloudflare.com", want: true},
		{name: "localtunnel", url: "https://demo.loca.lt", want: true},
		{name: "serveo", url: "https://demo.serveo.net", want: true},
		{name: "serveo user content", url: "https://demo.serveousercontent.com", want: true},
		{name: "localhost run", url: "https://demo.lhr.life", want: true},
		{name: "srv us", url: "https://demo.srv.us", want: true},
		{name: "http rejected", url: "http://demo.trycloudflare.com", want: false},
		{name: "arbitrary host rejected", url: "https://example.com", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := allowedPublicURL(test.url); got != test.want {
				t.Fatalf("allowedPublicURL(%q) = %v, want %v", test.url, got, test.want)
			}
		})
	}
}

func TestProbeRejectsServerErrors(t *testing.T) {
	t.Parallel()
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "failed", http.StatusBadGateway)
	})}
	listener := newLocalListener(t)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
	})

	checker := New()
	checker.Client.Transport = rewriteTransport{base: http.DefaultTransport, url: "http://" + listener.Addr().String()}
	status, err := checker.probe(context.Background(), "https://demo.trycloudflare.com/ready", "")
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", status, http.StatusBadGateway)
	}
}

func newLocalListener(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listener
}
