package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
	sqlitestore "github.com/xigemax/apace/internal/store/sqlite"
	"github.com/xigemax/apace/internal/variables"
)

const (
	maxWebhookResponseBytes = 4 << 10
	maxWebhookHeaders       = 50
	maxWebhookHeaderBytes   = 8 << 10
	maxWebhookURLBytes      = 4 << 10
	maxWebhookRetryDelay    = 24 * time.Hour
)

var nonPublicWebhookTargetPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

type Renderer func(
	context.Context,
	string,
	*domain.WebhookEvent,
	string,
	variables.Destination,
	bool,
) (variables.RenderResult, error)

type EventSink func(string, any)

type Options struct {
	Store     *sqlitestore.Store
	KeyPath   string
	Renderer  Renderer
	Logger    *slog.Logger
	EventSink EventSink
}

type Service struct {
	store     *sqlitestore.Store
	box       *secretBox
	render    Renderer
	logger    *slog.Logger
	eventSink EventSink
	now       func() time.Time
	jitter    func(time.Duration) time.Duration

	ctx    context.Context
	cancel context.CancelFunc
	bg     sync.WaitGroup
}

func New(options Options) (*Service, error) {
	if options.Store == nil {
		return nil, errors.New("webhook store is required")
	}
	if options.Renderer == nil {
		return nil, errors.New("webhook variable renderer is required")
	}
	box, err := loadSecretBox(options.KeyPath)
	if err != nil {
		return nil, err
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:     options.Store,
		box:       box,
		render:    options.Renderer,
		logger:    logger,
		eventSink: options.EventSink,
		now:       func() time.Time { return time.Now().UTC() },
		jitter: func(delay time.Duration) time.Duration {
			factor := 0.8 + mathrand.Float64()*0.4
			return time.Duration(float64(delay) * factor)
		},
	}, nil
}

func (s *Service) Start(ctx context.Context) {
	if s.cancel != nil {
		return
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		s.deliveryLoop(s.ctx)
	}()
}

func (s *Service) Close() {
	cancel := s.cancel
	if cancel == nil {
		return
	}
	cancel()
	s.bg.Wait()
	s.cancel = nil
}

func DefaultSettings() domain.WebhookSettings {
	return domain.WebhookSettings{
		Enabled: false, TimeoutSeconds: 10, MaxAttempts: 8,
		RetryBaseSeconds: 300, FailureThreshold: 8, MaxConcurrency: 4,
		UserAgent: "Apace-Webhooks/1",
	}
}

func (s *Service) Settings(ctx context.Context) (domain.WebhookSettings, error) {
	settings := DefaultSettings()
	err := s.store.Setting(ctx, "webhookSettings", &settings)
	if errors.Is(err, domain.ErrNotFound) {
		return settings, nil
	}
	if err != nil {
		return domain.WebhookSettings{}, err
	}
	if err := validateSettings(settings); err != nil {
		return domain.WebhookSettings{}, err
	}
	return settings, nil
}

func (s *Service) UpdateSettings(
	ctx context.Context,
	settings domain.WebhookSettings,
) (domain.WebhookSettings, error) {
	settings.UserAgent = strings.TrimSpace(settings.UserAgent)
	if err := validateSettings(settings); err != nil {
		return domain.WebhookSettings{}, err
	}
	if err := s.store.SetSetting(ctx, "webhookSettings", settings); err != nil {
		return domain.WebhookSettings{}, err
	}
	return settings, nil
}

func (s *Service) List(ctx context.Context, tunnelID string) ([]domain.Webhook, error) {
	if _, err := s.store.Tunnel(ctx, tunnelID); err != nil {
		return nil, err
	}
	webhooks, err := s.store.Webhooks(ctx, tunnelID)
	if err != nil {
		return nil, err
	}
	for index := range webhooks {
		if err := s.hydrateWebhook(&webhooks[index]); err != nil {
			return nil, err
		}
	}
	return webhooks, nil
}

func (s *Service) Get(ctx context.Context, tunnelID, id string) (domain.Webhook, error) {
	webhook, err := s.store.Webhook(ctx, id)
	if err != nil {
		return domain.Webhook{}, err
	}
	if webhook.TunnelID != tunnelID {
		return domain.Webhook{}, domain.ErrNotFound
	}
	if err := s.hydrateWebhook(&webhook); err != nil {
		return domain.Webhook{}, err
	}
	return webhook, nil
}

func (s *Service) Create(
	ctx context.Context,
	tunnelID string,
	input domain.CreateWebhookInput,
) (domain.Webhook, error) {
	if _, err := s.store.Tunnel(ctx, tunnelID); err != nil {
		return domain.Webhook{}, err
	}
	webhook := domain.Webhook{
		TunnelID:            tunnelID,
		Name:                strings.TrimSpace(input.Name),
		State:               domain.WebhookStateActive,
		URLTemplate:         strings.TrimSpace(input.URLTemplate),
		BodyTemplate:        input.BodyTemplate,
		Headers:             normalizeHeaders(input.Headers),
		EventTypes:          normalizeEventTypes(input.EventTypes),
		AllowPrivateTargets: input.AllowPrivateTargets,
	}
	secret, err := generateSecret()
	if err != nil {
		return domain.Webhook{}, err
	}
	if err := validateWebhook(webhook, secret); err != nil {
		return domain.Webhook{}, err
	}
	encrypted, err := s.box.Encrypt(secret)
	if err != nil {
		return domain.Webhook{}, err
	}
	webhook.SetSigningSecret(encrypted)
	created, err := s.store.CreateWebhook(ctx, webhook)
	if err != nil {
		return domain.Webhook{}, err
	}
	if err := s.hydrateWebhook(&created); err != nil {
		return domain.Webhook{}, err
	}
	created.RevealedSecret = secret
	if s.eventSink != nil {
		s.eventSink("webhook:changed", created)
	}
	return created, nil
}

func (s *Service) Update(
	ctx context.Context,
	tunnelID string,
	id string,
	input domain.UpdateWebhookInput,
) (domain.Webhook, error) {
	webhook, err := s.Get(ctx, tunnelID, id)
	if err != nil {
		return domain.Webhook{}, err
	}
	if webhook.Version != input.Version {
		return domain.Webhook{}, domain.ErrVersionConflict
	}
	plaintextSecret := webhook.SigningSecretValue()
	if input.Name != nil {
		webhook.Name = strings.TrimSpace(*input.Name)
	}
	if input.State != nil {
		if *input.State == domain.WebhookStateDisabled {
			return domain.Webhook{}, fmt.Errorf(
				"%w: disabled webhooks can only be re-enabled",
				domain.ErrInvalidInput,
			)
		}
		if !input.State.Valid() {
			return domain.Webhook{}, fmt.Errorf("%w: invalid webhook state", domain.ErrInvalidInput)
		}
		webhook.State = *input.State
	}
	if input.URLTemplate != nil {
		webhook.URLTemplate = strings.TrimSpace(*input.URLTemplate)
	}
	if input.BodyTemplate != nil {
		webhook.BodyTemplate = *input.BodyTemplate
	}
	if input.Headers != nil {
		headers := normalizeHeaders(input.Headers)
		for name, value := range headers {
			if value == "••••••••" {
				if current, exists := webhook.Headers[name]; exists {
					headers[name] = current
				}
			}
		}
		webhook.Headers = headers
	}
	if input.EventTypes != nil {
		webhook.EventTypes = normalizeEventTypes(input.EventTypes)
	}
	if input.AllowPrivateTargets != nil {
		webhook.AllowPrivateTargets = *input.AllowPrivateTargets
	}
	revealedSecret := ""
	if input.SigningSecret != nil {
		revealedSecret = strings.TrimSpace(*input.SigningSecret)
		if err := validateSecret(revealedSecret); err != nil {
			return domain.Webhook{}, err
		}
		plaintextSecret = revealedSecret
	}
	if err := validateWebhook(webhook, plaintextSecret); err != nil {
		return domain.Webhook{}, err
	}
	encrypted, err := s.box.Encrypt(plaintextSecret)
	if err != nil {
		return domain.Webhook{}, err
	}
	webhook.SetSigningSecret(encrypted)
	if err := s.store.UpdateWebhook(ctx, webhook); err != nil {
		return domain.Webhook{}, err
	}
	updated, err := s.Get(ctx, tunnelID, id)
	if err != nil {
		return domain.Webhook{}, err
	}
	updated.RevealedSecret = revealedSecret
	if s.eventSink != nil {
		s.eventSink("webhook:changed", updated)
	}
	return updated, nil
}

func (s *Service) Delete(ctx context.Context, tunnelID, id string) error {
	if err := s.store.DeleteWebhook(ctx, tunnelID, id); err != nil {
		return err
	}
	if s.eventSink != nil {
		s.eventSink("webhook:changed", map[string]string{"tunnelId": tunnelID, "webhookId": id})
	}
	return nil
}

func (s *Service) Emit(ctx context.Context, event domain.WebhookEvent) (int, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, nil
	}
	if event.ID == "" {
		id, idErr := uuid.NewV7()
		if idErr != nil {
			return 0, idErr
		}
		event.ID = id.String()
	}
	if event.SchemaVersion == "" {
		event.SchemaVersion = "1"
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = s.now()
	}
	webhooks, err := s.store.Webhooks(ctx, event.TunnelID)
	if err != nil {
		return 0, err
	}
	var emitErrors []error
	inserted := 0
	for index := range webhooks {
		webhook := webhooks[index]
		if webhook.State != domain.WebhookStateActive || !matchesEvent(webhook, event.Type) {
			continue
		}
		if err := s.hydrateWebhook(&webhook); err != nil {
			emitErrors = append(emitErrors, err)
			continue
		}
		delivery, buildErr := s.buildDelivery(ctx, webhook, event)
		if buildErr != nil {
			var failedErr error
			delivery, failedErr = failedDelivery(webhook, event, buildErr, s.now())
			emitErrors = append(emitErrors, buildErr, failedErr)
			if failedErr != nil {
				continue
			}
		}
		count, enqueueErr := s.store.EnqueueWebhookDeliveries(ctx, []domain.WebhookDelivery{delivery})
		inserted += count
		if enqueueErr != nil {
			emitErrors = append(emitErrors, enqueueErr)
		}
		if buildErr == nil && enqueueErr == nil {
			s.emit("webhook:queued", delivery)
		}
	}
	return inserted, errors.Join(emitErrors...)
}

func (s *Service) SendTest(
	ctx context.Context,
	tunnelID string,
	webhookID string,
	eventType string,
) (domain.WebhookDelivery, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if !settings.Enabled {
		return domain.WebhookDelivery{}, fmt.Errorf("%w: webhooks are disabled", domain.ErrConflict)
	}
	webhook, err := s.Get(ctx, tunnelID, webhookID)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if webhook.State == domain.WebhookStateDisabled {
		return domain.WebhookDelivery{}, fmt.Errorf("%w: webhook is disabled", domain.ErrConflict)
	}
	if eventType == "" {
		eventType = domain.WebhookEventWebhookTestRequested
	}
	if !domain.IsValidWebhookEventType(eventType) {
		return domain.WebhookDelivery{}, fmt.Errorf("%w: unknown webhook event type", domain.ErrInvalidInput)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	event := domain.WebhookEvent{
		ID: id.String(), Type: eventType, SchemaVersion: "1",
		OccurredAt: s.now(), TunnelID: tunnelID, WebhookID: webhook.ID,
		Data: map[string]any{
			"test": true, "message": "Apace webhook test event", "webhookId": webhook.ID,
		},
	}
	delivery, buildErr := s.buildDelivery(ctx, webhook, event)
	if buildErr != nil {
		var failedErr error
		delivery, failedErr = failedDelivery(webhook, event, buildErr, s.now())
		if failedErr != nil {
			return domain.WebhookDelivery{}, errors.Join(buildErr, failedErr)
		}
	}
	count, enqueueErr := s.store.EnqueueWebhookDeliveries(ctx, []domain.WebhookDelivery{delivery})
	if enqueueErr != nil {
		return domain.WebhookDelivery{}, enqueueErr
	}
	if count == 0 {
		return domain.WebhookDelivery{}, domain.ErrConflict
	}
	if buildErr != nil {
		return delivery, buildErr
	}
	s.emit("webhook:queued", delivery)
	return delivery, nil
}

func (s *Service) Deliveries(
	ctx context.Context,
	tunnelID,
	webhookID string,
	limit int,
) ([]domain.WebhookDelivery, error) {
	if _, err := s.store.Tunnel(ctx, tunnelID); err != nil {
		return nil, err
	}
	if webhookID != "" {
		if _, err := s.Get(ctx, tunnelID, webhookID); err != nil {
			return nil, err
		}
	}
	return s.store.WebhookDeliveries(ctx, tunnelID, webhookID, limit)
}

func (s *Service) GetDelivery(
	ctx context.Context,
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	delivery, err := s.store.WebhookDelivery(ctx, deliveryID)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if delivery.TunnelID != tunnelID || delivery.WebhookID != webhookID {
		return domain.WebhookDelivery{}, domain.ErrNotFound
	}
	return delivery, nil
}

func (s *Service) Replay(
	ctx context.Context,
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	previous, err := s.GetDelivery(ctx, tunnelID, webhookID, deliveryID)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if !settings.Enabled {
		return domain.WebhookDelivery{}, fmt.Errorf("%w: webhooks are disabled", domain.ErrConflict)
	}
	webhook, err := s.Get(ctx, tunnelID, webhookID)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if webhook.State != domain.WebhookStateActive {
		return domain.WebhookDelivery{}, fmt.Errorf("%w: webhook is not active", domain.ErrConflict)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	event := previous.Event
	event.ID = id.String()
	event.OccurredAt = s.now()
	event.WebhookID = webhook.ID
	if event.SchemaVersion == "" {
		event.SchemaVersion = "1"
	}
	delivery, buildErr := s.buildDelivery(ctx, webhook, event)
	if buildErr != nil {
		var failedErr error
		delivery, failedErr = failedDelivery(webhook, event, buildErr, s.now())
		if failedErr != nil {
			return domain.WebhookDelivery{}, errors.Join(buildErr, failedErr)
		}
	}
	count, enqueueErr := s.store.EnqueueWebhookDeliveries(ctx, []domain.WebhookDelivery{delivery})
	if enqueueErr != nil {
		return domain.WebhookDelivery{}, enqueueErr
	}
	if count == 0 {
		return domain.WebhookDelivery{}, domain.ErrConflict
	}
	if buildErr != nil {
		return delivery, buildErr
	}
	s.emit("webhook:queued", delivery)
	return delivery, nil
}

func (s *Service) buildDelivery(
	ctx context.Context,
	webhook domain.Webhook,
	event domain.WebhookEvent,
) (domain.WebhookDelivery, error) {
	event.WebhookID = webhook.ID
	urlResult, err := s.render(
		ctx, webhook.TunnelID, &event, webhook.URLTemplate, variables.DestinationURL, false,
	)
	if err != nil {
		return domain.WebhookDelivery{}, fmt.Errorf("rendering webhook URL: %w", err)
	}
	if err := validateTargetURL(ctx, urlResult.Output, webhook.AllowPrivateTargets); err != nil {
		return domain.WebhookDelivery{}, err
	}

	body := ""
	if strings.TrimSpace(webhook.BodyTemplate) == "" {
		encoded, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			return domain.WebhookDelivery{}, fmt.Errorf("encoding webhook event: %w", marshalErr)
		}
		body = string(encoded)
	} else {
		bodyResult, renderErr := s.render(
			ctx,
			webhook.TunnelID,
			&event,
			webhook.BodyTemplate,
			variables.DestinationJSON,
			false,
		)
		if renderErr != nil {
			return domain.WebhookDelivery{}, fmt.Errorf("rendering webhook body: %w", renderErr)
		}
		body = bodyResult.Output
		if !json.Valid([]byte(body)) {
			return domain.WebhookDelivery{}, fmt.Errorf(
				"%w: rendered webhook body must be valid JSON",
				domain.ErrInvalidInput,
			)
		}
	}

	headers := make(map[string]string, len(webhook.Headers)+2)
	for name, template := range webhook.Headers {
		valueResult, renderErr := s.render(
			ctx,
			webhook.TunnelID,
			&event,
			template,
			variables.DestinationHeader,
			false,
		)
		if renderErr != nil {
			return domain.WebhookDelivery{}, fmt.Errorf("rendering webhook header %s: %w", name, renderErr)
		}
		headers[name] = valueResult.Output
	}
	if !hasHeader(headers, "Content-Type") {
		headers["Content-Type"] = "application/json"
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	if !hasHeader(headers, "User-Agent") {
		headers["User-Agent"] = settings.UserAgent
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	now := s.now()
	return domain.WebhookDelivery{
		ID: id.String(), WebhookID: webhook.ID, TunnelID: webhook.TunnelID,
		EventID: event.ID, EventType: event.Type, Event: event,
		RequestURL: urlResult.Output, RequestHeaders: headers,
		RequestHeaderMasked: redactRequestHeaders(headers), RequestBody: body,
		State: domain.WebhookDeliveryPending, NextAttemptAt: now,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

func failedDelivery(
	webhook domain.Webhook,
	event domain.WebhookEvent,
	err error,
	now time.Time,
) (domain.WebhookDelivery, error) {
	id, idErr := uuid.NewV7()
	if idErr != nil {
		return domain.WebhookDelivery{}, fmt.Errorf(
			"creating failed webhook delivery id: %w",
			idErr,
		)
	}
	return domain.WebhookDelivery{
		ID: id.String(), WebhookID: webhook.ID, TunnelID: webhook.TunnelID,
		EventID: event.ID, EventType: event.Type, Event: event,
		State: domain.WebhookDeliveryFailed, NextAttemptAt: now,
		LastError: err.Error(), CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (s *Service) hydrateWebhook(webhook *domain.Webhook) error {
	secret, err := s.box.Decrypt(webhook.SigningSecretValue())
	if err != nil {
		return fmt.Errorf("loading webhook signing secret: %w", err)
	}
	webhook.SetSigningSecret(secret)
	webhook.SigningSecretMasked = maskSecret(secret)
	webhook.HeadersMasked = redactRequestHeaders(webhook.Headers)
	return nil
}

func validateWebhook(webhook domain.Webhook, secret string) error {
	if webhook.Name == "" || utf8.RuneCountInString(webhook.Name) > 80 {
		return fmt.Errorf("%w: webhook name must be 1-80 characters", domain.ErrInvalidInput)
	}
	if !webhook.State.Valid() {
		return fmt.Errorf("%w: invalid webhook state", domain.ErrInvalidInput)
	}
	if webhook.URLTemplate == "" || len(webhook.URLTemplate) > maxWebhookURLBytes {
		return fmt.Errorf("%w: webhook URL template must be 1-4096 bytes", domain.ErrInvalidInput)
	}
	if _, err := variables.Parse(webhook.URLTemplate); err != nil {
		return fmt.Errorf("%w: invalid webhook URL template: %v", domain.ErrInvalidInput, err)
	}
	if webhook.BodyTemplate != "" {
		if _, err := variables.Parse(webhook.BodyTemplate); err != nil {
			return fmt.Errorf("%w: invalid webhook body template: %v", domain.ErrInvalidInput, err)
		}
	}
	if len(webhook.Headers) > maxWebhookHeaders {
		return fmt.Errorf("%w: webhook has too many headers", domain.ErrInvalidInput)
	}
	for name, value := range webhook.Headers {
		if !validHeaderName(name) {
			return fmt.Errorf("%w: invalid webhook header name %q", domain.ErrInvalidInput, name)
		}
		if isReservedWebhookHeader(name) {
			return fmt.Errorf("%w: header %s is managed by Apace", domain.ErrInvalidInput, name)
		}
		if strings.ContainsAny(value, "\r\n\x00") || len(value) > maxWebhookHeaderBytes {
			return fmt.Errorf("%w: invalid value for webhook header %s", domain.ErrInvalidInput, name)
		}
	}
	if len(webhook.EventTypes) == 0 {
		return fmt.Errorf("%w: at least one webhook event type is required", domain.ErrInvalidInput)
	}
	for _, eventType := range webhook.EventTypes {
		if !domain.IsValidWebhookEventType(eventType) {
			return fmt.Errorf("%w: unknown webhook event type %q", domain.ErrInvalidInput, eventType)
		}
	}
	return validateSecret(secret)
}

func validateSettings(settings domain.WebhookSettings) error {
	if settings.TimeoutSeconds < 1 || settings.TimeoutSeconds > 60 {
		return fmt.Errorf("%w: webhook timeout must be 1-60 seconds", domain.ErrInvalidInput)
	}
	if settings.MaxAttempts < 1 || settings.MaxAttempts > 20 {
		return fmt.Errorf("%w: webhook max attempts must be 1-20", domain.ErrInvalidInput)
	}
	if settings.RetryBaseSeconds < 1 || settings.RetryBaseSeconds > 86400 {
		return fmt.Errorf("%w: webhook retry base must be 1-86400 seconds", domain.ErrInvalidInput)
	}
	if settings.FailureThreshold < 1 || settings.FailureThreshold > 100 {
		return fmt.Errorf("%w: webhook failure threshold must be 1-100", domain.ErrInvalidInput)
	}
	if settings.MaxConcurrency < 1 || settings.MaxConcurrency > 32 {
		return fmt.Errorf("%w: webhook concurrency must be 1-32", domain.ErrInvalidInput)
	}
	if settings.UserAgent == "" || len(settings.UserAgent) > 128 ||
		strings.ContainsAny(settings.UserAgent, "\r\n\x00") {
		return fmt.Errorf("%w: webhook user agent is invalid", domain.ErrInvalidInput)
	}
	return nil
}

func normalizeHeaders(headers map[string]string) map[string]string {
	result := make(map[string]string, len(headers))
	for name, value := range headers {
		canonical := http.CanonicalHeaderKey(strings.TrimSpace(name))
		if canonical == "" {
			canonical = strings.TrimSpace(name)
		}
		result[canonical] = value
	}
	return result
}

func normalizeEventTypes(eventTypes []string) []string {
	if len(eventTypes) == 0 {
		catalog := domain.WebhookEventCatalog()
		result := make([]string, 0, len(catalog))
		for _, event := range catalog {
			result = append(result, event.Type)
		}
		return result
	}
	seen := make(map[string]struct{}, len(eventTypes))
	result := make([]string, 0, len(eventTypes))
	for _, eventType := range eventTypes {
		eventType = strings.TrimSpace(eventType)
		if _, exists := seen[eventType]; exists {
			continue
		}
		seen[eventType] = struct{}{}
		result = append(result, eventType)
	}
	return result
}

func matchesEvent(webhook domain.Webhook, eventType string) bool {
	for _, candidate := range webhook.EventTypes {
		if candidate == eventType {
			return true
		}
	}
	return false
}

func generateSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := cryptorand.Read(raw); err != nil {
		return "", fmt.Errorf("generating webhook signing secret: %w", err)
	}
	return "whsec_" + base64.RawStdEncoding.EncodeToString(raw), nil
}

func validateSecret(secret string) error {
	if !strings.HasPrefix(secret, "whsec_") {
		return fmt.Errorf("%w: webhook signing secret must start with whsec_", domain.ErrInvalidInput)
	}
	raw := strings.TrimPrefix(secret, "whsec_")
	decoded, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(raw)
	}
	if err != nil || len(decoded) < 24 || len(decoded) > 64 {
		return fmt.Errorf("%w: webhook signing secret must encode 24-64 random bytes", domain.ErrInvalidInput)
	}
	return nil
}

func maskSecret(secret string) string {
	if secret == "" {
		return ""
	}
	if len(secret) <= 12 {
		return "whsec_••••••••"
	}
	return secret[:10] + "••••••••" + secret[len(secret)-4:]
}

func validHeaderName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", char):
		default:
			return false
		}
	}
	return true
}

func isReservedWebhookHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "webhook-id", "webhook-timestamp", "webhook-signature",
		"content-length", "host", "connection", "transfer-encoding":
		return true
	default:
		return false
	}
}

func hasHeader(headers map[string]string, target string) bool {
	for name := range headers {
		if strings.EqualFold(name, target) {
			return true
		}
	}
	return false
}

func redactRequestHeaders(headers map[string]string) map[string]string {
	result := make(map[string]string, len(headers))
	for name, value := range headers {
		lower := strings.ToLower(name)
		if lower == "authorization" || lower == "proxy-authorization" ||
			lower == "cookie" || strings.Contains(lower, "api-key") ||
			strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			result[name] = "••••••••"
			continue
		}
		result[name] = value
	}
	return result
}

func (s *Service) deliveryLoop(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.drain(ctx)
		timer.Reset(time.Second)
	}
}

func (s *Service) drain(ctx context.Context) {
	settings, err := s.Settings(ctx)
	if err != nil {
		s.logger.Error("loading webhook settings", "error", err)
		return
	}
	if !settings.Enabled {
		return
	}
	lease := time.Duration(settings.TimeoutSeconds)*time.Second*2 + time.Minute
	deliveries, claimToken, err := s.store.LeaseDueWebhookDeliveries(
		ctx,
		s.now(),
		settings.MaxConcurrency*2,
		lease,
	)
	if err != nil {
		s.logger.Error("leasing webhook deliveries", "error", err)
		return
	}
	if len(deliveries) == 0 {
		return
	}
	sem := make(chan struct{}, settings.MaxConcurrency)
	var wait sync.WaitGroup
	for _, delivery := range deliveries {
		wait.Add(1)
		go func(delivery domain.WebhookDelivery) {
			defer wait.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			s.deliver(ctx, settings, delivery, claimToken)
		}(delivery)
	}
	wait.Wait()
}

func (s *Service) deliver(
	ctx context.Context,
	settings domain.WebhookSettings,
	delivery domain.WebhookDelivery,
	claimToken string,
) {
	if ctx.Err() != nil {
		_ = s.store.ReleaseWebhookDeliveryClaim(context.Background(), delivery.ID, claimToken)
		return
	}
	webhook, err := s.Get(ctx, delivery.TunnelID, delivery.WebhookID)
	if err != nil || webhook.State != domain.WebhookStateActive {
		_ = s.store.ReleaseWebhookDeliveryClaim(context.Background(), delivery.ID, claimToken)
		return
	}
	now := s.now()
	delivery.AttemptCount++
	delivery.LastAttemptAt = &now
	delivery.State = domain.WebhookDeliveryRetrying
	status, responseBody, retryAfter, requestErr := s.send(ctx, settings, webhook, delivery)
	delivery.ResponseStatus = status
	delivery.ResponseBody = responseBody
	retryable := false
	if requestErr != nil {
		delivery.LastError = requestErr.Error()
		retryable = true
	} else {
		switch {
		case status >= 200 && status < 300:
			delivery.LastError = ""
			delivery.State = domain.WebhookDeliverySucceeded
			s.finishDelivery(ctx, delivery, claimToken, true, true, settings)
			return
		case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests:
			delivery.LastError = fmt.Sprintf("webhook endpoint returned HTTP %d", status)
			retryable = true
		case status >= 500:
			delivery.LastError = fmt.Sprintf("webhook endpoint returned HTTP %d", status)
			retryable = true
		default:
			delivery.LastError = fmt.Sprintf("webhook endpoint returned non-retriable HTTP %d", status)
			retryable = false
		}
	}
	if retryable && delivery.AttemptCount < settings.MaxAttempts {
		delivery.State = domain.WebhookDeliveryRetrying
		delay := s.retryDelay(settings, delivery.AttemptCount)
		if retryAfter > 0 {
			delay = retryAfter
		}
		delivery.NextAttemptAt = now.Add(delay)
		s.finishDelivery(ctx, delivery, claimToken, false, false, settings)
		return
	}
	delivery.State = domain.WebhookDeliveryFailed
	if delivery.LastError == "" {
		delivery.LastError = "webhook retry budget exhausted"
	}
	s.finishDelivery(ctx, delivery, claimToken, true, false, settings)
}

func (s *Service) finishDelivery(
	ctx context.Context,
	delivery domain.WebhookDelivery,
	claimToken string,
	terminal bool,
	success bool,
	settings domain.WebhookSettings,
) {
	if err := s.store.CompleteWebhookDelivery(
		ctx,
		delivery,
		claimToken,
		terminal,
		success,
		settings.FailureThreshold,
	); err != nil {
		if !errors.Is(err, domain.ErrConflict) {
			s.logger.Error("saving webhook delivery", "deliveryId", delivery.ID, "error", err)
		}
		return
	}
	s.emit("webhook:delivery", delivery)
}

func (s *Service) send(
	ctx context.Context,
	settings domain.WebhookSettings,
	webhook domain.Webhook,
	delivery domain.WebhookDelivery,
) (int, string, time.Duration, error) {
	client := newHTTPClient(
		time.Duration(settings.TimeoutSeconds)*time.Second,
		webhook.AllowPrivateTargets,
	)
	timestamp := s.now().Unix()
	signature, err := signWebhook(webhook.SigningSecretValue(), delivery.ID, timestamp, []byte(delivery.RequestBody))
	if err != nil {
		return 0, "", 0, err
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		delivery.RequestURL,
		bytes.NewReader([]byte(delivery.RequestBody)),
	)
	if err != nil {
		return 0, "", 0, fmt.Errorf("creating webhook request: %w", err)
	}
	for name, value := range delivery.RequestHeaders {
		request.Header.Set(name, value)
	}
	request.Header.Set("webhook-id", delivery.ID)
	request.Header.Set("webhook-timestamp", strconv.FormatInt(timestamp, 10))
	request.Header.Set("webhook-signature", signature)
	response, err := client.Do(request)
	if err != nil {
		return 0, "", 0, fmt.Errorf("sending webhook: %w", err)
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxWebhookResponseBytes+1))
	if len(body) > maxWebhookResponseBytes {
		body = body[:maxWebhookResponseBytes]
	}
	if readErr != nil {
		return response.StatusCode, string(body), parseRetryAfter(
			response.Header.Get("Retry-After"),
		), fmt.Errorf("reading webhook response: %w", readErr)
	}
	return response.StatusCode, string(body), parseRetryAfter(response.Header.Get("Retry-After")), nil
}

func signWebhook(secret, id string, timestamp int64, body []byte) (string, error) {
	keyText := strings.TrimPrefix(secret, "whsec_")
	key, err := base64.RawStdEncoding.DecodeString(keyText)
	if err != nil {
		key, err = base64.StdEncoding.DecodeString(keyText)
	}
	if err != nil {
		return "", errors.New("webhook signing secret is malformed")
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s.%d.", id, timestamp)
	_, _ = mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (s *Service) retryDelay(settings domain.WebhookSettings, attempt int) time.Duration {
	exponent := max(attempt-1, 0)
	if exponent > 12 {
		exponent = 12
	}
	delay := time.Duration(settings.RetryBaseSeconds) * time.Second * time.Duration(1<<exponent)
	if delay > maxWebhookRetryDelay {
		delay = maxWebhookRetryDelay
	}
	return min(s.jitter(delay), maxWebhookRetryDelay)
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if isDecimal(value) {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > uint64(maxWebhookRetryDelay/time.Second) {
			return maxWebhookRetryDelay
		}
		if seconds == 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		if delay := time.Until(at); delay > 0 {
			return min(delay, maxWebhookRetryDelay)
		}
	}
	return 0
}

func isDecimal(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func newHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: min(timeout, 10*time.Second), KeepAlive: 30 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := resolveAllowedAddresses(ctx, host, allowPrivate)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, address := range addresses {
			connection, dialErr := dialer.DialContext(
				ctx,
				network,
				net.JoinHostPort(address.String(), port),
			)
			if dialErr == nil {
				return connection, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("webhook redirect limit exceeded")
			}
			if request.Method != http.MethodPost {
				return errors.New("webhook redirects must preserve POST")
			}
			if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && request.URL.Scheme != "https" {
				return errors.New("webhook redirects cannot downgrade HTTPS")
			}
			return validateTargetURL(request.Context(), request.URL.String(), allowPrivate)
		},
	}
}

func validateTargetURL(ctx context.Context, rawURL string, allowPrivate bool) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("%w: webhook URL is invalid", domain.ErrInvalidInput)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("%w: webhook URL must use HTTP(S)", domain.ErrInvalidInput)
	}
	if parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%w: webhook URL must have a host and no userinfo", domain.ErrInvalidInput)
	}
	host := parsed.Hostname()
	if strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") && !allowPrivate {
		return fmt.Errorf("%w: webhook URL targets a private address", domain.ErrInvalidInput)
	}
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("%w: webhook URL port is invalid", domain.ErrInvalidInput)
	}
	if !allowPrivate && parsed.Scheme == "http" {
		return fmt.Errorf("%w: public webhook URLs must use HTTPS", domain.ErrInvalidInput)
	}
	addresses, err := resolveAllowedAddresses(ctx, host, allowPrivate)
	if err != nil {
		return err
	}
	if len(addresses) == 0 {
		return fmt.Errorf("%w: webhook host did not resolve", domain.ErrInvalidInput)
	}
	return nil
}

func resolveAllowedAddresses(ctx context.Context, host string, allowPrivate bool) ([]netip.Addr, error) {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" {
		return nil, fmt.Errorf("%w: webhook host is empty", domain.ErrInvalidInput)
	}
	if address, err := netip.ParseAddr(strings.Split(host, "%")[0]); err == nil {
		if err := validateIPAddress(address, allowPrivate); err != nil {
			return nil, err
		}
		return []netip.Addr{address.Unmap()}, nil
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolving webhook host: %w", err)
	}
	result := make([]netip.Addr, 0, len(addresses))
	for _, address := range addresses {
		address = address.Unmap()
		if err := validateIPAddress(address, allowPrivate); err != nil {
			return nil, err
		}
		result = append(result, address)
	}
	return result, nil
}

func validateIPAddress(address netip.Addr, allowPrivate bool) error {
	address = address.Unmap()
	if !address.IsValid() || address.IsUnspecified() || address.IsMulticast() ||
		address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() {
		return fmt.Errorf("%w: webhook URL targets a disallowed address", domain.ErrInvalidInput)
	}
	if !allowPrivate && (address.IsPrivate() || address.IsLoopback() || isNonPublicWebhookTarget(address)) {
		return fmt.Errorf("%w: webhook URL targets a private address", domain.ErrInvalidInput)
	}
	return nil
}

func isNonPublicWebhookTarget(address netip.Addr) bool {
	for _, prefix := range nonPublicWebhookTargetPrefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func (s *Service) emit(name string, payload any) {
	if s.eventSink != nil {
		s.eventSink(name, payload)
	}
}
