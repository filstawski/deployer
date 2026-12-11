---
name: cli-terminal-ui
description: >-
  Rules for command-line tools that are pleasant at a terminal and reliable in
  scripts: questions for missing arguments, spinners and progress, clear
  results and errors, live and full-screen views, with colour, layout and
  motion that hold up in any terminal, and plain output for pipes, CI and
  agents. Use when creating or changing a CLI's output, prompts, errors or
  help, when building a TUI, or when a terminal tool looks dated, jumps or is
  hard to use. Any kind of tool, any language or library.
metadata:
  type: practice
  category: frontend
---

## Rule

A command-line tool has two readers. Programs get plain output that never
changes for looks. A person at a terminal gets an interface designed with the
same care as an app: it asks for what is missing, shows work as it happens,
and ends on something they can use.

Work in this order: write down what programs rely on, pick one visual idea,
build the components and a playground, put them behind the commands, then
film and check. Which terminal library to use is the user's choice
([choosing-dependencies](../../guidelines/stacks/choosing-dependencies.md)).

### 1. Programs come first

- **Plain means plain.** Pipes, files, CI, agents and machine-readable modes
  (`--json`, `--quiet`) get no colours, no cursor movement and no redrawn
  lines. Field names, error codes and exit codes are a public API: add, never
  rename.
- **Results go to stdout; questions, progress and hints go to stderr.** Then
  `tool > file` still shows progress, and the file holds only the result.
- **Decide per stream.** Ask only when stdin and stderr are both terminals.
  Style results only when stdout is one.
- **Never wait for an answer nobody can give.** Without a terminal, a missing
  argument is an error that names it.
- **Every question can be answered in advance** with a flag or argument, and
  one flag (`--yes`) accepts all defaults.
- **Leave the plain-output tests alone during a redesign.** If they pass
  unchanged, scripts keep working.

### 2. What a person gets

- **Ask for what's missing,** with the most likely answer selected. Enter is
  always a good choice.
- **Match the control to the question:** a searchable list to pick from,
  buttons for a decision, a text field only when nothing else fits. Show what
  the current choice leads to.
- **The bare command is useful:** the most common action, an overview, or
  short help with examples.
- **Show the keys that work right now,** and keep the usual ones: arrows move,
  Enter confirms, Esc goes back, Ctrl+C stops.
- **Name the work.** "Copying files" while it happens, "Copied 12 files" once
  it's done, with the time it took. Show a percentage only when the total is
  known.
- **The live view becomes the result.** Nothing is printed twice. Answers and
  results stay in the scrollback; spinners, hints and output of what went
  well don't.
- **End with the next step,** if there is one, as a command to paste.
- **An error** says what happened, then what to do. It keeps the last lines of
  output that explain it.
- **What can't be undone** asks first, with the safe answer selected, and says
  what is lost.
- **Work that continues elsewhere can be left.** Say that it goes on and how to
  come back. Leaving is not a failure.
- **Full screen only for what people use for a while,** such as browsing,
  watching or editing. It opens at once, fills in, and leaves the terminal as
  it found it.

### 3. Look

- **One visual idea,** taken from what the tool does or from its brand. A
  border, colour or movement that says nothing stays out.
- **Colours have roles:** next step, success, warning, error, secondary. Code
  names the role, never the colour.
- **Text stays in the reader's own colour.** At most one thing per line is
  coloured.
- **Brand colours only where they're safe:** the terminal shows 16 million
  colours and says what its background is. Shift each colour until it has
  4.5:1 contrast there. Everywhere else, use the reader's own 16 colours.
- **Never colour alone.** States differ by character or word too, and
  everything still reads with `NO_COLOR`.
- **Nothing is wider than the terminal.** Design at 80 × 24, then check 48
  columns. Decide what gives way first: decoration, then secondary columns.
  What identifies a row, and the keys, never do.
- **Shorten where it hurts least:** names at the end, paths at the start. Wrap
  what people need to read or copy; never cut it.
- **A frame for one result, plain rows for many.** Set output apart from the
  shell with an empty line and a small indent.
- **Plain words.** No exclamation marks, no emoji.

### 4. Motion

Nothing jumps, as in every other interface: what stays glides, what is new
grows or fades in, what is gone folds up.

- **Characters can't move half a step.** Smoothness comes from enough frames,
  edges finer than a character (block and braille characters), and colours
  that blend.
- **No overshoot.** In characters, it looks like a mistake.
- **What people steer follows them.** A new target bends the movement; it never
  restarts it.
- **Answer every key within a frame,** even if the work behind it takes longer.
- **Only work in progress loops.** A view at rest draws nothing at all.
- **Motion can be turned off,** and every view works without it.

| Starting value | For |
| --- | --- |
| 30 frames a second | while something moves |
| 90 ms a step | a spinner |
| 120 ms | answers to a key |
| 420 ms, fast start and soft landing | what arrives, grows or fills |

### 5. Traps

- **Asking for the background colour reads the keyboard.** In a background
  job, that stops the process. Ask only in the foreground.
- **Ctrl+C is a key while a live view runs,** not a signal. Handle it, and keep
  the exit code.
- **Every way out restores the terminal:** cursor, typed characters, screen.
  Some libraries also erase the last line on exit; end with an empty one.
- **A string's length is not its width.** Styles, links and wide characters
  need a width function.
- **Some terminals report a size of 0 × 0,** for example in containers. Assume
  80 × 24.
- **A live view taller than the terminal loses its top.** Print the result
  instead of drawing it.
- **Text from outside can carry control codes.** Strip them from files, names
  and network answers before drawing.
- **Late answers.** Ignore one that is older than what is on screen.
- **Windows is its own platform.** Build and test there if people use it
  there.

### 6. Build and check

- **Components know nothing about the tool.** Commands reach them through one
  thin layer that chooses between live and plain.
- **A playground.** One command opens the tool on made-up data where every
  case can be reached: quick, slow, failing, empty, first run.
- **Film it.** Record the terminal and look at single frames. Stills hide
  jumps, and wide recordings hide cut-off text.
- **Go through the matrix:** dark and light; 80 and 48 columns; 16 colours;
  `NO_COLOR`; motion off; a pipe; resizing while it runs; Ctrl+C in the
  middle, then typing in the shell.
- **Test with a clock moved by hand:** no frame jumps, nothing is wider than
  the terminal, and every size draws, down to a few cells.
- **Document who sees what** (terminal, pipe, CI, `NO_COLOR`), and tell agents
  which commands open an interactive view, so they don't run those.

## Why

The two readers want opposite things. Scripts break when a line changes;
people give up when they have to read the manual first. Keeping them apart
from the start means the interface can improve without breaking anyone.

Terminals differ more than browsers do: in colours, size, fonts, and what they
support. What looks right in the author's window says little about the
others, so the fallbacks are part of the design.

## Exceptions

- **Small internal scripts** need section 1 and good error messages, not the
  rest.
- **Filters and other tools made for pipes** stay silent when all is well, and
  read stdin instead of asking.
- **An existing tool with its own conventions** keeps them; improve within
  them.
- **The values are starting points** from one tool (December 2026).
- **Screen readers weren't tested.** Plain output is the safe path for them, so
  it must be easy to ask for.

## See also

- [website-motion](../website/website-motion/SKILL.md) — the same motion
  standard on the web.
- [design-taste](../design/design-taste/SKILL.md) — finding the visual idea,
  and reading the user's feedback.
- [extract-reusable-primitives](../extract-reusable-primitives/SKILL.md) —
  why components stay free of the product.
