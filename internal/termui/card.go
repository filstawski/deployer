package termui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// Card is a bordered box for one result, such as a preview's details. The
// border is quiet; the dot in front of the title carries the state.
type Card struct {
	Dot   string // Already painted.
	Title string
	// Side is a picture on the left, such as an [Emblem]. It is left out when
	// the card is too narrow for it.
	Side   []string
	Lines  []string    // Free text at the top, such as a URL.
	Meter  *Meter      // A bar below Lines.
	Fields [][2]string // Label and value rows; empty values are skipped.
	Notes  []string    // Free text at the bottom, such as a hint.
	// Joined opens the upper left corner, so a [Rail] runs into the border.
	Joined bool
}

// Meter is a bar with a caption under each end.
type Meter struct {
	Value       float64
	Fill        Role
	Left, Right string
	// Flow is the number of seconds that work of unknown length has been
	// going on. A light then runs along the bar instead of a value.
	Flow float64
}

// Lines draws the meter.
func (m Meter) Lines(s Style, width int) []string {
	lines := []string{s.Bar(width, m.Value, m.Fill)}
	if m.Flow > 0 {
		lines[0] = s.Sweep(width, m.Flow)
	}
	if m.Left != "" || m.Right != "" {
		lines = append(lines, Ends(m.Left, m.Right, width))
	}
	return lines
}

const (
	sideGap    = 3
	meterWidth = 46 // Wide enough for a meter to be read.
)

// Render draws the card no wider than width columns, or as wide as its content
// if width is 0.
func (c Card) Render(s Style, width int) []string {
	title := c.Title
	if c.Dot != "" {
		title = c.Dot + " " + title
	}
	content := c.contentWidth()
	side := 0
	if len(c.Side) > 0 {
		side = Width(c.Side[0]) + sideGap
	}
	// Two border characters, and two spaces of padding on each side.
	inner := max(content+side, Width(title)+1)
	if width > 0 {
		inner = min(inner, width-6)
		if side > 0 && inner-side < min(content, 34) {
			side = 0
			inner = min(max(content, Width(title)+1), width-6)
		}
	}
	inner = max(inner, 8)
	body := c.body(s, inner-side)
	if side > 0 {
		body = beside(c.Side, body, inner, sideGap)
	}

	edge := func(text string) string { return s.In(Line, text) }
	corner := "╭"
	if c.Joined {
		corner = "├"
	}
	title = Fit(title, inner)
	out := []string{
		edge(corner+"─") + " " + title + " " + edge(strings.Repeat("─", max(inner-Width(title)+1, 0))+"╮"),
		edge("│") + strings.Repeat(" ", inner+4) + edge("│"),
	}
	for _, line := range body {
		out = append(out, edge("│")+"  "+Pad(line, inner)+"  "+edge("│"))
	}
	return append(out, edge("│")+strings.Repeat(" ", inner+4)+edge("│"), edge("╰"+strings.Repeat("─", inner+4)+"╯"))
}

// Content draws what is inside the card at a width, without its border and
// title, for a [Pane].
func (c Card) Content(s Style, width int) []string {
	if len(c.Side) == 0 || width-Width(c.Side[0])-sideGap < 34 {
		return c.body(s, width)
	}
	return beside(c.Side, c.body(s, width-Width(c.Side[0])-sideGap), width, sideGap)
}

func (c Card) labelWidth() int {
	w := 0
	for _, f := range c.Fields {
		if f[1] != "" {
			w = max(w, Width(f[0]))
		}
	}
	return w
}

func (c Card) contentWidth() int {
	w := 0
	for _, text := range append(append([]string{}, c.Lines...), c.Notes...) {
		w = max(w, lipgloss.Width(text))
	}
	label := c.labelWidth()
	for _, f := range c.Fields {
		if f[1] != "" {
			w = max(w, label+3+lipgloss.Width(f[1]))
		}
	}
	if c.Meter != nil {
		w = max(w, meterWidth, Width(c.Meter.Left)+2+Width(c.Meter.Right))
	}
	return w
}

func (c Card) body(s Style, width int) []string {
	var out []string
	part := func(lines []string) {
		if len(lines) > 0 && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	for _, text := range c.Lines {
		out = append(out, wrap(text, width)...)
	}
	if c.Meter != nil {
		part(c.Meter.Lines(s, width))
	}
	label := c.labelWidth()
	var rows []string
	for _, f := range c.Fields {
		if f[1] == "" {
			continue
		}
		for i, line := range wrap(f[1], max(width-label-3, 8)) {
			name := ""
			if i == 0 {
				name = f[0]
			}
			rows = append(rows, s.Quiet(Pad(name, label))+"   "+line)
		}
	}
	part(rows)
	var notes []string
	for _, text := range c.Notes {
		notes = append(notes, wrap(text, width)...)
	}
	part(notes)
	return out
}

// Wrap breaks text at spaces into lines of at most width columns. Styles and
// links carry over.
func Wrap(text string, width int) []string { return wrap(text, width) }

func wrap(text string, width int) []string {
	return strings.Split(lipgloss.Wrap(text, width, ""), "\n")
}

// Beside puts text to the right of a picture, both centered on each other.
func Beside(side, body []string, gap int) []string {
	return beside(side, body, 0, gap)
}

// beside puts body to the right of side, both centered on each other.
func beside(side, body []string, width, gap int) []string {
	sideWidth := Width(side[0])
	rows := max(len(side), len(body))
	out := make([]string, rows)
	at := func(lines []string, row int) string {
		if i := row - (rows-len(lines))/2; i >= 0 && i < len(lines) {
			return lines[i]
		}
		return ""
	}
	for row := range out {
		out[row] = Pad(Pad(at(side, row), sideWidth)+strings.Repeat(" ", gap)+at(body, row), width)
	}
	return out
}

// Unroll returns the part of a card that is there when it has opened by t,
// from 0 to 1. Its bottom edge moves down as it opens.
func Unroll(card []string, t float64) []string {
	if t >= 1 || len(card) < 2 {
		return card
	}
	if t <= 0 {
		return nil
	}
	shown := 1 + int(clamp(t)*float64(len(card)-1))
	if shown >= len(card) {
		return card
	}
	return append(append([]string{}, card[:shown]...), card[len(card)-1])
}

// Table renders rows as aligned columns under a quiet header. A table wider
// than the terminal wraps within its columns rather than at the edge.
func Table(s Style, header []string, rows [][]string, width int) string {
	t := table.New().Headers(header...).Rows(rows...).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderColumn(false).BorderHeader(false).BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			style := lipgloss.NewStyle().PaddingRight(3)
			if row == table.HeaderRow {
				style = style.Foreground(s.Theme.Color(Quiet))
			}
			return style
		})
	out := t.Render()
	if width > 0 && lipgloss.Width(out) > width {
		out = t.Width(width).Render()
	}
	return out
}

// Key is a key and what it does.
type Key struct{ Key, Does string }

// Keys renders key hints in one line, as many as fit into width.
func (s Style) Keys(width int, keys ...Key) string {
	lines := s.KeyLines(width, keys...)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

// KeyLines renders key hints in as many lines as they need.
func (s Style) KeyLines(width int, keys ...Key) []string {
	var lines []string
	for _, k := range keys {
		hint := s.In(Ink, k.Key) + " " + s.Quiet(k.Does)
		if n := len(lines); n > 0 && (width <= 0 || Width(lines[n-1])+3+Width(hint) <= width) {
			lines[n-1] += "   " + hint
			continue
		}
		lines = append(lines, hint)
	}
	return lines
}
