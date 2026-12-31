package provider

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

// TestCloudflareSessionStopIsPrompt 回归：cloudflared 退出后 stdout 的
// io.Pipe 写入端必须被关闭，否则 scanner 永久阻塞，Stop 只能等满 8 秒超时。
func TestCloudflareSessionStopIsPrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script fixture")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "cloudflared")
	const body = "#!/bin/sh\n" +
		"echo 'INF |  https://alpha-demo.trycloudflare.com  |'\n" +
		"exec sleep 60\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	session, err := Cloudflare{}.Start(context.Background(), StartRequest{
		Profile:  domain.TunnelProfile{LocalURL: "http://127.0.0.1:8080"},
		Provider: domain.Provider{ID: domain.ProviderCloudflare, CorePath: script},
	})
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.After(3 * time.Second)
	urlSeen := false
	for !urlSeen {
		select {
		case event, ok := <-session.Events():
			if !ok {
				t.Fatal("session ended before publishing the quick tunnel URL")
			}
			if event.Type == EventURL && event.URL == "https://alpha-demo.trycloudflare.com" {
				urlSeen = true
			}
		case <-deadline:
			t.Fatal("cloudflared fixture did not publish a quick tunnel URL")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := time.Now()
	if err := session.Stop(ctx); err != nil {
		t.Fatalf("Stop did not finish promptly: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("Stop took %s, want an immediate stop", elapsed)
	}
}
