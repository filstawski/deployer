# Deployer's brand

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="logo/logo-on-dark.svg">
    <img src="logo/logo.svg" alt="Deployer" width="320">
  </picture>
</p>

The emblem is a D with a Git branch cut into it. Main stands inside the letter,
your branch leaves it, and the dot at its end is the preview. The line that goes
with it says what Deployer does: **A branch, a URL, an end date.**

The README, the pages in [`internal/webui`](../internal/webui), the
[Android app](../docs/android.md), and the [CLI](../docs/terminal-ui.md) use this
brand.

## Pick a file

| You need | Use |
| --- | --- |
| The logo in a document or on a website | [`logo/logo.svg`](logo/logo.svg) |
| The emblem alone, 40 pixels or larger | [`emblem/emblem.svg`](emblem/emblem.svg) |
| The emblem alone, smaller than that | [`emblem/emblem-small.svg`](emblem/emblem-small.svg) |
| The name alone, next to a large emblem | [`logo/wordmark.svg`](logo/wordmark.svg) |
| An app icon with its own rounded corners | [`icons/app-icon.svg`](icons/app-icon.svg) |
| An app icon or profile picture that gets cropped, such as a GitHub App's | [`icons/app-icon-square.png`](icons/app-icon-square.png) |
| A one-color icon, such as Android's themed icon | [`icons/app-icon-monochrome.svg`](icons/app-icon-monochrome.svg) |
| A favicon | [`icons/favicon.svg`](icons/favicon.svg) |
| A preview's state | [`states/`](states) |
| The README's header | [`images/banner.svg`](images/banner.svg) |
| The picture shown when someone shares the repository | [`images/social-card.png`](images/social-card.png) |
| The colors in CSS | [`colors.css`](colors.css) |

A plain name is for light backgrounds. `-on-dark` is for dark ones, and
`-on-cyan` is for the brand's cyan. The cuts in the emblem are real holes, so the
background shows through. All lettering is outlined; no font needs to be
installed.

Edit the SVG files. The PNG files are exports of the SVG with the same name; the
numbered favicons come from `favicon.svg`, except `favicon-180.png`, which has
the full drawing.

## The emblem

- Leave the width of the dot free on every side.
- Below 40 pixels, use the small drawing. It has thicker lines and no nodes on
  main.
- With the name beside it, keep the logo at least 96 pixels wide.
- Draw it in one color. On dark and cyan backgrounds, the dot may differ, as in
  the files here.
- Don't rotate, outline, or stretch it, or add shadows or gradients.
- App icons are cyan. Favicons are petrol, so that the dot's color stands out in a
  browser tab.

## The dot shows the state

In the product, the dot is a real preview. It starts full and drains clockwise as
the lifetime runs out. Each state has its own shape as well as a color, so nobody
has to tell them apart by color alone.

| | State | Dot | Color |
| --- | --- | --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/building-on-dark.svg"><img src="states/building.svg" alt="" width="40"></picture> | Queued, building, starting | A turning arc | Time |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/running-on-dark.svg"><img src="states/running.svg" alt="" width="40"></picture> | Running | Full, then draining | Live |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/ending-on-dark.svg"><img src="states/ending.svg" alt="" width="40"></picture> | Running, nearly over | Almost empty | Time |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/stopped-on-dark.svg"><img src="states/stopped.svg" alt="" width="40"></picture> | Stopped | A ring | Quiet |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/expired-on-dark.svg"><img src="states/expired.svg" alt="" width="40"></picture> | Expired | A broken ring | Time |
| <picture><source media="(prefers-color-scheme: dark)" srcset="states/failed-on-dark.svg"><img src="states/failed.svg" alt="" width="40"></picture> | Failed | A cross | Trouble |

A favicon is too small for these shapes, so only its dot's color changes:
`favicon-building.svg`, `favicon-failed.svg`, and `favicon-expired.svg`. The
expired dot is dimmed instead of amber, because amber would look like building.

Visitor pages show two more: when the app isn't responding, a small dot sends out
three rings (Trouble), and when there is no such preview, the dot has rolled off the D
(Quiet).

When a state changes on screen, turn one dot into the next instead of swapping
pictures. Movement explains what happened: time drains out, an arc stalls, a dot
falls. What touches melts together: commits bud off their source and run into
the dot. Nothing jumps: what stays glides to its new place, what is new fades in,
and what is gone fades out. Only work in progress loops. For people who ask for
reduced motion, things fade but don't move.

Every page ends with "Made with Deployer", the small emblem, and a link to the
repository. So does the page that shows uploaded videos and files. It has no large
emblem, because the files are what visitors came for.

## Colors

| Name | Value | Use |
| --- | --- | --- |
| Petrol | `#062A31` | The ink: the emblem, text, and dark areas |
| Signal | `#5CCFE6` | The color people remember: app icon, covers, and links on dark |
| Deep signal | `#0E7490` | Links and buttons on light |
| Mist | `#EEF5F6` | The page background on light |

Green, amber, and red belong to the preview. Use them only for its state:

| Name | On light | On dark | Use |
| --- | --- | --- | --- |
| Live | `#15803D` | `#5BD48A` | Running |
| Time | `#B45309` | `#F5B544` | Building, starting, nearly over, expired |
| Trouble | `#B91C1C` | `#FF8F8F` | Failed or not responding |
| Quiet | `#4E666C` | `#9DB4BA` | Stopped, and secondary text |

Somebody who looks after many previews at once would see color everywhere. The
Android app therefore keeps it for what needs them, and in calmer tones. Signal
marks the next useful step on a screen: the dot of its filled button.

| State in the app | On light | On dark |
| --- | --- | --- |
| Running, building, starting | `#2E5B65` | `#B4CDD3` |
| Running, nearly over | `#935706` | `#E5B36A` |
| Failed | `#AD3A31` | `#EB938B` |
| Stopped, expired | `#70848A` | `#71878D` |

[`colors.css`](colors.css) has the brand's colors for both themes, with matching
surfaces and lines. Its text and state colors keep a contrast of at least 4.5:1 on
its page and card backgrounds.

Terminals are the exception, because readers choose their own background. The CLI
asks for it and shifts these colors until they are readable there. Where it gets
no answer, it uses the reader's own 16 colors: cyan for Signal, green, yellow, and
red for the states. Building is Signal there, not Time, so that amber always means
that little time is left.

## Type

- **[Overpass](https://fonts.google.com/specimen/Overpass)**, weight 800, for
  headlines and pictures, and 600 for the line below them. It is an open typeface
  drawn from the lettering on American highway signs.
- **The system font** for everything but headlines in the app and on visitor
  pages. Those pages load nothing from outside; the few Overpass letters they
  need are built in.
- **Monospace** for commands, branches, and preview names.

## Words

- Write Deployer with a capital D. The wordmark and the command are lowercase.
- The line is "A branch, a URL, an end date." To explain more, say "Self-hosted
  preview environments for Git branches."
- Say what happened, then what to do next: "This preview has expired. Ask its
  owner for a new link."
- State good news plainly: "Healthy and serving visitors". No exclamation marks,
  no emoji.
- Use the words in the
  [lifecycle vocabulary](../docs/design.md#lifecycle-vocabulary) with the meaning
  they have there.

## In a terminal

A session in the CLI draws the emblem's idea: what you decide are commits on main,
the build is a branch, and the dot at its end is the preview.
[docs/terminal-ui.md](../docs/terminal-ui.md) has the rules and components.

The CLI draws the emblem itself, from the outline in
[`emblem-small.svg`](emblem/emblem-small.svg), with two pixels per character and
the preview's state as its dot. It needs 6 lines, and a terminal with all colors.

Where that isn't possible, such as in plain text, the emblem is three lines. The
dot at the top right is the preview and takes the color of its state:

```text
●  ●
├──╯
●
```
