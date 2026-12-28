package docker

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/filstawski/deployer/internal/container"
	"github.com/filstawski/deployer/internal/domain"
)

// sitePrefix marks the image of a static site. Such an "image" is a folder in
// the state directory, named after its version. Containers of the gateway's
// image, which contains Deployer's file server, read it from there. Building a
// real image would store every file two more times.
const sitePrefix = "site:"

// sites is the folder of a deployment's static sites, or of all deployments
// without an ID.
func (d *Docker) sites(deploymentID string) string {
	return filepath.Join(d.opts.StateDir, "sites", deploymentID)
}

// siteDir returns where the files of a site are. ok is false if the image is a
// real one.
func (d *Docker) siteDir(deploymentID, image string) (dir string, ok bool) {
	version, ok := strings.CutPrefix(image, sitePrefix)
	return filepath.Join(d.sites(deploymentID), version), ok
}

// buildSite keeps a folder of files as a site. No code from the folder runs.
func (d *Docker) buildSite(ctx context.Context, spec container.BuildSpec, log io.Writer) (string, error) {
	image := sitePrefix + spec.Version
	dir, _ := d.siteDir(spec.DeploymentID, image)
	if _, err := os.Stat(dir); err == nil {
		return image, nil // From an attempt that was interrupted later.
	}
	partial := dir + ".part"
	if err := os.RemoveAll(partial); err != nil {
		return "", err
	}
	if err := os.MkdirAll(d.sites(spec.DeploymentID), 0o700); err != nil {
		return "", err
	}
	files, size, err := linkFiles(ctx, spec.Static, partial)
	if err != nil {
		os.RemoveAll(partial)
		return "", err
	}
	fmt.Fprintf(log, "Serving %d files, %s\n", files, domain.FormatSize(size))
	return image, os.Rename(partial, dir)
}

// linkFiles makes the files of one folder available in another, without
// copying their content where the disk allows it. .git is left out; it is
// large and never served.
func linkFiles(ctx context.Context, from, to string) (files int, size int64, err error) {
	err = filepath.WalkDir(from, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		relative, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, relative)
		switch {
		case e.Name() == ".git" && relative != ".":
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case e.IsDir():
			// The file server runs as another user. The service's umask would
			// keep it out.
			if err := os.Mkdir(target, 0o755); err != nil {
				return err
			}
			return os.Chmod(target, 0o755)
		case e.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case !e.Type().IsRegular():
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		files, size = files+1, size+info.Size()
		if os.Link(path, target) == nil {
			return nil
		}
		return copyFile(path, target, info)
	})
	return files, size, err
}

func copyFile(from, to string, info fs.FileInfo) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	if err := dst.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}
