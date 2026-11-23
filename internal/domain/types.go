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
)

func (p ProviderID) Valid() bool {
	switch p {
	case ProviderCloudflare, ProviderLocaltunnel, ProviderServeo, ProviderLocalhostRun:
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
	ID            ProviderID  `json:"id"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	CoreMode      CoreMode    `json:"coreMode"`
	CorePath      string      `json:"corePath"`
	CoreVersion   string      `json:"coreVersion"`
	CoreSHA256    string      `json:"coreSha256,omitempty"`
	Endpoint      string      `json:"endpoint"`
	SSHHost       string      `json:"sshHost,omitempty"`
	SSHPort       int         `json:"sshPort,omitempty"`
	SSHUser       string      `json:"sshUser,omitempty"`
	Priority      int         `json:"priority"`
	Status        HealthState `json:"status"`
	LastCheckedAt *time.Time  `json:"lastCheckedAt,omitempty"`
	LastError     string      `json:"lastError,omitempty"`
	UpdatedAt     time.Time   `json:"updatedAt"`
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

type AppSnapshot struct {
	Version   string          `json:"version"`
	Providers []Provider      `json:"providers"`
	Tunnels   []TunnelProfile `json:"tunnels"`
	API       APISettings     `json:"api"`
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
	CoreMode *CoreMode `json:"coreMode,omitempty"`
	CorePath *string   `json:"corePath,omitempty"`
	Endpoint *string   `json:"endpoint,omitempty"`
	SSHHost  *string   `json:"sshHost,omitempty"`
	SSHPort  *int      `json:"sshPort,omitempty"`
	SSHUser  *string   `json:"sshUser,omitempty"`
	Priority *int      `json:"priority,omitempty"`
}

type StartTunnelInput struct {
	ReplaceActive bool `json:"replaceActive"`
}
