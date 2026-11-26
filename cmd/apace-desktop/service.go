package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

func (u *ApaceUI) ListProviders() ([]domain.Provider, error) {
	return u.service.ListProviders(u.ctx)
}

func (u *ApaceUI) GetProvider(id string) (domain.Provider, error) {
	return u.service.GetProvider(u.ctx, domain.ProviderID(id))
}

func (u *ApaceUI) CheckProvider(id string) (domain.CoreStatus, error) {
	return u.service.CheckProvider(u.ctx, domain.ProviderID(id))
}

func (u *ApaceUI) UpdateProvider(id string, input domain.UpdateProviderInput) (domain.Provider, error) {
	return u.service.UpdateProvider(u.ctx, domain.ProviderID(id), input)
}

func (u *ApaceUI) InstallProviderCore(id string) (domain.AsyncOperation, error) {
	return u.service.StartCoreInstall(u.ctx, domain.ProviderID(id))
}

func (u *ApaceUI) RollbackProviderCore(id string) (domain.AsyncOperation, error) {
	return u.service.StartCoreRollback(u.ctx, domain.ProviderID(id))
}

func (u *ApaceUI) GetOperation(id string) (domain.AsyncOperation, error) {
	return u.service.Operation(u.ctx, id)
}

func (u *ApaceUI) GetHostKey(id string) (map[string]any, error) {
	fingerprint, found, err := u.service.GetHostKey(u.ctx, domain.ProviderID(id))
	if err != nil {
		return nil, err
	}
	return map[string]any{"fingerprint": fingerprint, "isTrusted": found}, nil
}

func (u *ApaceUI) ResetHostKey(id string) error {
	return u.service.ResetHostKey(u.ctx, domain.ProviderID(id))
}

func (u *ApaceUI) ListTunnels() ([]domain.TunnelProfile, error) {
	return u.service.ListTunnels(u.ctx)
}

func (u *ApaceUI) GetTunnel(id string) (domain.TunnelProfile, error) {
	return u.service.GetTunnel(u.ctx, id)
}

func (u *ApaceUI) BeginStaticSite() (domain.StaticSiteDraft, error) {
	return u.service.BeginStaticSite(u.ctx)
}

func (u *ApaceUI) AddStaticSiteFile(
	draftID string,
	filePath string,
	dataBase64 string,
) (domain.StaticSiteDraft, error) {
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return domain.StaticSiteDraft{}, fmt.Errorf("%w: uploaded file data is invalid", domain.ErrInvalidInput)
	}
	return u.service.AddStaticSiteFile(u.ctx, draftID, filePath, data)
}

func (u *ApaceUI) CompleteStaticSite(draftID string) (domain.StaticSite, error) {
	return u.service.CompleteStaticSite(u.ctx, draftID)
}

func (u *ApaceUI) DiscardStaticSiteDraft(draftID string) error {
	return u.service.DiscardStaticSiteDraft(u.ctx, draftID)
}

func (u *ApaceUI) GetStaticSite(id string) (domain.StaticSite, error) {
	return u.service.GetStaticSite(u.ctx, id)
}

func (u *ApaceUI) DeleteStaticSite(id string) error {
	return u.service.DeleteStaticSite(u.ctx, id)
}

func (u *ApaceUI) CreateTunnel(input domain.CreateTunnelInput) (domain.TunnelProfile, error) {
	return u.service.CreateTunnel(u.ctx, input)
}

func (u *ApaceUI) UpdateTunnel(id string, input domain.UpdateTunnelInput) (domain.TunnelProfile, error) {
	return u.service.UpdateTunnel(u.ctx, id, input)
}

func (u *ApaceUI) DeleteTunnel(id string) error {
	return u.service.DeleteTunnel(u.ctx, id)
}

func (u *ApaceUI) SetTunnelEnabled(id string, enabled bool) (domain.TunnelProfile, error) {
	return u.service.SetTunnelEnabled(u.ctx, id, enabled)
}

func (u *ApaceUI) StartTunnel(id string, replaceActive bool) (domain.TunnelRun, error) {
	return u.service.StartTunnel(u.ctx, id, domain.StartTunnelInput{ReplaceActive: replaceActive})
}

func (u *ApaceUI) StopTunnel(id string) error {
	return u.service.StopTunnel(u.ctx, id)
}

func (u *ApaceUI) RefreshTunnelLink(id string) (domain.TunnelRun, error) {
	return u.service.RefreshTunnelLink(u.ctx, id)
}

func (u *ApaceUI) ChangeTunnelProvider(id, providerID string) (domain.TunnelProfile, error) {
	return u.service.ChangeTunnelProvider(u.ctx, id, domain.ProviderID(providerID))
}

func (u *ApaceUI) CheckTunnelHealth(id string) (domain.HealthSnapshot, error) {
	return u.service.CheckTunnelHealth(u.ctx, id)
}

func (u *ApaceUI) CheckTunnelRunHealth(id, runID string) (domain.HealthSnapshot, error) {
	return u.service.CheckTunnelRunHealth(u.ctx, id, runID)
}

func (u *ApaceUI) ListRuns(id string, limit int) ([]domain.TunnelRun, error) {
	return u.service.ListRuns(u.ctx, id, limit)
}

func (u *ApaceUI) ListLogs(id string, limit int) ([]domain.LogEntry, error) {
	return u.service.ListLogs(u.ctx, id, limit)
}

func (u *ApaceUI) GetAPISettings() (domain.APISettings, error) {
	return u.service.GetAPISettings(u.ctx)
}

func (u *ApaceUI) UpdateAPISettings(enabled bool, listen string) (domain.APISettings, error) {
	_, err := u.service.UpdateAPISettings(u.ctx, enabled, listen)
	if err != nil {
		return domain.APISettings{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := u.applyLocalInterfaces(applyCtx); err != nil {
		u.service.SetAPIState("ERROR", err.Error())
		return domain.APISettings{}, fmt.Errorf("applying API settings: %w", err)
	}
	return u.service.GetAPISettings(u.ctx)
}

func (u *ApaceUI) GetMCPSettings() (domain.MCPSettings, error) {
	return u.service.GetMCPSettings(u.ctx)
}

func (u *ApaceUI) UpdateMCPSettings(
	enabled bool,
	permission domain.MCPPermission,
	acknowledgeRisk bool,
) (domain.MCPSettings, error) {
	_, err := u.service.UpdateMCPSettings(u.ctx, enabled, permission, acknowledgeRisk)
	if err != nil {
		return domain.MCPSettings{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := u.applyLocalInterfaces(applyCtx); err != nil {
		u.service.SetMCPState("ERROR", err.Error())
		return domain.MCPSettings{}, fmt.Errorf("applying MCP settings: %w", err)
	}
	return u.service.GetMCPSettings(u.ctx)
}

func (u *ApaceUI) ListVariables() []domain.VariableCatalogEntry {
	return u.service.ListVariableCatalog(u.ctx)
}

func (u *ApaceUI) PreviewVariable(
	input domain.VariablePreviewInput,
) (domain.VariablePreviewResult, error) {
	return u.service.PreviewVariableTemplate(u.ctx, input)
}

func (u *ApaceUI) GetWebhookSettings() (domain.WebhookSettings, error) {
	return u.service.GetWebhookSettings(u.ctx)
}

func (u *ApaceUI) UpdateWebhookSettings(
	input domain.UpdateWebhookSettingsInput,
) (domain.WebhookSettings, error) {
	return u.service.PatchWebhookSettings(u.ctx, input)
}

func (u *ApaceUI) ListWebhooks(tunnelID string) ([]domain.Webhook, error) {
	return u.service.ListWebhooks(u.ctx, tunnelID)
}

func (u *ApaceUI) CreateWebhook(
	tunnelID string,
	input domain.CreateWebhookInput,
) (domain.Webhook, error) {
	return u.service.CreateWebhook(u.ctx, tunnelID, input)
}

func (u *ApaceUI) UpdateWebhook(
	tunnelID,
	webhookID string,
	input domain.UpdateWebhookInput,
) (domain.Webhook, error) {
	return u.service.UpdateWebhook(u.ctx, tunnelID, webhookID, input)
}

func (u *ApaceUI) DeleteWebhook(tunnelID, webhookID string) error {
	return u.service.DeleteWebhook(u.ctx, tunnelID, webhookID)
}

func (u *ApaceUI) SendWebhookTest(
	tunnelID,
	webhookID,
	eventType string,
) (domain.WebhookDelivery, error) {
	return u.service.SendWebhookTest(u.ctx, tunnelID, webhookID, eventType)
}

func (u *ApaceUI) ListWebhookDeliveries(
	tunnelID,
	webhookID string,
	limit int,
) ([]domain.WebhookDelivery, error) {
	return u.service.ListWebhookDeliveries(u.ctx, tunnelID, webhookID, limit)
}

func (u *ApaceUI) ReplayWebhookDelivery(
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	return u.service.ReplayWebhookDelivery(u.ctx, tunnelID, webhookID, deliveryID)
}

func (u *ApaceUI) BackupData() (domain.BackupInfo, error) {
	return u.service.BackupData(u.ctx)
}

func (u *ApaceUI) RotateAPIToken() (domain.APISettings, error) {
	return u.service.RotateAPIToken(u.ctx)
}

func (u *ApaceUI) RevealAPIToken() string {
	return u.service.RevealAPIToken()
}

func (u *ApaceUI) RotateMCPToken() (domain.MCPSettings, error) {
	return u.service.RotateMCPToken(u.ctx)
}

func (u *ApaceUI) RevealMCPToken() string {
	return u.service.RevealMCPToken()
}

func (u *ApaceUI) applyLocalInterfaces(ctx context.Context) error {
	apiSettings, err := u.service.GetAPISettings(ctx)
	if err != nil {
		return err
	}
	mcpSettings, err := u.service.GetMCPSettings(ctx)
	if err != nil {
		return err
	}
	return u.api.Apply(ctx, apiSettings.Enabled, mcpSettings.Enabled, apiSettings.Listen)
}
