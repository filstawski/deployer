// Package testenv runs a complete Deployer server in-process for tests and for
// make demo: the real store, controller, dispatcher, and API, with fake
// container runtime, gateway router, and Git source.
package testenv

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/filstawski/deployer/internal/api"
	"github.com/filstawski/deployer/internal/config"
	"github.com/filstawski/deployer/internal/controller"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/fakes"
	"github.com/filstawski/deployer/internal/github"
	"github.com/filstawski/deployer/internal/operations"
	"github.com/filstawski/deployer/internal/store"
)

// Env is a running test server.
type Env struct {
	Config     config.Server
	Store      *store.Store
	Controller *controller.Controller
	Runtime    *fakes.Runtime
	Router     *fakes.Router
	Source     *fakes.Source
	// Server serves the API; its URL is the API base URL.
	Server *httptest.Server
	// AdminToken is the secret of an admin token.
	AdminToken string
}

// New starts a server that is stopped when the test ends.
func New(t testing.TB) *Env {
	t.Helper()
	e, stop, err := Start(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return e
}

// Start runs a server that keeps its state in dir, until stop is called.
// custom, if set, replaces parts of the controller's surroundings.
func Start(dir string, custom func(*controller.Deps)) (e *Env, stop func(), err error) {
	cfg := config.Defaults()
	cfg.Domain = "previews.test"
	cfg.StateDir = dir
	s, err := store.Open(cfg.DatabasePath())
	if err != nil {
		return nil, nil, err
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e = &Env{Store: s, Runtime: fakes.NewRuntime(), Router: fakes.NewRouter(), Source: fakes.NewSource()}
	deps := controller.Deps{Store: s, Config: cfg, Runtime: e.Runtime, Router: e.Router, Source: e.Source, Log: log, ProbeInterval: 10 * time.Millisecond}
	if custom != nil {
		custom(&deps)
	}
	e.Config = deps.Config
	e.Controller = controller.New(deps)
	dispatcher := operations.New(s, log, operations.Options{PollInterval: 10 * time.Millisecond})
	e.Controller.Register(dispatcher)
	gh, err := github.Open(filepath.Join(dir, "github-app.json"))
	if err != nil {
		s.Close()
		return nil, nil, err
	}
	e.Server = httptest.NewServer(api.New(api.Deps{Store: s, Controller: e.Controller, GitHub: gh, Config: e.Config, Log: log, Version: "v0.0.0-test"}).Handler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { dispatcher.Run(ctx); close(done) }()
	stop = func() {
		e.Server.Close()
		cancel()
		<-done
		s.Close()
	}
	if e.AdminToken, err = e.token("admin", []domain.Scope{domain.ScopeAdmin}, domain.AllProjects); err != nil {
		stop()
		return nil, nil, err
	}
	return e, stop, nil
}

// Token creates a token and returns its secret.
func (e *Env) Token(t testing.TB, name string, scopes []domain.Scope, projects ...string) string {
	t.Helper()
	secret, err := e.token(name, scopes, projects...)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func (e *Env) token(name string, scopes []domain.Scope, projects ...string) (string, error) {
	_, secret, err := e.Store.CreateToken(context.Background(), store.NewToken{Name: name, Scopes: scopes, Projects: projects, CreatedBy: "test"})
	return secret, err
}
