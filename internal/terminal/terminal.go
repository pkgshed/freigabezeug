// Package terminal knows whether a stream of frz is a terminal. This is the
// only package that imports golang.org/x/term.
package terminal

import (
	"os"

	"golang.org/x/term"
)

// IsTerminal reports whether the file is a terminal. It asks the terminal
// driver, so a character device that is no terminal, such as /dev/null,
// doesn't count.
func IsTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}
