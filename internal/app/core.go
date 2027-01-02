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
	op, err := s.newCoreOperation(ctx, providerID, "PROVIDER_CORE_INSTALL")
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	go func() {
		defer s.bg.Done()
		s.installCloudflareCore(op)
	}()
	return op, nil
}

func (s *Service) installCloudflareCore(op domain.AsyncOperation) {
	s.providerMu.Lock()
	defer s.providerMu.Unlock()

	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Minute)
	defer cancel()
	op.State = "RUNNING"
	op.Progress = 10
	_ = s.store.UpdateOperation(ctx, op)
	s.emit("provider:core-progress", op)

	config, err := s.store.Provider(ctx, domain.ProviderCloudflare)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	status, err := s.core.Install(ctx, config)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	config, err = s.store.Provider(ctx, domain.ProviderCloudflare)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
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
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	encoded, _ := json.Marshal(status)
	s.finishCoreOperation(op, "SUCCEEDED", 100, encoded, nil)
	s.emit("provider:core-state", status)
}

func (s *Service) StartCoreRollback(ctx context.Context, providerID domain.ProviderID) (domain.AsyncOperation, error) {
	op, err := s.newCoreOperation(ctx, providerID, "PROVIDER_CORE_ROLLBACK")
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	go func() {
		defer s.bg.Done()
		s.rollbackCloudflareCore(op)
	}()
	return op, nil
}

func (s *Service) newCoreOperation(
	ctx context.Context,
	providerID domain.ProviderID,
	operationType string,
) (domain.AsyncOperation, error) {
	if providerID != domain.ProviderCloudflare {
		return domain.AsyncOperation{}, fmt.Errorf("%w: built-in provider updates ship with Apace", domain.ErrInvalidInput)
	}
	if _, err := s.store.Provider(ctx, providerID); err != nil {
		return domain.AsyncOperation{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.AsyncOperation{}, err
	}
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return domain.AsyncOperation{}, fmt.Errorf("%w: application is shutting down", domain.ErrConflict)
	}
	s.bg.Add(1)
	s.mu.Unlock()
	op := domain.AsyncOperation{
		ID: id.String(), Type: operationType, TargetResourceID: string(providerID),
		State: "QUEUED", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateOperation(ctx, op); err != nil {
		s.bg.Done()
		return domain.AsyncOperation{}, err
	}
	return op, nil
}

func (s *Service) rollbackCloudflareCore(op domain.AsyncOperation) {
	s.providerMu.Lock()
	defer s.providerMu.Unlock()

	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	op.State = "RUNNING"
	op.Progress = 30
	_ = s.store.UpdateOperation(ctx, op)
	s.emit("provider:core-progress", op)

	config, err := s.store.Provider(ctx, domain.ProviderCloudflare)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	status, err := s.core.Rollback(ctx, config)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	config, err = s.store.Provider(ctx, domain.ProviderCloudflare)
	if err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	config.CorePath = status.Path
	config.CoreVersion = status.Version
	config.CoreSHA256 = status.SHA256
	config.Status = domain.HealthHealthy
	config.LastError = ""
	config.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateProvider(ctx, config); err != nil {
		s.finishCoreOperation(op, "FAILED", 100, nil, err)
		return
	}
	encoded, _ := json.Marshal(status)
	s.finishCoreOperation(op, "SUCCEEDED", 100, encoded, nil)
	s.emit("provider:core-state", status)
}

func (s *Service) finishCoreOperation(
	op domain.AsyncOperation,
	state string,
	progress int,
	result json.RawMessage,
	operationErr error,
) {
	op.State = state
	op.Progress = progress
	op.Result = result
	op.Error = ""
	if operationErr != nil {
		op.Error = operationErr.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.store.UpdateOperation(ctx, op)
	s.emit("provider:core-progress", op)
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
	s.providerMu.Lock()
	defer s.providerMu.Unlock()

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
