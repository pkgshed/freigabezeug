package main

import (
	"errors"
	"strings"

	"github.com/pkgshed/grundzeug/cliapp"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// The exit statuses of frz besides those that every program shares:
// cliapp.ExitFailure for any other failure, and cliapp.ExitUsage for a
// mistake in the command line. Bots branch on them, so they stay stable.
// Statuses 3 to 6 match those of wlz.
const (
	// exitNothingToRelease is a prepare or release without a release.
	exitNothingToRelease = 3
	// exitStaleState is a plan whose change data changed since.
	exitStaleState = 4
	// exitVersionMismatch is a write that would release another version
	// than the plan.
	exitVersionMismatch = 5
	// exitBelowFloor is a bump override below the bump that the unreleased
	// changes need.
	exitBelowFloor = 6
	// exitUnknownVersion is a version without notes.
	exitUnknownVersion = 7
	// exitWorktree is a dirty working tree, a beforeWrite hook that changed
	// it, or a commit to finalize that isn't checked out.
	exitWorktree = 8
	// exitTagConflict is a tag that exists already.
	exitTagConflict = 9
	// exitTagHelper is a failed tag helper command.
	exitTagHelper = 10
	// exitHook is a hook command that failed or didn't start.
	exitHook = 11
	// exitUnsupportedInput is an input, such as a date, that the engine
	// doesn't take.
	exitUnsupportedInput = 12
)

// exitStatus is the exit status of a failed command. A wrapped error
// counts, so a release commit that failed to tag because its tag helper
// failed exits with exitTagHelper.
func exitStatus(err error) int {
	switch {
	case cliapp.IsUsage(err), isA[*reservedCommandError](err):
		return cliapp.ExitUsage
	case isA[*release.NothingToReleaseError](err):
		return exitNothingToRelease
	case isA[*engine.StateMismatchError](err):
		return exitStaleState
	case isA[*engine.VersionMismatchError](err):
		return exitVersionMismatch
	case isA[*engine.BelowFloorError](err):
		return exitBelowFloor
	case isA[*engine.UnknownVersionError](err):
		return exitUnknownVersion
	case isA[*release.DirtyWorktreeError](err), isA[*release.HookChangedWorktreeError](err),
		isA[*release.NotCheckedOutError](err):
		return exitWorktree
	case isA[*release.TagExistsError](err), isA[*release.TagConflictError](err):
		return exitTagConflict
	case isA[*taghelper.HelperError](err):
		return exitTagHelper
	case isA[*hooks.CommandError](err):
		return exitHook
	case isA[*engine.UnsupportedInputError](err):
		return exitUnsupportedInput
	default:
		return cliapp.ExitFailure
	}
}

func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)

	return ok
}

// maxListedProblems caps the problems below an error, so that a working
// tree full of untracked files doesn't flood the terminal.
const maxListedProblems = 10

// explainer is what frz knows about its errors, which their messages need:
// its exit statuses, and the problems behind an error, capped.
var explainer = cliapp.Explainer{
	ExitStatus:  exitStatus,
	Problems:    problemsOf,
	MaxProblems: maxListedProblems,
}

// problemsOf lists the problems behind an error, one line each: the
// changed files of a dirty working tree, or the commands that are left to
// finish a release.
func problemsOf(paint cliapp.Palette, err error) []string {
	if dirty, ok := errors.AsType[*release.DirtyWorktreeError](err); ok {
		return changedFiles(paint, dirty.Entries)
	}

	if changed, ok := errors.AsType[*release.HookChangedWorktreeError](err); ok {
		return changedFiles(paint, changed.Entries)
	}

	if uncommitted, ok := errors.AsType[*release.UncommittedReleaseError](err); ok {
		return leftToRun(paint, uncommitted.Remaining)
	}

	return nil
}

// changedFiles describes each changed file, such as "VERSION: modified".
func changedFiles(paint cliapp.Palette, entries []git.StatusEntry) []string {
	lines := make([]string, len(entries))
	for index, entry := range entries {
		lines[index] = paint.Literal(entry.Path) + ": " + describeStatus(entry)
	}

	return lines
}

// leftToRun shows each command that is left to run, as a line that a
// shell runs as the same command.
func leftToRun(paint cliapp.Palette, commands [][]string) []string {
	lines := make([]string, len(commands))
	for index, argv := range commands {
		lines[index] = "left to run: " + paint.Literal(process.Quote(argv))
	}

	return lines
}

// describeStatus words the status letters of a changed file, after the
// first letter that git sets, as in "M " or " D".
func describeStatus(entry git.StatusEntry) string {
	if entry.Untracked() {
		return "untracked"
	}

	switch strings.TrimSpace(entry.Code)[0] {
	case 'M':
		return "modified"
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	case 'R':
		return "renamed"
	case 'C':
		return "copied"
	case 'T':
		return "changed type"
	case 'U':
		return "unmerged"
	default:
		return "changed"
	}
}
