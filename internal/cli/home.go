package cli

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

// home is what deployer does without a command: for a person at a terminal,
// the dashboard, or a welcome before they are connected. Everyone else gets
// the help.
func (a *app) home(cmd *cobra.Command) error {
	if !a.env.Animate || !a.env.Terminal || !a.canPrompt() || a.quiet {
		return cmd.Help()
	}
	ctx := cmd.Context()
	if _, err := a.resolveConnection(); err != nil {
		if e, ok := domain.AsError(err); ok && e.Code == domain.CodeUnauthenticated && a.contextName == "" {
			return a.welcome(cmd)
		}
		return err
	}
	c, err := a.client(ctx)
	if err != nil {
		return err
	}
	h := newHome(a, ctx, c)
	if err := a.terminal().Run(ctx, h); err != nil {
		return err
	}
	if h.err != nil {
		return h.err
	}
	if h.deploy {
		deploy, _, err := cmd.Root().Find([]string{"deploy"})
		if err != nil {
			return err
		}
		deploy.SetContext(ctx)
		return deploy.RunE(deploy, nil)
	}
	return nil
}

// homeView is the dashboard: all previews as branches of the server, and the
// selected one in detail. It asks the server for changes every few seconds.
type homeView struct {
	a      *app
	ctx    context.Context
	c      *client.Client
	s      termui.Style
	still  bool
	calm   time.Duration // Between two looks at the server.
	server domain.ServerStatus

	clock         termui.Clock
	now, began    time.Time
	width, height int

	rows     []*homeRow
	loaded   time.Time // When the first answer arrived.
	lost     bool      // The last request failed.
	asked    int       // The number of the last request.
	newest   int       // The number of the newest answer.
	selected string    // Deployment ID.
	picked   time.Time
	mark     termui.Glide // Follows the selected row.
	first    int          // The first row on screen.
	life     termui.Glide // The selected one's lifetime bar.

	tasks    map[string]*homeTask     // Deployment ID → what was asked of it here.
	problems map[string]*domain.Error // Deployment ID → what was refused.
	notice   string
	noticed  time.Time

	finding bool
	find    string

	form   *termui.Form // A question about the selected one.
	formAt time.Time
	answer string
	after  func(answer string) tea.Cmd

	log    homeLog
	bigLog bool
	logs   termui.Glide // 1 when the log has the whole pane.

	err    error // Why the dashboard ended.
	deploy bool  // Leave for the deploy form.
}

// homeRow is one preview in the list.
type homeRow struct {
	d       domain.Deployment
	came    time.Time
	gone    time.Time
	dot     termui.Dot
	changed time.Time // When dot became what it is.
	life    termui.Glide
}

// homeTask is an operation that was started in the dashboard.
type homeTask struct {
	op    domain.Operation
	name  string // The deployment's, which can be gone before the task is done.
	verb  string // "stopping"
	done  string // "stopped"
	build bool
}

// homeLog is the end of the selected preview's output.
type homeLog struct {
	id     string
	build  bool
	offset int64
	last   string
	tail   termui.Tail
	steps  buildProgress
	part   termui.Glide
}

// How often the server is asked: more often while something is happening.
const (
	homeCalm = 3 * time.Second
	homeBusy = 700 * time.Millisecond
	// noticeStays is how long a notice can be read.
	noticeStays = 4 * time.Second
)

func newHome(a *app, ctx context.Context, c *client.Client) *homeView {
	now := time.Now()
	return &homeView{
		a: a, ctx: ctx, c: c, s: a.errs, still: a.env.Still, now: now, began: now, width: 80, height: 24,
		calm: homeCalm, tasks: map[string]*homeTask{}, problems: map[string]*domain.Error{},
	}
}

// Messages from the server.
type (
	homePoll struct{}
	homeData struct {
		list   []domain.Deployment
		ops    map[string]domain.Operation // By deployment ID.
		server *domain.ServerStatus
		log    *homeLogData
		err    error
		number int  // Counts the requests.
		again  bool // Ask again later.
	}
	homeLogs    struct{ log *homeLogData }
	homeLogData struct {
		id    string
		build bool
		from  int64
		logs  domain.LogsResponse
	}
	homeStarted struct {
		id   string
		task *homeTask
		err  error
	}
	homeSettled  struct{ picked time.Time }
	homeExtended struct {
		d   domain.Deployment
		err error
	}
)

// Init implements tea.Model.
func (h *homeView) Init() tea.Cmd { return tea.Batch(h.clock.Next(termui.Frame), h.fetch(true)) }

// fetch asks the server for everything on screen.
func (h *homeView) fetch(again bool) tea.Cmd {
	ctx, c, needStatus := h.ctx, h.c, h.loaded.IsZero()
	ops := map[string]string{}
	for id, t := range h.tasks {
		ops[id] = t.op.ID
	}
	logs := h.wantLog()
	h.asked++
	number := h.asked
	return func() tea.Msg {
		data := homeData{again: again, number: number, ops: map[string]domain.Operation{}}
		if needStatus {
			status, err := c.Status(ctx)
			if err != nil {
				return homeData{err: err, again: again, number: number}
			}
			data.server = &status
		}
		for id, op := range ops {
			if got, err := c.Operation(ctx, op); err == nil {
				data.ops[id] = got
			}
		}
		// After the operations: one that is done has changed its deployment.
		data.list, data.err = c.Deployments(ctx, client.ListOptions{})
		if data.err == nil {
			data.log = logs.fetch(ctx, c)
		}
		return data
	}
}

// wantLog is the part of the selected preview's log that is still missing.
func (h *homeView) wantLog() *homeLogData {
	r := h.row()
	if r == nil {
		return nil
	}
	want := &homeLogData{id: r.d.ID, build: h.building(r.d) || r.d.State == domain.StateFailed && r.d.Image == ""}
	if h.log.id == want.id && h.log.build == want.build {
		want.from = h.log.offset
	}
	return want
}

// building reports whether an image is being built for a deployment.
func (h *homeView) building(d domain.Deployment) bool {
	t := h.tasks[d.ID]
	return d.State == domain.StateQueued || d.State == domain.StateBuilding || t != nil && t.build
}

func (l *homeLogData) fetch(ctx context.Context, c *client.Client) *homeLogData {
	if l == nil {
		return nil
	}
	opts := client.LogsOptions{Build: l.build}
	if l.build {
		opts.Offset = &l.from
	} else {
		opts.Lines = 100
	}
	logs, err := c.Logs(ctx, l.id, opts)
	if err != nil {
		return nil // A preview without output is nothing unusual.
	}
	l.logs = logs
	return l
}

// Update implements tea.Model.
func (h *homeView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(termui.FrameMsg); !ok {
		h.now = time.Now() // After a rest, the last frame is long ago.
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h.width, h.height = termui.Size(msg)
		if h.form != nil {
			h.form.Embed(h.paneInside())
		}
		h.follow()
	case termui.FrameMsg:
		if h.clock.Arrived(msg) {
			return h, h.frame(msg.At)
		}
	case homePoll:
		return h, h.fetch(true)
	case homeData:
		return h, h.received(msg)
	case homeSettled:
		if msg.picked != h.picked {
			return h, nil
		}
		want, c, ctx := h.wantLog(), h.c, h.ctx
		return h, func() tea.Msg { return homeLogs{want.fetch(ctx, c)} }
	case homeLogs:
		h.read(msg.log)
	case homeStarted:
		return h, h.started(msg)
	case homeExtended:
		if msg.err != nil {
			return h, h.refused(h.selected, msg.err)
		}
		if r := h.byID(msg.d.ID); r != nil {
			r.d = msg.d
		}
		text := msg.d.Name + " will stay longer"
		if end := msg.d.ExpiresAt; end != nil {
			text = msg.d.Name + " now ends " + moment(*end, h.a.env.Now())
		}
		h.say(h.s.Good("●") + " " + text)
		h.redot()
	case termui.FormDoneMsg:
		form := h.form
		h.form, h.picked = nil, h.now
		if form != nil && !msg.Cancelled && h.after != nil {
			return h, tea.Batch(h.after(h.answer), h.clock.Next(termui.Frame))
		}
	case tea.KeyPressMsg:
		return h, tea.Batch(h.press(msg), h.clock.Next(termui.Frame))
	}
	if h.form != nil {
		_, cmd := h.form.Update(msg)
		return h, tea.Batch(cmd, h.clock.Next(termui.Frame))
	}
	return h, h.clock.Next(termui.Frame)
}

// received takes in the server's answer.
func (h *homeView) received(m homeData) tea.Cmd {
	wait, before := h.calm, h.log.id
	if m.err != nil && m.number > h.newest {
		if h.loaded.IsZero() && h.ctx.Err() == nil {
			h.err = m.err // It never worked: say why, outside the dashboard.
			return tea.Quit
		}
		h.lost = true
	} else if m.err == nil {
		h.lost = false
		if m.server != nil {
			h.server = *m.server
		}
		for id, op := range m.ops {
			h.finished(id, op)
		}
		if m.number > h.newest { // Answers can overtake each other.
			h.newest = m.number
			h.merge(m.list)
		}
		h.read(m.log)
	}
	for _, r := range h.rows {
		if r.dot == termui.Busy {
			wait = min(wait, homeBusy)
		}
	}
	cmds := []tea.Cmd{h.clock.Next(termui.Frame)}
	if h.log.id != before {
		cmds = append(cmds, h.catchUp())
	}
	if m.again {
		cmds = append(cmds, tea.Tick(wait, func(time.Time) tea.Msg { return homePoll{} }))
	}
	return tea.Batch(cmds...)
}

// merge brings the rows in line with the server's list. Rows that stay keep
// their place in any motion.
func (h *homeView) merge(list []domain.Deployment) {
	first := h.loaded.IsZero()
	if first {
		h.loaded = h.now
	}
	var rows []*homeRow
	for i, d := range list {
		r := h.byID(d.ID)
		if r == nil {
			r = &homeRow{came: h.now, dot: h.dotOf(d), life: termui.NewGlide(0)}
			if first { // They grow out of the line one after another.
				r.came = h.now.Add(time.Duration(min(i, 12)) * 45 * time.Millisecond)
			}
		}
		r.d, r.gone = d, time.Time{}
		rows = append(rows, r)
	}
	// What is gone leaves from where it was.
	for i, r := range h.rows {
		if !slices.Contains(rows, r) {
			if r.gone.IsZero() {
				r.gone = h.now
			}
			if h.now.Sub(r.gone) < termui.Settle {
				rows = slices.Insert(rows, min(i, len(rows)), r)
			}
		}
	}
	h.rows = rows
	h.redot()
	h.settleSelection()
}

// redot notices previews whose state has changed.
func (h *homeView) redot() {
	for _, r := range h.rows {
		if dot := h.dotOf(r.d); dot != r.dot {
			r.dot, r.changed = dot, h.now
		}
		r.life.To(h.lifeOf(r.d))
	}
	h.aim()
}

func (h *homeView) lifeOf(d domain.Deployment) float64 {
	if d.State != domain.StateRunning {
		return 0
	}
	return life(d, h.a.env.Now())
}

// aim points the selected one's bar at its lifetime.
func (h *homeView) aim() {
	if r := h.row(); r != nil {
		h.life.To(h.lifeOf(r.d))
	}
}

func (h *homeView) dotOf(d domain.Deployment) termui.Dot {
	if h.tasks[d.ID] != nil {
		return termui.Busy
	}
	return dotFor(d, h.a.env.Now())
}

// stateOf says in a few words what a deployment's dot shows.
func (h *homeView) stateOf(d domain.Deployment) string {
	if t := h.tasks[d.ID]; t != nil {
		return t.verb
	}
	if d.State == domain.StateRunning && d.ExpiresAt != nil {
		return timeLeft(*d.ExpiresAt, h.a.env.Now())
	}
	return string(d.State)
}

// shown are the rows that match what is searched for.
func (h *homeView) shown() []*homeRow {
	if h.find == "" {
		return h.rows
	}
	var out []*homeRow
	for _, r := range h.rows {
		if strings.Contains(strings.ToLower(r.d.Name+" "+r.d.Ref+" "+r.d.Project), strings.ToLower(h.find)) {
			out = append(out, r)
		}
	}
	return out
}

func (h *homeView) byID(id string) *homeRow {
	for _, r := range h.rows {
		if r.d.ID == id {
			return r
		}
	}
	return nil
}

// row is the selected row, or nil.
func (h *homeView) row() *homeRow { return h.byID(h.selected) }

func (h *homeView) position() int {
	return slices.IndexFunc(h.shown(), func(r *homeRow) bool { return r.d.ID == h.selected })
}

// settleSelection keeps the selection on a row that exists: if the selected
// one is gone, on the one that took its place.
func (h *homeView) settleSelection() {
	rows := h.shown()
	at := h.position()
	if at >= 0 && rows[at].gone.IsZero() {
		h.mark.To(float64(at))
		h.follow()
		return
	}
	for _, i := range []int{at + 1, at - 1, 0} {
		if i >= 0 && i < len(rows) && rows[i].gone.IsZero() {
			h.choose(rows[i].d.ID)
			return
		}
	}
	h.selected = ""
}

// choose selects a deployment.
func (h *homeView) choose(id string) {
	if id == h.selected {
		return
	}
	fresh := h.selected == ""
	h.selected, h.picked = id, h.now
	at := float64(max(h.position(), 0))
	if h.mark.To(at); fresh {
		h.mark.Jump(at)
	}
	h.log = homeLog{id: id, part: termui.NewGlide(0)}
	h.aim()
	h.follow()
}

// follow scrolls the selected row into view.
func (h *homeView) follow() {
	fit := h.layout().rows
	at := max(h.position(), 0)
	if fit == 0 {
		return
	}
	h.first = max(min(h.first, at), at-fit+1)
	h.first = max(min(h.first, len(h.shown())-fit), 0)
}

func (h *homeView) move(by int) tea.Cmd {
	rows := h.shown()
	at := h.position() + by
	if len(rows) == 0 {
		return nil
	}
	at = min(max(at, 0), len(rows)-1)
	if rows[at].d.ID == h.selected {
		return nil
	}
	h.choose(rows[at].d.ID)
	return h.catchUp()
}

// catchUp fetches the log of a newly selected preview, unless the selection
// moves on within a moment.
func (h *homeView) catchUp() tea.Cmd {
	picked := h.picked
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return homeSettled{picked} })
}

// read adds new output to the log on screen.
func (h *homeView) read(l *homeLogData) {
	if l == nil || l.id != h.selected {
		return
	}
	if h.log.id != l.id || h.log.build != l.build {
		h.log = homeLog{id: l.id, build: l.build, part: termui.NewGlide(0)}
	}
	if !l.build {
		// Only whole output can be read. What is new follows what was there.
		fresh := l.logs.Logs
		if at := strings.LastIndex(fresh, h.log.last); h.log.last != "" && at >= 0 {
			fresh = fresh[at+len(h.log.last):]
		} else {
			h.log.tail = termui.Tail{}
		}
		first := h.log.last == ""
		h.log.tail.Add(fresh)
		if first {
			h.log.tail.Flush()
		}
		h.log.last = l.logs.Logs[max(len(l.logs.Logs)-400, 0):]
		return
	}
	if l.from != h.log.offset {
		return // Another request was faster.
	}
	h.log.offset = l.logs.Offset
	h.log.tail.Add(h.log.steps.read(l.logs.Logs))
	if l.from == 0 {
		h.log.tail.Flush()
	}
	_, part := h.log.steps.detail()
	h.log.part.To(part)
}

// say shows a notice for a while.
func (h *homeView) say(text string) { h.notice, h.noticed = text, h.now }

func (h *homeView) refused(id string, err error) tea.Cmd {
	h.problems[id] = asError(err)
	h.picked = h.now
	return h.clock.Next(termui.Frame)
}

// start runs an operation on the selected deployment.
func (h *homeView) start(t homeTask, submit func(ctx context.Context, id, key string) (domain.Operation, error)) tea.Cmd {
	r, ctx := h.row(), h.ctx
	if r == nil || h.tasks[r.d.ID] != nil {
		return nil
	}
	id := r.d.ID
	t.name = r.d.Name
	delete(h.problems, id)
	h.tasks[id] = &t // Shown at once; the server confirms.
	h.redot()
	if t.build {
		h.log = homeLog{id: id, build: true, part: termui.NewGlide(0)}
	}
	return func() tea.Msg {
		op, err := submit(ctx, id, "home-"+domain.RandomString(16))
		done := t
		done.op = op
		return homeStarted{id: id, task: &done, err: err}
	}
}

func (h *homeView) started(m homeStarted) tea.Cmd {
	if m.err != nil {
		delete(h.tasks, m.id)
		h.redot()
		return h.refused(m.id, m.err)
	}
	h.tasks[m.id] = m.task
	return tea.Batch(h.fetch(false), h.clock.Next(termui.Frame))
}

// finished reports how an operation ended, once it has.
func (h *homeView) finished(id string, op domain.Operation) {
	t := h.tasks[id]
	if t == nil || op.ID != t.op.ID || !op.Status.Done() {
		return
	}
	delete(h.tasks, id)
	if op.Error != nil {
		h.problems[id] = op.Error
		h.say(h.s.Bad("✕") + " " + t.name + " could not be " + t.done)
		return
	}
	h.say(h.s.Good("●") + " " + t.name + " is " + t.done)
}

// frame advances everything that moves.
func (h *homeView) frame(now time.Time) tea.Cmd {
	h.now = now
	moving := now.Sub(h.began) < termui.Settle || !h.loaded.IsZero() && now.Sub(h.loaded) < 1200*time.Millisecond ||
		now.Sub(h.picked) < termui.Settle || h.notice != "" && now.Sub(h.noticed) < termui.Settle
	step := func(g *termui.Glide) {
		g.Step(now)
		if h.still {
			g.Jump(g.Target())
		}
		moving = moving || !g.Resting()
	}
	step(&h.mark)
	step(&h.life)
	step(&h.log.part)
	big := 0.0
	if h.bigLog {
		big = 1
	}
	h.logs.To(big)
	step(&h.logs)
	if h.log.tail.Moving() {
		h.log.tail.Step()
		moving = true
	}
	if h.still {
		h.log.tail.Flush()
	}
	busy := h.loaded.IsZero() || h.lost
	var rows []*homeRow
	for _, r := range h.rows {
		step(&r.life)
		busy = busy || r.dot == termui.Busy
		moving = moving || now.Sub(r.came) < termui.Settle || now.Sub(r.changed) < termui.Settle || !r.gone.IsZero()
		if r.gone.IsZero() || now.Sub(r.gone) < termui.Settle {
			rows = append(rows, r)
		}
	}
	if len(rows) != len(h.rows) {
		h.rows = rows
		h.settleSelection()
	}
	if h.notice != "" && now.Sub(h.noticed) > noticeStays+termui.Settle {
		h.notice = ""
	}
	switch {
	case h.still && (busy || h.notice != ""):
		return h.clock.Next(time.Second)
	case h.still && moving:
		return h.clock.Next(termui.Settle)
	case h.still:
		return nil
	case moving:
		return h.clock.Next(termui.Frame)
	case busy:
		return h.clock.Next(2 * termui.Frame)
	case h.notice != "":
		if left := noticeStays - now.Sub(h.noticed); left > 0 {
			return h.clock.Next(left)
		}
		return h.clock.Next(termui.Frame)
	default:
		return nil
	}
}

// press answers a key.
func (h *homeView) press(key tea.KeyPressMsg) tea.Cmd {
	name := key.String()
	if name == "ctrl+c" {
		return tea.Quit
	}
	if h.form != nil {
		if name == "q" { // None of the questions takes text.
			key = tea.KeyPressMsg{Code: tea.KeyEscape}
		}
		_, cmd := h.form.Update(key)
		return cmd
	}
	if h.finding {
		return h.typeFind(key)
	}
	switch name {
	case "q":
		return tea.Quit
	case "esc":
		switch {
		case h.bigLog:
			h.bigLog = false
		case h.find != "":
			return h.search("")
		default:
			return tea.Quit
		}
		return nil
	case "up", "k":
		return h.move(-1)
	case "down", "j":
		return h.move(1)
	case "pgup":
		return h.move(-max(h.layout().rows, 1))
	case "pgdown":
		return h.move(max(h.layout().rows, 1))
	case "home", "g":
		return h.move(-len(h.rows))
	case "end", "G":
		return h.move(len(h.rows))
	case "n":
		h.deploy = true
		return tea.Quit
	case "/":
		h.finding = len(h.rows) > 0
		return nil
	}
	r := h.row()
	if r == nil || !r.gone.IsZero() {
		return nil
	}
	for _, act := range h.actions(r.d) {
		if act.key.Key == name || act.also == name {
			return act.run()
		}
	}
	return nil
}

func (h *homeView) typeFind(key tea.KeyPressMsg) tea.Cmd {
	switch name := key.String(); {
	case name == "esc":
		h.finding = false
		return h.search("")
	case name == "enter":
		h.finding = false
	case name == "up":
		return h.move(-1)
	case name == "down":
		return h.move(1)
	case name == "backspace":
		if runes := []rune(h.find); len(runes) > 0 {
			return h.search(string(runes[:len(runes)-1]))
		}
	case key.Text != "":
		return h.search(h.find + key.Text)
	}
	return nil
}

func (h *homeView) search(text string) tea.Cmd {
	h.find, h.first = text, 0
	before := h.selected
	h.settleSelection()
	if h.selected == before {
		return nil
	}
	return h.catchUp()
}

// homeAction is something that can be done with the selected preview.
type homeAction struct {
	key  termui.Key
	also string // Another key for it.
	run  func() tea.Cmd
}

// actions are what the selected preview's state allows.
func (h *homeView) actions(d domain.Deployment) []homeAction {
	var out []homeAction
	add := func(key, also, does string, run func() tea.Cmd) {
		out = append(out, homeAction{termui.Key{Key: key, Does: does}, also, run})
	}
	expired := d.ExpiredAt(h.a.env.Now())
	if open := h.a.env.OpenBrowser; open != nil {
		add("enter", "o", "open", func() tea.Cmd {
			h.say(h.s.Signal("●") + " Opening " + strings.TrimPrefix(d.URL, "https://"))
			return func() tea.Msg { open(d.URL); return nil }
		})
	}
	if h.tasks[d.ID] == nil && (d.State == domain.StateRunning || d.State == domain.StateStopped || d.State == domain.StateFailed) && !expired {
		add("u", "", "update", func() tea.Cmd {
			return h.start(homeTask{verb: "updating", done: "updated", build: true}, func(ctx context.Context, id, key string) (domain.Operation, error) {
				if !d.Uploaded() {
					return h.c.Update(ctx, id, domain.UpdateDeploymentRequest{}, key)
				}
				f, err := h.a.folderOf(ctx, d)
				if err != nil {
					return domain.Operation{}, err
				}
				return h.a.updateFromFolder(ctx, h.c, d, f, key, &work{})
			})
		})
	}
	switch {
	case h.tasks[d.ID] != nil:
	case d.State == domain.StateRunning:
		add("s", "", "stop", func() tea.Cmd {
			return h.start(homeTask{verb: "stopping", done: "stopped"}, h.c.Stop)
		})
	case (d.State == domain.StateStopped || d.State == domain.StateFailed) && d.Image != "" && !expired:
		add("s", "", "start", func() tea.Cmd {
			return h.start(homeTask{verb: "starting", done: "running"}, h.c.Start)
		})
	}
	add("e", "", "extend", func() tea.Cmd { return h.extend(d) })
	add("l", "", "log", func() tea.Cmd { h.bigLog = !h.bigLog; return nil })
	add("c", "", "copy link", func() tea.Cmd {
		h.say(h.s.Signal("●") + " Copied " + strings.TrimPrefix(d.URL, "https://"))
		return tea.SetClipboard(d.URL)
	})
	add("x", "delete", "destroy", func() tea.Cmd {
		return h.question(destroyField(d, &h.answer), func(answer string) tea.Cmd {
			if answer != "yes" {
				return nil
			}
			return h.start(homeTask{verb: "removing", done: "gone"}, h.c.Destroy)
		})
	})
	return out
}

func (h *homeView) extend(d domain.Deployment) tea.Cmd {
	field, err := h.a.extensionField(h.server.Deployments, d, &h.answer)
	if err != nil {
		return h.refused(d.ID, err)
	}
	ctx, c := h.ctx, h.c
	return h.question(field, func(answer string) tea.Cmd {
		return func() tea.Msg {
			d, err := c.Extend(ctx, d.ID, seconds(answer))
			return homeExtended{d, err}
		}
	})
}

// question asks something about the selected preview in its pane.
func (h *homeView) question(f termui.Field, after func(answer string) tea.Cmd) tea.Cmd {
	delete(h.problems, h.selected)
	h.bigLog = false
	h.form = termui.NewForm(h.s, h.still, f).Embed(h.paneInside())
	h.formAt, h.after = h.now, after
	return h.form.Init()
}
