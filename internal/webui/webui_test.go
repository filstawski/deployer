package webui

import (
	"encoding/base64"
	"strings"
	"testing"
)

var states = []State{StateBuilding, StateStarting, StateRunning, StateStopped, StateExpired, StateFailed, StateNotFound, StateUnreachable, StateConnect}

const repo = `<a href="https://github.com/filstawski/deployer" target="_blank" rel="noopener">`

func render(t *testing.T, p Page) string {
	t.Helper()
	var b strings.Builder
	if err := Render(&b, p); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRenderStates(t *testing.T) {
	for _, s := range states {
		html := render(t, Page{State: s, Title: "Two words", Message: "Message", Host: "shop.example.com:8443", Script: "/wait.js"})
		for _, want := range []string{
			`data-state="` + string(s) + `"`, "<h1><span>Two</span> <span>words</span></h1>", "<b>shop</b>.example.com</p>", "Check again", `src="/wait.js"`,
			`href="data:image/svg&#43;xml;base64,`, "url(data:font/woff2;base64,", repo, "Made with Deployer",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: page lacks %q", s, want)
			}
		}
		// Pages load nothing from outside, and templates filter unsafe values.
		// The only outside address is the link to Deployer itself.
		rest := strings.Replace(html, repo, "", 1)
		for _, bad := range []string{"http://", "https://", "ZgotmplZ", "8443"} {
			if strings.Contains(rest, bad) {
				t.Errorf("%s: page contains %q", s, bad)
			}
		}
		if !strings.Contains(pageCSS, "\n[data-state="+string(s)+"] { --tone:") {
			t.Errorf("%s: page.css has no look for this state", s)
		}
	}
}

func TestRenderOptionalParts(t *testing.T) {
	html := render(t, Page{State: StateExpired, Title: "Title"})
	for _, absent := range []string{"<script", "Check again", `class="host"`, "<code>"} {
		if strings.Contains(html, absent) {
			t.Errorf("page has %q without being asked for it", absent)
		}
	}
	html = render(t, Page{State: StateExpired, Title: "Title", Command: "deployer github setup", Note: "Small print", Host: `<script>x</script>`})
	if !strings.Contains(html, "<code>deployer github setup</code>") || !strings.Contains(html, "Small print") || strings.Contains(html, "<script>") {
		t.Errorf("unexpected page: %s", html)
	}
}

func TestFavicon(t *testing.T) {
	seen := map[string]State{}
	for _, s := range []State{StateBuilding, StateRunning, StateFailed, StateExpired, StateStopped} {
		svg, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(Favicon(s), "data:image/svg+xml;base64,"))
		if err != nil || !strings.HasPrefix(string(svg), "<svg") || strings.Contains(string(svg), "DOT") {
			t.Fatalf("%s: %v %s", s, err, svg)
		}
		if other, ok := seen[string(svg)]; ok {
			t.Errorf("%s and %s have the same favicon", s, other)
		}
		seen[string(svg)] = s
	}
}
