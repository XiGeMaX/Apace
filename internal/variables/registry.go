package variables

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type ValueType string

const (
	ValueTypeString   ValueType = "string"
	ValueTypeNumber   ValueType = "number"
	ValueTypeBoolean  ValueType = "boolean"
	ValueTypeDuration ValueType = "duration"
	ValueTypeBytes    ValueType = "bytes"
	ValueTypeJSON     ValueType = "json"
)

type CachePolicy string

const (
	CacheNone     CachePolicy = "none"
	CacheTTL      CachePolicy = "ttl"
	CacheSnapshot CachePolicy = "snapshot"
)

type Sensitivity string

const (
	SensitivityPublic   Sensitivity = "public"
	SensitivityInternal Sensitivity = "internal"
	SensitivitySecret   Sensitivity = "secret"
)

type Provider struct {
	Key          string
	Type         ValueType
	Unit         string
	Description  string
	Category     string
	Namespace    string
	CachePolicy  CachePolicy
	CacheTTL     time.Duration
	Timeout      time.Duration
	Sensitivity  Sensitivity
	Dependencies []string
	Resolve      func(context.Context) (any, error)
}

type ResolvedValue struct {
	Value       any
	Type        ValueType
	Unit        string
	Source      string
	ResolvedAt  time.Time
	CacheState  string
	Sensitive   bool
	Sensitivity Sensitivity
}

type cacheEntry struct {
	value     any
	expiresAt time.Time
}

type resolveFlight struct {
	done   chan struct{}
	result ResolvedValue
	err    error
}

type Registry struct {
	mu          sync.Mutex
	providers   map[string]Provider
	cache       map[string]cacheEntry
	flights     map[string]*resolveFlight
	providerSem chan struct{}
	now         func() time.Time
}

func NewRegistry() *Registry {
	return &Registry{
		providers:   make(map[string]Provider),
		cache:       make(map[string]cacheEntry),
		flights:     make(map[string]*resolveFlight),
		providerSem: make(chan struct{}, 16),
		now:         func() time.Time { return time.Now().UTC() },
	}
}

func (r *Registry) Register(provider Provider) error {
	provider.Key = strings.TrimSpace(provider.Key)
	if err := validateTokenKey(provider.Key); err != nil {
		return err
	}
	if provider.Type == "" {
		provider.Type = ValueTypeString
	}
	if provider.CachePolicy == "" {
		provider.CachePolicy = CacheNone
	}
	if provider.Sensitivity == "" {
		provider.Sensitivity = SensitivityInternal
	}
	if provider.Category == "" {
		provider.Category = "Other"
	}
	if provider.Namespace == "" {
		provider.Namespace = namespaceFor(provider.Key)
	}
	if provider.Resolve == nil {
		return newError(ErrorCodeInvalidProvider, provider.Key, "provider resolver is missing")
	}
	switch provider.CachePolicy {
	case CacheNone, CacheTTL, CacheSnapshot:
	default:
		return newError(ErrorCodeInvalidProvider, provider.Key, "unknown cache policy")
	}
	if provider.CachePolicy == CacheTTL && provider.CacheTTL <= 0 {
		provider.CacheTTL = 5 * time.Second
	}
	if provider.Timeout <= 0 {
		provider.Timeout = 5 * time.Second
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[provider.Key]; exists {
		return newError(ErrorCodeInvalidProvider, provider.Key, "provider is already registered")
	}
	r.providers[provider.Key] = provider
	return nil
}

func (r *Registry) Catalog() []domain.VariableCatalogEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries := make([]domain.VariableCatalogEntry, 0, len(r.providers))
	for _, provider := range r.providers {
		if provider.Sensitivity == SensitivitySecret {
			continue
		}
		entries = append(entries, domain.VariableCatalogEntry{
			Key:         provider.Key,
			Token:       "{" + provider.Key + "}",
			Type:        string(provider.Type),
			Unit:        provider.Unit,
			Description: provider.Description,
			Category:    provider.Category,
			Namespace:   provider.Namespace,
			CachePolicy: string(provider.CachePolicy),
			Sensitivity: string(provider.Sensitivity),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Key < entries[j].Key
	})
	return entries
}

func (r *Registry) Resolve(ctx context.Context, key string) (ResolvedValue, error) {
	return r.resolve(ctx, key, nil)
}

func (r *Registry) resolve(
	ctx context.Context,
	key string,
	stack []string,
) (ResolvedValue, error) {
	for _, ancestor := range stack {
		if ancestor == key {
			cycle := append(append([]string(nil), stack...), key)
			return ResolvedValue{}, newError(
				ErrorCodeCycle,
				key,
				"variable cycle detected: "+strings.Join(cycle, " -> "),
			)
		}
	}
	if len(stack) >= 16 {
		return ResolvedValue{}, newError(
			ErrorCodeResolutionLimit,
			key,
			"variable dependency depth exceeds 16",
		)
	}

	r.mu.Lock()
	provider, ok := r.providers[key]
	if !ok {
		r.mu.Unlock()
		return ResolvedValue{}, newError(ErrorCodeUnknown, key, "variable is not registered")
	}
	now := r.now()
	if provider.CachePolicy == CacheTTL {
		if cached, found := r.cache[key]; found && now.Before(cached.expiresAt) {
			r.mu.Unlock()
			return resolved(provider, cached.value, now, "hit"), nil
		}
	}
	if flight, found := r.flights[key]; found {
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return ResolvedValue{}, newError(ErrorCodeUnavailable, key, ctx.Err().Error())
		case <-flight.done:
			return flight.result, flight.err
		}
	}
	flight := &resolveFlight{done: make(chan struct{})}
	r.flights[key] = flight
	r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return ResolvedValue{}, r.finishFlight(key, flight, ResolvedValue{}, newError(
			ErrorCodeUnavailable,
			key,
			err.Error(),
		))
	}
	nextStack := append(append([]string(nil), stack...), key)
	for _, dependency := range provider.Dependencies {
		if _, err := r.resolve(ctx, dependency, nextStack); err != nil {
			return ResolvedValue{}, r.finishFlight(key, flight, ResolvedValue{}, err)
		}
	}
	result, err := r.callProvider(ctx, provider)
	if err != nil {
		return ResolvedValue{}, r.finishFlight(key, flight, ResolvedValue{}, err)
	}
	if err := validateValue(provider.Type, result.Value); err != nil {
		return ResolvedValue{}, r.finishFlight(key, flight, ResolvedValue{}, newError(
			ErrorCodeInvalidValue,
			key,
			err.Error(),
		))
	}
	cacheState := "bypass"
	if provider.CachePolicy == CacheTTL {
		cacheState = "miss"
		r.mu.Lock()
		r.cache[key] = cacheEntry{value: result.Value, expiresAt: now.Add(provider.CacheTTL)}
		r.mu.Unlock()
	} else if provider.CachePolicy == CacheSnapshot {
		cacheState = "snapshot"
	}
	result = resolved(provider, result.Value, now, cacheState)
	return result, r.finishFlight(key, flight, result, nil)
}

func (r *Registry) callProvider(ctx context.Context, provider Provider) (ResolvedValue, error) {
	select {
	case r.providerSem <- struct{}{}:
		defer func() { <-r.providerSem }()
	case <-ctx.Done():
		return ResolvedValue{}, newError(ErrorCodeUnavailable, provider.Key, ctx.Err().Error())
	}

	providerCtx, cancel := context.WithTimeout(ctx, provider.Timeout)
	defer cancel()
	value, err := provider.Resolve(providerCtx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) ||
			errors.Is(providerCtx.Err(), context.DeadlineExceeded) {
			return ResolvedValue{}, newError(
				ErrorCodeProviderTimeout,
				provider.Key,
				fmt.Sprintf("provider exceeded %s", provider.Timeout),
			)
		}
		return ResolvedValue{}, newError(ErrorCodeUnavailable, provider.Key, err.Error())
	}
	return resolved(provider, value, r.now(), "bypass"), nil
}

func (r *Registry) finishFlight(
	key string,
	flight *resolveFlight,
	result ResolvedValue,
	err error,
) error {
	r.mu.Lock()
	flight.result = result
	flight.err = err
	delete(r.flights, key)
	close(flight.done)
	r.mu.Unlock()
	return err
}

func resolved(provider Provider, value any, at time.Time, cacheState string) ResolvedValue {
	return ResolvedValue{
		Value:       value,
		Type:        provider.Type,
		Unit:        provider.Unit,
		Source:      provider.Key,
		ResolvedAt:  at,
		CacheState:  cacheState,
		Sensitive:   provider.Sensitivity == SensitivitySecret,
		Sensitivity: provider.Sensitivity,
	}
}

func validateValue(valueType ValueType, value any) error {
	if value == nil {
		return nil
	}
	switch valueType {
	case ValueTypeString, ValueTypeDuration, ValueTypeJSON:
		if _, ok := value.(string); !ok {
			return fmt.Errorf("variable value does not match %s", valueType)
		}
	case ValueTypeNumber:
		switch value.(type) {
		case int, int32, int64, uint, uint32, uint64, float32, float64:
		default:
			return fmt.Errorf("variable value does not match %s", valueType)
		}
	case ValueTypeBoolean:
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("variable value does not match %s", valueType)
		}
	case ValueTypeBytes:
		switch value.(type) {
		case int, int64, uint64:
		default:
			return fmt.Errorf("variable value does not match %s", valueType)
		}
	default:
		return fmt.Errorf("unknown variable type %q", valueType)
	}
	return nil
}

func namespaceFor(key string) string {
	if index := strings.IndexByte(key, '.'); index > 0 {
		return key[:index]
	}
	return key
}
