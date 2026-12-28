package bundle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/filstawski/deployer/internal/domain"
)

func write(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		name, content, _ := strings.Cut(name, "=")
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func paths(t *testing.T, root, sub string) []string {
	t.Helper()
	s, err := Select(context.Background(), root, sub)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(s.Files))
	for i, f := range s.Files {
		names[i] = f.Path
	}
	return names
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s:\ngot  %v\nwant %v", what, got, want)
	}
}

func TestSelectPlainFolder(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.html=hi", "css/site.css", ".well-known/x", ".DS_Store", ".env=SECRET", "api/.env.local", ".env.example",
		"node_modules/a/index.js", ".git-notes", "drafts/a.html", ".gitignore=drafts/\n")
	s, err := Select(context.Background(), root, ".")
	if err != nil {
		t.Fatal(err)
	}
	same(t, "files", paths(t, root, "."), ".env.example", ".git-notes", ".gitignore", ".well-known/x", "css/site.css", "index.html")
	if slices.Sort(s.Secrets); !slices.Equal(s.Secrets, []string{".env", "api/.env.local"}) || s.Size != int64(len("hi")+len("drafts/\n")) {
		t.Fatalf("secrets %v, size %d", s.Secrets, s.Size)
	}
	same(t, "subfolder", paths(t, root, "css"), "css/site.css")
}

func TestSelectRepository(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "--quiet")
	write(t, root, ".gitignore=dist/\n*.log\n", "app.js", "gone.js", "kept.log", ".env.production=PUBLIC=1", "web/page.html")
	git(t, root, "add", "--force", ".")
	git(t, root, "commit", "--quiet", "-m", "init")
	os.Remove(filepath.Join(root, "gone.js"))
	write(t, root, "new file.js", "debug.log", ".env.local=SECRET", "dist/index.html", "dist/node_modules/x", "web/new.html", "node_modules/a.js", "ümlaut.txt")
	write(t, root, "lib/other.js", "lib/skip.log", "lib/.gitignore=*.log\n")
	git(t, filepath.Join(root, "lib"), "init", "--quiet") // A repository in the repository.

	same(t, "files", paths(t, root, "."), ".env.production", ".gitignore", "app.js", "kept.log", "lib/.gitignore", "lib/other.js",
		"new file.js", "web/new.html", "web/page.html", "ümlaut.txt")
	same(t, "subfolder", paths(t, root, "web"), "web/new.html", "web/page.html")
	// Named by the caller, so it is wanted although Git ignores it.
	same(t, "build output", paths(t, root, "dist"), "dist/index.html")
	same(t, "build output by itself", paths(t, filepath.Join(root, "dist"), "."), "index.html")
}

func TestSelectLinksAndModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege, and files have no modes")
	}
	root := t.TempDir()
	write(t, root, "a.txt", "run.sh", "sub/b.txt")
	os.Chmod(filepath.Join(root, "run.sh"), 0o755)
	os.Symlink("../a.txt", filepath.Join(root, "sub", "in"))
	os.Symlink("../../elsewhere", filepath.Join(root, "sub", "out"))
	os.Symlink("/etc/hosts", filepath.Join(root, "absolute"))
	for _, repo := range []bool{false, true} {
		if repo {
			git(t, root, "init", "--quiet")
		}
		s, err := Select(context.Background(), root, ".")
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(s.Links)
		if !slices.Equal(s.Links, []string{"absolute", "sub/out"}) || len(s.Files) != 4 {
			t.Fatalf("links out: %v, files %v", s.Links, s.Files)
		}
		for _, f := range s.Files {
			if f.Executable != (f.Path == "run.sh") || (f.Link != "") != (f.Path == "sub/in") {
				t.Errorf("%+v", f)
			}
		}
	}
}

// Outside a repository the rules of .gitignore files must mean the same as
// inside, or a file that was excluded for a reason would be uploaded.
func TestIgnoreRulesMatchGit(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore="+strings.Join([]string{
		"# comment", "", "*.log", "!keep.log", "/top.txt", "build/", "docs/*.md", "**/cache", "logs/**", "a/**/z", "temp?", "[abc].txt",
		"[!x-z]1", `\#hash`, `\!bang`, "trailing.md   ", "/only/here/", "foo/*", "!foo/keep", "[", "*.t[mx]p", "x[]]y", "deep/**/end/", "win.dat\r",
	}, "\n"), "sub/.gitignore=!*.log\n/local\nnested/*.js\n")
	names := []string{
		"a.log", "keep.log", "sub/b.log", "sub/keep.log", "top.txt", "sub/top.txt", "build/x", "sub/build/x", "buildx", "docs/a.md", "docs/deep/a.md",
		"cache", "sub/cache/x", "logs/a", "logs/b/c", "sub/logs/a", "a/z", "a/b/z", "a/b/c/z", "a/b/c/y", "temp1", "temp12", "a.txt", "d.txt", "sub/b.txt",
		"a1", "y1", "#hash", "!bang", "trailing.md", "only/here/x", "sub/only/here/x", "foo/a", "foo/keep", "foo/b/keep", "[", "n.tmp", "n.txp", "n.tap",
		"x]y", "deep/end/x", "deep/a/b/end/x", "deep/a/end", "win.dat", "sub/local", "sub/x/local", "sub/nested/a.js", "sub/nested/b/a.js", "nested/a.js", "plain",
	}
	if runtime.GOOS == "windows" {
		names = slices.DeleteFunc(names, func(n string) bool { return strings.ContainsAny(n, `<>:"|?*`) })
	}
	for _, n := range names {
		p := filepath.Join(root, filepath.FromSlash(n))
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			continue
		}
		write(t, root, n)
	}
	got := paths(t, root, ".")
	git(t, root, "init", "--quiet")
	want := strings.FieldsFunc(git(t, root, "ls-files", "-z", "--others", "--exclude-standard"), func(r rune) bool { return r == 0 })
	same(t, "files", got, want...)
	if len(want) < 15 || len(want) > len(names)-15 {
		t.Fatalf("the comparison is too one-sided: %d of %d files are left", len(want), len(names))
	}
}

func TestCheckSize(t *testing.T) {
	files := []File{{Path: "index.html", Size: 1}, {Path: "videos/a.mp4", Size: 3 << 30}, {Path: "videos/b.mp4", Size: 2 << 30}}
	if err := CheckSize(files, 5<<30+1); err != nil {
		t.Fatalf("exactly the limit: %v", err)
	}
	e, ok := domain.AsError(CheckSize(files, 4<<30))
	if !ok || !strings.Contains(e.Message, "the files are 5 GB, and the server accepts up to 4 GB") || !strings.Contains(e.Hint, "videos/ holds 5 GB") {
		t.Fatalf("too large: %v", e)
	}
}
