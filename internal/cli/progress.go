package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// work reports on a long-running command on stderr. A person at a terminal
// sees it move. Everywhere else, each change is printed once, which keeps CI
// and agent logs readable.
type work struct {
	live *termui.Work // nil for line by line output.
	keys chan string  // Keys pressed in the live view.

	w     io.Writer // nil when output is quiet.
	named bool      // The live view has a text that says it all.
	start time.Time
	key   string
	text  string
}

// startWork begins reporting. lines asks for line by line output even at a
// terminal, for output that other text runs between. The returned context
// ends when the person presses Ctrl+C, which a live view receives as a key.
func (a *app) startWork(ctx context.Context, o termui.WorkOptions, lines bool) (context.Context, *work) {
	w := &work{w: a.stderr, start: time.Now()}
	if a.quiet {
		w.w = nil
	}
	if a.quiet || a.json || lines || !a.env.Animate {
		return ctx, w
	}
	a.beginSession()
	w.live, w.keys = a.terminal().Work(ctx, o), make(chan string, 1)
	ctx, cancel := context.WithCancel(ctx)
	a.cleanup = append(a.cleanup, cancel)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case key := <-w.live.Pressed():
				if key == "ctrl+c" {
					cancel()
					return
				}
				select {
				case w.keys <- key:
				default:
				}
			}
		}
	}()
	return ctx, w
}

// name says what live work of a single step is about, such as "Stopping
// design-a". Line by line output has no use for it.
func (w *work) name(doing string) {
	if w.live != nil {
		w.named = true
		w.live.Step("", doing, "")
	}
}

// step reports what is being worked on. done is what it is called later.
func (w *work) step(key, doing, done string) {
	if w.live != nil {
		if !w.named || done != "" {
			w.live.Step(key, doing, done)
		}
		return
	}
	if w.w == nil || key == w.key && doing == w.text {
		return
	}
	if key != w.key {
		fmt.Fprintf(w.w, "%s (%s)\n", doing, domain.FormatDuration(time.Since(w.start)))
	}
	w.key, w.text = key, doing
}

// output passes on output of the current step: to the log of the live view,
// or as it is.
func (w *work) output(text string) {
	switch {
	case w.live != nil:
		w.live.Log(text)
	case w.w != nil:
		fmt.Fprint(w.w, text)
	}
}

// finish shows the outcome if the work is live.
func (w *work) finish(o termui.Outcome) {
	if w.live != nil {
		w.live.Finish(o)
	}
}

// failWork ends live work with an error, which then needs no further report.
// next, if there is something, says how to go on.
func (a *app) failWork(w *work, title string, err error, next string) error {
	if w.live == nil {
		return err
	}
	a.shown = err
	e := asError(err)
	if e.Code == domain.CodeWaitTimeout { // Nothing failed.
		w.finish(termui.Outcome{Dot: termui.Waiting, Text: upperFirst(e.Message), Next: hint(a.errs, e.Hint)})
		return err
	}
	card := failure(a.errs, title, e)
	w.finish(termui.Outcome{Dot: termui.Failed, Card: &card, KeepLog: true, Next: next})
	return err
}

// succeed prints a result. If the work is live and its terminal also shows
// stdout, the result becomes the end of the live view; otherwise it is
// printed as usual by human.
func (a *app) succeed(w *work, v any, o termui.Outcome, human func()) error {
	if w.live != nil && a.out.st.Enabled {
		w.finish(o)
		return nil
	}
	w.finish(termui.Outcome{Dot: termui.Done})
	return a.out.result(v, human)
}

// errDetached ends a wait because the person pressed the key for it.
var errDetached = fmt.Errorf("detached")

// detachKey and openKey are offered while a build runs.
var (
	openKey   = termui.Key{Key: "o", Does: "open"}
	detachKey = termui.Key{Key: "d", Does: "leave it running"}
)

// waitDeployment waits for an operation on a deployment and reports its
// progress. With follow, all build output is printed. It returns the
// deployment as it is once the operation finishes.
func (a *app) waitDeployment(parent context.Context, c *client.Client, op domain.Operation, timeout time.Duration, w *work, follow bool) (domain.Deployment, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	interval := time.Second
	if w.live != nil {
		interval = 500 * time.Millisecond
	}
	var offset int64
	var build buildProgress
	var last string
	for {
		current, err := c.Operation(ctx, op.ID)
		if err == nil && (follow || w.live != nil) && buildsImage(current.Kind) {
			if logs, lerr := c.Logs(ctx, op.DeploymentID, client.LogsOptions{Build: true, Offset: &offset}); lerr == nil && logs.Logs != "" {
				offset = logs.Offset
				if w.live != nil {
					w.output(build.read(logs.Logs))
					w.live.Detail(build.detail())
				} else {
					w.output(logs.Logs)
				}
			}
		}
		d, derr := c.Deployment(ctx, op.DeploymentID)
		if ctx.Err() != nil {
			why := "stopped waiting"
			if parent.Err() == nil {
				why += " after " + domain.FormatDuration(timeout)
			}
			return d, domain.Errorf(domain.CodeWaitTimeout, "%s; the operation continues on the server", why).
				WithHint("resume with: deployer operation wait %s", op.ID)
		}
		if err != nil {
			return d, err
		}
		if derr != nil {
			return d, derr
		}
		if current.Status.Done() {
			if current.Error != nil {
				return d, current.Error
			}
			return d, nil
		}
		// Between two states, an operation can look like an earlier step.
		if key, doing, done := describe(current, d); key != "" && (key == last || stepOrder[key] >= stepOrder[last]) {
			w.step(key, doing, done)
			last = key
		}
		select {
		case <-ctx.Done():
		case key := <-w.keys:
			switch {
			case key == detachKey.Key:
				return d, errDetached
			case key == openKey.Key && a.env.OpenBrowser != nil:
				a.env.OpenBrowser(d.URL)
			}
		case <-time.After(interval):
		}
	}
}

func buildsImage(kind domain.OperationKind) bool {
	return kind != domain.OpStopDeployment && kind != domain.OpDestroyDeployment && kind != domain.OpStartDeployment
}

// stepOrder is the order in which an operation goes through its steps.
var stepOrder = map[string]int{"queued": 1, "building": 2, "starting": 3}

// describe explains what an operation is doing: a key for the step, what it
// is called now, and what it is called once it is done. The key is empty when
// there is nothing new to say.
func describe(op domain.Operation, d domain.Deployment) (key, doing, done string) {
	switch {
	case d.State == domain.StateQueued:
		return "queued", "Waiting for a build slot", "Queued"
	case d.State == domain.StateBuilding && d.Uploaded():
		return "building", "Building the folder", "Built the folder"
	case d.State == domain.StateBuilding:
		return "building", "Building " + refAt(d), "Built " + refAt(d)
	case d.State == domain.StateStarting:
		return "starting", "Starting and waiting for " + d.HealthPath + " to respond", "Healthy at " + d.HealthPath
	case op.Kind == domain.OpUpdateDeployment && d.State == domain.StateRunning:
		return "building", "Building the new version; the current one keeps serving", "Built the new version"
	}
	if op.Kind == domain.OpStopDeployment || op.Kind == domain.OpDestroyDeployment {
		doing = waitingFor(op.Kind)
		return "working", doing, ""
	}
	return "", "", ""
}

func waitingFor(kind domain.OperationKind) string {
	switch kind {
	case domain.OpStopDeployment:
		return "Stopping"
	case domain.OpDestroyDeployment:
		return "Removing containers, network, and image"
	case domain.OpVerifyProject:
		return "Checking repository access"
	default:
		return "Waiting for " + string(kind)
	}
}

// waitOperation waits for any operation with a single line of progress.
func (a *app) waitOperation(ctx context.Context, c *client.Client, id string, timeout time.Duration, w *work) (domain.Operation, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.Wait(ctx, id, func(op domain.Operation) {
		if !op.Status.Done() {
			doing := waitingFor(op.Kind)
			w.step(doing, doing, "")
		}
	})
}

// buildProgress follows a BuildKit log: how many steps of the Dockerfile have
// begun, out of how many.
type buildProgress struct {
	stages map[string][2]int // Stage → steps begun and in total.
	part   float64
}

var (
	// "#8 [build 4/6] RUN npm ci", or "#8 [4/6] RUN npm ci".
	buildStep = regexp.MustCompile(`^#\d+ \[(?:([^\]]*) )?(\d+)/(\d+)\]`)
	// "#8 12.43 added 312 packages": the output of a step.
	buildOutput = regexp.MustCompile(`^#\d+ (?:\d+\.\d+ ?)?`)
	// Lines about BuildKit's own work, which say nothing about the app.
	buildNoise = regexp.MustCompile(`^#\d+ (?:\[internal\].*|transferring .*|DONE .*|sha256:.*|resolve .*|extracting .*|\.\.\.)?$`)
)

// read takes new output and returns what is worth showing of it, without
// BuildKit's prefixes.
func (b *buildProgress) read(text string) string {
	var out strings.Builder
	for line := range strings.Lines(text) {
		if m := buildStep.FindStringSubmatch(line); m != nil {
			if b.stages == nil {
				b.stages = map[string][2]int{}
			}
			at, _ := strconv.Atoi(m[2])
			of, _ := strconv.Atoi(m[3])
			b.stages[m[1]] = [2]int{max(at, b.stages[m[1]][0]), of}
		}
		if !buildNoise.MatchString(strings.TrimRight(line, "\r\n")) {
			out.WriteString(buildOutput.ReplaceAllString(line, ""))
		}
	}
	return out.String()
}

// detail is the progress in words and as a share. Another stage can appear
// late and add steps; the share then waits instead of going back.
func (b *buildProgress) detail() (string, float64) {
	at, of := 0, 0
	for _, s := range b.stages {
		at, of = at+s[0], of+s[1]
	}
	if of == 0 {
		return "", 0
	}
	b.part = max(b.part, (float64(at)-0.5)/float64(of))
	return fmt.Sprintf("step %d of %d", at, of), b.part
}
