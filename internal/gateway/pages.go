package gateway

import (
	_ "embed"
	"net/http"
	"strconv"
	"strings"

	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/webui"
)

// page is a status page shown instead of the application.
type page struct {
	state   webui.State
	status  int
	title   string
	message string
	busy    bool // polls until the state changes
}

var (
	// pageReady is never served: the application answers instead. Its words are
	// for a status page that is about to open the application.
	pageReady = &page{state: webui.StateRunning, status: http.StatusOK,
		title: "Your preview is ready", message: "Opening it now."}
	pageBuilding = &page{state: webui.StateBuilding, status: http.StatusServiceUnavailable, busy: true,
		title: "Preparing your preview", message: "This page opens automatically as soon as it's ready."}
	pageStarting = &page{state: webui.StateStarting, status: http.StatusServiceUnavailable, busy: true,
		title: "Your preview is starting", message: "This page opens automatically as soon as it's ready."}
	pageStopped = &page{state: webui.StateStopped, status: http.StatusServiceUnavailable,
		title: "This preview is offline", message: "Its owner has paused it. Check back later."}
	pageExpired = &page{state: webui.StateExpired, status: http.StatusGone,
		title: "This preview has expired", message: "Ask its owner for a new link."}
	pageFailed = &page{state: webui.StateFailed, status: http.StatusServiceUnavailable,
		title: "This preview couldn't start", message: "Its owner can see what went wrong in the deployment logs."}
	pageNotFound = &page{state: webui.StateNotFound, status: http.StatusNotFound,
		title: "Preview not found", message: "Check the address, or ask for a new link."}
	pageUnreachable = &page{state: webui.StateUnreachable, status: http.StatusBadGateway,
		title: "This preview isn't responding", message: "The app didn't answer. Try again in a moment."}
)

func pageFor(state domain.State) *page {
	switch state {
	case domain.StateRunning:
		return pageReady
	case domain.StateQueued, domain.StateBuilding:
		return pageBuilding
	case domain.StateStarting:
		return pageStarting
	case domain.StateStopped:
		return pageStopped
	case domain.StateExpired:
		return pageExpired
	case domain.StateFailed:
		return pageFailed
	default:
		return pageNotFound
	}
}

// renderStatus writes a status page for browser navigations and a small JSON
// body for everything else, so API clients and asset requests never receive
// an HTML document with a misleading status.
func renderStatus(w http.ResponseWriter, r *http.Request, p *page) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Content-Type-Options", "nosniff")
	if p.busy {
		h.Set("Retry-After", strconv.Itoa(5))
	}
	if !isDocumentRequest(r) {
		writeJSON(w, p.status, map[string]string{"state": string(p.state), "message": p.title})
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", webui.CSP(""))
	w.WriteHeader(p.status)
	if r.Method == http.MethodHead {
		return
	}
	webui.Render(w, webui.Page{State: p.state, Title: p.title, Message: p.message, Host: r.Host, Script: pathWaitJS})
}

// pageStatus is what a status page polls to keep itself current. It carries the
// words and tab icon of the page for the new state, so that the page can change
// in place.
type pageStatus struct {
	State   webui.State `json:"state"`
	Ready   bool        `json:"ready"`
	Busy    bool        `json:"busy"`
	Title   string      `json:"title"`
	Message string      `json:"message"`
	Favicon string      `json:"favicon"`
}

func (p *page) statusJSON() pageStatus {
	return pageStatus{State: p.state, Ready: p == pageReady, Busy: p.busy, Title: p.title, Message: p.message, Favicon: webui.Favicon(p.state)}
}

// isDocumentRequest reports whether a browser is navigating to a page.
func isDocumentRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" {
		return false
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// waitJS keeps a status page current. See wait.js.
//
//go:embed wait.js
var waitJS string
