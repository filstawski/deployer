// Package static serves a folder of files as a website. It is the app inside
// the container of a preview deployed with source.static.
package static

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
)

// types are common on the web, but not known to Go by itself. The container has
// no system-wide list to fall back on, and browsers don't play or open every
// file whose type they have to guess.
var types = map[string]string{
	".webmanifest": "application/manifest+json",
	".mp4":         "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac",
	".bmp": "image/bmp", ".ico": "image/x-icon", ".heic": "image/heic", ".tif": "image/tiff", ".tiff": "image/tiff",
	".txt": "text/plain; charset=utf-8", ".csv": "text/csv; charset=utf-8", ".vtt": "text/vtt; charset=utf-8",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".zip": "application/zip", ".glb": "model/gltf-binary",
}

func init() {
	for extension, name := range types {
		mime.AddExtensionType(extension, name)
	}
}

// Handler serves the files in root the way static hosts usually do:
//
//   - a folder is its index.html, at an address ending in a slash;
//   - /about also finds about.html;
//   - anything else is 404.html, or a plain message without one.
//
// Folders are never listed. Names starting with a dot are not served, except
// in .well-known, and links leading out of root are not followed. Missing
// pages are logged, which helps to find broken links.
func Handler(root *os.Root, log *slog.Logger) http.Handler {
	return &site{root: root, log: log}
}

type site struct {
	root *os.Root
	log  *slog.Logger
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "This site only serves files.", http.StatusMethodNotAllowed)
		return
	}
	// An update replaces the files at the same address, so browsers must ask
	// whether their copy is still current.
	w.Header().Set("Cache-Control", "no-cache")

	page, address := s.find(r.URL.Path)
	if page == nil {
		s.notFound(w, r)
		return
	}
	defer page.Close()
	if address != r.URL.Path {
		// Relative links on the page only work at its own address.
		to := url.URL{Path: address, RawQuery: r.URL.RawQuery}
		http.Redirect(w, r, to.String(), http.StatusTemporaryRedirect)
		return
	}
	// Going back to an earlier version makes files older, which a comparison
	// by date would report as unchanged. The tag only matches the same file.
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, page.info.ModTime().UnixNano(), page.info.Size()))
	http.ServeContent(w, r, page.info.Name(), page.info.ModTime(), page.File)
}

// file is an open regular file.
type file struct {
	*os.File
	info fs.FileInfo
}

// find opens the file for a request path. address is where that file belongs,
// which differs from the request when a slash is missing or one too many.
func (s *site) find(requested string) (page *file, address string) {
	clean := path.Clean("/" + requested)
	if hidden(clean) {
		return nil, ""
	}
	name := strings.TrimPrefix(clean, "/")
	if name == "" {
		return s.open("index.html"), "/"
	}
	if f := s.open(name); f != nil {
		return f, clean
	}
	if f := s.open(name + "/index.html"); f != nil {
		return f, clean + "/"
	}
	return s.open(name + ".html"), clean
}

// open returns the regular file called name, or nil.
func (s *site) open(name string) *file {
	f, err := s.root.Open(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("cannot open a file", "file", name, "error", err)
		}
		return nil
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil
	}
	return &file{File: f, info: info}
}

// hidden reports whether a path has a part starting with a dot, such as .env
// or .git. The .well-known folder is public by definition.
func hidden(clean string) bool {
	for part := range strings.SplitSeq(clean, "/") {
		if strings.HasPrefix(part, ".") && part != ".well-known" {
			return true
		}
	}
	return false
}

func (s *site) notFound(w http.ResponseWriter, r *http.Request) {
	s.log.Info("not found", "path", r.URL.Path)
	page := s.open("404.html")
	if page == nil {
		http.Error(w, "Page not found.", http.StatusNotFound)
		return
	}
	defer page.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Length", strconv.FormatInt(page.info.Size(), 10))
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		io.Copy(w, page)
	}
}
