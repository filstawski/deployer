// Package webui renders the small standalone HTML pages Deployer serves to
// browsers: preview status pages, the GitHub connection flow, and the page of
// a folder of files. A page is one file that loads nothing from outside; see
// brand/README.md for its look.
package webui

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"
	"strings"
)

// State selects what the page's emblem shows. The dot at the end of its branch
// is the preview.
type State string

const (
	StateBuilding    State = "building"
	StateStarting    State = "starting"
	StateRunning     State = "running"
	StateStopped     State = "stopped"
	StateExpired     State = "expired"
	StateFailed      State = "failed"
	StateNotFound    State = "not_found"
	StateUnreachable State = "unreachable"
	// StateConnect is for setting something up, before there is a preview.
	StateConnect State = "connect"
)

// Page is the content of one page.
type Page struct {
	State   State
	Title   string
	Message string
	// Command is a command to run next, shown on a line of its own.
	Command string
	// Body is trusted HTML placed after the message.
	Body template.HTML
	// Host is the hostname the page is shown for, with or without a port.
	Host string
	// Note is a detail in small print.
	Note string
	// Script is the path of a same-origin script that keeps the page current.
	// It also adds a "Check again" button, which works without the script too.
	Script string
}

// CSP is a Content-Security-Policy that permits exactly what pages need.
// formAction lists extra allowed form targets.
func CSP(formAction string) string {
	policy := "default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'"
	if formAction != "" {
		policy += "; form-action " + formAction
	}
	return policy
}

var (
	//go:embed assets/page.html
	pageHTML string
	//go:embed assets/page.css
	pageCSS string
	//go:embed assets/base.css
	baseCSS string
	//go:embed assets/footer.html
	footerHTML string
	//go:embed assets/favicon.svg
	faviconSVG string
	// The headline typeface, Overpass 800, cut down to ASCII. Its license is in
	// assets/overpass-OFL.txt.
	//go:embed assets/overpass-800.woff2
	headlineFont []byte

	page         = template.Must(template.New("page").Parse(pageHTML + footerHTML))
	style        = headlineFace + template.CSS(baseCSS+pageCSS)
	headlineFace = template.CSS("@font-face{font-family:Overpass;font-weight:800;src:url(data:font/woff2;base64," +
		base64.StdEncoding.EncodeToString(headlineFont) + ") format(\"woff2\")}\n")
)

// Render writes p as a complete HTML document.
func Render(w io.Writer, p Page) error {
	name, domain := splitHost(p.Host)
	return page.Execute(w, struct {
		Page
		Words        []string // of the title, which a status page moves one by one
		Name, Domain string
		Favicon      template.URL
		Style        template.CSS
	}{p, strings.Fields(p.Title), name, domain, template.URL(Favicon(p.State)), style})
}

// Favicon returns the browser tab's icon for a state as a data URL. A tab is
// too small for the dot's shapes, so only its color changes.
func Favicon(s State) string {
	dot := "#EAF7FA"
	switch s {
	case StateBuilding, StateStarting:
		dot = "#F5B544"
	case StateRunning:
		dot = "#5BD48A"
	case StateFailed, StateUnreachable:
		dot = "#FF8F8F"
	case StateExpired:
		dot = "#2F8DA3" // Dimmed, because amber would look like building.
	}
	svg := strings.Replace(strings.TrimSpace(faviconSVG), "DOT", dot, 1)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// splitHost drops the port and separates a preview's name, the first label,
// from the domain it belongs to.
func splitHost(host string) (name, domain string) {
	if i := strings.LastIndexByte(host, ':'); i > 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	if i := strings.IndexByte(host, '.'); i > 0 && !strings.HasPrefix(host, "[") {
		return host[:i], host[i:]
	}
	return host, ""
}
