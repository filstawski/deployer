package cli

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// homeLayout is how the dashboard divides the screen. Wide terminals show the
// selected preview next to the list, others below it.
type homeLayout struct {
	wide       bool
	rows       int // Rows of the list that fit.
	list, pane int // Widths.
	paneHeight int // 0 if there is no room for the pane.
}

const (
	homeTop     = 3 // An empty line, the server, and the line below it.
	homeMargin  = 2
	homePaneMin = 12 // Enough for every question.
	homePaneMax = 100

	homeWide     = 118
	homeGap      = 4  // Between the list and the details.
	homePaneWide = 62 // Enough for the emblem next to a URL.
)

func (h *homeView) layout() homeLayout {
	body := max(h.height-homeTop-h.footer(), 1)
	count := max(len(h.shown()), 1)
	if h.width >= homeWide {
		full, narrow := h.listWidth()
		free := h.width - homeGap - homeMargin
		list := full
		if free-full < homePaneWide {
			list = min(narrow, free-homePaneWide) // The details name the branch.
		}
		return homeLayout{
			wide: true, rows: body, list: list,
			pane: min(free-list, homePaneMax), paneHeight: min(body, 34),
		}
	}
	l := homeLayout{list: h.width - homeMargin, pane: min(h.width-2*homeMargin, homePaneMax)}
	switch {
	case body >= homePaneMin+3:
		l.rows = min(count, body-homePaneMin-1)
		l.paneHeight = min(body-l.rows-1, 26)
	case h.form != nil || h.bigLog:
		l.paneHeight = body // Too small for both: the list makes room.
	default:
		l.rows = body
	}
	return l
}

// listWidth is how wide the list is when nothing has to be shortened, with
// and without the branches.
func (h *homeView) listWidth() (full, narrow int) {
	names, refs := 0, 0
	for _, r := range h.rows {
		names, refs = max(names, len(r.d.Name)), max(refs, len(r.d.Ref))
	}
	narrow = rowIndent + names + rowGap + rowBar + 2 + stateWidth
	return narrow + refs + rowGap, narrow
}

// The columns of a row: its text begins after the dot, and the bar and the
// state have a fixed width.
const (
	rowIndent  = 8
	rowGap     = 3
	rowBar     = 10
	stateWidth = 14
)

// footer is the height of the key hints and the space above them.
func (h *homeView) footer() int { return 1 + len(h.hints()) }

func (h *homeView) paneInside() int { return termui.Inside(h.layout().pane) }

// View implements tea.Model.
func (h *homeView) View() tea.View {
	lines := h.draw()
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.WindowTitle = "Deployer"
	if h.finding {
		v.Cursor = tea.NewCursor(len("  │  Find  ")-2+termui.Width(h.find), homeTop-1)
		v.Cursor.Shape = tea.CursorBar
	}
	return v
}

// in returns how far motion has come that began at t.
func (h *homeView) in(t time.Time, d time.Duration) float64 {
	if h.still {
		return 1
	}
	return termui.Progress(t, h.now, d)
}

func (h *homeView) draw() []string {
	l := h.layout()
	lines := []string{"", h.header(), h.trunk()}
	switch {
	case h.loaded.IsZero():
	case len(h.rows) == 0:
		lines = append(lines, h.empty(h.height-homeTop-h.footer())...)
	case l.wide:
		list, pane := h.list(l), h.pane(l)
		for i := range max(len(list), len(pane)) {
			left, gap, right := "", "    ", ""
			if i < len(list) {
				left = list[i]
			}
			if i < len(pane) {
				right = pane[i]
				if near := h.near(h.first + i); near > 0 {
					gap = h.s.Between(termui.Line, termui.Signal, near, " ───")
				}
			}
			lines = append(lines, termui.Pad(left, l.list)+gap+right)
		}
	default:
		if l.rows > 0 {
			lines = append(lines, h.list(l)...)
		}
		if l.paneHeight > 0 {
			if l.rows > 0 {
				lines = append(lines, "  "+h.lit("│"))
			}
			for _, p := range h.pane(l) {
				lines = append(lines, "  "+p)
			}
		}
	}
	footer := h.hints()
	for len(lines) < h.height-len(footer) {
		lines = append(lines, "")
	}
	lines = append(lines[:max(h.height-len(footer), 0)], footer...)
	for i, line := range lines {
		lines[i] = termui.Fit(line, h.width)
	}
	return lines
}

// near is how close the selection is to a row of the list.
func (h *homeView) near(i int) float64 {
	d := h.mark.At() - float64(i)
	return max(1-max(d, -d), 0)
}

// lit draws a piece of the line that leads from the selected row to its
// details.
func (h *homeView) lit(text string) string {
	return h.s.Between(termui.Line, termui.Signal, h.in(h.loaded, 900*time.Millisecond), text)
}

// header names the server, and what just happened or how full it is.
func (h *homeView) header() string {
	now := h.now
	name := strings.TrimPrefix(strings.TrimPrefix(h.c.BaseURL(), "https://"), "http://")
	if h.server.Domain != "" {
		name = h.server.Domain
	}
	dot := h.s.In(termui.Ink, "●")
	right := ""
	switch {
	case h.loaded.IsZero():
		return "  " + h.s.Dot(termui.Busy, now) + "  " + h.s.Bold(name) + "   " + h.s.Quiet("Connecting")
	case h.lost:
		dot = h.s.Dot(termui.Busy, now)
		right = h.s.Warn("Connection lost, trying again")
	case h.notice != "":
		seen := h.in(h.noticed, termui.Settle)
		if over := now.Sub(h.noticed) - noticeStays; over > 0 && !h.still {
			seen = 1 - h.in(h.noticed.Add(noticeStays), termui.Settle)
		}
		right = h.notice
		if seen < 0.7 {
			right = h.s.Fade(seen).Quiet(termui.Plain(right))
		}
	case len(h.rows) > 0:
		right = h.s.Fade(h.in(h.loaded, termui.Settle)).Quiet(fmt.Sprintf("%d of %d previews", len(h.rows), h.server.Deployments.Max))
	}
	width := min(h.width-homeMargin, h.right())
	return termui.Ends("  "+dot+"  "+h.s.Bold(name), right, width)
}

// right is the column where the content ends.
func (h *homeView) right() int {
	l := h.layout()
	if l.wide {
		return l.list + homeGap + l.pane
	}
	return homeMargin + l.pane
}

// trunk is the line below the header, which also takes what is searched for.
func (h *homeView) trunk() string {
	if h.loaded.IsZero() || len(h.rows) == 0 {
		return ""
	}
	line := "  " + h.s.In(termui.Line, "│")
	if h.finding || h.find != "" {
		return line + "  " + h.s.Quiet("Find  ") + h.find
	}
	return line
}

// list draws the rows as branches that leave the line of the server.
func (h *homeView) list(l homeLayout) []string {
	rows := h.shown()
	if len(rows) == 0 {
		return []string{"  " + h.s.In(termui.Line, "│") + "  " + h.s.Quiet("Nothing matches")}
	}
	names, refs := 0, 0
	for _, r := range h.rows {
		names, refs = max(names, len(r.d.Name)), max(refs, len(r.d.Ref))
	}
	// Names come first; branches take what they leave. Where names would be
	// cut short, the bar goes.
	free := l.list - rowIndent - rowGap - rowBar - 2 - stateWidth
	bars := free >= min(names, 24)
	if !bars {
		free += rowBar + 2
	}
	names = min(names, max(free, 10))
	if left := free - names - rowGap; left < 8 || l.wide && left < refs {
		refs = 0
	} else {
		refs = min(refs, left)
	}

	last := min(h.first+l.rows, len(rows))
	var out []string
	for i := h.first; i < last; i++ {
		r, near := rows[i], h.near(i)
		came := h.in(r.came, termui.Settle)
		if !h.still && h.now.Before(r.came) {
			break // The line has not grown this far.
		}
		s := h.s.Fade(came)
		if !r.gone.IsZero() {
			s = h.s.Fade(1 - h.in(r.gone, termui.Settle))
		}
		elbow := "├──"
		if l.wide && i == len(rows)-1 {
			elbow = "╰──"
		}
		// The branch grows out of the line.
		arm := []rune(elbow)
		grown := min(1+int(came*float64(len(arm))), len(arm))
		branch := string(arm[:grown]) + strings.Repeat(" ", len(arm)-grown)

		text := termui.Pad(s.Bold(termui.Fit(r.d.Name, names)), names)
		if h.selected != r.d.ID {
			text = termui.Pad(s.In(termui.Ink, termui.Fit(r.d.Name, names)), names)
		}
		if refs > 0 {
			text += strings.Repeat(" ", rowGap) + termui.Pad(s.Quiet(termui.FitStart(r.d.Ref, refs)), refs)
		}
		text += strings.Repeat(" ", rowGap)
		if bars {
			text += h.bar(s, r) + "  "
		}
		text += s.Quiet(h.stateOf(r.d))
		dot := h.dot(s, r)
		out = append(out, "  "+h.branch(branch, i, near, l)+dot+"  "+h.s.Band(text, l.list-rowIndent, 0.9*near))
	}
	return out
}

// branch draws the arm that leads to a row. The selected one is lit, and so
// is the line from there to the pane below.
func (h *homeView) branch(arm string, i int, near float64, l homeLayout) string {
	runes := []rune(arm)
	trunk := near
	if !l.wide && l.paneHeight > 0 {
		// Below the selection, the line is lit all the way.
		trunk = min(max(float64(i)-h.mark.At()+1, 0), 1)
	}
	if !h.s.Theme.Mixes() && near > 0.5 {
		// Without a tinted row, a heavier line shows what is selected.
		runes = []rune(strings.NewReplacer("├", "┝", "╰", "┕", "─", "━").Replace(arm))
	}
	corner := h.s.Between(termui.Line, termui.Signal, trunk, string(runes[0]))
	return corner + h.s.Between(termui.Line, termui.Signal, near, string(runes[1:]))
}

// dot is a row's dot. A new state grows in the place of the one before.
func (h *homeView) dot(s termui.Style, r *homeRow) string {
	if t := h.in(r.changed, termui.Settle); t < 1 {
		return s.Arriving(r.dot, h.now, t)
	}
	return s.Dot(r.dot, h.now)
}

// bar is the lifetime of a running preview. The line of one that is being
// worked on has a light running along it.
func (h *homeView) bar(s termui.Style, r *homeRow) string {
	switch {
	case r.dot == termui.Busy:
		return s.Sweep(rowBar, h.now.Sub(h.began).Seconds())
	case r.d.State == domain.StateRunning || !r.life.Resting():
		return s.Bar(rowBar, r.life.At(), lifeRole(r.d, h.a.env.Now()))
	default:
		return strings.Repeat(" ", rowBar)
	}
}

// pane shows the selected preview, or a question about it.
func (h *homeView) pane(l homeLayout) []string {
	r := h.row()
	if r == nil || l.paneHeight == 0 {
		return nil
	}
	open := h.in(h.loaded.Add(150*time.Millisecond), 500*time.Millisecond)
	if h.now.Before(h.loaded.Add(150*time.Millisecond)) && !h.still {
		return nil
	}
	s := h.s.Fade(0.15 + 0.85*h.in(h.picked, 240*time.Millisecond))
	width := termui.Inside(l.pane)
	p := termui.Pane{
		Dot: h.dot(h.s, r), Title: s.Bold(r.d.Name) + s.Quiet("  "+r.d.Ref),
		Joined: !l.wide, Lit: h.in(h.loaded, 900*time.Millisecond),
	}
	if l.wide {
		p.Entry = int(h.mark.At()+0.5) - h.first
	}
	rows := l.paneHeight - 2
	if h.form != nil {
		p.Lines = append([]string{""}, h.form.Lines()...)
		for i, line := range p.Lines {
			p.Lines[i] = strings.TrimPrefix(line, "  ")
		}
		if over := len(p.Lines) - rows; over > 0 && rows > 1 {
			// The question and its answers stay; what explains it goes.
			p.Lines = append(p.Lines[1:2:2], p.Lines[min(2+over, len(p.Lines)):]...)
		}
	} else {
		p.Lines = h.details(s, r, width, rows)
	}
	return termui.Unroll(p.Render(h.s, l.pane, l.paneHeight), open)
}

// details are the facts about a preview, and below them its latest output.
func (h *homeView) details(s termui.Style, r *homeRow, width, rows int) []string {
	d, now := r.d, h.a.env.Now()
	card := termui.Card{Lines: []string{s.URL(d.URL)}}
	meter := &termui.Meter{Value: h.life.At(), Fill: lifeRole(d, now)}
	switch {
	case r.dot == termui.Busy:
		meter.Left = s.Bold(upperFirst(h.stateOf(d)))
		meter.Flow = h.now.Sub(h.began).Seconds()
		if text, part := h.log.steps.detail(); h.log.build && part > 0 {
			meter.Value, meter.Fill, meter.Flow = h.log.part.At(), termui.Signal, 0
			meter.Right = s.Quiet(text)
		}
	case d.State == domain.StateRunning && d.ExpiresAt != nil:
		meter.Left, meter.Right = s.Bold(timeLeft(*d.ExpiresAt, now)), s.Quiet("until "+moment(*d.ExpiresAt, now))
	default:
		meter.Left = s.Bold(upperFirst(string(d.State)))
		if d.PurgeAt != nil {
			meter.Right = s.Quiet("kept until " + moment(*d.PurgeAt, now))
		}
	}
	card.Meter = meter
	commit := ""
	if d.Commit != "" && !domain.IsCommitSHA(d.Ref) {
		commit = shortCommit(d.Commit)
	}
	built := "Commit"
	if d.Uploaded() {
		built = "Upload"
	}
	card.Fields = [][2]string{{"Project", s.In(termui.Ink, d.Project)}, {built, s.In(termui.Ink, commit)}}

	emblem := termui.Emblem{Rows: cardEmblem, Dot: r.dot, Life: h.life.At(), Drawn: 1, Pop: 0.35 + 0.65*h.in(h.picked, 300*time.Millisecond)}
	if !r.changed.IsZero() {
		emblem.Pop = min(emblem.Pop, h.in(r.changed, termui.Settle))
	}
	if rows >= 22 {
		emblem.Rows = 8
	}
	card.Side = emblem.Lines(h.s, h.now)
	e := h.problems[d.ID]
	if e == nil && r.dot != termui.Busy {
		e = d.Error
	}
	if e != nil {
		card.Fields = nil
		card.Notes = []string{s.Bad(e.Message)}
		if e.Hint != "" && rows >= 14 {
			card.Notes = append(card.Notes, hint(s, e.Hint))
		}
	}
	lines := card.Content(h.s, width)

	// The log takes what is left, or everything once it is enlarged: the
	// facts above it then scroll away.
	lines = lines[min(int(h.logs.At()*float64(len(lines))+0.5), len(lines)):]
	if len(lines) > 0 {
		lines = append([]string{""}, append(lines, "")...)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	left := rows - len(lines) - 1
	if h.log.id != d.ID || h.log.tail.Empty() && !h.bigLog || left < 1 {
		return lines
	}
	name := "Output"
	if h.log.build {
		name = "Build"
	}
	lines = append(lines, s.Rule(width, name))
	if h.log.tail.Empty() {
		return append(lines, s.Quiet("Nothing yet"))
	}
	return append(lines, h.log.tail.Lines(s, left, width)...)
}

func upperFirst(text string) string {
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// empty is shown instead of a list without previews.
func (h *homeView) empty(height int) []string {
	t := h.in(h.loaded, 700*time.Millisecond)
	s := h.s.Fade(t)
	picture := termui.Emblem{Rows: 8, Logo: true, Drawn: t, Pop: h.in(h.loaded.Add(400*time.Millisecond), 300*time.Millisecond)}.Lines(h.s, h.now)
	text := []string{
		s.Bold("No previews yet"), "",
		s.Quiet("A branch, a URL, an end date."), "",
		s.Quiet("Press ") + s.Signal("n") + s.Quiet(" to deploy one."),
	}
	block := text
	if picture != nil {
		block = termui.Beside(picture, text, 5)
	}
	width := 0
	for _, line := range block {
		width = max(width, termui.Width(line))
	}
	out := make([]string, max((height-len(block))/2-1, 0))
	for _, line := range block {
		out = append(out, strings.Repeat(" ", max((h.width-width)/2, 0))+line)
	}
	return out
}

// hints are the keys that do something at the moment, in as many lines as
// they need.
func (h *homeView) hints() []string {
	width := min(h.width-2*homeMargin, 110)
	var keys, general []termui.Key
	switch {
	case h.form != nil:
		keys = h.form.Keys()
	case h.finding:
		keys = []termui.Key{{Key: "type", Does: "to find"}, {Key: "↑↓", Does: "choose"}, {Key: "enter", Does: "done"}, {Key: "esc", Does: "show all"}}
	case h.loaded.IsZero():
		general = []termui.Key{{Key: "q", Does: "quit"}}
	default:
		if r := h.row(); r != nil {
			for _, act := range h.actions(r.d) {
				keys = append(keys, act.key)
			}
		}
		if len(h.rows) > 1 {
			general = append(general, termui.Key{Key: "↑↓", Does: "choose"}, termui.Key{Key: "/", Does: "find"})
		}
		if h.find != "" {
			general = append(general, termui.Key{Key: "esc", Does: "show all"})
		}
		general = append(general, termui.Key{Key: "n", Does: "new preview"}, termui.Key{Key: "q", Does: "quit"})
	}
	var out []string
	s := h.s
	if !h.loaded.IsZero() {
		s = s.Fade(h.in(h.loaded, termui.Settle))
	}
	for _, line := range append(s.KeyLines(width, keys...), s.KeyLines(width, general...)...) {
		out = append(out, "  "+line)
	}
	// Two lines at least, so that the screen above keeps its height while
	// other keys are offered.
	for len(out) < 2 {
		out = append(out, "")
	}
	return out
}
