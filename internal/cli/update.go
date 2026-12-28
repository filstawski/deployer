package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

// waitOptions control how long-running commands wait.
type waitOptions struct {
	detach, follow bool
	timeout        time.Duration
}

func (a *app) updateCommand() *cobra.Command {
	var ref string
	var o waitOptions
	cmd := &cobra.Command{
		Use:   "update [NAME] [FOLDER]",
		Short: "Rebuild a preview from its branch or folder as it is now",
		Long: `Rebuild a preview from the latest pushed commit of its branch, or upload its
folder again. It keeps its name, URL, and lifetime, so links you already shared
keep working.

Without a name, it updates the preview of the current branch, of --ref, or of
the current folder. A running preview keeps serving while the new version
builds; switching takes a few seconds. If the new version doesn't start, the
previous one keeps running.

This computer remembers which folder it uploaded. Elsewhere, name the FOLDER as
a path, such as ./my-site.

With a name, --ref moves that preview to another branch or commit, and a FOLDER
moves it to the files in there.`,
		Example: `  deployer update
  deployer update design-a
  deployer update design-a --ref design/b
  deployer update my-site ./my-site`,
		Args:              maxArgs(2),
		ValidArgsFunction: orFolder(a.completeDeployments(live)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name, dir, err := nameAndFolder(args, "preview")
			if err != nil {
				return err
			}
			var src *folder // nil if none was named
			if dir != "" {
				if ref != "" {
					return usage("--ref names a branch, and %s is on this computer; use one of them", dir)
				}
				if src, err = a.openFolder(ctx, dir); err != nil {
					return err
				}
			}
			if ref != "" {
				if err := domain.ValidateRef(ref); err != nil {
					return err
				}
			}
			repo, _ := detectRepo(ctx, a.env.WorkDir) // nil outside a repository
			branch := ref
			if branch == "" && repo != nil {
				branch = repo.Branch
			}
			from := a.workFolder() // The folder whose previews are meant without a name.
			switch {
			case src != nil:
				from, branch = src.dir, ""
			case ref != "":
				from = ""
			}
			if name == "" && src == nil && branch == "" && !a.deployed(from) && !a.canPrompt() {
				why := "outside a Git repository"
				if repo != nil {
					why = "when HEAD is detached"
				}
				return usage("deployer update needs a deployment name or --ref %s", why).WithHint("see your deployments with: deployer list")
			}
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			if name == "" {
				if name, err = a.previewOf(ctx, c, repo, branch, from, src != nil); err != nil {
					return err
				}
			}
			return a.update(ctx, c, name, ref, src, repo, o)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&ref, "ref", "r", "", "move the preview to this branch or full commit SHA")
	f.BoolVarP(&o.detach, "detach", "d", false, "return once the update is queued")
	f.BoolVarP(&o.follow, "follow", "f", false, "stream build output while waiting")
	f.DurationVar(&o.timeout, "timeout", 30*time.Minute, "how long to wait; the update continues if the wait ends")
	cmd.RegisterFlagCompletionFunc("ref", a.completeBranches)
	return cmd
}

// previewOf finds the preview to update when no name is given: one that was
// uploaded from the folder from, or one deployed from branch. named is set if
// the folder was given as an argument.
func (a *app) previewOf(ctx context.Context, c *client.Client, repo *localRepo, branch, from string, named bool) (string, error) {
	matches, err := a.uploadedFrom(ctx, c, from)
	if err != nil {
		return "", err
	}
	what := branch
	switch {
	case branch != "":
		ofBranch, err := a.previewsOfBranch(ctx, c, repo, branch)
		if err != nil && len(matches) == 0 {
			return "", err
		}
		matches = append(matches, ofBranch...)
	case named && len(matches) == 0:
		return "", domain.Errorf(domain.CodeNotFound, "no preview was uploaded from %s on this computer", asPath(from)).
			WithHint("deploy it: deployer deploy %s, or name a preview: deployer update NAME %[1]s", asPath(from))
	case len(matches) == 0:
		return a.deploymentArg(ctx, c, nil, "update", live)
	default:
		what = "this folder"
	}
	if len(matches) == 1 {
		return matches[0].Name, nil
	}
	if !a.canPrompt() {
		names := make([]string, len(matches))
		for n, d := range matches {
			names[n] = d.Name
		}
		return "", usage("%s has %d previews: %s", what, len(matches), strings.Join(names, ", ")).
			WithHint("name one: deployer update %s", matches[0].Name)
	}
	options := make([]termui.Option, len(matches))
	for n, d := range matches {
		options[n] = a.deploymentOption(d)
	}
	choice := options[0].Value
	err = a.ask(ctx, termui.Field{Title: "Which preview of " + what + " do you want to update?", Label: "Preview", Options: options, Value: &choice})
	return choice, err
}

// previewsOfBranch returns the previews deployed from branch, in the
// repository's project when there is one. It fails if there are none.
func (a *app) previewsOfBranch(ctx context.Context, c *client.Client, repo *localRepo, branch string) ([]domain.Deployment, error) {
	var opts client.ListOptions
	if repo != nil {
		project, found, err := a.findRepoProject(ctx, c, repo)
		if e, ok := domain.AsError(err); ok && e.Code == domain.CodeInvalidInput {
			return nil, e.WithHint("name the preview: deployer update NAME")
		}
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, domain.Errorf(domain.CodeNotFound, "this repository has no previews yet").WithHint("deploy it: deployer deploy")
		}
		opts.Project = project.Name
	}
	all, err := c.Deployments(ctx, opts)
	if err != nil {
		return nil, err
	}
	matches := slices.DeleteFunc(all, func(d domain.Deployment) bool { return d.Uploaded() || d.Ref != branch })
	if len(matches) == 0 {
		return nil, domain.Errorf(domain.CodeNotFound, "%s has no preview to update", branch).
			WithHint("deploy it: deployer deploy --ref %s, or name a preview: deployer update NAME", branch)
	}
	return matches, nil
}

// offerUpdate asks, before the deploy form, whether to update an existing
// preview of the branch, or of the folder, instead of creating another one. It
// returns the preview to update, or "" to create a new one.
func (a *app) offerUpdate(ctx context.Context, c *client.Client, project, branch string, src *folder) (string, error) {
	var existing []domain.Deployment
	var err error
	title := branch + " already has a preview. Update it?"
	description := "Updating rebuilds it from the latest pushed commit and keeps its URL."
	switch {
	case src != nil:
		title = src.shown() + " already has a preview. Update it?"
		description = "Updating uploads the " + src.kind() + " again and keeps its URL."
		existing, err = a.uploadedFrom(ctx, c, src.dir)
	case branch != "":
		existing, err = c.Deployments(ctx, client.ListOptions{Project: project})
		existing = slices.DeleteFunc(existing, func(d domain.Deployment) bool { return d.Uploaded() || d.Ref != branch })
	}
	if err != nil {
		return "", err
	}
	var options []termui.Option
	for _, d := range existing {
		if !d.ExpiredAt(a.env.Now()) {
			o := a.deploymentOption(d)
			o.Label, o.Detail = "Update "+d.Name, stateText(d, a.env.Now())
			options = append(options, o)
		}
	}
	if len(options) == 0 {
		return "", nil
	}
	options = append(options, termui.Option{Label: "Create a new preview"})
	choice := options[0].Value
	err = a.ask(ctx, termui.Field{
		Label:       "Deploy",
		Title:       title,
		Description: description,
		Options:     options, Value: &choice,
	})
	return choice, err
}

// update moves a deployment to the latest commit of its ref, or to ref, or to
// the content of a folder, and waits for it unless o.detach is set. A
// deployment that was uploaded finds its folder by itself.
func (a *app) update(ctx context.Context, c *client.Client, name, ref string, src *folder, repo *localRepo, o waitOptions) error {
	d, err := c.Deployment(ctx, name)
	if err != nil {
		return err
	}
	if d.Uploaded() && ref == "" && src == nil {
		if src, err = a.folderOf(ctx, d); err != nil {
			return err
		}
	}
	key := "update-" + domain.RandomString(16)
	waiting, w := ctx, (*work)(nil)
	var op domain.Operation
	if src == nil {
		a.warnLocalChanges(repo, cmp.Or(ref, d.Ref))
		op, err = c.Update(ctx, d.Name, domain.UpdateDeploymentRequest{Ref: ref}, key)
	} else {
		how := termui.WorkOptions{}
		if !o.detach {
			how = buildWork
			a.fact("Preview", a.errs.Bold(d.Name))
			a.folderFact(src)
			a.fact("Address", a.errs.URL(d.URL))
		}
		for _, note := range src.notes {
			a.warn("%s", note)
		}
		waiting, w = a.startWork(ctx, how, o.follow)
		if op, err = a.updateFromFolder(waiting, c, d, src, key, w); err != nil {
			return a.failWork(w, "Nothing was updated", err, "")
		}
		a.rememberFolder(d.ID, src)
		if o.detach {
			w.finish(termui.Outcome{Dot: termui.Done})
		}
	}
	if e, ok := domain.AsError(err); ok && e.Code == domain.CodeNotFound && strings.HasPrefix(e.Message, "no API route") {
		return domain.Errorf(domain.CodeUnsupported, "this server is too old to update previews").
			WithHint("an administrator upgrades it by running deployer upgrade on the server")
	}
	if err != nil {
		return err
	}
	resp := domain.CreateDeploymentResponse{Deployment: d, Operation: op}
	st := a.out.st
	if o.detach {
		return a.out.result(resp, func() {
			if !st.Enabled {
				a.out.line("Queued an update of %s", d.Name)
				a.out.line("\nFollow progress with: deployer operation wait %s", op.ID)
				return
			}
			a.out.details(termui.Card{
				Dot: st.Dot(termui.Busy, a.env.Now()), Title: st.Bold(d.Name) + " will be updated",
				Lines: []string{st.URL(d.URL)},
				Notes: []string{st.Quiet("Follow it with: ") + st.Signal("deployer operation wait "+op.ID)},
			})
		})
	}
	switch {
	case !a.env.Animate:
		from := refAt(d)
		if src != nil {
			from = src.shown()
		}
		a.progress("Updating %s from %s → %s", a.errs.Bold(d.Name), a.errs.Bold(from), a.errs.URL(d.URL))
	case src == nil:
		a.fact("Preview", a.errs.Bold(d.Name))
		a.fact("Branch", a.errs.Bold(cmp.Or(ref, d.Ref)))
		a.fact("Address", a.errs.URL(d.URL))
	}
	if w == nil {
		waiting, w = a.startWork(ctx, buildWork, o.follow)
	}
	updated, err := a.waitDeployment(waiting, c, op, o.timeout, w, o.follow)
	if errors.Is(err, errDetached) {
		return a.leave(w, op)
	}
	if err != nil {
		return a.failWork(w, "The update failed", err, a.afterFix(d))
	}
	d = updated
	if op, err = c.Operation(ctx, op.ID); err != nil {
		return a.failWork(w, "The update failed", err, "")
	}
	resp.Deployment, resp.Operation = d, op
	var result domain.UpdateResult
	json.Unmarshal(op.Result, &result)
	title, note := d.Name+" is updated", ""
	if !result.Changed {
		title = d.Name + " is already up to date"
		note = "Push new commits to " + d.Ref + ", then run deployer update again."
		if src != nil {
			note = "Nothing in the " + src.kind() + " has changed since the last upload."
		}
	}
	card, emblem := a.liveCard(st, d, title)
	card.Fields = append(card.Fields, [2]string{"Before", st.Quiet(previous(result))})
	outcome := termui.Outcome{Card: &card, Emblem: &emblem}
	if note != "" {
		outcome.Text, outcome.Next = "Nothing new to build", a.errs.Quiet(note)
	}
	return a.succeed(w, resp, outcome, func() {
		if !st.Enabled {
			a.out.success("%s: %s", title, d.URL)
			a.out.fields([][2]string{{"  Ref", refAt(d)}, {"  Previous", previous(result)}, {"  Expires", a.out.when(d.ExpiresAt)}})
			return
		}
		card.Side = emblem.Lines(st, a.env.Now())
		if note != "" {
			card.Notes = []string{st.Quiet(note)}
		}
		a.out.details(card)
	})
}

// previous names the commit an update replaced, if it replaced one.
func previous(r domain.UpdateResult) string {
	if !r.Changed || r.PreviousCommit == "" {
		return ""
	}
	return shortCommit(r.PreviousCommit)
}
