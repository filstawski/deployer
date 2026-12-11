//go:build !windows

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// inForeground reports whether this process may read from its terminal.
func inForeground(tty *os.File) bool {
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}
