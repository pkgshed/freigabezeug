// Package git runs the few git operations that freigabezeug needs.
//
// Every operation goes through the git command line, not a Go library, so
// that the configuration of the user applies, such as signing and hooks.
// freigabezeug reads the status, resolves revisions, looks up tags, and
// commits. It never pushes or fetches, and nothing here touches a network.
package git

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/process"
)

// Commit is the full object name of a commit.
type Commit string

// Runner runs git.
type Runner interface {
	Capture(ctx context.Context, inv process.Invocation) (process.Result, error)
	Attach(ctx context.Context, inv process.Invocation, stdio process.Stdio) (int, error)
}

// Repo is a git working tree.
type Repo struct {
	dir    string
	runner Runner
	stdio  process.Stdio
}

// CommandError reports a git command that failed.
type CommandError struct {
	Args     []string
	ExitCode int
	// Stderr is empty for a command whose output went to the user.
	Stderr string
}

func (e *CommandError) Error() string {
	msg := fmt.Sprintf("%s: exit status %d", process.Quote(append([]string{"git"}, e.Args...)), e.ExitCode)
	if stderr := strings.TrimSpace(e.Stderr); stderr != "" {
		msg += ": " + stderr
	}

	return msg
}

// NotARepositoryError reports a directory outside any git working tree.
type NotARepositoryError struct {
	Dir string
}

func (e *NotARepositoryError) Error() string {
	return fmt.Sprintf("open git repository: %s is not inside a git working tree", e.Dir)
}

// UnknownRevisionError reports a revision that names no commit.
type UnknownRevisionError struct {
	Rev string
}

func (e *UnknownRevisionError) Error() string {
	return fmt.Sprintf("resolve revision %q: no such commit", e.Rev)
}

// Open opens the working tree that holds dir. Attached commands, such as
// commit, connect to stdio.
func Open(ctx context.Context, dir string, runner Runner, stdio process.Stdio) (*Repo, error) {
	repo := &Repo{dir: dir, runner: runner, stdio: stdio}

	result, err := repo.git(ctx, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return nil, err
	}

	if result.ExitCode != 0 || strings.TrimSpace(string(result.Stdout)) != "true" {
		return nil, &NotARepositoryError{Dir: dir}
	}

	return repo, nil
}

// invocation is the one place that builds a git command line. Every git
// operation runs through it.
func (r *Repo) invocation(args []string) process.Invocation {
	return process.Invocation{
		Dir:  r.dir,
		Argv: append([]string{"git"}, args...),
	}
}

// git runs git and returns the result of any command that ran, whatever
// its exit status.
func (r *Repo) git(ctx context.Context, args ...string) (process.Result, error) {
	result, err := r.runner.Capture(ctx, r.invocation(args))
	if err != nil {
		return process.Result{}, fmt.Errorf("run git: %w", err)
	}

	return result, nil
}

// output runs git and returns its stdout. A non-zero exit status is a
// [CommandError].
func (r *Repo) output(ctx context.Context, args ...string) (string, error) {
	result, err := r.git(ctx, args...)
	if err != nil {
		return "", err
	}

	if result.ExitCode != 0 {
		return "", &CommandError{Args: args, ExitCode: result.ExitCode, Stderr: string(result.Stderr)}
	}

	return string(result.Stdout), nil
}

// Head returns the checked-out commit.
func (r *Repo) Head(ctx context.Context) (Commit, error) {
	out, err := r.output(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD: %w", err)
	}

	return Commit(strings.TrimSpace(out)), nil
}

// ResolveCommit returns the commit that rev names.
func (r *Repo) ResolveCommit(ctx context.Context, rev string) (Commit, error) {
	commit, found, err := r.verifyCommit(ctx, rev+"^{commit}")
	if err != nil {
		return "", err
	}

	if !found {
		return "", &UnknownRevisionError{Rev: rev}
	}

	return commit, nil
}

// LookupTag returns the commit that the tag points at, and false when the
// tag doesn't exist.
func (r *Repo) LookupTag(ctx context.Context, tag string) (Commit, bool, error) {
	return r.verifyCommit(ctx, "refs/tags/"+tag+"^{commit}")
}

// verifyCommit resolves an expression that names a commit. Exit status 1
// means that the expression names nothing.
func (r *Repo) verifyCommit(ctx context.Context, expr string) (Commit, bool, error) {
	args := []string{"rev-parse", "--verify", "--quiet", "--end-of-options", expr}

	result, err := r.git(ctx, args...)
	if err != nil {
		return "", false, err
	}

	switch result.ExitCode {
	case 0:
		return Commit(strings.TrimSpace(string(result.Stdout))), true, nil
	case 1:
		return "", false, nil
	default:
		return "", false, &CommandError{Args: args, ExitCode: result.ExitCode, Stderr: string(result.Stderr)}
	}
}

// Status returns the entries of "git status", including untracked files,
// sorted by path.
func (r *Repo) Status(ctx context.Context) ([]StatusEntry, error) {
	out, err := r.output(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("read status: %w", err)
	}

	return parseStatus(out)
}

// StageAll stages every change of the working tree.
func (r *Repo) StageAll(ctx context.Context) error {
	if _, err := r.output(ctx, "add", "--all"); err != nil {
		return fmt.Errorf("stage changes: %w", err)
	}

	return nil
}

// Commit commits the staged changes with message. Hooks and signing run as
// the configuration of the user says, attached to stdio.
func (r *Repo) Commit(ctx context.Context, message string) error {
	args := []string{"commit", "--message", message}

	code, err := r.runner.Attach(ctx, r.invocation(args), r.stdio)
	if err != nil {
		return fmt.Errorf("run git: %w", err)
	}

	if code != 0 {
		return &CommandError{Args: args, ExitCode: code}
	}

	return nil
}

// GitPath returns the absolute path of a file in the git directory, such as
// the place for a tag message.
func (r *Repo) GitPath(ctx context.Context, name string) (string, error) {
	out, err := r.output(ctx, "rev-parse", "--git-path", name)
	if err != nil {
		return "", fmt.Errorf("locate %s in the git directory: %w", name, err)
	}

	path := strings.TrimSpace(out)
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.dir, path)
	}

	return path, nil
}
