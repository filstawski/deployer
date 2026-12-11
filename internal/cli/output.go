package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/termui"
)

// printer writes command results to stdout, either for people or as JSON.
type printer struct {
	w     io.Writer
	raw   io.Writer // Without the page's margin, for logs and files.
	json  bool
	now   func() time.Time
	st    termui.Style
	width int
}

// result prints v as JSON in JSON mode, and otherwise calls human.
func (p *printer) result(v any, human func()) error {
	if p.json {
		return printJSON(p.w, v)
	}
	human()
	return nil
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// table prints rows under a header with aligned columns. Cells may contain
// styled text.
func (p *printer) table(header []string, rows [][]string) {
	if p.st.Enabled {
		fmt.Fprintln(p.w, termui.Table(p.st, header, rows, p.width))
		return
	}
	tw := tabwriter.NewWriter(p.w, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	tw.Flush()
}

// fields prints label/value pairs, skipping empty values.
func (p *printer) fields(pairs [][2]string) {
	tw := tabwriter.NewWriter(p.w, 0, 0, 2, ' ', 0)
	for _, kv := range pairs {
		if kv[1] != "" {
			fmt.Fprintf(tw, "%s\t%s\n", kv[0], kv[1])
		}
	}
	tw.Flush()
}

func (p *printer) line(format string, args ...any) { fmt.Fprintf(p.w, format+"\n", args...) }

// success prints a line announcing that something worked.
func (p *printer) success(format string, args ...any) {
	mark := p.st.Good("✓")
	if p.st.Enabled {
		mark = p.st.Good("●") + " " // A commit: something is done.
	}
	text := fmt.Sprintf(format, args...)
	if p.st.Enabled && p.width > 3 {
		text = strings.Join(termui.Wrap(text, p.width-3), "\n   ")
	}
	fmt.Fprintln(p.w, mark+" "+text)
}

// details prints one result: as a card on a terminal, and otherwise as its
// lines and label/value fields, without the title.
func (p *printer) details(c termui.Card) {
	if p.st.Enabled {
		fmt.Fprintln(p.w, strings.Join(c.Render(p.st, min(p.width, cardWidth)), "\n"))
		return
	}
	for _, l := range c.Lines {
		p.line("%s", l)
	}
	p.fields(c.Fields)
	for _, n := range c.Notes {
		p.line("\n%s", n)
	}
}

// margin is how far everything for people is set in from the edge of the
// terminal, so that it lines up and stands apart from the shell.
const margin = 2

// page sets what is written to it in by the margin, below an empty line unless
// something is open above it already.
type page struct {
	w       io.Writer
	open    *bool
	midline bool
}

func (p *page) Write(text []byte) (int, error) {
	var out strings.Builder
	if !*p.open {
		out.WriteByte('\n')
		*p.open = true
	}
	for line := range strings.Lines(string(text)) {
		if !p.midline && line != "\n" {
			out.WriteString(strings.Repeat(" ", margin))
		}
		out.WriteString(line)
		p.midline = !strings.HasSuffix(line, "\n")
	}
	_, err := io.WriteString(p.w, out.String())
	return len(text), err
}

// cardWidth keeps cards readable on wide terminals.
const cardWidth = 86

// relative renders t relative to now: "in 3h", "5m ago".
func relative(t, now time.Time) string {
	d := t.Sub(now)
	switch {
	case d > -30*time.Second && d < 30*time.Second:
		return "now"
	case d > 0:
		return "in " + domain.FormatDuration(d)
	default:
		return domain.FormatDuration(-d) + " ago"
	}
}

// when renders an optional time as "2026-10-12 14:05 (in 3h)".
func (p *printer) when(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04") + " (" + relative(*t, p.now()) + ")"
}

// shortWhen renders an optional time compactly for tables.
func (p *printer) shortWhen(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return relative(*t, p.now())
}

func shortCommit(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	return c
}

// refAt renders "design/a @ 7d63b83b6f7e".
func refAt(d domain.Deployment) string { return styledRef(termui.Style{}, d) }

// styledRef renders a deployment's ref and commit, such as "main @ 7d63b83b6f7e".
// A ref that is a commit is shortened instead.
func styledRef(st termui.Style, d domain.Deployment) string {
	switch {
	case domain.IsCommitSHA(d.Ref):
		return shortCommit(d.Ref)
	case d.Commit == "":
		return d.Ref
	}
	return d.Ref + st.Quiet(" @ "+shortCommit(d.Commit))
}

func errorText(e *domain.Error) string {
	if e == nil {
		return ""
	}
	return e.Message + " (" + string(e.Code) + ")"
}
