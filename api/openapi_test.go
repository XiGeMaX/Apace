package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpenAPIPublicContract(t *testing.T) {
	t.Parallel()
	documentBytes, err := JSON()
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths      map[string]map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
				AllOf      []any                      `json:"allOf"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(documentBytes, &document); err != nil {
		t.Fatal(err)
	}

	for path, pathItem := range document.Paths {
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			operation, ok := pathItem[method].(map[string]any)
			if !ok {
				continue
			}
			summary, _ := operation["summary"].(string)
			if strings.TrimSpace(summary) == "" {
				t.Errorf("%s %s is missing a summary", strings.ToUpper(method), path)
			}
		}
	}

	openAPIOperation := document.Paths["/openapi.json"]["get"].(map[string]any)
	content := openAPIOperation["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)
	if _, ok := content["application/json"]; !ok {
		t.Fatal("OpenAPI response must be declared as application/json")
	}

	update := document.Components.Schemas["TunnelUpdate"]
	if len(update.AllOf) != 0 {
		t.Fatal("TunnelUpdate must be a partial object, not allOf TunnelCreate")
	}
	if len(update.Required) != 1 || update.Required[0] != "version" {
		t.Fatalf("TunnelUpdate required fields = %v, want [version]", update.Required)
	}
	for _, field := range []string{"name", "localUrl", "providerId", "isEnabled", "healthPath"} {
		if _, ok := update.Properties[field]; !ok {
			t.Fatalf("TunnelUpdate is missing partial field %q", field)
		}
	}
	if _, ok := update.Properties["providerIds"]; !ok {
		t.Fatal("TunnelUpdate is missing providerIds")
	}
	if _, ok := update.Properties["version"]; !ok {
		t.Fatal("TunnelUpdate is missing the version field")
	}

	tunnel := document.Components.Schemas["Tunnel"]
	for _, field := range []string{"providerIds", "providerRuns", "webhooks"} {
		if _, ok := tunnel.Properties[field]; !ok {
			t.Fatalf("Tunnel is missing multi-provider field %q", field)
		}
	}
	create := document.Components.Schemas["TunnelCreate"]
	if _, ok := create.Properties["providerIds"]; !ok {
		t.Fatal("TunnelCreate is missing providerIds")
	}
	provider := document.Components.Schemas["Provider"]
	if _, ok := provider.Properties["coreDownloadSource"]; !ok {
		t.Fatal("Provider is missing coreDownloadSource")
	}
	providerUpdate := document.Components.Schemas["ProviderUpdate"]
	if _, ok := providerUpdate.Properties["coreDownloadSource"]; !ok {
		t.Fatal("ProviderUpdate is missing coreDownloadSource")
	}

	for _, list := range []string{
		"ProviderList",
		"TunnelList",
		"RunList",
		"LogList",
		"VariableList",
		"WebhookList",
		"WebhookDeliveryList",
		"WebhookEventTypeList",
		"StaticSiteList",
	} {
		schema := document.Components.Schemas[list]
		if _, ok := schema.Properties["pagination"]; !ok {
			t.Fatalf("%s does not document pagination", list)
		}
	}

	webhookUpdate := document.Components.Schemas["WebhookUpdate"]
	if len(webhookUpdate.Required) != 1 || webhookUpdate.Required[0] != "version" {
		t.Fatalf("WebhookUpdate required fields = %v, want [version]", webhookUpdate.Required)
	}
	for _, field := range []string{
		"name",
		"state",
		"urlTemplate",
		"bodyTemplate",
		"headers",
		"eventTypes",
		"allowPrivateTargets",
		"signingSecret",
		"version",
	} {
		if _, ok := webhookUpdate.Properties[field]; !ok {
			t.Fatalf("WebhookUpdate is missing partial field %q", field)
		}
	}

	for _, path := range []string{
		"/variables",
		"/variables/previews",
		"/webhook-events",
		"/webhook-settings",
		"/tunnels/{tunnelId}/webhooks",
		"/tunnels/{tunnelId}/webhooks/{webhookId}",
		"/tunnels/{tunnelId}/webhooks/{webhookId}/test-events",
		"/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries",
		"/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries/{deliveryId}/replays",
		"/providers/{providerId}/core-download-source-optimizations",
	} {
		if _, ok := document.Paths[path]; !ok {
			t.Fatalf("OpenAPI document is missing %s", path)
		}
	}
}
