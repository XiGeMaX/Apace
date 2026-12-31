package provider

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type Localtunnel struct {
	Client *http.Client
}

type localtunnelInfo struct {
	ID           string `json:"id"`
	IP           string `json:"ip"`
	Port         int    `json:"port"`
	URL          string `json:"url"`
	MaxConnCount int    `json:"max_conn_count"`
}

func (Localtunnel) ID() domain.ProviderID {
	return domain.ProviderLocaltunnel
}

func (l Localtunnel) Check(ctx context.Context, config domain.Provider) (domain.CoreStatus, error) {
	status := domain.CoreStatus{
		ProviderID: domain.ProviderLocaltunnel,
		Mode:       domain.CoreModeBuiltin,
		Version:    "builtin",
		CheckedAt:  time.Now().UTC(),
	}
	client := l.client()
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, strings.TrimRight(config.Endpoint, "/"), nil)
	if err != nil {
		status.Message = err.Error()
		return status, nil
	}
	response, err := client.Do(request)
	if err != nil {
		status.Message = err.Error()
		return status, nil
	}
	defer response.Body.Close()
	status.Available = response.StatusCode < 500
	status.Message = response.Status
	return status, nil
}

func (l Localtunnel) Start(ctx context.Context, request StartRequest) (Session, error) {
	endpoint := strings.TrimRight(request.Provider.Endpoint, "/")
	if endpoint == "" {
		endpoint = "https://localtunnel.me"
	}
	initURL := endpoint + "/?new"
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, initURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Apace/"+request.Provider.CoreVersion)
	response, err := l.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting localtunnel endpoint: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("localtunnel endpoint returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	var info localtunnelInfo
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&info); err != nil {
		return nil, fmt.Errorf("decoding localtunnel response: %w", err)
	}
	if info.Port == 0 || info.URL == "" {
		return nil, fmt.Errorf("localtunnel response is missing port or URL")
	}
	endpointURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	remoteHost := info.IP
	if remoteHost == "" {
		remoteHost = endpointURL.Hostname()
	}

	local, err := targetAddress(request.Profile.LocalURL)
	if err != nil {
		return nil, err
	}
	session := newSession(ctx)
	session.emit(Event{Type: EventURL, URL: info.URL})
	session.log("INFO", fmt.Sprintf(
		"localtunnel assigned %s and is opening %d connections",
		info.URL,
		max(1, min(info.MaxConnCount, 4)),
	))

	workers := info.MaxConnCount
	if workers <= 0 {
		workers = 1
	}
	workers = min(workers, 4)
	for index := 0; index < workers; index++ {
		if !session.addWorker() {
			session.finish()
			return nil, fmt.Errorf("localtunnel session could not start")
		}
		go func(index int) {
			defer session.wg.Done()
			l.worker(session, remoteHost, info.Port, local, index)
		}(index)
	}
	return session, nil
}

func (l Localtunnel) worker(session *session, remoteHost string, remotePort int, local target, index int) {
	for {
		select {
		case <-session.ctx.Done():
			return
		default:
		}
		connectedAt := time.Now()
		remote, err := (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(
			session.ctx, "tcp", net.JoinHostPort(remoteHost, strconv.Itoa(remotePort)),
		)
		if err != nil {
			session.log("WARN", fmt.Sprintf("localtunnel connection %d failed: %v", index+1, err))
			if !sleepContext(session.ctx, 2*time.Second) {
				return
			}
			continue
		}
		session.log("INFO", fmt.Sprintf("localtunnel connection %d established", index+1))
		func() {
			defer remote.Close()
			localConn, err := local.dial(session.ctx)
			if err != nil {
				session.log("WARN", fmt.Sprintf("Local target is unreachable: %v", err))
				return
			}
			defer localConn.Close()
			// 会话结束时主动关闭两端，让下面的 io.Copy 立即返回；否则 Stop 只能
			// 等远端连接自然断开（最长卡到 8 秒超时）。
			stopWatch := make(chan struct{})
			defer close(stopWatch)
			go func() {
				select {
				case <-session.ctx.Done():
					_ = remote.Close()
					_ = localConn.Close()
				case <-stopWatch:
				}
			}()
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, _ = io.Copy(localConn, remote)
				_ = localConn.Close()
			}()
			go func() {
				defer wg.Done()
				_, _ = io.Copy(remote, localConn)
				_ = remote.Close()
			}()
			wg.Wait()
		}()
		// localtunnel 服务端在所有隧道连接断开 1 秒后就回收客户端（Client 的
		// graceTimeout），所以连接结束必须立刻重连；只有连接瞬间就被关闭时才
		// 短暂退避，避免在服务端拒绝时忙等。
		if time.Since(connectedAt) < time.Second && !sleepContext(session.ctx, 200*time.Millisecond) {
			return
		}
	}
}

func (l Localtunnel) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

type target struct {
	Host       string
	Port       string
	UseTLS     bool
	ServerName string
}

func targetAddress(raw string) (target, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return target{}, fmt.Errorf("parsing local target: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return target{}, fmt.Errorf("local target must use http or https")
	}
	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" {
		return target{}, fmt.Errorf("local target host is required")
	}
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return target{
		Host: host, Port: port, UseTLS: parsed.Scheme == "https", ServerName: host,
	}, nil
}

func (t target) dial(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	address := net.JoinHostPort(t.Host, t.Port)
	if !t.UseTLS {
		return dialer.DialContext(ctx, "tcp", address)
	}
	return (&tls.Dialer{
		NetDialer: dialer,
		Config:    &tls.Config{ServerName: t.ServerName, MinVersion: tls.VersionTLS12},
	}).DialContext(ctx, "tcp", address)
}

func sleepContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
