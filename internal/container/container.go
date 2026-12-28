// Package container defines how the controller builds and runs deployment
// images. The docker subpackage implements it with the Docker CLI.
package container

import (
	"context"
	"io"
)

// BuildSpec describes one image build: from a Dockerfile, or of a static site.
type BuildSpec struct {
	DeploymentID string
	// Version identifies the content: a commit, or the digest of an upload.
	Version    string
	Dockerfile string // Absolute path inside the checkout.
	Context    string // Absolute path of the build context directory.
	// Static is the absolute path of a folder to serve as a website on
	// config.StaticPort. Dockerfile and Context are then empty.
	Static string
}

// RunSpec describes one application container.
type RunSpec struct {
	DeploymentID string
	Image        string
	Port         int
	Env          map[string]string
}

// Runtime builds and runs deployments. Every method is idempotent and acts
// only on resources owned by this installation and deployment, so retried
// operations adopt what an interrupted attempt created.
type Runtime interface {
	// Build builds an image and returns its immutable ID. Build output is
	// written to log. The files can be deleted afterwards.
	Build(ctx context.Context, spec BuildSpec, log io.Writer) (string, error)
	// Start creates the deployment's network and container if needed and
	// starts the container.
	Start(ctx context.Context, spec RunSpec) error
	// Stop stops the container, keeping it and its image.
	Stop(ctx context.Context, deploymentID string) error
	// Remove deletes the container, network, and every image of the
	// deployment.
	Remove(ctx context.Context, deploymentID string) error
	// RemoveImage deletes one image of the deployment that is no longer
	// used, such as the previous version after an update.
	RemoveImage(ctx context.Context, deploymentID, image string) error
	// Running reports whether the container is running.
	Running(ctx context.Context, deploymentID string) (bool, error)
	// Logs returns the last lines of the container's output.
	Logs(ctx context.Context, deploymentID string, lines int) (string, error)
	// Upstream is the address the gateway uses to reach the container.
	Upstream(deploymentID string, port int) string
	// AttachGateway connects the gateway to the deployment's network, which
	// is needed again after the gateway container is recreated.
	AttachGateway(ctx context.Context, deploymentID string) error
}
