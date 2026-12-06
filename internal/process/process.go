// Package process runs external commands without a shell.
//
// Every program that freigabezeug starts goes through this package: the
// changelog engine, git, and the tag helper. Arguments reach the program as
// they are, so no shell can reinterpret them.
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
)

// Invocation names a command and where it runs.
type Invocation struct {
	// Dir is the working directory of the command.
	Dir string
	// Argv holds the program and its arguments. A program without a path
	// separator is looked up in PATH. A relative path resolves against Dir.
	Argv []string
	// Env holds extra variables in KEY=VALUE form, on top of the environment
	// of freigabezeug.
	Env []string
}

// Result is what a finished command left behind.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Stdio connects an attached command to a terminal or to other streams.
type Stdio struct {
	Stdin io.Reader
	// Output receives both stdout and stderr of the command. freigabezeug
	// passes its own stderr, so that its stdout keeps exactly one value.
	Output io.Writer
}

// StartError reports a command that never ran, such as a missing program.
type StartError struct {
	Argv []string
	Err  error
}

func (e *StartError) Error() string {
	return fmt.Sprintf("start %s: %v", Quote(e.Argv), e.Err)
}

func (e *StartError) Unwrap() error { return e.Err }

// Exec runs commands on the host.
type Exec struct {
	// Logger receives a debug record for each command. Nil discards them.
	Logger *slog.Logger
}

// Capture runs a command and collects its output. A non-zero exit status is
// part of the result, not an error. The error reports only a command that
// could not start or did not exit normally.
func (x Exec) Capture(ctx context.Context, inv Invocation) (Result, error) {
	var stdout, stderr bytes.Buffer

	cmd := x.command(ctx, inv)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	code, err := x.run(cmd, inv)
	result := Result{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		ExitCode: code,
	}

	return result, err
}

// Attach runs a command connected to stdio, so that hooks, signing prompts,
// and progress reach the user. It returns the exit status of the command.
func (x Exec) Attach(ctx context.Context, inv Invocation, stdio Stdio) (int, error) {
	cmd := x.command(ctx, inv)
	cmd.Stdin = stdio.Stdin
	cmd.Stdout = stdio.Output
	cmd.Stderr = stdio.Output

	return x.run(cmd, inv)
}

func (Exec) command(ctx context.Context, inv Invocation) *exec.Cmd {
	//nolint:gosec // Running configured commands without a shell is the purpose of this package.
	cmd := exec.CommandContext(ctx, inv.Argv[0], inv.Argv[1:]...)
	cmd.Dir = inv.Dir
	if len(inv.Env) > 0 {
		cmd.Env = append(os.Environ(), inv.Env...)
	}

	return cmd
}

func (x Exec) run(cmd *exec.Cmd, inv Invocation) (int, error) {
	err := cmd.Run()
	code := exitCode(err)
	x.logger().Debug("ran command", "argv", inv.Argv, "dir", inv.Dir, "exit", code)

	_, exited := errors.AsType[*exec.ExitError](err)
	switch {
	case err == nil:
		return 0, nil
	case exited && code >= 0:
		return code, nil
	case cmd.Process == nil:
		return code, &StartError{Argv: inv.Argv, Err: err}
	default:
		return code, fmt.Errorf("run %s: %w", Quote(inv.Argv), err)
	}
}

func (x Exec) logger() *slog.Logger {
	if x.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}

	return x.Logger
}

// exitCode returns the exit status that err carries, 0 without an error, and
// -1 when the command did not exit normally, such as after a signal.
func exitCode(err error) int {
	if err == nil {
		return 0
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}

	return -1
}
