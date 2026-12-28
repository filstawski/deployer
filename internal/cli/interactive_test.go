package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// fakePrompter answers questions by title. Unanswered fields keep their
// defaults, as when the user just presses Enter.
type fakePrompter struct {
	t       *testing.T
	answers map[string]string
	asked   []string
	options map[string][]termui.Option
}

func (f *fakePrompter) Ask(_ context.Context, _ termui.Terminal, fields ...termui.Field) error {
	for _, field := range fields {
		f.asked = append(f.asked, field.Title)
		if f.options == nil {
			f.options = map[string][]termui.Option{}
		}
		f.options[field.Title] = field.Options
		answer, ok := f.answers[field.Title]
		if !ok {
			if field.Suggest != nil && *field.Value == "" {
				*field.Value = field.Suggest()
			}
			continue
		}
		if field.Options != nil && !slices.ContainsFunc(field.Options, func(o termui.Option) bool { return o.Value == answer }) {
			f.t.Fatalf("%q is not an option of %q: %v", answer, field.Title, field.Options)
		}
		if field.Validate != nil && answer != "" {
			if err := field.Validate(answer); err != nil {
				return err
			}
		}
		*field.Value = answer
	}
	return nil
}

func (h *harness) interactive(p *fakePrompter, args ...string) result {
	h.t.Helper()
	return h.runEnv(func(e *Env) { e.Interactive, e.Prompter = true, p }, args...)
}

func TestDeployForm(t *testing.T) {
	h := newHarness(t)
	h.login()
	git(t, h.dir, "init", "--quiet", "-b", "main")
	git(t, h.dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	git(t, h.dir, "commit", "--quiet", "--allow-empty", "-m", "init")
	for _, b := range []string{"main", "design/a"} {
		git(t, h.dir, "update-ref", "refs/remotes/origin/"+b, "HEAD")
	}

	p := &fakePrompter{t: t, answers: map[string]string{"Branch": "design/a", "Lifetime": "259200"}}
	r := h.interactive(p, "deploy")
	if r.code != 0 {
		t.Fatalf("deploy: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if !slices.Equal(p.asked, []string{"Branch", "Name", "Lifetime"}) {
		t.Fatalf("asked %v", p.asked)
	}
	branches := p.options["Branch"]
	if len(branches) != 2 || branches[0].Value != "main" || !strings.Contains(branches[0].Detail, "current") {
		t.Fatalf("branch options: %v", branches)
	}
	d, err := h.server.Controller.Deployment(t.Context(), "shop-design-a")
	if err != nil || d.Ref != "design/a" || d.TTLSeconds != 259200 {
		t.Fatalf("deployed: %+v %v", d, err)
	}

	// The suggested name avoids live names; flags answer questions upfront.
	p = &fakePrompter{t: t, answers: map[string]string{"Branch": "design/a"}}
	h.interactive(p, "deploy", "--ttl", "1h")
	if _, err := h.server.Controller.Deployment(t.Context(), "shop-design-a-2"); err != nil || slices.Contains(p.asked, "Lifetime") {
		t.Fatalf("second suggestion: %v, asked %v", err, p.asked)
	}
	p = &fakePrompter{t: t}
	if r := h.interactive(p, "deploy", "--ref", "main", "--name", "flagged", "--ttl", "1h"); r.code != 0 || len(p.asked) != 0 {
		t.Fatalf("flags should skip the form: %d asked %v %s", r.code, p.asked, r.stderr)
	}
	p = &fakePrompter{t: t}
	if r := h.interactive(p, "deploy", "-y"); r.code != 0 || len(p.asked) != 0 {
		t.Fatalf("-y should skip the form: %d asked %v", r.code, p.asked)
	}
	// A taken name is rejected by validation.
	p = &fakePrompter{t: t, answers: map[string]string{"main already has a preview. Update it?": "", "Name": "flagged"}}
	if r := h.interactive(p, "deploy"); r.code == 0 || !strings.Contains(r.stderr, "already named flagged") {
		t.Fatalf("taken name: %d %s", r.code, r.stderr)
	}
}

func TestDeployOffersUpdate(t *testing.T) {
	h := newHarness(t)
	h.login()
	git(t, h.dir, "init", "--quiet", "-b", "main")
	git(t, h.dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	git(t, h.dir, "commit", "--quiet", "--allow-empty", "-m", "init")
	git(t, h.dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	var first domain.CreateDeploymentResponse
	h.ok("deploy", "-y", "--json").json(t, &first)
	commit := h.server.Source.Push("main")

	const question = "main already has a preview. Update it?"
	p := &fakePrompter{t: t, answers: map[string]string{question: first.Deployment.Name}}
	r := h.interactive(p, "deploy")
	if r.code != 0 || !slices.Equal(p.asked, []string{question}) || !strings.Contains(r.stderr, "Updating "+first.Deployment.Name) {
		t.Fatalf("update from deploy: %d asked %v\n%s", r.code, p.asked, r.stderr)
	}
	if options := p.options[question]; len(options) != 2 || !strings.HasPrefix(options[0].Label, "Update "+first.Deployment.Name) || options[1].Value != "" {
		t.Fatalf("options: %v", options)
	}
	var list []domain.Deployment
	h.ok("list", "--json").json(t, &list)
	if len(list) != 1 || list[0].Commit != commit {
		t.Fatalf("after updating from deploy: %+v", list)
	}

	// Choosing a new preview continues with the form.
	p = &fakePrompter{t: t, answers: map[string]string{question: ""}}
	if r := h.interactive(p, "deploy"); r.code != 0 || !slices.Equal(p.asked, []string{question, "Branch", "Name", "Lifetime"}) {
		t.Fatalf("new preview from deploy: %d asked %v", r.code, p.asked)
	}

	// With two previews of the branch, update without a name asks which one.
	if r := h.run("", "update"); r.code != ExitUsage || !strings.Contains(r.stderr, "main has 2 previews") {
		t.Fatalf("ambiguous update: %d %s", r.code, r.stderr)
	}
	p = &fakePrompter{t: t, answers: map[string]string{"Which preview of main do you want to update?": first.Deployment.Name}}
	if r := h.interactive(p, "update"); r.code != 0 || !strings.Contains(r.stdout, "already up to date") {
		t.Fatalf("picked update: %d %s %s", r.code, r.stdout, r.stderr)
	}
}

func TestPickersAndConfirmation(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	h.ok("deploy", "shop", "--ref", "main", "--name", "beta")
	h.ok("stop", "beta")

	// Only running deployments are offered for stop.
	p := &fakePrompter{t: t, answers: map[string]string{}}
	if r := h.interactive(p, "stop"); r.code != 0 {
		t.Fatalf("stop picker: %d %s", r.code, r.stderr)
	}
	if opts := p.options["Which deployment do you want to stop?"]; len(opts) != 1 || opts[0].Value != "alpha" {
		t.Fatalf("stop options: %v", opts)
	}

	// Declining the confirmation keeps the deployment.
	p = &fakePrompter{t: t, answers: map[string]string{"Which deployment do you want to destroy?": "beta"}}
	if r := h.interactive(p, "destroy"); r.code != ExitError || !strings.Contains(r.stderr, "not destroyed") {
		t.Fatalf("declined destroy: %d %s", r.code, r.stderr)
	}
	if d, _ := h.server.Controller.Deployment(t.Context(), "beta"); d.State == domain.StateDestroyed {
		t.Fatal("destroyed despite declining")
	}
	p = &fakePrompter{t: t, answers: map[string]string{"Destroy beta?": "yes"}}
	if r := h.interactive(p, "destroy", "beta"); r.code != 0 || !slices.Contains(p.asked, "Destroy beta?") {
		t.Fatalf("confirmed destroy: %d asked %v %s", r.code, p.asked, r.stderr)
	}

	p = &fakePrompter{t: t, answers: map[string]string{"Extend alpha by how long?": "14400"}}
	if r := h.interactive(p, "extend", "alpha"); r.code != 0 || !strings.Contains(r.stdout, "now expires") {
		t.Fatalf("extend prompt: %d %s %s", r.code, r.stdout, r.stderr)
	}
}

func TestRichOutput(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "design/a", "--name", "design-a")
	r := h.runEnv(func(e *Env) { e.Terminal, e.Width = true, 60 }, "inspect", "design-a")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "\n  ╭─ ● design-a  running ─") {
		t.Fatalf("card:\n%s", r.stdout)
	}
	for _, want := range []string{"1d left", "Branch    design/a @ ", "Project   shop"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("card has no %q:\n%s", want, r.stdout)
		}
	}
	for line := range strings.Lines(r.stdout) {
		if w := lipgloss.Width(line); w > 60 {
			t.Fatalf("line of %d columns on a terminal of 60:\n%s", w, r.stdout)
		}
	}
	// A list takes one line per deployment, or two where the URL doesn't fit.
	r = h.runEnv(func(e *Env) { e.Terminal, e.Width = true, 200 }, "list")
	if lines := strings.Split(strings.TrimSpace(r.stdout), "\n"); len(lines) != 1 || !strings.HasPrefix(lines[0], "●  design-a   design/a   ━") || !strings.HasSuffix(lines[0], "https://design-a.previews.test") {
		t.Fatalf("list:\n%s", r.stdout)
	}
	r = h.runEnv(func(e *Env) { e.Terminal, e.Width = true, 60 }, "list")
	if lines := strings.Split(strings.TrimSpace(r.stdout), "\n"); len(lines) != 2 || strings.TrimSpace(lines[1]) != "https://design-a.previews.test" {
		t.Fatalf("narrow list:\n%s", r.stdout)
	}
	// JSON stays plain even at a terminal.
	r = h.runEnv(func(e *Env) { e.Terminal = true }, "inspect", "design-a", "--json")
	if strings.Contains(r.stdout, "╭") || !strings.HasPrefix(r.stdout, "{") {
		t.Fatalf("json:\n%s", r.stdout)
	}
}

func TestSuggestions(t *testing.T) {
	if got := suggestName("shop", strings.Repeat("x", 80), map[string]bool{}); len(got) > 63 {
		t.Fatalf("long suggestion: %d", len(got))
	}
	taken := map[string]bool{"shop-main": true, "shop-main-2": true}
	if got := suggestName("shop", "main", taken); got != "shop-main-3" {
		t.Fatalf("suggestion: %s", got)
	}
	opts, def := lifetimeOptions(domain.DeploymentsStatus{DefaultTTL: 7200, MaxTTL: 86400})
	want := []termui.Option{
		{Label: "1 hour", Value: "3600", Tick: "1h"}, {Label: "2 hours", Detail: "default", Value: "7200", Tick: "2h"},
		{Label: "4 hours", Value: "14400", Tick: "4h"}, {Label: "1 day", Detail: "maximum", Value: "86400", Tick: "1d"},
	}
	if def != "7200" || !slices.Equal(opts, want) {
		t.Fatalf("lifetime options: %+v %s", opts, def)
	}
	// Longer lifetimes are offered when the server allows them.
	opts, _ = lifetimeOptions(domain.DeploymentsStatus{DefaultTTL: 86400, MaxTTL: 30 * 86400})
	if labels := fmt.Sprint(opts); !strings.Contains(labels, "1 day 86400 default") || !strings.Contains(labels, "2 weeks") || !strings.Contains(labels, "30 days 2592000 maximum") {
		t.Fatalf("30-day options: %v", opts)
	}
	if got := durationLabel(45 * 24 * time.Hour); got != "45 days" {
		t.Fatal(got)
	}
}

func TestCompletion(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	h.ok("deploy", "shop", "--ref", "main", "--name", "beta")
	h.ok("stop", "beta")
	r := h.ok("__complete", "stop", "")
	if !strings.Contains(r.stdout, "alpha\trunning · main") || strings.Contains(r.stdout, "beta") {
		t.Fatalf("stop completions:\n%s", r.stdout)
	}
	if r := h.ok("__complete", "deploy", ""); !strings.Contains(r.stdout, "shop\thttps://github.com/acme/shop.git") {
		t.Fatalf("project completions:\n%s", r.stdout)
	}
	if r := h.ok("__complete", "token", "create", "x", "--role", ""); !strings.Contains(r.stdout, "deployer") {
		t.Fatalf("role completions:\n%s", r.stdout)
	}
	if r := h.ok("completion", "zsh"); !strings.Contains(r.stdout, "#compdef deployer") {
		t.Fatal("no zsh completion script")
	}
}

// live runs a command with its live view, as at a terminal.
func (h *harness) live(args ...string) result {
	h.t.Helper()
	return h.runEnv(func(e *Env) {
		e.Interactive, e.Terminal, e.Animate, e.Still = true, true, true, true
		e.Environ, e.Width = []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=1"}, 80
	}, args...)
}

// unwrapped is what a screen says, without colors and wherever its lines break.
// Panels wrap at the width of the terminal, so a temporary folder with a longer
// or shorter path moves the breaks.
func unwrapped(screen string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(ansi.Strip(screen), "│", " ")), " ")
}

func TestLiveProgress(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")

	// The live view ends as the result, so stdout has nothing to add.
	r := h.live("deploy", "shop", "--ref", "main", "--name", "alpha", "-y")
	screen := ansi.Strip(r.stderr)
	for _, want := range []string{"●  Branch     main", "├──╮", "alpha is live", "https://alpha.previews.test", "After you push, run deployer update"} {
		if !strings.Contains(screen, want) {
			t.Errorf("deploy does not show %q:\n%s", want, screen)
		}
	}
	if r.code != 0 || r.stdout != "" {
		t.Errorf("deploy: %d %q", r.code, r.stdout)
	}
	if r := h.live("stop", "alpha"); r.code != 0 || !strings.Contains(ansi.Strip(r.stderr), "alpha stopped") {
		t.Errorf("stop: %d\n%s", r.code, ansi.Strip(r.stderr))
	}

	// With stdout elsewhere, the result goes there as it always did.
	r = h.runEnv(func(e *Env) { e.Interactive, e.Animate, e.Still = true, true, true }, "start", "alpha")
	if r.code != 0 || r.stdout != "✓ alpha is running\n" {
		t.Errorf("start: %d %q", r.code, r.stdout)
	}

	// A failure is on screen once, with the exit code it always had.
	h.server.Source.SetRecipe("version: 1\nsource:\n  dockerfile: Missing\n")
	r = h.live("deploy", "shop", "--ref", "main", "--name", "beta", "-y")
	screen = ansi.Strip(r.stderr)
	if r.code != ExitError || strings.Count(screen, "beta failed") != 1 || !strings.Contains(screen, "run deployer update beta") || strings.Contains(screen, "Error") {
		t.Errorf("failed deploy: %d\n%s", r.code, screen)
	}

	// Giving up waiting is not a failure, and says how to come back.
	r = h.live("update", "alpha", "--timeout", "1ns")
	if screen := ansi.Strip(r.stderr); r.code != ExitWaitTimeout || !strings.Contains(screen, "○  Stopped waiting") || !strings.Contains(screen, "deployer operation wait op_") {
		t.Errorf("short wait: %d\n%s", r.code, screen)
	}
}

func TestQuietAndPipedStayPlain(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	r := h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	if strings.ContainsAny(r.stdout+r.stderr, "\x1b│├●╭") || !strings.HasPrefix(r.stdout, "✓ alpha is live at https://alpha.previews.test\n") {
		t.Errorf("piped deploy:\n%s%s", r.stdout, r.stderr)
	}
	if r := h.live("list", "--json"); !strings.HasPrefix(r.stdout, "[") || strings.Contains(r.stdout+r.stderr, "\x1b") {
		t.Errorf("json:\n%s%s", r.stdout, r.stderr)
	}
	if r := h.live("stop", "alpha", "--quiet"); r.code != 0 || r.stderr != "" {
		t.Errorf("quiet stop: %d %q", r.code, r.stderr)
	}
}

func TestHints(t *testing.T) {
	st := termui.Style{Enabled: true}
	for text, commands := range map[string][]string{
		"see your deployments with: deployer list":                               {"deployer list"},
		"run deployer deploy inside a clone of the repository":                   {"deployer deploy"},
		"see its output with deployer logs a, then deployer start a":             {"deployer logs a", "deployer start a"},
		"an administrator upgrades it by running deployer upgrade on the server": {"deployer upgrade"},
		"run: sudo deployer upgrade":                                             {"sudo deployer upgrade"},
		"choose another --name, or destroy the existing deployment":              nil,
	} {
		got := hint(st, text)
		if plain := ansi.Strip(got); plain != upperFirst(text) {
			t.Errorf("%q became %q", text, plain)
		}
		for _, c := range commands {
			if !strings.Contains(got, st.Signal(c)) {
				t.Errorf("%q does not stand out in %q", c, got)
			}
		}
	}
}

func TestBuildProgress(t *testing.T) {
	var b buildProgress
	out := b.read("#1 [internal] load build definition\n#5 [build 1/4] FROM node\n#5 CACHED\n#6 [build 2/4] RUN npm ci\n#6 1.204 added 312 packages\n#6 DONE 2.1s\n")
	if want := "[build 1/4] FROM node\nCACHED\n[build 2/4] RUN npm ci\nadded 312 packages\n"; out != want {
		t.Errorf("read %q, want %q", out, want)
	}
	text, before := b.detail()
	if text != "step 2 of 4" || before <= 0 || before >= 1 {
		t.Errorf("after two steps: %s, %.2f", text, before)
	}
	// Another stage adds steps; the share never goes back.
	b.read("#9 [stage-1 1/9] COPY . .\n")
	if text, part := b.detail(); text != "step 3 of 13" || part < before {
		t.Errorf("with a second stage: %s, %.2f after %.2f", text, part, before)
	}
}

func TestNarrowList(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "feature/gift-cards", "--name", "shop-feature-gift-cards")
	h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	h.ok("stop", "alpha")
	for width, want := range map[int][]string{
		140: {"feature/gift-cards", "━", "https://"},
		80:  {"feature/gift-cards", "━"},
		64:  {"feature/gift-cards", "stopped"},
		40:  {"shop-feature-gift"},
	} {
		r := h.runEnv(func(e *Env) { e.Terminal, e.Width = true, width }, "list")
		for line := range strings.Lines(r.stdout) {
			if got := termui.Width(strings.TrimSuffix(line, "\n")); got > width {
				t.Errorf("at %d: %d columns: %s", width, got, ansi.Strip(line))
			}
		}
		for _, w := range want {
			if !strings.Contains(r.stdout, w) {
				t.Errorf("at %d, %q is missing:\n%s", width, w, r.stdout)
			}
		}
		if width == 64 && strings.Contains(r.stdout, "━") {
			t.Errorf("at 64, there is no room for bars:\n%s", r.stdout)
		}
	}
}
