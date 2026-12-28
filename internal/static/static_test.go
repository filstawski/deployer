package static

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newSite serves files over HTTP and returns the folder they are in and what
// the server logs.
func newSite(t *testing.T, files map[string]string) (url, dir string, log *bytes.Buffer) {
	t.Helper()
	dir = t.TempDir()
	for name, body := range files {
		write(t, dir, name, body)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	log = &bytes.Buffer{}
	srv := httptest.NewServer(Handler(root, slog.New(slog.NewTextHandler(log, nil))))
	t.Cleanup(srv.Close)
	return srv.URL, dir, log
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func do(t *testing.T, method, url string, header http.Header) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func TestPages(t *testing.T) {
	url, _, _ := newSite(t, map[string]string{
		"index.html":                "home",
		"about.html":                "about",
		"style.css":                 "body {}",
		"app.webmanifest":           "{}",
		"docs/index.html":           "docs",
		"docs/install.html":         "install",
		"news/2026/hello.html":      "hello",
		"news.html":                 "news",
		"ein & zwei.html":           "names are decoded",
		".well-known/security.txt":  "contact",
		"assets/.keep":              "",
		".env":                      "SECRET=1",
		".git/config":               "secret",
		"docs/.drafts/index.html":   "secret",
		".well-known/.private/file": "secret",
	})
	for _, c := range []struct {
		path     string
		status   int
		body     string
		location string
	}{
		{"/", 200, "home", ""},
		{"/index.html", 200, "home", ""},
		{"/about.html", 200, "about", ""},
		{"/about", 200, "about", ""},
		{"/docs/", 200, "docs", ""},
		{"/docs/install", 200, "install", ""},
		{"/news", 200, "news", ""}, // A folder without an index.html doesn't hide the page.
		{"/ein%20&%20zwei", 200, "names are decoded", ""},
		{"/.well-known/security.txt", 200, "contact", ""},

		{"/docs?tab=2", 307, "", "/docs/?tab=2"},
		{"/about/", 307, "", "/about"},
		{"/about.html/", 307, "", "/about.html"},
		{"//docs", 307, "", "/docs/"}, // Never another host.
		{"/news/../about", 307, "", "/about"},

		{"/missing", 404, "Page not found.", ""},
		{"/assets/", 404, "Page not found.", ""},
		{"/news/2026/", 404, "Page not found.", ""},
		{"/.env", 404, "Page not found.", ""},
		{"/.git/config", 404, "Page not found.", ""},
		{"/docs/.drafts/", 404, "Page not found.", ""},
		{"/.well-known/.private/file", 404, "Page not found.", ""},
		{"/assets/%2e%2e/.env", 404, "Page not found.", ""},
	} {
		resp, body := do(t, "GET", url+c.path, nil)
		if resp.StatusCode != c.status || !strings.Contains(body, c.body) || resp.Header.Get("Location") != c.location || strings.Contains(strings.ToLower(body), "secret") {
			t.Errorf("GET %s: %d %q to %q, want %d %q to %q", c.path, resp.StatusCode, body, resp.Header.Get("Location"), c.status, c.body, c.location)
		}
	}

	for path, want := range map[string]string{
		"/": "text/html; charset=utf-8", "/about": "text/html; charset=utf-8", "/style.css": "text/css; charset=utf-8", "/app.webmanifest": "application/manifest+json",
	} {
		if resp, _ := do(t, "HEAD", url+path, nil); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != want {
			t.Errorf("HEAD %s: %d %q, want %q", path, resp.StatusCode, resp.Header.Get("Content-Type"), want)
		}
	}
	if resp, _ := do(t, "POST", url+"/", nil); resp.StatusCode != 405 || resp.Header.Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d", resp.StatusCode)
	}
}

func TestNotFoundPage(t *testing.T) {
	url, _, log := newSite(t, map[string]string{"index.html": "home", "404.html": "our own page"})
	resp, body := do(t, "GET", url+"/img/logo.png", http.Header{"Range": {"bytes=0-2"}})
	if resp.StatusCode != 404 || body != "our own page" || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("404 page: %d %q %q", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if !strings.Contains(log.String(), "path=/img/logo.png") {
		t.Fatalf("the missing file is not in the log: %s", log)
	}
}

func TestLinksStayInsideTheSite(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "secret.txt", "secret")
	url, dir, _ := newSite(t, map[string]string{"index.html": "home", "files/a.txt": "a"})
	for name, target := range map[string]string{"out.txt": filepath.Join(outside, "secret.txt"), "out": outside, "in.txt": filepath.Join("files", "a.txt")} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]int{"/out.txt": 404, "/out/secret.txt": 404, "/in.txt": 200} {
		if resp, body := do(t, "GET", url+path, nil); resp.StatusCode != want || strings.Contains(body, "secret") {
			t.Errorf("GET %s: %d %q, want %d", path, resp.StatusCode, body, want)
		}
	}
}

// Browsers keep a copy, and use it only while the server confirms it.
func TestRevalidation(t *testing.T) {
	url, dir, _ := newSite(t, map[string]string{"index.html": "version 2"})
	resp, _ := do(t, "GET", url, nil)
	tag, modified := resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")
	if tag == "" || resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("caching headers: %v", resp.Header)
	}
	again := http.Header{"If-None-Match": {tag}, "If-Modified-Since": {modified}}
	if resp, _ := do(t, "GET", url, again); resp.StatusCode != 304 {
		t.Fatalf("unchanged file: %d", resp.StatusCode)
	}
	// Returning to an older version is a change too.
	write(t, dir, "index.html", "version 1")
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "index.html"), old, old); err != nil {
		t.Fatal(err)
	}
	if resp, body := do(t, "GET", url, again); resp.StatusCode != 200 || body != "version 1" {
		t.Fatalf("older version: %d %q", resp.StatusCode, body)
	}
}
