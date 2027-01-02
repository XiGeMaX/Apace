package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xigemax/apace/internal/domain"
	sqlitestore "github.com/xigemax/apace/internal/store/sqlite"
	"github.com/xigemax/apace/internal/variables"
)

func TestDeliverySignsFrozenSnapshotAndPersistsResult(t *testing.T) {
	t.Parallel()
	service, tunnelID := newTestWebhookService(t)
	ctx := context.Background()

	var (
		mu      sync.Mutex
		attempt int
		bodies  []string
		ids     []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mu.Lock()
		attempt++
		current := attempt
		bodies = append(bodies, string(body))
		ids = append(ids, request.Header.Get("webhook-id"))
		mu.Unlock()
		if current == 1 {
			writer.WriteHeader(http.StatusInternalServerError)
			_, _ = writer.Write([]byte("temporary"))
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	settings, err := service.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Enabled = true
	settings.MaxAttempts = 3
	settings.RetryBaseSeconds = 1
	if _, err := service.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, tunnelID, domain.CreateWebhookInput{
		Name: "delivery test", URLTemplate: server.URL,
		Headers:             map[string]string{"Authorization": "Bearer private", "X-Fixed": "yes"},
		EventTypes:          []string{domain.WebhookEventWebhookTestRequested},
		AllowPrivateTargets: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.RevealedSecret == "" || !strings.HasPrefix(created.RevealedSecret, "whsec_") {
		t.Fatal("create response did not reveal the new signing secret")
	}
	list, err := service.List(ctx, tunnelID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(list)
	if strings.Contains(string(encoded), created.RevealedSecret) {
		t.Fatal("webhook list exposed the signing secret")
	}
	if strings.Contains(string(encoded), "Bearer private") {
		t.Fatal("webhook list exposed a secret request header")
	}

	delivery, err := service.SendTest(ctx, tunnelID, created.ID, domain.WebhookEventWebhookTestRequested)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	service.now = func() time.Time { return now }
	service.drain(ctx)

	stored, err := service.store.WebhookDelivery(ctx, delivery.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != domain.WebhookDeliveryRetrying || stored.AttemptCount != 1 {
		t.Fatalf("delivery after first attempt = %+v, want RETRYING with one attempt", stored)
	}
	firstBody := stored.RequestBody
	firstHeaders := cloneStringMap(stored.RequestHeaders)
	now = stored.NextAttemptAt.Add(time.Second)
	service.drain(ctx)

	stored, err = service.store.WebhookDelivery(ctx, delivery.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != domain.WebhookDeliverySucceeded || stored.AttemptCount != 2 {
		t.Fatalf("delivery after retry = %+v, want SUCCEEDED with two attempts", stored)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempt != 2 {
		t.Fatalf("HTTP attempts = %d, want 2", attempt)
	}
	if bodies[0] != bodies[1] || bodies[0] != firstBody {
		t.Fatal("retry body was re-rendered instead of reusing the frozen snapshot")
	}
	if ids[0] != ids[1] || ids[0] != delivery.ID {
		t.Fatal("retry used a different webhook-id")
	}
	if firstHeaders["Authorization"] != "Bearer private" {
		t.Fatal("frozen request headers were not retained for delivery")
	}
}

func TestSignatureUsesStandardWebhooksConstruction(t *testing.T) {
	t.Parallel()
	service, tunnelID := newTestWebhookService(t)
	ctx := context.Background()
	settings, _ := service.Settings(ctx)
	settings.Enabled = true
	if _, err := service.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	var (
		secret    string
		body      string
		signature string
		messageID string
		timestamp string
	)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		body = string(raw)
		signature = request.Header.Get("webhook-signature")
		messageID = request.Header.Get("webhook-id")
		timestamp = request.Header.Get("webhook-timestamp")
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	created, err := service.Create(ctx, tunnelID, domain.CreateWebhookInput{
		Name: "signature test", URLTemplate: server.URL,
		EventTypes: []string{domain.WebhookEventWebhookTestRequested}, AllowPrivateTargets: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	secret = created.RevealedSecret
	delivery, err := service.SendTest(ctx, tunnelID, created.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	service.drain(ctx)

	key, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(messageID + "." + timestamp + "." + body))
	expected := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if signature != expected {
		t.Fatalf("signature = %q, want %q", signature, expected)
	}
	if messageID != delivery.ID {
		t.Fatalf("webhook-id = %q, want delivery ID %q", messageID, delivery.ID)
	}
}

func TestDrainLeasesDeliveryAcrossFractionalTimestampWidths(t *testing.T) {
	t.Parallel()
	service, tunnelID := newTestWebhookService(t)
	ctx := context.Background()
	settings, err := service.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Enabled = true
	if _, err := service.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	var (
		mu       sync.Mutex
		attempts int
	)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		attempts++
		mu.Unlock()
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	created, err := service.Create(ctx, tunnelID, domain.CreateWebhookInput{
		Name: "timestamp ordering", URLTemplate: server.URL,
		EventTypes:          []string{domain.WebhookEventWebhookTestRequested},
		AllowPrivateTargets: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	enqueuedAt := time.Date(2026, time.January, 2, 3, 4, 5, 123400000, time.UTC)
	service.now = func() time.Time { return enqueuedAt }
	delivery, err := service.SendTest(
		ctx,
		tunnelID,
		created.ID,
		domain.WebhookEventWebhookTestRequested,
	)
	if err != nil {
		t.Fatal(err)
	}
	leasedAt := enqueuedAt.Add(50 * time.Microsecond)
	service.now = func() time.Time { return leasedAt }
	service.drain(ctx)

	stored, err := service.store.WebhookDelivery(ctx, delivery.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.AttemptCount != 1 || stored.State != domain.WebhookDeliverySucceeded {
		t.Fatalf("delivery after drain = %+v, want one successful attempt", stored)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts != 1 {
		t.Fatalf("HTTP attempts = %d, want 1", attempts)
	}
}

func TestNonRetriableAndSSRFClassifications(t *testing.T) {
	t.Parallel()
	service, tunnelID := newTestWebhookService(t)
	ctx := context.Background()
	settings, _ := service.Settings(ctx)
	settings.Enabled = true
	settings.MaxAttempts = 5
	if _, err := service.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	created, err := service.Create(ctx, tunnelID, domain.CreateWebhookInput{
		Name: "permanent failure", URLTemplate: server.URL,
		EventTypes: []string{domain.WebhookEventWebhookTestRequested}, AllowPrivateTargets: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	delivery, err := service.SendTest(ctx, tunnelID, created.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	service.drain(ctx)
	stored, err := service.store.WebhookDelivery(ctx, delivery.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != domain.WebhookDeliveryFailed || stored.AttemptCount != 1 {
		t.Fatalf("400 delivery = %+v, want immediate FAILED", stored)
	}

	_, err = service.Create(ctx, tunnelID, domain.CreateWebhookInput{
		Name: "blocked target", URLTemplate: "http://127.0.0.1:8080/hook",
		EventTypes: []string{domain.WebhookEventWebhookTestRequested}, AllowPrivateTargets: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	webhooks, _ := service.List(ctx, tunnelID)
	blocked := webhooks[len(webhooks)-1]
	if _, err := service.SendTest(ctx, tunnelID, blocked.ID, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("private target error = %v, want invalid input", err)
	}
}

func TestValidateIPAddressRejectsSpecialUseNetworks(t *testing.T) {
	t.Parallel()

	rejected := []string{
		"100.64.0.1",
		"192.0.0.8",
		"198.18.0.1",
		"240.0.0.1",
		"64:ff9b::7f00:1",
		"2001:db8::1",
		"2002:7f00:1::1",
	}
	for _, raw := range rejected {
		address := netip.MustParseAddr(raw)
		if err := validateIPAddress(address, false); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("validateIPAddress(%s, false) error = %v, want invalid input", raw, err)
		}
	}
	for _, raw := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		address := netip.MustParseAddr(raw)
		if err := validateIPAddress(address, false); err != nil {
			t.Errorf("validateIPAddress(%s, false) error = %v", raw, err)
		}
	}
	if err := validateIPAddress(netip.MustParseAddr("100.64.0.1"), true); err != nil {
		t.Fatalf("validateIPAddress(allowPrivate=true) error = %v", err)
	}
}

func TestRetryDelayCapsJitterAndRetryAfter(t *testing.T) {
	t.Parallel()
	service, _ := newTestWebhookService(t)
	service.jitter = func(delay time.Duration) time.Duration {
		return delay * 2
	}

	delay := service.retryDelay(domain.WebhookSettings{RetryBaseSeconds: 86400}, 8)
	if delay != maxWebhookRetryDelay {
		t.Fatalf("jittered retry delay = %s, want %s", delay, maxWebhookRetryDelay)
	}
	for _, value := range []string{"86401", "999999999999999999999999999999"} {
		if got := parseRetryAfter(value); got != maxWebhookRetryDelay {
			t.Fatalf("parseRetryAfter(%q) = %s, want %s", value, got, maxWebhookRetryDelay)
		}
	}
}

func newTestWebhookService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := sqlitestore.Open(context.Background(), filepath.Join(dir, "apace.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	tunnel, err := store.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name: "webhook tunnel", SourceType: domain.SourceLocal,
		LocalURL: "http://127.0.0.1:8080", ProviderID: domain.ProviderCloudflare,
		HealthPath: "/", HealthIntervalSeconds: 30,
		ExpectedStatusMin: 200, ExpectedStatusMax: 399,
	})
	if err != nil {
		t.Fatal(err)
	}
	renderer := func(
		_ context.Context,
		_ string,
		event *domain.WebhookEvent,
		template string,
		_ variables.Destination,
		_ bool,
	) (variables.RenderResult, error) {
		output := strings.ReplaceAll(template, "{event.id}", event.ID)
		output = strings.ReplaceAll(output, "{event.type}", event.Type)
		return variables.RenderResult{Output: output}, nil
	}
	service, err := New(Options{
		Store: store, KeyPath: filepath.Join(dir, "webhook.key"), Renderer: renderer,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, tunnel.ID
}

func cloneStringMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
