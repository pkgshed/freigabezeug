package hooks

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/process"
)

// Attacher runs a command attached to the terminal of the user, so that
// prompts and progress of the command reach them. [process.Exec] runs it
// on the host.
type Attacher interface {
	Attach(ctx context.Context, inv process.Invocation, stdio process.Stdio) (int, error)
}

// Runner runs the hooks of a project in its root.
type Runner struct {
	Set Set
	// Root is the project root, where the commands run. It is also the
	// value of root.
	Root     string
	Attacher Attacher
	Stdio    process.Stdio
	// Announce, when set, learns of each command right before it runs, so
	// that the user can tell which command the output that follows
	// belongs to.
	Announce func(hook Hook, argv []string)
}

// CommandError reports a command of a hook that failed. Its output went to
// the user as it ran.
type CommandError struct {
	Hook Hook
	Argv []string
	// ExitCode is the exit status of the command, or -1 when it didn't
	// start or didn't exit, see Err.
	ExitCode int
	// Err says why the command didn't start or didn't exit, and is nil when
	// it exited with ExitCode.
	Err error
	// Pending lists the rendered commands of the hook after the failed
	// one, which didn't run.
	Pending [][]string
}

func (e *CommandError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("hook %s: %v", e.Hook, e.Err)
	}

	return fmt.Sprintf("hook %s: exit status %d: %s", e.Hook, e.ExitCode, process.Quote(e.Argv))
}

func (e *CommandError) Unwrap() error { return e.Err }

// Verify renders every command of every hook with values and runs none of
// them, so that a template that names a value that isn't set, such as
// previousTag before the first release, fails before anything changes.
func (r Runner) Verify(values Values) error {
	for _, hook := range all {
		if _, err := r.render(hook, values); err != nil {
			return err
		}
	}

	return nil
}

// Run runs the commands of hook in order, and stops at the first that
// fails. It renders every command before it runs the first, so that a
// command that doesn't render keeps the others from running.
func (r Runner) Run(ctx context.Context, hook Hook, values Values) error {
	commands, err := r.render(hook, values)
	if err != nil {
		return err
	}

	for index, argv := range commands {
		if r.Announce != nil {
			r.Announce(hook, argv)
		}

		inv := process.Invocation{Dir: r.Root, Argv: argv}
		code, err := r.Attacher.Attach(ctx, inv, r.Stdio)
		if err != nil || code != 0 {
			return &CommandError{
				Hook:     hook,
				Argv:     argv,
				ExitCode: code,
				Err:      err,
				Pending:  commands[index+1:],
			}
		}
	}

	return nil
}

func (r Runner) render(hook Hook, values Values) ([][]string, error) {
	rendered := values.template(r.Root)
	commands := r.Set.commands(hook)

	argvs := make([][]string, len(commands))
	for index, cmd := range commands {
		argv, err := cmd.Render(rendered)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", setting(hook, index), err)
		}

		argvs[index] = argv
	}

	return argvs, nil
}
