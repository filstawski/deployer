package termui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasb-eyer/go-colorful"
)

var (
	dark  = Style{Enabled: true, Theme: Brand(color.RGBA{0x0b, 0x1a, 0x1e, 0xff})}
	basic = Style{Enabled: true} // 16 colors.
	plain = Style{}
	noon  = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
)

func text(lines []string) string { return Plain(strings.Join(lines, "\n")) }

func TestColorsAreReadable(t *testing.T) {
	for _, bg := range []string{"#000000", "#0b1a1e", "#002b36", "#282c34", "#777777", "#c0c0c0", "#fdf6e3", "#ffffff"} {
		c, _ := colorful.Hex(bg)
		theme := Brand(c)
		for _, r := range []Role{Ink, Signal, Live, Time, Trouble, Quiet} {
			if got := contrast(theme.solid(r), c); got < minContrast {
				t.Errorf("role %d on %s has a contrast of %.1f", r, bg, got)
			}
		}
	}
	if (Theme{}).Mixes() || (Theme{}).Color(Ink) != nil {
		t.Error("the zero theme must leave the reader's colors alone")
	}
}

func TestPlainStyleChangesNothing(t *testing.T) {
	for _, got := range []string{plain.Bold("x"), plain.Good("x"), plain.Link("x"), plain.URL("x"), plain.Fade(0.2).Quiet("x"), plain.Band("x", 9, 1)} {
		if got != "x" {
			t.Errorf("got %q", got)
		}
	}
	if plain.Bar(10, 0.5, Live) != "" || (Emblem{Rows: 6, Drawn: 1}).Lines(plain, noon) != nil {
		t.Error("pictures don't belong in plain output")
	}
}

func TestGlideArrivesWithoutOvershoot(t *testing.T) {
	g := NewGlide(0)
	g.To(10)
	now, last := noon, 0.0
	for frames := 0; !g.Resting(); frames++ {
		now = now.Add(Frame)
		at := g.Step(now)
		if at < last || at > 10 {
			t.Fatalf("frame %d went from %.2f to %.2f", frames, last, at)
		}
		if frames == 3 { // Steered while moving, it bends instead of jumping.
			g.To(4)
			if g.At() != at {
				t.Fatal("a new target moved it at once")
			}
			break
		}
		last = at
	}
	for range 60 {
		now = now.Add(Frame)
		g.Step(now)
	}
	if !g.Resting() || g.At() != 4 {
		t.Fatalf("came to rest at %.2f", g.At())
	}
}

func TestBar(t *testing.T) {
	for _, s := range []Style{dark, basic} {
		for v := -0.2; v <= 1.2; v += 0.05 {
			if bar := s.Bar(17, v, Live); Width(bar) != 17 {
				t.Fatalf("a bar at %.2f is %d wide: %q", v, Width(bar), Plain(bar))
			}
		}
	}
	// Without mixing, weight tells what is full.
	if got := Plain(basic.Bar(10, 0.46, Live)); got != "━━━━╾─────" {
		t.Errorf("got %s", got)
	}
	if Width(dark.Sweep(17, 1.3)) != 17 {
		t.Error("a sweep must be as wide as its bar")
	}
}

func TestRail(t *testing.T) {
	r := NewRail(plain, false)
	r.Node("●", "Branch    design/a")
	r.Fork()
	r.Node("●", "Built")
	r.Busy("⣾", "Starting")
	r.Text("")
	card := Card{Dot: "●", Title: "design-a", Lines: []string{"https://design-a.example.com"}, Joined: true}
	r.Card(card.Render(plain, 60))
	r.Merge()
	r.Node("●", "Next")
	want := `  ●  Branch    design/a
  ├──╮
  │  ●  Built
  │  ⣾  Starting
  │  │
  │  ├─ ● design-a ───────────────────╮
  │  │                                │
  │  │  https://design-a.example.com  │
  │  │                                │
  │  ╰────────────────────────────────╯
  ●  Next`
	if got := strings.Join(r.Lines(), "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCard(t *testing.T) {
	c := Card{
		Dot: dark.Dot(Running, noon), Title: dark.Bold("design-a is live"), Side: Emblem{Rows: 6, Dot: Running, Life: 1, Drawn: 1, Pop: 1}.Lines(dark, noon),
		Lines: []string{dark.URL("https://design-a.example.com")}, Meter: &Meter{Value: 0.7, Fill: Live, Left: "18h left", Right: "until tomorrow"},
		Fields: [][2]string{{"Branch", "design/a"}, {"Empty", ""}, {"Long label", strings.Repeat("word ", 30)}}, Notes: []string{"a note"},
	}
	for _, width := range []int{0, 30, 40, 60, 80, 120} {
		lines := c.Render(dark, width)
		for _, l := range lines {
			if Width(l) != Width(lines[0]) {
				t.Fatalf("ragged at %d:\n%s", width, text(lines))
			}
		}
		if width > 0 && Width(lines[0]) > width {
			t.Errorf("%d wide, asked for %d", Width(lines[0]), width)
		}
		if strings.Contains(text(lines), "Empty") {
			t.Error("empty field shown")
		}
		// While it opens, a card always has its bottom edge and only grows.
		before := 0
		for at := 0.05; at <= 1; at += 0.05 {
			part := Unroll(lines, at)
			if len(part) < before || part[len(part)-1] != lines[len(lines)-1] {
				t.Fatalf("at %.2f: %d lines after %d", at, len(part), before)
			}
			before = len(part)
		}
	}
}

func TestPaneKeepsItsSize(t *testing.T) {
	p := Pane{Title: "design-a", Entry: 3, Lines: []string{"one", strings.Repeat("long ", 40), "three", "four", "five", "six"}}
	for _, size := range [][2]int{{40, 8}, {30, 5}, {90, 30}} {
		lines := p.Render(plain, size[0], size[1])
		if len(lines) != size[1] {
			t.Fatalf("%d lines, want %d", len(lines), size[1])
		}
		for i, l := range lines {
			if Width(l) != size[0] {
				t.Errorf("line %d is %d wide, want %d: %s", i, Width(l), size[0], l)
			}
		}
		if !strings.HasPrefix(lines[3], "┤") {
			t.Errorf("no entry on row 3: %s", lines[3])
		}
	}
}

func TestEmblem(t *testing.T) {
	for _, rows := range []int{6, 9} {
		lines := Emblem{Rows: rows, Dot: Failed, Drawn: 1, Pop: 1}.Lines(dark, noon)
		if len(lines) != rows {
			t.Fatalf("%d lines, want %d", len(lines), rows)
		}
		for _, l := range lines {
			if Width(l) != 2*rows {
				t.Fatalf("%d columns, want %d", Width(l), 2*rows)
			}
		}
	}
	draw := func(d Dot) string {
		return strings.Join(Emblem{Rows: 6, Dot: d, Life: 1, Drawn: 1, Pop: 1}.Lines(dark, noon), "\n")
	}
	seen := map[string]Dot{}
	for _, d := range []Dot{Busy, Running, Stopped, Expired, Failed} {
		if other, ok := seen[draw(d)]; ok {
			t.Errorf("states %d and %d look the same", d, other)
		}
		seen[draw(d)] = d
	}
	if (Emblem{Rows: 6, Drawn: 1}).Lines(basic, noon) != nil {
		t.Error("16 colors are not enough to draw it")
	}
}

func TestTail(t *testing.T) {
	var tail Tail
	tail.Add("one\r\n\x1b[32mtwo\x1b[0m\n 10%\r 50%\r100%\nunfin")
	tail.Step()
	if got := text(tail.Lines(plain, 9, 80)); got != "one" {
		t.Fatalf("the first frame shows %q", got)
	}
	tail.Add("ished\n")
	tail.Flush()
	if got := text(tail.Lines(plain, 9, 80)); got != "one\ntwo\n100%\nunfinished" {
		t.Fatalf("got %q", got)
	}
	if got := text(tail.Lines(plain, 2, 5)); got != "100%\nunfi…" {
		t.Fatalf("the end is %q", got)
	}
	for i := range 1000 {
		tail.Add(fmt.Sprintln("line", i))
	}
	for range 60 {
		tail.Step()
	}
	if tail.Moving() || tail.Len() > tailKeeps {
		t.Fatalf("after two seconds, %d of %d lines still wait", len(tail.waiting), tail.Len())
	}
}

// play sends keys to a form and lets every motion come to rest between them.
func play(t *testing.T, f *Form, keys ...string) {
	t.Helper()
	f.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, k := range keys {
		f.Update(press(k))
		before := len(f.Lines())
		for range 30 {
			f.frame(f.now.Add(Frame))
			lines := f.Lines()
			for _, l := range lines {
				if Width(l) > 80 {
					t.Fatalf("after %q, a line is %d wide:\n%s", k, Width(l), text(lines))
				}
			}
			if step := len(lines) - before; step > 6 || step < -6 {
				t.Fatalf("after %q, the form jumped by %d lines:\n%s", k, step, text(lines))
			}
			before = len(lines)
		}
	}
}

func press(key string) tea.KeyPressMsg {
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "tab": tea.KeyTab, "backspace": tea.KeyBackspace}
	if key == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if code, ok := codes[key]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(key)[0], Text: key}
}

func TestForm(t *testing.T) {
	branch, name, life, sure := "main", "", "2", "no"
	var branches []Option
	for _, b := range []string{"main", "design/a", "design/b", "docs", "fix/1", "fix/2", "fix/3", "fix/4", "fix/5"} {
		branches = append(branches, Option{Label: b, Value: b})
	}
	f := NewForm(dark, false,
		Field{Title: "Branch", Description: "Pushed branches", Options: branches, Value: &branch},
		Field{Title: "Name", Value: &name, Suggest: func() string { return "shop-" + branch }, Note: func(v string) string { return "https://" + v },
			Validate: func(v string) error {
				if strings.Contains(v, " ") {
					return errors.New("no spaces")
				}
				return nil
			}},
		Field{Title: "Lifetime", Scale: true, Value: &life, Options: []Option{{Label: "1 hour", Value: "1", Tick: "1h"}, {Label: "1 day", Value: "2", Tick: "1d"}, {Label: "3 days", Value: "3", Tick: "3d"}}},
		Field{Title: "Sure?", Buttons: true, Danger: true, Value: &sure, Options: []Option{{Label: "No", Value: "no"}, {Label: "Yes", Value: "yes"}}},
	)
	play(t, f, "f", "i", "x", "down")
	if got := text(f.Lines()); !strings.Contains(got, "▌ fix/2") || strings.Contains(got, "design/a") {
		t.Fatalf("searching for fix:\n%s", got)
	}
	play(t, f, "backspace", "backspace", "backspace", "d", "enter")
	if branch != "design/a" || !strings.Contains(text(f.Lines()), "https://shop-design/a") {
		t.Fatalf("picked %s:\n%s", branch, text(f.Lines()))
	}
	play(t, f, "a", " ", "b", "enter")
	if f.problem != "no spaces" || !strings.Contains(text(f.Lines()), "✕ no spaces") {
		t.Fatalf("accepted a bad name:\n%s", text(f.Lines()))
	}
	play(t, f, "backspace", "backspace", "backspace", "enter", "shift+tab", "enter")
	if name != "shop-design/a" {
		t.Fatalf("an empty answer became %q", name)
	}
	play(t, f, "right", "right", "enter", "right", "enter")
	if life != "3" || sure != "yes" || f.ending.IsZero() {
		t.Fatalf("answers: %s %s", life, sure)
	}
	want := `  ●  Branch     design/a
  ●  Name       shop-design/a
  ●  Lifetime   3 days
  ●  Sure?      Yes`
	if got := text(f.Lines()); got != want {
		t.Errorf("the answers read\n%s\nwant\n%s", got, want)
	}
}

func TestAskInATerminal(t *testing.T) {
	// The whole way through a real program: bytes in, bytes out.
	for _, c := range []struct {
		keys string
		want string
		err  error
	}{{"\r", "a", nil}, {"\x1b[B\r", "b", nil}, {"\x03", "", ErrCancelled}} {
		keys, typed := io.Pipe()
		go func() {
			time.Sleep(50 * time.Millisecond)
			typed.Write([]byte(c.keys))
		}()
		var out strings.Builder
		answer := "a"
		term := Terminal{In: keys, Out: &out, Environ: []string{"TERM=xterm-256color"}, Style: dark, Still: true}
		err := term.Ask(t.Context(), Field{Title: "Which?", Options: []Option{{Label: "A", Value: "a"}, {Label: "B", Value: "b"}}, Value: &answer})
		if !errors.Is(err, c.err) || err == nil && answer != c.want {
			t.Errorf("%q: answered %s, %v", c.keys, answer, err)
		}
		if !strings.Contains(Plain(out.String()), "Which?") {
			t.Errorf("%q: nothing was asked", c.keys)
		}
		if at := strings.LastIndex(out.String(), "\x1b[?25"); at < 0 || out.String()[at:at+6] != "\x1b[?25h" {
			t.Errorf("%q: the cursor stays hidden", c.keys)
		}
	}
}

// settled advances a work view by a number of seconds.
func settled(m *work, seconds float64) {
	for range int(seconds * 30) {
		m.frame(m.now.Add(Frame))
	}
}

func newWork(s Style, o WorkOptions) *work {
	return &work{s: s, o: o, now: noon, began: noon, width: 80, height: 40, pressed: make(chan string, 8)}
}

func TestWork(t *testing.T) {
	m := newWork(dark, WorkOptions{Branch: true, Keys: []Key{LogKey}})
	m.begin("build", "Building main", "Built main")
	m.tail.Add("one\ntwo\nthree\nfour\nfive\n")
	settled(m, 4)
	if got := text(m.draw()); !strings.Contains(got, "Building main") || !strings.Contains(got, "│  five") || strings.Contains(got, "one") || !strings.Contains(got, "l log") {
		t.Fatalf("while building:\n%s", got)
	}
	m.press("l")
	settled(m, 1)
	if got := text(m.draw()); !strings.Contains(got, "one") {
		t.Fatalf("the log did not grow:\n%s", got)
	}
	m.begin("start", "Starting", "Healthy")
	settled(m, 2)
	card := Card{Title: "main is live", Lines: []string{"https://main.example.com"}, Meter: &Meter{Value: 1, Fill: Live}}
	m.finish(Outcome{Card: &card, Emblem: &Emblem{Rows: 6, Dot: Running, Life: 1}, Next: "Run deployer update"})
	// The end only adds lines, once the keys and the log have gone.
	lowest := 0
	for range 40 {
		m.frame(m.now.Add(Frame))
		n := len(m.draw())
		if m.now.Sub(m.endedAt) > cardDelay && n < lowest {
			t.Fatalf("%d ms after the end, %d lines became %d", m.now.Sub(m.endedAt).Milliseconds(), lowest, n)
		}
		lowest = n
	}
	settled(m, 1)
	got := text(m.draw())
	for _, want := range []string{"●  Built main", "5.0s", "●  Healthy", "├─ main is live ─", "https://main.example.com", "  ●  Run deployer update"} {
		if !strings.Contains(got, want) {
			t.Errorf("the result has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "l log") {
		t.Error("keys stay after the end")
	}
}

func TestWorkFails(t *testing.T) {
	m := newWork(basic, WorkOptions{Branch: true})
	m.begin("build", "Building main", "Built main")
	m.tail.Add("compiling\nerror: no\n")
	settled(m, 1)
	card := Card{Title: "main failed", Lines: []string{"the build failed"}}
	m.finish(Outcome{Dot: Failed, Card: &card, KeepLog: true})
	settled(m, 2)
	got := text(m.draw())
	if !strings.Contains(got, "✕  Building main") || !strings.Contains(got, "error: no") || !strings.Contains(got, "main failed") || strings.Contains(got, "Built") {
		t.Fatalf("a failure reads\n%s", got)
	}
}

func TestWorkOfOneStep(t *testing.T) {
	m := newWork(dark, WorkOptions{})
	m.begin("", "Stopping design-a", "")
	settled(m, 1)
	m.finish(Outcome{Dot: Stopped, Text: "design-a stopped"})
	settled(m, 1)
	if got := text(m.draw()); !strings.HasPrefix(got, "  ○  design-a stopped") || strings.Contains(got, "\n") {
		t.Fatalf("got\n%s", got)
	}
	// A step without an end of its own leaves no trace.
	m = newWork(dark, WorkOptions{})
	m.begin("", "Connecting", "")
	settled(m, 1)
	m.begin("load", "Loading", "Loaded")
	if len(m.steps) != 1 || !m.steps[0].start.Equal(noon) {
		t.Fatalf("steps: %+v", m.steps)
	}
}

func TestWorkTallerThanTheScreen(t *testing.T) {
	m := newWork(dark, WorkOptions{Branch: true})
	m.height = 10
	m.begin("build", "Building", "Built")
	card := Card{Title: "live", Lines: strings.Split(strings.Repeat("line\n", 12), "\n")}
	m.finish(Outcome{Card: &card, Next: "Next"})
	settled(m, 2)
	all := append(m.draw(), m.overflow...)
	if len(m.draw()) >= m.height || !strings.Contains(text(all), "╰") || !strings.Contains(text(all), "Next") {
		t.Fatalf("on screen %d, printed %d:\n%s", len(m.draw()), len(m.overflow), text(all))
	}
}

func TestWorkInATerminal(t *testing.T) {
	var out strings.Builder
	keys, _ := io.Pipe()
	term := Terminal{In: keys, Out: &out, Environ: []string{"TERM=xterm-256color"}, Style: dark}
	ctx, cancel := context.WithCancel(t.Context())
	w := term.Work(ctx, WorkOptions{})
	w.Step("", "Stopping", "")
	cancel() // An interrupted wait still shows how it ended.
	w.Finish(Outcome{Dot: Stopped, Text: "Stopped waiting"})
	if got := text(w.model.draw()); !strings.Contains(got, "○  Stopped waiting") {
		t.Fatalf("got %q", got)
	}
}

func TestKeyLines(t *testing.T) {
	keys := []Key{{"enter", "open"}, {"u", "update"}, {"s", "stop"}, {"x", "destroy"}}
	for _, width := range []int{0, 12, 24, 80} {
		lines := dark.KeyLines(width, keys...)
		if got := strings.Join(strings.Fields(text(lines)), " "); got != "enter open u update s stop x destroy" {
			t.Errorf("at %d: %q", width, got)
		}
		for _, l := range lines {
			if width > 0 && Width(l) > width {
				t.Errorf("%d columns at %d", Width(l), width)
			}
		}
	}
}

func TestClockIgnoresOtherFrames(t *testing.T) {
	var a, b Clock
	first := a.Next(time.Microsecond)().(FrameMsg)
	if b.Next(time.Microsecond); b.Arrived(first) {
		t.Error("a frame of another clock arrived")
	}
	if a.Next(time.Hour) != nil && !a.Arrived(first) {
		t.Error("its own frame did not arrive")
	}
}

// On a narrow terminal, text moves below the emblem and is wrapped, not cut.
func TestHeroStacks(t *testing.T) {
	text := []string{"Welcome to Deployer", "A branch, a URL, an end date."}
	s := Style{Enabled: true, Theme: Brand(color.RGBA{0x0b, 0x1a, 0x1e, 0xff})}
	wide, narrow := s.Hero(9, text, 80), s.Hero(9, text, 30)
	if len(wide) != 9 || len(narrow) <= 10 {
		t.Errorf("%d lines side by side, %d below each other", len(wide), len(narrow))
	}
	for _, l := range narrow {
		if Width(l) > 30 {
			t.Errorf("%d columns: %s", Width(l), Plain(l))
		}
	}
	if got := strings.Join(strings.Fields(Plain(strings.Join(narrow[10:], " "))), " "); got != strings.Join(text, " ") {
		t.Errorf("the text became %q", got)
	}
}

func TestLongQuestionWraps(t *testing.T) {
	answer := "no"
	f := NewForm(Style{Enabled: true}, true, Field{
		Title: "Destroy a-preview-with-a-rather-long-name?", Description: "This can't be undone.", Buttons: true, Danger: true, Value: &answer,
		Options: []Option{{Label: "Keep it", Value: "no"}, {Label: "Destroy", Value: "yes", Answer: "a-preview"}},
	})
	f.Embed(30)
	lines := f.Lines()
	all := strings.Join(strings.Fields(Plain(strings.Join(lines, " "))), " ")
	for _, want := range []string{"rather-", "long-name?", "undone.", "Destroy"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q is missing:\n%s", want, text(lines))
		}
	}
	for _, l := range lines {
		if Width(l) > 30 {
			t.Errorf("%d columns: %s", Width(l), Plain(l))
		}
	}
	f.Update(press("right"))
	f.Update(press("enter"))
	if got := Plain(strings.Join(f.Lines(), "\n")); answer != "yes" || !strings.Contains(got, "a-preview") {
		t.Errorf("answered %q, shown as:\n%s", answer, got)
	}
}

// The dangerous color belongs to the dangerous button, also on the way there.
func TestDangerColorsItsButton(t *testing.T) {
	answer := "no"
	s := Style{Enabled: true, Theme: Brand(color.RGBA{0x0b, 0x1a, 0x1e, 0xff})}
	b := newQuestion(Field{Buttons: true, Danger: true, Value: &answer, Options: []Option{{Label: "Keep", Value: "no"}, {Label: "Drop", Value: "yes"}}}).(*buttons)
	now := time.Now()
	before, _ := b.lines(s, 40, now)
	b.update(press("right"))
	if after, _ := b.lines(s, 40, now); after[0] != before[0] {
		t.Error("the color changes before the highlight moves")
	}
}

func TestLongFactsStayBelowTheirBeginning(t *testing.T) {
	r := NewRail(Style{Enabled: true}, false)
	r.Fact("●", "Address", "https://shop-feature-gift-cards.previews.example.com", 0, 48)
	r.Fact("●", "Name", "shop", 0, 48)
	got := Plain(strings.Join(r.Lines(), "\n"))
	want := "  ●  Address    https://shop-feature-gift-\n  │             cards.previews.example.com\n  ●  Name       shop"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWorkNamesItsStepFirst(t *testing.T) {
	for width, want := range map[int]string{80: "step 4 of 6", 46: "Building feature/gift-cards", 30: "Building fea"} {
		m := &work{s: Style{Enabled: true}, still: true, now: time.Now(), width: width, height: 20}
		m.begin("build", "Building feature/gift-cards", "Built")
		m.detail, m.part = "step 4 of 6", NewGlide(0.5)
		if got := Plain(strings.Join(m.draw(), "\n")); !strings.Contains(got, want) {
			t.Errorf("at %d, %q is missing: %s", width, want, got)
		}
	}
}
