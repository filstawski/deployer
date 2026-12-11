package termui

import (
	"image/color"
	"math"

	"charm.land/lipgloss/v2"
	"github.com/lucasb-eyer/go-colorful"
)

// Theme is a set of colors with meanings. Components ask for a meaning, never
// for a color value.
//
// The zero Theme uses the reader's own 16 ANSI colors. They follow the
// terminal's color scheme and are readable on any background, so this is what
// is used when the background is unknown or the terminal has few colors.
// [Brand] returns the brand's colors for a known background.
type Theme struct {
	// rgb reports whether bg is known, so colors can be mixed with it.
	rgb bool
	bg  colorful.Color
	ink colorful.Color

	signal, live, time, trouble, quiet colorful.Color
}

// Role is what a color means.
type Role int

const (
	Ink     Role = iota // Text: the terminal's own foreground.
	Signal              // The next useful step, links, and work in progress.
	Live                // Serving visitors, done.
	Time                // Nearly over, or worth a look.
	Trouble             // Failed.
	Quiet               // Secondary text.
	Line                // Rails, borders, and tracks, which only give structure.
)

// minContrast keeps colored text readable: WCAG AA for normal text.
const minContrast = 4.5

// Brand returns the brand's colors for a terminal with this background. Each
// is moved away from the background until it is readable on it, so they also
// work on tinted color schemes.
func Brand(bg color.Color) Theme {
	b, ok := colorful.MakeColor(bg)
	if !ok {
		return Theme{}
	}
	hex := func(s string) colorful.Color { c, _ := colorful.Hex(s); return c }
	t := Theme{rgb: true, bg: b}
	if luminance(b) < 0.18 {
		t.ink = hex("#EEF5F6")
		t.signal, t.live, t.time, t.trouble, t.quiet = hex("#5CCFE6"), hex("#5BD48A"), hex("#F5B544"), hex("#FF8F8F"), hex("#9DB4BA")
	} else {
		t.ink = hex("#062A31")
		t.signal, t.live, t.time, t.trouble, t.quiet = hex("#0E7490"), hex("#15803D"), hex("#B45309"), hex("#B91C1C"), hex("#4E666C")
	}
	for _, c := range []*colorful.Color{&t.ink, &t.signal, &t.live, &t.time, &t.trouble, &t.quiet} {
		*c = readable(*c, b)
	}
	return t
}

// Mixes reports whether the theme can blend colors. Without, motion that
// relies on blending switches in one step.
func (t Theme) Mixes() bool { return t.rgb }

// Color returns the color of a role. For Ink it is nil, which leaves the
// terminal's own foreground.
func (t Theme) Color(r Role) color.Color {
	if !t.rgb {
		return [...]color.Color{nil, lipgloss.Cyan, lipgloss.Green, lipgloss.Yellow, lipgloss.Red, lipgloss.BrightBlack, lipgloss.BrightBlack}[r]
	}
	if r == Ink {
		return nil
	}
	return t.solid(r)
}

func (t Theme) solid(r Role) colorful.Color {
	switch r {
	case Signal:
		return t.signal
	case Live:
		return t.live
	case Time:
		return t.time
	case Trouble:
		return t.trouble
	case Quiet:
		return t.quiet
	case Line:
		return t.bg.BlendRgb(t.quiet, 0.45)
	default:
		return t.ink
	}
}

// Mix returns the color between two roles, at amount of b, over the
// background at an opacity between 0 and 1. Without mixing, it is one of the
// two, or the quiet color when nearly transparent.
func (t Theme) Mix(a, b Role, amount, opacity float64) color.Color {
	amount, opacity = clamp(amount), clamp(opacity)
	if !t.rgb {
		switch {
		case opacity < 0.5:
			return lipgloss.BrightBlack
		case amount < 0.5:
			return t.Color(a)
		default:
			return t.Color(b)
		}
	}
	if opacity == 1 {
		// The exact color at rest, and the terminal's own for text.
		switch amount {
		case 0:
			return t.Color(a)
		case 1:
			return t.Color(b)
		}
	}
	return t.bg.BlendRgb(t.solid(a).BlendRgb(t.solid(b), amount), opacity)
}

func clamp(v float64) float64 { return min(max(v, 0), 1) }

// readable moves c away from bg until it contrasts enough with it.
func readable(c, bg colorful.Color) colorful.Color {
	end := colorful.Color{R: 1, G: 1, B: 1}
	if luminance(bg) >= 0.18 {
		end = colorful.Color{}
	}
	for step := 0.0; step <= 1; step += 0.05 {
		if moved := c.BlendRgb(end, step); contrast(moved, bg) >= minContrast {
			return moved
		}
	}
	return end
}

func contrast(a, b colorful.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// luminance is a color's relative luminance as WCAG defines it. 0.18 is where
// black and white text are equally readable.
func luminance(c colorful.Color) float64 {
	linear := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
