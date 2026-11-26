package app

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/variables"
)

type variableScope struct {
	tunnel domain.TunnelProfile
	run    *domain.TunnelRun
	event  *domain.WebhookEvent
}

type variableScopeKey struct{}

type variableProviderSpec struct {
	key          string
	valueType    variables.ValueType
	unit         string
	category     string
	description  string
	policy       variables.CachePolicy
	ttl          time.Duration
	sensitivity  variables.Sensitivity
	dependencies []string
	resolve      func(context.Context) (any, error)
}

func (s *Service) newVariableRegistry() *variables.Registry {
	registry := variables.NewRegistry()
	for _, spec := range s.variableProviders() {
		if err := registry.Register(variables.Provider{
			Key:          spec.key,
			Type:         spec.valueType,
			Unit:         spec.unit,
			Description:  spec.description,
			Category:     spec.category,
			CachePolicy:  spec.policy,
			CacheTTL:     spec.ttl,
			Sensitivity:  spec.sensitivity,
			Dependencies: spec.dependencies,
			Resolve:      spec.resolve,
		}); err != nil {
			panic(fmt.Sprintf("registering runtime variable %s: %v", spec.key, err))
		}
	}
	return registry
}

func (s *Service) variableProviders() []variableProviderSpec {
	const (
		categorySystem  = "System"
		categoryService = "Service"
		categoryTunnel  = "Tunnel"
		categoryHealth  = "Health"
		categoryEvent   = "Event"
	)
	return []variableProviderSpec{
		{
			key: "system.app.name", valueType: variables.ValueTypeString,
			category: categorySystem, description: "Application name.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) { return "Apace", nil },
		},
		{
			key: "system.app.version", valueType: variables.ValueTypeString,
			category: categorySystem, description: "Current application version.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) { return s.version, nil },
		},
		{
			key: "system.app.uptime_seconds", valueType: variables.ValueTypeNumber, unit: "seconds",
			category: categorySystem, description: "Seconds since the application started.",
			policy: variables.CacheTTL, ttl: 5 * time.Second, sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) {
				return int64(time.Since(s.started).Seconds()), nil
			},
		},
		{
			key: "system.time.utc", valueType: variables.ValueTypeString,
			category: categorySystem, description: "Current UTC time in RFC 3339 format.",
			sensitivity: variables.SensitivityPublic,
			resolve:     func(context.Context) (any, error) { return time.Now().UTC().Format(time.RFC3339), nil },
		},
		{
			key: "system.os", valueType: variables.ValueTypeString,
			category: categorySystem, description: "Current operating system.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) { return runtime.GOOS, nil },
		},
		{
			key: "system.arch", valueType: variables.ValueTypeString,
			category: categorySystem, description: "Current processor architecture.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) { return runtime.GOARCH, nil },
		},
		{
			key: "service.api.state", valueType: variables.ValueTypeString,
			category: categoryService, description: "REST API runtime state.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) {
				s.mu.RLock()
				defer s.mu.RUnlock()
				if s.apiState == "" {
					return "DISABLED", nil
				}
				return s.apiState, nil
			},
		},
		{
			key: "service.mcp.state", valueType: variables.ValueTypeString,
			category: categoryService, description: "MCP runtime state.", sensitivity: variables.SensitivityPublic,
			resolve: func(context.Context) (any, error) {
				s.mu.RLock()
				defer s.mu.RUnlock()
				if s.mcpState == "" {
					return "DISABLED", nil
				}
				return s.mcpState, nil
			},
		},
		{
			key: "service.tunnels.total", valueType: variables.ValueTypeNumber, unit: "tunnels",
			category: categoryService, description: "Total number of configured tunnels.",
			policy: variables.CacheTTL, ttl: 5 * time.Second, sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				tunnels, err := s.store.Tunnels(ctx)
				if err != nil {
					return nil, err
				}
				return len(tunnels), nil
			},
		},
		{
			key: "service.tunnels.online", valueType: variables.ValueTypeNumber, unit: "tunnels",
			category: categoryService, description: "Number of tunnels with at least one online route.",
			policy: variables.CacheTTL, ttl: 5 * time.Second, sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				tunnels, err := s.store.Tunnels(ctx)
				if err != nil {
					return nil, err
				}
				count := 0
				for _, tunnel := range tunnels {
					for _, run := range tunnel.ProviderRuns {
						if run.State == domain.RunOnline {
							count++
							break
						}
					}
				}
				return count, nil
			},
		},
		{
			key: "service.health.state", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Overall app health state: HEALTHY, DEGRADED, or UNAVAILABLE.",
			policy: variables.CacheTTL, ttl: 5 * time.Second, sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				state, _, err := s.aggregateHealth(ctx)
				return state, err
			},
		},
		{
			key: "service.health.summary", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Overall app health summary.",
			policy: variables.CacheTTL, ttl: 5 * time.Second, sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				state, summary, err := s.aggregateHealth(ctx)
				if err != nil {
					return nil, err
				}
				return state + ": " + summary, nil
			},
		},
		{
			key: "tunnel.id", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current tunnel ID.", sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return scope.tunnel.ID, nil
			},
		},
		{
			key: "tunnel.name", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current tunnel name.", sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return scope.tunnel.Name, nil
			},
		},
		{
			key: "tunnel.provider", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current preferred tunnel provider.", sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return string(scope.tunnel.ProviderID), nil
			},
		},
		{
			key: "tunnel.local_url", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Tunnel local target address.", sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return scope.tunnel.LocalURL, nil
			},
		},
		{
			key: "tunnel.state", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current tunnel route state.", sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return string(domain.RunStopped), nil
				}
				return string(scope.run.State), nil
			},
		},
		{
			key: "tunnel.url", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current public HTTP(S) address for the tunnel.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil || scope.run.PublicURL == "" {
					return nil, fmt.Errorf("tunnel does not have a public URL")
				}
				return scope.run.PublicURL, nil
			},
		},
		{
			key: "tunnel.run.id", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current tunnel run ID.", sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return nil, fmt.Errorf("tunnel does not have a run")
				}
				return scope.run.ID, nil
			},
		},
		{
			key: "tunnel.run.started_at", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current run start time in RFC 3339 format.",
			sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return nil, fmt.Errorf("tunnel does not have a run")
				}
				return scope.run.StartedAt.Format(time.RFC3339), nil
			},
		},
		{
			key: "tunnel.run.ended_at", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Current run end time in RFC 3339 format. Empty while running.",
			sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil || scope.run.EndedAt == nil {
					return nil, fmt.Errorf("tunnel run has not ended")
				}
				return scope.run.EndedAt.Format(time.RFC3339), nil
			},
		},
		{
			key: "tunnel.run.error", valueType: variables.ValueTypeString,
			category: categoryTunnel, description: "Most recent error for the current run. Empty when there is no error.",
			sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return "", nil
				}
				return scope.run.LastError, nil
			},
		},
		{
			key: "health.score", valueType: variables.ValueTypeNumber, unit: "points",
			category: categoryHealth, description: "Current tunnel health score.", sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return 0, nil
				}
				return scope.run.HealthScore, nil
			},
		},
		{
			key: "health.state", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Current tunnel health state.", sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return string(domain.HealthUnknown), nil
				}
				return string(scope.run.HealthState), nil
			},
		},
		{
			key: "health.latency_ms", valueType: variables.ValueTypeNumber, unit: "ms",
			category: categoryHealth, description: "Most recent public health check latency.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil {
					return int64(0), nil
				}
				return scope.run.LatencyMS, nil
			},
		},
		{
			key: "health.local_reachable", valueType: variables.ValueTypeBoolean,
			category: categoryHealth, description: "Whether the local target was reachable during the most recent check.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return scope.run != nil && scope.run.LocalReachable, nil
			},
		},
		{
			key: "health.public_reachable", valueType: variables.ValueTypeBoolean,
			category: categoryHealth, description: "Whether the public entry point was reachable during the most recent check.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return scope.run != nil && scope.run.PublicReachable, nil
			},
		},
		{
			key: "health.checked_at", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Most recent health check time in RFC 3339 format.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.run == nil || scope.run.LastHealthAt == nil {
					return nil, fmt.Errorf("tunnel health has not been checked")
				}
				return scope.run.LastHealthAt.Format(time.RFC3339), nil
			},
		},
		{
			key: "tunnel.result.status", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Tunnel result status suitable for notifications.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return tunnelResultStatus(scope.tunnel, scope.run), nil
			},
		},
		{
			key: "tunnel.result.summary", valueType: variables.ValueTypeString,
			category: categoryHealth, description: "Tunnel status summary suitable for notification bodies.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				return tunnelResultSummary(scope.tunnel, scope.run), nil
			},
		},
		{
			key: "event.id", valueType: variables.ValueTypeString,
			category: categoryEvent, description: "Current webhook event ID.", sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.event == nil {
					return nil, fmt.Errorf("webhook event context is unavailable")
				}
				return scope.event.ID, nil
			},
		},
		{
			key: "event.type", valueType: variables.ValueTypeString,
			category: categoryEvent, description: "Current webhook event type.", sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.event == nil {
					return nil, fmt.Errorf("webhook event context is unavailable")
				}
				return scope.event.Type, nil
			},
		},
		{
			key: "event.occurred_at", valueType: variables.ValueTypeString,
			category: categoryEvent, description: "Webhook event time in RFC 3339 format.",
			sensitivity: variables.SensitivityPublic,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.event == nil {
					return nil, fmt.Errorf("webhook event context is unavailable")
				}
				return scope.event.OccurredAt.Format(time.RFC3339), nil
			},
		},
		{
			key: "event.run_id", valueType: variables.ValueTypeString,
			category: categoryEvent, description: "Run ID associated with the webhook event.",
			sensitivity: variables.SensitivityInternal,
			resolve: func(ctx context.Context) (any, error) {
				scope, err := tunnelScope(ctx)
				if err != nil {
					return nil, err
				}
				if scope.event == nil {
					return nil, fmt.Errorf("webhook event context is unavailable")
				}
				return scope.event.RunID, nil
			},
		},
	}
}

func (s *Service) ListVariableCatalog(context.Context) []domain.VariableCatalogEntry {
	return s.vars.Catalog()
}

func (s *Service) PreviewVariableTemplate(
	ctx context.Context,
	input domain.VariablePreviewInput,
) (domain.VariablePreviewResult, error) {
	destination, err := variables.NormalizeDestination(input.Destination)
	if err != nil {
		return domain.VariablePreviewResult{}, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
	}
	scoped, err := s.variableContext(ctx, input.TunnelID, nil)
	if err != nil {
		return domain.VariablePreviewResult{}, err
	}
	result, err := variables.Render(scoped, s.vars, input.Template, variables.RenderOptions{
		Destination:     destination,
		RedactSensitive: true,
	})
	if err != nil {
		return domain.VariablePreviewResult{}, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
	}
	return domain.VariablePreviewResult{
		Output: result.Output, Destination: string(result.Destination), Traces: result.Traces,
	}, nil
}

func (s *Service) renderVariableTemplate(
	ctx context.Context,
	tunnelID string,
	event *domain.WebhookEvent,
	template string,
	destination variables.Destination,
	redactSensitive bool,
) (variables.RenderResult, error) {
	scoped, err := s.variableContext(ctx, tunnelID, event)
	if err != nil {
		return variables.RenderResult{}, err
	}
	return variables.Render(scoped, s.vars, template, variables.RenderOptions{
		Destination:     destination,
		RedactSensitive: redactSensitive,
	})
}

func (s *Service) variableContext(
	ctx context.Context,
	tunnelID string,
	event *domain.WebhookEvent,
) (context.Context, error) {
	scope := &variableScope{event: event}
	if tunnelID != "" {
		tunnel, err := s.store.Tunnel(ctx, tunnelID)
		if err != nil {
			return nil, err
		}
		scope.tunnel = tunnel
		scope.run = preferredRun(tunnel)
	}
	return context.WithValue(ctx, variableScopeKey{}, scope), nil
}

func tunnelScope(ctx context.Context) (*variableScope, error) {
	scope, _ := ctx.Value(variableScopeKey{}).(*variableScope)
	if scope == nil || scope.tunnel.ID == "" {
		return nil, fmt.Errorf("tunnel variable context is unavailable")
	}
	return scope, nil
}

func tunnelResultStatus(tunnel domain.TunnelProfile, run *domain.TunnelRun) string {
	if run == nil {
		return "STOPPED"
	}
	switch run.State {
	case domain.RunOnline:
		return "ONLINE"
	case domain.RunStarting:
		return "STARTING"
	case domain.RunDegraded:
		return "DEGRADED"
	case domain.RunError:
		return "ERROR"
	case domain.RunStopping:
		return "STOPPING"
	case domain.RunInterrupted:
		return "INTERRUPTED"
	default:
		return string(tunnel.ProviderID)
	}
}

func tunnelResultSummary(tunnel domain.TunnelProfile, run *domain.TunnelRun) string {
	status := tunnelResultStatus(tunnel, run)
	parts := []string{status}
	if run != nil {
		if run.PublicURL != "" {
			parts = append(parts, run.PublicURL)
		}
		if run.HealthState != "" {
			parts = append(parts, string(run.HealthState))
		}
		if run.HealthScore > 0 {
			parts = append(parts, fmt.Sprintf("%d points", run.HealthScore))
		}
		if run.LastError != "" {
			parts = append(parts, run.LastError)
		}
	}
	return strings.Join(parts, " · ")
}

func (s *Service) aggregateHealth(ctx context.Context) (string, string, error) {
	tunnels, err := s.store.Tunnels(ctx)
	if err != nil {
		return "", "", err
	}
	totalRuns := 0
	onlineRuns := 0
	degradedRuns := 0
	failedRuns := 0
	for _, tunnel := range tunnels {
		for _, run := range tunnel.ProviderRuns {
			totalRuns++
			switch run.State {
			case domain.RunOnline:
				onlineRuns++
			case domain.RunDegraded:
				onlineRuns++
				degradedRuns++
			case domain.RunError, domain.RunInterrupted:
				failedRuns++
			}
		}
	}
	summary := fmt.Sprintf(
		"%d routes, %d online, %d degraded, %d failed",
		totalRuns,
		onlineRuns,
		degradedRuns,
		failedRuns,
	)
	switch {
	case totalRuns == 0:
		return "UNAVAILABLE", summary, nil
	case failedRuns > 0 || degradedRuns > 0:
		return "DEGRADED", summary, nil
	default:
		return "HEALTHY", summary, nil
	}
}
