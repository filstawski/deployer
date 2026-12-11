package termui

import "strings"

// Pane is a box of a fixed size, for a part of the screen whose content
// changes while its border stays, such as the details of the selected row.
type Pane struct {
	Dot   string // Already painted.
	Title string
	Lines []string // What doesn't fit is left out.
	// Joined opens the upper left corner, so a line from above runs into the
	// border.
	Joined bool
	// Entry is the row of the left border that a line from the left runs
	// into, counted from 1, or 0 for none.
	Entry int
	// Lit is how bright the place where the line enters is, from 0 to 1.
	Lit float64
}

// paneEdges is how many columns a pane's border and padding take.
const paneEdges = 6

// Inside is the width of the content of a pane that is width columns wide.
func Inside(width int) int { return max(width-paneEdges, 0) }

// Render draws the pane at exactly width columns and height lines.
func (p Pane) Render(s Style, width, height int) []string {
	if width < paneEdges+2 || height < 2 {
		return nil
	}
	edge := func(text string) string { return s.In(Line, text) }
	lit := func(text string) string { return s.Between(Line, Signal, p.Lit, text) }
	inner := Inside(width)
	title := p.Title
	if p.Dot != "" {
		title = p.Dot + " " + title
	}
	title = Fit(title, inner-1)
	corner := edge("╭─")
	if p.Joined {
		corner = lit("├─")
	}
	out := []string{corner + " " + title + " " + edge(strings.Repeat("─", max(inner-Width(title)+1, 0))+"╮")}
	for row := 1; row < height-1; row++ {
		left, text := edge("│"), ""
		if row == p.Entry {
			left = lit("┤")
		}
		if row-1 < len(p.Lines) {
			text = Fit(p.Lines[row-1], inner)
		}
		out = append(out, left+"  "+Pad(text, inner)+"  "+edge("│"))
	}
	return append(out, edge("╰"+strings.Repeat("─", inner+4)+"╯"))
}

// Rule is a quiet line across a pane, with the name of what is below it.
func (s Style) Rule(width int, name string) string {
	return s.In(Line, "── ") + s.Quiet(name) + s.In(Line, " "+strings.Repeat("─", max(width-Width(name)-4, 0)))
}
