package termui

import (
	"strings"
)

// Rail draws a session as a Git branch. What the person decides are commits
// on main; the work leaves main as a branch, and the dot at its end is the
// result. Build it from top to bottom, then call Lines.
//
//	●  Branch    design/a
//	├──╮
//	│  ●  Built 7d63b83b6f7e
//	│  ⣾  Starting
type Rail struct {
	s      Style
	branch bool
	rows   []railRow
	path   int // Characters of the branch drawn so far.
	busy   int // Where on the branch the work is, or 0.
	// Flow is the number of seconds work has been going on. While a busy dot
	// is on the branch, light runs along the branch into it.
	Flow float64
}

type railRow struct {
	cells []railCell
	text  string
}

type railCell struct {
	text string // A line character, or a finished dot.
	path int    // Position on the branch, or 0 for everything else.
	dot  bool
}

// RailIndent and BranchIndent are the columns where text begins on main and
// on the branch.
const (
	RailIndent   = 5
	BranchIndent = 8
)

// NewRail starts a rail. onBranch continues one that has already left main.
func NewRail(s Style, onBranch bool) *Rail { return &Rail{s: s, branch: onBranch} }

// Indent is the column where text begins.
func (r *Rail) Indent() int {
	if r.branch {
		return BranchIndent
	}
	return RailIndent
}

func (r *Rail) lead() []railCell {
	if r.branch {
		return []railCell{{text: "  "}, {text: "│"}, {text: "  "}}
	}
	return []railCell{{text: "  "}}
}

func (r *Rail) next() int { r.path++; return r.path }

// Node adds a step: a dot, already painted, and its text.
func (r *Rail) Node(dot, text string) {
	r.rows = append(r.rows, railRow{append(r.lead(), railCell{text: dot, dot: true}, railCell{text: "  "}), text})
}

// Busy adds the step that is being worked on.
func (r *Rail) Busy(dot, text string) {
	if r.branch {
		r.busy = r.path
	}
	r.Node(dot, text)
}

// Text adds a line that belongs to the step above.
func (r *Rail) Text(text string) {
	cell := railCell{text: "│"}
	if r.branch {
		cell.path = r.next()
	}
	r.rows = append(r.rows, railRow{append(r.lead(), cell, railCell{text: "  "}), text})
}

// Fork leaves main. Everything after it is on the branch.
func (r *Rail) Fork() {
	cells := []railCell{{text: "  "}}
	for _, c := range []string{"├", "─", "─", "╮"} {
		cells = append(cells, railCell{text: c, path: r.next()})
	}
	r.rows = append(r.rows, railRow{cells: cells})
	r.branch = true
}

// Card attaches a card, whose border continues the branch. Draw it with
// Joined set.
func (r *Rail) Card(lines []string) {
	lead := r.lead()
	for _, l := range lines {
		r.rows = append(r.rows, railRow{lead, l})
	}
}

// Merge ends the branch. Everything after it is on main again.
func (r *Rail) Merge() { r.branch = false }

// Lines returns the drawn rail.
func (r *Rail) Lines() []string {
	lines := make([]string, len(r.rows))
	for i, row := range r.rows {
		var b strings.Builder
		for _, c := range row.cells {
			switch {
			case c.dot || strings.TrimSpace(c.text) == "":
				b.WriteString(c.text)
			case c.path > 0 && c.path <= r.busy && r.Flow > 0:
				b.WriteString(r.s.Between(Line, Signal, r.light(c.path), c.text))
			default:
				b.WriteString(r.s.In(Line, c.text))
			}
		}
		lines[i] = strings.TrimRight(b.String()+row.text, " ")
	}
	return lines
}

// light is how bright the branch is at a position. A short comet runs from
// main to the busy dot, then pauses for a moment.
func (r *Rail) light(path int) float64 {
	const speed, tail, pause = 14.0, 5.0, 8.0
	round := float64(r.busy) + tail + pause
	head := r.Flow * speed
	head -= float64(int(head/round)) * round
	behind := head - float64(path-1)
	switch {
	case behind >= 0 && behind < tail:
		return 0.9 * (1 - behind/tail)
	case behind < 0 && behind > -1:
		return 0.9 * (1 + behind)
	default:
		return 0
	}
}

// Fact adds a node that says what something is, such as a branch. Labels are
// padded to labels columns, and a value that doesn't fit in width goes on
// below its beginning.
func (r *Rail) Fact(dot, label, value string, labels, width int) {
	labels = max(labels, 8)
	lines := wrap(value, max(width-1-r.Indent()-labels-3, 8))
	r.Node(dot, r.s.Quiet(Pad(label, labels))+"   "+lines[0])
	for _, line := range lines[1:] {
		r.Text(strings.Repeat(" ", labels+3) + line)
	}
}
