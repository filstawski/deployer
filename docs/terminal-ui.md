# Terminal interface

How the `deployer` command looks and moves, and how to build more of it. Read
this before adding output, a question, or a live view. The components are in
[`internal/termui`](../internal/termui), which knows nothing about deployments;
[`internal/cli`](../internal/cli) puts them to use. To see all of it without a
server, run `make demo`.

- [The idea](#the-idea)
- [Rules](#rules)
- [Colors](#colors)
- [Dots](#dots)
- [Motion](#motion)
- [Layout](#layout)
- [Components](#components)
- [Patterns](#patterns)
- [Who sees what](#who-sees-what)
- [Traps](#traps)
- [Checking a change](#checking-a-change)

## The idea

Deployer's emblem is a Git branch with a preview at its end. A session in the
terminal draws the same picture. What you decide are commits on main. The build
leaves main as a branch. The dot at its end is the preview, and the branch runs
straight into the border of the result:

```text
  ●  Project    shop   github.com/acme/shop.git
  ●  Branch     design/a
  ●  Address    https://shop-design-a.previews.example.com
  ├──╮
  │  ●  Built design/a @ 7d63b83b6f7e                                  41s
  │  ●  Healthy at /health                                            3.2s
  │  │
  │  ├─ ● shop-design-a is live ──────────────────────────────╮
  │  │                                                        │
  │  │  https://shop-design-a.previews.example.com            │
  │  │                                                        │
  │  │  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │
  │  │  1d left                         until tomorrow 14:05  │
  │  │                                                        │
  │  ╰────────────────────────────────────────────────────────╯
  ●  After you push, run deployer update
```

The dashboard is the same picture from further away: the server is the line, and
every preview is a branch that leaves it.

Decoration that doesn't follow from this idea stays out. A border, a color, or a
movement has to say something.

## Rules

1. **Programs come first.** Everything here is for a person at a terminal.
   Pipes, files, CI, agents, `--json`, and `--quiet` get the plain output they
   always had. Never change that output for looks.
2. **Nothing jumps.** What stays glides to its new place, what is new grows or
   fades in, and what is gone folds up. If something has to change in one step,
   make it small.
3. **What belongs together touches.** A line ends in the thing it leads to: the
   branch in the card's corner, the selected row in its details.
4. **Only the dot carries the state.** Text stays in the reader's own color.
   Color marks one thing per line at most: a state, or the next useful step.
5. **Never color alone.** Every state has a shape of its own, so it reads
   without color and for people who can't tell the colors apart.
6. **Keep what matters.** When a session ends, its decisions and result stay in
   the scrollback. Hints, spinners, and logs of what went well disappear.
7. **Answer within a frame.** A key press shows something at once, even if the
   server needs a moment to agree.
8. **The next step is a command to paste.** Results and errors end with it.

## Colors

`Theme` gives every color a role. Code names the role, never a color.

| Role | Use |
| --- | --- |
| `Ink` | Text, in the terminal's own color |
| `Signal` | What to do or look at next: commands, the selection, work in progress |
| `Live` | A running preview |
| `Time` | Little time left, and warnings |
| `Trouble` | Failed |
| `Quiet` | Labels, secondary text, finished steps |
| `Line` | Borders and the lines between dots |

There are two themes:

- **The brand's colors**, for terminals that show 16 million colors and say what
  their background is. `Brand(background)` moves each color away from that
  background until it has a contrast of at least 4.5:1, so it works on light,
  dark, and solarized terminals alike. Only this theme can mix colors, which
  fades, the emblem, and smooth bars need.
- **The reader's 16 colors**, everywhere else. Motion that needs mixing then
  switches once, and the emblem is left out.

`DEPLOYER_THEME=dark`, `light`, or `ansi` picks one by hand. `NO_COLOR` removes
all color, and everything stays readable.

## Dots

| Dot | Shape | Meaning |
| --- | --- | --- |
| `Waiting` | `○` in Line | Not begun |
| `Busy` | `⣾` turning, in Signal | Work in progress |
| `Done` | `●` in Quiet | A finished step, like a commit |
| `Running` | `●` in Live | Serving visitors |
| `Ending` | `◔` in Time | Serving, with less than an hour left |
| `Stopped` | `○` in Quiet | Stopped |
| `Expired` | `◌` in Quiet | Expired |
| `Failed` | `✕` in Trouble | Failed |
| `Asking` | `◆` in Signal | A question waiting for an answer |

`Style.Dot` draws a dot at rest. `Style.Arriving` turns a busy dot into its
result: it shrinks to a point and grows again while its color changes.

## Motion

Characters can't move by half a step, so smooth motion comes from three things:
enough frames, edges finer than a character, and colors that blend.

| Name | Value | For |
| --- | --- | --- |
| `Frame` | 1/30 s | While something moves |
| `SpinFrame` | 90 ms | While something only turns |
| `Quick` | 120 ms | Answers to a key |
| `Settle` | 420 ms | What arrives, grows, or fills |

- `Progress(start, now, d)` is timed motion: it starts fast and lands softly.
- `Glide` is a value that follows its target, for what people steer: a
  selection, a slider, a bar. A new target bends its path instead of restarting
  it. It never overshoots, because in characters that looks like a mistake.
- `Clock` schedules the frames. A view asks for `Frame` while something moves,
  for `SpinFrame` while it waits, and for nothing while it rests. An open
  dashboard at rest draws nothing at all.
- Only work in progress loops. Everything else moves once and ends.
- `DEPLOYER_MOTION=off` puts everything in its final place at once. Every view
  has to work that way too.

## Layout

- Everything is set in by two columns, below one empty line, so that it stands
  apart from the shell. `page` does this for results.
- Main's dots are in column 3 and its text in column 6; on the branch, 6 and 9.
- Cards are as wide as their content, 86 columns at most.
- Nothing is wider than the terminal. Names shorten at the end, branches at the
  start, because that is where they are alike. Addresses wrap, so that they can
  still be copied.
- Plan for 80 by 24, then try 48 columns. Narrower terminals lose the emblem
  first, then bars, then branches; never the state, the name, or the keys. Text
  that people need is wrapped, never cut.

## Components

| Component | Use it for |
| --- | --- |
| `Terminal.Ask(ctx, fields...)` | Questions, one after another. The field decides the control: `Options` gives a list that can be searched, `Scale` a slider, `Buttons` a decision, and nothing a text input. Answers stay as commits. |
| `Terminal.Work(ctx, options)` | Work that takes more than a moment. `Step` names what is happening and what it is called once it is done, `Detail` adds progress, `Log` adds output, and `Finish` turns it into the result. |
| `Card` | One result: a title with its dot, an address, a meter, facts, and a hint |
| `Rail` | The lines and dots of a session, if you need more than `Ask` and `Work` draw |
| `Table` | Many things of one kind, when they need a header |
| `Emblem` | The D with a live preview as its dot. At least 6 lines high. |
| `Pane` | A part of a full screen whose border stays while its content changes |
| `Meter`, `Style.Bar`, `Style.Sweep` | A share of something, or work of unknown length |
| `Tail` | The last lines of a log. It plays bursts of output line by line. |
| `Style.KeyLines` | Which keys work right now |
| `Terminal.Greet`, `Style.Hero` | The emblem next to a few words, animated or still |

A question with a live explanation:

```go
lifetime := "86400"
err := terminal.Ask(ctx, termui.Field{
	Title:   "Lifetime",
	Scale:   true,
	Options: []termui.Option{{Label: "1 hour", Tick: "1h", Value: "3600"}, {Label: "1 day", Tick: "1d", Value: "86400"}},
	Note:    func(v string) string { return "Until about " + end(v) },
	Value:   &lifetime,
})
```

Work that ends in a card:

```go
w := terminal.Work(ctx, termui.WorkOptions{Branch: true, Keys: []termui.Key{termui.LogKey}})
w.Step("build", "Building design/a", "Built design/a")
w.Detail("step 4 of 9", 0.4)
w.Log(output)
w.Step("start", "Starting", "Healthy at /health")
w.Finish(termui.Outcome{Card: &card, Emblem: &emblem, Next: "After you push, run " + s.Signal("deployer update")})
```

In the CLI, don't use these directly. `a.ask`, `a.startWork`, `a.succeed`, and
`a.failWork` choose between the live view and plain lines, and keep exit codes
and `--json` right.

## Patterns

**A command that takes time.** Say what it is about with `a.fact`, start the
work, and end it with `a.succeed` or `a.failWork`. The live view becomes the
result, so nothing is printed twice. If stdout goes somewhere else, the result is
printed there as plain text.

**A command with a missing argument.** Ask for it, with the most likely answer
already selected. Enter must always be a good choice. Flags answer their
question in advance.

**Something that can't be undone.** `Buttons` with `Danger`. The safe answer is
selected, and the text says what is lost.

**A failure.** The step that failed gets the cross and keeps its last lines of
output. The card says what happened, then what to do. Giving up waiting is not a
failure: say that the work goes on, and how to come back.

**Long work.** People must be able to look at the log (`l`), open the page (`o`),
and walk away (`d`) without ending it.

**A full screen.** Only for something people look at for longer, like the
dashboard. It opens at once and fills in when the server answers. It leaves the
screen as it was. If the server goes away, it says so and keeps showing what it
knew.

**Words.** Plain and short: "Built design/a", not "Build completed
successfully!". Present tense while it happens, past tense once it is done. No
exclamation marks and no emoji; see [brand/README.md](../brand/README.md#words).

## Who sees what

| Where | Questions | Live views | Colors | Emblem |
| --- | --- | --- | --- | --- |
| Terminal with all colors | Yes | Yes | Brand | Yes |
| Terminal with 16 or 256 colors | Yes | Yes | The reader's 16 | No |
| `NO_COLOR=1` | Yes | Yes | None | No |
| `DEPLOYER_MOTION=off` | Yes | Without motion | As above | As above |
| `TERM=dumb` | No | No | None | No |
| stdout in a pipe or file | Yes | Yes, on stderr | On stderr only | No |
| stdin or stderr not a terminal, `--json` | No | No | None | No |
| `--quiet` | Yes | No | Results only | In results |

Without live views, each step is printed once as a line on stderr.

## Traps

Things that cost time before. Most are handled in `termui`; keep them that way.

- **Asking for the background color reads the keyboard.** In a background job,
  that stops the process. `inForeground` checks first.
- **The last line vanishes on exit.** Bubble Tea erases the line the cursor is
  on. Views that stay on screen end with an empty line (`screen`).
- **A view taller than the terminal loses its top.** `Work` then prints the
  result instead of drawing it.
- **Some terminals don't know their size**, such as in containers. They report 0
  by 0, and nothing would be drawn. `Size` assumes 80 by 24.
- **`len` is not a width.** Use `Width`, `Fit`, and `Pad`; they know styles, wide
  characters, and links.
- **Two clocks in one program** answer each other's frames unless each checks
  that a frame is its own (`Clock.Arrived`).
- **Ctrl+C is a key** while a program runs, not a signal. `startWork` turns it
  into a cancelled context, so the exit code stays the same.
- **Dropped commands freeze a view.** Every path of `Update` has to return the
  next frame it asked for.
- **Servers answer out of order.** Between two states, an operation can look
  like an earlier step. Steps only move forward.

## Checking a change

```sh
make demo      # a server with scripted builds, and a shell that is connected to it
```

In the demo, the branch decides what happens: `broken/api` fails to build,
`unhealthy/search` never answers, and `slow/images` takes a while.
`go run ./internal/testenv/demo -empty` starts without previews and without
being connected, for the welcome.

Look at a change in a dark and a light terminal, at 80 and 48 columns, and with
`DEPLOYER_THEME=ansi`, `NO_COLOR=1`, and `DEPLOYER_MOTION=off`. Resize the window
while it runs. Press Ctrl+C in the middle, then type something: the shell must be
in order, with its cursor.

To judge motion, look at single frames. [`scripts/film`](../scripts/film) runs a
command, presses keys, and draws every frame as a picture:

```sh
cd scripts/film && npm ci
node film.mjs deploy.json out --every 50 --sheet 4   # out/sheet.png
```

The tests do the same without pictures: they advance the clock by hand and check
that no frame jumps, nothing is wider than the terminal, and boxes stay closed.
`TestDashboardSizes` draws the dashboard at every size down to 8 by 3.
