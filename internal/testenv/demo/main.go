// Command demo is a playground for the CLI: a server with scripted builds, a
// sample repository, and a shell in which deployer is already connected. It
// needs no Docker, and everything is gone when the shell exits.
//
//	go run ./internal/testenv/demo            # or make demo
//	go run ./internal/testenv/demo deployer list
//
// A branch's name decides what happens to it: broken... fails to build,
// unhealthy... never answers its health check, and slow... takes a while.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/container"
	"github.com/filstawski/deployer/internal/controller"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/fakes"
	"github.com/filstawski/deployer/internal/store"
	"github.com/filstawski/deployer/internal/testenv"
)

func main() {
	speed := flag.Float64("speed", 1, "how fast builds run")
	empty := flag.Bool("empty", false, "start without previews, and without being connected")
	flag.Parse()
	if err := run(*speed, *empty, flag.Args()); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(speed float64, empty bool, command []string) error {
	dir, err := os.MkdirTemp("", "deployer-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	pace := &pace{}
	server, stop, err := testenv.Start(filepath.Join(dir, "state"), func(d *controller.Deps) {
		d.Config.Domain = "previews.example.com"
		d.Config.Deployments.MaxTTL = config.Duration(30 * 24 * time.Hour)
		d.Runtime = &builder{Runtime: d.Runtime.(*fakes.Runtime), store: d.Store, pace: pace}
		d.Router = &router{Router: d.Router.(*fakes.Router), pace: pace}
		d.ProbeInterval = 100 * time.Millisecond
	})
	if err != nil {
		return err
	}
	defer stop()
	server.Source.SetRecipe(strings.Replace(fakes.Recipe, "timeout: 1s", "timeout: 5s", 1))
	if !empty {
		if err := seed(server); err != nil {
			return err
		}
		for _, ref := range []string{"design/a", "feature/wishlist", "checkout/v2", "docs/typo", "broken/api"} {
			server.Source.Push(ref) // Something to update to.
		}
	}
	pace.speed = speed

	repo := filepath.Join(dir, "shop")
	if err := repository(repo); err != nil {
		return err
	}
	bin := filepath.Join(dir, "bin")
	if out, err := exec.Command("go", "build", "-o", bin+string(filepath.Separator), "./cmd/deployer").CombinedOutput(); err != nil {
		return fmt.Errorf("building the CLI: %w\n%s", err, out)
	}
	env := append(os.Environ(),
		"PATH="+bin+string(filepath.ListSeparator)+os.Getenv("PATH"),
		"DEPLOYER_CONFIG_DIR="+filepath.Join(dir, "config"),
		"DEPLOYER_DEMO_URL="+server.Server.URL, "DEPLOYER_DEMO_TOKEN="+server.AdminToken)
	if !empty {
		login := exec.Command(filepath.Join(bin, "deployer"), "login", server.Server.URL, "--name", "demo", "--token-stdin")
		login.Stdin, login.Env = strings.NewReader(server.AdminToken+"\n"), env
		if out, err := login.CombinedOutput(); err != nil {
			return fmt.Errorf("logging in: %w\n%s", err, out)
		}
	}
	if len(command) == 0 {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "sh"
		}
		command = []string{shell}
		fmt.Printf("This shell is connected to a demo server. Try: deployer, deployer deploy\n")
		if empty {
			fmt.Printf("Log in with: deployer login %s\nToken: %s\n", server.Server.URL, server.AdminToken)
		}
		fmt.Printf("Leave it with: exit\n\n")
	}
	cmd := exec.Command(command[0], command[1:]...)
	if path := filepath.Join(bin, command[0]); command[0] == "deployer" {
		cmd.Path, cmd.Err = path, nil
	}
	cmd.Dir, cmd.Env = repo, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// repository creates a clone as deployer expects it: pushed branches and an
// origin on GitHub.
func repository(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]string{"deployer.yaml": fakes.Recipe, "Dockerfile": "FROM node:24-alpine\nEXPOSE 3000\n"}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	git := func(args ...string) error {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Demo", "-c", "user.email=demo@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w\n%s", args[0], err, out)
		}
		return nil
	}
	steps := [][]string{{"init", "--quiet", "-b", "main"}, {"add", "."}, {"commit", "--quiet", "-m", "Start the shop"},
		{"remote", "add", "origin", "https://github.com/acme/shop.git"}}
	for _, b := range []string{"main", "checkout/v2", "design/a", "feature/gift-cards", "broken/api", "slow/images", "unhealthy/search", "fix/cart-total", "feature/wishlist"} {
		steps = append(steps, []string{"update-ref", "refs/remotes/origin/" + b, "HEAD"})
	}
	steps = append(steps, []string{"switch", "--quiet", "-c", "feature/gift-cards"},
		[]string{"branch", "--quiet", "--set-upstream-to=origin/feature/gift-cards"})
	for _, s := range steps {
		if err := git(s...); err != nil {
			return err
		}
	}
	return nil
}

// seed creates previews in every state. Its clock starts in the past, so some
// of them have used up part of their lifetime.
func seed(e *testenv.Env) error {
	ctx := context.Background()
	defer e.Store.SetClock(func() time.Time { return time.Now().UTC() })
	ago := func(d time.Duration) {
		e.Store.SetClock(func() time.Time { return time.Now().UTC().Add(-d) })
	}
	p, err := e.Store.CreateProject(ctx, "demo", domain.CreateProjectRequest{Name: "shop", Repository: "https://github.com/acme/shop.git"}, "")
	if err != nil {
		return err
	}
	wait := func(op domain.Operation, err error) error {
		for err == nil && !op.Status.Done() {
			time.Sleep(5 * time.Millisecond)
			op, err = e.Store.GetOperation(ctx, op.ID)
		}
		return err
	}
	for _, d := range []struct {
		ref, name string
		ago, ttl  time.Duration
		then      string
	}{
		{"docs/typo", "shop-docs-typo", 30 * time.Hour, 72 * time.Hour, "stop"},
		{"feature/wishlist", "shop-wishlist", 23 * time.Hour, 24 * time.Hour, ""},
		{"broken/api", "shop-broken-api", 3 * time.Hour, 24 * time.Hour, ""},
		{"checkout/v2", "shop-checkout-v2", 26 * time.Hour, 72 * time.Hour, ""},
		{"design/a", "shop-design-a", 5 * time.Hour, 24 * time.Hour, ""},
	} {
		ago(d.ago)
		resp, err := e.Controller.Deploy(ctx, "demo", p, domain.CreateDeploymentRequest{Ref: d.ref, Name: d.name, TTLSeconds: int64(d.ttl.Seconds())}, "seed-"+d.name)
		if err := wait(resp.Operation, err); err != nil {
			return err
		}
		if d.then == "stop" {
			ago(d.ago / 2)
			if err := wait(e.Controller.Stop(ctx, "demo", resp.Deployment.ID, "stop-"+d.name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// pace slows the fakes down to something a person can follow. Speed 0 does
// everything at once.
type pace struct{ speed float64 }

func (p *pace) wait(ctx context.Context, d time.Duration) error {
	if p.speed <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(float64(d) / p.speed)):
		return nil
	}
}

// builder is a runtime whose builds write what BuildKit writes.
type builder struct {
	*fakes.Runtime
	store *store.Store
	pace  *pace
}

func (b *builder) Build(ctx context.Context, spec container.BuildSpec, log io.Writer) (string, error) {
	d, err := b.store.GetDeployment(ctx, spec.DeploymentID)
	if err != nil {
		return "", err
	}
	scale := time.Millisecond
	if strings.HasPrefix(d.Ref, "slow") {
		scale *= 4
	}
	for _, line := range strings.Split(strings.TrimSpace(buildLog), "\n") {
		pause, text, _ := strings.Cut(line, " ")
		if strings.HasPrefix(d.Ref, "broken") && strings.Contains(text, "npm run build") {
			fmt.Fprintln(log, strings.TrimSpace(brokenLog))
			return "", domain.Errorf(domain.CodeBuildFailed, "the image build failed")
		}
		var ms int
		fmt.Sscan(pause, &ms)
		if err := b.pace.wait(ctx, time.Duration(ms)*scale); err != nil {
			return "", err
		}
		fmt.Fprintln(log, text)
	}
	return b.Runtime.Build(ctx, spec, io.Discard)
}

func (b *builder) Start(ctx context.Context, spec container.RunSpec) error {
	if err := b.pace.wait(ctx, 400*time.Millisecond); err != nil {
		return err
	}
	return b.Runtime.Start(ctx, spec)
}

func (b *builder) Stop(ctx context.Context, id string) error {
	if err := b.pace.wait(ctx, 900*time.Millisecond); err != nil {
		return err
	}
	return b.Runtime.Stop(ctx, id)
}

func (b *builder) Remove(ctx context.Context, id string) error {
	if err := b.pace.wait(ctx, 900*time.Millisecond); err != nil {
		return err
	}
	return b.Runtime.Remove(ctx, id)
}

func (b *builder) Logs(context.Context, string, int) (string, error) {
	return "shop@1.4.0 start\nnext start\n\n  ▲ Next.js 16.1.0\n  - Local: http://0.0.0.0:3000\n\n ✓ Ready in 212ms\n GET / 200 in 34ms\n GET /products 200 in 18ms\n GET /cart 200 in 11ms\n", nil
}

// router is a gateway behind which apps need a moment to answer.
type router struct {
	*fakes.Router
	pace *pace

	mu    sync.Mutex
	since map[string]time.Time
}

func (r *router) Probe(ctx context.Context, host string) error {
	if strings.HasPrefix(host, "shop-unhealthy") {
		return errors.New("connection refused")
	}
	if err := r.Router.Probe(ctx, host); err != nil || r.pace.speed <= 0 {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.since == nil {
		r.since = map[string]time.Time{}
	}
	if r.since[host].IsZero() {
		r.since[host] = time.Now()
	}
	if time.Since(r.since[host]) < time.Duration(float64(1600*time.Millisecond)/r.pace.speed) {
		return errors.New("connection refused")
	}
	delete(r.since, host)
	return nil
}

// buildLog is what BuildKit prints for a small web app: milliseconds to wait,
// then a line.
const buildLog = `
300 #1 [internal] load build definition from Dockerfile
60 #1 transferring dockerfile: 612B done
40 #1 DONE 0.0s
200 #2 [internal] load metadata for docker.io/library/node:24-alpine
500 #2 DONE 0.7s
50 #3 [internal] load .dockerignore
30 #3 DONE 0.0s
60 #4 [build 1/6] FROM docker.io/library/node:24-alpine@sha256:931d7d57f8c1fd0e2179dbff7cc7da4c9dd100998bc2b32afc85142d8efbc213
40 #4 CACHED
80 #5 [internal] load build context
240 #5 transferring context: 1.84MB 0.2s done
30 #5 DONE 0.2s
50 #6 [build 2/6] WORKDIR /app
90 #6 DONE 0.0s
40 #7 [build 3/6] COPY package.json package-lock.json ./
120 #7 DONE 0.1s
60 #8 [build 4/6] RUN npm ci
900 #8 1.204 npm warn deprecated glob@8.1.0: Glob versions prior to v9 are no longer supported
700 #8 2.611
10 #8 2.611 added 312 packages, and audited 313 packages in 2s
10 #8 2.612
10 #8 2.612 84 packages are looking for funding
10 #8 2.612   run npm fund for details
10 #8 2.613 found 0 vulnerabilities
180 #8 DONE 2.8s
60 #9 [build 5/6] COPY . .
160 #9 DONE 0.1s
50 #10 [build 6/6] RUN npm run build
420 #10 0.512 > shop@1.4.0 build
20 #10 0.512 > next build
600 #10 1.143    ▲ Next.js 16.1.0
40 #10 1.201    Creating an optimized production build ...
1100 #10 3.320  ✓ Compiled successfully in 2.1s
300 #10 3.611    Linting and checking validity of types ...
500 #10 4.120    Collecting page data ...
200 #10 4.302    Generating static pages (0/14) ...
160 #10 4.466    Generating static pages (7/14)
160 #10 4.611  ✓ Generating static pages (14/14)
40 #10 4.650 Route (app)                 Size  First Load JS
10 #10 4.650 ┌ ○ /                     5.2 kB         112 kB
10 #10 4.650 ├ ○ /cart                 2.1 kB         108 kB
10 #10 4.650 └ ○ /products             3.8 kB         110 kB
220 #10 DONE 4.9s
60 #11 [stage-1 2/3] WORKDIR /app
90 #11 DONE 0.0s
60 #12 [stage-1 3/3] COPY --from=build /app/.next/standalone ./
300 #12 DONE 0.2s
80 #13 exporting to image
260 #13 exporting layers 0.3s done
60 #13 writing image sha256:5f0c1d0e9a44 done
40 #13 DONE 0.4s`

const brokenLog = `
#10 [build 6/6] RUN npm run build
#10 0.498 > shop@1.4.0 build
#10 0.498 > next build
#10 1.020    ▲ Next.js 16.1.0
#10 2.870 Failed to compile.
#10 2.870
#10 2.871 ./app/api/orders/route.ts:18:24
#10 2.871 Type error: Property 'total' does not exist on type 'Order'.
#10 2.871
#10 2.872   16 |   const order = await db.order.find(id)
#10 2.872   17 |
#10 2.872 > 18 |   return Response.json(order.total)
#10 2.872      |                        ^
#10 2.935 ERROR: process "/bin/sh -c npm run build" did not complete successfully: exit code: 1
#10 ERROR: process "/bin/sh -c npm run build" did not complete successfully: exit code: 1`
