package termui

import (
	"image/color"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func newQuestion(f Field) question {
	switch {
	case len(f.Options) == 0:
		return newEntry(f)
	case f.Buttons:
		return &buttons{pick: newPick(f), danger: f.Danger}
	case f.Scale:
		return &scale{pick: newPick(f)}
	default:
		c := &choice{pick: newPick(f), all: f.Options}
		c.searchable = len(f.Options) > choiceRows
		c.follow()
		return c
	}
}

// pick is a selection among options with a mark that glides to it.
type pick struct {
	options []Option
	at      int
	mark    Glide
}

func newPick(f Field) pick {
	p := pick{options: f.Options}
	for i, o := range f.Options {
		if o.Value == *f.Value {
			p.at = i
		}
	}
	p.mark = NewGlide(float64(p.at))
	return p
}

func (p *pick) move(by int) {
	if len(p.options) > 0 {
		p.at = min(max(p.at+by, 0), len(p.options)-1)
		p.mark.To(float64(p.at))
	}
}

func (p *pick) value() string {
	if len(p.options) == 0 {
		return ""
	}
	return p.options[p.at].Value
}

func (p *pick) step(now time.Time) bool { p.mark.Step(now); return !p.mark.Resting() }
func (p *pick) rest()                   { p.mark.Jump(float64(p.at)) }

// near is how much of the mark covers position i, from 0 to 1.
func (p *pick) near(i int) float64 { return clamp(1 - abs(float64(i)-p.mark.At())) }

func abs(v float64) float64 { return max(v, -v) }

// choice is a list to pick from. Longer lists can be searched by typing.
type choice struct {
	pick
	all        []Option
	searchable bool
	search     string
	first      int // The first option on screen.
}

const choiceRows = 7

func (c *choice) update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch name := key.String(); {
	case name == "up", name == "ctrl+p", !c.searchable && name == "k":
		c.move(-1)
	case name == "down", name == "ctrl+n", name == "tab", !c.searchable && name == "j":
		c.move(1)
	case name == "pgup":
		c.move(-choiceRows)
	case name == "pgdown":
		c.move(choiceRows)
	case name == "home":
		c.move(-len(c.options))
	case name == "end":
		c.move(len(c.options))
	case c.searchable && name == "backspace" && c.search != "":
		runes := []rune(c.search)
		c.find(string(runes[:len(runes)-1]))
	case c.searchable && key.Text != "" && unicode.IsPrint([]rune(key.Text)[0]):
		c.find(c.search + key.Text)
	}
	c.follow()
	return nil
}

// find narrows the list to the options that contain text.
func (c *choice) find(text string) {
	c.search, c.options = text, nil
	for _, o := range c.all {
		if strings.Contains(strings.ToLower(o.Label+" "+o.Detail), strings.ToLower(text)) {
			c.options = append(c.options, o)
		}
	}
	c.at, c.first = 0, 0
	c.mark.Jump(0)
}

// follow scrolls the selection into view.
func (c *choice) follow() {
	c.first = max(min(c.first, c.at), c.at-choiceRows+1)
}

func (c *choice) keys() []Key {
	keys := []Key{{"↑↓", "choose"}}
	if c.searchable {
		keys = append(keys, Key{"type", "to search"})
	}
	return keys
}

func (c *choice) lines(s Style, width int, _ time.Time) ([]string, *tea.Cursor) {
	var out []string
	var cursor *tea.Cursor
	if c.searchable {
		out = append(out, s.Quiet("Search  ")+c.search)
		cursor = tea.NewCursor(Width("Search  "+c.search), 0)
		cursor.Shape = tea.CursorBar
	}
	label, states := 0, false
	for _, o := range c.all {
		label, states = max(label, Width(o.Label)), states || o.State != Waiting
	}
	label = min(label, width*2/3)
	rows := min(len(c.all), choiceRows)
	for row := range rows {
		i := c.first + row
		if i >= len(c.options) {
			text := ""
			if len(c.options) == 0 && row == 0 {
				text = s.Quiet("  Nothing matches")
			}
			out = append(out, text)
			continue
		}
		o := c.options[i]
		near := c.near(i)
		text := c.highlight(s, FitStart(o.Label, label), i == c.at)
		if o.Detail != "" {
			text = Pad(text, label) + "   " + s.Quiet(o.Detail)
		}
		if states {
			text = s.Dot(o.State, time.Time{}) + "  " + text
		}
		out = append(out, s.Band(s.Mark(float64(i)-c.mark.At())+" "+Fit(text, width-3), width, near))
	}
	if hidden := len(c.options) - rows; hidden > 0 {
		at := "  " + s.Quiet(strconv.Itoa(c.at+1)+" of "+strconv.Itoa(len(c.options)))
		out = append(out, at)
	} else if len(c.all) > rows {
		out = append(out, "")
	}
	return out, cursor
}

// highlight paints the part of a label that was searched for.
func (c *choice) highlight(s Style, label string, selected bool) string {
	plain := func(t string) string {
		if selected {
			return s.Bold(t)
		}
		return s.In(Ink, t)
	}
	at := strings.Index(strings.ToLower(label), strings.ToLower(c.search))
	if c.search == "" || at < 0 || at+len(c.search) > len(label) {
		return plain(label)
	}
	return plain(label[:at]) + s.Signal(label[at:at+len(c.search)]) + plain(label[at+len(c.search):])
}

// Mark draws the selection mark for a row that is distance rows below it. It
// moves in half rows.
func (s Style) Mark(distance float64) string {
	glyph := " "
	switch d := abs(distance); {
	case d < 0.25:
		glyph = "▌"
	case d < 0.75 && distance < 0:
		glyph = "▖"
	case d < 0.75:
		glyph = "▘"
	}
	return s.In(Signal, glyph)
}

// Band tints a line's background, at amount between 0 and 1, over width
// columns. It is how a selected row stands out.
func (s Style) Band(line string, width int, amount float64) string {
	if !s.Enabled || !s.Theme.Mixes() || amount <= 0 {
		return line
	}
	tint := s.Theme.bg.BlendRgb(s.Theme.signal, 0.13*amount*(1-s.hidden))
	return onBackground(Pad(line, width), tint)
}

// onBackground puts a background behind text that already has styles.
func onBackground(text string, c color.Color) string {
	set := ansi.NewStyle().BackgroundColor(c).String()
	return set + strings.ReplaceAll(text, ansi.ResetStyle, ansi.ResetStyle+set) + ansi.ResetStyle
}

// scale is a slider whose stops are the options.
type scale struct{ pick }

const scaleWidth = 52

func (c *scale) update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "left", "down", "h", "j", "-":
			c.move(-1)
		case "right", "up", "l", "k", "+", "tab":
			c.move(1)
		case "home":
			c.move(-len(c.options))
		case "end":
			c.move(len(c.options))
		}
	}
	return nil
}

func (c *scale) keys() []Key { return []Key{{"←→", "choose"}} }

func (c *scale) lines(s Style, width int, _ time.Time) ([]string, *tea.Cursor) {
	width = min(width, scaleWidth)
	stops := max(len(c.options)-1, 1)
	place := func(i float64) float64 { return i * float64(width-1) / float64(stops) }
	knob := int(place(c.mark.At()) + 0.5)
	edge := place(c.mark.At()) + 0.5
	track := s.cells(width, func(x int) (string, color.Color) {
		switch {
		case x == knob:
			return "●", s.mix(Signal, Signal, 0)
		case s.Theme.Mixes():
			return "━", s.mix(Line, Signal, edge-float64(x))
		case x < knob:
			return "━", s.mix(Signal, Signal, 0)
		default:
			return "─", s.mix(Line, Line, 0)
		}
	})
	// Labels sit below their stops. One that would touch its neighbor is
	// left out; the selected one is spelled out below.
	ticks := ""
	for i, o := range c.options {
		at := min(max(int(place(float64(i))+0.5)-Width(o.Tick)/2, 0), width-Width(o.Tick))
		if i > 0 && at <= Width(ticks) {
			continue
		}
		ticks = Pad(ticks, at) + s.Between(Quiet, Signal, c.near(i), o.Tick)
	}
	o := c.options[c.at]
	value := s.Bold(o.Label)
	if o.Detail != "" {
		value += "  " + s.Quiet(o.Detail)
	}
	return []string{track, ticks, "", value}, nil
}

// buttons are options next to each other, with a highlight that slides
// between them.
type buttons struct {
	pick
	danger bool
}

func (c *buttons) update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "left", "up", "h", "n":
			c.move(-1)
		case "right", "down", "l", "y":
			c.move(1)
		case "tab":
			c.move(map[bool]int{true: 1, false: -1}[c.at == 0])
		}
	}
	return nil
}

func (c *buttons) keys() []Key { return []Key{{"←→", "choose"}} }

func (c *buttons) lines(s Style, width int, _ time.Time) ([]string, *tea.Cursor) {
	const gap = 2
	last := len(c.options) - 1
	if !s.Enabled || !s.Theme.Mixes() {
		role := Signal
		if c.danger && c.at == last {
			role = Trouble
		}
		parts := make([]string, len(c.options))
		for i, o := range c.options {
			style := lipgloss.NewStyle()
			if i == c.at {
				style = style.Foreground(s.Theme.Color(role)).Reverse(true).Bold(true)
			}
			parts[i] = style.Render("  " + o.Label + "  ")
		}
		return []string{strings.Join(parts, "  ")}, nil
	}
	highlight := s.Theme.solid(Signal)
	if c.danger { // It changes its color on the way, not before.
		highlight = highlight.BlendRgb(s.Theme.solid(Trouble), c.near(last))
	}
	// The highlight spans from one button's edges to the other's.
	var text []rune
	starts, ends := []float64{}, []float64{}
	for i, o := range c.options {
		if i > 0 {
			text = append(text, []rune(strings.Repeat(" ", gap))...)
		}
		starts = append(starts, float64(len(text)))
		text = append(text, []rune("  "+o.Label+"  ")...)
		ends = append(ends, float64(len(text)))
	}
	low := min(int(c.mark.At()), len(c.options)-1)
	high := min(low+1, len(c.options)-1)
	t := c.mark.At() - float64(low)
	from, to := starts[low]+(starts[high]-starts[low])*t, ends[low]+(ends[high]-ends[low])*t
	var b strings.Builder
	for i, r := range text {
		x := float64(i)
		lit := clamp(min(x+1, to) - max(x, from))
		resting := 0.0
		for n := range starts {
			if x >= starts[n] && x < ends[n] {
				resting = 0.12
			}
		}
		base := s.Theme.bg.BlendRgb(s.Theme.quiet, resting)
		back := base.BlendRgb(highlight, lit).BlendRgb(s.Theme.bg, s.hidden)
		ink := s.Theme.ink.BlendRgb(s.Theme.bg, max(lit, s.hidden))
		b.WriteString(lipgloss.NewStyle().Bold(lit > 0.5).Foreground(ink).Background(back).Render(string(r)))
	}
	return []string{Fit(b.String(), width)}, nil
}

// entry is a text input.
type entry struct {
	input   textinput.Model
	suggest func() string
}

func newEntry(f Field) *entry {
	in := textinput.New()
	in.Prompt = ""
	in.SetVirtualCursor(false)
	plain := textinput.Styles{}
	plain.Cursor.Shape, plain.Cursor.Blink = tea.CursorBar, true
	in.SetStyles(plain)
	in.SetValue(*f.Value)
	in.CursorEnd()
	if f.Secret {
		in.EchoMode, in.EchoCharacter = textinput.EchoPassword, '•'
	}
	in.Focus()
	return &entry{input: in, suggest: f.Suggest}
}

func (e *entry) update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "tab" {
		if e.input.Value() == "" && e.suggest != nil {
			e.input.SetValue(e.suggest())
			e.input.CursorEnd()
		}
		return nil
	}
	var cmd tea.Cmd
	e.input, cmd = e.input.Update(msg)
	return cmd
}

func (e *entry) value() string       { return e.input.Value() }
func (e *entry) step(time.Time) bool { return false }
func (e *entry) rest()               {}

func (e *entry) keys() []Key {
	if e.suggest != nil && e.input.Value() == "" {
		return []Key{{"tab", "edit"}}
	}
	return nil
}

func (e *entry) lines(s Style, width int, _ time.Time) ([]string, *tea.Cursor) {
	e.input.SetWidth(width - 1)
	if e.input.Value() == "" && e.suggest != nil {
		c := tea.NewCursor(0, 0)
		c.Shape = tea.CursorBar
		return []string{s.Quiet(Fit(e.suggest(), width))}, c
	}
	return []string{strings.TrimRight(ansi.Strip(e.input.View()), " ")}, e.input.Cursor()
}
