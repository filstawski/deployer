package bundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/execx"
)

// Selection is the part of a folder that is uploaded.
type Selection struct {
	Files []File // Ordered by path.
	Size  int64
	// Secrets are .env files that were left out, because nothing says that
	// they are meant to leave the computer.
	Secrets []string
	// Links are symbolic links that were left out because they lead out of the
	// folder.
	Links []string
}

// Select lists the files to upload from sub, a path below root, or "." for all
// of root. Their paths are relative to root.
//
// In a Git repository these are the files that Git tracks or would add. In
// other folders, and those that Git ignores as a whole, such as build output,
// it is everything that .gitignore files don't exclude. Files that only make
// sense on this computer are left out unless Git tracks them.
func Select(ctx context.Context, root, sub string) (Selection, error) {
	s := selector{root: root, seen: map[string]bool{}}
	dir := filepath.Join(root, filepath.FromSlash(sub))
	var err error
	if trackedByGit(ctx, dir) {
		err = s.git(ctx, dir, path.Clean(sub))
	} else {
		err = s.walk(path.Clean(sub))
	}
	if err != nil {
		return Selection{}, err
	}
	slices.SortFunc(s.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	for _, f := range s.Files {
		s.Size += f.Size
	}
	return s.Selection, nil
}

// CheckSize fails if files are larger than limit, the most a server accepts.
func CheckSize(files []File, limit int64) error {
	var size int64
	for _, f := range files {
		size += f.Size
	}
	if size <= limit {
		return nil
	}
	return tooMuch(fmt.Sprintf("the files are %s, and the server accepts up to %s", domain.FormatSize(size), domain.FormatSize(limit)),
		files, func(f File) int64 { return f.Size }, func(n int64) string { return "holds " + domain.FormatSize(n) },
		"leave out what isn't needed, or ask an administrator to raise max_upload_mb in server.yaml")
}

type selector struct {
	Selection
	root string
	seen map[string]bool
}

// trackedByGit reports whether Git decides about the content of dir. It
// doesn't if dir is in no repository, or ignored by the one it is in.
func trackedByGit(ctx context.Context, dir string) bool {
	if out, err := execx.Run(ctx, execx.Cmd{Name: "git", Args: []string{"-C", dir, "rev-parse", "--is-inside-work-tree"}}); err != nil || strings.TrimSpace(out) != "true" {
		return false
	}
	_, err := execx.Run(ctx, execx.Cmd{Name: "git", Args: []string{"-C", dir, "check-ignore", "-q", "."}})
	return err != nil
}

// git adds the files Git tracks in dir, as they are now, and those it would
// add. base is the path of dir below the root.
func (s *selector) git(ctx context.Context, dir, base string) error {
	list := func(args ...string) ([]string, error) {
		var out bytes.Buffer
		if _, err := execx.Run(ctx, execx.Cmd{Name: "git", Args: append([]string{"-C", dir, "ls-files", "-z"}, args...), Stdout: &out}); err != nil {
			return nil, err
		}
		return strings.FieldsFunc(out.String(), func(r rune) bool { return r == 0 }), nil
	}
	tracked, err := list("--stage") // Lines of "mode hash stage\tpath".
	if err != nil {
		return err
	}
	for _, line := range tracked {
		about, name, _ := strings.Cut(line, "\t")
		executable := strings.HasPrefix(about, "100755")
		if err := s.found(path.Join(base, name), &executable); err != nil {
			return err
		}
	}
	untracked, err := list("--others", "--exclude-standard")
	if err != nil {
		return err
	}
	for _, name := range untracked {
		if name = path.Join(base, name); s.leaveOut(name) {
			continue
		}
		if err := s.found(name, nil); err != nil {
			return err
		}
	}
	return nil
}

// found adds a path that Git listed. A folder is a repository of its own.
func (s *selector) found(name string, executable *bool) error {
	info, err := os.Lstat(s.disk(name))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil // Deleted, but not committed yet.
	case err != nil:
		return err
	case info.IsDir():
		return s.walk(name)
	}
	return s.add(name, info, executable)
}

// walk adds everything below base that no .gitignore file in there excludes.
func (s *selector) walk(base string) error {
	var rules ignoreRules
	return filepath.WalkDir(s.disk(base), func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(s.root, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if name != base && (rules.ignored(name, e.IsDir()) || s.leaveOut(name)) {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if e.IsDir() {
			content, err := os.ReadFile(filepath.Join(file, ".gitignore"))
			if err == nil {
				rules = append(rules, parseIgnore(name, string(content))...)
			}
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		return s.add(name, info, nil)
	})
}

func (s *selector) disk(name string) string { return filepath.Join(s.root, filepath.FromSlash(name)) }

// add selects a file. executable is what Git knows about it, if anything.
func (s *selector) add(name string, info fs.FileInfo, executable *bool) error {
	if s.seen[name] {
		return nil
	}
	s.seen[name] = true
	if !fs.ValidPath(name) {
		return domain.Errorf(domain.CodeClient, "%q can't be uploaded because of its name", name).WithHint("rename the file, or exclude it in a .gitignore file")
	}
	f := File{Path: name, From: s.disk(name), Size: info.Size(), Executable: info.Mode()&0o111 != 0, Version: info.ModTime().UnixNano()}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(f.From)
		if err != nil {
			return err
		}
		if target = filepath.ToSlash(target); !LinkStaysInside(name, target) {
			s.Links = append(s.Links, name)
			return nil
		}
		f = File{Path: name, Link: target}
	case !info.Mode().IsRegular():
		return nil // A socket or a device.
	case runtime.GOOS == "windows":
		// Windows doesn't record this. Without Git to ask, do as Docker does:
		// scripts must run, and for other files it makes no difference.
		f.Executable = executable == nil || *executable
	}
	return s.take(f)
}

func (s *selector) take(f File) error {
	if s.Files = append(s.Files, f); len(s.Files) > domain.MaxUploadFiles {
		return tooMuch(fmt.Sprintf("there are more than %d files", domain.MaxUploadFiles),
			s.Files, func(File) int64 { return 1 }, func(n int64) string { return fmt.Sprintf("has %d files or more", n) },
			"leave out what isn't needed, for example with a .gitignore file")
	}
	return nil
}

// leaveOut reports whether a file that Git doesn't track stays here.
func (s *selector) leaveOut(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		switch part {
		case ".git", ".hg", ".svn", ".DS_Store", "node_modules":
			return true
		}
	}
	file := path.Base(name)
	if file != ".env" && !strings.HasPrefix(file, ".env.") {
		return false
	}
	switch path.Ext(file) {
	case ".example", ".sample", ".template":
		return false
	}
	s.Secrets = append(s.Secrets, name)
	return true
}

// tooMuch says that files are over a limit, which part of them is to blame, and
// what helps.
func tooMuch(message string, files []File, weigh func(File) int64, say func(int64) string, help string) error {
	parts := map[string]int64{}
	largest := ""
	for _, f := range files {
		part, _, isFolder := strings.Cut(f.Path, "/")
		if isFolder {
			part += "/"
		}
		if parts[part] += weigh(f); parts[part] > parts[largest] {
			largest = part
		}
	}
	return domain.Errorf(domain.CodeClient, "%s", message).
		WithHint("%s %s; %s", largest, say(parts[largest]), help)
}
