package termui

import (
	"image/color"
	"strings"
)

// Bar draws a value between 0 and 1 as a thin line of width characters. Where
// colors can be mixed, the character at the value's edge is partly filled, so
// the bar moves in much finer steps than characters.
func (s Style) Bar(width int, value float64, fill Role) string {
	if !s.Enabled || width <= 0 {
		return ""
	}
	edge := clamp(value) * float64(width)
	if !s.Theme.Mixes() {
		// Heavy against light lines stay distinguishable without color.
		full := int(edge)
		text := strings.Repeat("━", full)
		if edge-float64(full) >= 0.5 {
			text += "╾"
		}
		return s.In(fill, text) + s.In(Line, strings.Repeat("─", width-Width(text)))
	}
	return s.cells(width, func(i int) (string, color.Color) {
		return "━", s.mix(Line, fill, edge-float64(i))
	})
}

// cells renders one character at a time, joining neighbors of one color.
func (s Style) cells(width int, at func(i int) (string, color.Color)) string {
	var b, run strings.Builder
	var last color.Color
	flush := func() {
		b.WriteString(s.paint(run.String(), last, false))
		run.Reset()
	}
	for i := range width {
		text, c := at(i)
		if c != last {
			flush()
			last = c
		}
		run.WriteString(text)
	}
	flush()
	return b.String()
}

// Sweep draws a track with a light running along it, for work of unknown
// length. elapsed is the number of seconds since it began.
func (s Style) Sweep(width int, elapsed float64) string {
	if !s.Theme.Mixes() {
		return s.Bar(width, 0, Signal)
	}
	const tail = 12.0
	span := float64(width) + tail
	head := elapsed * 26
	head -= float64(int(head/span)) * span
	return s.cells(width, func(i int) (string, color.Color) {
		behind := head - float64(i)
		glow := 0.0
		switch {
		case behind >= 0 && behind < tail:
			glow = 1 - behind/tail
		case behind < 0 && behind > -1:
			glow = 1 + behind
		}
		return "━", s.mix(Line, Signal, glow)
	})
}
