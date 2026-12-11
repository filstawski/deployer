package termui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Tail is the end of a log that is still being written. Output arrives in
// bursts, whenever the server is asked; Tail plays it out line by line, so it
// reads like a stream.
type Tail struct {
	shown, waiting []string
	partial        string
}

// tailKeeps is how many lines are kept.
const tailKeeps = 200

// Add appends output. An unfinished last line waits for its end.
func (t *Tail) Add(text string) {
	lines := strings.Split(t.partial+strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	t.partial = lines[len(lines)-1]
	for _, l := range lines[:len(lines)-1] {
		if l = clean(l); l != "" {
			t.waiting = append(t.waiting, l)
		}
	}
	if extra := len(t.waiting) - tailKeeps; extra > 0 {
		t.waiting = t.waiting[extra:]
	}
}

// Step moves waiting lines on screen: one per frame, or more if many wait, so
// the log never falls behind by more than a second.
func (t *Tail) Step() {
	n := min(1+len(t.waiting)/20, len(t.waiting))
	t.shown = append(t.shown, t.waiting[:n]...)
	t.waiting = t.waiting[n:]
	if extra := len(t.shown) - tailKeeps; extra > 0 {
		t.shown = t.shown[extra:]
	}
}

// Flush shows everything that waits.
func (t *Tail) Flush() {
	for t.Moving() {
		t.Step()
	}
}

// Len is the number of lines that can be shown, including those that wait.
func (t *Tail) Len() int { return len(t.shown) + len(t.waiting) }

// Moving reports whether lines are waiting to be shown.
func (t *Tail) Moving() bool { return len(t.waiting) > 0 }

// Empty reports whether there is nothing to show yet.
func (t *Tail) Empty() bool { return len(t.shown) == 0 }

// Lines draws the last rows lines. Older ones are fainter.
func (t *Tail) Lines(s Style, rows, width int) []string {
	lines := t.shown[max(len(t.shown)-rows, 0):]
	out := make([]string, len(lines))
	for i, l := range lines {
		age := float64(len(lines)-1-i) / float64(max(rows, 2))
		out[i] = s.Fade(1-0.6*age).In(Quiet, Fit(l, width))
	}
	return out
}

// clean removes colors and control characters from a line of output, and
// keeps what a progress bar drew last.
func clean(l string) string {
	l = strings.TrimRight(ansi.Strip(l), "\r \t")
	if i := strings.LastIndexByte(l, '\r'); i >= 0 {
		l = l[i+1:]
	}
	l = strings.ReplaceAll(l, "\t", "  ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, l)
}
