package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/domain"
)

func TestRoutesAuthenticationAndOpenAPI(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	response, err := http.Get(httpServer.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}

	response, err = http.Get(httpServer.URL + "/api/v1/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("OpenAPI content type = %q", contentType)
	}
	var document map[string]any
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatalf("OpenAPI response is not JSON: %v", err)
	}
	if document["openapi"] == nil {
		t.Fatal("OpenAPI document has no version")
	}

	request, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/providers", nil)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", response.StatusCode)
	}

	request, _ = http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/providers", nil)
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("token status = %d, want 200", response.StatusCode)
	}

	request, _ = http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/tunnels", nil)
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var tunnels struct {
		Data json.RawMessage `json:"data"`
	}
	decodeBody(t, response.Body, &tunnels)
	if string(tunnels.Data) != "[]" {
		t.Fatalf("empty tunnel list = %s, want []", tunnels.Data)
	}
}

func TestCreateTunnelIdempotencyAndPagination(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	body := []byte(`{"name":"Demo","localUrl":"http://127.0.0.1:8080","providerId":"cloudflare"}`)
	first := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-demo", body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first create status = %d body=%s", first.StatusCode, first.Body)
	}
	var created struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(first.Body), &created)
	if len(created.Data.ProviderIDs) != 1 || created.Data.ProviderIDs[0] != domain.ProviderCloudflare {
		t.Fatalf("legacy providerIds = %v, want [cloudflare]", created.Data.ProviderIDs)
	}

	replayed := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-demo", body)
	if replayed.StatusCode != http.StatusCreated {
		t.Fatalf("replayed status = %d", replayed.StatusCode)
	}
	if replayed.Response.Header.Get("Idempotency-Replayed") != "true" {
		t.Fatal("replayed response did not include Idempotency-Replayed")
	}

	mismatchBody := []byte(`{"name":"Changed","localUrl":"http://127.0.0.1:8080","providerId":"cloudflare"}`)
	mismatch := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-demo", mismatchBody)
	if mismatch.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("mismatched replay status = %d, want 422", mismatch.StatusCode)
	}

	secondBody := []byte(`{"name":"Second","localUrl":"http://127.0.0.1:8081","providerId":"cloudflare"}`)
	second := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-second", secondBody)
	if second.StatusCode != http.StatusCreated {
		t.Fatalf("second create status = %d", second.StatusCode)
	}

	multiBody := []byte(`{
		"name":"Four routes",
		"localUrl":"http://127.0.0.1:8082",
		"providerId":"cloudflare",
		"providerIds":["localhost.run","serveo","cloudflare","localtunnel"]
	}`)
	multi := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-four", multiBody)
	if multi.StatusCode != http.StatusCreated {
		t.Fatalf("multi-provider create status = %d body=%s", multi.StatusCode, multi.Body)
	}
	var multiCreated struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(multi.Body), &multiCreated)
	wantProviders := []domain.ProviderID{
		domain.ProviderCloudflare,
		domain.ProviderLocaltunnel,
		domain.ProviderServeo,
		domain.ProviderLocalhostRun,
	}
	if len(multiCreated.Data.ProviderIDs) != len(wantProviders) {
		t.Fatalf("multi providerIds = %v, want %v", multiCreated.Data.ProviderIDs, wantProviders)
	}
	for index, providerID := range wantProviders {
		if multiCreated.Data.ProviderIDs[index] != providerID {
			t.Fatalf("multi providerIds = %v, want %v", multiCreated.Data.ProviderIDs, wantProviders)
		}
	}

	request, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/tunnels?limit=1", nil)
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	page, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	var payload struct {
		Data       []domain.TunnelProfile `json:"data"`
		Pagination pageMetadata           `json:"pagination"`
	}
	decodeBody(t, page.Body, &payload)
	if len(payload.Data) != 1 || !payload.Pagination.HasMore || payload.Pagination.NextCursor == "" {
		t.Fatalf("unexpected pagination payload: %+v", payload)
	}
	if payload.Data[0].ID == "" {
		t.Fatal("pagination returned an empty tunnel ID")
	}
}

func TestStaticSiteMultipartAndTunnelCreation(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	var upload bytes.Buffer
	writer := multipart.NewWriter(&upload)
	if err := writer.WriteField("paths", "index.html"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("paths", "assets/app.js"); err != nil {
		t.Fatal(err)
	}
	indexPart, err := writer.CreateFormFile("files", "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := indexPart.Write([]byte("<!doctype html><title>Uploaded</title>")); err != nil {
		t.Fatal(err)
	}
	assetPart, err := writer.CreateFormFile("files", "app.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assetPart.Write([]byte("console.log('apace')")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/static-sites", &upload)
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Data domain.StaticSite `json:"data"`
	}
	decodeBody(t, response.Body, &created)
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("static site status = %d", response.StatusCode)
	}
	if created.Data.FileCount != 2 || created.Data.EntryPath != "index.html" {
		t.Fatalf("unexpected static site: %+v", created.Data)
	}

	body := []byte(`{
		"name":"Static upload",
		"sourceType":"STATIC",
		"staticSiteId":"` + created.Data.ID + `",
		"providerId":"cloudflare",
		"providerIds":["cloudflare","localtunnel","serveo","localhost.run"],
		"healthPath":"/"
	}`)
	createdTunnel := writeRequest(t, httpServer.URL+"/api/v1/tunnels", tokenValue, "create-static-tunnel", body)
	if createdTunnel.StatusCode != http.StatusCreated {
		t.Fatalf("static tunnel status = %d body=%s", createdTunnel.StatusCode, createdTunnel.Body)
	}
	var tunnel struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(createdTunnel.Body), &tunnel)
	if tunnel.Data.SourceType != domain.SourceStatic || tunnel.Data.StaticSite == nil {
		t.Fatalf("static tunnel metadata missing: %+v", tunnel.Data)
	}

	localResponse, err := http.Get(tunnel.Data.LocalURL)
	if err != nil {
		t.Fatal(err)
	}
	localBody, err := io.ReadAll(localResponse.Body)
	localResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if localResponse.StatusCode != http.StatusOK || !strings.Contains(string(localBody), "Uploaded") {
		t.Fatalf("served static site status=%d body=%q", localResponse.StatusCode, localBody)
	}

	deleteSiteRequest, _ := http.NewRequest(
		http.MethodDelete,
		httpServer.URL+"/api/v1/static-sites/"+created.Data.ID,
		nil,
	)
	deleteSiteRequest.Header.Set("Authorization", "Bearer "+tokenValue)
	deleteSiteResponse, err := http.DefaultClient.Do(deleteSiteRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteSiteResponse.Body.Close()
	if deleteSiteResponse.StatusCode != http.StatusConflict {
		t.Fatalf("in-use static delete status = %d, want 409", deleteSiteResponse.StatusCode)
	}
}

func newTestService(t *testing.T) (*app.Service, string) {
	t.Helper()
	root := t.TempDir()
	paths := config.Paths{
		DataDir:   root,
		DBPath:    filepath.Join(root, "apace.db"),
		LogDir:    filepath.Join(root, "logs"),
		TokenPath: filepath.Join(root, "api-token"),
		CoreDir:   filepath.Join(root, "cores"),
	}
	for _, directory := range []string{paths.LogDir, paths.CoreDir} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	service, err := app.New(context.Background(), app.Options{Paths: paths, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return service, service.APIToken()
}

type responseData struct {
	Response   *http.Response
	StatusCode int
	Body       []byte
}

func writeRequest(t *testing.T, url, tokenValue, idempotencyKey string, body []byte) responseData {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return responseData{Response: response, StatusCode: response.StatusCode, Body: data}
}

func decodeBody(t *testing.T, body io.Reader, target any) {
	t.Helper()
	if err := json.NewDecoder(body).Decode(target); err != nil {
		t.Fatal(err)
	}
}
