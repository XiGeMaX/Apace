package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/domain"
)

func TestMCPPermissionToolSets(t *testing.T) {
	t.Parallel()
	service, _ := newTestService(t)
	defer service.Close()
	ctx := context.Background()

	tests := []struct {
		name        string
		permission  domain.MCPPermission
		acknowledge bool
		want        []string
		absent      []string
	}{
		{
			name:       "basic is read only",
			permission: domain.MCPPermissionBasic,
			want: []string{
				"apace_get_provider",
				"apace_get_tunnel",
				"apace_list_logs",
				"apace_list_providers",
				"apace_list_runs",
				"apace_list_tunnels",
			},
			absent: []string{
				"apace_create_tunnel",
				"apace_start_tunnel",
				"apace_update_tunnel",
				"apace_delete_tunnel",
			},
		},
		{
			name:       "advanced can add tunnel activity",
			permission: domain.MCPPermissionAdvanced,
			want: []string{
				"apace_check_tunnel_health",
				"apace_create_tunnel",
				"apace_start_tunnel",
			},
			absent: []string{
				"apace_update_tunnel",
				"apace_delete_tunnel",
				"apace_backup_data",
			},
		},
		{
			name:        "full exposes all management tools",
			permission:  domain.MCPPermissionFull,
			acknowledge: true,
			want: []string{
				"apace_backup_data",
				"apace_delete_tunnel",
				"apace_update_provider",
				"apace_update_tunnel",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.UpdateMCPSettings(
				ctx,
				true,
				tt.permission,
				tt.acknowledge,
			); err != nil {
				t.Fatal(err)
			}
			session := connectMCP(t, service, tt.permission)
			defer session.Close()

			result, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(result.Tools))
			for _, tool := range result.Tools {
				names = append(names, tool.Name)
			}
			sort.Strings(names)
			for _, name := range tt.want {
				if !containsString(names, name) {
					t.Errorf("tools = %v, missing %s", names, name)
				}
			}
			for _, name := range tt.absent {
				if containsString(names, name) {
					t.Errorf("tools = %v, unexpectedly contains %s", names, name)
				}
			}
		})
	}
}

func TestMCPRuntimePermissionIsRechecked(t *testing.T) {
	t.Parallel()
	service, _ := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionFull, true); err != nil {
		t.Fatal(err)
	}
	session := connectMCP(t, service, domain.MCPPermissionFull)
	defer session.Close()

	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "降档保护",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionBasic, false); err != nil {
		t.Fatal(err)
	}

	result, callErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "apace_set_tunnel_enabled",
		Arguments: map[string]any{
			"tunnelId": profile.ID,
			"enabled":  false,
		},
	})
	if callErr == nil && (result == nil || !result.IsError) {
		t.Fatal("full-access MCP session was not blocked after permission downgrade")
	}
}

func TestMCPAdvancedToolBoundaries(t *testing.T) {
	t.Parallel()
	service, _ := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionAdvanced, false); err != nil {
		t.Fatal(err)
	}
	session := connectMCP(t, service, domain.MCPPermissionAdvanced)
	defer session.Close()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "apace_create_tunnel",
		Arguments: map[string]any{
			"name":                  "MCP 创建",
			"sourceType":            "LOCAL",
			"localUrl":              "http://127.0.0.1:8080",
			"providerId":            "cloudflare",
			"autoStart":             false,
			"healthPath":            "/",
			"healthIntervalSeconds": 30,
			"expectedStatusMin":     200,
			"expectedStatusMax":     399,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("advanced create failed: %s", toolResultText(result))
	}

	_, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "apace_delete_tunnel",
		Arguments: map[string]any{"id": "missing"},
	})
	if err == nil {
		t.Fatal("advanced session could call a full-only tool")
	}
}

func TestMCPBasicCannotInvokeMutationTool(t *testing.T) {
	t.Parallel()
	service, _ := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionBasic, false); err != nil {
		t.Fatal(err)
	}
	session := connectMCP(t, service, domain.MCPPermissionBasic)
	defer session.Close()

	_, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "apace_create_tunnel",
		Arguments: map[string]any{
			"name":                  "不应创建",
			"sourceType":            "LOCAL",
			"localUrl":              "http://127.0.0.1:8080",
			"providerId":            "cloudflare",
			"autoStart":             false,
			"healthPath":            "/",
			"healthIntervalSeconds": 30,
			"expectedStatusMin":     200,
			"expectedStatusMax":     399,
		},
	})
	if err == nil {
		t.Fatal("basic session could call a mutation tool")
	}
}

func TestMCPFullCanManageTunnel(t *testing.T) {
	t.Parallel()
	service, _ := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionFull, true); err != nil {
		t.Fatal(err)
	}
	profile, err := service.CreateTunnel(ctx, domain.CreateTunnelInput{
		Name:                  "完全权限",
		LocalURL:              "http://127.0.0.1:8080",
		ProviderID:            domain.ProviderCloudflare,
		HealthPath:            "/",
		HealthIntervalSeconds: 30,
		ExpectedStatusMin:     200,
		ExpectedStatusMax:     399,
	})
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCP(t, service, domain.MCPPermissionFull)
	defer session.Close()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "apace_update_tunnel",
		Arguments: map[string]any{
			"tunnelId": profile.ID,
			"input": map[string]any{
				"name":    "完全权限已更新",
				"version": 1,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("full update failed: %s", toolResultText(result))
	}
	updated, err := service.GetTunnel(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "完全权限已更新" {
		t.Fatalf("updated tunnel name = %q, want 完全权限已更新", updated.Name)
	}
}

func TestMCPHTTPAuthorizationOriginAndDisable(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	initialize := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`)
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/mcp", bytes.NewReader(initialize))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated MCP status = %d, want 401", response.StatusCode)
	}

	request, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/mcp", bytes.NewReader(initialize))
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled MCP status = %d, want 404", response.StatusCode)
	}

	if _, err := service.UpdateMCPSettings(context.Background(), true, domain.MCPPermissionBasic, false); err != nil {
		t.Fatal(err)
	}
	request, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/mcp", bytes.NewReader(initialize))
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Origin", "https://cross-site.example")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin MCP status = %d, want 403", response.StatusCode)
	}

	request, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/mcp", bytes.NewReader(initialize))
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("authenticated MCP status = %d body=%s", response.StatusCode, body)
	}
	var payload map[string]any
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&payload); err != nil {
		t.Fatalf("MCP response is not JSON: %v body=%s", err, body)
	}
	if !strings.Contains(string(body), `"serverInfo"`) {
		t.Fatalf("MCP initialize response = %s", body)
	}
}

func TestSharedListenerHonorsAPIControl(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	ctx := context.Background()
	if _, err := service.UpdateAPISettings(ctx, false, "127.0.0.1:17890"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateMCPSettings(ctx, true, domain.MCPPermissionBasic, false); err != nil {
		t.Fatal(err)
	}

	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	request, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/health", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled REST API status = %d, want 404", response.StatusCode)
	}

	initialize := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`)
	request, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/mcp", bytes.NewReader(initialize))
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("enabled MCP status = %d, want 200", response.StatusCode)
	}
}

func connectMCP(
	t *testing.T,
	service *app.Service,
	permission domain.MCPPermission,
) *mcp.ClientSession {
	t.Helper()
	server := newApaceMCPServer(
		&mcpBinding{service: service},
		service.Version(),
		permission,
	)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = serverSession.Close()
	})
	client := mcp.NewClient(
		&mcp.Implementation{Name: "apace-test", Version: "1"},
		nil,
	)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func toolResultText(result *mcp.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}
