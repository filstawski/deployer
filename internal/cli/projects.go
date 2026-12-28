package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

func (a *app) projectCommand() *cobra.Command {
	cmd := group("project", "Manage registered repositories", "projects")
	var repo string
	add := &cobra.Command{
		Use:     "add NAME --repo URL",
		Short:   "Register a repository",
		Long:    "Register a Git repository. You usually don't need this: deployer deploy registers the current repository automatically.",
		Example: "  deployer project add shop --repo https://github.com/acme/shop",
		Args:    exactArgs(1, "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if repo == "" {
				return usage("--repo is required")
			}
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := c.CreateProject(cmd.Context(), domain.CreateProjectRequest{Name: args[0], Repository: repo}, "")
			if err != nil {
				return err
			}
			return a.out.result(p, func() { a.out.success("Registered %s (%s)", p.Name, p.Repository) })
		},
	}
	add.Flags().StringVar(&repo, "repo", "", "HTTPS Git URL; GitHub SSH remotes are converted")

	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List projects",
		Args:    exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			list, err := c.Projects(cmd.Context())
			if err != nil {
				return err
			}
			return a.out.result(list, func() {
				if len(list) == 0 {
					a.out.line("No projects. Run %s inside a repository to register it.", a.out.st.Signal("deployer deploy"))
					return
				}
				rows := make([][]string, len(list))
				for i, p := range list {
					rows[i] = []string{a.out.st.Bold(p.Name), a.out.st.Quiet(p.ID), p.Repository}
				}
				a.out.table([]string{"NAME", "ID", "REPOSITORY"}, rows)
			})
		},
	}

	show := &cobra.Command{
		Use:               "show NAME",
		ValidArgsFunction: a.completeProjects,
		Short:             "Show a project",
		Args:              exactArgs(1, "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := c.Project(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return a.out.result(p, func() {
				if st := a.out.st; st.Enabled {
					a.out.details(termui.Card{Title: st.Bold(p.Name), Fields: [][2]string{
						{"Repository", st.URL(p.Repository)}, {"Created", ago(p.CreatedAt, a.env.Now())}, {"ID", st.Quiet(p.ID)},
					}})
					return
				}
				a.out.fields([][2]string{{"Name", p.Name}, {"ID", p.ID}, {"Repository", p.Repository}, {"Created", a.out.when(&p.CreatedAt)}})
			})
		},
	}

	verify := &cobra.Command{
		Use:               "verify NAME",
		ValidArgsFunction: a.completeProjects,
		Short:             "Check that the server can read a project's repository",
		Args:              exactArgs(1, "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			op, err := c.VerifyProject(cmd.Context(), args[0], "")
			if err != nil {
				return err
			}
			waiting, w := a.startWork(cmd.Context(), termui.WorkOptions{}, false)
			if op, err = a.waitOperation(waiting, c, op.ID, 2*time.Minute, w); err != nil {
				return a.failWork(w, "The server can't read "+args[0], err, "")
			}
			done := "The server can read " + args[0]
			return a.succeed(w, op, termui.Outcome{Dot: termui.Running, Text: done}, func() { a.out.success("%s", done) })
		},
	}

	var yes bool
	remove := &cobra.Command{
		Use:               "remove NAME",
		ValidArgsFunction: a.completeProjects,
		Aliases:           []string{"rm"},
		Short:             "Unregister a project without live deployments",
		Args:              exactArgs(1, "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return usage("removing a project deletes its history; pass --yes")
			}
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := c.DeleteProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return a.out.result(p, func() { a.out.success("Removed project %s", p.Name) })
		},
	}
	remove.Flags().BoolVarP(&yes, "yes", "y", false, "confirm removal")
	cmd.AddCommand(add, list, show, verify, remove)
	return cmd
}

var exposePattern = regexp.MustCompile(`(?mi)^\s*EXPOSE\s+(\d+)`)

func (a *app) initCommand() *cobra.Command {
	var port int
	var dockerfile, health, static string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a deployer.yaml for the current repository",
		Long: `Create a deployer.yaml in the current directory.

With a Dockerfile, the port is taken from its EXPOSE instruction unless --port
is given. A site of plain files needs no Dockerfile: Deployer serves a folder
with an index.html, which init finds by itself or takes from --static.`,
		Example: `  deployer init
  deployer init --port 3000 --health /
  deployer init --static public`,
		Args: exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := filepath.Join(a.env.WorkDir, config.RecipeFile)
			if fileExists(path) {
				return usage("%s already exists", config.RecipeFile).WithHint("check it with: deployer validate")
			}
			if static != "" {
				for _, f := range []string{"dockerfile", "port", "health"} {
					if cmd.Flags().Changed(f) {
						return usage("--%s only applies to a Dockerfile; leave it out with --static", f)
					}
				}
				return a.initStatic(path, static)
			}
			df, err := os.ReadFile(filepath.Join(a.env.WorkDir, dockerfile))
			if errors.Is(err, os.ErrNotExist) {
				found := ""
				if !cmd.Flags().Changed("dockerfile") {
					found = findStaticSite(a.env.WorkDir)
				}
				if found == "" {
					return usage("no %s found; Deployer builds your app from a Dockerfile", dockerfile).
						WithHint("add a Dockerfile, or point to one with --dockerfile; for a site of plain files, name its folder with --static")
				}
				if a.canPrompt() {
					if err := a.askStatic(cmd, &found); err != nil {
						return err
					}
				}
				return a.initStatic(path, found)
			}
			if err != nil {
				return err
			}
			if port == 0 {
				if m := exposePattern.FindSubmatch(df); m != nil {
					port, _ = strconv.Atoi(string(m[1]))
				}
			}
			if a.canPrompt() {
				if err := a.askRecipe(cmd, &port, &health); err != nil {
					return err
				}
			}
			if port == 0 {
				return usage("could not find the app's port in %s", dockerfile).WithHint("pass it with --port 3000")
			}
			// Recipes use forward slashes on every platform.
			recipe := fmt.Sprintf(recipeTemplate, filepath.ToSlash(dockerfile), port, health)
			if _, err := config.ParseRecipe([]byte(recipe)); err != nil {
				return usage("%v", err)
			}
			if err := os.WriteFile(path, []byte(recipe), 0o644); err != nil {
				return err
			}
			return a.out.result(map[string]string{"path": path}, func() {
				st := a.out.st
				a.out.success("Created %s (port %d, health check %s)", config.RecipeFile, port, health)
				a.out.line("\nNext:\n  1. Make sure the app listens on %s and answers %s\n  2. Commit and push %s\n  3. Run %s",
					st.Bold(fmt.Sprintf("0.0.0.0:%d", port)), st.Bold(health), st.Bold(config.RecipeFile), st.Signal("deployer deploy"))
			})
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "port the app listens on inside the container")
	cmd.Flags().StringVar(&dockerfile, "dockerfile", "Dockerfile", "path of the Dockerfile")
	cmd.Flags().StringVar(&health, "health", "/health", "path that returns a success status once the app is ready")
	cmd.Flags().StringVar(&static, "static", "", "folder of files to serve without a Dockerfile, such as public")
	return cmd
}

// findStaticSite returns the folder in dir that holds a site of plain files,
// or "" when there is none. With a package.json, an index.html is usually the
// source of a site that still has to be built, so nothing is assumed.
func findStaticSite(dir string) string {
	if fileExists(filepath.Join(dir, "package.json")) {
		return ""
	}
	for _, folder := range []string{".", "public", "site", "www"} {
		if _, err := config.StaticDir(dir, folder); err == nil {
			return folder
		}
	}
	return ""
}

// askStatic asks for the folder to serve, suggesting the one that was found.
func (a *app) askStatic(cmd *cobra.Command, folder *string) error {
	return a.ask(cmd.Context(), termui.Field{
		Title: "Folder", Description: "Where your index.html is; visitors can see everything in this folder", Value: folder,
		Validate: func(v string) error {
			_, err := config.StaticDir(a.env.WorkDir, v)
			return err
		},
	})
}

// initStatic writes the recipe of a static site to path.
func (a *app) initStatic(path, folder string) error {
	// Recipes use forward slashes on every platform.
	folder = filepath.ToSlash(filepath.Clean(folder))
	recipe := fmt.Sprintf(staticRecipeTemplate, folder)
	r, err := config.ParseRecipe([]byte(recipe))
	if err == nil {
		_, err = r.Resolve(a.env.WorkDir)
	}
	if err != nil {
		return usage("%v", err)
	}
	if err := os.WriteFile(path, []byte(recipe), 0o644); err != nil {
		return err
	}
	return a.out.result(map[string]string{"path": path}, func() {
		st, name := a.out.st, folder
		if folder == "." {
			name = "this folder"
		}
		a.out.success("Created %s (serves %s)", config.RecipeFile, name)
		a.out.line("\nVisitors can see everything in %s, except names that start with a dot.", name)
		a.out.line("\nNext:\n  1. Commit and push %s\n  2. Run %s", st.Bold(config.RecipeFile), st.Signal("deployer deploy"))
	})
}

// askRecipe asks for the port and health check path that flags did not set,
// suggesting what was found in the Dockerfile.
func (a *app) askRecipe(cmd *cobra.Command, port *int, health *string) error {
	var fields []termui.Field
	portText := ""
	if !cmd.Flags().Changed("port") {
		if *port != 0 {
			portText = strconv.Itoa(*port)
		}
		fields = append(fields, termui.Field{
			Title: "Port", Description: "The port your app listens on inside the container", Value: &portText,
			Validate: func(v string) error {
				if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
					return fmt.Errorf("enter a port between 1 and 65535")
				}
				return nil
			},
		})
	}
	if !cmd.Flags().Changed("health") {
		fields = append(fields, termui.Field{
			Title: "Health check", Description: "A path that answers once the app is ready; / works for static sites", Value: health,
			Validate: func(v string) error {
				if !strings.HasPrefix(v, "/") {
					return fmt.Errorf("start the path with /")
				}
				return nil
			},
		})
	}
	if len(fields) == 0 {
		return nil
	}
	if err := a.ask(cmd.Context(), fields...); err != nil {
		return err
	}
	if portText != "" {
		*port, _ = strconv.Atoi(portText)
	}
	return nil
}

const recipeHeader = `# yaml-language-server: $schema=https://raw.githubusercontent.com/filstawski/deployer/main/schemas/deployer.schema.json
# Deployer project recipe: https://github.com/filstawski/deployer/blob/main/docs/projects.md
version: 1
source:
`

const staticRecipeTemplate = recipeHeader + `  static: %s
`

const recipeTemplate = recipeHeader + `  dockerfile: %s
  context: .
http:
  port: %d
  healthcheck:
    path: %s
    timeout: 90s
# environment:
#   NODE_ENV: production
`

func (a *app) validateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "validate [DIR]",
		Short: "Check a repository's deployer.yaml",
		Args:  maxArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := a.env.WorkDir
			if len(args) == 1 {
				dir = args[0]
			}
			r, err := config.LoadRecipe(dir)
			if err != nil {
				return usage("%v", err)
			}
			if r.Source.Static != "" {
				return a.out.result(map[string]any{"valid": true, "static": r.Source.Static}, func() {
					a.out.success("%s is valid", config.RecipeFile)
					a.out.fields([][2]string{{"  Static folder", r.Source.Static}})
				})
			}
			summary := map[string]any{"valid": true, "dockerfile": r.Source.Dockerfile, "context": r.Source.Context,
				"port": r.HTTP.Port, "health_path": r.HTTP.Healthcheck.Path, "health_timeout": r.HTTP.Healthcheck.Timeout.D().String()}
			return a.out.result(summary, func() {
				a.out.success("%s is valid", config.RecipeFile)
				a.out.fields([][2]string{{"  Dockerfile", r.Source.Dockerfile}, {"  Context", r.Source.Context},
					{"  Port", strconv.Itoa(r.HTTP.Port)}, {"  Health check", r.HTTP.Healthcheck.Path + " within " + domain.FormatDuration(r.HTTP.Healthcheck.Timeout.D())}})
			})
		},
	}
}
