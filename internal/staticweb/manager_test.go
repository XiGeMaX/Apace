package staticweb

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xigemax/apace/internal/domain"
)

func TestManagerPublishesAndReloadsStaticSite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	manager, err := New(root)
	if err != nil {
		t.Fatal(err)
	}

	draft, err := manager.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddFile(
		context.Background(),
		draft.ID,
		"index.html",
		[]byte("<!doctype html><title>Apace</title><link rel=\"stylesheet\" href=\"assets/site.css\">"),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddFile(
		context.Background(),
		draft.ID,
		"assets/site.css",
		[]byte("body{color:#087f75}"),
	); err != nil {
		t.Fatal(err)
	}
	site, err := manager.Complete(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if site.EntryPath != "index.html" || site.FileCount != 2 {
		t.Fatalf("unexpected site metadata: %+v", site)
	}

	response, err := http.Get(manager.SiteURL(site.ID))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "Apace") {
		t.Fatalf("index response status=%d body=%q", response.StatusCode, body)
	}
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Fatalf("index content type = %q", contentType)
	}

	response, err = http.Get(manager.SiteURL(site.ID) + "assets/site.css")
	if err != nil {
		t.Fatal(err)
	}
	body, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || string(body) != "body{color:#087f75}" {
		t.Fatalf("asset response status=%d body=%q", response.StatusCode, body)
	}

	if err := manager.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	manager, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())
	response, err = http.Get(manager.SiteURL(site.ID))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("reloaded site status = %d", response.StatusCode)
	}
}

func TestManagerServesEachStaticSiteOnItsOwnPort(t *testing.T) {
	t.Parallel()
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())

	createSite := func(t *testing.T, title string) domain.StaticSite {
		t.Helper()
		draft, err := manager.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := manager.AddFile(
			context.Background(),
			draft.ID,
			"index.html",
			[]byte("<!doctype html><title>"+title+"</title>"),
		); err != nil {
			t.Fatal(err)
		}
		site, err := manager.Complete(context.Background(), draft.ID)
		if err != nil {
			t.Fatal(err)
		}
		return site
	}

	first := createSite(t, "first")
	second := createSite(t, "second")
	firstURL := manager.SiteURL(first.ID)
	secondURL := manager.SiteURL(second.ID)
	if firstURL == "" || secondURL == "" {
		t.Fatal("expected both static sites to have loopback URLs")
	}
	if firstURL == secondURL {
		t.Fatalf("static sites shared a loopback URL: %s", firstURL)
	}

	for _, test := range []struct {
		name string
		url  string
		want string
	}{
		{name: "first site", url: firstURL, want: "first"},
		{name: "second site", url: secondURL, want: "second"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := http.Get(test.url)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK || !strings.Contains(string(body), test.want) {
				t.Fatalf("status=%d body=%q", response.StatusCode, body)
			}
		})
	}
}

func TestManagerRejectsUnsafePathsAndInvalidSites(t *testing.T) {
	t.Parallel()
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())

	for _, unsafePath := range []string{"../secret.txt", "/etc/passwd", `.env`, `folder/../index.html`, `folder\.env`} {
		t.Run(unsafePath, func(t *testing.T) {
			draft, err := manager.Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			_, err = manager.AddFile(context.Background(), draft.ID, unsafePath, []byte("secret"))
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("AddFile(%q) error = %v, want invalid input", unsafePath, err)
			}
			if err := manager.DiscardDraft(context.Background(), draft.ID); err != nil {
				t.Fatal(err)
			}
		})
	}

	draft, err := manager.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddFile(context.Background(), draft.ID, "README.txt", []byte("not a site")); err != nil {
		t.Fatal(err)
	}
	_, err = manager.Complete(context.Background(), draft.ID)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Complete() error = %v, want invalid input", err)
	}
	if err := manager.DiscardDraft(context.Background(), draft.ID); err != nil {
		t.Fatal(err)
	}
}

func TestManagerServeSiteRejectsTraversal(t *testing.T) {
	t.Parallel()
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())

	draft, err := manager.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddFile(context.Background(), draft.ID, "index.html", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	site, err := manager.Complete(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name string
		path string
	}{
		{name: "parent traversal", path: "/../.apace-site.json"},
		{name: "encoded parent traversal", path: "/%2e%2e/.apace-site.json"},
		{name: "hidden manifest", path: "/.apace-site.json"},
		{name: "backslash", path: `/assets\..\index.html`},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			manager.serveSite(response, request, site.ID, site.EntryPath)
			if response.Code != http.StatusNotFound {
				t.Fatalf("traversal status = %d, want 404", response.Code)
			}
		})
	}
}

func TestManagerRemoveStopsAndDeletesSite(t *testing.T) {
	t.Parallel()
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())

	draft, err := manager.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddFile(context.Background(), draft.ID, "index.html", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	site, err := manager.Complete(context.Background(), draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	siteURL := manager.SiteURL(site.ID)
	if err := manager.Remove(context.Background(), site.ID); err != nil {
		t.Fatal(err)
	}
	if manager.SiteURL(site.ID) != "" {
		t.Fatal("removed static site still has a loopback URL")
	}
	if _, err := http.Get(siteURL); err == nil {
		t.Fatal("removed static site server still accepts requests")
	}
}
