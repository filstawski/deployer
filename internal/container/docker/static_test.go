package docker

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/filstawski/deployer/internal/container"
)

func TestSites(t *testing.T) {
	ctx := context.Background()
	d := New(Options{InstallationID: "test", StateDir: t.TempDir()})
	d.gatewayImage = "sha256:gateway"
	source := t.TempDir()
	for name, content := range map[string]string{"index.html": "hi", "img/a.png": "png", ".git/config": "private", ".well-known/x": "y"} {
		p := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("index.html", filepath.Join(source, "home.html")); err != nil {
		t.Fatal(err)
	}
	// What an interrupted attempt left behind is no obstacle.
	if err := os.MkdirAll(filepath.Join(d.sites("dpl_1"), "v1.part", "img"), 0o700); err != nil {
		t.Fatal(err)
	}

	var log bytes.Buffer
	spec := container.BuildSpec{DeploymentID: "dpl_1", Version: "v1", Static: source}
	image, err := d.Build(ctx, spec, &log)
	if err != nil || image != "site:v1" || log.String() != "Serving 3 files, 6 bytes\n" {
		t.Fatalf("built %q: %v\n%s", image, err, &log)
	}
	dir, _ := d.siteDir("dpl_1", image)
	var found []string
	filepath.WalkDir(dir, func(p string, e os.DirEntry, _ error) error {
		info, _ := e.Info()
		if e.IsDir() && info.Mode().Perm() != 0o755 {
			t.Errorf("%s has mode %v; the file server couldn't read it", p, info.Mode())
		}
		if !e.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			found = append(found, rel)
		}
		return nil
	})
	if want := []string{".well-known/x", "home.html", "img/a.png", "index.html"}; !slices.Equal(found, want) {
		t.Fatalf("the site has %v, want %v", found, want)
	}
	// The files take no space of their own, and stay when the source goes.
	a, _ := os.Stat(filepath.Join(source, "index.html"))
	b, _ := os.Stat(filepath.Join(dir, "index.html"))
	if !os.SameFile(a, b) {
		t.Error("the files were copied")
	}
	os.RemoveAll(source)
	if again, err := d.Build(ctx, spec, &log); err != nil || again != image {
		t.Fatalf("built again: %q %v", again, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "index.html")); err != nil || string(content) != "hi" {
		t.Fatalf("index.html: %q %v", content, err)
	}

	run := container.RunSpec{DeploymentID: "dpl_1", Image: image, Port: 8080}
	args := strings.Join(d.createArgs(run, "hash"), " ")
	if want := "--read-only --mount type=bind,src=" + dir + ",dst=/site,readonly --entrypoint /deployerd sha256:gateway static /site"; !strings.HasSuffix(args, want) {
		t.Errorf("docker %s\nshould end with %s", args, want)
	}
	// A new release of the file server replaces the container of a site, but
	// not that of an app.
	app := container.RunSpec{DeploymentID: "dpl_1", Image: "sha256:app"}
	site, other := d.runSpecHash(run), d.runSpecHash(app)
	d.gatewayImage = "sha256:new"
	if d.runSpecHash(run) == site || d.runSpecHash(app) != other {
		t.Error("the wrong containers are replaced after an upgrade")
	}

	if err := d.RemoveImage(ctx, "dpl_1", image); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the site is still there: %v", err)
	}
}

func TestCopyFile(t *testing.T) {
	from, to := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	if err := os.WriteFile(from, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(from)
	if err := copyFile(from, to, info); err != nil {
		t.Fatal(err)
	}
	copied, _ := os.Stat(to)
	if copied.Mode() != info.Mode() || !copied.ModTime().Equal(info.ModTime()) || copied.Size() != 7 {
		t.Errorf("copied as %v %v", copied.Mode(), copied.ModTime())
	}
}
