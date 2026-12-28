package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/fakes"
	"github.com/filstawski/deployer/internal/release"
	"github.com/filstawski/deployer/internal/secretfile"
	"github.com/filstawski/deployer/internal/testenv"
	"rsc.io/qr"
)

type result struct {
	code           int
	stdout, stderr string
}

func (r result) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.stdout), v); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
	}
}

// harness runs the CLI in-process against a test server.
type harness struct {
	t      *testing.T
	server *testenv.Env
	vars   map[string]string
	config string
	dir    string
}

func newHarness(t *testing.T) *harness {
	return &harness{t: t, server: testenv.New(t), vars: map[string]string{}, config: t.TempDir(), dir: t.TempDir()}
}

func (h *harness) run(stdin string, args ...string) result {
	h.t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut,
		Getenv: func(k string) string { return h.vars[k] }, ConfigDir: h.config, WorkDir: h.dir, Now: time.Now,
	}
	code := Run(context.Background(), env, args)
	return result{code, out.String(), errOut.String()}
}

func (h *harness) ok(args ...string) result {
	h.t.Helper()
	r := h.run("", args...)
	if r.code != 0 {
		h.t.Fatalf("deployer %s: exit %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), r.code, r.stdout, r.stderr)
	}
	return r
}

func (h *harness) login() {
	h.t.Helper()
	r := h.run(h.server.AdminToken+"\n", "login", h.server.Server.URL, "--name", "test", "--token-stdin")
	if r.code != 0 {
		h.t.Fatalf("login: %d %s %s", r.code, r.stdout, r.stderr)
	}
}

func TestLoginAndContexts(t *testing.T) {
	h := newHarness(t)
	if r := h.run("", "status"); r.code != ExitAuth || !strings.Contains(r.stderr, "deployer login") {
		t.Fatalf("status before login: %d %s", r.code, r.stderr)
	}
	if r := h.run("not-a-token\n", "login", h.server.Server.URL, "--token-stdin"); r.code != ExitUsage {
		t.Fatalf("invalid token: %d", r.code)
	}
	if r := h.run(domain.NewTokenSecret()+"\n", "login", h.server.Server.URL, "--token-stdin"); r.code != ExitAuth {
		t.Fatalf("unknown token: %d %s", r.code, r.stderr)
	}
	h.login()
	if !strings.Contains(h.ok("status").stdout, "admin") {
		t.Fatal("status does not show the token")
	}
	config, _ := os.ReadFile(filepath.Join(h.config, "config.json"))
	if strings.Contains(string(config), "dpl_") {
		t.Fatal("config.json contains a token")
	}
	if _, err := secretfile.ReadToken(filepath.Join(h.config, "tokens", "test.token")); err != nil {
		t.Fatalf("token file: %v", err) // Also fails if others can read it.
	}
	var contexts struct {
		Current string `json:"current"`
	}
	h.ok("context", "list", "--json").json(t, &contexts)
	if contexts.Current != "test" {
		t.Fatalf("current context: %q", contexts.Current)
	}
	h.ok("logout")
	if r := h.run("", "status"); r.code != ExitAuth {
		t.Fatalf("status after logout: %d", r.code)
	}
}

func TestEnvironmentConnection(t *testing.T) {
	h := newHarness(t)
	h.vars["DEPLOYER_URL"] = h.server.Server.URL
	if r := h.run("", "status"); r.code != ExitUsage {
		t.Fatalf("URL without token: %d %s", r.code, r.stderr)
	}
	h.vars["DEPLOYER_TOKEN"] = h.server.AdminToken
	var status domain.ServerStatus
	h.ok("status", "--json").json(t, &status)
	if status.Domain != "previews.test" {
		t.Fatalf("status: %+v", status)
	}
}

func TestDeployLifecycle(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "git@github.com:acme/shop.git")

	var created domain.CreateDeploymentResponse
	r := h.ok("deploy", "shop", "--ref", "design/a", "--name", "design-a", "--ttl", "2h", "--json")
	r.json(t, &created)
	if created.Deployment.State != domain.StateRunning || created.Operation.Status != domain.OpSucceeded || created.Deployment.TTLSeconds != 7200 {
		t.Fatalf("deploy result: %+v", created)
	}
	if !strings.Contains(r.stderr, "Deploying design/a as design-a") {
		t.Fatalf("no progress on stderr: %q", r.stderr)
	}

	human := h.ok("list").stdout
	if !strings.Contains(human, "design-a") || !strings.Contains(human, "running") || !strings.Contains(human, "https://design-a.previews.test") {
		t.Fatalf("list:\n%s", human)
	}
	var list []domain.Deployment
	h.ok("list", "--json").json(t, &list)
	if len(list) != 1 {
		t.Fatalf("list --json: %d", len(list))
	}
	if !strings.Contains(h.ok("inspect", "design-a").stdout, "design/a @ ") {
		t.Fatal("inspect does not show the commit")
	}
	if !strings.Contains(h.ok("logs", "design-a", "--build").stdout, "step 2/2") {
		t.Fatal("build logs")
	}
	if !strings.Contains(h.ok("extend", "design-a", "--by", "1h").stdout, "now expires") {
		t.Fatal("extend")
	}
	h.ok("stop", "design-a")
	if r := h.run("", "stop", "design-a"); r.code != ExitError || !strings.Contains(r.stderr, "not running") {
		t.Fatalf("stop twice: %d %s", r.code, r.stderr)
	}
	h.ok("start", "design-a")
	if r := h.run("", "destroy", "design-a"); r.code != ExitUsage || !strings.Contains(r.stderr, "--yes") {
		t.Fatalf("destroy without confirmation: %d %s", r.code, r.stderr)
	}
	h.ok("destroy", "design-a", "--yes")

	r = h.run("", "inspect", "missing", "--json")
	var failure struct {
		Error domain.Error `json:"error"`
	}
	r.json(t, &failure)
	if r.code != ExitNotFound || failure.Error.Code != domain.CodeNotFound {
		t.Fatalf("not found: %d %+v", r.code, failure)
	}
}

func TestDeployFailureShowsHint(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.server.Runtime.Set(func(r *fakes.Runtime) { r.BuildErr = domain.Errorf(domain.CodeBuildFailed, "the image build failed") })
	r := h.run("", "deploy", "shop", "--ref", "main", "--name", "broken")
	if r.code != ExitError || !strings.Contains(r.stderr, "Error: the image build failed") || !strings.Contains(r.stderr, "Hint:  see the build output: deployer logs broken --build") {
		t.Fatalf("failed deploy: %d %s", r.code, r.stderr)
	}
}

func TestUpdate(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	var created domain.CreateDeploymentResponse
	h.ok("deploy", "shop", "--ref", "design/a", "--name", "design-a", "--json").json(t, &created)
	commit := h.server.Source.Push("design/a")

	var updated domain.CreateDeploymentResponse
	r := h.ok("update", "design-a", "--json")
	r.json(t, &updated)
	var result domain.UpdateResult
	json.Unmarshal(updated.Operation.Result, &result)
	if updated.Deployment.ID != created.Deployment.ID || updated.Deployment.Commit != commit || !result.Changed || result.PreviousCommit != created.Deployment.Commit {
		t.Fatalf("update: %+v %+v", updated, result)
	}
	if !strings.Contains(r.stderr, "Updating design-a from design/a @ "+shortCommit(created.Deployment.Commit)) {
		t.Fatalf("no progress on stderr: %q", r.stderr)
	}
	if out := h.ok("update", "design-a").stdout; !strings.Contains(out, "design-a is already up to date") {
		t.Fatalf("unchanged update:\n%s", out)
	}

	// A failed update reports that the previous version still serves.
	h.server.Source.Push("design/a")
	h.server.Runtime.Set(func(r *fakes.Runtime) { r.BuildErr = domain.Errorf(domain.CodeBuildFailed, "the image build failed") })
	if r := h.run("", "update", "design-a"); r.code != ExitError || !strings.Contains(r.stderr, "design-a still runs "+shortCommit(commit)) || !strings.Contains(r.stderr, "deployer logs design-a --build") {
		t.Fatalf("failed update: %d %s", r.code, r.stderr)
	}
	h.server.Runtime.Set(func(r *fakes.Runtime) { r.BuildErr = nil })

	// Without a name, the branch picks the preview.
	if r := h.run("", "update"); r.code != ExitUsage || !strings.Contains(r.stderr, "needs a deployment name") {
		t.Fatalf("update without a name: %d %s", r.code, r.stderr)
	}
	h.ok("update", "--ref", "design/a")
	if r := h.run("", "update", "--ref", "nope"); r.code != ExitNotFound || !strings.Contains(r.stderr, "nope has no preview") {
		t.Fatalf("branch without a preview: %d %s", r.code, r.stderr)
	}

	var queued domain.CreateDeploymentResponse
	h.ok("update", "design-a", "--ref", "design/b", "--detach", "--json").json(t, &queued)
	if queued.Operation.Kind != domain.OpUpdateDeployment {
		t.Fatalf("detached update: %+v", queued.Operation)
	}
	h.ok("operation", "wait", queued.Operation.ID)
	var d domain.Deployment
	h.ok("inspect", "design-a", "--json").json(t, &d)
	if d.Ref != "design/b" || d.URL != created.Deployment.URL {
		t.Fatalf("moved to design/b: %+v", d)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestDeployFromRepository(t *testing.T) {
	h := newHarness(t)
	h.login()
	git(t, h.dir, "init", "--quiet", "-b", "feature/login")
	git(t, h.dir, "remote", "add", "origin", "git@github.com:Acme/Shop.git")
	os.WriteFile(filepath.Join(h.dir, "README"), []byte("x"), 0o644)
	git(t, h.dir, "add", ".")
	git(t, h.dir, "commit", "--quiet", "-m", "init")
	os.WriteFile(filepath.Join(h.dir, "dirty"), []byte("x"), 0o644)

	var created domain.CreateDeploymentResponse
	r := h.ok("deploy", "--json")
	r.json(t, &created)
	if created.Deployment.Project != "shop" || created.Deployment.Ref != "feature/login" || !strings.HasPrefix(created.Deployment.Name, "shop-feature-login-") {
		t.Fatalf("auto deploy: %+v", created.Deployment)
	}
	for _, want := range []string{"Registered project shop", "no upstream", "uncommitted"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	// The second deploy reuses the project.
	h.ok("deploy", "--detach")
	var projects []domain.Project
	h.ok("project", "list", "--json").json(t, &projects)
	if len(projects) != 1 {
		t.Fatalf("projects: %+v", projects)
	}
}

func TestTokens(t *testing.T) {
	h := newHarness(t)
	h.login()
	r := h.ok("token", "create", "laptop")
	if !strings.Contains(r.stdout, "dpl_") || !strings.Contains(r.stdout, "shown once") {
		t.Fatalf("token create:\n%s", r.stdout)
	}
	out := filepath.Join(t.TempDir(), "ci.token")
	r = h.ok("token", "create", "ci", "--role", "viewer", "--ttl", "never", "--output", out)
	if strings.Contains(r.stdout, "dpl_") {
		t.Fatal("secret printed despite --output")
	}
	if _, err := secretfile.ReadToken(out); err != nil {
		t.Fatalf("output file: %v", err)
	}
	var tokens []domain.Token
	h.ok("token", "list", "--json").json(t, &tokens)
	if len(tokens) != 3 {
		t.Fatalf("tokens: %d", len(tokens))
	}
	if r := h.run("", "token", "create", "x", "--role", "superuser"); r.code != ExitUsage {
		t.Fatalf("unknown role: %d", r.code)
	}
	h.ok("token", "revoke", tokens[1].ID)
}

func TestInitAndValidate(t *testing.T) {
	h := newHarness(t)
	if r := h.run("", "init"); r.code != ExitUsage || !strings.Contains(r.stderr, "Dockerfile") {
		t.Fatalf("init without Dockerfile: %d %s", r.code, r.stderr)
	}
	os.WriteFile(filepath.Join(h.dir, "Dockerfile"), []byte("FROM node:22\nEXPOSE 3000\nCMD [\"node\", \"server.js\"]\n"), 0o644)
	if !strings.Contains(h.ok("init").stdout, "port 3000") {
		t.Fatal("init did not detect the port")
	}
	if r := h.run("", "init"); r.code != ExitUsage {
		t.Fatal("init overwrote deployer.yaml")
	}
	var summary map[string]any
	h.ok("validate", "--json").json(t, &summary)
	if summary["port"] != float64(3000) {
		t.Fatalf("validate: %v", summary)
	}
	os.WriteFile(filepath.Join(h.dir, "deployer.yaml"), []byte("version: 2\n"), 0o644)
	if r := h.run("", "validate"); r.code != ExitUsage || !strings.Contains(r.stderr, "version") {
		t.Fatalf("invalid recipe: %d %s", r.code, r.stderr)
	}

	// A Dockerfile given as a Windows path is written with forward slashes.
	h.dir = t.TempDir()
	os.MkdirAll(filepath.Join(h.dir, "docker"), 0o755)
	os.WriteFile(filepath.Join(h.dir, "docker", "Dockerfile"), []byte("EXPOSE 8080\n"), 0o644)
	h.ok("init", "--dockerfile", filepath.Join("docker", "Dockerfile"))
	if recipe, _ := os.ReadFile(filepath.Join(h.dir, "deployer.yaml")); !strings.Contains(string(recipe), "dockerfile: docker/Dockerfile\n") {
		t.Fatalf("recipe:\n%s", recipe)
	}
	h.ok("validate")
}

func TestInitStatic(t *testing.T) {
	page := func(dir string, names ...string) {
		for _, name := range names {
			path := filepath.Join(dir, filepath.FromSlash(name))
			os.MkdirAll(filepath.Dir(path), 0o755)
			os.WriteFile(path, []byte("<h1>Hi</h1>"), 0o644)
		}
	}
	recipe := func(h *harness) string {
		b, _ := os.ReadFile(filepath.Join(h.dir, "deployer.yaml"))
		return string(b)
	}

	// Without a Dockerfile, a folder with an index.html is a static site.
	h := newHarness(t)
	page(h.dir, "public/index.html")
	if out := h.ok("init").stdout; !strings.Contains(out, "serves public") || !strings.Contains(recipe(h), "  static: public\n") {
		t.Fatalf("init: %s\n%s", out, recipe(h))
	}
	var summary map[string]any
	h.ok("validate", "--json").json(t, &summary)
	if len(summary) != 2 || summary["valid"] != true || summary["static"] != "public" {
		t.Fatalf("validate: %v", summary)
	}
	if out := h.ok("validate").stdout; !strings.Contains(out, "public") || strings.Contains(out, "Dockerfile") {
		t.Fatalf("validate: %s", out)
	}

	// The page at the top wins over a folder's.
	h.dir = t.TempDir()
	page(h.dir, "index.html", "public/index.html")
	if out := h.ok("init").stdout; !strings.Contains(out, "serves this folder") || !strings.Contains(recipe(h), "  static: .\n") {
		t.Fatalf("init: %s\n%s", out, recipe(h))
	}

	// A site that still has to be built isn't guessed at, but can be named.
	h.dir = t.TempDir()
	page(h.dir, "index.html", "package.json", "web/dist/index.html")
	if r := h.run("", "init"); r.code != ExitUsage || !strings.Contains(r.stderr, "--static") {
		t.Fatalf("init with package.json: %d %s", r.code, r.stderr)
	}
	for flags, want := range map[string]string{
		"--static web":                      "no index.html",
		"--static missing":                  "does not exist",
		"--static .. ":                      "outside",
		"--static web/dist --port 80":       "--port only applies",
		"--static web/dist --dockerfile Df": "--dockerfile only applies",
	} {
		if r := h.run("", append([]string{"init"}, strings.Fields(flags)...)...); r.code != ExitUsage || !strings.Contains(r.stderr, want) || recipe(h) != "" {
			t.Errorf("init %s: %d %s", flags, r.code, r.stderr)
		}
	}
	h.ok("init", "--static", "."+string(filepath.Separator)+filepath.Join("web", "dist")+string(filepath.Separator))
	if !strings.Contains(recipe(h), "  static: web/dist\n") {
		t.Fatalf("recipe:\n%s", recipe(h))
	}

	// At a terminal, init asks, with the folder it found filled in.
	h.dir = t.TempDir()
	page(h.dir, "index.html", "landing/index.html")
	p := &fakePrompter{t: t}
	if r := h.interactive(p, "init"); r.code != 0 || !slices.Equal(p.asked, []string{"Folder"}) || !strings.Contains(recipe(h), "static: .\n") {
		t.Fatalf("init: %d asked %v\n%s", r.code, p.asked, recipe(h))
	}
	os.Remove(filepath.Join(h.dir, "deployer.yaml"))
	p = &fakePrompter{t: t, answers: map[string]string{"Folder": "landing"}}
	if r := h.interactive(p, "init"); r.code != 0 || !strings.Contains(recipe(h), "static: landing\n") {
		t.Fatalf("init: %d\n%s", r.code, recipe(h))
	}
	os.Remove(filepath.Join(h.dir, "deployer.yaml"))
	p = &fakePrompter{t: t}
	if r := h.interactive(p, "init", "--static", "landing"); r.code != 0 || len(p.asked) != 0 {
		t.Fatalf("--static should answer the question: %d asked %v", r.code, p.asked)
	}
}

func TestUsageErrors(t *testing.T) {
	h := newHarness(t)
	if r := h.run("", "deploy", "--bogus"); r.code != ExitUsage || !strings.Contains(r.stderr, "--help") {
		t.Fatalf("unknown flag: %d %s", r.code, r.stderr)
	}
	if r := h.run("", "inspect"); r.code != ExitUsage {
		t.Fatalf("missing argument: %d", r.code)
	}
	if r := h.ok("--help"); !strings.Contains(r.stdout, "Deployments:") || !strings.Contains(r.stdout, "deploy") {
		t.Fatalf("help:\n%s", r.stdout)
	}
	for _, args := range [][]string{{"bogus"}, {"project", "rmove", "x"}, {"token", "revok", "tok_x"}, {"operation", "wiat"}} {
		if r := h.run("", args...); r.code != ExitUsage || !strings.Contains(r.stderr, "unknown command") {
			t.Errorf("deployer %v: exit %d %s", args, r.code, r.stderr)
		}
	}
	if r := h.ok("project"); !strings.Contains(r.stdout, "Available Commands") {
		t.Fatalf("bare group should show help:\n%s", r.stdout)
	}
}

// releaseServer serves a fake release containing the given binaries, built
// for this platform and for linux.
func releaseServer(t *testing.T, version string, binaries map[string]string) string {
	t.Helper()
	files := map[string]string{}
	for bin, body := range binaries {
		files[release.Asset(bin, version, runtime.GOOS, runtime.GOARCH)] = body
		files[release.Asset(bin, version, "linux", runtime.GOARCH)] = body
	}
	var sums strings.Builder
	for name, body := range files {
		sum := sha256.Sum256([]byte(body))
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch name := strings.TrimPrefix(r.URL.Path, "/download/"+version+"/"); {
		case r.URL.Path == "/latest/download/VERSION":
			fmt.Fprintln(w, version)
		case name == "SHA256SUMS":
			fmt.Fprint(w, sums.String())
		case files[name] != "":
			fmt.Fprint(w, files[name])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (h *harness) runEnv(env func(*Env), args ...string) result {
	h.t.Helper()
	var out, errOut bytes.Buffer
	e := Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
		Getenv: func(k string) string { return h.vars[k] }, ConfigDir: h.config, WorkDir: h.dir, Now: time.Now}
	env(&e)
	code := Run(context.Background(), e, args)
	return result{code, out.String(), errOut.String()}
}

func TestUpgradeClient(t *testing.T) {
	h := newHarness(t)
	const binary = "#!/bin/sh\necho deployer v9.9.9\n"
	url := releaseServer(t, "v9.9.9", map[string]string{"deployer": binary})
	exe := filepath.Join(t.TempDir(), "deployer")
	os.WriteFile(exe, []byte("old"), 0o755)
	env := func(e *Env) { e.Executable, e.ReleaseURL, e.ServerReleases = exe, url, "/opt/deployer/releases" }

	var check map[string]any
	r := h.runEnv(env, "upgrade", "--check", "--json")
	r.json(t, &check)
	if r.code != 0 || check["latest"] != "v9.9.9" || check["update_available"] != true {
		t.Fatalf("check: %d %v", r.code, check)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("--check replaced the binary")
	}
	r = h.runEnv(env, "upgrade")
	if r.code != 0 || !strings.Contains(r.stdout, "Upgraded deployer from dev to v9.9.9") {
		t.Fatalf("upgrade: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if b, _ := os.ReadFile(exe); string(b) != binary {
		t.Fatalf("upgraded binary: %q", b)
	}
	if runtime.GOOS != "windows" { // It is executable.
		if out, err := exec.Command(exe).Output(); err != nil || string(out) != "deployer v9.9.9\n" {
			t.Fatalf("upgraded binary: %q %v", out, err)
		}
	}
	if r := h.runEnv(env, "upgrade", "--version", "latest"); r.code != ExitUsage {
		t.Fatalf("invalid --version: %d", r.code)
	}
}

func TestUpgradeServerDelegatesToNewRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the server runs on Linux")
	}
	h := newHarness(t)
	opt := t.TempDir()
	releases := filepath.Join(opt, "releases")
	exe := filepath.Join(releases, "v0.2.1", "deployer")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("current"), 0o755)
	argsFile := filepath.Join(t.TempDir(), "args")
	// The new release's deployer records how it was invoked and fails, to
	// show that its exit code is passed through.
	url := releaseServer(t, "v9.9.9", map[string]string{
		"deployer":  "#!/bin/sh\necho \"$@\" > " + argsFile + "\nls \"$(dirname \"$0\")\" >> " + argsFile + "\nexit 7\n",
		"deployerd": "daemon",
	})
	env := func(e *Env) { e.Executable, e.ReleaseURL, e.ServerReleases, e.Root = exe, url, releases, true }

	if r := h.runEnv(func(e *Env) { env(e); e.Root = false }, "upgrade"); r.code != ExitAuth || !strings.Contains(r.stderr, "sudo deployer upgrade") {
		t.Fatalf("non-root server upgrade: %d %s", r.code, r.stderr)
	}
	r := h.runEnv(env, "upgrade")
	if r.code != 7 {
		t.Fatalf("exit code not passed through: %d %s", r.code, r.stderr)
	}
	got, _ := os.ReadFile(argsFile)
	if !strings.HasPrefix(string(got), "server upgrade --bundle "+opt+"/.download-") || !strings.Contains(string(got), "deployerd") {
		t.Fatalf("new release invoked as: %s", got)
	}
	if entries, _ := os.ReadDir(opt); len(entries) != 1 {
		t.Fatalf("download directory left behind: %v", entries)
	}
}

// A server from before updates existed answers with a missing route.
func TestUpdateOnOldServer(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(domain.Envelope[any]{Data: domain.Deployment{ID: "dep_1", Name: "design-a", Ref: "main", State: domain.StateRunning}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(domain.Envelope[any]{Error: domain.Errorf(domain.CodeNotFound, "no API route for %s %s", r.Method, r.URL.Path)})
	}))
	defer old.Close()
	h := &harness{t: t, vars: map[string]string{"DEPLOYER_URL": old.URL, "DEPLOYER_TOKEN": "dpl_" + strings.Repeat("a", 64)}, config: t.TempDir(), dir: t.TempDir()}
	if r := h.run("", "update", "design-a"); r.code != ExitError || !strings.Contains(r.stderr, "too old to update previews") {
		t.Fatalf("update on an old server: %d %s", r.code, r.stderr)
	}
}

func TestPair(t *testing.T) {
	h := newHarness(t)
	h.login()
	// The test server is plain HTTP and has no public address to offer.
	if r := h.run("", "pair"); r.code == 0 || !strings.Contains(r.stderr, "deployer pair --server") {
		t.Fatalf("pair without an HTTPS address: %d\n%s", r.code, r.stderr)
	}

	var p pairing
	h.ok("pair", "tablet", "--role", "viewer", "--server", "https://api.example.com/", "--json").json(t, &p)
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "deployer" || u.Host != "pair" ||
		u.Query().Get("server") != "https://api.example.com" || u.Query().Get("token") != p.Secret {
		t.Fatalf("pairing link %q", p.URL)
	}
	if p.Token.Name != "tablet" || !slices.Equal(p.Token.Scopes, domain.Roles["viewer"]) {
		t.Fatalf("token %+v", p.Token)
	}
	// The secret in the code works.
	c, _ := client.New(h.server.Server.URL, p.Secret, client.Options{})
	if s, err := c.Status(context.Background()); err != nil || s.Token.Name != "tablet" {
		t.Fatalf("pairing token: %v", err)
	}

	r := h.ok("pair", "--server", "https://api.example.com")
	if !strings.Contains(r.stdout, "█") || !strings.Contains(r.stdout, "Address  https://api.example.com") {
		t.Fatalf("pair output:\n%s", r.stdout)
	}
}

func TestQRLinesDrawEveryModule(t *testing.T) {
	code, err := qr.Encode(pairURL("https://api.example.com", domain.NewTokenSecret()), qr.M)
	if err != nil {
		t.Fatal(err)
	}
	for _, colored := range []bool{true, false} {
		lines := qrLines(code, colored)
		const quiet = 2
		size := code.Size + 2*quiet
		if len(lines) != (size+1)/2 {
			t.Fatalf("%d lines for %d modules", len(lines), size)
		}
		// Read the modules back from the half blocks.
		for y := 0; y < size; y++ {
			row := []rune(lines[y/2])
			if len(row) != size {
				t.Fatalf("line %d is %d wide, want %d", y/2, len(row), size)
			}
			for x := 0; x < size; x++ {
				ch := row[x]
				filled := ch == '█' || (y%2 == 0 && ch == '▀') || (y%2 == 1 && ch == '▄')
				mx, my := x-quiet, y-quiet
				dark := mx >= 0 && my >= 0 && mx < code.Size && my < code.Size && code.Black(mx, my)
				if filled != (dark == colored) {
					t.Fatalf("colored=%v: module (%d,%d) drawn wrong", colored, mx, my)
				}
			}
		}
	}
}
