package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// RecipeFile is the project recipe's file name at the repository root.
const RecipeFile = "deployer.yaml"

// StaticPort is the port Deployer's file server listens on in the container of
// a static site.
const StaticPort = 8080

const maxRecipeSize = 64 << 10

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Recipe is a project's deployer.yaml. It describes one HTTP service, which is
// either built from a Dockerfile or a folder of static files. Unknown fields
// are rejected rather than silently ignored.
type Recipe struct {
	Version int `yaml:"version"`
	// Project is informational; the server identifies projects by registration.
	Project     string            `yaml:"project,omitempty"`
	Source      RecipeSource      `yaml:"source"`
	HTTP        RecipeHTTP        `yaml:"http"`
	Environment map[string]string `yaml:"environment,omitempty"`
}

// RecipeSource locates what to deploy, relative to the repository root: a
// Dockerfile and its build context, which are independent to support
// monorepos, or a folder of static files.
type RecipeSource struct {
	Dockerfile string `yaml:"dockerfile,omitempty"`
	Context    string `yaml:"context,omitempty"`
	// Static is a folder that Deployer serves itself, without a Dockerfile.
	Static string `yaml:"static,omitempty"`
}

// RecipeHTTP describes the HTTP service the gateway routes to.
type RecipeHTTP struct {
	// Service names the routed service; only "web" is supported.
	Service     string      `yaml:"service,omitempty"`
	Port        int         `yaml:"port"`
	Healthcheck Healthcheck `yaml:"healthcheck,omitempty"`
}

// Healthcheck is the readiness check that gates traffic.
type Healthcheck struct {
	Path    string   `yaml:"path,omitempty"`
	Timeout Duration `yaml:"timeout,omitempty"`
}

// ReservedEnvironment lists variables Deployer sets for every deployment.
var ReservedEnvironment = []string{"PORT", "DEPLOYER_URL", "DEPLOYER_DEPLOYMENT_ID", "DEPLOYER_REF", "DEPLOYER_COMMIT"}

// recipeDefaults are the settings of a recipe that leaves them out.
func recipeDefaults() Recipe {
	return Recipe{
		Source: RecipeSource{Context: "."},
		HTTP:   RecipeHTTP{Service: "web", Healthcheck: Healthcheck{Path: "/health", Timeout: Duration(90 * time.Second)}},
	}
}

// ParseRecipe decodes, defaults, and validates recipe contents. Paths are
// checked against a checkout separately with Resolve.
func ParseRecipe(data []byte) (Recipe, error) {
	r := recipeDefaults()
	if len(data) > maxRecipeSize {
		return r, fmt.Errorf("%s is larger than 64 KiB", RecipeFile)
	}
	if err := decodeStrict(data, &r); err != nil {
		return r, err
	}
	if r.Source.Static != "" {
		if err := r.validateStatic(); err != nil {
			return r, err
		}
		// Every static site has an index.html, so / answers once it is served.
		r.HTTP.Port, r.HTTP.Healthcheck.Path = StaticPort, "/"
	}
	return r, r.validate()
}

// validateStatic rejects settings that have no effect on a static site.
func (r Recipe) validateStatic() error {
	defaults := recipeDefaults()
	switch {
	case r.Source.Dockerfile != "":
		return fmt.Errorf("source: use either dockerfile or static, not both")
	case r.Source.Context != defaults.Source.Context:
		return fmt.Errorf("source.context: only applies to a Dockerfile; remove it, or remove source.static")
	case r.HTTP != defaults.HTTP:
		return fmt.Errorf("http: only applies to a Dockerfile; remove it, because Deployer serves source.static itself")
	case len(r.Environment) > 0:
		return fmt.Errorf("environment: only applies to a Dockerfile; static files cannot read variables")
	}
	return nil
}

var drivePattern = regexp.MustCompile(`^[A-Za-z]:`)

func (r Recipe) validate() error {
	hc := r.HTTP.Healthcheck
	switch {
	case r.Version != 1:
		return fmt.Errorf("version: must be 1")
	case r.Source.Dockerfile == "" && r.Source.Static == "":
		return fmt.Errorf("source: needs dockerfile, for example Dockerfile, or static, a folder of files to serve")
	case r.HTTP.Service != "web":
		return fmt.Errorf("http.service: only \"web\" is supported")
	case r.HTTP.Port < 1 || r.HTTP.Port > 65535:
		return fmt.Errorf("http.port: must be the port your app listens on inside the container (1-65535)")
	case !strings.HasPrefix(hc.Path, "/") || strings.HasPrefix(hc.Path, "//") || strings.ContainsAny(hc.Path, " \r\n#?"):
		return fmt.Errorf("http.healthcheck.path: must be an absolute path such as /health")
	case hc.Timeout.D() < time.Second || hc.Timeout.D() > 5*time.Minute:
		return fmt.Errorf("http.healthcheck.timeout: must be between 1s and 5m")
	case len(r.Environment) > 100:
		return fmt.Errorf("environment: at most 100 variables are supported")
	}
	// The server builds on Linux, so a recipe's paths mean the same on every
	// platform: relative, with forward slashes.
	paths := []struct{ field, path string }{{"source.dockerfile", r.Source.Dockerfile}, {"source.context", r.Source.Context}}
	if r.Source.Static != "" {
		paths = []struct{ field, path string }{{"source.static", r.Source.Static}}
	}
	for _, p := range paths {
		slashed := strings.ReplaceAll(p.path, `\`, "/")
		switch {
		case p.path == "" || path.IsAbs(slashed) || drivePattern.MatchString(p.path):
			return fmt.Errorf("%s: must be a path relative to the repository root", p.field)
		case slashed != p.path:
			return fmt.Errorf("%s: use forward slashes, as in %s", p.field, slashed)
		}
	}
	for k, v := range r.Environment {
		switch {
		case !envName.MatchString(k):
			return fmt.Errorf("environment: %q is not a valid variable name", k)
		case strings.HasPrefix(k, "DEPLOYER_") || k == "PORT":
			return fmt.Errorf("environment: %s is set by Deployer and cannot be overridden", k)
		case strings.ContainsRune(v, 0):
			return fmt.Errorf("environment: %s contains a NUL byte", k)
		}
	}
	return nil
}

// ResolvedRecipe is a recipe whose paths were checked against a checkout.
type ResolvedRecipe struct {
	Recipe
	Root       string
	Dockerfile string // Absolute path to the Dockerfile.
	Context    string // Absolute path to the build context directory.
	// Static is the absolute path to the folder of a static site. Dockerfile
	// and Context are then empty.
	Static string
}

// LoadRecipe reads deployer.yaml from a checkout and resolves its paths.
func LoadRecipe(root string) (ResolvedRecipe, error) {
	path, err := SafePath(root, RecipeFile)
	if errors.Is(err, fs.ErrNotExist) {
		return ResolvedRecipe{}, fmt.Errorf("%s not found at the repository root; run deployer init to create one", RecipeFile)
	}
	if err != nil {
		return ResolvedRecipe{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return ResolvedRecipe{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRecipeSize+1))
	if err != nil {
		return ResolvedRecipe{}, err
	}
	r, err := ParseRecipe(data)
	if err != nil {
		return ResolvedRecipe{}, fmt.Errorf("%s: %w", RecipeFile, err)
	}
	return r.Resolve(root)
}

// Resolve checks that what the recipe deploys exists inside root.
func (r Recipe) Resolve(root string) (ResolvedRecipe, error) {
	out := ResolvedRecipe{Recipe: r, Root: root}
	var err error
	if r.Source.Static != "" {
		if out.Static, err = StaticDir(root, r.Source.Static); err != nil {
			return out, fmt.Errorf("%s: source.static: %w", RecipeFile, err)
		}
		return out, nil
	}
	if out.Dockerfile, err = SafePath(root, r.Source.Dockerfile); err != nil {
		return out, fmt.Errorf("%s: source.dockerfile: %w", RecipeFile, err)
	}
	if st, err := os.Stat(out.Dockerfile); err != nil || !st.Mode().IsRegular() {
		return out, fmt.Errorf("%s: source.dockerfile: %s is not a file", RecipeFile, r.Source.Dockerfile)
	}
	if out.Context, err = SafePath(root, r.Source.Context); err != nil {
		return out, fmt.Errorf("%s: source.context: %w", RecipeFile, err)
	}
	if st, err := os.Stat(out.Context); err != nil || !st.IsDir() {
		return out, fmt.Errorf("%s: source.context: %s is not a directory", RecipeFile, r.Source.Context)
	}
	return out, nil
}

// StaticDir returns the absolute path of a static site's folder inside root.
// The folder must contain an index.html, or its preview would open on an
// error page.
func StaticDir(root, relative string) (string, error) {
	dir, err := SafePath(root, relative)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s is not a folder", relative)
	}
	if index, err := SafePath(dir, "index.html"); err == nil {
		if st, err := os.Stat(index); err == nil && st.Mode().IsRegular() {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%s has no index.html, the page a site opens with", relative)
}

// SafePath resolves relative inside root, following symlinks, and fails if
// the result escapes root. Repository content is untrusted input.
func SafePath(root, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return "", fmt.Errorf("path must be relative to the repository root")
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if base, err = filepath.Abs(base); err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(base, relative))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%s does not exist: %w", relative, fs.ErrNotExist)
		}
		return "", err
	}
	rel, err := filepath.Rel(base, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s points outside the repository", relative)
	}
	return full, nil
}
