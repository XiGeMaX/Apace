package health

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
)

type Checker struct {
	Client *http.Client
}

func New() *Checker {
	return &Checker{
		Client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Checker) Check(
	ctx context.Context,
	localURL string,
	publicURL string,
	healthPath string,
	minStatus int,
	maxStatus int,
) domain.HealthSnapshot {
	snapshot := domain.HealthSnapshot{
		CheckedAt: time.Now().UTC(),
		State:     domain.HealthDegraded,
	}
	localEndpoint, localErr := buildURL(localURL, healthPath)
	if localErr != nil {
		snapshot.LocalError = localErr.Error()
	} else {
		status, err := c.probe(ctx, localEndpoint, "")
		snapshot.LocalReachable = err == nil && status >= minStatus && status <= maxStatus
		snapshot.LocalError = probeError(err, status)
	}

	if publicURL != "" && allowedPublicURL(publicURL) {
		endpoint, err := buildURL(publicURL, healthPath)
		if err != nil {
			snapshot.PublicError = err.Error()
		} else {
			started := time.Now()
			status, err := c.probe(ctx, endpoint, "serveo-skip-browser-warning")
			snapshot.LatencyMS = time.Since(started).Milliseconds()
			snapshot.PublicReachable = err == nil && status >= minStatus && status <= maxStatus
			snapshot.PublicError = probeError(err, status)
		}
	} else {
		snapshot.PublicError = "public URL is not a supported temporary tunnel domain"
	}
	snapshot.Score = score(snapshot)
	snapshot.State = stateFor(snapshot.Score)
	return snapshot
}

func (c *Checker) probe(ctx context.Context, endpoint, extraHeader string) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("Pragma", "no-cache")
	request.Header.Set("User-Agent", "Apace-Health/0.1")
	request.Header.Set("X-Apace-Probe", uuid.NewString())
	if extraHeader == "serveo-skip-browser-warning" {
		request.Header.Set("Serveo-Skip-Browser-Warning", "true")
	}
	response, err := c.Client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	return response.StatusCode, nil
}

func buildURL(base, healthPath string) (string, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported scheme")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("host is required")
	}
	if healthPath == "" {
		healthPath = "/"
	}
	if !strings.HasPrefix(healthPath, "/") {
		healthPath = "/" + healthPath
	}
	parsed.Path = healthPath
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func allowedPublicURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{
		".trycloudflare.com",
		".localtunnel.me",
		".loca.lt",
		".serveo.net",
		".serveousercontent.com",
		".localhost.run",
		".lhr.life",
		".srv.us",
	} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func score(snapshot domain.HealthSnapshot) int {
	total := 30
	if snapshot.LocalReachable {
		total += 25
	}
	if snapshot.PublicReachable {
		total += 35
		if snapshot.LatencyMS <= 800 {
			total += 10
		}
	}
	return total
}

func stateFor(score int) domain.HealthState {
	switch {
	case score >= 85:
		return domain.HealthHealthy
	case score >= 60:
		return domain.HealthUsable
	default:
		return domain.HealthDegraded
	}
}

func probeError(err error, status int) string {
	if err != nil {
		return err.Error()
	}
	if status < 200 || status > 399 {
		return fmt.Sprintf("HTTP %d", status)
	}
	return ""
}
