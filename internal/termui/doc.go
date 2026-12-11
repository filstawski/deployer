// Package termui draws Deployer's terminal interface: a theme, motion, a few
// small shapes, and the components made of them. It knows nothing about
// deployments, so it can be read, tested, and reused on its own.
// docs/terminal-ui.md is its design guide.
//
// Three layers build on each other:
//
//   - A [Style] paints text for one output stream. It is plain when the output
//     is a pipe, a file, or JSON, so components can be used without asking who
//     reads them.
//   - Shapes and components, such as [Bar], [Rail], [Card], and [Emblem], are
//     functions from values to text. A value that moves is passed in, so every
//     frame can be printed, tested, and compared.
//   - Programs, such as [Form] and [Run], own the keyboard and the clock. They
//     only run when a person is at the terminal.
package termui
