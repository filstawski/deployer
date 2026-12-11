package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

func (a *app) deployCommand() *cobra.Command {
	var ref, name, ttl, key string
	var detach, follow, yes bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "deploy [PROJECT]",
		Short: "Deploy a branch as a new preview",
		Long: `Deploy a branch or commit as a new, isolated preview.

Run inside a Git repository to deploy it: the project is found from the origin
remote and registered on first use. The server builds what is pushed to the Git
host, not your local files.

At a terminal, a short form asks for the branch, name, and lifetime, already
filled in with suggestions; press Enter to accept them. Flags answer their
questions in advance, and --yes skips the form. If the branch already has a
preview, it first offers to update that one instead (see deployer update).

Without a terminal, deploy always creates a new preview.

The preview's URL is reserved immediately and shows a progress page until the
app passes its health check. Its lifetime starts at that point.`,
		Example: `  deployer deploy
  deployer deploy --ref design/a --name design-a --ttl 3d
  deployer deploy shop --ref main --detach --json`,
		Args:              maxArgs(1),
		ValidArgsFunction: a.completeProjects,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			req := domain.CreateDeploymentRequest{Ref: ref, Name: name}
			if ttl != "" {
				d, err := domain.ParseDuration(ttl)
				if err != nil {
					return usage("--ttl: %v", err)
				}
				req.TTLSeconds = int64(d.Seconds())
			}
			if len(args) == 1 {
				req.Project = args[0]
			}
			repo, _ := detectRepo(ctx, a.env.WorkDir) // nil outside a repository
			interactive := a.canPrompt() && !yes
			if err := a.resolveProject(ctx, c, &req, repo, interactive); err != nil {
				return err
			}
			// Flags that describe a new preview skip the offer to update one.
			if interactive && req.Name == "" && req.TTLSeconds == 0 {
				branch := req.Ref
				if branch == "" && repo != nil {
					branch = repo.Branch
				}
				existing, err := a.offerUpdate(ctx, c, req.Project, branch)
				if err != nil {
					return err
				}
				if existing != "" {
					return a.update(ctx, c, existing, "", repo, waitOptions{detach: detach, follow: follow, timeout: timeout})
				}
			}
			switch {
			case interactive:
				if err := a.deployForm(ctx, c, &req, repo); err != nil {
					return err
				}
			case req.Ref == "" && repo == nil:
				return usage("--ref is required outside a Git repository")
			case req.Ref == "" && repo.Branch == "":
				return usage("HEAD is detached; choose what to deploy with --ref")
			case req.Ref == "":
				req.Ref = repo.Branch
			}
			if !interactive {
				a.fact("Branch", a.errs.Bold(req.Ref))
			}
			a.warnLocalChanges(repo, req.Ref)
			if key == "" {
				key = "deploy-" + domain.RandomString(16)
			}
			resp, err := c.Deploy(ctx, req, key)
			if err != nil {
				return err
			}
			if detach {
				return a.out.result(resp, func() { a.printQueued(resp) })
			}
			d := resp.Deployment
			if a.env.Animate {
				a.fact("Address", a.errs.URL(d.URL))
			} else {
				a.progress("Deploying %s as %s → %s", a.errs.Bold(d.Ref), a.errs.Bold(d.Name), a.errs.URL(d.URL))
			}
			waiting, w := a.startWork(ctx, buildWork, follow)
			d, err = a.waitDeployment(waiting, c, resp.Operation, timeout, w, follow)
			if errors.Is(err, errDetached) {
				return a.leave(w, resp.Operation)
			}
			if err != nil {
				return a.failWork(w, resp.Deployment.Name+" failed", err, a.afterFix(resp.Deployment))
			}
			resp.Deployment = d
			resp.Operation, _ = c.Operation(ctx, resp.Operation.ID)
			card, emblem := a.liveCard(a.out.st, d, d.Name+" is live")
			next := "After you push, run " + a.errs.Signal("deployer update")
			return a.succeed(w, resp, termui.Outcome{Card: &card, Emblem: &emblem, Next: next}, func() {
				if !a.out.st.Enabled {
					a.out.success("%s is live at %s", d.Name, d.URL)
					a.out.fields([][2]string{{"  Ref", refAt(d)}, {"  Expires", a.out.when(d.ExpiresAt)}})
					return
				}
				card.Side = emblem.Lines(a.out.st, a.env.Now())
				a.out.details(card)
			})
		},
	}
	f := cmd.Flags()
	f.StringVarP(&ref, "ref", "r", "", "branch or full commit SHA (default: the current branch)")
	f.StringVarP(&name, "name", "n", "", "preview name, used as <name>.<domain> (default: generated)")
	f.StringVar(&ttl, "ttl", "", "lifetime after the preview is ready, such as 4h or 3d (default: server setting)")
	f.BoolVarP(&yes, "yes", "y", false, "skip the form and use the defaults")
	f.BoolVarP(&detach, "detach", "d", false, "return once the deployment is queued")
	f.BoolVarP(&follow, "follow", "f", false, "stream build output while waiting")
	f.DurationVar(&timeout, "timeout", 30*time.Minute, "how long to wait; the deployment continues if the wait ends")
	f.StringVar(&key, "idempotency-key", "", "retrying with the same key returns the same deployment")
	cmd.RegisterFlagCompletionFunc("ref", a.completeBranches)
	cmd.RegisterFlagCompletionFunc("ttl", completeFixed("1h", "4h", "1d", "3d", "7d", "30d"))
	return cmd
}

// buildWork is how a build is shown while it runs.
var buildWork = termui.WorkOptions{Branch: true, Keys: []termui.Key{termui.LogKey, openKey, detachKey}}

// liveCard shows a running deployment, with its emblem to put at the side.
func (a *app) liveCard(st termui.Style, d domain.Deployment, title string) (termui.Card, termui.Emblem) {
	now := a.env.Now()
	return termui.Card{
		Dot: st.Dot(dotFor(d, now), now), Title: st.Bold(title),
		Lines:  []string{st.URL(d.URL)},
		Meter:  a.lifeMeter(st, d),
		Fields: [][2]string{{"Branch", styledRef(st, d)}},
	}, emblemFor(d, now, cardEmblem)
}

// afterFix is how to go on after a failed build.
func (a *app) afterFix(d domain.Deployment) string {
	return "Once a fix is pushed, run " + a.errs.Signal("deployer update "+d.Name)
}

// leave ends the wait for an operation that goes on without the CLI.
func (a *app) leave(w *work, op domain.Operation) error {
	w.finish(termui.Outcome{
		Dot: termui.Waiting, Text: "Still running on the server",
		Next: "Come back to it with " + a.errs.Signal("deployer operation wait "+op.ID),
	})
	return nil
}

// printQueued reports a deployment that nobody waits for.
func (a *app) printQueued(resp domain.CreateDeploymentResponse) {
	d, st := resp.Deployment, a.out.st
	if !st.Enabled {
		a.out.line("Queued %s for %s", d.Name, d.Ref)
		a.out.fields([][2]string{{"  URL", d.URL}, {"  Deployment", d.ID}, {"  Operation", resp.Operation.ID}})
		a.out.line("\nFollow progress with: deployer operation wait %s", resp.Operation.ID)
		return
	}
	a.out.details(termui.Card{
		Dot: st.Dot(termui.Busy, a.env.Now()), Title: st.Bold(d.Name) + " is queued",
		Lines:  []string{st.URL(d.URL), st.Quiet("Shows progress until the app is ready.")},
		Fields: [][2]string{{"Branch", d.Ref}},
		Notes:  []string{st.Quiet("Follow it with: ") + st.Signal("deployer operation wait "+resp.Operation.ID)},
	})
}

// resolveProject fills in the project: from the repository's origin remote,
// or by asking.
func (a *app) resolveProject(ctx context.Context, c *client.Client, req *domain.CreateDeploymentRequest, repo *localRepo, interactive bool) error {
	switch {
	case req.Project != "":
		return nil
	case repo != nil:
		p, err := a.projectForRepo(ctx, c, repo)
		req.Project = p.Name
		return err
	case !interactive:
		return usage("not inside a Git repository").WithHint("name the project and ref: deployer deploy PROJECT --ref BRANCH")
	}
	projects, err := c.Projects(ctx)
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		return usage("no projects are registered yet").WithHint("run deployer deploy inside a clone of the repository")
	}
	options := make([]termui.Option, len(projects))
	for n, p := range projects {
		options[n] = termui.Option{Label: p.Name, Detail: p.Repository, Value: p.Name}
	}
	req.Project = projects[0].Name
	return a.ask(ctx, termui.Field{Title: "Project", Options: options, Value: &req.Project})
}

// deployForm asks for the branch, name, and lifetime that flags did not set,
// suggesting the current branch, a readable unused name, and the server's
// default lifetime.
func (a *app) deployForm(ctx context.Context, c *client.Client, req *domain.CreateDeploymentRequest, repo *localRepo) error {
	if req.Ref != "" && req.Name != "" && req.TTLSeconds != 0 {
		return nil
	}
	project, err := c.Project(ctx, req.Project)
	if err != nil {
		return err
	}
	status, err := c.Status(ctx)
	if err != nil {
		return err
	}
	deployments, err := c.Deployments(ctx, client.ListOptions{})
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, d := range deployments {
		taken[d.Name] = true
	}
	if repo != nil {
		a.fact("Project", a.errs.Bold(project.Name)+"   "+a.errs.Quiet(strings.TrimPrefix(project.Repository, "https://")))
	}

	var fields []termui.Field
	branch := req.Ref
	if branch == "" {
		branch = "main"
		if repo != nil && repo.Branch != "" {
			branch = repo.Branch
		}
		if repo != nil {
			fields = append(fields, termui.Field{Title: "Branch", Description: "Pushed branches, most recent first", Options: branchOptions(ctx, repo), Value: &branch})
		} else {
			fields = append(fields, termui.Field{Title: "Branch", Description: "A branch or full commit SHA on the Git host", Value: &branch, Validate: validateWith(domain.ValidateRef)})
		}
	}
	name := req.Name
	if name == "" {
		fields = append(fields, termui.Field{
			Title:   "Name",
			Value:   &name,
			Note:    func(v string) string { return strings.ReplaceAll(status.PreviewURL, "{name}", v) },
			Suggest: func() string { return suggestName(project.Name, branch, taken) },
			Validate: func(v string) error {
				if taken[v] {
					return fmt.Errorf("a live deployment is already named %s", v)
				}
				return validateWith(domain.ValidateDeploymentName)(v)
			},
		})
	}
	lifetime := ""
	if req.TTLSeconds == 0 {
		var options []termui.Option
		options, lifetime = lifetimeOptions(status.Deployments)
		fields = append(fields, termui.Field{
			Title: "Lifetime", Description: "How long it stays up once it's ready", Options: options, Scale: true, Value: &lifetime,
			Note: func(v string) string { return "Until about " + moment(a.env.Now().Add(seconds(v)), a.env.Now()) },
		})
	}
	if err := a.ask(ctx, fields...); err != nil {
		return err
	}
	req.Ref, req.Name = branch, name
	if lifetime != "" {
		req.TTLSeconds, _ = strconv.ParseInt(lifetime, 10, 64)
	}
	return nil
}

// validateWith adapts a domain validator to a prompt, showing its message.
func validateWith(validate func(string) error) func(string) error {
	return func(v string) error {
		if e, ok := domain.AsError(validate(v)); ok {
			return errors.New(e.Message)
		}
		return nil
	}
}

// branchOptions lists the repository's pushed branches, most recently
// changed first, with the current branch at the top.
func branchOptions(ctx context.Context, repo *localRepo) []termui.Option {
	var options []termui.Option
	seen := map[string]bool{}
	add := func(branch, note string) {
		if branch != "" && !seen[branch] && len(options) < 40 {
			seen[branch] = true
			options = append(options, termui.Option{Label: branch, Detail: note, Value: branch})
		}
	}
	remote := repo.remoteBranches(ctx)
	pushed := map[string]bool{}
	for _, b := range remote {
		pushed[b] = true
	}
	switch {
	case repo.Branch == "":
	case pushed[repo.Branch]:
		add(repo.Branch, "current")
	default:
		add(repo.Branch, "current, not pushed")
	}
	for _, b := range remote {
		add(b, "")
	}
	if len(options) == 0 {
		add("main", "")
	}
	return options
}

// suggestName proposes a readable name that no live deployment uses, such as
// "shop-feature-login".
func suggestName(project, branch string, taken map[string]bool) string {
	if domain.IsCommitSHA(branch) {
		branch = branch[:7]
	}
	base := domain.Slug(project+"-"+branch, 63)
	if base == "" || domain.ValidateDeploymentName(base) != nil {
		base = "preview"
	}
	name := base
	for n := 2; taken[name]; n++ {
		suffix := "-" + strconv.Itoa(n)
		name = strings.TrimRight(base[:min(len(base), 63-len(suffix))], "-") + suffix
	}
	return name
}

// lifetimeOptions offers lifetimes up to the server's maximum, marking the
// default and the maximum, and returns the default's value.
func lifetimeOptions(s domain.DeploymentsStatus) ([]termui.Option, string) {
	def := time.Duration(s.DefaultTTL) * time.Second
	limit := time.Duration(s.MaxTTL) * time.Second
	marks := map[time.Duration]string{limit: "maximum", def: "default"}
	return durationOptions(limit, marks), strconv.FormatInt(s.DefaultTTL, 10)
}

// warnLocalChanges points out local work that deploying ref won't include,
// when ref is the checked-out branch.
func (a *app) warnLocalChanges(repo *localRepo, ref string) {
	if repo == nil || ref != repo.Branch {
		return
	}
	switch {
	case repo.Unpushed < 0:
		a.warn("%s has no upstream branch; the server deploys what is pushed (git push -u origin %s)", repo.Branch, repo.Branch)
	case repo.Unpushed > 0:
		a.warn("%d local commit(s) on %s are not pushed and will not be deployed", repo.Unpushed, repo.Branch)
	}
	if repo.Dirty {
		a.warn("uncommitted changes are not deployed")
	}
}

// findRepoProject returns the project registered for the repository's
// origin remote, if there is one.
func (a *app) findRepoProject(ctx context.Context, c *client.Client, repo *localRepo) (domain.Project, bool, error) {
	if repo.Origin == "" {
		return domain.Project{}, false, usage("the repository has no origin remote").WithHint("name the project: deployer deploy PROJECT")
	}
	url, err := domain.NormalizeRepository(repo.Origin)
	if err != nil {
		return domain.Project{}, false, usage("origin %q cannot be used: %v", repo.Origin, err).
			WithHint("register the project with an HTTPS URL: deployer project add NAME --repo https://...")
	}
	projects, err := c.Projects(ctx)
	if err != nil {
		return domain.Project{}, false, err
	}
	var matches []domain.Project
	for _, p := range projects {
		if p.Repository == url {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 0:
		return domain.Project{}, false, nil
	case 1:
		return matches[0], true, nil
	default:
		return domain.Project{}, false, usage("%d projects use %s", len(matches), url).WithHint("name one: deployer deploy %s", matches[0].Name)
	}
}

// projectForRepo returns the project registered for the repository's origin
// remote, registering one if there is none.
func (a *app) projectForRepo(ctx context.Context, c *client.Client, repo *localRepo) (domain.Project, error) {
	if p, found, err := a.findRepoProject(ctx, c, repo); found || err != nil {
		return p, err
	}
	url, _ := domain.NormalizeRepository(repo.Origin)

	// Prefer the repository name; fall back to owner-repo, then a suffix.
	candidates := []string{domain.Slug(repoName(url), domain.MaxProjectNameLength)}
	if owner, name, ok := domain.GitHubRepository(url); ok {
		candidates = append(candidates, domain.Slug(owner+"-"+name, domain.MaxProjectNameLength))
	}
	candidates = append(candidates, domain.Slug(repoName(url), domain.MaxProjectNameLength-6)+"-"+domain.RandomString(5))
	sum := sha256.Sum256([]byte(url))
	key := "project-" + hex.EncodeToString(sum[:8])
	for _, name := range candidates {
		if name == "" {
			continue
		}
		p, err := c.CreateProject(ctx, domain.CreateProjectRequest{Name: name, Repository: url}, key+"-"+name)
		if domain.CodeOf(err) == domain.CodeAlreadyExists {
			continue
		}
		if err == nil {
			a.done("Registered project %s for %s", p.Name, p.Repository)
		}
		return p, err
	}
	return domain.Project{}, fmt.Errorf("could not choose a project name for %s", url)
}
