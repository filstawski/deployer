package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

func (a *app) listCommand() *cobra.Command {
	var project string
	var all bool
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List deployments",
		Args:    exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			list, err := c.Deployments(cmd.Context(), client.ListOptions{Project: project, All: all})
			if err != nil {
				return err
			}
			return a.out.result(list, func() {
				if len(list) == 0 {
					a.out.line("No deployments. Create one with: %s", a.out.st.Signal("deployer deploy"))
					return
				}
				if a.out.st.Enabled {
					a.out.line("%s", strings.Join(a.deploymentRows(list, a.out.width), "\n"))
					return
				}
				rows := make([][]string, len(list))
				for i, d := range list {
					rows[i] = []string{d.Name, d.Project, d.Ref, string(d.State), a.out.shortWhen(d.ExpiresAt), d.URL}
				}
				a.out.table([]string{"NAME", "PROJECT", "REF", "STATE", "EXPIRES", "URL"}, rows)
			})
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "only this project")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "include destroyed deployments")
	cmd.RegisterFlagCompletionFunc("project", a.completeProjects)
	return cmd
}

// deploymentRows lists deployments for a person: one line each, with a bar for
// the lifetime. Where that doesn't fit, the address moves to a second line.
func (a *app) deploymentRows(list []domain.Deployment, width int) []string {
	const bar = 10
	st, now := a.out.st, a.env.Now()
	names, refs, urls, projects := 0, 0, 0, false
	for _, d := range list {
		names, refs, urls = max(names, len(d.Name)), max(refs, len(d.Ref)), max(urls, len(d.URL))
		projects = projects || d.Project != list[0].Project
	}
	names, refs = min(names, 40), min(refs, 24)

	// On a narrow terminal, the address moves below. Then the bars go, then
	// how long a stopped one is kept, and then the branches.
	bars, brief, branches := true, false, true
	state := func(d domain.Deployment) string {
		switch {
		case brief && d.State != domain.StateRunning:
			return st.Quiet(string(d.State))
		case bars && d.State == domain.StateRunning:
			return st.Bar(bar, life(d, now), lifeRole(d, now)) + "  " + st.Quiet(stateText(d, now))
		}
		return st.Quiet(stateText(d, now))
	}
	states := func() (w int) {
		for _, d := range list {
			w = max(w, termui.Width(state(d)))
		}
		return w
	}
	tooWide := func() bool { return width > 0 && 3+names+3+refs+3+states() > width }
	single := width == 0 || 3+names+3+refs+3+states()+3+urls <= width
	for _, give := range []func(){func() { bars = false }, func() { brief = true }, func() { branches = false }} {
		if tooWide() {
			give()
		}
	}
	if !branches {
		names = min(names, max(width-6-states(), 8))
	}

	var rows []string
	column := states()
	for _, d := range list {
		row := st.Dot(dotFor(d, now), now) + "  " + termui.Pad(st.Bold(termui.Fit(d.Name, names)), names) + "   "
		if branches {
			ref := d.Ref
			if projects {
				ref = d.Project + " " + d.Ref
			}
			row += termui.Pad(st.Quiet(termui.Fit(ref, refs)), refs) + "   "
		}
		row += state(d)
		if single {
			rows = append(rows, termui.Pad(row, 3+names+3+refs+3+column)+"   "+st.Link(d.URL))
			continue
		}
		rows = append(rows, row)
		for _, line := range termui.Wrap(st.Link(d.URL), max(width-3, 1)) {
			rows = append(rows, "   "+line)
		}
	}
	return rows
}

// live keeps deployments that still exist.
func live(d domain.Deployment) bool { return d.State.Live() }

func (a *app) inspectCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "inspect [NAME]",
		Aliases:           []string{"show"},
		Short:             "Show a deployment's details",
		Args:              maxArgs(1),
		ValidArgsFunction: a.completeDeployments(nil),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.needsName(args, "inspect"); err != nil {
				return err
			}
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			ref, err := a.deploymentArg(cmd.Context(), c, args, "inspect", nil)
			if err != nil {
				return err
			}
			d, err := c.Deployment(cmd.Context(), ref)
			if err != nil {
				return err
			}
			return a.out.result(d, func() { a.printDeployment(d) })
		},
	}
}

func (a *app) printDeployment(d domain.Deployment) {
	st := a.out.st
	lifetime := ""
	if d.ExpiresAt == nil && d.State.InProgress() {
		lifetime = domain.FormatDuration(d.TTL()) + " once ready"
	}
	if !st.Enabled {
		a.out.fields([][2]string{
			{"Name", d.Name}, {"ID", d.ID}, {"Project", d.Project}, {"URL", d.URL},
			{"State", string(d.State)}, {"Ref", refAt(d)},
			{"Created", a.out.when(&d.CreatedAt)}, {"Ready", a.out.when(d.ReadyAt)},
			{"Expires", a.out.when(d.ExpiresAt)}, {"Removed", a.out.when(d.PurgeAt)},
			{"Lifetime", lifetime}, {"Error", errorText(d.Error)},
		})
		if d.Error != nil && d.Error.Hint != "" {
			a.out.line("\n%s", d.Error.Hint)
		}
		return
	}
	card, emblem := a.liveCard(st, d, d.Name)
	card.Title += st.Quiet("  " + string(d.State))
	card.Side = emblem.Lines(st, a.env.Now())
	card.Fields = append(card.Fields, [][2]string{
		{"Project", d.Project}, {"Created", ago(d.CreatedAt, a.env.Now())},
		{"Lifetime", lifetime}, {"ID", st.Quiet(d.ID)},
	}...)
	if d.State != domain.StateRunning && d.PurgeAt != nil {
		card.Fields = append(card.Fields, [2]string{"Kept until", moment(*d.PurgeAt, a.env.Now())})
	}
	if d.Error != nil {
		card.Notes = append(card.Notes, st.Bad(d.Error.Message))
		if d.Error.Hint != "" {
			card.Notes = append(card.Notes, hint(st, d.Error.Hint))
		}
	}
	a.out.details(card)
}

func (a *app) logsCommand() *cobra.Command {
	var build, follow bool
	var lines int
	cmd := &cobra.Command{
		Use:               "logs [NAME]",
		Short:             "Show a deployment's app or build output",
		ValidArgsFunction: a.completeDeployments(live),
		Example: `  deployer logs design-a
  deployer logs design-a --build --follow`,
		Args: maxArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if follow && !build {
				return usage("--follow works with --build")
			}
			ctx := cmd.Context()
			if err := a.needsName(args, "logs"); err != nil {
				return err
			}
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			ref, err := a.deploymentArg(ctx, c, args, "see logs of", live)
			if err != nil {
				return err
			}
			if !follow {
				logs, err := c.Logs(ctx, ref, client.LogsOptions{Build: build, Lines: lines})
				if err != nil {
					return err
				}
				return a.out.result(logs, func() { fmt.Fprint(a.out.raw, logs.Logs) })
			}
			return a.followBuild(ctx, c, ref)
		},
	}
	cmd.Flags().BoolVar(&build, "build", false, "show the build log instead of the app's output")
	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "keep printing the build log until the build ends")
	cmd.Flags().IntVarP(&lines, "lines", "n", 200, "number of lines from the end")
	return cmd
}

func (a *app) followBuild(ctx context.Context, c *client.Client, ref string) error {
	var offset int64
	for {
		logs, err := c.Logs(ctx, ref, client.LogsOptions{Build: true, Offset: &offset})
		if err != nil && domain.CodeOf(err) != domain.CodeNotFound {
			return err
		}
		fmt.Fprint(a.out.raw, logs.Logs)
		if logs.Offset > 0 {
			offset = logs.Offset
		}
		d, err := c.Deployment(ctx, ref)
		if err != nil {
			return err
		}
		if d.State != domain.StateQueued && d.State != domain.StateBuilding && logs.Logs == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}

func (a *app) openCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "open [NAME]",
		Short:             "Open a deployment in the browser",
		Args:              maxArgs(1),
		ValidArgsFunction: a.completeDeployments(live),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.needsName(args, "open"); err != nil {
				return err
			}
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			ref, err := a.deploymentArg(cmd.Context(), c, args, "open", live)
			if err != nil {
				return err
			}
			d, err := c.Deployment(cmd.Context(), ref)
			if err != nil {
				return err
			}
			if a.env.OpenBrowser != nil && a.env.Interactive && !a.json {
				if err := a.env.OpenBrowser(d.URL); err != nil {
					a.warn("could not open a browser: %v", err)
				}
			}
			return a.out.result(map[string]string{"url": d.URL}, func() { a.out.line("%s", a.out.st.URL(d.URL)) })
		},
	}
}

// lifecycle describes stop, start, or destroy, which queue an operation and
// wait for it by default.
type lifecycle struct {
	use, short, long string
	verb, done       string
	doing            string
	submit           func(c *client.Client, ctx context.Context, ref, key string) (domain.Operation, error)
	// keep selects the deployments offered when no name is given.
	keep func(domain.Deployment) bool
	// confirm asks before going ahead.
	confirm bool
	// result is the dot of a deployment this succeeded for.
	result termui.Dot
}

func (a *app) lifecycleCommand(l lifecycle) *cobra.Command {
	var detach, yes bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:               l.use + " [NAME]",
		Short:             l.short,
		Long:              l.long,
		Args:              maxArgs(1),
		ValidArgsFunction: a.completeDeployments(l.keep),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := a.needsName(args, l.use); err != nil {
				return err
			}
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			ref, err := a.deploymentArg(ctx, c, args, l.verb, l.keep)
			if err != nil {
				return err
			}
			if l.confirm && !yes {
				if err := a.confirmDestroy(ctx, c, ref); err != nil {
					return err
				}
			}
			op, err := l.submit(c, ctx, ref, "cli-"+domain.RandomString(16))
			if err != nil {
				return err
			}
			if detach {
				return a.out.result(op, func() { a.out.line("Queued operation %s", op.ID) })
			}
			waiting, w := a.startWork(ctx, termui.WorkOptions{}, false)
			w.name(l.doing + " " + ref)
			d, err := a.waitDeployment(waiting, c, op, timeout, w, false)
			if err != nil {
				return a.failWork(w, "Could not "+l.verb+" "+ref, err, "")
			}
			done := a.out.st.Bold(d.Name) + " " + l.done
			return a.succeed(w, d, termui.Outcome{Dot: l.result, Text: done}, func() { a.out.success("%s", done) })
		},
	}
	cmd.Flags().BoolVarP(&detach, "detach", "d", false, "return once the operation is queued")
	cmd.Flags().DurationVar(&timeout, "timeout", 10*time.Minute, "how long to wait")
	if l.confirm {
		cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	}
	return cmd
}

func (a *app) stopCommand() *cobra.Command {
	return a.lifecycleCommand(lifecycle{
		use: "stop", short: "Stop a running deployment", verb: "stop", doing: "Stopping", done: "stopped", result: termui.Stopped,
		long:   "Stop a deployment's container. Visitors see an offline page. Its lifetime keeps running; start it again with deployer start.",
		submit: (*client.Client).Stop,
		keep:   func(d domain.Deployment) bool { return d.State == domain.StateRunning },
	})
}

func (a *app) startCommand() *cobra.Command {
	return a.lifecycleCommand(lifecycle{
		use: "start", short: "Start a stopped or failed deployment", verb: "start", doing: "Starting", done: "is running", result: termui.Running,
		long:   "Start a deployment again from its built image, without rebuilding. An expired deployment must be extended first.",
		submit: (*client.Client).Start,
		keep: func(d domain.Deployment) bool {
			return (d.State == domain.StateStopped || d.State == domain.StateFailed) && d.Image != "" && !d.ExpiredAt(time.Now())
		},
	})
}

func (a *app) destroyCommand() *cobra.Command {
	cmd := a.lifecycleCommand(lifecycle{
		use: "destroy", short: "Remove a deployment and its resources", verb: "destroy", doing: "Removing", done: "was destroyed", result: termui.Done,
		long:    "Remove a deployment's container, network, image, and logs, and release its name. This cancels a build in progress.",
		submit:  (*client.Client).Destroy,
		keep:    live,
		confirm: true,
	})
	cmd.Aliases = []string{"rm"}
	return cmd
}

// confirmDestroy asks before destroying. Without a terminal, --yes is
// required.
func (a *app) confirmDestroy(ctx context.Context, c *client.Client, ref string) error {
	if !a.canPrompt() {
		return usage("destroying needs confirmation; pass --yes")
	}
	d, err := c.Deployment(ctx, ref)
	if err != nil {
		return err
	}
	var answer string
	err = a.ask(ctx, destroyField(d, &answer))
	ok := answer == "yes"
	if err != nil {
		return err
	}
	if !ok {
		err := domain.Errorf(domain.CodeClient, "cancelled; %s was not destroyed", d.Name)
		if a.env.Animate {
			a.node(a.errs.Dot(dotFor(d, a.env.Now()), a.env.Now()), a.errs.Bold(d.Name)+" stays")
			a.shown = err
		}
		return err
	}
	return nil
}

// destroyField asks whether to destroy a deployment. The answer is "yes" or
// "no".
func destroyField(d domain.Deployment, answer *string) termui.Field {
	*answer = "no"
	return termui.Field{
		Title: "Destroy " + d.Name + "?", Description: "The preview, its address, and everything in it are removed. This can't be undone.",
		Label: "Destroy", Buttons: true, Danger: true, Value: answer,
		Options: []termui.Option{{Label: "Keep it", Value: "no", Answer: "no"}, {Label: "Destroy", Value: "yes", Answer: d.Name}},
	}
}

// durations are the common lifetimes offered in prompts, as far as the
// server's maximum allows.
var durations = []time.Duration{time.Hour, 4 * time.Hour, 24 * time.Hour, 72 * time.Hour, 168 * time.Hour, 336 * time.Hour, 720 * time.Hour}

// durationLabel names a duration for people: "4 hours", "3 days", "2 weeks".
func durationLabel(d time.Duration) string {
	unit := func(n time.Duration, name string) string {
		if n == 1 {
			return "1 " + name
		}
		return fmt.Sprintf("%d %ss", n, name)
	}
	const day, week = 24 * time.Hour, 7 * 24 * time.Hour
	switch {
	case d%week == 0 && d/week <= 4:
		return unit(d/week, "week")
	case d%day == 0:
		return unit(d/day, "day")
	case d%time.Hour == 0:
		return unit(d/time.Hour, "hour")
	default:
		return domain.FormatDuration(d)
	}
}

// durationOptions offers the common durations up to limit, in order, plus
// the durations in marks, with their mark as detail. Values are seconds.
func durationOptions(limit time.Duration, marks map[time.Duration]string) []termui.Option {
	set := map[time.Duration]bool{}
	for d := range marks {
		set[d] = true
	}
	for _, d := range durations {
		if d <= limit {
			set[d] = true
		}
	}
	sorted := slices.Sorted(maps.Keys(set))
	options := make([]termui.Option, 0, len(sorted))
	for _, d := range sorted {
		options = append(options, termui.Option{
			Label: durationLabel(d), Detail: marks[d], Tick: domain.FormatDuration(d),
			Value: strconv.FormatInt(int64(d.Seconds()), 10),
		})
	}
	return options
}

func (a *app) extendCommand() *cobra.Command {
	var by string
	cmd := &cobra.Command{
		Use:   "extend [NAME] [--by DURATION]",
		Short: "Lengthen a deployment's lifetime",
		Long: `Lengthen a deployment's lifetime. An expired deployment that has not been
removed yet gets a new lifetime starting now; start it again with deployer start.`,
		Example:           "  deployer extend design-a --by 2d",
		Args:              maxArgs(1),
		ValidArgsFunction: a.completeDeployments(live),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if by == "" && !a.canPrompt() {
				return usage("--by is required, such as --by 1d")
			}
			var dur time.Duration
			if by != "" {
				var err error
				if dur, err = domain.ParseDuration(by); err != nil {
					return usage("--by: %v", err)
				}
			}
			if err := a.needsName(args, "extend"); err != nil {
				return err
			}
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			ref, err := a.deploymentArg(ctx, c, args, "extend", live)
			if err != nil {
				return err
			}
			if by == "" {
				if dur, err = a.askExtension(ctx, c, ref); err != nil {
					return err
				}
			}
			d, err := c.Extend(ctx, ref, dur)
			if err != nil {
				return err
			}
			return a.out.result(d, func() {
				st := a.out.st
				if d.ExpiresAt == nil {
					a.out.success("%s will run for %s once ready", st.Bold(d.Name), domain.FormatDuration(d.TTL()))
					return
				}
				if !st.Enabled {
					a.out.success("%s now expires %s", d.Name, a.out.when(d.ExpiresAt))
				} else {
					a.out.success("%s now ends %s  %s", st.Bold(d.Name), st.Bold(moment(*d.ExpiresAt, a.env.Now())), st.Quiet(timeLeft(*d.ExpiresAt, a.env.Now())))
				}
				if d.State == domain.StateStopped {
					a.out.line("  Start it again with: %s", st.Signal("deployer start "+d.Name))
				}
			})
		},
	}
	cmd.Flags().StringVar(&by, "by", "", "how much longer, such as 4h or 2d")
	cmd.RegisterFlagCompletionFunc("by", completeFixed("1h", "4h", "1d", "3d", "7d", "30d"))
	return cmd
}

// askExtension asks by how much to extend a deployment.
func (a *app) askExtension(ctx context.Context, c *client.Client, ref string) (time.Duration, error) {
	status, err := c.Status(ctx)
	if err != nil {
		return 0, err
	}
	d, err := c.Deployment(ctx, ref)
	if err != nil {
		return 0, err
	}
	var choice string
	field, err := a.extensionField(status.Deployments, d, &choice)
	if err != nil {
		return 0, err
	}
	if err := a.ask(ctx, field); err != nil {
		return 0, err
	}
	return seconds(choice), nil
}

// extensionField offers extensions up to what the server's maximum lifetime
// still allows for a deployment. The answer is in seconds.
func (a *app) extensionField(limits domain.DeploymentsStatus, d domain.Deployment, choice *string) (termui.Field, error) {
	now := a.env.Now()
	limit := time.Duration(limits.MaxTTL) * time.Second
	headroom, from := limit-d.TTL(), now
	if d.ExpiresAt != nil {
		headroom = limit - max(d.ExpiresAt.Sub(now), 0)
		if d.ExpiresAt.After(now) {
			from = *d.ExpiresAt
		}
	}
	headroom = headroom.Truncate(time.Minute)
	if headroom < time.Minute {
		return termui.Field{}, domain.Errorf(domain.CodeInvalidInput, "%s already has the longest lifetime this server allows (%s)", d.Name, domain.FormatDuration(limit)).
			WithHint("an administrator can raise deployments.max_ttl in /etc/deployer/server.yaml")
	}
	options := durationOptions(headroom, map[time.Duration]string{headroom: "as long as allowed"})
	options[len(options)-1].Tick = "max"
	*choice = options[len(options)-1].Value
	for _, o := range options {
		if o.Value == "86400" {
			*choice = o.Value
		}
	}
	field := termui.Field{Title: "Extend " + d.Name + " by how long?", Label: "Extend", Options: options, Scale: true, Value: choice}
	if d.ExpiresAt != nil {
		field.Note = func(v string) string { return "Until " + moment(from.Add(seconds(v)), a.env.Now()) }
	}
	return field, nil
}

// seconds is the duration behind an option's value.
func seconds(value string) time.Duration {
	n, _ := strconv.ParseInt(value, 10, 64)
	return time.Duration(n) * time.Second
}

func (a *app) operationCommand() *cobra.Command {
	cmd := group("operation", "Inspect or wait for an operation", "op")
	show := &cobra.Command{
		Use:   "show ID",
		Short: "Show an operation",
		Args:  exactArgs(1, "ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			op, err := c.Operation(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return a.out.result(op, func() { a.printOperation(op) })
		},
	}
	var timeout time.Duration
	wait := &cobra.Command{
		Use:   "wait ID",
		Short: "Wait for an operation to finish",
		Args:  exactArgs(1, "ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			if a.env.Animate && !a.quiet && !a.json {
				if op, err := c.Operation(cmd.Context(), args[0]); err == nil && op.DeploymentID != "" && buildsImage(op.Kind) && !op.Status.Done() {
					return a.rejoin(cmd.Context(), c, op, timeout)
				}
			}
			waiting, w := a.startWork(cmd.Context(), termui.WorkOptions{}, false)
			op, err := a.waitOperation(waiting, c, args[0], timeout, w)
			if err != nil {
				return a.failWork(w, "The operation failed", err, "")
			}
			w.finish(termui.Outcome{Dot: termui.Done})
			return a.out.result(op, func() { a.printOperation(op) })
		},
	}
	wait.Flags().DurationVar(&timeout, "timeout", 30*time.Minute, "how long to wait")
	cmd.AddCommand(show, wait)
	return cmd
}

// rejoin shows a build that was left running as if it had been watched all
// along.
func (a *app) rejoin(ctx context.Context, c *client.Client, op domain.Operation, timeout time.Duration) error {
	d, err := c.Deployment(ctx, op.DeploymentID)
	if err != nil {
		return err
	}
	a.fact("Preview", a.errs.Bold(d.Name))
	a.fact("Address", a.errs.URL(d.URL))
	waiting, w := a.startWork(ctx, buildWork, false)
	done, err := a.waitDeployment(waiting, c, op, timeout, w, false)
	if errors.Is(err, errDetached) {
		return a.leave(w, op)
	}
	if err != nil {
		return a.failWork(w, d.Name+" failed", err, a.afterFix(d))
	}
	if op, err = c.Operation(ctx, op.ID); err != nil {
		return a.failWork(w, d.Name+" failed", err, "")
	}
	card, emblem := a.liveCard(a.out.st, done, d.Name+" is live")
	return a.succeed(w, op, termui.Outcome{Card: &card, Emblem: &emblem}, func() { a.printOperation(op) })
}

func (a *app) printOperation(op domain.Operation) {
	st := a.out.st
	if !st.Enabled {
		a.out.fields([][2]string{
			{"Operation", op.ID}, {"Kind", string(op.Kind)}, {"Status", string(op.Status)},
			{"Deployment", op.DeploymentID}, {"Started", a.out.when(op.StartedAt)}, {"Finished", a.out.when(op.FinishedAt)},
			{"Error", errorText(op.Error)},
		})
		return
	}
	dot := termui.Busy
	switch op.Status {
	case domain.OpSucceeded:
		dot = termui.Running
	case domain.OpFailed, domain.OpCancelled:
		dot = termui.Failed
	}
	card := termui.Card{
		Dot: st.Dot(dot, a.env.Now()), Title: st.Bold(string(op.Kind)) + st.Quiet("  "+string(op.Status)),
		Fields: [][2]string{
			{"Operation", op.ID}, {"Deployment", op.DeploymentID}, {"Started", a.out.when(op.StartedAt)}, {"Finished", a.out.when(op.FinishedAt)},
		},
	}
	if op.Error != nil {
		card.Notes = []string{st.Bad(op.Error.Message)}
		if op.Error.Hint != "" {
			card.Notes = append(card.Notes, hint(st, op.Error.Hint))
		}
	}
	a.out.details(card)
}
