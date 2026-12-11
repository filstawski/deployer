package termui

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

// Terminal is where programs run: a person's keyboard and screen.
type Terminal struct {
	In      io.Reader
	Out     io.Writer
	Environ []string
	Style   Style
	// Still turns motion off. Everything then appears in its final place, and
	// only the elapsed time changes.
	Still bool
}

// ErrCancelled reports that the person left a program with Esc or Ctrl+C.
var ErrCancelled = errors.New("cancelled")

// Run runs a program until it quits. Ctrl+C reaches the program as a key.
func (t Terminal) Run(ctx context.Context, m tea.Model) error {
	_, err := t.program(ctx, m).Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (t Terminal) program(ctx context.Context, m tea.Model) *tea.Program {
	options := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(t.In), tea.WithOutput(t.Out),
		tea.WithEnvironment(t.Environ), tea.WithoutSignalHandler()}
	if !t.sized() {
		// Nothing is drawn on a screen of unknown size.
		options = append(options, tea.WithWindowSize(Size(tea.WindowSizeMsg{})))
	}
	return tea.NewProgram(m, options...)
}

// sized reports whether the terminal knows its size.
func (t Terminal) sized() bool {
	f, ok := t.Out.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	w, h, err := term.GetSize(int(f.Fd()))
	return err == nil && w > 0 && h > 0
}

// Clock schedules a program's frames: fast while something moves, slowly
// while something turns, and not at all while everything rests.
type Clock struct {
	generation int
	due        time.Time
}

// FrameMsg asks a program to draw the next frame.
type FrameMsg struct {
	At         time.Time
	clock      *Clock
	generation int
}

// Next schedules a frame after d, unless one comes sooner. 0 schedules none.
func (c *Clock) Next(d time.Duration) tea.Cmd {
	if d <= 0 {
		return nil
	}
	due := time.Now().Add(d)
	if !c.due.IsZero() && !c.due.After(due) {
		return nil
	}
	c.generation++
	c.due = due
	generation := c.generation
	return tea.Tick(d, func(at time.Time) tea.Msg { return FrameMsg{At: at, clock: c, generation: generation} })
}

// Arrived reports whether a frame is the scheduled one. Frames that a sooner
// one replaced, and those of another clock in the same program, are ignored.
func (c *Clock) Arrived(f FrameMsg) bool {
	if f.clock != c || f.generation != c.generation {
		return false
	}
	c.due = time.Time{}
	return true
}

// Size is the size of the terminal, or an ordinary one if the terminal doesn't
// know, as in some containers.
func Size(m tea.WindowSizeMsg) (width, height int) {
	if m.Width <= 0 || m.Height <= 0 {
		return 80, 24
	}
	return m.Width, m.Height
}

// screen is the view of a program that stays in the scrollback. It ends with
// an empty line, because the last line is erased when a program ends.
func screen(lines []string) tea.View {
	return tea.NewView(strings.Join(append(lines, ""), "\n"))
}
