package cli

import (
	"github.com/filstawski/deployer/internal/termui"
	"github.com/spf13/cobra"
)

// greetingEmblem is the height of the emblem in the welcome.
const greetingEmblem = 9

// tagline says what Deployer does, as in brand/README.md.
const tagline = "A branch, a URL, an end date."

// repository is where Deployer and its documentation live.
const repository = "https://github.com/filstawski/deployer"

// welcome greets a person who isn't connected to a server yet, and connects
// them.
func (a *app) welcome(cmd *cobra.Command) error {
	st := a.errs
	a.progress("")
	err := a.terminal().Greet(cmd.Context(), greetingEmblem,
		st.Bold("Welcome to Deployer"),
		tagline,
		"",
		st.Quiet("Connect to your server, and every Git branch"),
		st.Quiet("is one command away from its own address."),
		"",
		st.Quiet("No server yet? ")+st.URL(repository),
	)
	if err != nil {
		return err
	}
	a.progress("")
	a.session = true // The space above is there already.
	login, _, err := cmd.Root().Find([]string{"login"})
	if err != nil {
		return err
	}
	login.SetContext(cmd.Context())
	return login.RunE(login, nil)
}

// heroText is the text next to the emblem at the top of the help.
func heroText(st termui.Style, version string) []string {
	return []string{st.Bold("Deployer") + st.Quiet("  "+version), tagline}
}
