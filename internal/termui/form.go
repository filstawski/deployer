package termui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Option is one choice of a field.
type Option struct {
	Label string
	Value string
	// Detail is secondary text behind the label, such as "current".
	Detail string
	// State, if set, is shown as a dot in front of the label.
	State Dot
	// Tick is the short label on a scale, such as "3d".
	Tick string
	// Answer is what the option is called once it is the answer. Empty means
	// Label.
	Answer string
}

// Field is one question of a form.
type Field struct {
	Title       string
	Description string
	// Label names the answer once it is given. Empty means Title.
	Label string
	// Options makes the field a choice. Without options, it is a text input.
	Options []Option
	// Scale shows the options as points on a line, from little to much, such
	// as durations.
	Scale bool
	// Buttons shows the options next to each other, for a decision between
	// two. Danger marks the last one as one that can't be undone.
	Buttons bool
	Danger  bool
	// Value holds the default on entry and the answer on return.
	Value *string
	// Note explains what the current value leads to, such as an address or a
	// date. It is updated with every change.
	Note func(value string) string
	// Suggest returns the answer used when a text input is left empty.
	Suggest func() string
	// Validate returns why a text input's value can't be used.
	Validate func(string) error
	Secret   bool
}

// Form asks questions one after another on a rail. Answered ones stay as
// commits on it.
type Form struct {
	s      Style
	still  bool
	fields []Field
	asks   []question
	at     int

	clock         Clock
	now           time.Time
	width, height int

	opened     time.Time // When the current question took over.
	heightFrom int       // The height of the question before it.
	problem    string
	problemAt  time.Time
	ending     time.Time // When the last answer was given, or the form left.
	cancelled  bool
	inside     bool // Part of another program, which draws it.
}

// formCloses is how long the last question takes to fold up.
const formCloses = 220 * time.Millisecond

// FormDoneMsg reports that a form inside another program has ended.
type FormDoneMsg struct{ Cancelled bool }

// question is the part of a field that takes input.
type question interface {
	update(tea.Msg) tea.Cmd
	// lines draws the question. cursor is where the text cursor belongs.
	lines(s Style, width int, now time.Time) (lines []string, cursor *tea.Cursor)
	value() string
	step(now time.Time) (moving bool)
	keys() []Key
	// rest puts everything in its final place.
	rest()
}

// NewForm prepares a form.
func NewForm(s Style, still bool, fields ...Field) *Form {
	f := &Form{s: s, still: still, fields: fields, width: 80, height: 24, now: time.Now()}
	for _, field := range fields {
		f.asks = append(f.asks, newQuestion(field))
	}
	f.opened = f.now
	return f
}

// Embed makes the form part of another program, which forwards messages to
// Update, draws Lines and Keys, and is told by a FormDoneMsg when the form
// ends.
func (f *Form) Embed(width int) *Form {
	f.inside, f.width = true, width
	return f
}

// Lines draws an embedded form.
func (f *Form) Lines() []string {
	lines, _ := f.draw()
	return lines
}

// Keys are the keys an embedded form takes at the moment.
func (f *Form) Keys() []Key {
	if !f.ending.IsZero() {
		return nil
	}
	keys := append(f.asks[f.at].keys(), Key{"enter", "accept"})
	if f.at > 0 {
		keys = append(keys, Key{"shift+tab", "back"})
	}
	return append(keys, Key{"esc", "cancel"})
}

// Ask shows a form and stores the answers in the fields' values.
func (t Terminal) Ask(ctx context.Context, fields ...Field) error {
	f := NewForm(t.Style, t.Still, fields...)
	if err := t.Run(ctx, f); err != nil {
		return err
	}
	if f.cancelled {
		return ErrCancelled
	}
	return nil
}

// Init implements tea.Model.
func (f *Form) Init() tea.Cmd { return f.clock.Next(Frame) }

// Update implements tea.Model.
func (f *Form) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if !f.inside {
			f.width, f.height = Size(msg)
		}
		return f, nil
	case FrameMsg:
		if !f.clock.Arrived(msg) {
			return f, nil
		}
		return f, f.frame(msg.At)
	case tea.KeyPressMsg:
		if !f.ending.IsZero() {
			return f, nil
		}
		switch msg.String() {
		case "ctrl+c", "esc":
			f.cancelled = true
			if f.inside {
				f.ending = f.now
				return f, func() tea.Msg { return FormDoneMsg{Cancelled: true} }
			}
			return f, f.end()
		case "enter":
			return f, f.answer()
		case "shift+tab":
			if f.at > 0 {
				f.open(f.at - 1)
			}
			return f, f.clock.Next(Frame)
		}
	}
	if !f.ending.IsZero() {
		return f, nil
	}
	if _, typed := msg.(tea.KeyPressMsg); typed {
		f.problem = ""
	}
	cmd := f.asks[f.at].update(msg)
	if f.still {
		f.asks[f.at].rest()
	}
	return f, tea.Batch(cmd, f.clock.Next(Frame))
}

func (f *Form) frame(now time.Time) tea.Cmd {
	f.now = now
	moving := f.asks[f.at].step(now)
	if !f.ending.IsZero() {
		if f.still || Progress(f.ending, now, formCloses) >= 1 {
			if f.inside {
				return func() tea.Msg { return FormDoneMsg{Cancelled: f.cancelled} }
			}
			return tea.Quit
		}
		moving = true
	}
	if Progress(f.opened, now, Settle) < 1 || f.problem != "" && Progress(f.problemAt, now, Quick) < 1 {
		moving = true
	}
	if moving {
		return f.clock.Next(Frame)
	}
	return nil
}

func (f *Form) end() tea.Cmd {
	f.heightFrom = f.questionHeight()
	f.ending, f.problem = f.now, ""
	return f.clock.Next(Frame)
}

// open shows question n.
func (f *Form) open(n int) {
	f.heightFrom = f.questionHeight()
	f.at, f.problem = n, ""
	f.now = time.Now()
	f.opened = f.now
}

func (f *Form) answer() tea.Cmd {
	field, v := f.fields[f.at], strings.TrimSpace(f.asks[f.at].value())
	if v == "" && field.Suggest != nil {
		v = field.Suggest()
	} else if field.Validate != nil {
		if err := field.Validate(v); err != nil {
			f.problem, f.problemAt = err.Error(), f.now
			return f.clock.Next(Frame)
		}
	}
	*field.Value = v
	if f.at == len(f.fields)-1 {
		return f.end()
	}
	f.open(f.at + 1)
	return f.clock.Next(Frame)
}

// View implements tea.Model.
func (f *Form) View() tea.View {
	lines, cursor := f.draw()
	v := screen(lines)
	v.Cursor = cursor
	return v
}

func (f *Form) draw() ([]string, *tea.Cursor) {
	r := NewRail(f.s, false)
	labels := 0
	for _, field := range f.fields {
		labels = max(labels, Width(field.label()))
	}
	for i := range f.at {
		f.summary(r, f.s.Dot(Done, f.now), i, labels)
	}
	if !f.ending.IsZero() && !f.cancelled {
		f.summary(r, f.s.Arriving(Done, f.now, f.progress(f.ending, Settle)), f.at, labels)
	}
	if !f.ending.IsZero() {
		if f.cancelled {
			r.Node(f.s.Dot(Stopped, f.now), f.s.Quiet("Cancelled"))
		}
		left := int(float64(f.heightFrom) * (1 - f.progress(f.ending, formCloses)))
		for range left {
			r.Text("")
		}
		return r.Lines(), nil
	}

	r.Node(f.s.Dot(Asking, f.now), f.title()[0])
	body, cursor := f.question()
	// The new question takes the height of the one before it and grows or
	// shrinks to its own while it fades in.
	shown := len(body)
	if t := f.progress(f.opened, Settle); t < 1 {
		shown = f.heightFrom + int(t*float64(len(body)-f.heightFrom))
	}
	top := len(r.Lines())
	for i := range shown {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		r.Text(line)
	}
	if cursor != nil {
		if cursor.Y >= shown {
			return r.Lines(), nil
		}
		cursor.X += r.Indent()
		cursor.Y += top
	}
	return r.Lines(), cursor
}

func (f *Form) progress(start time.Time, d time.Duration) float64 {
	if f.still {
		return 1
	}
	return Progress(start, f.now, d)
}

func (f *Form) questionHeight() int {
	body, _ := f.question()
	return len(body)
}

func (f *Form) bodyWidth() int { return min(f.width-RailIndent-1, 76) }

// title is the current question's title, in as many lines as it needs.
func (f *Form) title() []string { return wrap(f.s.Bold(f.fields[f.at].Title), f.bodyWidth()) }

// question draws everything below the first line of the current question's
// title.
func (f *Form) question() ([]string, *tea.Cursor) {
	field, ask := f.fields[f.at], f.asks[f.at]
	s := f.s.Fade(f.progress(f.opened, Settle))
	width := f.bodyWidth()
	body := f.title()[1:]
	titled := len(body)
	switch {
	case f.problem != "":
		body = append(body, wrap(f.s.Fade(0.3+0.7*f.progress(f.problemAt, Quick)).Bad("✕ "+f.problem), width)...)
	case field.Description != "":
		body = append(body, wrap(s.Quiet(field.Description), width)...)
	}
	if len(body) > titled && len(field.Options) > 0 {
		body = append(body, "")
	}
	lines, cursor := ask.lines(s, width, f.now)
	if cursor != nil {
		cursor.Y += len(body)
	}
	body = append(body, lines...)
	if field.Note != nil {
		v := strings.TrimSpace(ask.value())
		if v == "" && field.Suggest != nil {
			v = field.Suggest()
		}
		body = append(body, s.Quiet(Fit(field.Note(v), width)))
	}
	if f.inside {
		return body, cursor
	}
	return append(body, "", s.Fade(0.7).Keys(width, f.Keys()...)), cursor
}

func (fl Field) label() string {
	if fl.Label != "" {
		return fl.Label
	}
	return fl.Title
}

// summary draws an answered question.
func (f *Form) summary(r *Rail, dot string, i, labels int) {
	field := f.fields[i]
	answer := *field.Value
	for _, o := range field.Options {
		if o.Value == answer {
			answer = o.Label
			if o.Answer != "" {
				answer = o.Answer
			}
		}
	}
	if field.Secret {
		answer = strings.Repeat("•", 8)
	}
	r.Fact(dot, field.label(), f.s.Bold(answer), labels, f.width)
}
