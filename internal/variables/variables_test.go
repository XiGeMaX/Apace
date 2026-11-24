package variables

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseSupportsEscapesAdjacentAndIndexedTokens(t *testing.T) {
	t.Parallel()
	segments, err := Parse(`{{prefix}}{tunnel.url}{health.score}{cron.daily.result[1]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) != 4 {
		t.Fatalf("segment count = %d, want 4", len(segments))
	}
	if segments[0].Kind != SegmentLiteral || segments[0].Text != "{prefix}" {
		t.Fatalf("first segment = %+v, want escaped literal", segments[0])
	}
	for index, key := range []string{"tunnel.url", "health.score", "cron.daily.result[1]"} {
		segment := segments[index+1]
		if segment.Kind != SegmentToken || segment.Key != key {
			t.Fatalf("segment %d = %+v, want token %q", index+1, segment, key)
		}
	}
}

func TestParseRejectsMalformedAndOversizedTemplates(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		"{tunnel.url",
		"{}",
		"prefix } suffix",
		"{bad key}",
		strings.Repeat("x", MaxTemplateBytes+1),
	} {
		if _, err := Parse(source); err == nil {
			t.Fatalf("Parse(%q) succeeded, want an error", source)
		}
	}
}

func TestRenderURLAndJSONDestinations(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	if err := registry.Register(Provider{
		Key:          "tunnel.url",
		Type:         ValueTypeString,
		Sensitivity:  SensitivityPublic,
		CachePolicy:  CacheNone,
		Description:  "public tunnel URL",
		Dependencies: nil,
		Resolve: func(context.Context) (any, error) {
			return "https://quiet-forest.trycloudflare.com/a?b=1", nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(Provider{
		Key:         "health.score",
		Type:        ValueTypeNumber,
		Sensitivity: SensitivityPublic,
		Resolve: func(context.Context) (any, error) {
			return 96, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	urlResult, err := Render(
		context.Background(),
		registry,
		"https://collector.example/hooks?target={tunnel.url}",
		RenderOptions{Destination: DestinationURL},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(urlResult.Output, "target=https://quiet-forest.trycloudflare.com/a?b=1") {
		t.Fatalf("rendered URL = %q, full URL variable was unexpectedly escaped", urlResult.Output)
	}

	jsonResult, err := Render(
		context.Background(),
		registry,
		`{{"url":"{tunnel.url}","score":{health.score}}}`,
		RenderOptions{Destination: DestinationJSON},
	)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(jsonResult.Output), &decoded); err != nil {
		t.Fatalf("rendered JSON is invalid: %v (%s)", err, jsonResult.Output)
	}
	if decoded["score"] != float64(96) {
		t.Fatalf("decoded score = %#v, want 96", decoded["score"])
	}
}

func TestRenderHeaderRejectsCRLF(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	if err := registry.Register(Provider{
		Key:         "tunnel.name",
		Type:        ValueTypeString,
		Sensitivity: SensitivityPublic,
		Resolve: func(context.Context) (any, error) {
			return "safe\r\nInjected: true", nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := Render(
		context.Background(),
		registry,
		"prefix-{tunnel.name}",
		RenderOptions{Destination: DestinationHeader},
	)
	var variableErr *Error
	if !errors.As(err, &variableErr) || variableErr.Code != ErrorCodeDestination {
		t.Fatalf("error = %v, want INVALID_DESTINATION", err)
	}
}

func TestCatalogHidesSecretProviders(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	for _, provider := range []Provider{
		{
			Key: "service.status", Type: ValueTypeString, Sensitivity: SensitivityPublic,
			Resolve: func(context.Context) (any, error) { return "online", nil },
		},
		{
			Key: "secret.webhook", Type: ValueTypeString, Sensitivity: SensitivitySecret,
			Resolve: func(context.Context) (any, error) { return "whsec_private", nil },
		},
	} {
		if err := registry.Register(provider); err != nil {
			t.Fatal(err)
		}
	}
	catalog := registry.Catalog()
	if len(catalog) != 1 || catalog[0].Key != "service.status" {
		t.Fatalf("catalog = %+v, want only public provider", catalog)
	}
}

func TestRegistrySingleFlightTTLAndTimeout(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	var calls atomic.Int32
	release := make(chan struct{})
	if err := registry.Register(Provider{
		Key:         "system.load",
		Type:        ValueTypeNumber,
		Sensitivity: SensitivityPublic,
		CachePolicy: CacheTTL,
		CacheTTL:    time.Minute,
		Timeout:     time.Second,
		Resolve: func(context.Context) (any, error) {
			calls.Add(1)
			<-release
			return 1.5, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(Provider{
		Key:         "system.slow",
		Type:        ValueTypeString,
		Sensitivity: SensitivityPublic,
		Timeout:     10 * time.Millisecond,
		Resolve: func(ctx context.Context) (any, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}); err != nil {
		t.Fatal(err)
	}

	var wait sync.WaitGroup
	wait.Add(8)
	for range 8 {
		go func() {
			defer wait.Done()
			value, err := registry.Resolve(context.Background(), "system.load")
			if err != nil {
				t.Errorf("Resolve(system.load): %v", err)
				return
			}
			if value.Value != 1.5 {
				t.Errorf("value = %#v, want 1.5", value.Value)
			}
		}()
	}
	time.Sleep(10 * time.Millisecond)
	close(release)
	wait.Wait()
	if calls.Load() != 1 {
		t.Fatalf("provider calls = %d, want one single-flight call", calls.Load())
	}

	_, err := registry.Resolve(context.Background(), "system.slow")
	var variableErr *Error
	if !errors.As(err, &variableErr) || variableErr.Code != ErrorCodeProviderTimeout {
		t.Fatalf("timeout error = %v, want PROVIDER_TIMEOUT", err)
	}
}

func TestRegistryDetectsCycles(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	if err := registry.Register(Provider{
		Key: "a.value", Type: ValueTypeString, Sensitivity: SensitivityPublic,
		Dependencies: []string{"b.value"},
		Resolve:      func(context.Context) (any, error) { return "a", nil },
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(Provider{
		Key: "b.value", Type: ValueTypeString, Sensitivity: SensitivityPublic,
		Dependencies: []string{"a.value"},
		Resolve:      func(context.Context) (any, error) { return "b", nil },
	}); err != nil {
		t.Fatal(err)
	}
	_, err := registry.Resolve(context.Background(), "a.value")
	var variableErr *Error
	if !errors.As(err, &variableErr) || variableErr.Code != ErrorCodeCycle {
		t.Fatalf("cycle error = %v, want VARIABLE_CYCLE", err)
	}
}
