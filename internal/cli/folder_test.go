package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/filstawski/deployer/internal/domain"
)

// put writes files below dir, given as "path=content".
func put(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		name, content, _ := strings.Cut(f, "=")
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (h *harness) deployment(name string) domain.Deployment {
	h.t.Helper()
	d, err := h.server.Controller.Deployment(h.t.Context(), name)
	if err != nil {
		h.t.Fatal(err)
	}
	return d
}

func TestDeployFolder(t *testing.T) {
	h := newHarness(t)
	h.login()
	put(t, h.dir, "my-site/index.html=<h1>Hi</h1>", "my-site/css/site.css=body{}", "my-site/.env=SECRET=1")

	var created domain.CreateDeploymentResponse
	r := h.ok("deploy", "./my-site", "--name", "demo", "--json")
	r.json(t, &created)
	d := created.Deployment
	if d.Name != "demo" || d.State != domain.StateRunning || !d.Uploaded() || d.Ref != domain.UploadRef || d.Commit == "" || d.Project != "my-site" {
		t.Fatalf("deployed: %+v", d)
	}
	for _, want := range []string{"Created project my-site", ".env was not uploaded", "as demo → https://demo.previews.test"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("deploy does not say %q:\n%s", want, r.stderr)
		}
	}
	var projects []domain.Project
	h.ok("project", "list", "--json").json(t, &projects)
	if len(projects) != 1 || projects[0].Repository != "" {
		t.Fatalf("projects: %+v", projects)
	}
	if out := h.ok("project", "list").stdout; !strings.Contains(out, "none, uploaded folders") {
		t.Errorf("project list:\n%s", out)
	}

	// Without a name the server chooses one, in the same project.
	h.ok("deploy", "./my-site", "--json").json(t, &created)
	if !strings.HasPrefix(created.Deployment.Name, "my-site-") || created.Deployment.ProjectID != d.ProjectID {
		t.Fatalf("second preview: %+v", created.Deployment)
	}

	// An update finds the folder by itself, from anywhere, and notices when
	// there is nothing new.
	first, dir := d.Commit, h.dir
	h.dir = t.TempDir()
	if r := h.ok("update", "demo"); !strings.Contains(r.stdout, "already up to date") {
		t.Fatalf("unchanged update:\n%s%s", r.stdout, r.stderr)
	}
	put(t, dir, "my-site/index.html=<h1>New</h1>")
	h.ok("update", "demo")
	if d := h.deployment("demo"); d.Commit == first || d.URL != "https://demo.previews.test" {
		t.Fatalf("updated: %+v", d)
	}

	// In or with the folder, no name is needed unless there are several.
	h.dir = dir
	if r := h.run("", "update", "./my-site"); r.code != ExitUsage || !strings.Contains(r.stderr, "has 2 previews") {
		t.Fatalf("ambiguous: %d %s", r.code, r.stderr)
	}
	h.ok("destroy", created.Deployment.Name, "--yes")
	h.ok("update", "./my-site")
	h.dir = filepath.Join(dir, "my-site")
	h.ok("update")

	// Another computer doesn't know the folder, and is told what to do.
	h.config = t.TempDir()
	h.login()
	if r := h.run("", "update", "demo"); r.code != ExitUsage || !strings.Contains(r.stderr, "deployer update demo ./FOLDER") {
		t.Fatalf("unknown folder: %d %s", r.code, r.stderr)
	}
	h.ok("update", "demo", ".")
	h.ok("update", "demo")
}

func TestDeployFolderWithRecipe(t *testing.T) {
	h := newHarness(t)
	h.login()
	api := filepath.Join(h.dir, "api")
	put(t, api, "deployer.yaml=version: 1\nsource:\n  dockerfile: Dockerfile\nhttp:\n  port: 8080\n", "Dockerfile=FROM scratch\n", "main.go", "node_modules/x")
	h.ok("deploy", "./api", "--name", "backend")
	spec := h.server.Runtime.Built(h.deployment("backend").ID)
	if filepath.Base(spec.Dockerfile) != "Dockerfile" {
		t.Fatalf("built: %+v", spec)
	}

	// The output of a build is deployed although Git ignores it; the source
	// isn't uploaded.
	site := filepath.Join(h.dir, "site")
	put(t, site, "deployer.yaml=version: 1\nsource:\n  static: dist\n", ".gitignore=dist/\n", "dist/index.html", "src/app.js", "package.json")
	git(t, site, "init", "--quiet", "-b", "main")
	a := &app{env: Env{WorkDir: h.dir}}
	f, err := a.openFolder(t.Context(), "./site")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range f.archive {
		names = append(names, file.Path)
	}
	if !slices.Equal(names, []string{"dist/index.html", "deployer.yaml"}) || len(f.own) != 1 {
		t.Fatalf("files: %v, own %v", names, f.own)
	}
	h.ok("deploy", "./site", "--name", "built")

	put(t, h.dir, "broken/deployer.yaml=version: 1\nnope: 1\n")
	if r := h.run("", "deploy", "./broken"); r.code != ExitUsage && r.code != ExitError || !strings.Contains(r.stderr, "deployer validate ./broken") {
		t.Fatalf("broken recipe: %d %s", r.code, r.stderr)
	}
}

func TestDeployFolderMistakes(t *testing.T) {
	h := newHarness(t)
	h.login()
	put(t, h.dir, "dist/index.html", "empty/notes.md", "mixed/clip.mp4", "mixed/main.go", "vite/package.json={}", "vite/dist/index.html", "src/package.json={}", "file.go", "broken.zip=no")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"deploy", "dist"}, "deployer deploy ./dist"},
		{[]string{"deploy", "./missing"}, "there is no file or folder ./missing"},
		{[]string{"deploy", "./file.go"}, "is a file"},
		{[]string{"deploy", "./broken.zip"}, "can't be read as a zip file"},
		{[]string{"deploy", "./mixed"}, "but main.go is neither"},
		{[]string{"deploy", "./empty"}, "deployer init"},
		{[]string{"deploy", "./vite"}, "deployer deploy vite/dist"},
		{[]string{"deploy", "./src"}, "build the site"},
		{[]string{"deploy", "./dist", "--ref", "main"}, "use one of them"},
		{[]string{"deploy", "./dist", "--name", "www"}, "reserved"},
		{[]string{"deploy", "./dist", "./empty"}, "both name a folder"},
		{[]string{"deploy", "shop", "dist"}, "such as ./dist"},
		{[]string{"deploy", "shop", "./dist"}, "deployer project add shop"},
		{[]string{"deploy"}, "deployer deploy ."},
		{[]string{"update", "./dist"}, "deployer deploy"},
	} {
		if r := h.run("", c.args...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %d, want %q:\n%s", c.args, r.code, c.want, r.stderr)
		}
	}
	var projects []domain.Project
	if h.ok("project", "list", "--json").json(t, &projects); len(projects) != 0 {
		t.Errorf("mistakes created projects: %+v", projects)
	}
}

func TestFolderProject(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("project", "add", "docs")
	put(t, h.dir, "shop/index.html", "docs/index.html", "My App/dist/index.html", "clone/index.html", "!!!/index.html")
	clone := filepath.Join(h.dir, "clone")
	git(t, clone, "init", "--quiet", "-b", "main")
	git(t, clone, "remote", "add", "origin", "https://github.com/acme/shop.git")
	for dir, want := range map[string]string{
		"./shop":        "shop-2", // The name belongs to a repository this folder isn't in.
		"./docs":        "docs",
		"./My App/dist": "my-app",
		"./clone":       "shop",
		"./!!!":         "site",
	} {
		var created domain.CreateDeploymentResponse
		h.ok("deploy", dir, "--json").json(t, &created)
		if created.Deployment.Project != want {
			t.Errorf("%s went to %s, want %s", dir, created.Deployment.Project, want)
		}
	}

	// A preview of a branch and one of the folder don't get in each other's way.
	git(t, clone, "commit", "--quiet", "--allow-empty", "-m", "init")
	git(t, clone, "update-ref", "refs/remotes/origin/main", "HEAD")
	h.dir = clone
	h.ok("deploy", "--name", "pushed")
	if r := h.run("", "update"); r.code != ExitUsage || !strings.Contains(r.stderr, "2 previews") {
		t.Errorf("update in a clone: %d %s", r.code, r.stderr)
	}
	if r := h.ok("update", "--ref", "main"); !strings.Contains(r.stdout, "pushed") {
		t.Errorf("update of the branch: %s", r.stdout)
	}
}

func TestDeployFolderForm(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.dir = filepath.Join(h.dir, "my-site")
	put(t, h.dir, "index.html=hi")

	// Outside a repository the current folder is offered first.
	const what = "What do you want to deploy?"
	p := &fakePrompter{t: t}
	r := h.interactive(p, "deploy")
	if r.code != 0 || !slices.Equal(p.asked, []string{what, "Name", "Lifetime"}) {
		t.Fatalf("deploy: %d asked %v\n%s", r.code, p.asked, r.stderr)
	}
	if o := p.options[what]; len(o) != 2 || o[0].Label != "This folder" || o[1].Value != "shop" {
		t.Fatalf("options: %+v", o)
	}
	if d := h.deployment("my-site"); !d.Uploaded() {
		t.Fatalf("deployed: %+v", d)
	}

	// The next time it offers to update that preview.
	put(t, h.dir, "index.html=changed")
	before := h.deployment("my-site").Commit
	p = &fakePrompter{t: t, answers: map[string]string{}}
	a := &app{env: Env{WorkDir: h.dir}}
	f, err := a.openFolder(t.Context(), ".")
	if err != nil {
		t.Fatal(err)
	}
	question := f.shown() + " already has a preview. Update it?"
	p.answers[question] = "my-site"
	if r := h.interactive(p, "deploy", "."); r.code != 0 || !slices.Equal(p.asked, []string{question}) {
		t.Fatalf("offer: %d asked %v\n%s", r.code, p.asked, r.stderr)
	}
	if h.deployment("my-site").Commit == before {
		t.Fatal("the update did not upload the folder again")
	}
	p = &fakePrompter{t: t, answers: map[string]string{question: ""}}
	h.interactive(p, "deploy", ".")
	h.deployment("my-site-2")

	// A branch of a repository can still be chosen.
	p = &fakePrompter{t: t, answers: map[string]string{what: "shop", "Branch": "main", "Name": "branchy"}}
	if r := h.interactive(p, "deploy"); r.code != 0 || h.deployment("branchy").Uploaded() {
		t.Fatalf("branch: %d %s", r.code, r.stderr)
	}
}

func TestLiveFolder(t *testing.T) {
	h := newHarness(t)
	h.login()
	put(t, h.dir, "my-site/index.html=hi")
	r := h.live("deploy", "./my-site", "--name", "demo", "-y")
	screen := ansi.Strip(r.stderr)
	for _, want := range []string{"Folder", "my-site", "website, 1 file, 2 bytes", "Address    https://demo.previews.test", "demo is live", "Upload", "After changing the folder, run deployer update demo"} {
		if !strings.Contains(screen, want) {
			t.Errorf("deploy does not show %q:\n%s", want, screen)
		}
	}
	if r.code != 0 || r.stdout != "" {
		t.Errorf("deploy: %d %q", r.code, r.stdout)
	}

	r = h.live("update", "demo")
	if screen := ansi.Strip(r.stderr); r.code != 0 || !strings.Contains(screen, "has changed since the last upload") {
		t.Errorf("unchanged update: %d\n%s", r.code, screen)
	}
	put(t, h.dir, "my-site/index.html=new")
	r = h.live("update", "demo")
	if screen := ansi.Strip(r.stderr); r.code != 0 || strings.Count(screen, "Address") != 1 || !strings.Contains(screen, "demo") {
		t.Errorf("update: %d\n%s", r.code, screen)
	}

	// A failure while uploading is shown once, as any other.
	os.WriteFile(filepath.Join(h.config, "folders.json"), []byte("broken"), 0o600)
	r = h.live("deploy", "./my-site", "--name", "demo", "-y")
	if screen := ansi.Strip(r.stderr); r.code == 0 || strings.Count(screen, "already named") != 1 || strings.Contains(screen, "Packing") {
		t.Errorf("taken name: %d\n%s", r.code, screen)
	}
	r = h.live("deploy", "./my-site", "--name", "later", "-y", "--detach")
	if screen := ansi.Strip(r.stderr + r.stdout); r.code != 0 || !strings.Contains(screen, "later is queued") {
		t.Errorf("detached: %d\n%s", r.code, screen)
	}
}

func TestDashboardUpdatesFolder(t *testing.T) {
	h := newHarness(t)
	h.login()
	put(t, h.dir, "my-site/index.html=hi")
	h.ok("deploy", "./my-site", "--name", "demo")
	before := h.deployment("demo").Commit
	put(t, h.dir, "my-site/index.html=new")

	d := newDashboard(t, h)
	d.h.a.env.ConfigDir = h.config
	d.until("├─ ● demo")
	d.press("u")
	d.until("demo is updated", "Upload")
	if h.deployment("demo").Commit == before {
		t.Error("the dashboard did not upload the folder")
	}
	d.h.a.env.ConfigDir = t.TempDir()
	d.press("u")
	d.until("doesn't know which folder")
}

func TestOldServerRefusesFolders(t *testing.T) {
	if _, err := uploadLimits(domain.ServerStatus{}, nil); domain.CodeOf(err) != domain.CodeUnsupported {
		t.Fatalf("got %v", err)
	}
}

func TestRememberedFoldersAreBounded(t *testing.T) {
	a := &app{env: Env{ConfigDir: t.TempDir()}}
	for range maxDeployedFolders + 5 {
		a.rememberFolder(domain.NewID(domain.PrefixDeployment), &folder{dir: "/x"})
	}
	a.rememberFolder("dep_1", &folder{dir: "/a"})
	a.rememberFolder("dep_1", &folder{dir: "/b"})
	known := a.deployedFolders()
	if len(known) != maxDeployedFolders || known[len(known)-1] != (deployedFolder{"dep_1", "/b"}) || known[len(known)-2].Folder != "/x" {
		data, _ := json.Marshal(known[max(0, len(known)-3):])
		t.Fatalf("%d folders, last %s", len(known), data)
	}
}

func TestInitOutsideARepository(t *testing.T) {
	h := newHarness(t)
	put(t, h.dir, "public/index.html=hi")
	if out := h.ok("init").stdout; !strings.Contains(out, "1. Run deployer deploy .") || strings.Contains(out, "push") {
		t.Errorf("init without a repository:\n%s", out)
	}
	os.Remove(filepath.Join(h.dir, "deployer.yaml"))
	git(t, h.dir, "init", "--quiet", "-b", "main")
	git(t, h.dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	if out := h.ok("init").stdout; !strings.Contains(out, "1. Commit and push deployer.yaml\n  2. Run deployer deploy\n") {
		t.Errorf("init in a repository:\n%s", out)
	}
}
