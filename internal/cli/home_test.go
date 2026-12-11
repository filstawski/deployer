package cli

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// dashboard runs the dashboard's model against a real server, without a
// terminal.
type dashboard struct {
	t    *testing.T
	h    *homeView
	msgs chan tea.Msg
	quit bool
}

func newDashboard(t *testing.T, h *harness) *dashboard {
	t.Helper()
	c, err := client.New(h.server.Server.URL, h.server.AdminToken, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := &app{env: Env{Now: time.Now, Getenv: func(string) string { return "" }, OpenBrowser: func(string) error { return nil }}}
	a.errs = termui.Style{Enabled: true}
	d := &dashboard{t: t, h: newHome(a, t.Context(), c), msgs: make(chan tea.Msg, 100)}
	d.h.calm = 200 * time.Millisecond
	d.do(d.h.Init())
	d.resize(100, 30)
	return d
}

func (d *dashboard) resize(width, height int) {
	_, cmd := d.h.Update(tea.WindowSizeMsg{Width: width, Height: height})
	d.do(cmd)
}

func (d *dashboard) do(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				d.do(c)
			}
			return
		}
		d.msgs <- msg
	}()
}

// until handles messages until the screen contains every text.
func (d *dashboard) until(texts ...string) string {
	d.t.Helper()
	late := time.After(10 * time.Second)
	for {
		screen := d.screen()
		missing := ""
		for _, text := range texts {
			if !strings.Contains(screen, text) {
				missing = text
			}
		}
		if missing == "" {
			return screen
		}
		select {
		case msg := <-d.msgs:
			if _, ok := msg.(tea.QuitMsg); ok {
				d.quit = true
				continue
			}
			_, cmd := d.h.Update(msg)
			d.do(cmd)
		case <-late:
			d.t.Fatalf("the screen never shows %q:\n%s", missing, screen)
		}
	}
}

// screen is what is drawn, which always fills the terminal exactly.
func (d *dashboard) screen() string {
	d.t.Helper()
	lines := d.h.draw()
	if len(lines) != d.h.height {
		d.t.Fatalf("%d lines on a terminal of %d:\n%s", len(lines), d.h.height, strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if termui.Width(l) > d.h.width {
			d.t.Fatalf("%d columns on a terminal of %d: %s", termui.Width(l), d.h.width, termui.Plain(l))
		}
	}
	return termui.Plain(strings.Join(lines, "\n"))
}

func (d *dashboard) press(keys ...string) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		if code, ok := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown, "right": tea.KeyRight}[k]; ok {
			msg = tea.KeyPressMsg{Code: code}
		}
		_, cmd := d.h.Update(msg)
		d.do(cmd)
	}
}

func TestDashboard(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	for _, name := range []string{"gamma", "beta", "alpha"} {
		h.ok("deploy", "shop", "--ref", "design/"+name, "--name", name, "--ttl", "4h")
	}
	d := newDashboard(t, h)
	d.until("previews.test", "alpha", "beta", "gamma", "3 of ", "├─ ● alpha  design/alpha", "https://alpha.previews.test", "4h left", "enter open")

	// Selecting another one shows its details, and its state decides what can
	// be done with it.
	d.press("down")
	d.until("├─ ● beta  design/beta", "s stop")
	d.press("s")
	d.until("stopping")
	d.until("├─ ○ beta", "beta is stopped", "Stopped", "s start")
	d.press("s")
	d.until("├─ ● beta", "beta is running", "s stop")

	// Extending asks in the pane.
	d.press("e")
	d.until("Extend beta by how long?", "←→ choose")
	d.press("esc")
	d.until("https://beta.previews.test", "enter open")
	d.press("e")
	d.until("Extend beta by how long?")
	d.press("enter")
	d.until("beta now ends", "  1d ")

	// Destroying needs a decision.
	d.press("x")
	d.until("Destroy beta?", "Keep it")
	d.press("enter")
	d.until("https://beta.previews.test")
	d.press("x")
	d.until("Destroy beta?")
	d.press("right", "enter")
	d.until("beta is gone")
	screen := d.until("2 of ", "├─ ● gamma")
	if strings.Contains(screen, "●  beta ") {
		t.Errorf("beta is still listed:\n%s", screen)
	}
	if got, err := h.server.Controller.Deployment(t.Context(), "beta"); err == nil && got.State != domain.StateDestroyed {
		t.Errorf("beta is %s", got.State)
	}

	// Finding narrows the list.
	d.press("/")
	d.until("Find", "esc show all")
	d.press("a", "l", "p")
	if screen := d.until("├─ ● alpha"); strings.Contains(screen, "gamma") {
		t.Errorf("gamma matches alp:\n%s", screen)
	}
	d.press("esc")
	d.until("gamma")

	// What changes elsewhere appears by itself.
	h.ok("deploy", "shop", "--ref", "main", "--name", "delta", "--ttl", "1h")
	d.until("delta", "3 of ")

	d.press("q")
	for !d.quit {
		if msg := <-d.msgs; msg == tea.Quit() {
			d.quit = true
		}
	}
}

// Answers come in any order, and after any pause.
func TestDashboardTiming(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	h.ok("deploy", "shop", "--ref", "main", "--name", "beta")
	d := newDashboard(t, h)
	d.until("├─ ● beta", "  alpha ")
	beta := d.h.row().d
	both := []domain.Deployment{beta, d.h.rows[1].d}

	// The list can say that a preview is gone before its task is confirmed.
	op := domain.Operation{ID: "op_1", Status: domain.OpSucceeded}
	d.h.tasks[beta.ID] = &homeTask{op: op, name: "beta", done: "gone"}
	d.h.received(homeData{number: 100, list: both[1:]})
	d.h.frame(time.Now().Add(time.Second))
	if d.h.byID(beta.ID) != nil {
		t.Fatal("beta is still there")
	}
	d.h.received(homeData{number: 101, list: both[1:], ops: map[string]domain.Operation{beta.ID: op}})
	if screen := d.screen(); !strings.Contains(screen, "beta is gone") {
		t.Errorf("the notice does not name beta:\n%s", screen)
	}

	// An older list that arrives late brings nothing back.
	d.h.received(homeData{number: 99, list: both})
	if d.h.byID(beta.ID) != nil {
		t.Error("an old answer brought beta back")
	}

	// After an hour without a frame, a notice still stays for its time.
	d.h.now = time.Now().Add(-time.Hour)
	d.press("c")
	d.h.frame(time.Now().Add(noticeStays / 2))
	if screen := d.screen(); !strings.Contains(screen, "Copied alpha") {
		t.Errorf("the notice is gone too soon:\n%s", screen)
	}
}

func TestDashboardFailures(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	h.ok("deploy", "shop", "--ref", "main", "--name", "alpha")
	d := newDashboard(t, h)
	d.until("├─ ● alpha")

	// A refusal is explained where it was asked for.
	h.server.Source.SetRecipe("version: 1\nsource:\n  dockerfile: Missing\n")
	h.server.Source.Push("main")
	d.press("u")
	d.until("updating")
	d.until("alpha could not be updated", "✕")

	// While the server is away, the last known state stays.
	h.server.Server.CloseClientConnections()
	h.server.Server.Close()
	d.until("Connection lost, trying again", "alpha")
}

func TestDashboardSizes(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.ok("project", "add", "shop", "--repo", "https://github.com/acme/shop")
	for i := range 6 {
		h.ok("deploy", "shop", "--ref", "a-rather-long-branch-name/with-parts", "--name", "a-rather-long-preview-name-"+string(rune('a'+i)))
	}
	d := newDashboard(t, h)
	d.until("-f  a-rather", "https://a-rather")
	for _, still := range []bool{false, true} {
		d.h.still = still
		for _, size := range [][2]int{{200, 60}, {130, 30}, {118, 20}, {100, 40}, {80, 24}, {60, 18}, {40, 12}, {20, 8}, {8, 3}} {
			d.resize(size[0], size[1])
			d.screen()
			d.press("x")
			d.screen()
			d.press("esc")
			d.press("l")
			d.screen()
			d.press("l")
		}
	}
	// Moving past the ends and beyond the screen keeps the selection visible.
	d.resize(100, 12)
	d.until("↑↓ choose")
	d.press("down", "down", "down", "down", "down", "down", "down")
	if screen := d.screen(); !strings.Contains(screen, "preview-name-a") {
		t.Errorf("the last one is not visible:\n%s", screen)
	}
}

func TestDashboardWithoutPreviews(t *testing.T) {
	d := newDashboard(t, newHarness(t))
	d.until("No previews yet", "Press n to deploy one", "n new preview")
	d.press("x", "down", "/", "e") // Nothing to do it with.
	d.screen()
	d.press("n")
	if !d.h.deploy {
		t.Error("n does not lead to the deploy form")
	}
}

func TestDashboardCannotConnect(t *testing.T) {
	h := newHarness(t)
	h.server.Server.Close()
	d := newDashboard(t, h)
	late := time.After(10 * time.Second)
	for d.h.err == nil {
		select {
		case msg := <-d.msgs:
			_, cmd := d.h.Update(msg)
			d.do(cmd)
		case <-late:
			t.Fatal("it keeps trying")
		}
	}
}

func TestBareCommand(t *testing.T) {
	h := newHarness(t)
	// Without a person at a terminal, it is the help it always was.
	for _, args := range [][]string{{}, {"--json"}} {
		if r := h.ok(args...); !strings.Contains(r.stdout, "Available Commands") && !strings.Contains(r.stdout, "Deployments:") {
			t.Errorf("deployer %v:\n%s", args, r.stdout)
		}
	}
	if r := h.run("", "nonsense"); r.code != ExitUsage || !strings.Contains(r.stderr, `unknown command "nonsense"`) {
		t.Errorf("unknown command: %d %s", r.code, r.stderr)
	}
	// For people, the help has a layout of its own that fits the terminal.
	for _, args := range [][]string{{"--help"}, {"deploy", "--help"}, {"token", "--help"}, {"extend", "--help"}} {
		r := h.runEnv(func(e *Env) { e.Terminal, e.Width = true, 70 }, args...)
		for line := range strings.Lines(r.stdout) {
			if termui.Width(line) > 70 {
				t.Errorf("deployer %v: %d columns: %s", args, termui.Width(line), line)
			}
		}
		if r.code != 0 || !strings.Contains(r.stdout, "  Everywhere\n") {
			t.Errorf("deployer %v: %d\n%s", args, r.code, r.stdout)
		}
	}
}
