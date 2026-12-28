package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/container"
)

// staticDockerfile puts a site's files next to the deployerd binary in the
// gateway image, which serves them.
const staticDockerfile = `FROM %s
COPY . /site
EXPOSE %d
ENTRYPOINT ["/deployerd", "static", "/site"]
`

// staticIgnore takes the place of a .dockerignore in the site's folder. That
// file would be meant for another build, and would leave out files silently.
const staticIgnore = "# Every file belongs to the site.\n"

// buildStatic packages a folder of files with Deployer's file server. It uses
// Docker's own builder, because only that one can see the gateway image, and
// needs no network: nothing is downloaded and no code from the folder runs.
func (d *Docker) buildStatic(ctx context.Context, spec container.BuildSpec, log io.Writer) error {
	if d.gatewayImage == "" {
		return errors.New("static sites need the gateway image; call EnsureGateway first")
	}
	dir, err := os.MkdirTemp(d.opts.StateDir, "static-image-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	dockerfile := filepath.Join(dir, "Dockerfile")
	for path, body := range map[string]string{
		dockerfile:                   fmt.Sprintf(staticDockerfile, d.gatewayImage, config.StaticPort),
		dockerfile + ".dockerignore": staticIgnore,
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			return err
		}
	}
	args := []string{"build", "--network", "none", "--progress", "plain", "--tag", imageName(spec.DeploymentID), "--file", dockerfile}
	args = append(args, d.labels(spec.DeploymentID)...)
	_, err = d.run(ctx, log, append(args, spec.Static)...)
	return err
}
