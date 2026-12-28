package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/filstawski/deployer/internal/bundle"
	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/secretfile"
	"github.com/filstawski/deployer/internal/webui"
)

// folder is something on this computer to deploy as it is, without Git: a
// folder, the content of a zip file, or a single file.
type folder struct {
	dir     string        // Absolute, without links.
	single  bool          // It is a file.
	own     []bundle.File // The person's files.
	size    int64         // Bytes of all own files.
	archive []bundle.File // What is uploaded: the own files, and what was made for them.
	notes   []string      // What was left out and may be missed.
	site    siteKind
	repo    *localRepo // nil outside a repository
}

// siteKind says what a folder without a deployer.yaml is served as.
type siteKind int

const (
	notASite siteKind = iota // It has a deployer.yaml.
	website                  // It has an index.html.
	filePage                 // It gets a page that lists its files.
)

// nameAndFolder splits arguments such as "shop ./dist". A folder is written as
// a path, so that a plain word always is a name.
func nameAndFolder(args []string, what string) (name, dir string, err error) {
	for _, arg := range args {
		target, kind := &name, what
		if isPath(arg) {
			target, kind = &dir, "folder"
		}
		if *target != "" {
			e := usage("%s and %s both name a %s", *target, arg, kind)
			if target == &name {
				e = e.WithHint("write a folder as a path, such as ./%s", arg)
			}
			return "", "", e
		}
		*target = arg
	}
	return name, dir, nil
}

// isPath reports whether arg can't be a name or an ID.
func isPath(arg string) bool {
	return strings.ContainsFunc(arg, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	})
}

// openFolder finds out what of a folder, a zip file, or a single file has to be
// uploaded.
func (a *app) openFolder(ctx context.Context, name string) (*folder, error) {
	dir := name
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(a.env.WorkDir, dir)
	}
	st, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, usage("there is no file or folder %s", name)
	}
	if err != nil {
		return nil, err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return nil, err
	}
	f := &folder{dir: dir, single: !st.IsDir()}
	switch {
	case st.IsDir():
		err = f.openDir(ctx, name)
	case strings.EqualFold(filepath.Ext(dir), ".zip"):
		err = f.openZip(name)
	case webui.Lists(dir):
		file := bundle.File{Path: filepath.Base(dir), From: dir, Size: st.Size(), Version: st.ModTime().UnixNano()}
		err = f.pack(bundle.Selection{Files: []bundle.File{file}, Size: file.Size}, nil, "")
	default:
		err = usage("%s is a file", name).WithHint("name the folder it is in: %s", asPath(filepath.Dir(name)))
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

// openDir selects the files of a folder. Only what the recipe deploys is
// uploaded, so the source of a site stays here.
func (f *folder) openDir(ctx context.Context, name string) error {
	f.repo, _ = detectRepo(ctx, f.dir)
	var recipe []byte
	sub, needed := ".", ""
	if fileExists(filepath.Join(f.dir, config.RecipeFile)) {
		r, err := config.LoadRecipe(f.dir)
		if err != nil {
			return domain.Errorf(domain.CodeInvalidRecipe, "%v", err).WithHint("check it with: deployer validate %s", asPath(name))
		}
		if recipe, err = os.ReadFile(filepath.Join(f.dir, config.RecipeFile)); err != nil {
			return err
		}
		needed = r.Source.Dockerfile
		if r.Source.Static != "" {
			sub, needed = r.Source.Static, path.Join(r.Source.Static, "index.html")
		}
	} else if sub = findStaticSite(f.dir); sub != "" {
		needed = path.Join(sub, "index.html")
	} else if err := onlyListed(f.dir, name); err != nil {
		return err
	}
	selected, err := bundle.Select(ctx, f.dir, cmp.Or(sub, "."))
	if err != nil {
		return err
	}
	if needed != "" {
		f.ensure(&selected, needed)
	}
	return f.pack(selected, recipe, sub)
}

// openZip selects the files of a zip file, as openDir does for a folder. The
// server checks the rest of its recipe.
func (f *folder) openZip(name string) error {
	selected, err := bundle.SelectZip(f.dir)
	if err != nil {
		return err
	}
	find := func(name string) int {
		return slices.IndexFunc(selected.Files, func(file bundle.File) bool { return file.Path == path.Clean(name) })
	}
	has := func(name string) bool { return find(name) >= 0 }
	if !has(config.RecipeFile) {
		sub := staticSite(has)
		if sub == "" {
			for _, file := range selected.Files {
				if !webui.Lists(file.Path) && !systemFile(file.Path) {
					return notDeployable(name, file.Path)
				}
			}
		}
		onlyIn(&selected, sub)
		return f.pack(selected, nil, sub)
	}
	recipe, err := bundle.Read(selected.Files[find(config.RecipeFile)])
	if err != nil {
		return err
	}
	r, err := config.ParseRecipe(recipe)
	needed := r.Source.Dockerfile
	if r.Source.Static != "" {
		needed = path.Join(r.Source.Static, "index.html")
	}
	if err == nil && !has(needed) {
		err = fmt.Errorf("%s is missing", needed)
	}
	if err != nil {
		return domain.Errorf(domain.CodeInvalidRecipe, "%s in %s: %v", config.RecipeFile, name, err)
	}
	onlyIn(&selected, r.Source.Static)
	return f.pack(selected, recipe, ".")
}

// onlyIn leaves out what is not in the folder sub, which can be empty.
func onlyIn(selected *bundle.Selection, sub string) {
	if sub = path.Clean(sub); sub != "." {
		selected.Files = slices.DeleteFunc(selected.Files, func(file bundle.File) bool { return !strings.HasPrefix(file.Path, sub+"/") })
	}
}

// pack decides what the archive holds. Without a recipe, the files are served
// as a website, whose index.html is in the folder sub. If there is none, sub is
// empty, and they get a page that lists them.
func (f *folder) pack(selected bundle.Selection, recipe []byte, sub string) error {
	f.own, f.site = selected.Files, website
	switch {
	case recipe != nil:
		f.site = notASite
	case sub == "":
		f.site = filePage
		f.own = slices.DeleteFunc(f.own, func(file bundle.File) bool { return systemFile(file.Path) })
		if len(f.own) == 0 {
			return usage("there is nothing to upload in %s; Git ignores its files", f.shown())
		}
	}
	for _, file := range f.own {
		f.size += file.Size
		if f.site != notASite { // They get a folder of their own, next to the recipe.
			file.Path = path.Join(siteFolder, file.Path)
		}
		if file.Path != config.RecipeFile {
			f.archive = append(f.archive, file)
		}
	}
	if f.site != notASite {
		recipe = fmt.Appendf(nil, staticRecipeTemplate, path.Join(siteFolder, sub))
	}
	if f.site == filePage {
		listed := make([]webui.File, len(f.own))
		for i, file := range f.own {
			listed[i] = webui.File{Path: file.Path, Size: file.Size}
		}
		var page bytes.Buffer
		if err := webui.RenderFiles(&page, f.title(), listed); err != nil {
			return err
		}
		f.archive = append(f.archive, made(path.Join(siteFolder, "index.html"), page.Bytes()))
	}
	f.archive = append(f.archive, made(config.RecipeFile, recipe))
	if len(selected.Secrets) > 0 {
		f.notes = append(f.notes, list(selected.Secrets, "was", "were")+" not uploaded; .env files can hold secrets")
	}
	if len(selected.Links) > 0 {
		f.notes = append(f.notes, list(selected.Links, "was", "were")+" not uploaded; links can't lead out of the folder")
	}
	return nil
}

func made(name string, content []byte) bundle.File {
	return bundle.File{Path: name, Data: content, Size: int64(len(content))}
}

// siteFolder is where the archive holds the files of a folder without a recipe.
const siteFolder = "site"

// ensure adds a file that nothing works without, even if Git ignores it.
func (f *folder) ensure(selected *bundle.Selection, name string) {
	name = path.Clean(name)
	from := filepath.Join(f.dir, filepath.FromSlash(name))
	st, err := os.Stat(from)
	if err != nil || slices.ContainsFunc(selected.Files, func(file bundle.File) bool { return file.Path == name }) {
		return
	}
	selected.Files = append(selected.Files, bundle.File{Path: name, From: from, Size: st.Size(), Version: st.ModTime().UnixNano()})
}

// onlyListed fails if a folder holds anything that a page of files can't list.
// It stops at the first such file, so that a large folder isn't searched for
// nothing. The home folder is never meant.
func onlyListed(dir, name string) error {
	if home, err := os.UserHomeDir(); err == nil && home == dir {
		return missingRecipe(name)
	}
	other, found := "", false
	err := filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case file == dir:
			return nil
		case systemFile(filepath.ToSlash(file[len(dir):])):
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		case e.IsDir():
			return nil
		case webui.Lists(file):
			found = true
			return nil
		}
		other, _ = filepath.Rel(dir, file)
		return fs.SkipAll
	})
	switch {
	case err != nil:
		return err
	case other == "" && found:
		return nil
	}
	for _, built := range []string{"dist", "build", "out"} {
		if _, err := config.StaticDir(dir, built); err == nil {
			return missingRecipe(name).WithHint("deploy the built site: deployer deploy %s", asPath(filepath.Join(name, built)))
		}
	}
	if fileExists(filepath.Join(dir, "package.json")) {
		return missingRecipe(name).WithHint("build the site and deploy the folder with the result, or run deployer init for an app with a Dockerfile")
	}
	return notDeployable(name, filepath.ToSlash(other))
}

// systemFile reports whether a file belongs to the computer more than to the
// person, such as .DS_Store or Thumbs.db. A page of files leaves it out.
func systemFile(name string) bool {
	switch strings.ToLower(path.Base(name)) {
	case "thumbs.db", "desktop.ini":
		return true
	}
	return strings.Contains("/"+name, "/.")
}

func missingRecipe(name string) *domain.Error {
	return domain.Errorf(domain.CodeInvalidRecipe, "%s has no %s, and no index.html to serve as a website", asPath(name), config.RecipeFile).
		WithHint("run deployer init in the folder to create one")
}

// notDeployable explains what a folder lacks. other is a file that kept it
// from being shown as a page of files, if it holds any.
func notDeployable(name, other string) error {
	e := missingRecipe(name)
	if other == "" {
		return e
	}
	return e.WithHint("run deployer init in the folder to create one; folders with only media, documents, and archives get a page that lists them, but %s is neither", other)
}

// list renders names as "a, b and 3 more were".
func list(names []string, one, many string) string {
	if len(names) == 1 {
		return names[0] + " " + one
	}
	text := strings.Join(names[:min(len(names), 3)], ", ")
	if more := len(names) - 3; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text + " " + many
}

// asPath writes a folder so that it can be pasted into a command and is
// recognized as one.
func asPath(name string) string {
	name = filepath.ToSlash(filepath.Clean(name))
	if !isPath(name) {
		name = "./" + name
	}
	if strings.ContainsAny(name, " '()&;$*?[]") {
		name = `"` + name + `"`
	}
	return name
}

// shown is the folder as a person would write it.
func (f *folder) shown() string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, f.dir); err == nil && filepath.IsLocal(rel) && rel != "." {
			return filepath.Join("~", rel)
		}
	}
	return f.dir
}

func (f *folder) about() string {
	count := fmt.Sprintf("%d files", len(f.own))
	if len(f.own) == 1 {
		count = "1 file"
	}
	switch f.site {
	case website:
		count = "website, " + count
	case filePage:
		count = "page with " + count
	}
	return count + ", " + domain.FormatSize(f.size)
}

// title is the name of the folder or file, without its extension.
func (f *folder) title() string {
	name := filepath.Base(f.dir)
	if f.single {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}

// kind is what the person calls it.
func (f *folder) kind() string {
	if f.single {
		return "file"
	}
	return "folder"
}

// projectName suggests a project for the folder. The output folder of a build
// says nothing about what it holds.
func (f *folder) projectName() string {
	title := f.title()
	switch title {
	case "dist", "build", "out", "public":
		title = filepath.Base(filepath.Dir(f.dir))
	}
	if name := domain.Slug(title, domain.MaxProjectNameLength); name != "" {
		return name
	}
	return "site"
}

// projectForFolder returns the project to deploy a folder to: the one it was
// deployed to before, the one of the repository it is in, or one named after
// it.
func (a *app) projectForFolder(ctx context.Context, c *client.Client, f *folder) (domain.Project, error) {
	projects, err := c.Projects(ctx)
	if err != nil {
		return domain.Project{}, err
	}
	previews, err := a.uploadedFrom(ctx, c, f.dir)
	if err != nil {
		return domain.Project{}, err
	}
	if len(previews) > 0 {
		for _, p := range projects {
			if p.ID == previews[0].ProjectID {
				return p, nil
			}
		}
	}
	if f.repo != nil {
		if _, err := domain.NormalizeRepository(f.repo.Origin); err == nil {
			return a.projectForRepo(ctx, c, f.repo)
		}
	}
	base := f.projectName()
	for n := 1; n <= 20; n++ {
		name := base
		if n > 1 {
			suffix := fmt.Sprintf("-%d", n)
			name = strings.TrimRight(base[:min(len(base), domain.MaxProjectNameLength-len(suffix))], "-") + suffix
		}
		if i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.Name == name }); i >= 0 {
			if projects[i].Repository == "" {
				return projects[i], nil
			}
			continue // A repository's project, and this folder isn't in it.
		}
		p, err := c.CreateProject(ctx, domain.CreateProjectRequest{Name: name}, "")
		if domain.CodeOf(err) == domain.CodeAlreadyExists {
			continue
		}
		if err == nil {
			a.done("Created project %s", p.Name)
		}
		return p, err
	}
	return domain.Project{}, usage("could not choose a project for %s", f.shown()).WithHint("name one: deployer deploy PROJECT %s", asPath(f.dir))
}

// uploadLimits returns what the server accepts. It fails if the server is too
// old to receive folders, or if f, which can be nil, is too large for it.
func uploadLimits(status domain.ServerStatus, f *folder) (domain.UploadLimits, error) {
	if status.Uploads == nil {
		return domain.UploadLimits{}, domain.Errorf(domain.CodeUnsupported, "this server is too old to receive folders").
			WithHint("an administrator upgrades it by running deployer upgrade on the server")
	}
	if f == nil {
		return *status.Uploads, nil
	}
	return *status.Uploads, bundle.CheckSize(f.own, status.Uploads.MaxSize)
}

// deployedFolder remembers which folder a preview was uploaded from, so that
// an update can upload it again. Only this computer knows.
type deployedFolder struct {
	Deployment string `json:"deployment"`
	Folder     string `json:"folder"`
}

// maxDeployedFolders bounds the file; the oldest are forgotten first.
const maxDeployedFolders = 200

func (e Env) foldersPath() string { return filepath.Join(e.ConfigDir, "folders.json") }

// deployedFolders are the remembered folders, oldest first. Losing them only
// means that the next update has to name its folder.
func (a *app) deployedFolders() []deployedFolder {
	var known []deployedFolder
	if data, err := os.ReadFile(a.env.foldersPath()); err == nil {
		json.Unmarshal(data, &known)
	}
	return known
}

func (a *app) rememberFolder(deployment string, f *folder) {
	known := slices.DeleteFunc(a.deployedFolders(), func(k deployedFolder) bool { return k.Deployment == deployment })
	known = append(known, deployedFolder{deployment, f.dir})
	known = known[max(0, len(known)-maxDeployedFolders):]
	data, err := json.MarshalIndent(known, "", "  ")
	if err == nil {
		err = secretfile.Replace(a.env.foldersPath(), string(data))
	}
	if err != nil {
		a.warn("could not remember the folder for the next update: %v", err)
	}
}

// deployed reports whether this computer uploaded dir before.
func (a *app) deployed(dir string) bool {
	return slices.ContainsFunc(a.deployedFolders(), func(k deployedFolder) bool { return k.Folder == dir })
}

// uploadedFrom returns the live previews that were uploaded from dir, newest
// first.
func (a *app) uploadedFrom(ctx context.Context, c *client.Client, dir string) ([]domain.Deployment, error) {
	if !a.deployed(dir) {
		return nil, nil
	}
	from := map[string]bool{}
	for _, k := range a.deployedFolders() {
		from[k.Deployment] = k.Folder == dir
	}
	all, err := c.Deployments(ctx, client.ListOptions{})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(d domain.Deployment) bool { return !d.Uploaded() || !from[d.ID] }), nil
}

// folderOf opens the folder a preview was uploaded from.
func (a *app) folderOf(ctx context.Context, d domain.Deployment) (*folder, error) {
	for _, k := range a.deployedFolders() {
		if k.Deployment == d.ID {
			return a.openFolder(ctx, k.Folder)
		}
	}
	return nil, usage("this computer doesn't know which folder %s was uploaded from", d.Name).
		WithHint("name it: deployer update %s ./FOLDER", d.Name)
}

// workFolder is the working directory as folders are remembered.
func (a *app) workFolder() string {
	if dir, err := filepath.EvalSymlinks(a.env.WorkDir); err == nil {
		return dir
	}
	return a.env.WorkDir
}

// updateFromFolder uploads a preview's folder again and queues the update.
func (a *app) updateFromFolder(ctx context.Context, c *client.Client, d domain.Deployment, f *folder, key string, w *work) (domain.Operation, error) {
	status, err := c.Status(ctx)
	if err != nil {
		return domain.Operation{}, err
	}
	limits, err := uploadLimits(status, f)
	if err != nil {
		return domain.Operation{}, err
	}
	u, err := a.sendFolder(ctx, c, d.ProjectID, f, limits, w)
	if err != nil {
		return domain.Operation{}, err
	}
	return c.Update(ctx, d.ID, domain.UpdateDeploymentRequest{Upload: u.ID}, key)
}
