package template

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrEmptyCommand reports a command without a program.
var ErrEmptyCommand = errors.New("want a program and its arguments")

// UnknownValueError reports a template that names a value that its use
// doesn't see, such as a value that only another command sees.
type UnknownValueError struct {
	Name Name
	// Known lists the values that the use sees.
	Known []Name
}

func (e *UnknownValueError) Error() string {
	known := make([]string, len(e.Known))
	for i, name := range e.Known {
		known[i] = string(name)
	}

	return fmt.Sprintf("unknown value %s, want one of %s", e.Name, strings.Join(known, ", "))
}

// ParseKnown parses template text that may only name the values in known,
// so that a typo in a name fails when the configuration loads instead of
// when the template renders.
func ParseKnown(source string, known []Name) (Template, error) {
	tmpl, err := Parse(source)
	if err != nil {
		return Template{}, err
	}

	for _, name := range tmpl.Names() {
		if !slices.Contains(known, name) {
			return Template{}, &UnknownValueError{Name: name, Known: known}
		}
	}

	return tmpl, nil
}

// Command is a configured command line: a program and its arguments, each
// a template. It runs without a shell, so every argument reaches the
// program as one argument, whatever its rendered text holds.
type Command struct {
	argv []Template
}

// ParseCommand parses an argv list. It needs a program, and each template
// may only name the values in known.
func ParseCommand(argv []string, known []Name) (Command, error) {
	if len(argv) == 0 {
		return Command{}, ErrEmptyCommand
	}

	parsed := make([]Template, len(argv))
	for i, arg := range argv {
		tmpl, err := ParseKnown(arg, known)
		if err != nil {
			return Command{}, err
		}

		parsed[i] = tmpl
	}

	return Command{argv: parsed}, nil
}

// Render renders each argument with values.
func (c Command) Render(values Values) ([]string, error) {
	rendered := make([]string, len(c.argv))
	for i, arg := range c.argv {
		text, err := arg.Render(values)
		if err != nil {
			return nil, err
		}

		rendered[i] = text
	}

	return rendered, nil
}
