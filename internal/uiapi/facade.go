package uiapi

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"time"

	httpapi "github.com/xigemax/apace/internal/api/http"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/domain"
)

type URLHandler func(string) error

type StaticSitePage struct {
	Sites   []domain.StaticSite `json:"sites"`
	HasMore bool                `json:"hasMore"`
}

// Facade exposes the desktop service methods to both Wails and the browser UI.
type Facade struct {
	ctx     context.Context
	service *app.Service
	api     *httpapi.Manager
	openURL URLHandler
}

func New(
	ctx context.Context,
	service *app.Service,
	manager *httpapi.Manager,
	openURL URLHandler,
) *Facade {
	return &Facade{ctx: ctx, service: service, api: manager, openURL: openURL}
}

func (u *Facade) Snapshot() (domain.AppSnapshot, error) {
	return u.service.Snapshot(u.ctx)
}

func (u *Facade) LastLocalURL() string {
	return u.service.LastLocalURL(u.ctx)
}

func (u *Facade) OpenExternalURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("unsupported URL")
	}
	if u.openURL == nil {
		return errors.New("external URL handler is unavailable")
	}
	return u.openURL(parsed.String())
}

func (u *Facade) ListProviders() ([]domain.Provider, error) {
	return u.service.ListProviders(u.ctx)
}

func (u *Facade) GetProvider(id string) (domain.Provider, error) {
	return u.service.GetProvider(u.ctx, domain.ProviderID(id))
}

func (u *Facade) CheckProvider(id string) (domain.CoreStatus, error) {
	return u.service.CheckProvider(u.ctx, domain.ProviderID(id))
}

func (u *Facade) UpdateProvider(id string, input domain.UpdateProviderInput) (domain.Provider, error) {
	return u.service.UpdateProvider(u.ctx, domain.ProviderID(id), input)
}

func (u *Facade) InstallProviderCore(id string) (domain.AsyncOperation, error) {
	return u.service.StartCoreInstall(u.ctx, domain.ProviderID(id))
}

func (u *Facade) RollbackProviderCore(id string) (domain.AsyncOperation, error) {
	return u.service.StartCoreRollback(u.ctx, domain.ProviderID(id))
}

func (u *Facade) OptimizeCoreSource(id string) (domain.CoreDownloadSourceOptimization, error) {
	return u.service.OptimizeProviderCoreDownloadSource(u.ctx, domain.ProviderID(id))
}

func (u *Facade) GetOperation(id string) (domain.AsyncOperation, error) {
	return u.service.Operation(u.ctx, id)
}

func (u *Facade) GetHostKey(id string) (map[string]any, error) {
	fingerprint, found, err := u.service.GetHostKey(u.ctx, domain.ProviderID(id))
	if err != nil {
		return nil, err
	}
	return map[string]any{"fingerprint": fingerprint, "isTrusted": found}, nil
}

func (u *Facade) ResetHostKey(id string) error {
	return u.service.ResetHostKey(u.ctx, domain.ProviderID(id))
}

func (u *Facade) ListTunnels() ([]domain.TunnelProfile, error) {
	return u.service.ListTunnels(u.ctx)
}

func (u *Facade) GetTunnel(id string) (domain.TunnelProfile, error) {
	return u.service.GetTunnel(u.ctx, id)
}

func (u *Facade) BeginStaticSite() (domain.StaticSiteDraft, error) {
	return u.service.BeginStaticSite(u.ctx)
}

func (u *Facade) AddStaticSiteFile(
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

func (u *Facade) CompleteStaticSite(draftID string) (domain.StaticSite, error) {
	return u.service.CompleteStaticSite(u.ctx, draftID)
}

func (u *Facade) DiscardStaticSiteDraft(draftID string) error {
	return u.service.DiscardStaticSiteDraft(u.ctx, draftID)
}

func (u *Facade) GetStaticSite(id string) (domain.StaticSite, error) {
	return u.service.GetStaticSite(u.ctx, id)
}

func (u *Facade) ListStaticSites(limit int, offset int) (StaticSitePage, error) {
	sites, hasMore, err := u.service.ListStaticSites(u.ctx, limit, offset)
	if err != nil {
		return StaticSitePage{}, err
	}
	return StaticSitePage{Sites: sites, HasMore: hasMore}, nil
}

func (u *Facade) DeleteStaticSite(id string) error {
	return u.service.DeleteStaticSite(u.ctx, id)
}

func (u *Facade) CreateTunnel(input domain.CreateTunnelInput) (domain.TunnelProfile, error) {
	return u.service.CreateTunnel(u.ctx, input)
}

func (u *Facade) UpdateTunnel(id string, input domain.UpdateTunnelInput) (domain.TunnelProfile, error) {
	return u.service.UpdateTunnel(u.ctx, id, input)
}

func (u *Facade) DeleteTunnel(id string) error {
	return u.service.DeleteTunnel(u.ctx, id)
}

func (u *Facade) SetTunnelEnabled(id string, enabled bool) (domain.TunnelProfile, error) {
	return u.service.SetTunnelEnabled(u.ctx, id, enabled)
}

func (u *Facade) StartTunnel(id string, replaceActive bool) (domain.TunnelRun, error) {
	return u.service.StartTunnel(u.ctx, id, domain.StartTunnelInput{ReplaceActive: replaceActive})
}

func (u *Facade) StopTunnel(id string) error {
	return u.service.StopTunnel(u.ctx, id)
}

func (u *Facade) RefreshTunnelLink(id string) (domain.TunnelRun, error) {
	return u.service.RefreshTunnelLink(u.ctx, id)
}

func (u *Facade) RefreshTunnelProviderLink(id, providerID string) (domain.TunnelRun, error) {
	return u.service.RefreshTunnelProviderLink(u.ctx, id, domain.ProviderID(providerID))
}

func (u *Facade) ChangeTunnelProvider(id, providerID string) (domain.TunnelProfile, error) {
	return u.service.ChangeTunnelProvider(u.ctx, id, domain.ProviderID(providerID))
}

func (u *Facade) RemoveTunnelProvider(id, providerID string) (domain.TunnelProfile, error) {
	return u.service.RemoveTunnelProvider(u.ctx, id, domain.ProviderID(providerID))
}

func (u *Facade) CheckTunnelHealth(id string) (domain.HealthSnapshot, error) {
	return u.service.CheckTunnelHealth(u.ctx, id)
}

func (u *Facade) CheckTunnelRunHealth(id, runID string) (domain.HealthSnapshot, error) {
	return u.service.CheckTunnelRunHealth(u.ctx, id, runID)
}

func (u *Facade) ListRuns(id string, limit int) ([]domain.TunnelRun, error) {
	return u.service.ListRuns(u.ctx, id, limit)
}

func (u *Facade) ListLogs(id string, limit int) ([]domain.LogEntry, error) {
	return u.service.ListLogs(u.ctx, id, limit)
}

func (u *Facade) GetAPISettings() (domain.APISettings, error) {
	return u.service.GetAPISettings(u.ctx)
}

func (u *Facade) UpdateAPISettings(enabled bool, listen string) (domain.APISettings, error) {
	if _, err := u.service.UpdateAPISettings(u.ctx, enabled, listen); err != nil {
		return domain.APISettings{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := ApplyLocalInterfaces(applyCtx, u.service, u.api); err != nil {
		u.service.SetAPIState("ERROR", err.Error())
		return domain.APISettings{}, fmt.Errorf("applying API settings: %w", err)
	}
	return u.service.GetAPISettings(u.ctx)
}

func (u *Facade) UpdateLocalInterfaceSettings(
	listen string,
) (domain.LocalInterfaceSettings, error) {
	if _, err := u.service.UpdateLocalInterfaceSettings(u.ctx, listen); err != nil {
		return domain.LocalInterfaceSettings{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := ApplyLocalInterfaces(applyCtx, u.service, u.api); err != nil {
		u.service.SetAPIState("ERROR", err.Error())
		u.service.SetMCPState("ERROR", err.Error())
		return domain.LocalInterfaceSettings{}, fmt.Errorf(
			"applying local interface settings: %w",
			err,
		)
	}
	return u.service.GetLocalInterfaceSettings(u.ctx)
}

func (u *Facade) GetMCPSettings() (domain.MCPSettings, error) {
	return u.service.GetMCPSettings(u.ctx)
}

func (u *Facade) UpdateMCPSettings(
	enabled bool,
	permission domain.MCPPermission,
	acknowledgeRisk bool,
) (domain.MCPSettings, error) {
	if _, err := u.service.UpdateMCPSettings(u.ctx, enabled, permission, acknowledgeRisk); err != nil {
		return domain.MCPSettings{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := ApplyLocalInterfaces(applyCtx, u.service, u.api); err != nil {
		u.service.SetMCPState("ERROR", err.Error())
		return domain.MCPSettings{}, fmt.Errorf("applying MCP settings: %w", err)
	}
	return u.service.GetMCPSettings(u.ctx)
}

func (u *Facade) ListVariables() []domain.VariableCatalogEntry {
	return u.service.ListVariableCatalog(u.ctx)
}

func (u *Facade) PreviewVariable(
	input domain.VariablePreviewInput,
) (domain.VariablePreviewResult, error) {
	return u.service.PreviewVariableTemplate(u.ctx, input)
}

func (u *Facade) GetWebhookSettings() (domain.WebhookSettings, error) {
	return u.service.GetWebhookSettings(u.ctx)
}

func (u *Facade) UpdateWebhookSettings(
	input domain.UpdateWebhookSettingsInput,
) (domain.WebhookSettings, error) {
	return u.service.PatchWebhookSettings(u.ctx, input)
}

func (u *Facade) ListWebhooks(tunnelID string) ([]domain.Webhook, error) {
	return u.service.ListWebhooks(u.ctx, tunnelID)
}

func (u *Facade) CreateWebhook(
	tunnelID string,
	input domain.CreateWebhookInput,
) (domain.Webhook, error) {
	return u.service.CreateWebhook(u.ctx, tunnelID, input)
}

func (u *Facade) UpdateWebhook(
	tunnelID,
	webhookID string,
	input domain.UpdateWebhookInput,
) (domain.Webhook, error) {
	return u.service.UpdateWebhook(u.ctx, tunnelID, webhookID, input)
}

func (u *Facade) DeleteWebhook(tunnelID, webhookID string) error {
	return u.service.DeleteWebhook(u.ctx, tunnelID, webhookID)
}

func (u *Facade) SendWebhookTest(
	tunnelID,
	webhookID,
	eventType string,
) (domain.WebhookDelivery, error) {
	return u.service.SendWebhookTest(u.ctx, tunnelID, webhookID, eventType)
}

func (u *Facade) ListWebhookDeliveries(
	tunnelID,
	webhookID string,
	limit int,
) ([]domain.WebhookDelivery, error) {
	return u.service.ListWebhookDeliveries(u.ctx, tunnelID, webhookID, limit)
}

func (u *Facade) ReplayWebhookDelivery(
	tunnelID,
	webhookID,
	deliveryID string,
) (domain.WebhookDelivery, error) {
	return u.service.ReplayWebhookDelivery(u.ctx, tunnelID, webhookID, deliveryID)
}

func (u *Facade) BackupData() (domain.BackupInfo, error) {
	return u.service.BackupData(u.ctx)
}

func (u *Facade) RestoreData(dataBase64 string) (domain.RestoreInfo, error) {
	if len(dataBase64) > 54<<20 {
		return domain.RestoreInfo{}, fmt.Errorf("%w: backup file exceeds 40 MiB", domain.ErrInvalidInput)
	}
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return domain.RestoreInfo{}, fmt.Errorf("%w: backup file encoding is invalid", domain.ErrInvalidInput)
	}
	info, err := u.service.RestoreData(u.ctx, data)
	if err != nil {
		return domain.RestoreInfo{}, err
	}
	applyCtx, cancel := context.WithTimeout(u.ctx, 10*time.Second)
	defer cancel()
	if err := ApplyLocalInterfaces(applyCtx, u.service, u.api); err != nil {
		info.Warnings = append(info.Warnings, "local interface settings were not reapplied: "+err.Error())
	}
	return info, nil
}

func (u *Facade) RotateAPIToken() (domain.APISettings, error) {
	return u.service.RotateAPIToken(u.ctx)
}

func (u *Facade) RevealAPIToken() string {
	return u.service.RevealAPIToken()
}

func (u *Facade) RotateMCPToken() (domain.MCPSettings, error) {
	return u.service.RotateMCPToken(u.ctx)
}

func (u *Facade) RevealMCPToken() string {
	return u.service.RevealMCPToken()
}

func ApplyLocalInterfaces(ctx context.Context, service *app.Service, manager *httpapi.Manager) error {
	apiSettings, err := service.GetAPISettings(ctx)
	if err != nil {
		return err
	}
	mcpSettings, err := service.GetMCPSettings(ctx)
	if err != nil {
		return err
	}
	return manager.Apply(ctx, apiSettings.Enabled, mcpSettings.Enabled, apiSettings.Listen)
}
