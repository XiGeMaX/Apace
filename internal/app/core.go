package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
)

func (s *Service) StartCoreInstall(ctx context.Context, providerID domain.ProviderID) (domain.AsyncOperation, error) {
	if providerID != domain.ProviderCloudflare {
		return domain.AsyncOperation{}, fmt.Errorf("%w: built-in provider updates ship with Apace", domain.ErrInvalidInput)
	}
	config, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	op := domain.AsyncOperation{
		ID: id.String(), Type: "PROVIDER_CORE_INSTALL", TargetResourceID: string(providerID),
		State: "QUEUED", Progress: 0, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateOperation(ctx, op); err != nil {
		return domain.AsyncOperation{}, err
	}
	go s.installCloudflareCore(config, op)
	return op, nil
}

func (s *Service) installCloudflareCore(config domain.Provider, op domain.AsyncOperation) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Minute)
	defer cancel()
	op.State = "RUNNING"
	op.Progress = 10
	_ = s.store.UpdateOperation(ctx, op)
	s.emit("provider:core-progress", op)
	status, err := s.core.Install(ctx, config)
	if err != nil {
		op.State = "FAILED"
		op.Error = err.Error()
		op.Progress = 100
		_ = s.store.UpdateOperation(ctx, op)
		s.emit("provider:core-progress", op)
		return
	}
	config.CoreMode = domain.CoreModeManaged
	config.CorePath = status.Path
	config.CoreVersion = status.Version
	config.CoreSHA256 = status.SHA256
	config.Status = domain.HealthHealthy
	config.LastError = ""
	config.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateProvider(ctx, config); err != nil {
		op.State = "FAILED"
		op.Error = err.Error()
		op.Progress = 100
		_ = s.store.UpdateOperation(ctx, op)
		s.emit("provider:core-progress", op)
		return
	}
	encoded, _ := json.Marshal(status)
	op.State = "SUCCEEDED"
	op.Progress = 100
	op.Result = encoded
	_ = s.store.UpdateOperation(ctx, op)
	s.emit("provider:core-progress", op)
	s.emit("provider:core-state", status)
}

func (s *Service) StartCoreRollback(ctx context.Context, providerID domain.ProviderID) (domain.AsyncOperation, error) {
	if providerID != domain.ProviderCloudflare {
		return domain.AsyncOperation{}, fmt.Errorf("%w: built-in provider updates ship with Apace", domain.ErrInvalidInput)
	}
	config, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	op := domain.AsyncOperation{
		ID: id.String(), Type: "PROVIDER_CORE_ROLLBACK", TargetResourceID: string(providerID),
		State: "QUEUED", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateOperation(ctx, op); err != nil {
		return domain.AsyncOperation{}, err
	}
	go func() {
		op.State = "RUNNING"
		op.Progress = 30
		_ = s.store.UpdateOperation(s.ctx, op)
		s.emit("provider:core-progress", op)
		status, err := s.core.Rollback(s.ctx, config)
		if err != nil {
			op.State = "FAILED"
			op.Error = err.Error()
			op.Progress = 100
			_ = s.store.UpdateOperation(s.ctx, op)
			s.emit("provider:core-progress", op)
			return
		}
		config.CorePath = status.Path
		config.CoreVersion = status.Version
		config.CoreSHA256 = status.SHA256
		config.Status = domain.HealthHealthy
		config.UpdatedAt = time.Now().UTC()
		_ = s.store.UpdateProvider(s.ctx, config)
		encoded, _ := json.Marshal(status)
		op.State = "SUCCEEDED"
		op.Progress = 100
		op.Result = encoded
		_ = s.store.UpdateOperation(s.ctx, op)
		s.emit("provider:core-progress", op)
	}()
	return op, nil
}

func (s *Service) Operation(ctx context.Context, id string) (domain.AsyncOperation, error) {
	return s.store.Operation(ctx, id)
}

func (s *Service) OptimizeProviderCoreDownloadSource(
	ctx context.Context,
	providerID domain.ProviderID,
) (domain.CoreDownloadSourceOptimization, error) {
	if providerID != domain.ProviderCloudflare {
		return domain.CoreDownloadSourceOptimization{}, fmt.Errorf(
			"%w: built-in providers do not use a downloadable core",
			domain.ErrInvalidInput,
		)
	}
	config, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return domain.CoreDownloadSourceOptimization{}, err
	}
	results, err := s.core.TestDownloadSources(ctx)
	if err != nil {
		return domain.CoreDownloadSourceOptimization{}, err
	}
	optimization := domain.CoreDownloadSourceOptimization{
		ProviderID: providerID,
		Selected:   config.CoreDownloadSource,
		TestedAt:   time.Now().UTC(),
		Sources:    results,
	}
	var bestLatency int64
	for _, result := range results {
		if !result.Available {
			continue
		}
		if optimization.Recommended == "" || result.LatencyMs < bestLatency {
			optimization.Recommended = result.ID
			bestLatency = result.LatencyMs
		}
	}
	if optimization.Recommended == "" {
		return optimization, nil
	}
	latest, err := s.store.Provider(ctx, providerID)
	if err != nil {
		return domain.CoreDownloadSourceOptimization{}, err
	}
	latest.CoreDownloadSource = optimization.Recommended
	latest.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateProvider(ctx, latest); err != nil {
		return domain.CoreDownloadSourceOptimization{}, err
	}
	optimization.Selected = optimization.Recommended
	s.emit("provider:changed", latest)
	return optimization, nil
}
