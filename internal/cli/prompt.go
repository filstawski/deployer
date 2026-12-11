package cli

import (
	"context"
	"errors"

	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// Prompter asks the person at the terminal.
type Prompter interface {
	// Ask shows the fields as one form and stores the answers in their values.
	Ask(ctx context.Context, t termui.Terminal, fields ...termui.Field) error
}

// formPrompter asks with a termui form.
type formPrompter struct{}

func (formPrompter) Ask(ctx context.Context, t termui.Terminal, fields ...termui.Field) error {
	return t.Ask(ctx, fields...)
}

// errCancelled ends a command that the person left. The form already says so.
var errCancelled = domain.Errorf(domain.CodeClient, "cancelled")

// canPrompt reports whether questions can be asked: a person is at the
// terminal and the output is not meant for a program.
func (a *app) canPrompt() bool {
	return a.env.Prompter != nil && a.env.Interactive && !a.json
}

func (a *app) ask(ctx context.Context, fields ...termui.Field) error {
	for i, f := range fields {
		if check := f.Validate; check != nil {
			fields[i].Validate = func(v string) error { // Codes are for programs.
				if err := check(v); err != nil {
					return errors.New(asError(err).Message)
				}
				return nil
			}
		}
	}
	a.beginSession()
	err := a.env.Prompter.Ask(ctx, a.terminal(), fields...)
	if errors.Is(err, termui.ErrCancelled) {
		a.shown = errCancelled
		return errCancelled
	}
	return err
}

// needsName fails early, before connecting, when a deployment name is
// missing and cannot be asked for.
func (a *app) needsName(args []string, command string) error {
	if len(args) == 0 && !a.canPrompt() {
		return usage("deployer %s needs a deployment name", command).WithHint("see your deployments with: deployer list")
	}
	return nil
}

// deploymentArg returns the deployment named in args. Without one, it lets
// the user pick among the deployments that keep accepts.
func (a *app) deploymentArg(ctx context.Context, c *client.Client, args []string, verb string, keep func(domain.Deployment) bool) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	list, err := c.Deployments(ctx, client.ListOptions{})
	if err != nil {
		return "", err
	}
	var options []termui.Option
	for _, d := range list {
		if keep == nil || keep(d) {
			options = append(options, a.deploymentOption(d))
		}
	}
	if len(options) == 0 {
		return "", domain.Errorf(domain.CodeNotFound, "there is no deployment to %s", verb).WithHint("see your deployments with: deployer list")
	}
	choice := options[0].Value
	err = a.ask(ctx, termui.Field{Title: "Which deployment do you want to " + verb + "?", Label: "Preview", Options: options, Value: &choice})
	return choice, err
}

func (a *app) deploymentOption(d domain.Deployment) termui.Option {
	return termui.Option{Label: d.Name, Value: d.Name, Detail: d.Ref + ", " + stateText(d, a.env.Now()), State: dotFor(d, a.env.Now())}
}
