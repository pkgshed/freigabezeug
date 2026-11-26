// Package prompts asks the questions of "frz setup" on the terminal with
// charmbracelet/huh. This is the only package that imports huh. A
// cancelled question, such as one ended with Ctrl+C, returns ErrCancelled,
// so nothing gets written.
//
// The questions draw on stderr, not on stdout as huh does by default, so
// that stdout keeps the single value that "frz setup --json" prints.
package prompts

import (
	"context"
	"errors"
	"os"

	"github.com/charmbracelet/huh"

	"github.com/pkgshed/freigabezeug/internal/terminal"
)

// ErrCancelled reports a question that the user cancelled.
var ErrCancelled = errors.New("setup: cancelled, nothing written")

// Terminal asks questions on the terminal of the process.
type Terminal struct{}

// Interactive reports whether there is a terminal to ask questions on:
// stdin for the answers, and stderr for the questions.
func (Terminal) Interactive() bool {
	return terminal.IsTerminal(os.Stdin) && terminal.IsTerminal(os.Stderr)
}

// answered turns huh's error for an aborted question into ErrCancelled.
func answered(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrCancelled
	}

	return err
}

// run asks one question, as the Run method of a huh field does, but on
// stderr. A cancelled context ends the question, so a signal still stops
// frz while it waits for an answer.
func run(ctx context.Context, field huh.Field) error {
	form := huh.NewForm(huh.NewGroup(field)).WithShowHelp(false).WithInput(os.Stdin).WithOutput(os.Stderr)

	return answered(form.RunWithContext(ctx))
}

// Text asks for one line of text.
func (Terminal) Text(ctx context.Context, message, placeholder string, validate func(string) error) (string, error) {
	var answer string
	input := huh.NewInput().Title(message).Placeholder(placeholder).Validate(validate).Value(&answer)

	return answer, run(ctx, input)
}

func options(labels []string) []huh.Option[int] {
	choices := make([]huh.Option[int], len(labels))
	for index, label := range labels {
		choices[index] = huh.NewOption(label, index)
	}

	return choices
}

// Choice asks for one of the labels and returns its index.
func (Terminal) Choice(ctx context.Context, message string, labels []string) (int, error) {
	var index int
	selection := huh.NewSelect[int]().Title(message).Options(options(labels)...).Value(&index)

	return index, run(ctx, selection)
}
