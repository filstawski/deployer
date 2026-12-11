package termui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Work shows work in progress: what is happening now, what is done, and, for
// work with output, its latest lines. Create it with [Terminal.Work], report
// with Step, Detail, and Log from any goroutine, and end it with Finish or
// Stop.
type Work struct {
	program *tea.Program
	model   *work
	ended   chan struct{}
	pressed chan string
	ctx     context.Context
	out     Terminal
}

// WorkOptions describe the work.
type WorkOptions struct {
	// Branch draws the work as a branch that leaves main, for work made of
	// several steps. Otherwise it is a single line.
	Branch bool
	// Keys are offered below the work. Pressing one is reported by Pressed.
	// Ctrl+C is always reported.
	Keys []Key
}

// LogKey shows more or fewer lines of the log. Work handles it itself.
var LogKey = Key{"l", "log"}

// Outcome is how work turned out.
type Outcome struct {
	Dot Dot
	// Text is what the last step is called now, unless it is empty.
	Text string
	// Card is the result. It opens at the end of the branch.
	Card *Card
	// Emblem, if set, is drawn at the card's side, and its dot arrives last.
	Emblem *Emblem
	// Next is what can be done now, shown where the branch meets main again.
	Next string
	// KeepLog leaves the last lines of the log below a step that failed.
	KeepLog bool
}

// Work starts showing work.
func (t Terminal) Work(ctx context.Context, o WorkOptions) *Work {
	m := &work{s: t.Style, still: t.Still, o: o, now: time.Now(), width: 80, height: 24, pressed: make(chan string, 8)}
	m.began = m.now
	// The program outlives ctx: an interrupted wait still shows how it ended.
	w := &Work{program: t.program(context.WithoutCancel(ctx), m), model: m, ended: make(chan struct{}), pressed: m.pressed, ctx: ctx, out: t}
	go func() {
		defer close(w.ended)
		w.program.Run()
	}()
	return w
}

// Pressed reports the keys from WorkOptions, and "ctrl+c".
func (w *Work) Pressed() <-chan string { return w.pressed }

func (w *Work) do(fn func(m *work)) { w.program.Send(change(fn)) }

// Step reports what is being worked on, and what it is called once it is done:
// "Building main", then "Built main". A new key ends the step before it; the
// same key changes its texts. A step without a done text leaves no trace once
// the next one begins.
func (w *Work) Step(key, doing, done string) {
	w.do(func(m *work) { m.begin(key, doing, done) })
}

// Detail shows how far the current step is, next to its time. part is the
// share that is done, or 0 if it isn't known.
func (w *Work) Detail(text string, part float64) {
	w.do(func(m *work) {
		m.detail = text
		m.part.To(part)
	})
}

// Log adds output of the current step.
func (w *Work) Log(text string) {
	if text != "" {
		w.do(func(m *work) { m.tail.Add(text) })
	}
}

// Finish shows how the work turned out, and returns once that has come to
// rest. What is on screen then stays.
func (w *Work) Finish(o Outcome) {
	w.do(func(m *work) { m.finish(o) })
	<-w.ended
	if rest := w.model.overflow; len(rest) > 0 {
		fmt.Fprintln(w.out.Out, strings.Join(rest, "\n"))
	}
}

// Stop ends without a result: the finished steps stay, the current one goes.
func (w *Work) Stop() {
	w.do(func(m *work) {
		if n := len(m.steps); n > 0 {
			m.steps = m.steps[:n-1]
		}
		m.gone = true
	})
	<-w.ended
}

type change func(m *work)

type workStep struct {
	key         string
	doing, done string
	start, end  time.Time
}

// work is the program behind Work.
type work struct {
	s             Style
	still         bool
	o             WorkOptions
	clock         Clock
	now, began    time.Time
	width, height int
	pressed       chan string

	steps  []workStep
	tail   Tail
	big    bool  // The log was enlarged.
	logs   Glide // Lines the log takes.
	detail string
	part   Glide

	ending   *Outcome
	endedAt  time.Time
	gone     bool
	overflow []string // What didn't fit on the screen and is printed instead.
}

const (
	logRows    = 4
	bigLogRows = 14
	failedRows = 10 // Enough to see what went wrong.
	// closing is how long the end takes: the dot lands, the card opens, and
	// its picture and bar fill.
	cardDelay = 160 * time.Millisecond
	cardOpens = 320 * time.Millisecond
	cardFills = 700 * time.Millisecond
	closing   = cardDelay + cardOpens + 500*time.Millisecond
)

func (m *work) begin(key, doing, done string) {
	start, n := m.now, len(m.steps)
	if n > 0 && m.steps[n-1].key == key {
		m.steps[n-1].doing, m.steps[n-1].done = doing, done
		return
	}
	if n > 0 && m.steps[n-1].done == "" {
		// A step without an end of its own becomes the next one.
		start, m.steps = m.steps[n-1].start, m.steps[:n-1]
	} else {
		m.finishStep()
	}
	m.steps = append(m.steps, workStep{key: key, doing: doing, done: done, start: start})
}

func (m *work) finishStep() {
	if n := len(m.steps); n > 0 && m.steps[n-1].end.IsZero() {
		m.steps[n-1].end = m.now
	}
	m.detail = ""
	m.part.Jump(0)
	m.tail = Tail{}
}

func (m *work) finish(o Outcome) {
	m.ending, m.endedAt = &o, m.now
	if n := len(m.steps); n > 0 && m.steps[n-1].end.IsZero() {
		m.steps[n-1].end = m.now
		switch last := &m.steps[n-1]; {
		case o.Text != "":
			last.done = o.Text
		case o.Dot == Failed || last.done == "":
			last.done = last.doing
		}
	} else if o.Text != "" {
		m.steps = append(m.steps, workStep{done: o.Text, start: m.now, end: m.now})
	}
}

// Init implements tea.Model.
func (m *work) Init() tea.Cmd { return m.clock.Next(Frame) }

// Update implements tea.Model.
func (m *work) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = Size(msg)
	case change:
		m.now = time.Now()
		msg(m)
		if m.gone {
			return m, tea.Quit
		}
		return m, m.clock.Next(Frame)
	case FrameMsg:
		if m.clock.Arrived(msg) {
			return m, m.frame(msg.At)
		}
	case tea.KeyPressMsg:
		return m, m.press(msg.String())
	}
	return m, nil
}

func (m *work) press(key string) tea.Cmd {
	if m.ending != nil {
		return nil
	}
	known := key == "ctrl+c"
	for _, k := range m.o.Keys {
		known = known || k.Key == key
	}
	switch {
	case !known:
		return nil
	case key == LogKey.Key:
		m.big = !m.big
		return m.clock.Next(Frame)
	}
	select {
	case m.pressed <- key:
	default:
	}
	return nil
}

func (m *work) frame(now time.Time) tea.Cmd {
	m.now = now
	m.tail.Step()
	rows := 0
	switch {
	case m.tail.Empty() || m.ending != nil && !m.ending.KeepLog:
	case m.ending != nil:
		rows = min(failedRows, m.tail.Len())
	case m.big:
		rows = max(min(bigLogRows, m.height-len(m.steps)-6), logRows)
	default:
		rows = logRows
	}
	m.logs.To(float64(rows))
	m.logs.Step(now)
	m.part.Step(now)
	if m.still {
		m.logs.Jump(float64(rows))
		m.tail.Flush()
		m.part.Jump(m.part.Target())
	}
	if m.ending != nil {
		rest := closing
		if m.ending.Card == nil {
			rest = Settle
		}
		if m.still || now.Sub(m.endedAt) > rest {
			m.settle()
			return tea.Quit
		}
		return m.clock.Next(Frame)
	}
	if m.still {
		return m.clock.Next(time.Second)
	}
	if m.tail.Moving() || !m.logs.Resting() || !m.part.Resting() || now.Sub(m.began) < Settle ||
		len(m.steps) > 0 && now.Sub(m.steps[len(m.steps)-1].start) < Settle {
		return m.clock.Next(Frame)
	}
	if m.o.Branch && m.s.Theme.Mixes() {
		return m.clock.Next(2 * Frame) // Light runs along the branch.
	}
	return m.clock.Next(SpinFrame)
}

// settle puts everything in its final place. If that is taller than the
// screen, the card is left to be printed, so that nothing is cut off.
func (m *work) settle() {
	m.endedAt = m.now.Add(-time.Hour)
	if all := m.draw(); m.ending.Card != nil && len(all) >= m.height {
		m.ending = &Outcome{Dot: m.ending.Dot, KeepLog: m.ending.KeepLog}
		m.overflow = all[len(m.draw()):]
	}
}

// View implements tea.Model.
func (m *work) View() tea.View { return screen(m.draw()) }

// since returns how far motion has come that begins delay after t.
func (m *work) since(t time.Time, delay, d time.Duration) float64 {
	if m.still {
		return 1
	}
	elapsed := m.now.Sub(t) - delay
	if elapsed < 0 {
		return 0
	}
	return Ease(float64(elapsed) / float64(d))
}

func (m *work) draw() []string {
	if m.gone && len(m.steps) == 0 {
		return nil
	}
	r := NewRail(m.s, false)
	if m.o.Branch {
		r.Fork()
	}
	if !m.still {
		r.Flow = m.now.Sub(m.began).Seconds() + 0.001
	}
	width := min(m.width-1, 86) - r.Indent()
	for i, step := range m.steps {
		m.step(r, step, i == len(m.steps)-1, width)
	}
	if len(m.o.Keys) > 0 {
		m.hints(r, width)
	}
	if m.ending != nil {
		m.end(r, width)
	}
	return r.Lines()
}

// hints draws the keys below the work. At the end they fade out, and the
// lines they took close before the result opens.
func (m *work) hints(r *Rail, width int) {
	s := m.s.Fade(m.since(m.began, 300*time.Millisecond, Settle))
	left := 1.0
	if m.ending != nil {
		left = 1 - m.since(m.endedAt, 0, cardDelay)
		s = m.s.Fade(left)
	}
	if left > 0.1 {
		r.Text("")
	}
	if left > 0.4 {
		r.Text(s.Keys(width, m.o.Keys...))
	}
}

func (m *work) step(r *Rail, step workStep, last bool, width int) {
	took := m.s.Quiet(elapsed(step.start, step.end, m.now))
	switch {
	case step.end.IsZero():
		right := took
		// What is happening comes before how far it is, if space is short.
		add := func(text string) {
			if Width(step.doing)+2+Width(text)+2+Width(right) <= width {
				right = text + "  " + right
			}
		}
		if m.detail != "" {
			add(m.s.Quiet(m.detail))
			if m.part.At() > 0 {
				add(m.s.Bar(10, m.part.At(), Signal))
			}
		}
		s := m.s.Fade(m.since(step.start, 0, Settle))
		r.Busy(m.s.Dot(Busy, m.now), Ends(s.In(Ink, step.doing), right, width))
	case last && m.ending != nil:
		dot, role := m.ending.Dot, Ink
		if m.ending.Card != nil && dot != Failed {
			dot, role = Done, Quiet // The card carries the state.
		}
		t := m.since(m.endedAt, 0, Settle)
		r.Node(m.s.Arriving(dot, m.now, t), Ends(m.s.Fade(0.4+0.6*t).In(role, step.done), took, width))
	default:
		t := m.since(step.end, 0, Settle)
		r.Node(m.s.Arriving(Done, m.now, t), Ends(m.s.Fade(0.4+0.6*t).In(Quiet, step.done), took, width))
	}
	if !last {
		return
	}
	rows := int(m.logs.At() + 0.5)
	log := m.tail.Lines(m.s, rows, width)
	for i := range rows {
		if i < len(log) {
			r.Text(log[i])
		} else {
			r.Text("")
		}
	}
}

// end draws the result below the steps.
func (m *work) end(r *Rail, width int) {
	e := m.ending
	if e.Card != nil {
		card := *e.Card
		card.Joined = m.o.Branch
		if card.Meter != nil {
			meter := *card.Meter
			meter.Value *= m.since(m.endedAt, cardDelay+cardOpens/2, cardFills)
			card.Meter = &meter
		}
		if e.Emblem != nil {
			emblem := *e.Emblem
			emblem.Drawn = m.since(m.endedAt, cardDelay, cardOpens+100*time.Millisecond)
			emblem.Pop = m.since(m.endedAt, cardDelay+cardOpens, 300*time.Millisecond)
			card.Side = emblem.Lines(m.s, m.now)
		}
		open := m.since(m.endedAt, cardDelay, cardOpens)
		if m.o.Branch && open > 0 {
			r.Text("")
		}
		lead := 2
		if m.o.Branch {
			lead = RailIndent
		}
		lines := Unroll(card.Render(m.s, min(m.width-1, 86)-lead), open)
		if m.o.Branch {
			r.Card(lines)
		} else {
			for _, l := range lines {
				r.Card([]string{l})
			}
		}
	}
	if e.Next != "" {
		if t := m.since(m.endedAt, cardDelay+cardOpens, Settle); t > 0 {
			r.Merge()
			r.Node(m.s.Arriving(Done, m.now, t), m.s.Fade(t).wrapNext(e.Next))
		}
	}
}

// wrapNext keeps the styles of what is next, and fades it in.
func (s Style) wrapNext(text string) string {
	if s.hidden > 0.3 {
		return s.Quiet(clean(text))
	}
	return text
}

// elapsed renders how long a step took, with tenths while it is short.
func elapsed(start, end, now time.Time) string {
	if end.IsZero() {
		end = now
	}
	d := max(end.Sub(start), 0)
	switch {
	case d < 10*time.Second && !end.Equal(now):
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}
