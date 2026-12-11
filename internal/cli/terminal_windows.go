package cli

import "os"

// inForeground reports whether this process may read from its terminal.
// Windows has no background jobs that share one.
func inForeground(*os.File) bool { return true }
