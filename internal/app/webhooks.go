package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
)

func (s *Service) GetWebhookSettings(ctx context.Context) (domain.WebhookSettings, error) {
	return s.webhooks.Settings(ctx)
}

func (s *Service) UpdateWebhookSettings(
	ctx context.Context,
	settings domain.WebhookSettings,
) (domain.WebhookSettings, error) {
	updated, err := s.webhooks.UpdateSettings(ctx, settings)
	if err != nil {
		return domain.WebhookSettings{}, err
	}
	s.emit("webhook:settings", updated)
	return updated, nil
}

func (s *Service) PatchWebhookSettings(
	ctx context.Context,
	input domain.UpdateWebhookSettingsInput,
) (domain.WebhookSettings, error) {
	settings, err := s.webhooks.Settings(ctx)
	if err != nil {
		return domain.WebhookSettings{}, err
	}
	if input.Enabled != nil {
		settings.Enabled = *input.Enabled
	}
	if input.TimeoutSeconds != nil {
		settings.TimeoutSeconds = *input.TimeoutSeconds
	}
	if input.MaxAttempts != nil {
		settings.MaxAttempts = *input.MaxAttempts
	}
	if input.RetryBaseSeconds != nil {
		settings.RetryBaseSeconds = *input.RetryBaseSeconds
	}
	if input.FailureThreshold != nil {
		settings.FailureThreshold = *input.FailureThreshold
	}
	if input.MaxConcurrency != nil {
		settings.MaxConcurrency = *input.MaxConcurrency
	}
	if input.UserAgent != nil {
		settings.UserAgent = *input.UserAgent
	}
	return s.UpdateWebhookSettings(ctx, settings)
}

func (s *Service) ListWebhooks(ctx context.Context, tunnelID string) ([]domain.Webhook, error) {
	return s.webhooks.List(ctx, tunnelID)
}

func (s *Service) ListWebhooksSince(
	ctx context.Context,
	tunnelID string,
	since time.Time,
) ([]domain.Webhook, error) {
	return s.store.WebhooksSince(ctx, tunnelID, since)
}

func (s *Service) GetWebhook(
	ctx context.Context,
	tunnelID,
	webhookID string,
) (domain.Webhook, error) {
	return s.webhooks.Get(ctx, tunnelID, webhookID)
}

func (s *Service) CreateWebhook(
	ctx context.Context,
	tunnelID string,
	input domain.CreateWebhookInput,
) (domain.Webhook, error) {
	created, err := s.webhooks.Create(ctx, tunnelID, input)
	if err != nil {
		return domain.Webhook{}, err
	}
	return created, nil
}

func (s *Service) UpdateWebhook(
	ctx context.Context,
	tunnelID,
	webhookID string,
	input domain.UpdateWebhookInput,
) (domain.Webhook, error) {
	return s.webhooks.Update(ctx, tunnelID, webhookID, input)
}

func (s *Service) DeleteWebhook(ctx context.Context, tunnelID, webhookID string) error {
	return s.webhooks.Delete(ctx, tunnelID, webhookID)
}

func (s *Service) SendWebhookTest(
	ctx context.Context,
	tunnelID,
	webhookID,
	eventType string,
) (domain.WebhookDelivery, error) {
	return s.webhooks.SendTest(ctx, tunnelID, webhookID, eventType)
}

func (s *Service) ListWebhookDeliveries(
	ctx context.Context,
	tunnelID,
	webhookID string,
	limit int,
) ([]domain.WebhookDelivery, error) {
	return s.webhooks.Deliveries(ctx, tunnelID, webhookID, limit)
}

func (s *Service) ListWebhookDeliveriesPage(
	ctx context.Context,
	tunnelID,
	webhookID string,
	limit int,
	offset int,
) ([]domain.WebhookDelivery, bool, error) {
	return s.store.WebhookDeliveriesPage(ctx, tunnelID, webhookID, limit, offset)
}

func (s *Service) GetWebhookDelivery(
	ctx context.Context,
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	return s.webhooks.GetDelivery(ctx, tunnelID, webhookID, deliveryID)
}

func (s *Service) ReplayWebhookDelivery(
	ctx context.Context,
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	return s.webhooks.Replay(ctx, tunnelID, webhookID, deliveryID)
}

func (s *Service) webhookEventLoop() {
	defer s.bg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case event := <-s.webhookEvents:
			eventCtx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
			_, err := s.webhooks.Emit(eventCtx, event)
			cancel()
			if err != nil && s.ctx.Err() == nil {
				slog.Default().Warn(
					"webhook event could not be queued",
					"eventType",
					event.Type,
					"tunnelId",
					event.TunnelID,
					"error",
					err,
				)
			}
		}
	}
}

func (s *Service) enqueueTunnelWebhook(
	eventType,
	tunnelID string,
	providerID domain.ProviderID,
	runID string,
	data any,
) {
	id, err := uuid.NewV7()
	if err != nil {
		return
	}
	event := domain.WebhookEvent{
		ID: id.String(), Type: eventType, SchemaVersion: "1",
		OccurredAt: time.Now().UTC(), TunnelID: tunnelID,
		ProviderID: providerID, RunID: runID, Data: data,
	}
	select {
	case s.webhookEvents <- event:
	case <-s.ctx.Done():
	default:
		slog.Default().Warn(
			"webhook event queue is full; dropping event",
			"eventType", eventType,
			"tunnelId", tunnelID,
		)
	}
}

func (s *Service) emitTunnelState(
	run domain.TunnelRun,
	previousState domain.RunState,
) {
	s.emit("tunnel:state", run)
	if previousState == run.State {
		return
	}
	s.enqueueTunnelWebhook(
		domain.WebhookEventTunnelStateChanged,
		run.ProfileID,
		run.ProviderID,
		run.ID,
		domain.TunnelStateChangedEventData{Run: run, PreviousState: previousState},
	)
}

func (s *Service) emitTunnelURL(run domain.TunnelRun, previousURL string) {
	s.emit("tunnel:url", run)
	if previousURL == run.PublicURL {
		return
	}
	s.enqueueTunnelWebhook(
		domain.WebhookEventTunnelURLChanged,
		run.ProfileID,
		run.ProviderID,
		run.ID,
		domain.TunnelURLChangedEventData{Run: run, PreviousURL: previousURL},
	)
}

func (s *Service) emitTunnelHealth(
	run domain.TunnelRun,
	previousState domain.RunState,
	health domain.HealthSnapshot,
) {
	s.emit("tunnel:health", map[string]any{"run": run, "health": health})
	s.enqueueTunnelWebhook(
		domain.WebhookEventTunnelHealthChanged,
		run.ProfileID,
		run.ProviderID,
		run.ID,
		domain.TunnelHealthEventData{Run: run, Health: health},
	)
	if previousState != run.State {
		s.emitTunnelState(run, previousState)
	}
}

func (s *Service) emitTunnelLog(entry domain.LogEntry) {
	s.emit("tunnel:log", entry)
	run, err := s.store.Run(s.ctx, entry.RunID)
	if err != nil || run.ProfileID == "" {
		return
	}
	s.enqueueTunnelWebhook(
		domain.WebhookEventTunnelLogCreated,
		run.ProfileID,
		entry.ProviderID,
		entry.RunID,
		domain.TunnelLogCreatedEventData{Log: entry},
	)
}

func (s *Service) addTunnelLog(
	ctx context.Context,
	entry domain.LogEntry,
) (domain.LogEntry, error) {
	saved, err := s.store.AddLog(ctx, entry)
	if err != nil {
		return domain.LogEntry{}, err
	}
	s.emitTunnelLog(saved)
	return saved, nil
}

func (s *Service) emitTunnelRunEnded(run domain.TunnelRun) {
	s.enqueueTunnelWebhook(
		domain.WebhookEventTunnelRunEnded,
		run.ProfileID,
		run.ProviderID,
		run.ID,
		domain.TunnelRunEndedEventData{Run: run},
	)
}
