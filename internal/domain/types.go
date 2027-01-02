package domain

import (
	"encoding/json"
	"sort"
	"time"
)

type ProviderID string

const (
	ProviderCloudflare   ProviderID = "cloudflare"
	ProviderLocaltunnel  ProviderID = "localtunnel"
	ProviderServeo       ProviderID = "serveo"
	ProviderLocalhostRun ProviderID = "localhost.run"
	ProviderSrvUS        ProviderID = "srv.us"
)

func (p ProviderID) Valid() bool {
	switch p {
	case ProviderCloudflare, ProviderLocaltunnel, ProviderServeo, ProviderLocalhostRun, ProviderSrvUS:
		return true
	default:
		return false
	}
}

func CanonicalProviderIDs(ids []ProviderID) []ProviderID {
	seen := make(map[ProviderID]struct{}, len(ids))
	unique := make([]ProviderID, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	order := map[ProviderID]int{
		ProviderCloudflare:   0,
		ProviderLocaltunnel:  1,
		ProviderServeo:       2,
		ProviderLocalhostRun: 3,
		ProviderSrvUS:        4,
	}
	sort.SliceStable(unique, func(left, right int) bool {
		leftOrder, leftKnown := order[unique[left]]
		rightOrder, rightKnown := order[unique[right]]
		if leftKnown != rightKnown {
			return leftKnown
		}
		return leftOrder < rightOrder
	})
	return unique
}

type CoreMode string

const (
	CoreModeBuiltin  CoreMode = "BUILTIN"
	CoreModeManaged  CoreMode = "MANAGED"
	CoreModeExternal CoreMode = "EXTERNAL"
)

const CoreDownloadSourceAuto = "auto"

type RunState string

const (
	RunStopped     RunState = "STOPPED"
	RunStarting    RunState = "STARTING"
	RunOnline      RunState = "ONLINE"
	RunDegraded    RunState = "DEGRADED"
	RunStopping    RunState = "STOPPING"
	RunError       RunState = "ERROR"
	RunInterrupted RunState = "INTERRUPTED"
)

type HealthState string

const (
	HealthUnknown  HealthState = "UNKNOWN"
	HealthHealthy  HealthState = "HEALTHY"
	HealthUsable   HealthState = "USABLE"
	HealthDegraded HealthState = "DEGRADED"
	HealthStopped  HealthState = "STOPPED"
)

type TunnelSourceType string

const (
	SourceLocal  TunnelSourceType = "LOCAL"
	SourceStatic TunnelSourceType = "STATIC"
)

func (s TunnelSourceType) Valid() bool {
	return s == SourceLocal || s == SourceStatic
}

type Provider struct {
	ID                 ProviderID  `json:"id"`
	Name               string      `json:"name"`
	Description        string      `json:"description"`
	Enabled            bool        `json:"isEnabled"`
	CoreMode           CoreMode    `json:"coreMode"`
	CorePath           string      `json:"corePath"`
	CoreVersion        string      `json:"coreVersion"`
	CoreSHA256         string      `json:"coreSha256,omitempty"`
	CoreDownloadSource string      `json:"coreDownloadSource"`
	Endpoint           string      `json:"endpoint"`
	SSHHost            string      `json:"sshHost,omitempty"`
	SSHPort            int         `json:"sshPort,omitempty"`
	SSHUser            string      `json:"sshUser,omitempty"`
	Priority           int         `json:"priority"`
	Status             HealthState `json:"status"`
	LastCheckedAt      *time.Time  `json:"lastCheckedAt,omitempty"`
	LastError          string      `json:"lastError,omitempty"`
	UpdatedAt          time.Time   `json:"updatedAt"`
}

type TunnelProfile struct {
	ID                    string           `json:"id"`
	Name                  string           `json:"name"`
	SourceType            TunnelSourceType `json:"sourceType"`
	LocalURL              string           `json:"localUrl"`
	StaticSiteID          string           `json:"staticSiteId,omitempty"`
	StaticSite            *StaticSite      `json:"staticSite,omitempty"`
	ProviderID            ProviderID       `json:"providerId"`
	ProviderIDs           []ProviderID     `json:"providerIds,omitempty"`
	Enabled               bool             `json:"isEnabled"`
	AutoStart             bool             `json:"autoStart"`
	HealthPath            string           `json:"healthPath"`
	HealthIntervalSeconds int              `json:"healthIntervalSeconds"`
	ExpectedStatusMin     int              `json:"expectedStatusMin"`
	ExpectedStatusMax     int              `json:"expectedStatusMax"`
	Version               int64            `json:"version"`
	CreatedAt             time.Time        `json:"createdAt"`
	UpdatedAt             time.Time        `json:"updatedAt"`
	CurrentRun            *TunnelRun       `json:"currentRun,omitempty"`
	ProviderRuns          []TunnelRun      `json:"providerRuns,omitempty"`
	Webhooks              []Webhook        `json:"webhooks,omitempty"`
}

type StaticSiteFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type StaticSite struct {
	ID        string           `json:"id"`
	EntryPath string           `json:"entryPath"`
	FileCount int              `json:"fileCount"`
	TotalSize int64            `json:"totalSize"`
	Files     []StaticSiteFile `json:"files"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

type StaticSiteDraft struct {
	ID        string           `json:"id"`
	FileCount int              `json:"fileCount"`
	TotalSize int64            `json:"totalSize"`
	Files     []StaticSiteFile `json:"files"`
}

type TunnelRun struct {
	ID              string      `json:"id"`
	ProfileID       string      `json:"profileId"`
	ProviderID      ProviderID  `json:"providerId"`
	PublicURL       string      `json:"publicUrl,omitempty"`
	State           RunState    `json:"state"`
	HealthScore     int         `json:"healthScore"`
	HealthState     HealthState `json:"healthState"`
	LatencyMS       int64       `json:"latencyMs"`
	LocalReachable  bool        `json:"localReachable"`
	PublicReachable bool        `json:"publicReachable"`
	LastHealthAt    *time.Time  `json:"lastHealthAt,omitempty"`
	LastError       string      `json:"lastError,omitempty"`
	StartedAt       time.Time   `json:"startedAt"`
	EndedAt         *time.Time  `json:"endedAt,omitempty"`
}

type TunnelHealthEventData struct {
	Run    TunnelRun      `json:"run"`
	Health HealthSnapshot `json:"health"`
}

type TunnelStateChangedEventData struct {
	Run           TunnelRun `json:"run"`
	PreviousState RunState  `json:"previousState,omitempty"`
}

type TunnelURLChangedEventData struct {
	Run         TunnelRun `json:"run"`
	PreviousURL string    `json:"previousUrl,omitempty"`
}

type TunnelLogCreatedEventData struct {
	Log LogEntry `json:"log"`
}

type TunnelRunEndedEventData struct {
	Run TunnelRun `json:"run"`
}

type HealthSnapshot struct {
	Score           int         `json:"score"`
	State           HealthState `json:"state"`
	LatencyMS       int64       `json:"latencyMs"`
	LocalReachable  bool        `json:"localReachable"`
	PublicReachable bool        `json:"publicReachable"`
	CheckedAt       time.Time   `json:"checkedAt"`
	LocalError      string      `json:"localError,omitempty"`
	PublicError     string      `json:"publicError,omitempty"`
}

type CoreStatus struct {
	ProviderID ProviderID `json:"providerId"`
	Mode       CoreMode   `json:"mode"`
	Path       string     `json:"path,omitempty"`
	Version    string     `json:"version,omitempty"`
	SHA256     string     `json:"sha256,omitempty"`
	Available  bool       `json:"available"`
	Message    string     `json:"message,omitempty"`
	CheckedAt  time.Time  `json:"checkedAt"`
}

type CoreDownloadSource struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
}

type CoreDownloadSourceTest struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BaseURL   string `json:"baseUrl"`
	Available bool   `json:"available"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

type CoreDownloadSourceOptimization struct {
	ProviderID  ProviderID               `json:"providerId"`
	Recommended string                   `json:"recommended,omitempty"`
	Selected    string                   `json:"selected"`
	TestedAt    time.Time                `json:"testedAt"`
	Sources     []CoreDownloadSourceTest `json:"sources"`
}

type LogEntry struct {
	ID         int64          `json:"id"`
	RunID      string         `json:"runId,omitempty"`
	ProviderID ProviderID     `json:"providerId,omitempty"`
	Level      string         `json:"level"`
	Message    string         `json:"message"`
	Fields     map[string]any `json:"fields,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
}

type AsyncOperation struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	TargetResourceID string          `json:"targetResourceId"`
	State            string          `json:"state"`
	Progress         int             `json:"progress"`
	Result           json.RawMessage `json:"result,omitempty"`
	Error            string          `json:"error,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type APISettings struct {
	Enabled     bool       `json:"enabled"`
	Listen      string     `json:"listen"`
	TokenMasked string     `json:"tokenMasked"`
	State       string     `json:"state"`
	LastError   string     `json:"lastError,omitempty"`
	LastRotated *time.Time `json:"lastRotatedAt,omitempty"`
}

type MCPPermission string

const (
	MCPPermissionBasic    MCPPermission = "BASIC"
	MCPPermissionAdvanced MCPPermission = "ADVANCED"
	MCPPermissionFull     MCPPermission = "FULL"
)

func (p MCPPermission) Valid() bool {
	switch p {
	case MCPPermissionBasic, MCPPermissionAdvanced, MCPPermissionFull:
		return true
	default:
		return false
	}
}

type MCPSettings struct {
	Enabled            bool          `json:"enabled"`
	Permission         MCPPermission `json:"permission"`
	TokenMasked        string        `json:"tokenMasked"`
	State              string        `json:"state"`
	LastError          string        `json:"lastError,omitempty"`
	LastRotated        *time.Time    `json:"lastRotatedAt,omitempty"`
	RiskAcknowledgedAt *time.Time    `json:"riskAcknowledgedAt,omitempty"`
}

type LocalInterfaceSettings struct {
	API APISettings `json:"api"`
	MCP MCPSettings `json:"mcp"`
}

type BackupInfo struct {
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
}

type RestoreInfo struct {
	RestoredAt    time.Time  `json:"restoredAt"`
	SourceSize    int64      `json:"sourceSize"`
	SchemaVersion int64      `json:"schemaVersion"`
	SafetyBackup  BackupInfo `json:"safetyBackup"`
	Warnings      []string   `json:"warnings,omitempty"`
}

type VariableCatalogEntry struct {
	Key         string `json:"key"`
	Token       string `json:"token"`
	Type        string `json:"type"`
	Unit        string `json:"unit,omitempty"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Namespace   string `json:"namespace"`
	CachePolicy string `json:"cachePolicy"`
	Sensitivity string `json:"sensitivity"`
}

type VariablePreviewInput struct {
	TunnelID    string `json:"tunnelId,omitempty"`
	Template    string `json:"template"`
	Destination string `json:"destination"`
}

type VariableTrace struct {
	Key         string    `json:"key"`
	Token       string    `json:"token"`
	Start       int       `json:"start"`
	End         int       `json:"end"`
	Type        string    `json:"type"`
	Unit        string    `json:"unit,omitempty"`
	Source      string    `json:"source"`
	CacheState  string    `json:"cacheState"`
	ResolvedAt  time.Time `json:"resolvedAt"`
	Sensitive   bool      `json:"sensitive"`
	ValueMasked bool      `json:"valueMasked"`
}

type VariablePreviewResult struct {
	Output      string          `json:"output"`
	Destination string          `json:"destination"`
	Traces      []VariableTrace `json:"traces"`
}

type WebhookEventTypeEntry struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

const (
	WebhookEventTunnelLogCreated     = "tunnel.log.created"
	WebhookEventTunnelStateChanged   = "tunnel.state.changed"
	WebhookEventTunnelHealthChanged  = "tunnel.health.changed"
	WebhookEventTunnelURLChanged     = "tunnel.url.changed"
	WebhookEventTunnelRunEnded       = "tunnel.run.ended"
	WebhookEventWebhookTestRequested = "webhook.test.requested"
)

func WebhookEventCatalog() []WebhookEventTypeEntry {
	return []WebhookEventTypeEntry{
		{Type: WebhookEventTunnelLogCreated, Description: "A tunnel produced a run log."},
		{Type: WebhookEventTunnelStateChanged, Description: "Tunnel run state changed."},
		{Type: WebhookEventTunnelHealthChanged, Description: "Tunnel health check produced a new result."},
		{Type: WebhookEventTunnelURLChanged, Description: "Tunnel acquired or changed its public URL."},
		{Type: WebhookEventTunnelRunEnded, Description: "A tunnel run ended."},
		{Type: WebhookEventWebhookTestRequested, Description: "Test event requested by a user in Settings."},
	}
}

func IsValidWebhookEventType(eventType string) bool {
	for _, entry := range WebhookEventCatalog() {
		if entry.Type == eventType {
			return true
		}
	}
	return false
}

type WebhookState string

const (
	WebhookStateActive   WebhookState = "ACTIVE"
	WebhookStatePaused   WebhookState = "PAUSED"
	WebhookStateDisabled WebhookState = "DISABLED"
)

func (s WebhookState) Valid() bool {
	switch s {
	case WebhookStateActive, WebhookStatePaused, WebhookStateDisabled:
		return true
	default:
		return false
	}
}

type WebhookDeliveryState string

const (
	WebhookDeliveryPending   WebhookDeliveryState = "PENDING"
	WebhookDeliverySucceeded WebhookDeliveryState = "SUCCEEDED"
	WebhookDeliveryRetrying  WebhookDeliveryState = "RETRYING"
	WebhookDeliveryFailed    WebhookDeliveryState = "FAILED"
)

type WebhookSettings struct {
	Enabled          bool   `json:"enabled"`
	TimeoutSeconds   int    `json:"timeoutSeconds"`
	MaxAttempts      int    `json:"maxAttempts"`
	RetryBaseSeconds int    `json:"retryBaseSeconds"`
	FailureThreshold int    `json:"failureThreshold"`
	MaxConcurrency   int    `json:"maxConcurrency"`
	UserAgent        string `json:"userAgent"`
}

type UpdateWebhookSettingsInput struct {
	Enabled          *bool   `json:"enabled,omitempty"`
	TimeoutSeconds   *int    `json:"timeoutSeconds,omitempty"`
	MaxAttempts      *int    `json:"maxAttempts,omitempty"`
	RetryBaseSeconds *int    `json:"retryBaseSeconds,omitempty"`
	FailureThreshold *int    `json:"failureThreshold,omitempty"`
	MaxConcurrency   *int    `json:"maxConcurrency,omitempty"`
	UserAgent        *string `json:"userAgent,omitempty"`
}

type Webhook struct {
	ID                  string            `json:"id"`
	TunnelID            string            `json:"tunnelId"`
	Name                string            `json:"name"`
	State               WebhookState      `json:"state"`
	URLTemplate         string            `json:"urlTemplate"`
	BodyTemplate        string            `json:"bodyTemplate,omitempty"`
	Headers             map[string]string `json:"-"`
	HeadersMasked       map[string]string `json:"headers,omitempty"`
	EventTypes          []string          `json:"eventTypes"`
	AllowPrivateTargets bool              `json:"allowPrivateTargets"`
	SigningSecretMasked string            `json:"signingSecretMasked"`
	RevealedSecret      string            `json:"signingSecret,omitempty"`
	Version             int64             `json:"version"`
	ConsecutiveFailures int               `json:"consecutiveFailures"`
	LastDeliveryAt      *time.Time        `json:"lastDeliveryAt,omitempty"`
	LastError           string            `json:"lastError,omitempty"`
	CreatedAt           time.Time         `json:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt"`
	signingSecret       string
}

func (w *Webhook) SetSigningSecret(secret string) {
	w.signingSecret = secret
}

func (w Webhook) SigningSecretValue() string {
	return w.signingSecret
}

type CreateWebhookInput struct {
	Name                string            `json:"name"`
	URLTemplate         string            `json:"urlTemplate"`
	BodyTemplate        string            `json:"bodyTemplate,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
	EventTypes          []string          `json:"eventTypes,omitempty"`
	AllowPrivateTargets bool              `json:"allowPrivateTargets"`
}

type UpdateWebhookInput struct {
	Name                *string           `json:"name,omitempty"`
	State               *WebhookState     `json:"state,omitempty"`
	URLTemplate         *string           `json:"urlTemplate,omitempty"`
	BodyTemplate        *string           `json:"bodyTemplate,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
	EventTypes          []string          `json:"eventTypes,omitempty"`
	AllowPrivateTargets *bool             `json:"allowPrivateTargets,omitempty"`
	SigningSecret       *string           `json:"signingSecret,omitempty"`
	Version             int64             `json:"version"`
}

type WebhookEvent struct {
	ID            string     `json:"id"`
	Type          string     `json:"type"`
	SchemaVersion string     `json:"schemaVersion"`
	OccurredAt    time.Time  `json:"occurredAt"`
	TunnelID      string     `json:"tunnelId"`
	ProviderID    ProviderID `json:"providerId,omitempty"`
	RunID         string     `json:"runId,omitempty"`
	Data          any        `json:"data"`
	WebhookID     string     `json:"-"`
}

type WebhookDelivery struct {
	ID                  string               `json:"id"`
	WebhookID           string               `json:"webhookId"`
	TunnelID            string               `json:"tunnelId"`
	EventID             string               `json:"eventId"`
	EventType           string               `json:"eventType"`
	Event               WebhookEvent         `json:"event"`
	RequestURL          string               `json:"requestUrl"`
	RequestHeaders      map[string]string    `json:"-"`
	RequestHeaderMasked map[string]string    `json:"requestHeaders"`
	RequestBody         string               `json:"requestBody"`
	State               WebhookDeliveryState `json:"state"`
	AttemptCount        int                  `json:"attemptCount"`
	NextAttemptAt       time.Time            `json:"nextAttemptAt"`
	LastAttemptAt       *time.Time           `json:"lastAttemptAt,omitempty"`
	ResponseStatus      int                  `json:"responseStatus,omitempty"`
	ResponseBody        string               `json:"responseBody,omitempty"`
	LastError           string               `json:"lastError,omitempty"`
	CreatedAt           time.Time            `json:"createdAt"`
	UpdatedAt           time.Time            `json:"updatedAt"`
}

type AppSnapshot struct {
	Version             string                  `json:"version"`
	Providers           []Provider              `json:"providers"`
	Tunnels             []TunnelProfile         `json:"tunnels"`
	API                 APISettings             `json:"api"`
	MCP                 MCPSettings             `json:"mcp"`
	Webhooks            WebhookSettings         `json:"webhooks"`
	WebhookEvents       []WebhookEventTypeEntry `json:"webhookEvents"`
	CoreDownloadSources []CoreDownloadSource    `json:"coreDownloadSources"`
}

type CreateTunnelInput struct {
	Name                  string           `json:"name"`
	SourceType            TunnelSourceType `json:"sourceType,omitempty"`
	LocalURL              string           `json:"localUrl"`
	StaticSiteID          string           `json:"staticSiteId,omitempty"`
	ProviderID            ProviderID       `json:"providerId"`
	ProviderIDs           []ProviderID     `json:"providerIds,omitempty"`
	AutoStart             bool             `json:"autoStart"`
	HealthPath            string           `json:"healthPath"`
	HealthIntervalSeconds int              `json:"healthIntervalSeconds"`
	ExpectedStatusMin     int              `json:"expectedStatusMin"`
	ExpectedStatusMax     int              `json:"expectedStatusMax"`
}

type UpdateTunnelInput struct {
	Name                  *string           `json:"name,omitempty"`
	SourceType            *TunnelSourceType `json:"sourceType,omitempty"`
	LocalURL              *string           `json:"localUrl,omitempty"`
	StaticSiteID          *string           `json:"staticSiteId,omitempty"`
	ProviderID            *ProviderID       `json:"providerId,omitempty"`
	ProviderIDs           []ProviderID      `json:"providerIds,omitempty"`
	IsEnabled             *bool             `json:"isEnabled,omitempty"`
	AutoStart             *bool             `json:"autoStart,omitempty"`
	HealthPath            *string           `json:"healthPath,omitempty"`
	HealthIntervalSeconds *int              `json:"healthIntervalSeconds,omitempty"`
	ExpectedStatusMin     *int              `json:"expectedStatusMin,omitempty"`
	ExpectedStatusMax     *int              `json:"expectedStatusMax,omitempty"`
	Version               int64             `json:"version"`
}

type UpdateProviderInput struct {
	IsEnabled          *bool     `json:"isEnabled,omitempty"`
	CoreMode           *CoreMode `json:"coreMode,omitempty"`
	CorePath           *string   `json:"corePath,omitempty"`
	CoreDownloadSource *string   `json:"coreDownloadSource,omitempty"`
	Endpoint           *string   `json:"endpoint,omitempty"`
	SSHHost            *string   `json:"sshHost,omitempty"`
	SSHPort            *int      `json:"sshPort,omitempty"`
	SSHUser            *string   `json:"sshUser,omitempty"`
	Priority           *int      `json:"priority,omitempty"`
}

type StartTunnelInput struct {
	ReplaceActive bool `json:"replaceActive"`
}
