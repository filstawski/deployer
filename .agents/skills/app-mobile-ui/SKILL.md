---
name: app-mobile-ui
description: >-
  Rules for phone apps that have their own look and still behave like the
  phone: demo first, one main action per screen, calm colour, few layers,
  motion a finger can hold and reverse, and the duties of the platform
  (insets, keyboard, back, text size, permissions, accessibility), plus how
  to check it on a device. Use when designing, building, redesigning or
  reviewing a native or cross-platform mobile app, or when an app looks
  dated, stock, too colourful or jumpy. Any kind of app, any framework.
metadata:
  type: practice
  category: frontend
---

## Rule

An app has its own look and the phone's behaviour. Shapes, colours and motion
come from the brand. Back, gestures, the keyboard, text size and notifications
work the way people know them.

Work in this order: a demo to approve, the list of states, the shared pieces
(theme, springs, surfaces), the screens, then checks on a device.

### 1. Before the app's code

- **Show a demo first:** the main screens as a working page, with sample data,
  real gestures and motion, light and dark. Changing a demo takes minutes,
  changing an app takes hours.
- **Keep the approved version** before trying a variant. It is the reference
  for shapes, springs and timings.
- **List what the demo leaves out:** every existing feature and every state
  (first start, empty, loading, offline, error, signed out, permission
  refused). Design them before building.
- **One idea from the brand,** used everywhere, such as a shape, a material or
  a way to move. Stock components in new colours are not a design.

### 2. Screens

- **Lead with what people came for.** It is visible without scrolling, above
  titles, greetings and decoration.
- **One main action per screen.** It is the only filled button, and it changes
  with the situation ("Add to basket", then "Go to checkout"). Everything
  else is quieter.
- **Actions sit within reach of the thumb,** near the bottom. Content is above.
- **The normal case is neutral.** Colour marks what needs attention, and shape
  or words say the same. Closing is grey; a destructive action turns red only
  where it is confirmed.
- **Few layers.** Never stack dialogs, sheets and menus. One surface is open at
  a time, and it changes into the next one.
- **People's words, not the system's,** and one word per thing everywhere.
- **Room to touch.** Targets of at least 48 dp (44 pt on iOS), with a clear gap
  between neighbours, above all around a close button.

### 3. Motion

The standard is [website-motion](../website/website-motion/SKILL.md): nothing
teleports, what touches fuses, all movement shares a few springs. On a phone,
add:

- **An item opens by becoming its page,** and turns back into itself.
- **One number drives each change,** from 0 to 1, so that a finger or the back
  gesture can hold it anywhere and reverse it.
- **Everything can be interrupted.** A new target takes over at the current
  place and speed.
- **The larger, the calmer.** A surface that covers the screen needs a softer
  spring than a button.
- **The first frame is the slowest.** Put the new content in place, wait until
  it is drawn, then start. A late frame makes a movement longer; it never
  makes it leap.
- **Check the colours on the way.** A changing surface must not blend into the
  background halfway, and its label stays readable.
- **A press moves content by a few pixels,** the same on a wide row as on a
  small button.
- **With the phone's animations off,** everything lands at once and works.

| Starting value (stiffness / damping, mass 1) | For |
| --- | --- |
| 480 / 40 | follows a finger or a choice |
| 300 / 29.5 | a panel changes its shape |
| 250 / 29.5 | a panel covers most of the screen |
| 150 / 23 | an item becomes its page |

### 4. State and data

- **Show what is known at once.** A list hands the page what it already has;
  fresh data follows.
- **The result and the new state arrive together.** Load the new state before
  the busy look ends, or the old one flashes.
- **A surface keeps its content until it has left.**
- **New data updates in place.** It never replays an entrance or moves what
  somebody is reading or about to tap.
- **A failed refresh keeps the old content** and says so.
- **Nothing is lost** when the phone rotates or the system ends the app: the
  open page, the place in a list, the typed text.

### 5. Duties of the platform

- **Insets.** Draw behind the system bars, but keep content clear of them and
  of the camera. On Android, the keyboard's inset includes the navigation
  bar; add only one.
- **Keyboard.** The field and its button stay visible. Decoration gives way
  first.
- **Back** closes the top layer only, and follows the finger where the system
  offers that.
- **Every size:** small phone, landscape, tablet, and the largest text size.
  Labels wrap or shrink; they are never cut off.
- **Permissions** are asked for at the moment they are needed, with the reason.
  The app still works when the answer is no.
- **Notifications** are for what people asked for or have to act on. They open
  the right place, and stay silent about what is already on screen.
- **A link from outside** opens the right screen. It never changes anything
  without a tap.
- **Secrets** live in the system's keystore and stay out of backups.
- **The phone's settings count:** language, dark mode, text size, 12 or 24
  hours.
- **Screen readers:** names for icon buttons, titles for panels, nothing read
  from covered layers, and a button for everything a gesture does.
- **The look includes** the app icon, the launch screen, notifications, and
  widgets if there are any.

### 6. Check on a device

- **Reach every state on demand,** with test data or a stand-in for the
  backend: slow, failing, empty, very full.
- **Film in slow motion,** forwards, backwards and interrupted, and look at
  single frames. On Android, set the animator duration scale to 10.
- **Go through the matrix:** light and dark, every size above, animations off,
  each kind of system navigation, keyboard open, offline, ended by the system
  in the background.
- **Test what people install:** the release build, fresh and as an update over
  the last version.
- **Say what only an emulator has seen.** Cameras, gestures and speed need a
  real phone.

## Why

Stock components make an app look like every other one, and dated as soon as
the platform moves on. Custom ones fail differently: they forget the
keyboard, large text or the back gesture. So the look is free, and the
behaviour isn't.

When everything has a colour, nothing stands out, and people have to learn
what each one means. Neutral by default keeps colour useful.

Most motion and state flaws last a few frames. Screenshots never show them;
people feel them at once.

## Exceptions

- **Tried on Android only so far,** on an emulator (December 2026). On iOS,
  follow its conventions for back, safe areas and haptics. The values are
  starting points.
- **Games, and apps whose content is the colour** (photos, maps, drawing), set
  their own rules for section 2.
- **What the system owns stays the system's:** permission dialogs, the share
  sheet, pickers for files and photos.
- **Panels float,** with their own small radius, unless the brand's shape asks
  for an edge
  ([layout-and-typography](../../guidelines/design-guidelines/layout-and-typography.md#mobile-floating-panels-no-device-corner-chasing)).
- **A small internal app** can use stock components. Sections 4 to 6 still
  apply.

## See also

- [design-taste](../design/design-taste/SKILL.md) — finding the look, and
  reading the user's feedback.
- [design-interface-polish](../design/design-interface-polish/SKILL.md) — the
  static details.
- [color](../../guidelines/design-guidelines/color.md) — the colour roles.
