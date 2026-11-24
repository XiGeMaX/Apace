package httpapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/domain"
)

const (
	mcpRequestBodyLimit = 16 << 20
	mcpRecentDataWindow = 30 * 24 * time.Hour
)

type mcpBinding struct {
	service *app.Service
}

type toolPage[T any] struct {
	Items      []T      `json:"items"`
	Pagination pageInfo `json:"pagination"`
}

type pageInfo struct {
	Count      int    `json:"count"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
	HasMore    bool   `json:"hasMore"`
	NextOffset int    `json:"nextOffset,omitempty"`
	Since      string `json:"since,omitempty"`
}

type listInput struct {
	Limit  int `json:"limit,omitempty" jsonschema:"maximum items returned"`
	Offset int `json:"offset,omitempty" jsonschema:"number of items to skip"`
}

type listTunnelDataInput struct {
	TunnelID string `json:"tunnelId"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum items returned"`
	Offset   int    `json:"offset,omitempty" jsonschema:"number of items to skip"`
}

type idInput struct {
	ID string `json:"id"`
}

type startTunnelToolInput struct {
	TunnelID      string `json:"tunnelId"`
	ReplaceActive bool   `json:"replaceActive,omitempty"`
}

type setTunnelEnabledToolInput struct {
	TunnelID string `json:"tunnelId"`
	Enabled  bool   `json:"enabled"`
}

type changeTunnelProviderToolInput struct {
	TunnelID   string            `json:"tunnelId"`
	ProviderID domain.ProviderID `json:"providerId"`
}

type updateTunnelToolInput struct {
	TunnelID string                   `json:"tunnelId"`
	Input    domain.UpdateTunnelInput `json:"input"`
}

type updateProviderToolInput struct {
	ProviderID domain.ProviderID          `json:"providerId"`
	Input      domain.UpdateProviderInput `json:"input"`
}

type providerIDInput struct {
	ProviderID domain.ProviderID `json:"providerId"`
}

type checkRunHealthToolInput struct {
	TunnelID string `json:"tunnelId"`
	RunID    string `json:"runId"`
}

type staticSiteFileInput struct {
	Path       string `json:"path" jsonschema:"relative path inside the static site"`
	DataBase64 string `json:"dataBase64" jsonschema:"base64 encoded file contents"`
}

type createStaticSiteToolInput struct {
	Files []staticSiteFileInput `json:"files"`
}

type hostKeyOutput struct {
	ProviderID  domain.ProviderID `json:"providerId"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	IsTrusted   bool              `json:"isTrusted"`
}

func newMCPHandler(service *app.Service, version string, logger *slog.Logger) http.Handler {
	binding := &mcpBinding{service: service}
	servers := map[domain.MCPPermission]*mcp.Server{
		domain.MCPPermissionBasic:    newApaceMCPServer(binding, version, domain.MCPPermissionBasic),
		domain.MCPPermissionAdvanced: newApaceMCPServer(binding, version, domain.MCPPermissionAdvanced),
		domain.MCPPermissionFull:     newApaceMCPServer(binding, version, domain.MCPPermissionFull),
	}
	return mcp.NewStreamableHTTPHandler(func(request *http.Request) *mcp.Server {
		settings, err := service.GetMCPSettings(request.Context())
		if err != nil || !settings.Enabled {
			return nil
		}
		return servers[settings.Permission]
	}, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		Logger:                       logger,
		MaxRequestBodyBytes:          mcpRequestBodyLimit,
		PropagateRequestCancellation: true,
	})
}

func newApaceMCPServer(
	binding *mcpBinding,
	version string,
	permission domain.MCPPermission,
) *mcp.Server {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "apace", Version: version},
		&mcp.ServerOptions{
			Instructions: instructionsForPermission(permission),
		},
	)
	registerReadTools(server, binding)
	if permissionRank(permission) >= permissionRank(domain.MCPPermissionAdvanced) {
		registerAdvancedTools(server, binding)
	}
	if permission == domain.MCPPermissionFull {
		registerFullTools(server, binding)
	}
	return server
}

func instructionsForPermission(permission domain.MCPPermission) string {
	base := "Apace manages local temporary tunnels, providers, runs, logs, and static sites. " +
		"Use list tools before mutation tools and include IDs returned by Apace."
	switch permission {
	case domain.MCPPermissionBasic:
		return base + " This session is read-only and may return only data updated or created in the last 30 days."
	case domain.MCPPermissionAdvanced:
		return base + " This session may read the last 30 days and create or start tunnel activity, but cannot edit or delete existing configuration."
	default:
		return base + " This session has full access to all data and management operations. Destructive tools must be used deliberately."
	}
}

func registerReadTools(server *mcp.Server, binding *mcpBinding) {
	mcp.AddTool(server, readTool(
		"apace_list_tunnels",
		"List tunnels",
		"List tunnel profiles. Basic and advanced access return profiles updated in the last 30 days.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input listInput) (*mcp.CallToolResult, toolPage[domain.TunnelProfile], error) {
		settings, err := binding.authorize(ctx, domain.MCPPermissionBasic)
		if err != nil {
			return nil, toolPage[domain.TunnelProfile]{}, err
		}
		limit, offset := normalizeToolPage(input.Limit, input.Offset)
		if settings.Permission != domain.MCPPermissionFull {
			cutoff := recentCutoff()
			items, hasMore, listErr := binding.service.ListTunnelsSince(ctx, cutoff, limit, offset)
			return nil, newToolPage(items, limit, offset, hasMore, &cutoff), listErr
		}
		items, err := binding.service.ListTunnels(ctx)
		if err != nil {
			return nil, toolPage[domain.TunnelProfile]{}, err
		}
		page, info := paginate(items, limit, offset, nil)
		return nil, toolPage[domain.TunnelProfile]{Items: page, Pagination: info}, nil
	})

	mcp.AddTool(server, readTool(
		"apace_get_tunnel",
		"Get tunnel",
		"Get one tunnel profile including its latest provider runs. Basic and advanced access hide profiles and runs older than 30 days.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, domain.TunnelProfile, error) {
		settings, err := binding.authorize(ctx, domain.MCPPermissionBasic)
		if err != nil {
			return nil, domain.TunnelProfile{}, err
		}
		if settings.Permission == domain.MCPPermissionFull {
			profile, getErr := binding.service.GetTunnel(ctx, input.ID)
			return nil, profile, getErr
		}
		profile, getErr := binding.service.GetTunnelSince(ctx, input.ID, recentCutoff())
		return nil, profile, getErr
	})

	mcp.AddTool(server, readTool(
		"apace_list_runs",
		"List tunnel runs",
		"List run history for one tunnel. Basic and advanced access return only runs started in the last 30 days.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input listTunnelDataInput) (*mcp.CallToolResult, toolPage[domain.TunnelRun], error) {
		settings, err := binding.authorize(ctx, domain.MCPPermissionBasic)
		if err != nil {
			return nil, toolPage[domain.TunnelRun]{}, err
		}
		limit, offset := normalizeToolPage(input.Limit, input.Offset)
		cutoff := time.Unix(0, 0).UTC()
		var visibleSince *time.Time
		if settings.Permission != domain.MCPPermissionFull {
			recent := recentCutoff()
			cutoff = recent
			visibleSince = &recent
		}
		items, hasMore, listErr := binding.service.ListRunsSince(
			ctx,
			input.TunnelID,
			cutoff,
			limit,
			offset,
		)
		return nil, newToolPage(items, limit, offset, hasMore, visibleSince), listErr
	})

	mcp.AddTool(server, readTool(
		"apace_list_logs",
		"List tunnel logs",
		"List recent logs for one tunnel. Basic and advanced access return only logs created in the last 30 days.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input listTunnelDataInput) (*mcp.CallToolResult, toolPage[domain.LogEntry], error) {
		settings, err := binding.authorize(ctx, domain.MCPPermissionBasic)
		if err != nil {
			return nil, toolPage[domain.LogEntry]{}, err
		}
		limit, offset := normalizeToolPage(input.Limit, input.Offset)
		cutoff := time.Unix(0, 0).UTC()
		var visibleSince *time.Time
		if settings.Permission != domain.MCPPermissionFull {
			recent := recentCutoff()
			cutoff = recent
			visibleSince = &recent
		}
		items, hasMore, listErr := binding.service.ListLogsSince(
			ctx,
			input.TunnelID,
			cutoff,
			limit,
			offset,
		)
		return nil, newToolPage(items, limit, offset, hasMore, visibleSince), listErr
	})

	mcp.AddTool(server, readTool(
		"apace_list_providers",
		"List providers",
		"List configured tunnel providers and their current core status.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input listInput) (*mcp.CallToolResult, toolPage[domain.Provider], error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionBasic); err != nil {
			return nil, toolPage[domain.Provider]{}, err
		}
		limit, offset := normalizeToolPage(input.Limit, input.Offset)
		providers, err := binding.service.ListProviders(ctx)
		if err != nil {
			return nil, toolPage[domain.Provider]{}, err
		}
		page, info := paginate(providers, limit, offset, nil)
		return nil, toolPage[domain.Provider]{Items: page, Pagination: info}, nil
	})

	mcp.AddTool(server, readTool(
		"apace_get_provider",
		"Get provider",
		"Get the current configuration and health summary for one provider.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, domain.Provider, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionBasic); err != nil {
			return nil, domain.Provider{}, err
		}
		provider, err := binding.service.GetProvider(ctx, input.ProviderID)
		return nil, provider, err
	})
}

func registerAdvancedTools(server *mcp.Server, binding *mcpBinding) {
	mcp.AddTool(server, additiveTool(
		"apace_create_tunnel",
		"Create tunnel",
		"Create a tunnel profile. This adds configuration but does not edit or delete existing profiles.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input domain.CreateTunnelInput) (*mcp.CallToolResult, domain.TunnelProfile, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionAdvanced); err != nil {
			return nil, domain.TunnelProfile{}, err
		}
		profile, err := binding.service.CreateTunnel(ctx, input)
		return nil, profile, err
	})

	mcp.AddTool(server, additiveTool(
		"apace_start_tunnel",
		"Start tunnel",
		"Start a tunnel and create provider run records. Set replaceActive when new public links should replace current runs.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input startTunnelToolInput) (*mcp.CallToolResult, domain.TunnelRun, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionAdvanced); err != nil {
			return nil, domain.TunnelRun{}, err
		}
		run, err := binding.service.StartTunnel(ctx, input.TunnelID, domain.StartTunnelInput{
			ReplaceActive: input.ReplaceActive,
		})
		return nil, run, err
	})

	mcp.AddTool(server, additiveTool(
		"apace_check_tunnel_health",
		"Check tunnel health",
		"Run local and public health checks for a tunnel and persist the resulting health snapshot.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, domain.HealthSnapshot, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionAdvanced); err != nil {
			return nil, domain.HealthSnapshot{}, err
		}
		health, err := binding.service.CheckTunnelHealth(ctx, input.ID)
		return nil, health, err
	})
}

func registerFullTools(server *mcp.Server, binding *mcpBinding) {
	mcp.AddTool(server, destructiveTool(
		"apace_update_tunnel",
		"Update tunnel",
		"Patch an existing tunnel profile. The input version guards against overwriting concurrent changes.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input updateTunnelToolInput) (*mcp.CallToolResult, domain.TunnelProfile, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.TunnelProfile{}, err
		}
		profile, err := binding.service.UpdateTunnel(ctx, input.TunnelID, input.Input)
		return nil, profile, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_delete_tunnel",
		"Delete tunnel",
		"Delete a tunnel profile and its run history when the tunnel is not active.",
		false,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, struct{}, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, struct{}{}, err
		}
		return nil, struct{}{}, binding.service.DeleteTunnel(ctx, input.ID)
	})

	mcp.AddTool(server, destructiveTool(
		"apace_set_tunnel_enabled",
		"Enable or disable tunnel",
		"Enable or disable one tunnel profile. Disabling fails while the tunnel has an active run.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input setTunnelEnabledToolInput) (*mcp.CallToolResult, domain.TunnelProfile, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.TunnelProfile{}, err
		}
		profile, err := binding.service.SetTunnelEnabled(ctx, input.TunnelID, input.Enabled)
		return nil, profile, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_stop_tunnel",
		"Stop tunnel",
		"Stop every active provider run for a tunnel. Stopping an already stopped tunnel succeeds.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, struct{}, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, struct{}{}, err
		}
		return nil, struct{}{}, binding.service.StopTunnel(ctx, input.ID)
	})

	mcp.AddTool(server, destructiveTool(
		"apace_refresh_tunnel_link",
		"Refresh tunnel link",
		"Replace active provider runs for a tunnel and generate new public links.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, domain.TunnelRun, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.TunnelRun{}, err
		}
		run, err := binding.service.RefreshTunnelLink(ctx, input.ID)
		return nil, run, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_change_tunnel_provider",
		"Change tunnel provider",
		"Replace the configured provider set for an inactive tunnel with one provider.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input changeTunnelProviderToolInput) (*mcp.CallToolResult, domain.TunnelProfile, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.TunnelProfile{}, err
		}
		profile, err := binding.service.ChangeTunnelProvider(ctx, input.TunnelID, input.ProviderID)
		return nil, profile, err
	})

	mcp.AddTool(server, additiveTool(
		"apace_check_tunnel_run_health",
		"Check provider route health",
		"Run a health check for one provider run of a tunnel and persist the result.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input checkRunHealthToolInput) (*mcp.CallToolResult, domain.HealthSnapshot, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.HealthSnapshot{}, err
		}
		health, err := binding.service.CheckTunnelRunHealth(ctx, input.TunnelID, input.RunID)
		return nil, health, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_update_provider",
		"Update provider configuration",
		"Patch provider endpoint, priority, SSH, or managed-core configuration.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input updateProviderToolInput) (*mcp.CallToolResult, domain.Provider, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.Provider{}, err
		}
		provider, err := binding.service.UpdateProvider(ctx, input.ProviderID, input.Input)
		return nil, provider, err
	})

	mcp.AddTool(server, additiveTool(
		"apace_check_provider",
		"Check provider core",
		"Check whether a provider runner and its managed core are available, then persist the result.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, domain.CoreStatus, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.CoreStatus{}, err
		}
		status, err := binding.service.CheckProvider(ctx, input.ProviderID)
		return nil, status, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_install_provider_core",
		"Install provider core",
		"Start an asynchronous managed core installation for a provider.",
		false,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, domain.AsyncOperation, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.AsyncOperation{}, err
		}
		operation, err := binding.service.StartCoreInstall(ctx, input.ProviderID)
		return nil, operation, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_rollback_provider_core",
		"Rollback provider core",
		"Start an asynchronous rollback to the previous managed core version.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, domain.AsyncOperation, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.AsyncOperation{}, err
		}
		operation, err := binding.service.StartCoreRollback(ctx, input.ProviderID)
		return nil, operation, err
	})

	mcp.AddTool(server, readTool(
		"apace_get_provider_host_key",
		"Get provider host key",
		"Read the trusted SSH host fingerprint for a provider.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, hostKeyOutput, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, hostKeyOutput{}, err
		}
		fingerprint, trusted, err := binding.service.GetHostKey(ctx, input.ProviderID)
		return nil, hostKeyOutput{
			ProviderID: input.ProviderID, Fingerprint: fingerprint, IsTrusted: trusted,
		}, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_reset_provider_host_key",
		"Reset provider host key",
		"Remove the trusted SSH host fingerprint so the next connection verifies and stores a new key.",
		true,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input providerIDInput) (*mcp.CallToolResult, struct{}, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, struct{}{}, err
		}
		return nil, struct{}{}, binding.service.ResetHostKey(ctx, input.ProviderID)
	})

	mcp.AddTool(server, readTool(
		"apace_get_operation",
		"Get async operation",
		"Get progress, result, and errors for an asynchronous provider-core operation.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, domain.AsyncOperation, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.AsyncOperation{}, err
		}
		operation, err := binding.service.Operation(ctx, input.ID)
		return nil, operation, err
	})

	mcp.AddTool(server, readTool(
		"apace_list_static_sites",
		"List static sites",
		"List published static sites with file counts and size metadata.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input listInput) (*mcp.CallToolResult, toolPage[domain.StaticSite], error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, toolPage[domain.StaticSite]{}, err
		}
		limit, offset := normalizeToolPage(input.Limit, input.Offset)
		sites, hasMore, err := binding.service.ListStaticSites(ctx, limit, offset)
		return nil, newToolPage(sites, limit, offset, hasMore, nil), err
	})

	mcp.AddTool(server, readTool(
		"apace_get_static_site",
		"Get static site",
		"Get one published static site and its file manifest.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, domain.StaticSite, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.StaticSite{}, err
		}
		site, err := binding.service.GetStaticSite(ctx, input.ID)
		return nil, site, err
	})

	mcp.AddTool(server, additiveTool(
		"apace_create_static_site",
		"Create static site",
		"Publish a static site from base64 encoded files. The request must include at least one HTML file.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, input createStaticSiteToolInput) (*mcp.CallToolResult, domain.StaticSite, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.StaticSite{}, err
		}
		site, err := binding.createStaticSite(ctx, input.Files)
		return nil, site, err
	})

	mcp.AddTool(server, destructiveTool(
		"apace_delete_static_site",
		"Delete static site",
		"Delete an unused static site. Sites attached to a tunnel must be detached first.",
		false,
	), func(ctx context.Context, _ *mcp.CallToolRequest, input idInput) (*mcp.CallToolResult, struct{}, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, struct{}{}, err
		}
		return nil, struct{}{}, binding.service.DeleteStaticSite(ctx, input.ID)
	})

	mcp.AddTool(server, additiveTool(
		"apace_backup_data",
		"Back up Apace data",
		"Create a consistent SQLite snapshot in the Apace backups directory and return its path, time, and size.",
	), func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, domain.BackupInfo, error) {
		if _, err := binding.authorize(ctx, domain.MCPPermissionFull); err != nil {
			return nil, domain.BackupInfo{}, err
		}
		backup, err := binding.service.BackupData(ctx)
		return nil, backup, err
	})
}

func (b *mcpBinding) authorize(ctx context.Context, minimum domain.MCPPermission) (domain.MCPSettings, error) {
	settings, err := b.service.GetMCPSettings(ctx)
	if err != nil {
		return domain.MCPSettings{}, fmt.Errorf("reading MCP settings: %w", err)
	}
	if !settings.Enabled {
		return domain.MCPSettings{}, fmt.Errorf("%w: MCP is disabled", domain.ErrPermissionDenied)
	}
	if !settings.Permission.Valid() || permissionRank(settings.Permission) < permissionRank(minimum) {
		return domain.MCPSettings{}, fmt.Errorf(
			"%w: tool requires %s permission; current permission is %s",
			domain.ErrPermissionDenied,
			minimum,
			settings.Permission,
		)
	}
	return settings, nil
}

func (b *mcpBinding) createStaticSite(
	ctx context.Context,
	files []staticSiteFileInput,
) (domain.StaticSite, error) {
	draft, err := b.service.BeginStaticSite(ctx)
	if err != nil {
		return domain.StaticSite{}, err
	}
	completed := false
	defer func() {
		if !completed {
			_ = b.service.DiscardStaticSiteDraft(context.Background(), draft.ID)
		}
	}()
	for _, file := range files {
		data, decodeErr := base64.StdEncoding.DecodeString(file.DataBase64)
		if decodeErr != nil {
			return domain.StaticSite{}, fmt.Errorf(
				"%w: file %q has invalid base64 data",
				domain.ErrInvalidInput,
				file.Path,
			)
		}
		if _, addErr := b.service.AddStaticSiteFile(ctx, draft.ID, file.Path, data); addErr != nil {
			return domain.StaticSite{}, addErr
		}
	}
	site, err := b.service.CompleteStaticSite(ctx, draft.ID)
	if err != nil {
		return domain.StaticSite{}, err
	}
	completed = true
	return site, nil
}

func readTool(name string, title string, description string) *mcp.Tool {
	return &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: description,
		Annotations: &mcp.ToolAnnotations{
			Title:           title,
			ReadOnlyHint:    true,
			IdempotentHint:  true,
			OpenWorldHint:   boolPointer(false),
			DestructiveHint: boolPointer(false),
		},
	}
}

func additiveTool(name string, title string, description string) *mcp.Tool {
	return &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: description,
		Annotations: &mcp.ToolAnnotations{
			Title:           title,
			OpenWorldHint:   boolPointer(false),
			DestructiveHint: boolPointer(false),
		},
	}
}

func destructiveTool(name string, title string, description string, idempotent bool) *mcp.Tool {
	return &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: description,
		Annotations: &mcp.ToolAnnotations{
			Title:           title,
			IdempotentHint:  idempotent,
			OpenWorldHint:   boolPointer(false),
			DestructiveHint: boolPointer(true),
		},
	}
}

func boolPointer(value bool) *bool {
	return &value
}

func permissionRank(permission domain.MCPPermission) int {
	switch permission {
	case domain.MCPPermissionBasic:
		return 1
	case domain.MCPPermissionAdvanced:
		return 2
	case domain.MCPPermissionFull:
		return 3
	default:
		return 0
	}
}

func recentCutoff() time.Time {
	return time.Now().UTC().Add(-mcpRecentDataWindow)
}

func normalizeToolPage(limit int, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func paginate[T any](
	items []T,
	limit int,
	offset int,
	since *time.Time,
) ([]T, pageInfo) {
	if offset >= len(items) {
		return []T{}, newPageInfo(0, limit, offset, false, since)
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	page := items[offset:end]
	hasMore := end < len(items)
	return page, newPageInfo(len(page), limit, offset, hasMore, since)
}

func newToolPage[T any](
	items []T,
	limit int,
	offset int,
	hasMore bool,
	since *time.Time,
) toolPage[T] {
	if items == nil {
		items = []T{}
	}
	return toolPage[T]{
		Items:      items,
		Pagination: newPageInfo(len(items), limit, offset, hasMore, since),
	}
}

func newPageInfo(count int, limit int, offset int, hasMore bool, since *time.Time) pageInfo {
	info := pageInfo{
		Count: count, Limit: limit, Offset: offset, HasMore: hasMore,
	}
	if hasMore {
		info.NextOffset = offset + count
	}
	if since != nil {
		info.Since = since.Format(time.RFC3339)
	}
	return info
}
