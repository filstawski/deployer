package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

func (a *app) deployCommand() *cobra.Command {
	var ref, name, ttl, key string
	var detach, follow, yes bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "deploy [PROJECT] [FOLDER]",
		Short: "Deploy a branch or a folder as a new preview",
		Long: `Deploy a branch, a commit, or a folder as a new, isolated preview.

Run inside a Git repository to deploy it: the project is found from the origin
remote and registered on first use. The server builds what is pushed to the Git
host, not your local files.

With a FOLDER, the files on this computer are uploaded as they are, committed
or not; Git isn't needed. Write it as a path, such as ./my-site, or . for the
current folder. It needs a deployer.yaml, or an index.html to be served as a
website. Files that Git ignores, node_modules, and .env files stay here.

A zip file works like the folder in it. A folder or zip file with only videos,
images, and documents gets a page that plays or lists them, and so does a single
file. If a large upload is interrupted, run the same command again within a day
to continue it.

At a terminal, a short form asks for the branch, name, and lifetime, already
filled in with suggestions; press Enter to accept them. Flags answer their
questions in advance, and --yes skips the form. If the branch or folder already
has a preview, it first offers to update that one instead (see deployer update).

Without a terminal, deploy always creates a new preview.

The preview's URL is reserved immediately and shows a progress page until the
app passes its health check. Its lifetime starts at that point.`,
		Example: `  deployer deploy
  deployer deploy --ref design/a --name design-a --ttl 3d
  deployer deploy ./my-site
  deployer deploy ./videos.zip --name launch-films
  deployer deploy shop --ref main --detach --json`,
		Args:              maxArgs(2),
		ValidArgsFunction: orFolder(a.completeProjects),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			project, dir, err := nameAndFolder(args, "project")
			if err != nil {
				return err
			}
			if name != "" {
				if err := domain.ValidateDeploymentName(name); err != nil {
					return err
				}
			}
			var src *folder // nil to deploy from Git
			if dir != "" {
				if ref != "" {
					return usage("--ref deploys a branch, and %s is on this computer; use one of them", dir)
				}
				if src, err = a.openFolder(ctx, dir); err != nil {
					return err
				}
			}
			c, err := a.client(ctx)
			if err != nil {
				return err
			}
			req := domain.CreateDeploymentRequest{Project: project, Ref: ref, Name: name}
			if ttl != "" {
				d, err := domain.ParseDuration(ttl)
				if err != nil {
					return usage("--ttl: %v", err)
				}
				req.TTLSeconds = int64(d.Seconds())
			}
			repo, _ := detectRepo(ctx, a.env.WorkDir) // nil outside a repository
			interactive := a.canPrompt() && !yes
			var status domain.ServerStatus
			if interactive || src != nil {
				if status, err = c.Status(ctx); err != nil {
					return err
				}
			}
			var limits domain.UploadLimits
			if src != nil {
				if limits, err = uploadLimits(status, src); err != nil {
					return err
				}
			}
			if src == nil && project == "" && repo == nil && interactive {
				if src, limits, err = a.askProject(ctx, c, &req, status); err != nil {
					return err
				}
			} else if err := a.resolveProject(ctx, c, &req, repo, src); err != nil {
				return err
			}
			// Flags that describe a new preview skip the offer to update one.
			if interactive && req.Name == "" && req.TTLSeconds == 0 {
				branch := req.Ref
				if branch == "" && repo != nil {
					branch = repo.Branch
				}
				existing, err := a.offerUpdate(ctx, c, req.Project, branch, src)
				if err != nil {
					return err
				}
				if existing != "" {
					return a.update(ctx, c, existing, "", src, repo, waitOptions{detach: detach, follow: follow, timeout: timeout})
				}
			}
			switch {
			case interactive:
				if err := a.deployForm(ctx, c, &req, status, repo, src); err != nil {
					return err
				}
			case src != nil:
				a.folderFact(src)
			case req.Ref == "" && repo == nil:
				return usage("--ref is required outside a Git repository")
			case req.Ref == "" && repo.Branch == "":
				return usage("HEAD is detached; choose what to deploy with --ref")
			case req.Ref == "":
				req.Ref = repo.Branch
			}
			if key == "" {
				key = "deploy-" + domain.RandomString(16)
			}
			waiting, w := ctx, (*work)(nil)
			if src == nil {
				if !interactive {
					a.fact("Branch", a.errs.Bold(req.Ref))
				}
				a.warnLocalChanges(repo, req.Ref)
			} else {
				// The folder is uploaded before the server knows of the preview.
				for _, note := range src.notes {
					a.warn("%s", note)
				}
				how := buildWork
				if detach {
					how = termui.WorkOptions{}
				} else if req.Name != "" {
					a.fact("Address", a.errs.URL(strings.ReplaceAll(status.PreviewURL, "{name}", req.Name)))
				}
				waiting, w = a.startWork(ctx, how, follow)
				err := a.nameIsFree(waiting, c, req.Name, cmd.Flags().Changed("idempotency-key"))
				var u domain.Upload
				if err == nil {
					u, err = a.sendFolder(waiting, c, req.Project, src, limits, w)
				}
				if err != nil {
					return a.failWork(w, "The "+src.kind()+" was not uploaded", err, "")
				}
				req.Upload = u.ID
			}
			resp, err := c.Deploy(waiting, req, key)
			if err != nil && w != nil {
				return a.failWork(w, "Nothing was deployed", err, "")
			}
			if err != nil {
				return err
			}
			if src != nil {
				a.rememberFolder(resp.Deployment.ID, src)
			}
			if detach {
				if w != nil {
					w.finish(termui.Outcome{Dot: termui.Done})
				}
				return a.out.result(resp, func() { a.printQueued(resp) })
			}
			d := resp.Deployment
			switch {
			case !a.env.Animate:
				a.progress("Deploying %s as %s → %s", a.errs.Bold(what(d, src)), a.errs.Bold(d.Name), a.errs.URL(d.URL))
			case src == nil:
				a.fact("Address", a.errs.URL(d.URL))
			}
			if w == nil {
				waiting, w = a.startWork(ctx, buildWork, follow)
			}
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
			if src != nil {
				next = "After changing the " + src.kind() + ", run " + a.errs.Signal("deployer update "+d.Name)
			}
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
		Fields: [][2]string{versionField(st, d)},
	}, emblemFor(d, now, cardEmblem)
}

// versionField says what a deployment was built from.
func versionField(st termui.Style, d domain.Deployment) [2]string {
	if d.Uploaded() {
		return [2]string{"Upload", shortCommit(d.Commit)}
	}
	return [2]string{"Branch", styledRef(st, d)}
}

// nameIsFree tells a person that a name is taken before a large folder is
// uploaded. The server has the last word. A repeated request, which may have
// taken the name itself, is left to it.
func (a *app) nameIsFree(ctx context.Context, c *client.Client, name string, repeated bool) error {
	if name == "" || repeated {
		return nil
	}
	list, err := c.Deployments(ctx, client.ListOptions{})
	if err != nil {
		return err
	}
	for _, d := range list {
		if d.Name == name {
			return domain.Errorf(domain.CodeNameTaken, "a live deployment is already named %q", name).
				WithHint("choose another --name, or update it: deployer update %s", name)
		}
	}
	return nil
}

// what names what is being deployed: a branch, or a folder.
func what(d domain.Deployment, src *folder) string {
	if src != nil {
		return src.shown()
	}
	return d.Ref
}

// folderFact shows which folder is deployed.
func (a *app) folderFact(f *folder) {
	a.fact(upperFirst(f.kind()), a.errs.Bold(f.shown())+"   "+a.errs.Quiet(f.about()))
}

// afterFix is how to go on after a failed build.
func (a *app) afterFix(d domain.Deployment) string {
	if d.Uploaded() {
		return "Once it's fixed, run " + a.errs.Signal("deployer update "+d.Name)
	}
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
		source := d.Ref
		if d.Uploaded() {
			source = "the uploaded folder"
		}
		a.out.line("Queued %s for %s", d.Name, source)
		a.out.fields([][2]string{{"  URL", d.URL}, {"  Deployment", d.ID}, {"  Operation", resp.Operation.ID}})
		a.out.line("\nFollow progress with: deployer operation wait %s", resp.Operation.ID)
		return
	}
	a.out.details(termui.Card{
		Dot: st.Dot(termui.Busy, a.env.Now()), Title: st.Bold(d.Name) + " is queued",
		Lines:  []string{st.URL(d.URL), st.Quiet("Shows progress until the app is ready.")},
		Fields: [][2]string{versionField(st, d)},
		Notes:  []string{st.Quiet("Follow it with: ") + st.Signal("deployer operation wait "+resp.Operation.ID)},
	})
}

// resolveProject fills in the project of the folder or, without one, of the
// repository.
func (a *app) resolveProject(ctx context.Context, c *client.Client, req *domain.CreateDeploymentRequest, repo *localRepo, src *folder) error {
	var p domain.Project
	var err error
	switch {
	case req.Project != "":
		namesFolder := fileExists(filepath.Join(a.env.WorkDir, req.Project))
		if src == nil && !namesFolder {
			return nil // The server says so if there is no such project.
		}
		_, err = c.Project(ctx, req.Project)
		if e, ok := domain.AsError(err); ok && e.Code == domain.CodeNotFound {
			if src != nil {
				return e.WithHint("create it with: deployer project add %s", req.Project)
			}
			return e.WithHint("to deploy the folder, write it as a path: deployer deploy ./%s", req.Project)
		}
		return err
	case src != nil:
		p, err = a.projectForFolder(ctx, c, src)
	case repo != nil:
		p, err = a.projectForRepo(ctx, c, repo)
	default:
		return usage("not inside a Git repository").
			WithHint("deploy this folder as it is with deployer deploy . or name a project and branch: deployer deploy PROJECT --ref BRANCH")
	}
	req.Project = p.Name
	return err
}

// askProject asks what to deploy outside a repository: the current folder, if
// that is possible, or a branch of a project. It returns the folder if that is
// the answer.
func (a *app) askProject(ctx context.Context, c *client.Client, req *domain.CreateDeploymentRequest, status domain.ServerStatus) (*folder, domain.UploadLimits, error) {
	projects, err := c.Projects(ctx)
	if err != nil {
		return nil, domain.UploadLimits{}, err
	}
	var options []termui.Option
	limits, unsupported := uploadLimits(status, nil)
	var here *folder
	if req.Ref == "" && unsupported == nil {
		here, _ = a.openFolder(ctx, ".") // nil if it can't be deployed
	}
	if here != nil {
		options = append(options, termui.Option{Label: "This folder", Detail: here.shown() + ", " + here.about(), Value: "."})
	}
	for _, p := range projects {
		if p.Repository != "" { // The others have no branches.
			options = append(options, termui.Option{Label: p.Name, Detail: p.Repository, Value: p.Name})
		}
	}
	if len(options) == 0 {
		return nil, limits, usage("there is nothing to deploy here").
			WithHint("run deployer deploy inside a clone of a repository, or in a folder with a website or a %s", config.RecipeFile)
	}
	choice := options[0].Value
	if err := a.ask(ctx, termui.Field{Title: "What do you want to deploy?", Label: "Deploy", Options: options, Value: &choice}); err != nil {
		return nil, limits, err
	}
	if choice != "." {
		req.Project = choice
		return nil, limits, nil
	}
	if _, err := uploadLimits(status, here); err != nil {
		return nil, limits, err
	}
	return here, limits, a.resolveProject(ctx, c, req, nil, here)
}

// deployForm asks for the branch, name, and lifetime that flags did not set,
// suggesting the current branch, a readable unused name, and the server's
// default lifetime. A folder has no branch.
func (a *app) deployForm(ctx context.Context, c *client.Client, req *domain.CreateDeploymentRequest, status domain.ServerStatus, repo *localRepo, src *folder) error {
	if src != nil {
		a.folderFact(src)
	}
	if (req.Ref != "" || src != nil) && req.Name != "" && req.TTLSeconds != 0 {
		return nil
	}
	project, err := c.Project(ctx, req.Project)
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
	if repo != nil || src != nil {
		a.fact("Project", strings.TrimRight(a.errs.Bold(project.Name)+"   "+a.errs.Quiet(strings.TrimPrefix(project.Repository, "https://")), " "))
	}

	var fields []termui.Field
	branch := req.Ref
	if branch == "" && src == nil {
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
// "shop-feature-login", or "shop" without a branch.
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
		a.warn("uncommitted changes are not deployed; to deploy the folder as it is, run deployer deploy .")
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
