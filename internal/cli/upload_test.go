package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/filstawski/deployer/internal/domain"
)

// putZip writes a zip file, given like the files of put.
func putZip(t *testing.T, file string, files ...string) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range files {
		name, content, _ := strings.Cut(f, "=")
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(content))
	}
	w.Close()
	put(t, filepath.Dir(file), filepath.Base(file)+"="+b.String())
}

func archived(f *folder) []string {
	var names []string
	for _, file := range f.archive {
		names = append(names, file.Path)
	}
	return names
}

func TestDeployVideos(t *testing.T) {
	h := newHarness(t)
	h.login()
	putZip(t, filepath.Join(h.dir, "Summer Clips.zip"), "Summer Clips/10.mp4=ten", "Summer Clips/2.mp4=two", "__MACOSX/Summer Clips/._2.mp4=x", "Summer Clips/.DS_Store=x")
	var created domain.CreateDeploymentResponse
	h.ok("deploy", "./Summer Clips.zip", "--name", "clips", "--json").json(t, &created)
	if d := created.Deployment; d.Project != "summer-clips" || !d.Uploaded() || d.State != domain.StateRunning {
		t.Fatalf("deployed: %+v", d)
	}

	a := &app{env: Env{WorkDir: h.dir}}
	f, err := a.openFolder(t.Context(), "Summer Clips.zip")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"site/10.mp4", "site/2.mp4", "site/index.html", "deployer.yaml"}; !slices.Equal(archived(f), want) || f.about() != "page with 2 files, 6 bytes" || f.size != 6 {
		t.Fatalf("archive: %v, %s", archived(f), f.about())
	}
	page := string(f.archive[2].Data)
	if two, ten := strings.Index(page, `src="./2.mp4#`), strings.Index(page, `src="./10.mp4#`); two < 0 || ten < two || !strings.Contains(page, "<title>Summer Clips</title>") {
		t.Fatalf("page: %s", page)
	}
	if recipe := string(f.archive[3].Data); !strings.Contains(recipe, "static: site\n") {
		t.Fatalf("recipe: %s", recipe)
	}

	// An update reads the zip file again.
	if r := h.ok("update", "clips"); !strings.Contains(r.stdout, "already up to date") {
		t.Fatalf("unchanged: %s", r.stdout)
	}
	putZip(t, filepath.Join(h.dir, "Summer Clips.zip"), "1.mp4=one")
	before := h.deployment("clips").Commit
	h.ok("update", "clips")
	if h.deployment("clips").Commit == before {
		t.Fatal("the update did not upload the new zip file")
	}

	// A folder of videos and a single one work alike.
	put(t, h.dir, "videos/a/1.MP4=1", "videos/2.mov=2", "videos/Thumbs.db=x", "videos/.hidden/x=y", "one.mp4=1")
	for name, want := range map[string][]string{
		"videos":  {"site/2.mov", "site/a/1.MP4", "site/index.html", "deployer.yaml"},
		"one.mp4": {"site/one.mp4", "site/index.html", "deployer.yaml"},
	} {
		if f, err := a.openFolder(t.Context(), name); err != nil || !slices.Equal(archived(f), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r := h.live("deploy", "./one.mp4", "--name", "one", "-y")
	screen := ansi.Strip(r.stderr)
	for _, want := range []string{"File ", "page with 1 file, 1 byte", "one is live", "After changing the file, run deployer update one"} {
		if !strings.Contains(screen, want) {
			t.Errorf("deploy does not show %q:\n%s", want, screen)
		}
	}
}

func TestZipOfAProject(t *testing.T) {
	dir := t.TempDir()
	a := &app{env: Env{WorkDir: dir}}
	recipe := "=version: 1\nsource:\n  dockerfile: Dockerfile\nhttp:\n  port: 8080\n"
	static := "=version: 1\nsource:\n  static: dist\n"
	putZip(t, filepath.Join(dir, "app.zip"), "shop-main/deployer.yaml"+recipe, "shop-main/Dockerfile=FROM scratch", "shop-main/main.go")
	putZip(t, filepath.Join(dir, "built.zip"), "deployer.yaml"+static, "dist/index.html", "src/app.js", "package.json")
	putZip(t, filepath.Join(dir, "site.zip"), "index.html", "app.js")
	putZip(t, filepath.Join(dir, "public.zip"), "public/index.html", "notes.md")
	for name, want := range map[string][]string{
		"app.zip":    {"Dockerfile", "main.go", "deployer.yaml"},
		"built.zip":  {"dist/index.html", "deployer.yaml"},
		"site.zip":   {"site/app.js", "site/index.html", "deployer.yaml"},
		"public.zip": {"site/public/index.html", "deployer.yaml"},
	} {
		f, err := a.openFolder(t.Context(), name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got := archived(f); !slices.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", name, got, want)
		}
	}

	putZip(t, filepath.Join(dir, "code.zip"), "main.go", "clip.mp4")
	putZip(t, filepath.Join(dir, "lacks.zip"), "deployer.yaml"+recipe)
	putZip(t, filepath.Join(dir, "wrong.zip"), "deployer.yaml=nope: 1")
	for name, want := range map[string]string{
		"code.zip": "main.go is neither", "lacks.zip": "Dockerfile is missing", "wrong.zip": "deployer.yaml in wrong.zip",
	} {
		_, err := a.openFolder(t.Context(), name)
		if e, ok := domain.AsError(err); !ok || e.Code != domain.CodeInvalidRecipe || !strings.Contains(e.Message+e.Hint, want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An upload that was interrupted is continued by the same command.
func TestDeployContinuesUpload(t *testing.T) {
	h := newHarness(t)
	noise := make([]byte, domain.UploadPieceSize+domain.UploadPieceSize/2)
	rand.NewChaCha8([32]byte{}).Read(noise)
	if err := os.WriteFile(filepath.Join(h.dir, "clip.mp4"), noise, 0o644); err != nil {
		t.Fatal(err)
	}

	// Between the CLI and the server, the person presses Ctrl+C while the
	// second piece is on its way.
	target, _ := url.Parse(h.server.Server.URL)
	forward := httputil.NewSingleHostReverseProxy(target)
	ctx, cancel := context.WithCancel(t.Context())
	var pieces, sent atomic.Int64
	between := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			if pieces.Add(1) == 2 {
				cancel()
				return
			}
			sent.Add(r.ContentLength)
		}
		forward.ServeHTTP(w, r)
	}))
	defer between.Close()
	if r := h.run(h.server.AdminToken+"\n", "login", between.URL, "--token-stdin"); r.code != 0 {
		t.Fatalf("login: %s", r.stderr)
	}

	var out bytes.Buffer
	env := Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }, ConfigDir: h.config, WorkDir: h.dir, Now: time.Now}
	if code := Run(ctx, env, []string{"deploy", "./clip.mp4", "--name", "clip"}); code == 0 || !strings.Contains(out.String(), "run the same command again within 1d to continue") {
		t.Fatalf("interrupted: %d\n%s", code, &out)
	}
	if n := sent.Load(); n != domain.UploadPieceSize {
		t.Fatalf("sent %d bytes before the interruption", n)
	}
	h.ok("deploy", "./clip.mp4", "--name", "clip")
	if n := sent.Load(); n < int64(len(noise)) || n > int64(len(noise))+1<<20 {
		t.Fatalf("sent %d bytes for a file of %d", n, len(noise))
	}
	if d := h.deployment("clip"); d.State != domain.StateRunning {
		t.Fatalf("deployed: %+v", d)
	}

	// Once deployed, the same files are uploaded anew.
	before := sent.Load()
	h.ok("deploy", "./clip.mp4", "--name", "again")
	if sent.Load() < 2*before-1<<20 {
		t.Fatalf("a deployed upload was used again: %d after %d bytes", sent.Load(), before)
	}
}

func TestUploadProgress(t *testing.T) {
	var out strings.Builder
	on := (&work{w: &out}).sending(100)
	on.Sent(0)
	on.Lost(nil)
	on.Lost(nil)
	on.Sent(100)
	if want := "Uploading: connection lost, trying again\n"; out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
	if on := (&work{}).sending(100); on.Sent != nil || on.Lost != nil {
		t.Error("the dashboard's uploads report to nobody")
	}
}

func TestStartedUploadsAreBounded(t *testing.T) {
	a := &app{env: Env{ConfigDir: t.TempDir()}}
	for i := range maxStartedUploads + 5 {
		a.rememberUpload(strings.Repeat("x", i), "upl_old")
	}
	a.rememberUpload("same", "upl_1")
	a.rememberUpload("same", "upl_2")
	known := a.startedUploads()
	if len(known) != maxStartedUploads || known[len(known)-1].Upload != "upl_2" || known[len(known)-2].Upload != "upl_old" {
		t.Fatalf("%+v", known)
	}
}
