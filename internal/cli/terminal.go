package cli

import (
	"image/color"
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/filstawski/deployer/internal/termui"
)

// detectTheme chooses the colors for this process's terminal. Where it shows
// all colors and says what its background is, they are the brand's. Everywhere
// else they are the 16 colors the reader chose for their terminal.
// DEPLOYER_THEME decides instead when it is dark, light, or ansi.
func detectTheme(getenv func(string) string, environ []string) termui.Theme {
	if colorprofile.Detect(os.Stdout, environ) != colorprofile.TrueColor {
		return termui.Theme{}
	}
	switch getenv("DEPLOYER_THEME") {
	case "ansi":
		return termui.Theme{}
	case "dark":
		return termui.Brand(color.Black)
	case "light":
		return termui.Brand(color.White)
	}
	// Asking means reading the terminal, which stops a process that runs in
	// the background.
	if !inForeground(os.Stdin) {
		return termui.Theme{}
	}
	background, err := lipgloss.BackgroundColor(os.Stdin, os.Stdout)
	if err != nil || background == nil {
		return termui.Theme{}
	}
	return termui.Brand(background)
}
