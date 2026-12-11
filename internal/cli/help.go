package cli

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/filstawski/deployer/internal/termui"
	"github.com/filstawski/deployer/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// styleHelp gives --help a layout for people at a terminal. Everywhere else,
// cobra's plain text stays as it is, which scripts and agents read.
func (a *app) styleHelp(root *cobra.Command) {
	plain := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		a.prepareOutput()
		if !a.out.st.Enabled {
			plain(cmd, args)
			return
		}
		writeHelp(a.out.raw, a.out.st, a.env.Width, cmd)
	})
}

// helpWidth keeps lines of help readable on wide terminals.
const helpWidth = 92

func writeHelp(w io.Writer, st termui.Style, width int, cmd *cobra.Command) {
	if width <= 0 || width > helpWidth {
		width = helpWidth
	}
	h := &helpPage{w: w, st: st, width: width - 4}
	root := cmd.Root()
	fmt.Fprintln(w)
	if cmd == root {
		for _, line := range st.Hero(cardEmblem, heroText(st, version.Version), width) {
			fmt.Fprintln(w, line)
		}
		h.commands("Start here", [][2]string{
			{"deployer", "See your previews and work with them"},
			{"deployer deploy", "Deploy the current branch"},
			{"deployer update", "Rebuild its preview after you push"},
		})
		for _, g := range root.Groups() {
			h.commands(strings.TrimSuffix(g.Title, ":"), subcommands(cmd, g.ID))
		}
		h.commands("More", subcommands(cmd, ""))
	} else {
		h.line(st.Bold(strings.TrimSuffix(cmd.UseLine(), " [flags]")) + aliases(st, cmd))
		h.line("")
		text := cmd.Long
		if text == "" {
			text = cmd.Short + "."
		}
		h.text(strings.TrimSpace(text))
		if cmd.Example != "" {
			h.title("Examples")
			for line := range strings.Lines(cmd.Example) {
				h.line("  " + h.example(strings.TrimRight(strings.TrimPrefix(line, "  "), "\n")))
			}
		}
		h.commands("Commands", subcommands(cmd, ""))
		h.flags("Flags", cmd.NonInheritedFlags())
	}
	h.flags("Everywhere", root.PersistentFlags())
	if cmd.HasAvailableSubCommands() {
		h.line("")
		h.line(st.Quiet("More about a command: ") + st.Signal(cmd.CommandPath()+" COMMAND --help"))
	}
	fmt.Fprintln(w)
}

func aliases(st termui.Style, cmd *cobra.Command) string {
	if len(cmd.Aliases) == 0 {
		return ""
	}
	return st.Quiet("   or " + strings.Join(cmd.Aliases, ", "))
}

// subcommands lists a group's commands with what they do.
func subcommands(cmd *cobra.Command, group string) [][2]string {
	var out [][2]string
	for _, c := range cmd.Commands() {
		if c.GroupID == group && c.IsAvailableCommand() && c.Name() != "help" {
			out = append(out, [2]string{c.Name(), c.Short})
		}
	}
	return out
}

type helpPage struct {
	w     io.Writer
	st    termui.Style
	width int
}

func (h *helpPage) line(text string) {
	fmt.Fprintln(h.w, strings.TrimRight("  "+text, " "))
}

func (h *helpPage) text(text string) {
	for _, line := range termui.Wrap(text, h.width) {
		h.line(line)
	}
}

func (h *helpPage) title(text string) {
	h.line("")
	h.line(h.st.Bold(text))
}

// commands prints names and what they do in two columns.
func (h *helpPage) commands(title string, rows [][2]string) {
	if len(rows) == 0 {
		return
	}
	names := 12
	for _, r := range rows {
		names = max(names, termui.Width(r[0]))
	}
	h.title(title)
	for _, r := range rows {
		h.row(h.st.Signal(r[0]), r[1], names)
	}
}

func (h *helpPage) row(name, text string, names int) {
	for i, line := range termui.Wrap(text, max(h.width-names-5, 20)) {
		if i > 0 {
			name = ""
		}
		h.line("  " + termui.Pad(name, names) + "   " + line)
	}
}

func (h *helpPage) flags(title string, flags *pflag.FlagSet) {
	var rows [][2]string
	names := 12
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		value, text := pflag.UnquoteUsage(f)
		name := "    --" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", --" + f.Name
		}
		name = h.st.In(termui.Ink, name)
		if value != "" {
			name += " " + h.st.Quiet(value)
		}
		names = max(names, termui.Width(name))
		rows = append(rows, [2]string{name, text})
	})
	if len(rows) == 0 {
		return
	}
	h.title(title)
	for _, r := range rows {
		h.row(r[0], h.st.Quiet(r[1]), names)
	}
}

// exampleComment is what explains an example, behind it or on its own line.
var exampleComment = regexp.MustCompile(`(^|\s{2,})#.*$`)

// example colors a command and leaves its explanation quiet.
func (h *helpPage) example(line string) string {
	at := exampleComment.FindStringIndex(line)
	if at == nil {
		return h.st.Signal(line)
	}
	return h.st.Signal(line[:at[0]]) + h.st.Quiet(line[at[0]:])
}
