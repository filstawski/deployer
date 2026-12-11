package termui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Hero is the emblem with a few lines of text next to it, for a first
// impression and for the top of a help page. Where width columns are too few
// for both, the text is below.
func (s Style) Hero(rows int, text []string, width int) []string {
	return hero(s, rows, text, width, 1, 1, 1)
}

func hero(s Style, rows int, text []string, width int, drawn, pop, shown float64) []string {
	picture := Emblem{Rows: rows, Logo: true, Drawn: drawn, Pop: pop}.Lines(s, time.Time{})
	if picture == nil {
		picture = s.Text(Running, time.Time{})
	}
	const indent, gap = 2, 4
	wide := indent + Width(picture[0]) + gap
	stacked := false
	for _, line := range text {
		stacked = stacked || width > 0 && wide+Width(line) > width
	}
	if stacked {
		var wrapped []string
		for _, line := range text {
			wrapped = append(wrapped, Wrap(line, max(width-indent, 1))...)
		}
		text = wrapped
	}
	if shown < 1 {
		faded := make([]string, len(text))
		for i, line := range text {
			// Lines follow each other.
			at := clamp(shown*(1+0.18*float64(len(text))) - 0.18*float64(i))
			if at > 0.95 {
				faded[i] = line
			} else {
				faded[i] = s.Fade(at).Quiet(Plain(line))
			}
		}
		text = faded
	}
	var lines []string
	if stacked {
		lines = append(append(picture, ""), text...)
	} else {
		lines = beside(picture, text, 0, gap)
	}
	for i := range lines {
		lines[i] = strings.Repeat(" ", indent) + lines[i]
	}
	return lines
}

// Greet draws the emblem line by line, with its dot arriving last, next to
// text. Any key skips to the end.
func (t Terminal) Greet(ctx context.Context, rows int, text ...string) error {
	g := &greeting{s: t.Style, still: t.Still, rows: rows, text: text, began: time.Now()}
	g.now = g.began
	return t.Run(ctx, g)
}

type greeting struct {
	s          Style
	still      bool
	rows       int
	text       []string
	clock      Clock
	began, now time.Time
	width      int
}

const greets = 1100 * time.Millisecond

// Init implements tea.Model.
func (g *greeting) Init() tea.Cmd { return g.clock.Next(Frame) }

// Update implements tea.Model.
func (g *greeting) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		g.still = true
	case tea.WindowSizeMsg:
		g.width, _ = Size(msg)
	case FrameMsg:
		if !g.clock.Arrived(msg) {
			return g, nil
		}
		g.now = msg.At
		if g.still || g.now.Sub(g.began) > greets {
			g.still = true
			return g, tea.Quit
		}
		return g, g.clock.Next(Frame)
	}
	return g, nil
}

// View implements tea.Model.
func (g *greeting) View() tea.View {
	at := func(delay, d time.Duration) float64 {
		if g.still {
			return 1
		}
		if g.now.Sub(g.began) < delay {
			return 0
		}
		return Progress(g.began.Add(delay), g.now, d)
	}
	lines := hero(g.s, g.rows, g.text, g.width, at(0, 700*time.Millisecond), at(600*time.Millisecond, 350*time.Millisecond), at(250*time.Millisecond, 800*time.Millisecond))
	if g.width > 0 {
		for i := range lines {
			lines[i] = Fit(lines[i], g.width)
		}
	}
	return screen(lines)
}
