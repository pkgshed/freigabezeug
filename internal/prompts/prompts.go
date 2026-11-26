// Package prompts asks questions on the terminal with huh.
//
// The questions read from stdin and draw on stderr, so that stdout keeps
// the single value that frz prints with --json.
package prompts

import (
	"context"
	"errors"
	"os"

	"github.com/charmbracelet/huh"
)

// CancelledError reports a question that the user cancelled, for example
// with Ctrl+C or Esc.
type CancelledError struct{}

func (*CancelledError) Error() string {
	return "cancelled"
}

// Terminal asks questions on the terminal of the process.
type Terminal struct{}

// Interactive reports whether there is a terminal to ask on: stdin to read
// the answers from, and stderr to draw the questions on.
func (Terminal) Interactive() bool {
	return isTerminal(os.Stdin) && isTerminal(os.Stderr)
}

// Choice asks for one of the labels and returns its index.
func (Terminal) Choice(ctx context.Context, message string, labels []string) (int, error) {
	options := make([]huh.Option[int], len(labels))
	for index, label := range labels {
		options[index] = huh.NewOption(label, index)
	}

	var index int
	selection := huh.NewSelect[int]().Title(message).Options(options...).Value(&index)

	return index, run(ctx, selection)
}

// Text asks for one line of text, which validate accepts.
func (Terminal) Text(ctx context.Context, message, placeholder string, validate func(string) error) (string, error) {
	var answer string
	input := huh.NewInput().Title(message).Placeholder(placeholder).Validate(validate).Value(&answer)

	return answer, run(ctx, input)
}

// run asks one question on stderr.
func run(ctx context.Context, field huh.Field) error {
	form := huh.NewForm(huh.NewGroup(field)).WithInput(os.Stdin).WithOutput(os.Stderr)

	err := form.RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) {
		return &CancelledError{}
	}

	return err
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}
