package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/domain"
	"github.com/xigemax/apace/internal/health"
	"github.com/xigemax/apace/internal/instance"
	"github.com/xigemax/apace/internal/provider"
	cloudflarecore "github.com/xigemax/apace/internal/provider/core"
	"github.com/xigemax/apace/internal/staticweb"
	sqlitestore "github.com/xigemax/apace/internal/store/sqlite"
	"github.com/xigemax/apace/internal/token"
	"github.com/xigemax/apace/internal/variables"
	"github.com/xigemax/apace/internal/webhook"
)

type IdempotencyRecord = sqlitestore.IdempotencyRecord

type EventSink func(name string, payload any)

const (
	initialHealthCheckDelay     = 3 * time.Second
	defaultProviderStartTimeout = 45 * time.Second
)

type Options struct {
	Paths   config.Paths
	Version string
}

type Service struct {
	ctx           context.Context
	cancel        context.CancelFunc
	instanceLock  *instance.Lock
	paths         config.Paths
	store         *sqlitestore.Store
	static        *staticweb.Manager
	health        *health.Checker
	core          cloudflarecore.CloudflareManager
	version       string
	started       time.Time
	vars          *variables.Registry
	webhooks      *webhook.Service
	webhookEvents chan domain.WebhookEvent

	mu              sync.RWMutex
	restoreMu       sync.Mutex
	providerMu      sync.Mutex
	bg              sync.WaitGroup
	events          EventSink
	runners         map[domain.ProviderID]provider.Runner
	sessions        map[string]*activeSession
	tunnelLocks     map[string]*sync.Mutex
	healthCancels   map[string]context.CancelFunc
	healthFailures  map[string]int
	providerTimeout time.Duration
	closing         bool
	apiState        string
	apiError        string
	mcpState        string
	mcpError        string
	apiToken        string
	apiTokenSource  string
	apiRotatedAt    *time.Time
	mcpToken        string
	mcpTokenSource  string
	mcpRotatedAt    *time.Time
}

type activeSession struct {
	session   provider.Session
	profileID string
	stopping  bool
	done      chan struct{}
}

func New(ctx context.Context, options Options) (*Service, error) {
	instanceLock, err := instance.Acquire(options.Paths.DataDir)
	if err != nil {
		return nil, err
	}
	keepInstanceLock := false
	defer func() {
		if !keepInstanceLock {
			_ = instanceLock.Close()
		}
	}()

	store, err := sqlitestore.Open(ctx, options.Paths.DBPath)
	if err != nil {
		return nil, err
	}
	staticRoot := options.Paths.StaticDir
	if staticRoot == "" {
		staticRoot = filepath.Join(options.Paths.DataDir, "static")
	}
	staticManager, err := staticweb.New(staticRoot)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	appCtx, cancel := context.WithCancel(ctx)
	service := &Service{
		ctx:             appCtx,
		cancel:          cancel,
		instanceLock:    instanceLock,
		paths:           options.Paths,
		store:           store,
		static:          staticManager,
		health:          health.New(),
		core:            cloudflarecore.CloudflareManager{CoreDir: options.Paths.CoreDir},
		version:         options.Version,
		started:         time.Now().UTC(),
		webhookEvents:   make(chan domain.WebhookEvent, 512),
		runners:         make(map[domain.ProviderID]provider.Runner),
		sessions:        make(map[string]*activeSession),
		tunnelLocks:     make(map[string]*sync.Mutex),
		healthCancels:   make(map[string]context.CancelFunc),
		healthFailures:  make(map[string]int),
		providerTimeout: defaultProviderStartTimeout,
		apiState:        "DISABLED",
		mcpState:        "DISABLED",
	}
	service.runners[domain.ProviderCloudflare] = provider.Cloudflare{}
	service.runners[domain.ProviderLocaltunnel] = provider.Localtunnel{}
	service.runners[domain.ProviderServeo] = provider.SSHRunner{ProviderID: domain.ProviderServeo, Name: "Serveo"}
	service.runners[domain.ProviderLocalhostRun] = provider.SSHRunner{ProviderID: domain.ProviderLocalhostRun, Name: "localhost.run"}
	service.runners[domain.ProviderSrvUS] = provider.SSHRunner{
		ProviderID: domain.ProviderSrvUS,
		Name:       "srv.us",
		KeyPath:    filepath.Join(options.Paths.DataDir, "srv.us.key"),
	}
	service.vars = service.newVariableRegistry()
	webhookKeyPath := options.Paths.WebhookKeyPath
	if webhookKeyPath == "" {
		webhookKeyPath = filepath.Join(options.Paths.DataDir, "webhook.key")
	}
	webhookService, err := webhook.New(webhook.Options{
		Store:     store,
		KeyPath:   webhookKeyPath,
		Renderer:  service.renderVariableTemplate,
		EventSink: service.emit,
	})
	if err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	service.webhooks = webhookService
	if err := store.MarkInterruptedRuns(appCtx); err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	if err := store.MarkInterruptedOperations(appCtx); err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	if err := store.UpdateStaticTunnelURLs(appCtx, func(siteID string) (string, error) {
		siteURL := staticManager.SiteURL(siteID)
		if siteURL == "" {
			return "", fmt.Errorf("%w: static site files are unavailable", domain.ErrNotFound)
		}
		return siteURL, nil
	}); err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	apiToken, source, err := token.LoadOrCreate(options.Paths.TokenPath)
	if err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	mcpTokenPath := options.Paths.MCPTokenPath
	if mcpTokenPath == "" {
		mcpTokenPath = filepath.Join(options.Paths.DataDir, "mcp-token")
	}
	mcpToken, mcpSource, err := token.LoadOrCreateMCP(mcpTokenPath)
	if err != nil {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, err
	}
	if token.Match(apiToken, mcpToken) {
		_ = staticManager.Close(context.Background())
		_ = store.Close()
		cancel()
		return nil, fmt.Errorf("API and MCP tokens must be different")
	}
	service.apiToken = apiToken
	service.apiTokenSource = source
	service.mcpToken = mcpToken
	service.mcpTokenSource = mcpSource
	service.webhooks.Start(appCtx)
	service.bg.Add(1)
	go service.webhookEventLoop()
	go service.autoStartTunnels()
	keepInstanceLock = true
	return service, nil
}

func (s *Service) SetEventSink(sink EventSink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = sink
}

func (s *Service) emit(name string, payload any) {
	s.mu.RLock()
	sink := s.events
	s.mu.RUnlock()
	if sink != nil {
		sink(name, payload)
	}
}

func (s *Service) Close() error {
	s.cancel()
	s.mu.Lock()
	s.closing = true
	sessions := make([]*activeSession, 0, len(s.sessions))
	for _, active := range s.sessions {
		active.stopping = true
		sessions = append(sessions, active)
	}
	s.mu.Unlock()
	stopCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var stopWG sync.WaitGroup
	for _, active := range sessions {
		stopWG.Add(1)
		go func(active *activeSession) {
			defer stopWG.Done()
			_ = active.session.Stop(stopCtx)
			select {
			case <-active.done:
			case <-stopCtx.Done():
			}
		}(active)
	}
	stopWG.Wait()
	waitDone := make(chan struct{})
	go func() {
		s.bg.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-stopCtx.Done():
	}
	s.webhooks.Close()
	staticCtx, staticCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer staticCancel()
	staticErr := s.static.Close(staticCtx)
	storeErr := s.store.Close()
	lockErr := s.instanceLock.Close()
	return errors.Join(staticErr, storeErr, lockErr)
}

func (s *Service) Snapshot(ctx context.Context) (domain.AppSnapshot, error) {
	providers, err := s.store.Providers(ctx)
	if err != nil {
		return domain.AppSnapshot{}, err
	}
	if providers == nil {
		providers = []domain.Provider{}
	}
	tunnels, err := s.store.Tunnels(ctx)
	if err != nil {
		return domain.AppSnapshot{}, err
	}
	if tunnels == nil {
		tunnels = []domain.TunnelProfile{}
	}
	apiSettings, err := s.GetAPISettings(ctx)
	if err != nil {
		return domain.AppSnapshot{}, err
	}
	mcpSettings, err := s.GetMCPSettings(ctx)
	if err != nil {
		return domain.AppSnapshot{}, err
	}
	webhookSettings, err := s.GetWebhookSettings(ctx)
	if err != nil {
		return domain.AppSnapshot{}, err
	}
	return domain.AppSnapshot{
		Version: s.version, Providers: providers, Tunnels: tunnels, API: apiSettings, MCP: mcpSettings,
		Webhooks: webhookSettings, WebhookEvents: domain.WebhookEventCatalog(),
		CoreDownloadSources: cloudflarecore.CloudflareDownloadSources(),
	}, nil
}

func (s *Service) Version() string {
	return s.version
}

func (s *Service) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	return s.store.Providers(ctx)
}

func (s *Service) GetProvider(ctx context.Context, id domain.ProviderID) (domain.Provider, error) {
	return s.store.Provider(ctx, id)
}

func (s *Service) CheckProvider(ctx context.Context, id domain.ProviderID) (domain.CoreStatus, error) {
	s.providerMu.Lock()
	defer s.providerMu.Unlock()

	config, err := s.store.Provider(ctx, id)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	runner, ok := s.runners[id]
	if !ok {
		return domain.CoreStatus{}, fmt.Errorf("unsupported provider %s", id)
	}
	status, err := runner.Check(ctx, config)
	if err != nil {
		return domain.CoreStatus{}, err
	}
	now := time.Now().UTC()
	config.LastCheckedAt = &now
	config.UpdatedAt = now
	if status.Available {
		config.Status = domain.HealthHealthy
		config.LastError = ""
		if status.Path != "" {
			config.CorePath = status.Path
		}
		if status.Version != "" {
			config.CoreVersion = status.Version
		}
		if status.SHA256 != "" {
			config.CoreSHA256 = status.SHA256
		}
	} else {
		config.Status = domain.HealthDegraded
		config.LastError = status.Message
	}
	if err := s.store.UpdateProvider(ctx, config); err != nil {
		return status, err
	}
	s.emit("provider:core-state", status)
	return status, nil
}

func (s *Service) UpdateProvider(ctx context.Context, id domain.ProviderID, input domain.UpdateProviderInput) (domain.Provider, error) {
	s.providerMu.Lock()
	defer s.providerMu.Unlock()

	config, err := s.store.Provider(ctx, id)
	if err != nil {
		return domain.Provider{}, err
	}
	if input.IsEnabled != nil && !*input.IsEnabled && config.Enabled {
		tunnels, err := s.store.Tunnels(ctx)
		if err != nil {
			return domain.Provider{}, err
		}
		for _, tunnel := range tunnels {
			for _, run := range tunnel.ProviderRuns {
				if run.ProviderID == id && isActive(&run) {
					return domain.Provider{}, fmt.Errorf(
						"%w: provider has active routes; close their tunnels before disabling it",
						domain.ErrConflict,
					)
				}
			}
		}
	}
	if input.IsEnabled != nil {
		config.Enabled = *input.IsEnabled
	}
	if input.CoreMode != nil {
		config.CoreMode = *input.CoreMode
	}
	if input.CorePath != nil {
		config.CorePath = strings.TrimSpace(*input.CorePath)
	}
	if input.CoreDownloadSource != nil {
		config.CoreDownloadSource = strings.TrimSpace(*input.CoreDownloadSource)
	}
	if input.Endpoint != nil {
		config.Endpoint = strings.TrimRight(strings.TrimSpace(*input.Endpoint), "/")
	}
	if input.SSHHost != nil {
		config.SSHHost = strings.TrimSpace(*input.SSHHost)
	}
	if input.SSHPort != nil {
		config.SSHPort = *input.SSHPort
	}
	if input.SSHUser != nil {
		config.SSHUser = strings.TrimSpace(*input.SSHUser)
	}
	if input.Priority != nil {
		config.Priority = *input.Priority
	}
	if config.Endpoint != "" {
		parsed, err := url.Parse(config.Endpoint)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return domain.Provider{}, fmt.Errorf("%w: provider endpoint must be an HTTP(S) URL", domain.ErrInvalidInput)
		}
	}
	if config.SSHPort < 0 || config.SSHPort > 65535 {
		return domain.Provider{}, fmt.Errorf("%w: SSH port is invalid", domain.ErrInvalidInput)
	}
	if id != domain.ProviderCloudflare {
		config.CoreMode = domain.CoreModeBuiltin
		config.CorePath = ""
		config.CoreDownloadSource = domain.CoreDownloadSourceAuto
	} else {
		source, valid := cloudflarecore.NormalizeCloudflareDownloadSource(config.CoreDownloadSource)
		if !valid {
			return domain.Provider{}, fmt.Errorf(
				"%w: unknown Cloudflare core download source %q",
				domain.ErrInvalidInput,
				config.CoreDownloadSource,
			)
		}
		config.CoreDownloadSource = source
	}
	config.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateProvider(ctx, config); err != nil {
		return domain.Provider{}, err
	}
	s.emit("provider:changed", config)
	return config, nil
}

func (s *Service) ListTunnels(ctx context.Context) ([]domain.TunnelProfile, error) {
	return s.store.Tunnels(ctx)
}

func (s *Service) GetTunnel(ctx context.Context, id string) (domain.TunnelProfile, error) {
	return s.store.Tunnel(ctx, id)
}

func (s *Service) CreateTunnel(ctx context.Context, input domain.CreateTunnelInput) (domain.TunnelProfile, error) {
	normalized, err := s.normalizeCreate(ctx, input)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	profile, err := s.store.CreateTunnel(ctx, normalized)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	return s.store.Tunnel(ctx, profile.ID)
}

func (s *Service) BeginStaticSite(ctx context.Context) (domain.StaticSiteDraft, error) {
	return s.static.Begin(ctx)
}

func (s *Service) AddStaticSiteFile(
	ctx context.Context,
	draftID string,
	filePath string,
	data []byte,
) (domain.StaticSiteDraft, error) {
	return s.static.AddFile(ctx, draftID, filePath, data)
}

func (s *Service) CompleteStaticSite(ctx context.Context, draftID string) (domain.StaticSite, error) {
	site, err := s.static.Complete(ctx, draftID)
	if err != nil {
		return domain.StaticSite{}, err
	}
	if err := s.store.CreateStaticSite(ctx, site); err != nil {
		_ = s.static.Remove(context.Background(), site.ID)
		return domain.StaticSite{}, err
	}
	return site, nil
}

func (s *Service) DiscardStaticSiteDraft(ctx context.Context, draftID string) error {
	return s.static.DiscardDraft(ctx, draftID)
}

func (s *Service) GetStaticSite(ctx context.Context, id string) (domain.StaticSite, error) {
	return s.store.StaticSite(ctx, id)
}

func (s *Service) ListStaticSites(
	ctx context.Context,
	limit int,
	offset int,
) ([]domain.StaticSite, bool, error) {
	return s.store.StaticSites(ctx, limit, offset)
}

func (s *Service) DeleteStaticSite(ctx context.Context, id string) error {
	profileID, used, err := s.store.StaticSiteUsage(ctx, id)
	if err != nil {
		return err
	}
	if used {
		return fmt.Errorf("%w: static site is used by tunnel %s", domain.ErrConflict, profileID)
	}
	if err := s.store.DeleteStaticSite(ctx, id); err != nil {
		return err
	}
	return s.static.Remove(ctx, id)
}

func (s *Service) UpdateTunnel(ctx context.Context, id string, input domain.UpdateTunnelInput) (domain.TunnelProfile, error) {
	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if profile.Version != input.Version {
		return domain.TunnelProfile{}, domain.ErrVersionConflict
	}
	active := hasActiveRun(profile)
	originalSourceType := normalizeSourceType(profile.SourceType)
	originalStaticSiteID := profile.StaticSiteID
	sourceType := originalSourceType
	staticSiteID := originalStaticSiteID
	if input.SourceType != nil {
		sourceType = normalizeSourceType(*input.SourceType)
		if !sourceType.Valid() {
			return domain.TunnelProfile{}, fmt.Errorf("%w: unknown tunnel source type", domain.ErrInvalidInput)
		}
	}
	if input.StaticSiteID != nil {
		staticSiteID = strings.TrimSpace(*input.StaticSiteID)
	}
	if sourceType == domain.SourceStatic {
		if staticSiteID == "" {
			return domain.TunnelProfile{}, fmt.Errorf("%w: static site id is required", domain.ErrInvalidInput)
		}
	} else {
		staticSiteID = ""
	}
	sourceChanged := sourceType != originalSourceType || staticSiteID != originalStaticSiteID
	if sourceChanged && active {
		return domain.TunnelProfile{}, domain.ErrConflict
	}
	providerIDs := providerIDsForProfile(profile)
	originalProviderIDs := providerIDs
	providersChanged := false
	if input.ProviderIDs != nil {
		normalized, err := s.normalizeProviderIDsWithPreserved(
			ctx,
			input.ProviderIDs,
			providerIDs,
		)
		if err != nil {
			return domain.TunnelProfile{}, err
		}
		if input.ProviderID != nil && *input.ProviderID != normalized[0] {
			return domain.TunnelProfile{}, fmt.Errorf("%w: providerId must match the first providerIds entry", domain.ErrInvalidInput)
		}
		providersChanged = !sameProviderIDs(providerIDs, normalized)
		providerIDs = normalized
	} else if input.ProviderID != nil {
		normalized, err := s.normalizeProviderIDsWithPreserved(
			ctx,
			[]domain.ProviderID{*input.ProviderID},
			providerIDs,
		)
		if err != nil {
			return domain.TunnelProfile{}, err
		}
		providersChanged = !sameProviderIDs(providerIDs, normalized)
		providerIDs = normalized
	}
	if providersChanged && active && !containsAllProviderIDs(providerIDs, originalProviderIDs) {
		return domain.TunnelProfile{}, domain.ErrConflict
	}
	if input.IsEnabled != nil && !*input.IsEnabled && active {
		return domain.TunnelProfile{}, domain.ErrConflict
	}
	if input.Name != nil {
		profile.Name = strings.TrimSpace(*input.Name)
	}
	if input.LocalURL != nil && sourceType == domain.SourceLocal {
		profile.LocalURL = strings.TrimSpace(*input.LocalURL)
	}
	if input.IsEnabled != nil {
		profile.Enabled = *input.IsEnabled
	}
	if input.AutoStart != nil {
		profile.AutoStart = *input.AutoStart
	}
	if input.HealthPath != nil {
		profile.HealthPath = *input.HealthPath
	}
	if input.HealthIntervalSeconds != nil {
		profile.HealthIntervalSeconds = *input.HealthIntervalSeconds
	}
	if input.ExpectedStatusMin != nil {
		profile.ExpectedStatusMin = *input.ExpectedStatusMin
	}
	if input.ExpectedStatusMax != nil {
		profile.ExpectedStatusMax = *input.ExpectedStatusMax
	}
	profile.ProviderIDs = providerIDs
	profile.ProviderID = providerIDs[0]
	profile.SourceType = sourceType
	profile.StaticSiteID = staticSiteID
	if sourceType == domain.SourceStatic {
		site, err := s.store.StaticSite(ctx, staticSiteID)
		if err != nil {
			return domain.TunnelProfile{}, err
		}
		usedBy, used, err := s.store.StaticSiteUsage(ctx, staticSiteID)
		if err != nil {
			return domain.TunnelProfile{}, err
		}
		if used && usedBy != profile.ID {
			return domain.TunnelProfile{}, fmt.Errorf("%w: static site is already attached to another tunnel", domain.ErrConflict)
		}
		profile.LocalURL = s.static.SiteURL(site.ID)
	}
	if err := validateTunnel(profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	if err := s.store.UpdateTunnel(ctx, profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	if sourceChanged && originalStaticSiteID != "" && originalStaticSiteID != staticSiteID {
		s.deleteUnusedStaticSite(originalStaticSiteID)
	}
	return s.store.Tunnel(ctx, id)
}

func (s *Service) DeleteTunnel(ctx context.Context, id string) error {
	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteTunnel(ctx, id); err != nil {
		return err
	}
	if profile.StaticSiteID != "" {
		s.deleteUnusedStaticSite(profile.StaticSiteID)
	}
	return nil
}

func (s *Service) SetTunnelEnabled(ctx context.Context, id string, enabled bool) (domain.TunnelProfile, error) {
	profile, err := s.GetTunnel(ctx, id)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if enabled {
		providerIDs, err := s.enabledProviderIDs(ctx, providerIDsForProfile(profile))
		if err != nil {
			return domain.TunnelProfile{}, err
		}
		if len(providerIDs) == 0 {
			return domain.TunnelProfile{}, fmt.Errorf(
				"%w: enable at least one configured provider first",
				domain.ErrConflict,
			)
		}
	}
	if hasActiveRun(profile) {
		if enabled {
			return profile, nil
		}
		return domain.TunnelProfile{}, domain.ErrConflict
	}
	profile.Enabled = enabled
	if err := s.store.UpdateTunnel(ctx, profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	return s.GetTunnel(ctx, id)
}

func (s *Service) RemoveTunnelProvider(
	ctx context.Context,
	id string,
	providerID domain.ProviderID,
) (domain.TunnelProfile, error) {
	lock := s.tunnelLock(id)
	lock.Lock()
	defer lock.Unlock()

	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if !providerID.Valid() {
		return domain.TunnelProfile{}, fmt.Errorf("%w: unknown provider", domain.ErrInvalidInput)
	}
	providerIDs := providerIDsForProfile(profile)
	if !containsProviderID(providerIDs, providerID) {
		return domain.TunnelProfile{}, fmt.Errorf("%w: provider is not configured for this tunnel", domain.ErrNotFound)
	}
	if len(providerIDs) == 1 {
		return domain.TunnelProfile{}, fmt.Errorf("%w: a tunnel requires at least one provider", domain.ErrConflict)
	}

	for _, run := range profile.ProviderRuns {
		if run.ProviderID != providerID || !isActive(&run) {
			continue
		}
		if err := s.stopRunLocked(ctx, run); err != nil {
			return domain.TunnelProfile{}, err
		}
		break
	}

	remaining := make([]domain.ProviderID, 0, len(providerIDs)-1)
	for _, configuredProviderID := range providerIDs {
		if configuredProviderID != providerID {
			remaining = append(remaining, configuredProviderID)
		}
	}
	profile.ProviderIDs = remaining
	profile.ProviderID = remaining[0]
	if err := s.store.UpdateTunnel(ctx, profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	return s.store.Tunnel(ctx, id)
}

func (s *Service) StartTunnel(ctx context.Context, id string, input domain.StartTunnelInput) (domain.TunnelRun, error) {
	lock := s.tunnelLock(id)
	lock.Lock()
	defer lock.Unlock()

	s.mu.RLock()
	closing := s.closing
	s.mu.RUnlock()
	if closing {
		return domain.TunnelRun{}, fmt.Errorf("%w: application is shutting down", domain.ErrConflict)
	}

	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	if !profile.Enabled {
		return domain.TunnelRun{}, fmt.Errorf("%w: tunnel is disabled", domain.ErrConflict)
	}
	providerIDs, err := s.enabledProviderIDs(ctx, providerIDsForProfile(profile))
	if err != nil {
		return domain.TunnelRun{}, err
	}
	if len(providerIDs) == 0 {
		return domain.TunnelRun{}, fmt.Errorf(
			"%w: no enabled providers are configured for this tunnel",
			domain.ErrConflict,
		)
	}
	activeRuns := activeProviderRuns(profile)
	if input.ReplaceActive && len(activeRuns) > 0 {
		if err := s.stopRunsLocked(ctx, activeRuns); err != nil {
			return domain.TunnelRun{}, err
		}
		activeRuns = nil
		profile, err = s.store.Tunnel(ctx, id)
		if err != nil {
			return domain.TunnelRun{}, err
		}
	}
	if !input.ReplaceActive && len(activeRuns) == len(providerIDs) {
		if run := preferredRun(profile); run != nil {
			return *run, nil
		}
	}

	activeProviderSet := make(map[domain.ProviderID]struct{}, len(activeRuns))
	for _, run := range activeRuns {
		activeProviderSet[run.ProviderID] = struct{}{}
	}
	providersToStart := make([]domain.ProviderID, 0, len(providerIDs))
	for _, providerID := range providerIDs {
		if _, exists := activeProviderSet[providerID]; !exists {
			providersToStart = append(providersToStart, providerID)
		}
	}
	if len(providersToStart) == 0 {
		if run := preferredRun(profile); run != nil {
			return *run, nil
		}
		return domain.TunnelRun{}, domain.ErrNotFound
	}

	results := make([]providerStartResult, len(providersToStart))
	prepared := make([]preparedProviderStart, len(providersToStart))
	preparedOK := make([]bool, len(providersToStart))
	for index, providerID := range providersToStart {
		results[index].providerID = providerID
		start, err := s.prepareProviderStart(ctx, profile, providerID)
		if err != nil {
			results[index].err = err
			continue
		}
		prepared[index] = start
		preparedOK[index] = true
	}
	var wait sync.WaitGroup
	for index, providerID := range providersToStart {
		if !preparedOK[index] {
			continue
		}
		wait.Add(1)
		go func(index int, providerID domain.ProviderID) {
			defer wait.Done()
			run, err := s.launchProvider(ctx, profile, prepared[index])
			results[index] = providerStartResult{providerID: providerID, run: run, err: err}
		}(index, providerID)
	}
	wait.Wait()

	started := len(activeRuns) > 0
	var startErrors []error
	for _, result := range results {
		if result.err == nil {
			started = true
		} else {
			startErrors = append(startErrors, fmt.Errorf("%s: %w", result.providerID, result.err))
		}
	}
	updated, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	run := preferredRun(updated)
	if run == nil {
		for _, result := range results {
			if result.run.ID != "" {
				candidate := result.run
				run = &candidate
				break
			}
		}
	}
	if run == nil {
		return domain.TunnelRun{}, errors.Join(startErrors...)
	}
	if !started {
		return *run, errors.Join(startErrors...)
	}
	return *run, nil
}

type providerStartResult struct {
	providerID domain.ProviderID
	run        domain.TunnelRun
	err        error
}

type preparedProviderStart struct {
	provider domain.Provider
	runner   provider.Runner
	run      domain.TunnelRun
}

func (s *Service) prepareProviderStart(ctx context.Context, profile domain.TunnelProfile, providerID domain.ProviderID) (preparedProviderStart, error) {
	providerConfig, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return preparedProviderStart{}, err
	}
	if !providerConfig.Enabled {
		return preparedProviderStart{}, fmt.Errorf("%w: provider is disabled", domain.ErrConflict)
	}
	runner, ok := s.runners[providerID]
	if !ok {
		return preparedProviderStart{}, fmt.Errorf("unsupported provider %s", providerID)
	}
	run, err := s.store.CreateRun(ctx, profile, providerID)
	if err != nil {
		return preparedProviderStart{}, err
	}
	s.emitTunnelState(run, "")
	return preparedProviderStart{provider: providerConfig, runner: runner, run: run}, nil
}

func (s *Service) launchProvider(ctx context.Context, profile domain.TunnelProfile, prepared preparedProviderStart) (domain.TunnelRun, error) {
	run := prepared.run
	session, err := prepared.runner.Start(s.ctx, provider.StartRequest{
		Profile:  profile,
		Provider: prepared.provider,
		VerifyHostKey: func(host string, port int, fingerprint string) error {
			return s.verifyHostKey(ctx, run.ProviderID, host, port, fingerprint)
		},
	})
	if err != nil {
		previousState := run.State
		run.State = domain.RunError
		run.LastError = err.Error()
		now := time.Now().UTC()
		run.EndedAt = &now
		_ = s.store.UpdateRun(ctx, run)
		s.emitTunnelState(run, previousState)
		s.emitTunnelRunEnded(run)
		_, _ = s.addTunnelLog(ctx, domain.LogEntry{
			RunID: run.ID, ProviderID: run.ProviderID, Level: "ERROR", Message: err.Error(),
		})
		return run, err
	}
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = session.Stop(stopCtx)
		cancel()
		previousState := run.State
		run.State = domain.RunStopped
		now := time.Now().UTC()
		run.EndedAt = &now
		_ = s.store.UpdateRun(ctx, run)
		s.emitTunnelState(run, previousState)
		s.emitTunnelRunEnded(run)
		return run, fmt.Errorf("%w: application is shutting down", domain.ErrConflict)
	}
	active := &activeSession{session: session, profileID: profile.ID, done: make(chan struct{})}
	s.sessions[run.ID] = active
	s.bg.Add(1)
	s.mu.Unlock()
	go s.consumeEvents(profile.ID, run.ID, session)
	return run, nil
}

func (s *Service) StopTunnel(ctx context.Context, id string) error {
	lock := s.tunnelLock(id)
	lock.Lock()
	defer lock.Unlock()
	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return err
	}
	activeRuns := activeProviderRuns(profile)
	if len(activeRuns) == 0 {
		return nil
	}
	return s.stopRunsLocked(ctx, activeRuns)
}

func (s *Service) StopRun(ctx context.Context, runID string) error {
	run, err := s.store.Run(ctx, runID)
	if err != nil {
		return err
	}
	lock := s.tunnelLock(run.ProfileID)
	lock.Lock()
	defer lock.Unlock()
	return s.stopRunLocked(ctx, run)
}

func (s *Service) stopRunsLocked(ctx context.Context, runs []domain.TunnelRun) error {
	if len(runs) == 0 {
		return nil
	}
	errs := make([]error, len(runs))
	var wait sync.WaitGroup
	for index, run := range runs {
		wait.Add(1)
		go func(index int, run domain.TunnelRun) {
			defer wait.Done()
			errs[index] = s.stopRunLocked(ctx, run)
		}(index, run)
	}
	wait.Wait()
	return errors.Join(errs...)
}

func (s *Service) stopRunLocked(ctx context.Context, run domain.TunnelRun) error {
	previousState := run.State
	alreadyEnded := run.EndedAt != nil
	s.mu.Lock()
	active := s.sessions[run.ID]
	if active != nil {
		active.stopping = true
	}
	cancelHealth := s.healthCancels[run.ID]
	s.mu.Unlock()
	if cancelHealth != nil {
		cancelHealth()
	}
	run.State = domain.RunStopping
	if err := s.store.UpdateRun(ctx, run); err != nil {
		return err
	}
	s.emitTunnelState(run, previousState)
	if active != nil {
		stopCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		_ = active.session.Stop(stopCtx)
		select {
		case <-active.done:
		case <-stopCtx.Done():
		}
		cancel()
	}
	now := time.Now().UTC()
	run.State = domain.RunStopped
	run.EndedAt = &now
	s.mu.Lock()
	delete(s.sessions, run.ID)
	delete(s.healthCancels, run.ID)
	delete(s.healthFailures, run.ID)
	s.mu.Unlock()
	if err := s.store.UpdateRun(ctx, run); err != nil {
		return err
	}
	s.emitTunnelState(run, domain.RunStopping)
	if !alreadyEnded {
		s.emitTunnelRunEnded(run)
	}
	return nil
}

func (s *Service) RefreshTunnelLink(ctx context.Context, id string) (domain.TunnelRun, error) {
	return s.StartTunnel(ctx, id, domain.StartTunnelInput{ReplaceActive: true})
}

func (s *Service) RefreshTunnelProviderLink(
	ctx context.Context,
	id string,
	providerID domain.ProviderID,
) (domain.TunnelRun, error) {
	lock := s.tunnelLock(id)
	lock.Lock()
	defer lock.Unlock()

	s.mu.RLock()
	closing := s.closing
	s.mu.RUnlock()
	if closing {
		return domain.TunnelRun{}, fmt.Errorf("%w: application is shutting down", domain.ErrConflict)
	}

	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	if !profile.Enabled {
		return domain.TunnelRun{}, fmt.Errorf("%w: tunnel is disabled", domain.ErrConflict)
	}
	if !providerID.Valid() {
		return domain.TunnelRun{}, fmt.Errorf("%w: unknown provider", domain.ErrInvalidInput)
	}
	if !containsProviderID(providerIDsForProfile(profile), providerID) {
		return domain.TunnelRun{}, fmt.Errorf(
			"%w: provider is not configured for this tunnel",
			domain.ErrNotFound,
		)
	}
	providerConfig, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	if !providerConfig.Enabled {
		return domain.TunnelRun{}, fmt.Errorf("%w: provider is disabled", domain.ErrConflict)
	}

	if active := runForProvider(profile.ProviderRuns, providerID); isActive(active) {
		if err := s.stopRunLocked(ctx, *active); err != nil {
			return domain.TunnelRun{}, err
		}
		profile, err = s.store.Tunnel(ctx, id)
		if err != nil {
			return domain.TunnelRun{}, err
		}
	}

	prepared, err := s.prepareProviderStart(ctx, profile, providerID)
	if err != nil {
		return domain.TunnelRun{}, err
	}
	return s.launchProvider(ctx, profile, prepared)
}

func (s *Service) ChangeTunnelProvider(ctx context.Context, id string, providerID domain.ProviderID) (domain.TunnelProfile, error) {
	profile, err := s.store.Tunnel(ctx, id)
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	if hasActiveRun(profile) {
		return domain.TunnelProfile{}, domain.ErrConflict
	}
	providerIDs, err := s.normalizeProviderIDs(ctx, []domain.ProviderID{providerID})
	if err != nil {
		return domain.TunnelProfile{}, err
	}
	profile.ProviderID = providerIDs[0]
	profile.ProviderIDs = providerIDs
	if err := s.store.UpdateTunnel(ctx, profile); err != nil {
		return domain.TunnelProfile{}, err
	}
	return s.store.Tunnel(ctx, id)
}

func (s *Service) ListRuns(ctx context.Context, profileID string, limit int) ([]domain.TunnelRun, error) {
	return s.store.Runs(ctx, profileID, limit)
}

func (s *Service) ListRunsPage(
	ctx context.Context,
	profileID string,
	limit int,
	offset int,
) ([]domain.TunnelRun, bool, error) {
	return s.store.RunsPage(ctx, profileID, limit, offset)
}

func (s *Service) ListTunnelsSince(
	ctx context.Context,
	since time.Time,
	limit int,
	offset int,
) ([]domain.TunnelProfile, bool, error) {
	return s.store.TunnelsSince(ctx, since, limit, offset)
}

func (s *Service) GetTunnelSince(ctx context.Context, id string, since time.Time) (domain.TunnelProfile, error) {
	return s.store.TunnelSince(ctx, id, since)
}

func (s *Service) GetRun(ctx context.Context, id string) (domain.TunnelRun, error) {
	return s.store.Run(ctx, id)
}

func (s *Service) ListRunsSince(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.TunnelRun, bool, error) {
	return s.store.RunsSince(ctx, profileID, since, limit, offset)
}

func (s *Service) ListLogs(ctx context.Context, profileID string, limit int) ([]domain.LogEntry, error) {
	return s.store.Logs(ctx, profileID, limit)
}

func (s *Service) ListLogsPage(
	ctx context.Context,
	profileID string,
	limit int,
	offset int,
) ([]domain.LogEntry, bool, error) {
	return s.store.LogsPage(ctx, profileID, limit, offset)
}

func (s *Service) ListLogsSince(
	ctx context.Context,
	profileID string,
	since time.Time,
	limit int,
	offset int,
) ([]domain.LogEntry, bool, error) {
	return s.store.LogsSince(ctx, profileID, since, limit, offset)
}

func (s *Service) TunnelLog(ctx context.Context, entry domain.LogEntry) error {
	_, err := s.addTunnelLog(ctx, entry)
	return err
}

func (s *Service) normalizeCreate(ctx context.Context, input domain.CreateTunnelInput) (domain.CreateTunnelInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.SourceType = normalizeSourceType(input.SourceType)
	input.LocalURL = strings.TrimSpace(input.LocalURL)
	input.StaticSiteID = strings.TrimSpace(input.StaticSiteID)
	input.HealthPath = strings.TrimSpace(input.HealthPath)
	if !input.SourceType.Valid() {
		return domain.CreateTunnelInput{}, fmt.Errorf("%w: unknown tunnel source type", domain.ErrInvalidInput)
	}
	switch input.SourceType {
	case domain.SourceStatic:
		if input.StaticSiteID == "" {
			return domain.CreateTunnelInput{}, fmt.Errorf("%w: static site id is required", domain.ErrInvalidInput)
		}
		site, err := s.store.StaticSite(ctx, input.StaticSiteID)
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		profileID, used, err := s.store.StaticSiteUsage(ctx, site.ID)
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		if used {
			return domain.CreateTunnelInput{}, fmt.Errorf(
				"%w: static site is already attached to tunnel %s",
				domain.ErrConflict,
				profileID,
			)
		}
		input.LocalURL = s.static.SiteURL(site.ID)
	case domain.SourceLocal:
		input.StaticSiteID = ""
	}
	var providerIDs []domain.ProviderID
	switch {
	case input.ProviderIDs != nil:
		normalized, err := s.normalizeProviderIDs(ctx, input.ProviderIDs)
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		providerIDs = normalized
		if input.ProviderID != "" && input.ProviderID != providerIDs[0] {
			return domain.CreateTunnelInput{}, fmt.Errorf("%w: providerId must match the first providerIds entry", domain.ErrInvalidInput)
		}
	case input.ProviderID != "":
		normalized, err := s.normalizeProviderIDs(ctx, []domain.ProviderID{input.ProviderID})
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		providerIDs = normalized
	default:
		defaultProviderID, err := s.defaultProviderID(ctx)
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		normalized, err := s.normalizeProviderIDs(ctx, []domain.ProviderID{defaultProviderID})
		if err != nil {
			return domain.CreateTunnelInput{}, err
		}
		providerIDs = normalized
	}
	input.ProviderID = providerIDs[0]
	input.ProviderIDs = providerIDs
	if input.HealthPath == "" {
		input.HealthPath = "/"
	}
	if input.HealthIntervalSeconds == 0 {
		input.HealthIntervalSeconds = 30
	}
	if input.ExpectedStatusMin == 0 {
		input.ExpectedStatusMin = 200
	}
	if input.ExpectedStatusMax == 0 {
		input.ExpectedStatusMax = 399
	}
	profile := domain.TunnelProfile{
		Name: input.Name, SourceType: input.SourceType, LocalURL: input.LocalURL,
		StaticSiteID: input.StaticSiteID, ProviderID: input.ProviderID, ProviderIDs: input.ProviderIDs,
		HealthPath: input.HealthPath, HealthIntervalSeconds: input.HealthIntervalSeconds,
		ExpectedStatusMin: input.ExpectedStatusMin, ExpectedStatusMax: input.ExpectedStatusMax,
	}
	if err := validateTunnel(profile); err != nil {
		return domain.CreateTunnelInput{}, err
	}
	return input, nil
}

func validateTunnel(profile domain.TunnelProfile) error {
	if profile.Name == "" || len([]rune(profile.Name)) > 80 {
		return fmt.Errorf("%w: tunnel name must be 1-80 characters", domain.ErrInvalidInput)
	}
	if !profile.SourceType.Valid() {
		return fmt.Errorf("%w: unknown tunnel source type", domain.ErrInvalidInput)
	}
	if profile.SourceType == domain.SourceStatic && profile.StaticSiteID == "" {
		return fmt.Errorf("%w: static site id is required", domain.ErrInvalidInput)
	}
	if profile.SourceType == domain.SourceLocal && profile.StaticSiteID != "" {
		return fmt.Errorf("%w: local tunnel cannot reference a static site", domain.ErrInvalidInput)
	}
	parsed, err := url.Parse(profile.LocalURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%w: local URL must be an HTTP(S) URL", domain.ErrInvalidInput)
	}
	providerIDs := providerIDsForProfile(profile)
	if len(providerIDs) == 0 {
		return fmt.Errorf("%w: at least one provider is required", domain.ErrInvalidInput)
	}
	for _, providerID := range providerIDs {
		if !providerID.Valid() {
			return fmt.Errorf("%w: unknown provider", domain.ErrInvalidInput)
		}
	}
	if profile.ProviderID != providerIDs[0] {
		return fmt.Errorf("%w: providerId must match the first providerIds entry", domain.ErrInvalidInput)
	}
	if profile.HealthPath == "" || !strings.HasPrefix(profile.HealthPath, "/") {
		return fmt.Errorf("%w: health path must start with /", domain.ErrInvalidInput)
	}
	if profile.HealthIntervalSeconds < 5 || profile.HealthIntervalSeconds > 3600 {
		return fmt.Errorf("%w: health interval must be 5-3600 seconds", domain.ErrInvalidInput)
	}
	if profile.ExpectedStatusMin < 100 || profile.ExpectedStatusMax > 599 || profile.ExpectedStatusMin > profile.ExpectedStatusMax {
		return fmt.Errorf("%w: expected status range is invalid", domain.ErrInvalidInput)
	}
	return nil
}

func normalizeSourceType(value domain.TunnelSourceType) domain.TunnelSourceType {
	if value == "" {
		return domain.SourceLocal
	}
	return value
}

func (s *Service) normalizeProviderIDs(ctx context.Context, providerIDs []domain.ProviderID) ([]domain.ProviderID, error) {
	return s.normalizeProviderIDsWithPreserved(ctx, providerIDs, nil)
}

func (s *Service) normalizeProviderIDsWithPreserved(
	ctx context.Context,
	providerIDs []domain.ProviderID,
	preservedProviderIDs []domain.ProviderID,
) ([]domain.ProviderID, error) {
	if len(providerIDs) == 0 {
		return nil, fmt.Errorf("%w: at least one provider is required", domain.ErrInvalidInput)
	}
	normalized := domain.CanonicalProviderIDs(providerIDs)
	preserved := make(map[domain.ProviderID]struct{}, len(preservedProviderIDs))
	for _, providerID := range preservedProviderIDs {
		preserved[providerID] = struct{}{}
	}
	enabledCount := 0
	for _, providerID := range normalized {
		if !providerID.Valid() {
			return nil, fmt.Errorf("%w: unknown provider", domain.ErrInvalidInput)
		}
		config, err := s.store.Provider(ctx, providerID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, fmt.Errorf("%w: unknown provider", domain.ErrInvalidInput)
			}
			return nil, err
		}
		if config.Enabled {
			enabledCount++
			continue
		}
		if _, keep := preserved[providerID]; !keep {
			return nil, fmt.Errorf("%w: provider %s is disabled", domain.ErrInvalidInput, providerID)
		}
	}
	if enabledCount == 0 {
		return nil, fmt.Errorf(
			"%w: at least one enabled provider is required",
			domain.ErrInvalidInput,
		)
	}
	return normalized, nil
}

func (s *Service) enabledProviderIDs(
	ctx context.Context,
	providerIDs []domain.ProviderID,
) ([]domain.ProviderID, error) {
	result := make([]domain.ProviderID, 0, len(providerIDs))
	for _, providerID := range providerIDs {
		config, err := s.store.Provider(ctx, providerID)
		if err != nil {
			return nil, err
		}
		if config.Enabled {
			result = append(result, providerID)
		}
	}
	return result, nil
}

func (s *Service) defaultProviderID(ctx context.Context) (domain.ProviderID, error) {
	providers, err := s.store.Providers(ctx)
	if err != nil {
		return "", err
	}
	for _, provider := range providers {
		if provider.Enabled {
			return provider.ID, nil
		}
	}
	return "", fmt.Errorf(
		"%w: enable at least one provider before creating a tunnel",
		domain.ErrConflict,
	)
}

func isActive(run *domain.TunnelRun) bool {
	if run == nil {
		return false
	}
	return isActiveRunState(run.State)
}

func providerIDsForProfile(profile domain.TunnelProfile) []domain.ProviderID {
	providerIDs := domain.CanonicalProviderIDs(profile.ProviderIDs)
	if len(providerIDs) == 0 && profile.ProviderID.Valid() {
		providerIDs = []domain.ProviderID{profile.ProviderID}
	}
	return providerIDs
}

func activeProviderRuns(profile domain.TunnelProfile) []domain.TunnelRun {
	result := make([]domain.TunnelRun, 0, len(profile.ProviderRuns))
	for _, run := range profile.ProviderRuns {
		if isActive(&run) {
			result = append(result, run)
		}
	}
	return result
}

func hasActiveRun(profile domain.TunnelProfile) bool {
	if len(profile.ProviderRuns) == 0 {
		return isActive(profile.CurrentRun)
	}
	return len(activeProviderRuns(profile)) > 0
}

func preferredRun(profile domain.TunnelProfile) *domain.TunnelRun {
	if run := chooseProfileRun(profile); run != nil {
		return run
	}
	if profile.CurrentRun != nil {
		run := *profile.CurrentRun
		return &run
	}
	return nil
}

func chooseProfileRun(profile domain.TunnelProfile) *domain.TunnelRun {
	providerIDs := providerIDsForProfile(profile)
	runs := profile.ProviderRuns
	for _, providerID := range providerIDs {
		if run := runForProvider(runs, providerID); run != nil && isActive(run) {
			copy := *run
			return &copy
		}
	}
	for _, run := range runs {
		if isActive(&run) {
			copy := run
			return &copy
		}
	}
	for _, providerID := range providerIDs {
		if run := runForProvider(runs, providerID); run != nil {
			copy := *run
			return &copy
		}
	}
	return nil
}

func runForProvider(runs []domain.TunnelRun, providerID domain.ProviderID) *domain.TunnelRun {
	for index := range runs {
		if runs[index].ProviderID == providerID {
			return &runs[index]
		}
	}
	return nil
}

func containsProviderID(providerIDs []domain.ProviderID, target domain.ProviderID) bool {
	for _, providerID := range providerIDs {
		if providerID == target {
			return true
		}
	}
	return false
}

func sameProviderIDs(left, right []domain.ProviderID) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func containsAllProviderIDs(providerIDs []domain.ProviderID, required []domain.ProviderID) bool {
	for _, providerID := range required {
		if !containsProviderID(providerIDs, providerID) {
			return false
		}
	}
	return true
}

func isActiveRunState(state domain.RunState) bool {
	switch state {
	case domain.RunStarting, domain.RunOnline, domain.RunDegraded, domain.RunStopping:
		return true
	default:
		return false
	}
}

func (s *Service) tunnelLock(id string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if lock := s.tunnelLocks[id]; lock != nil {
		return lock
	}
	lock := &sync.Mutex{}
	s.tunnelLocks[id] = lock
	return lock
}

func (s *Service) verifyHostKey(ctx context.Context, providerID domain.ProviderID, host string, port int, fingerprint string) error {
	existing, found, err := s.store.HostKey(ctx, providerID)
	if err != nil {
		return err
	}
	if found {
		if existing != fingerprint {
			return fmt.Errorf("%w: expected %s, got %s", domain.ErrHostKeyMismatch, existing, fingerprint)
		}
		return nil
	}
	return s.store.SaveHostKey(ctx, providerID, host, port, fingerprint)
}

func (s *Service) GetHostKey(ctx context.Context, providerID domain.ProviderID) (string, bool, error) {
	return s.store.HostKey(ctx, providerID)
}

func (s *Service) ResetHostKey(ctx context.Context, providerID domain.ProviderID) error {
	return s.store.ClearHostKey(ctx, providerID)
}

func (s *Service) consumeEvents(profileID, runID string, session provider.Session) {
	defer s.bg.Done()
	s.mu.RLock()
	active := s.sessions[runID]
	s.mu.RUnlock()
	if active != nil {
		defer close(active.done)
	}
	events := session.Events()
	linkTimeout := s.providerTimeout
	if linkTimeout <= 0 {
		linkTimeout = defaultProviderStartTimeout
	}
	linkTimer := time.NewTimer(linkTimeout)
	defer linkTimer.Stop()
	linkDeadline := linkTimer.C
	for {
		var event provider.Event
		var open bool
		select {
		case event, open = <-events:
			if !open {
				return
			}
		case <-linkDeadline:
			s.failStartingRun(
				runID,
				session,
				fmt.Sprintf(
					"provider did not generate a public link within %s; session stopped",
					linkTimeout.Round(time.Second),
				),
			)
			return
		}
		run, err := s.store.Run(s.ctx, runID)
		if err != nil {
			continue
		}
		if event.Message != "" {
			_, _ = s.addTunnelLog(s.ctx, domain.LogEntry{
				RunID: runID, ProviderID: run.ProviderID, Level: event.Level,
				Message: event.Message, CreatedAt: event.At,
			})
		}
		switch event.Type {
		case provider.EventURL:
			if linkDeadline != nil {
				if !linkTimer.Stop() {
					select {
					case <-linkTimer.C:
					default:
					}
				}
				linkDeadline = nil
			}
			previousURL := run.PublicURL
			previousState := run.State
			run.PublicURL = event.URL
			run.State = domain.RunOnline
			run.LastError = ""
			_ = s.store.UpdateRun(s.ctx, run)
			s.emitTunnelURL(run, previousURL)
			s.emitTunnelState(run, previousState)
			s.startHealthLoop(profileID, runID)
		case provider.EventError:
			if run.PublicURL == "" && run.State == domain.RunStarting {
				message := strings.TrimSpace(event.Error)
				if message == "" {
					message = "provider failed before generating a public link"
				}
				s.failStartingRun(runID, session, message)
				return
			}
			previousState := run.State
			run.LastError = event.Error
			if run.State == domain.RunOnline {
				run.State = domain.RunDegraded
			} else {
				run.State = domain.RunError
			}
			_ = s.store.UpdateRun(s.ctx, run)
			s.emitTunnelState(run, previousState)
		case provider.EventExited:
			s.mu.RLock()
			current := s.sessions[runID]
			stopping := current != nil && current.stopping
			cancel := s.healthCancels[runID]
			s.mu.RUnlock()
			if cancel != nil {
				cancel()
			}
			if stopping {
				continue
			}
			previousState := run.State
			alreadyEnded := run.EndedAt != nil
			run.State = domain.RunError
			if event.Error != "" {
				run.LastError = event.Error
			}
			now := time.Now().UTC()
			run.EndedAt = &now
			_ = s.store.UpdateRun(s.ctx, run)
			s.mu.Lock()
			delete(s.sessions, runID)
			delete(s.healthCancels, runID)
			delete(s.healthFailures, runID)
			s.mu.Unlock()
			s.emitTunnelState(run, previousState)
			if !alreadyEnded {
				s.emitTunnelRunEnded(run)
			}
		}
	}
}

func (s *Service) failStartingRun(runID string, session provider.Session, message string) {
	run, err := s.store.Run(s.ctx, runID)
	if err != nil || run.State != domain.RunStarting || run.PublicURL != "" {
		return
	}
	previousState := run.State
	now := time.Now().UTC()
	run.State = domain.RunError
	run.LastError = message
	run.EndedAt = &now
	if err := s.store.UpdateRun(s.ctx, run); err != nil {
		return
	}
	_, _ = s.addTunnelLog(s.ctx, domain.LogEntry{
		RunID: runID, ProviderID: run.ProviderID, Level: "ERROR", Message: message,
	})
	s.emitTunnelState(run, previousState)
	s.emitTunnelRunEnded(run)

	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = session.Stop(stopCtx)
	cancel()
	s.mu.Lock()
	delete(s.sessions, runID)
	delete(s.healthCancels, runID)
	delete(s.healthFailures, runID)
	s.mu.Unlock()
}

func (s *Service) CheckTunnelHealth(ctx context.Context, profileID string) (domain.HealthSnapshot, error) {
	profile, err := s.store.Tunnel(ctx, profileID)
	if err != nil {
		return domain.HealthSnapshot{}, err
	}
	runs := make([]domain.TunnelRun, 0, len(profile.ProviderRuns))
	for _, run := range profile.ProviderRuns {
		if isActive(&run) && run.PublicURL != "" {
			runs = append(runs, run)
		}
	}
	if len(runs) == 0 {
		return domain.HealthSnapshot{}, fmt.Errorf("%w: tunnel has no public URL", domain.ErrConflict)
	}
	type healthResult struct {
		runID    string
		snapshot domain.HealthSnapshot
		err      error
	}
	results := make([]healthResult, len(runs))
	var wait sync.WaitGroup
	for index, run := range runs {
		wait.Add(1)
		go func(index int, run domain.TunnelRun) {
			defer wait.Done()
			snapshot, err := s.runHealthCheck(ctx, profile, run)
			results[index] = healthResult{runID: run.ID, snapshot: snapshot, err: err}
		}(index, run)
	}
	wait.Wait()

	preferredID := ""
	if run := preferredRun(profile); run != nil {
		preferredID = run.ID
	}
	var first *domain.HealthSnapshot
	var errs []error
	for _, result := range results {
		if result.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", result.runID, result.err))
			continue
		}
		snapshot := result.snapshot
		if result.runID == preferredID {
			return snapshot, nil
		}
		if first == nil {
			first = &snapshot
		}
	}
	if first != nil {
		return *first, nil
	}
	return domain.HealthSnapshot{}, errors.Join(errs...)
}

func (s *Service) CheckTunnelRunHealth(ctx context.Context, profileID, runID string) (domain.HealthSnapshot, error) {
	profile, err := s.store.Tunnel(ctx, profileID)
	if err != nil {
		return domain.HealthSnapshot{}, err
	}
	run, err := s.store.Run(ctx, runID)
	if err != nil {
		return domain.HealthSnapshot{}, err
	}
	if run.ProfileID != profile.ID {
		return domain.HealthSnapshot{}, domain.ErrNotFound
	}
	if !containsProviderID(providerIDsForProfile(profile), run.ProviderID) {
		return domain.HealthSnapshot{}, domain.ErrNotFound
	}
	if run.PublicURL == "" {
		return domain.HealthSnapshot{}, fmt.Errorf("%w: run has no public URL", domain.ErrConflict)
	}
	if !isActive(&run) {
		return domain.HealthSnapshot{}, fmt.Errorf("%w: run is no longer active", domain.ErrConflict)
	}
	return s.runHealthCheck(ctx, profile, run)
}

func (s *Service) runHealthCheck(ctx context.Context, profile domain.TunnelProfile, run domain.TunnelRun) (domain.HealthSnapshot, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	snapshot := s.health.Check(
		checkCtx, profile.LocalURL, run.PublicURL, profile.HealthPath,
		profile.ExpectedStatusMin, profile.ExpectedStatusMax,
	)
	run.HealthScore = snapshot.Score
	run.HealthState = snapshot.State
	run.LatencyMS = snapshot.LatencyMS
	run.LocalReachable = snapshot.LocalReachable
	run.PublicReachable = snapshot.PublicReachable
	run.LastHealthAt = &snapshot.CheckedAt
	run.LastError = firstNonEmpty(snapshot.PublicError, snapshot.LocalError)
	previousState := run.State
	s.mu.Lock()
	active := s.sessions[run.ID]
	shouldPersist := active != nil && !active.stopping
	if shouldPersist {
		if snapshot.PublicReachable {
			s.healthFailures[run.ID] = 0
			if run.State == domain.RunDegraded {
				run.State = domain.RunOnline
			}
		} else {
			s.healthFailures[run.ID]++
			if s.healthFailures[run.ID] >= 3 && run.State == domain.RunOnline {
				run.State = domain.RunDegraded
			}
		}
	}
	s.mu.Unlock()
	if !shouldPersist {
		return snapshot, nil
	}
	updated, err := s.store.UpdateRunHealth(ctx, run)
	if err != nil {
		return snapshot, err
	}
	if !updated {
		return snapshot, nil
	}
	s.emitTunnelHealth(run, previousState, snapshot)
	return snapshot, nil
}

func (s *Service) startHealthLoop(profileID, runID string) {
	s.mu.Lock()
	if _, exists := s.healthCancels[runID]; exists {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	if s.closing {
		s.mu.Unlock()
		cancel()
		return
	}
	s.healthCancels[runID] = cancel
	s.bg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.bg.Done()
		defer cancel()
		s.checkHealthLoop(ctx, profileID, runID)
	}()
}

func (s *Service) checkHealthLoop(ctx context.Context, profileID, runID string) {
	timer := time.NewTimer(initialHealthCheckDelay)
	select {
	case <-ctx.Done():
		timer.Stop()
		return
	case <-timer.C:
	}
	for {
		profile, err := s.store.Tunnel(ctx, profileID)
		if err != nil {
			return
		}
		run, err := s.store.Run(ctx, runID)
		if err != nil || run.PublicURL == "" {
			return
		}
		_, _ = s.runHealthCheck(ctx, profile, run)
		timer = time.NewTimer(time.Duration(max(5, profile.HealthIntervalSeconds)) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (s *Service) deleteUnusedStaticSite(id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, used, err := s.store.StaticSiteUsage(ctx, id)
	if err != nil || used {
		return
	}
	if err := s.store.DeleteStaticSite(ctx, id); err != nil {
		return
	}
	_ = s.static.Remove(ctx, id)
}

func (s *Service) APIToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.apiToken
}

func (s *Service) RevealAPIToken() string {
	return s.APIToken()
}

func (s *Service) MCPToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mcpToken
}

func (s *Service) RevealMCPToken() string {
	return s.MCPToken()
}

func (s *Service) GetAPISettings(ctx context.Context) (domain.APISettings, error) {
	var enabled bool
	var listen string
	if err := s.store.Setting(ctx, "apiEnabled", &enabled); err != nil {
		return domain.APISettings{}, err
	}
	if err := s.store.Setting(ctx, "apiListen", &listen); err != nil {
		return domain.APISettings{}, err
	}
	s.mu.RLock()
	settings := domain.APISettings{
		Enabled: enabled, Listen: listen, TokenMasked: token.Mask(s.apiToken),
		State: s.apiState, LastError: s.apiError, LastRotated: s.apiRotatedAt,
	}
	s.mu.RUnlock()
	return settings, nil
}

func (s *Service) UpdateAPISettings(ctx context.Context, enabled bool, listen string) (domain.APISettings, error) {
	listen = strings.TrimSpace(listen)
	if enabled {
		if listen == "" {
			return domain.APISettings{}, fmt.Errorf("%w: API listen address is required", domain.ErrInvalidInput)
		}
		if err := validateLoopbackListen(listen); err != nil {
			return domain.APISettings{}, fmt.Errorf("%w: invalid API listen address", domain.ErrInvalidInput)
		}
	} else if listen != "" {
		if err := validateLoopbackListen(listen); err != nil {
			return domain.APISettings{}, fmt.Errorf("%w: invalid API listen address", domain.ErrInvalidInput)
		}
	}
	if err := s.store.SetSetting(ctx, "apiEnabled", enabled); err != nil {
		return domain.APISettings{}, err
	}
	if err := s.store.SetSetting(ctx, "apiListen", listen); err != nil {
		return domain.APISettings{}, err
	}
	s.mu.Lock()
	s.apiState = "RESTART_REQUIRED"
	s.apiError = ""
	s.mu.Unlock()
	return s.GetAPISettings(ctx)
}

func (s *Service) GetMCPSettings(ctx context.Context) (domain.MCPSettings, error) {
	var enabled bool
	var permission domain.MCPPermission
	var riskAcknowledgedAt *time.Time
	if err := s.store.Setting(ctx, "mcpEnabled", &enabled); err != nil {
		return domain.MCPSettings{}, err
	}
	if err := s.store.Setting(ctx, "mcpPermission", &permission); err != nil {
		return domain.MCPSettings{}, err
	}
	if err := s.store.Setting(ctx, "mcpRiskAcknowledgedAt", &riskAcknowledgedAt); err != nil {
		return domain.MCPSettings{}, err
	}
	s.mu.RLock()
	settings := domain.MCPSettings{
		Enabled: enabled, Permission: permission, TokenMasked: token.Mask(s.mcpToken),
		State: s.mcpState, LastError: s.mcpError, LastRotated: s.mcpRotatedAt,
		RiskAcknowledgedAt: riskAcknowledgedAt,
	}
	s.mu.RUnlock()
	return settings, nil
}

func (s *Service) UpdateMCPSettings(
	ctx context.Context,
	enabled bool,
	permission domain.MCPPermission,
	acknowledgeRisk bool,
) (domain.MCPSettings, error) {
	if !permission.Valid() {
		return domain.MCPSettings{}, fmt.Errorf("%w: invalid MCP permission", domain.ErrInvalidInput)
	}
	current, err := s.GetMCPSettings(ctx)
	if err != nil {
		return domain.MCPSettings{}, err
	}
	var riskAcknowledgedAt *time.Time
	if permission == domain.MCPPermissionFull {
		if current.Permission != domain.MCPPermissionFull && !acknowledgeRisk {
			return domain.MCPSettings{}, fmt.Errorf(
				"%w: full MCP access requires explicit risk acknowledgement",
				domain.ErrInvalidInput,
			)
		}
		if current.Permission == domain.MCPPermissionFull {
			riskAcknowledgedAt = current.RiskAcknowledgedAt
		}
		if acknowledgeRisk {
			now := time.Now().UTC()
			riskAcknowledgedAt = &now
		}
		if riskAcknowledgedAt == nil {
			return domain.MCPSettings{}, fmt.Errorf(
				"%w: full MCP access requires a recorded risk acknowledgement",
				domain.ErrInvalidInput,
			)
		}
	}
	if err := s.store.SetSetting(ctx, "mcpEnabled", enabled); err != nil {
		return domain.MCPSettings{}, err
	}
	if err := s.store.SetSetting(ctx, "mcpPermission", permission); err != nil {
		return domain.MCPSettings{}, err
	}
	if err := s.store.SetSetting(ctx, "mcpRiskAcknowledgedAt", riskAcknowledgedAt); err != nil {
		return domain.MCPSettings{}, err
	}
	s.mu.Lock()
	s.mcpState = "RESTART_REQUIRED"
	s.mcpError = ""
	s.mu.Unlock()
	return s.GetMCPSettings(ctx)
}

func (s *Service) GetLocalInterfaceSettings(
	ctx context.Context,
) (domain.LocalInterfaceSettings, error) {
	apiSettings, err := s.GetAPISettings(ctx)
	if err != nil {
		return domain.LocalInterfaceSettings{}, err
	}
	mcpSettings, err := s.GetMCPSettings(ctx)
	if err != nil {
		return domain.LocalInterfaceSettings{}, err
	}
	return domain.LocalInterfaceSettings{API: apiSettings, MCP: mcpSettings}, nil
}

func (s *Service) UpdateLocalInterfaceSettings(
	ctx context.Context,
	listen string,
) (domain.LocalInterfaceSettings, error) {
	listen = strings.TrimSpace(listen)
	enabled := listen != ""
	if enabled {
		if err := validateLoopbackListen(listen); err != nil {
			return domain.LocalInterfaceSettings{}, fmt.Errorf(
				"%w: invalid local interface listen address",
				domain.ErrInvalidInput,
			)
		}
	}

	currentMCP, err := s.GetMCPSettings(ctx)
	if err != nil {
		return domain.LocalInterfaceSettings{}, err
	}
	if enabled &&
		currentMCP.Permission == domain.MCPPermissionFull &&
		currentMCP.RiskAcknowledgedAt == nil {
		return domain.LocalInterfaceSettings{}, fmt.Errorf(
			"%w: full MCP access requires a recorded risk acknowledgement",
			domain.ErrInvalidInput,
		)
	}
	if err := s.store.SetSettings(ctx, map[string]any{
		"apiEnabled": enabled,
		"apiListen":  listen,
		"mcpEnabled": enabled,
	}); err != nil {
		return domain.LocalInterfaceSettings{}, err
	}
	s.mu.Lock()
	s.apiState = "RESTART_REQUIRED"
	s.apiError = ""
	s.mcpState = "RESTART_REQUIRED"
	s.mcpError = ""
	s.mu.Unlock()
	return s.GetLocalInterfaceSettings(ctx)
}

func (s *Service) SetAPIState(state, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apiState = state
	s.apiError = lastError
}

func (s *Service) SetMCPState(state, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mcpState = state
	s.mcpError = lastError
}

func (s *Service) BackupData(ctx context.Context) (domain.BackupInfo, error) {
	return s.createBackup(ctx, "apace")
}

func (s *Service) RestoreData(ctx context.Context, data []byte) (domain.RestoreInfo, error) {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()

	if len(data) == 0 {
		return domain.RestoreInfo{}, fmt.Errorf("%w: backup file is empty", domain.ErrInvalidInput)
	}
	if len(data) > 40<<20 {
		return domain.RestoreInfo{}, fmt.Errorf("%w: backup file exceeds 40 MiB", domain.ErrInvalidInput)
	}
	s.mu.RLock()
	closing := s.closing
	s.mu.RUnlock()
	if closing {
		return domain.RestoreInfo{}, fmt.Errorf("%w: application is shutting down", domain.ErrConflict)
	}

	tempFile, err := os.CreateTemp(s.paths.DataDir, ".apace-restore-*.db")
	if err != nil {
		return domain.RestoreInfo{}, fmt.Errorf("creating restore workspace: %w", err)
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	if err := tempFile.Chmod(0o600); err != nil {
		_ = tempFile.Close()
		return domain.RestoreInfo{}, fmt.Errorf("securing restore workspace: %w", err)
	}
	if _, err := io.Copy(tempFile, bytes.NewReader(data)); err != nil {
		_ = tempFile.Close()
		return domain.RestoreInfo{}, fmt.Errorf("writing restore workspace: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return domain.RestoreInfo{}, fmt.Errorf("flushing restore workspace: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return domain.RestoreInfo{}, fmt.Errorf("closing restore workspace: %w", err)
	}

	schemaVersion, err := s.store.ValidateRestoreFile(ctx, tempPath)
	if err != nil {
		return domain.RestoreInfo{}, err
	}
	if err := s.stopAllTunnels(ctx); err != nil {
		return domain.RestoreInfo{}, fmt.Errorf("stopping active tunnels before restore: %w", err)
	}
	safetyBackup, err := s.createBackup(ctx, "apace-pre-restore")
	if err != nil {
		return domain.RestoreInfo{}, fmt.Errorf("creating pre-restore backup: %w", err)
	}

	s.webhooks.Close()
	restoreErr := s.store.RestoreFrom(ctx, tempPath)
	warnings := []string{}
	if restoreErr == nil {
		if err := s.store.MarkInterruptedRuns(ctx); err != nil {
			warnings = append(warnings, "could not mark historical runs as interrupted: "+err.Error())
		}
		if err := s.store.UpdateStaticTunnelURLs(ctx, func(siteID string) (string, error) {
			siteURL := s.static.SiteURL(siteID)
			if siteURL == "" {
				return "", fmt.Errorf("%w: static site files are unavailable", domain.ErrNotFound)
			}
			return siteURL, nil
		}); err != nil {
			warnings = append(warnings, "could not refresh static site addresses: "+err.Error())
		}
		s.mu.Lock()
		s.apiState = "RESTART_REQUIRED"
		s.apiError = ""
		s.mcpState = "RESTART_REQUIRED"
		s.mcpError = ""
		s.mu.Unlock()
	}
	if s.ctx.Err() == nil {
		s.webhooks.Start(s.ctx)
	}
	if restoreErr != nil {
		return domain.RestoreInfo{}, fmt.Errorf("restoring database: %w", restoreErr)
	}
	return domain.RestoreInfo{
		RestoredAt:    time.Now().UTC(),
		SourceSize:    int64(len(data)),
		SchemaVersion: schemaVersion,
		SafetyBackup:  safetyBackup,
		Warnings:      warnings,
	}, nil
}

func (s *Service) createBackup(ctx context.Context, prefix string) (domain.BackupInfo, error) {
	backupDir := filepath.Join(s.paths.DataDir, "backups")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return domain.BackupInfo{}, fmt.Errorf("creating backup directory: %w", err)
	}
	if err := os.Chmod(backupDir, 0o700); err != nil {
		return domain.BackupInfo{}, fmt.Errorf("securing backup directory: %w", err)
	}
	now := time.Now().UTC()
	backupPath := filepath.Join(backupDir, prefix+"-"+now.Format("20060102-150405.000000000")+".db")
	if err := s.store.BackupTo(ctx, backupPath); err != nil {
		return domain.BackupInfo{}, err
	}
	if err := os.Chmod(backupPath, 0o600); err != nil {
		_ = os.Remove(backupPath)
		return domain.BackupInfo{}, fmt.Errorf("securing database backup: %w", err)
	}
	info, err := os.Stat(backupPath)
	if err != nil {
		_ = os.Remove(backupPath)
		return domain.BackupInfo{}, fmt.Errorf("reading database backup: %w", err)
	}
	return domain.BackupInfo{Path: backupPath, CreatedAt: now, Size: info.Size()}, nil
}

func (s *Service) stopAllTunnels(ctx context.Context) error {
	tunnels, err := s.store.Tunnels(ctx)
	if err != nil {
		return err
	}
	for _, tunnel := range tunnels {
		if hasActiveRun(tunnel) {
			if err := s.StopTunnel(ctx, tunnel.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) RotateAPIToken(ctx context.Context) (domain.APISettings, error) {
	s.mu.RLock()
	source := s.apiTokenSource
	s.mu.RUnlock()
	if source == "environment" {
		return domain.APISettings{}, fmt.Errorf("%w: API token is managed by APACE_API_TOKEN", domain.ErrConflict)
	}
	value, err := token.Rotate(s.paths.TokenPath)
	if err != nil {
		return domain.APISettings{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	s.apiToken = value
	s.apiTokenSource = "file"
	s.apiRotatedAt = &now
	s.mu.Unlock()
	return s.GetAPISettings(ctx)
}

func (s *Service) RotateMCPToken(ctx context.Context) (domain.MCPSettings, error) {
	s.mu.RLock()
	source := s.mcpTokenSource
	s.mu.RUnlock()
	if source == "environment" {
		return domain.MCPSettings{}, fmt.Errorf("%w: MCP token is managed by APACE_MCP_TOKEN", domain.ErrConflict)
	}
	tokenPath := s.paths.MCPTokenPath
	if tokenPath == "" {
		tokenPath = filepath.Join(s.paths.DataDir, "mcp-token")
	}
	value, err := token.Rotate(tokenPath)
	if err != nil {
		return domain.MCPSettings{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	s.mcpToken = value
	s.mcpTokenSource = "file"
	s.mcpRotatedAt = &now
	s.mu.Unlock()
	return s.GetMCPSettings(ctx)
}

func validateLoopbackListen(value string) error {
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return err
	}
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("host must be loopback")
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	return nil
}

func (s *Service) LastLocalURL(ctx context.Context) string {
	var value string
	if err := s.store.Setting(ctx, "lastLocalUrl", &value); err == nil {
		return value
	}
	return "http://127.0.0.1:8080"
}

func (s *Service) ClaimIdempotency(ctx context.Context, key, requestHash string) (IdempotencyRecord, bool, error) {
	return s.store.ClaimIdempotency(ctx, key, requestHash)
}

func (s *Service) CompleteIdempotency(ctx context.Context, key string, status int, contentType string, body []byte) error {
	return s.store.CompleteIdempotency(ctx, key, status, contentType, body)
}

func (s *Service) ReleaseIdempotency(ctx context.Context, key string) error {
	return s.store.ReleaseIdempotency(ctx, key)
}

func (s *Service) autoStartTunnels() {
	if s.ctx.Err() != nil {
		return
	}
	tunnels, err := s.store.Tunnels(s.ctx)
	if err != nil {
		return
	}
	for _, tunnel := range tunnels {
		if !tunnel.Enabled || !tunnel.AutoStart || hasActiveRun(tunnel) {
			continue
		}
		if _, err := s.StartTunnel(s.ctx, tunnel.ID, domain.StartTunnelInput{}); err != nil {
			_, _ = s.addTunnelLog(s.ctx, domain.LogEntry{
				ProviderID: tunnel.ProviderID,
				Level:      "ERROR",
				Message:    "Auto-start failed: " + err.Error(),
			})
		}
	}
}
