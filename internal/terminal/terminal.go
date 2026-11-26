// Package terminal knows the terminal that frz talks to: whether a stream
// is one, and how to paint text for it. It paints with the attributes and
// the eight basic colours of ECMA-48, which the theme of the terminal
// defines, as kong-help does for the help. This is the only package that
// imports golang.org/x/term.
package terminal

import (
	"os"
	"strings"

	"golang.org/x/term"
)

// IsTerminal reports whether the file is a terminal. It asks the terminal
// driver, so a character device that is no terminal, such as /dev/null,
// doesn't count.
func IsTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}

// Attribute is a parameter of the Select Graphic Rendition sequence of
// ECMA-48, such as bold or a foreground colour.
type Attribute string

// The attributes that frz paints with.
const (
	Bold      Attribute = "1"
	Faint     Attribute = "2"
	Underline Attribute = "4"
	Red       Attribute = "31"
	Green     Attribute = "32"
	Yellow    Attribute = "33"
	Blue      Attribute = "34"
	Cyan      Attribute = "36"
)

// Painter paints text for a terminal. Its zero value paints nothing and
// returns text as it is, for pipes, files, and NO_COLOR.
type Painter struct {
	active bool
}

// ActivePainter returns a painter that paints.
func ActivePainter() Painter {
	return Painter{active: true}
}

// PainterFor returns the painter for text written to the file. It paints
// under the rule that the help follows: the file is a terminal, NO_COLOR
// is unset or empty (https://no-color.org), and TERM is not "dumb".
func PainterFor(file *os.File, getenv func(string) string) Painter {
	if !IsTerminal(file) || !paintingAllowed(getenv) {
		return Painter{}
	}

	return ActivePainter()
}

// paintingAllowed reports whether the environment lets frz paint text.
func paintingAllowed(getenv func(string) string) bool {
	return getenv("NO_COLOR") == "" && getenv("TERM") != "dumb"
}

// Active reports whether the painter paints, for libraries that take a
// switch instead of a painter, such as a logger.
func (p Painter) Active() bool {
	return p.active
}

// Paint gives the text the attributes and resets them after it. Empty
// text stays empty, so that no stray sequences reach the terminal.
func (p Painter) Paint(text string, attributes ...Attribute) string {
	if !p.active || text == "" || len(attributes) == 0 {
		return text
	}

	parameters := make([]string, len(attributes))
	for index, attribute := range attributes {
		parameters[index] = string(attribute)
	}

	return "\x1b[" + strings.Join(parameters, ";") + "m" + text + "\x1b[0m"
}
