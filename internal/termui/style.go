package termui

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Style paints text for one output stream. The zero Style returns text
// unchanged, so output that scripts read keeps its plain shape.
type Style struct {
	// Enabled reports whether a person sees the output at a terminal.
	Enabled bool
	// Links reports whether the terminal supports OSC 8 hyperlinks.
	Links bool
	Theme Theme

	// hidden is how far everything is faded out, from 0 to 1.
	hidden float64
}

// Fade returns the style at an opacity between 0 and 1. Components drawn with
// it fade as a whole, which is how they arrive and leave.
func (s Style) Fade(opacity float64) Style {
	s.hidden = 1 - (1-s.hidden)*clamp(opacity)
	return s
}

func (s Style) paint(text string, c color.Color, bold bool) string {
	if !s.Enabled || text == "" {
		return text
	}
	style := lipgloss.NewStyle().Bold(bold)
	if c != nil {
		style = style.Foreground(c)
	}
	return style.Render(text)
}

// mix is the color between two roles in this style.
func (s Style) mix(a, b Role, amount float64) color.Color {
	return s.Theme.Mix(a, b, amount, 1-s.hidden)
}

// In paints text in the color of a role.
func (s Style) In(r Role, text string) string { return s.paint(text, s.mix(r, r, 0), false) }

// Between paints text in the color between two roles, for something whose
// state is changing.
func (s Style) Between(a, b Role, amount float64, text string) string {
	return s.paint(text, s.mix(a, b, amount), false)
}

// Bold is for the one thing a line is about, such as a name.
func (s Style) Bold(text string) string { return s.paint(text, s.mix(Ink, Ink, 0), true) }

// Signal is for the next useful step, such as a command to run.
func (s Style) Signal(text string) string { return s.In(Signal, text) }

// Good, Warn, and Bad are for states.
func (s Style) Good(text string) string { return s.In(Live, text) }
func (s Style) Warn(text string) string { return s.In(Time, text) }
func (s Style) Bad(text string) string  { return s.In(Trouble, text) }

// Quiet is for labels and secondary text.
func (s Style) Quiet(text string) string { return s.In(Quiet, text) }

// URL renders a link, clickable in terminals that support it.
func (s Style) URL(u string) string {
	if !s.Enabled || u == "" {
		return u
	}
	// UnderlineSpaces avoids styling each character separately.
	style := lipgloss.NewStyle().Foreground(s.mix(Signal, Signal, 0)).Underline(true).UnderlineSpaces(true)
	if s.Links {
		style = style.Hyperlink(u)
	}
	return style.Render(u)
}

// Link renders a link as secondary text, for lists with many of them.
func (s Style) Link(u string) string {
	if !s.Enabled || !s.Links {
		return s.Quiet(u)
	}
	return lipgloss.NewStyle().Foreground(s.mix(Quiet, Quiet, 0)).Hyperlink(u).Render(u)
}

// Dot is the state of a preview or a step: one character whose shape is
// different for every state, so color is never the only difference.
type Dot int

const (
	Waiting Dot = iota // A step that has not begun.
	Busy               // Turning: work in progress.
	Done               // A finished step, like a commit on its line.
	Running            // Serving visitors.
	Ending             // Serving visitors, with little time left.
	Stopped
	Expired
	Failed
	Asking // A question waiting for an answer.
)

// spin is a ring of dots with a gap that runs around it.
var spin = []rune("⣾⣽⣻⢿⡿⣟⣯⣷")

func (d Dot) look(now time.Time) (string, Role) {
	switch d {
	case Busy:
		return string(spin[int(now.UnixMilli()/SpinFrame.Milliseconds())%len(spin)]), Signal
	case Done:
		return "●", Quiet
	case Running:
		return "●", Live
	case Ending:
		return "◔", Time
	case Stopped:
		return "○", Quiet
	case Expired:
		return "◌", Quiet
	case Failed:
		return "✕", Trouble
	case Asking:
		return "◆", Signal
	default:
		return "○", Line
	}
}

// Dot renders a dot at rest. now turns the busy one; all of them turn
// together.
func (s Style) Dot(d Dot, now time.Time) string {
	glyph, role := d.look(now)
	return s.In(role, glyph)
}

// Arriving renders a dot that takes the place of a busy one: it grows from a
// point while its color changes from Signal to its own. t runs from 0 to 1.
func (s Style) Arriving(d Dot, now time.Time, t float64) string {
	glyph, role := d.look(now)
	if t >= 1 || d == Busy {
		return s.In(role, glyph)
	}
	switch {
	case t < 0.4:
		glyph = "∙"
	case t < 0.75 && d != Failed:
		glyph = "•"
	}
	return s.Between(Signal, role, t, glyph)
}

// Plain is text without its styles.
func Plain(text string) string { return ansi.Strip(text) }

// Width is the number of columns text takes.
func Width(text string) int { return lipgloss.Width(text) }

// Fit shortens text to width columns, ending it with an ellipsis.
func Fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(text, width, "…")
}

// FitStart shortens text from the start, for names whose end tells them
// apart.
func FitStart(text string, width int) string {
	if over := Width(text) - width; over > 0 {
		return ansi.TruncateLeft(text, over+1, "…")
	}
	return text
}

// Pad fills text with spaces up to width columns.
func Pad(text string, width int) string {
	return text + strings.Repeat(" ", max(width-Width(text), 0))
}

// Ends puts left and right at the two ends of a line of width columns,
// shortening left when there is no room for both.
func Ends(left, right string, width int) string {
	if right == "" {
		return Fit(left, width)
	}
	left = Fit(left, width-Width(right)-2)
	return left + strings.Repeat(" ", max(width-Width(left)-Width(right), 1)) + right
}
