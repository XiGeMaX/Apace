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
	"time"

	"github.com/xigemax/apace/internal/app"
	"github.com/xigemax/apace/internal/config"
	"github.com/xigemax/apace/internal/domain"
	sqlitestore "github.com/xigemax/apace/internal/store/sqlite"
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

	request, _ = http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/providers", nil)
	request.Header.Set("Authorization", "Bearer "+service.MCPToken())
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("MCP token on REST status = %d, want 401", response.StatusCode)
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

func TestRESTTokenRotationAppliesWithoutRestart(t *testing.T) {
	t.Parallel()
	service, oldToken := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	if _, err := service.RotateAPIToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/providers", nil)
	request.Header.Set("Authorization", "Bearer "+oldToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old REST token status = %d, want 401", response.StatusCode)
	}

	request, _ = http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/providers", nil)
	request.Header.Set("Authorization", "Bearer "+service.APIToken())
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("rotated REST token status = %d, want 200", response.StatusCode)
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

func TestDecodeRejectsTrailingJSONValue(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/tunnels",
		strings.NewReader(`{"name":"one"}{"name":"two"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	var target struct {
		Name string `json:"name"`
	}
	if (&Server{}).decode(recorder, request, &target) {
		t.Fatal("decode() accepted multiple JSON values")
	}
	if target.Name != "one" {
		t.Fatalf("decoded target = %+v, want first value", target)
	}
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestIdempotencyCompletesAfterRequestCancellation(t *testing.T) {
	t.Parallel()

	service, _ := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	handler := server.idempotency(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		cancel()
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/tunnels", strings.NewReader(`{}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "canceled-request")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	record, claimed, err := service.ClaimIdempotency(
		context.Background(),
		"canceled-request",
		idempotencyHash(http.MethodPost, "/api/v1/tunnels", []byte(`{}`)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("canceled request left the idempotency key claimed and incomplete")
	}
	if record.Status != http.StatusCreated || string(record.Body) != `{"ok":true}` {
		t.Fatalf("idempotency record = %+v", record)
	}
}

func TestRemoveTunnelProviderAPI(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	multiBody := []byte(`{
		"name":"API provider removal",
		"localUrl":"http://127.0.0.1:8083",
		"providerId":"cloudflare",
		"providerIds":["cloudflare","localtunnel","serveo","localhost.run"]
	}`)
	created := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels",
		tokenValue,
		"create-provider-removal",
		multiBody,
	)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", created.StatusCode, created.Body)
	}
	var createdPayload struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(created.Body), &createdPayload)

	removed := requestJSON(
		t,
		http.MethodDelete,
		httpServer.URL+"/api/v1/tunnels/"+createdPayload.Data.ID+"/providers/serveo",
		tokenValue,
		nil,
	)
	if removed.StatusCode != http.StatusOK {
		t.Fatalf("remove provider status = %d body=%s", removed.StatusCode, removed.Body)
	}
	var removedPayload struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(removed.Body), &removedPayload)
	wantProviders := []domain.ProviderID{
		domain.ProviderCloudflare,
		domain.ProviderLocaltunnel,
		domain.ProviderLocalhostRun,
	}
	if len(removedPayload.Data.ProviderIDs) != len(wantProviders) {
		t.Fatalf("removed providerIds = %v, want %v", removedPayload.Data.ProviderIDs, wantProviders)
	}
	for index, providerID := range wantProviders {
		if removedPayload.Data.ProviderIDs[index] != providerID {
			t.Fatalf("removed providerIds = %v, want %v", removedPayload.Data.ProviderIDs, wantProviders)
		}
	}

	singleBody := []byte(`{"name":"API last route","localUrl":"http://127.0.0.1:8084","providerId":"cloudflare"}`)
	single := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels",
		tokenValue,
		"create-last-route",
		singleBody,
	)
	if single.StatusCode != http.StatusCreated {
		t.Fatalf("single create status = %d body=%s", single.StatusCode, single.Body)
	}
	var singlePayload struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(single.Body), &singlePayload)
	lastRoute := requestJSON(
		t,
		http.MethodDelete,
		httpServer.URL+"/api/v1/tunnels/"+singlePayload.Data.ID+"/providers/cloudflare",
		tokenValue,
		nil,
	)
	if lastRoute.StatusCode != http.StatusConflict {
		t.Fatalf("last route delete status = %d body=%s, want 409", lastRoute.StatusCode, lastRoute.Body)
	}
}

func TestProviderEnabledAPIAndProviderRefreshRoute(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	createBody := []byte(`{
		"name":"Provider refresh",
		"localUrl":"http://127.0.0.1:8085",
		"providerId":"cloudflare",
		"providerIds":["cloudflare","serveo"]
	}`)
	created := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels",
		tokenValue,
		"create-provider-refresh",
		createBody,
	)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", created.StatusCode, created.Body)
	}
	var createdPayload struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(created.Body), &createdPayload)

	selectedSource := requestJSON(
		t,
		http.MethodPatch,
		httpServer.URL+"/api/v1/providers/cloudflare",
		tokenValue,
		[]byte(`{"coreDownloadSource":"gh-proxy"}`),
	)
	if selectedSource.StatusCode != http.StatusOK {
		t.Fatalf("select core download source status = %d body=%s", selectedSource.StatusCode, selectedSource.Body)
	}
	var selectedSourcePayload struct {
		Data domain.Provider `json:"data"`
	}
	decodeBody(t, bytes.NewReader(selectedSource.Body), &selectedSourcePayload)
	if selectedSourcePayload.Data.CoreDownloadSource != "gh-proxy" {
		t.Fatalf(
			"selected core download source = %q, want gh-proxy",
			selectedSourcePayload.Data.CoreDownloadSource,
		)
	}
	unsupportedOptimization := requestJSON(
		t,
		http.MethodPost,
		httpServer.URL+"/api/v1/providers/localtunnel/core-download-source-optimizations",
		tokenValue,
		nil,
	)
	if unsupportedOptimization.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf(
			"unsupported core source optimization status = %d body=%s, want 422",
			unsupportedOptimization.StatusCode,
			unsupportedOptimization.Body,
		)
	}

	disabled := requestJSON(
		t,
		http.MethodPatch,
		httpServer.URL+"/api/v1/providers/serveo",
		tokenValue,
		[]byte(`{"isEnabled":false}`),
	)
	if disabled.StatusCode != http.StatusOK {
		t.Fatalf("disable provider status = %d body=%s", disabled.StatusCode, disabled.Body)
	}
	var disabledPayload struct {
		Data domain.Provider `json:"data"`
	}
	decodeBody(t, bytes.NewReader(disabled.Body), &disabledPayload)
	if disabledPayload.Data.Enabled {
		t.Fatal("provider disable response still reports isEnabled=true")
	}

	refresh := requestJSON(
		t,
		http.MethodPost,
		httpServer.URL+"/api/v1/tunnels/"+createdPayload.Data.ID+"/providers/serveo/refreshes",
		tokenValue,
		nil,
	)
	if refresh.StatusCode != http.StatusConflict {
		t.Fatalf("disabled provider refresh status = %d body=%s, want 409", refresh.StatusCode, refresh.Body)
	}

	rejectedCreate := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels",
		tokenValue,
		"create-disabled-provider",
		[]byte(`{
			"name":"Disabled provider",
			"localUrl":"http://127.0.0.1:8086",
			"providerId":"serveo"
		}`),
	)
	if rejectedCreate.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf(
			"disabled provider create status = %d body=%s, want 422",
			rejectedCreate.StatusCode,
			rejectedCreate.Body,
		)
	}
}

func TestRunsAndLogsPaginateWithSQLOffset(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	paths := config.Paths{
		DataDir:      root,
		DBPath:       filepath.Join(root, "apace.db"),
		LogDir:       filepath.Join(root, "logs"),
		TokenPath:    filepath.Join(root, "api-token"),
		MCPTokenPath: filepath.Join(root, "mcp-token"),
		CoreDir:      filepath.Join(root, "cores"),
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
	defer service.Close()
	if _, err := service.UpdateAPISettings(context.Background(), true, "127.0.0.1:17890"); err != nil {
		t.Fatal(err)
	}

	profile, err := service.CreateTunnel(context.Background(), domain.CreateTunnelInput{
		Name:                  "分页隧道",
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
	pageStore, err := sqlitestore.Open(context.Background(), paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer pageStore.Close()

	var lastRun domain.TunnelRun
	for range 105 {
		run, createErr := pageStore.CreateRun(context.Background(), profile, domain.ProviderCloudflare)
		if createErr != nil {
			t.Fatal(createErr)
		}
		run.State = domain.RunStopped
		if updateErr := pageStore.UpdateRun(context.Background(), run); updateErr != nil {
			t.Fatal(updateErr)
		}
		lastRun = run
	}
	for index := range 205 {
		if _, err := pageStore.AddLog(context.Background(), domain.LogEntry{
			RunID:      lastRun.ID,
			ProviderID: domain.ProviderCloudflare,
			Level:      "INFO",
			Message:    "page log",
			CreatedAt:  time.Now().UTC().Add(time.Duration(index) * time.Microsecond),
		}); err != nil {
			t.Fatal(err)
		}
	}

	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	var runsPage struct {
		Data       []domain.TunnelRun `json:"data"`
		Pagination pageMetadata       `json:"pagination"`
	}
	getPaged := func(path string, target any) {
		t.Helper()
		request, requestErr := http.NewRequest(http.MethodGet, httpServer.URL+path, nil)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		request.Header.Set("Authorization", "Bearer "+service.APIToken())
		response, requestErr := http.DefaultClient.Do(request)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("GET %s status = %d body=%s", path, response.StatusCode, body)
		}
		decodeBody(t, response.Body, target)
	}
	getPaged("/api/v1/tunnels/"+profile.ID+"/runs?limit=100", &runsPage)
	if len(runsPage.Data) != 100 || !runsPage.Pagination.HasMore || runsPage.Pagination.NextCursor == "" {
		t.Fatalf("first runs page = %d items, pagination=%+v", len(runsPage.Data), runsPage.Pagination)
	}
	secondRunsPage := runsPage
	getPaged(
		"/api/v1/tunnels/"+profile.ID+"/runs?limit=100&cursor="+runsPage.Pagination.NextCursor,
		&secondRunsPage,
	)
	if len(secondRunsPage.Data) != 5 || secondRunsPage.Pagination.HasMore {
		t.Fatalf("second runs page = %d items, pagination=%+v", len(secondRunsPage.Data), secondRunsPage.Pagination)
	}

	var logsPage struct {
		Data       []domain.LogEntry `json:"data"`
		Pagination pageMetadata      `json:"pagination"`
	}
	getPaged("/api/v1/tunnels/"+profile.ID+"/logs?limit=100", &logsPage)
	if len(logsPage.Data) != 100 || !logsPage.Pagination.HasMore || logsPage.Pagination.NextCursor == "" {
		t.Fatalf("first logs page = %d items, pagination=%+v", len(logsPage.Data), logsPage.Pagination)
	}
	secondLogsPage := logsPage
	getPaged(
		"/api/v1/tunnels/"+profile.ID+"/logs?limit=100&cursor="+logsPage.Pagination.NextCursor,
		&secondLogsPage,
	)
	if len(secondLogsPage.Data) != 100 || !secondLogsPage.Pagination.HasMore {
		t.Fatalf("second logs page = %d items, pagination=%+v", len(secondLogsPage.Data), secondLogsPage.Pagination)
	}
	var thirdLogsPage struct {
		Data       []domain.LogEntry `json:"data"`
		Pagination pageMetadata      `json:"pagination"`
	}
	getPaged(
		"/api/v1/tunnels/"+profile.ID+"/logs?limit=100&cursor="+secondLogsPage.Pagination.NextCursor,
		&thirdLogsPage,
	)
	if len(thirdLogsPage.Data) != 5 || thirdLogsPage.Pagination.HasMore {
		t.Fatalf("third logs page = %d items, pagination=%+v", len(thirdLogsPage.Data), thirdLogsPage.Pagination)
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
	listRequest, _ := http.NewRequest(
		http.MethodGet,
		httpServer.URL+"/api/v1/static-sites?limit=1",
		nil,
	)
	listRequest.Header.Set("Authorization", "Bearer "+tokenValue)
	listResponse, err := http.DefaultClient.Do(listRequest)
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Data       []domain.StaticSite `json:"data"`
		Pagination pageMetadata        `json:"pagination"`
	}
	decodeBody(t, listResponse.Body, &listed)
	listResponse.Body.Close()
	if listResponse.StatusCode != http.StatusOK ||
		len(listed.Data) != 1 ||
		listed.Data[0].ID != created.Data.ID ||
		listed.Pagination.HasMore {
		t.Fatalf(
			"listed static sites status=%d data=%+v pagination=%+v",
			listResponse.StatusCode,
			listed.Data,
			listed.Pagination,
		)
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

	draft, err := service.BeginStaticSite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddStaticSiteFile(
		context.Background(),
		draft.ID,
		"index.html",
		[]byte("<!doctype html><title>Unused</title>"),
	); err != nil {
		t.Fatal(err)
	}
	unused, err := service.CompleteStaticSite(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	deleteUnusedRequest, _ := http.NewRequest(
		http.MethodDelete,
		httpServer.URL+"/api/v1/static-sites/"+unused.ID,
		nil,
	)
	deleteUnusedRequest.Header.Set("Authorization", "Bearer "+tokenValue)
	deleteUnusedResponse, err := http.DefaultClient.Do(deleteUnusedRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteUnusedResponse.Body.Close()
	if deleteUnusedResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("unused static delete status = %d, want 204", deleteUnusedResponse.StatusCode)
	}
}

func TestVariablesAndWebhookAPI(t *testing.T) {
	t.Parallel()
	service, tokenValue := newTestService(t)
	defer service.Close()
	server := New(service, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	settingsBody := []byte(`{
		"enabled":true,
		"timeoutSeconds":2,
		"maxAttempts":2,
		"retryBaseSeconds":1
	}`)
	settings := requestJSON(
		t,
		http.MethodPatch,
		httpServer.URL+"/api/v1/webhook-settings",
		tokenValue,
		settingsBody,
	)
	if settings.StatusCode != http.StatusOK {
		t.Fatalf("webhook settings status = %d body=%s", settings.StatusCode, settings.Body)
	}
	var settingsPayload struct {
		Data domain.WebhookSettings `json:"data"`
	}
	decodeBody(t, bytes.NewReader(settings.Body), &settingsPayload)
	if !settingsPayload.Data.Enabled || settingsPayload.Data.MaxAttempts != 2 {
		t.Fatalf("unexpected webhook settings: %+v", settingsPayload.Data)
	}

	catalog := requestJSON(
		t,
		http.MethodGet,
		httpServer.URL+"/api/v1/variables?limit=100",
		tokenValue,
		nil,
	)
	if catalog.StatusCode != http.StatusOK {
		t.Fatalf("variable catalog status = %d body=%s", catalog.StatusCode, catalog.Body)
	}
	var catalogPayload struct {
		Data []domain.VariableCatalogEntry `json:"data"`
	}
	decodeBody(t, bytes.NewReader(catalog.Body), &catalogPayload)
	if !hasVariable(catalogPayload.Data, "tunnel.url") {
		t.Fatalf("variable catalog is missing tunnel.url: %+v", catalogPayload.Data)
	}
	preview := requestJSON(
		t,
		http.MethodPost,
		httpServer.URL+"/api/v1/variables/previews",
		tokenValue,
		[]byte(`{"template":"{system.app.name}:{service.api.state}","destination":"text"}`),
	)
	if preview.StatusCode != http.StatusOK {
		t.Fatalf("variable preview status = %d body=%s", preview.StatusCode, preview.Body)
	}
	var previewPayload struct {
		Data domain.VariablePreviewResult `json:"data"`
	}
	decodeBody(t, bytes.NewReader(preview.Body), &previewPayload)
	if !strings.HasPrefix(previewPayload.Data.Output, "Apace:") {
		t.Fatalf("variable preview = %q, want Apace:<api state>", previewPayload.Data.Output)
	}
	if len(previewPayload.Data.Traces) != 2 {
		t.Fatalf("variable traces = %+v, want 2 entries", previewPayload.Data.Traces)
	}

	tunnelResponse := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels",
		tokenValue,
		"webhook-tunnel",
		[]byte(`{"name":"WebhookTarget","localUrl":"http://127.0.0.1:8080","providerId":"cloudflare"}`),
	)
	if tunnelResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create tunnel status = %d body=%s", tunnelResponse.StatusCode, tunnelResponse.Body)
	}
	var tunnelPayload struct {
		Data domain.TunnelProfile `json:"data"`
	}
	decodeBody(t, bytes.NewReader(tunnelResponse.Body), &tunnelPayload)

	received := make(chan *http.Request, 2)
	endpoint := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received <- request.Clone(request.Context())
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()

	createBody := []byte(`{
		"name":"Local test",
		"urlTemplate":"` + endpoint.URL + `/hooks?name={tunnel.name}",
		"bodyTemplate":"{{\"status\":\"{tunnel.result.status}\",\"event\":\"{event.type}\"}}",
		"headers":{"Authorization":"Bearer top-secret","X-Event":"{event.type}"},
		"eventTypes":["tunnel.state.changed","tunnel.url.changed"],
		"allowPrivateTargets":true
	}`)
	createdWebhook := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+"/webhooks",
		tokenValue,
		"webhook-create",
		createBody,
	)
	if createdWebhook.StatusCode != http.StatusCreated {
		t.Fatalf(
			"create webhook status = %d body=%s",
			createdWebhook.StatusCode,
			createdWebhook.Body,
		)
	}
	var createdPayload struct {
		Data domain.Webhook `json:"data"`
	}
	decodeBody(t, bytes.NewReader(createdWebhook.Body), &createdPayload)
	if createdPayload.Data.ID == "" || createdPayload.Data.RevealedSecret == "" {
		t.Fatalf("webhook create response did not expose a one-time signing secret: %+v", createdPayload.Data)
	}
	if createdPayload.Data.HeadersMasked["Authorization"] != "••••••••" {
		t.Fatalf(
			"authorization header was not masked: %+v",
			createdPayload.Data.HeadersMasked,
		)
	}
	if strings.Contains(string(createdWebhook.Body), "Bearer top-secret") {
		t.Fatal("webhook create response exposed a sensitive request header")
	}

	testResponse := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+createdPayload.Data.ID+"/test-events",
		tokenValue,
		"webhook-test",
		[]byte(`{"eventType":"webhook.test.requested"}`),
	)
	if testResponse.StatusCode != http.StatusAccepted {
		t.Fatalf("webhook test status = %d body=%s", testResponse.StatusCode, testResponse.Body)
	}
	var testPayload struct {
		Data domain.WebhookDelivery `json:"data"`
	}
	decodeBody(t, bytes.NewReader(testResponse.Body), &testPayload)
	if testPayload.Data.State != domain.WebhookDeliveryPending {
		t.Fatalf("test delivery state = %s, want PENDING", testPayload.Data.State)
	}

	select {
	case request := <-received:
		if request.Header.Get("webhook-id") == "" ||
			request.Header.Get("webhook-timestamp") == "" ||
			request.Header.Get("webhook-signature") == "" {
			t.Fatalf("signed webhook headers are incomplete: %+v", request.Header)
		}
		if request.Header.Get("X-Event") != domain.WebhookEventWebhookTestRequested {
			t.Fatalf("rendered X-Event header = %q", request.Header.Get("X-Event"))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("webhook test delivery did not reach the local endpoint")
	}

	deliveriesResponse := requestJSON(
		t,
		http.MethodGet,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+createdPayload.Data.ID+"/deliveries",
		tokenValue,
		nil,
	)
	if deliveriesResponse.StatusCode != http.StatusOK {
		t.Fatalf("delivery list status = %d body=%s", deliveriesResponse.StatusCode, deliveriesResponse.Body)
	}
	var deliveriesPayload struct {
		Data []domain.WebhookDelivery `json:"data"`
	}
	decodeBody(t, bytes.NewReader(deliveriesResponse.Body), &deliveriesPayload)
	if len(deliveriesPayload.Data) == 0 {
		t.Fatal("delivery list is empty after test delivery")
	}
	deliveryResponse := requestJSON(
		t,
		http.MethodGet,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+createdPayload.Data.ID+"/deliveries/"+
			deliveriesPayload.Data[0].ID,
		tokenValue,
		nil,
	)
	if deliveryResponse.StatusCode != http.StatusOK {
		t.Fatalf(
			"single delivery status = %d body=%s",
			deliveryResponse.StatusCode,
			deliveryResponse.Body,
		)
	}
	var deliveryPayload struct {
		Data domain.WebhookDelivery `json:"data"`
	}
	decodeBody(t, bytes.NewReader(deliveryResponse.Body), &deliveryPayload)
	if deliveryPayload.Data.ID != deliveriesPayload.Data[0].ID {
		t.Fatalf(
			"single delivery ID = %q, want %q",
			deliveryPayload.Data.ID,
			deliveriesPayload.Data[0].ID,
		)
	}

	secondWebhook := writeRequest(
		t,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+"/webhooks",
		tokenValue,
		"webhook-create-second",
		[]byte(`{
			"name":"Second endpoint",
			"urlTemplate":"`+endpoint.URL+`/second",
			"eventTypes":["webhook.test.requested"],
			"allowPrivateTargets":true
		}`),
	)
	if secondWebhook.StatusCode != http.StatusCreated {
		t.Fatalf(
			"create second webhook status = %d body=%s",
			secondWebhook.StatusCode,
			secondWebhook.Body,
		)
	}
	var secondWebhookPayload struct {
		Data domain.Webhook `json:"data"`
	}
	decodeBody(t, bytes.NewReader(secondWebhook.Body), &secondWebhookPayload)

	mismatchedDelivery := requestJSON(
		t,
		http.MethodGet,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+secondWebhookPayload.Data.ID+"/deliveries/"+
			deliveriesPayload.Data[0].ID,
		tokenValue,
		nil,
	)
	if mismatchedDelivery.StatusCode != http.StatusNotFound {
		t.Fatalf(
			"mismatched delivery status = %d body=%s, want 404",
			mismatchedDelivery.StatusCode,
			mismatchedDelivery.Body,
		)
	}

	mismatchedReplay := requestJSON(
		t,
		http.MethodPost,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+secondWebhookPayload.Data.ID+"/deliveries/"+
			deliveriesPayload.Data[0].ID+"/replays",
		tokenValue,
		nil,
	)
	if mismatchedReplay.StatusCode != http.StatusNotFound {
		t.Fatalf(
			"mismatched replay status = %d body=%s, want 404",
			mismatchedReplay.StatusCode,
			mismatchedReplay.Body,
		)
	}
	afterMismatch := requestJSON(
		t,
		http.MethodGet,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+createdPayload.Data.ID+"/deliveries",
		tokenValue,
		nil,
	)
	if afterMismatch.StatusCode != http.StatusOK {
		t.Fatalf(
			"delivery list after mismatch status = %d body=%s",
			afterMismatch.StatusCode,
			afterMismatch.Body,
		)
	}
	var afterMismatchPayload struct {
		Data []domain.WebhookDelivery `json:"data"`
	}
	decodeBody(t, bytes.NewReader(afterMismatch.Body), &afterMismatchPayload)
	if len(afterMismatchPayload.Data) != len(deliveriesPayload.Data) {
		t.Fatalf(
			"mismatched replay enqueued a delivery: before=%d after=%d",
			len(deliveriesPayload.Data),
			len(afterMismatchPayload.Data),
		)
	}

	replayResponse := requestJSON(
		t,
		http.MethodPost,
		httpServer.URL+"/api/v1/tunnels/"+tunnelPayload.Data.ID+
			"/webhooks/"+createdPayload.Data.ID+"/deliveries/"+
			deliveriesPayload.Data[0].ID+"/replays",
		tokenValue,
		nil,
	)
	if replayResponse.StatusCode != http.StatusAccepted {
		t.Fatalf("delivery replay status = %d body=%s", replayResponse.StatusCode, replayResponse.Body)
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
	if _, err := service.UpdateAPISettings(context.Background(), true, "127.0.0.1:17890"); err != nil {
		service.Close()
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

func requestJSON(
	t *testing.T,
	method,
	url,
	tokenValue string,
	body []byte,
) responseData {
	t.Helper()
	request, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+tokenValue)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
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

func hasVariable(entries []domain.VariableCatalogEntry, key string) bool {
	for _, entry := range entries {
		if entry.Key == key {
			return true
		}
	}
	return false
}

func decodeBody(t *testing.T, body io.Reader, target any) {
	t.Helper()
	if err := json.NewDecoder(body).Decode(target); err != nil {
		t.Fatal(err)
	}
}
