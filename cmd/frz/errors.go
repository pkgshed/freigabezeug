package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// The exit statuses of frz. Bots branch on them, so they stay stable.
// Statuses 3 to 6 match those of wlz.
const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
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
	case isA[usageError](err), isA[*reservedCommandError](err):
		return exitUsage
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
		return exitFailure
	}
}

func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)

	return ok
}

// usageHelp is the help below a mistake in how the command line was used.
const usageHelp = `run "frz --help" for usage`

// maxListedProblems caps the problems below an error, so that a working
// tree full of untracked files doesn't flood the terminal.
const maxListedProblems = 10

// helpingError is an error that says how to fix it, such as a missing
// configuration.
type helpingError interface {
	error
	Help() string
}

// describeError describes an error as wlz does, as cargo does: the error
// behind an "error:" label, the problems behind it, and help on how to fix
// them behind a "help:" label. Unlike wlz, the first line starts with
// messagePrefix, so the error stands out from the output of other tools.
func describeError(paint palette, err error) []string {
	lines := []string{messagePrefix + paint.errorLabel("error:") + " " + paint.commands(err.Error())}

	problems := problemsOf(paint, err)
	for index, found := range problems {
		if index == maxListedProblems {
			lines = append(lines, fmt.Sprintf("  and %d more", len(problems)-maxListedProblems))

			break
		}

		lines = append(lines, "  "+found)
	}

	help := helpOf(err)
	if help == "" {
		return lines
	}

	return append(lines, "  "+paint.helpLabel("help:")+" "+paint.commands(help))
}

// problemsOf lists the problems behind an error, one line each: the
// changed files of a dirty working tree, or the commands that are left to
// finish a release.
func problemsOf(paint palette, err error) []string {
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
func changedFiles(paint palette, entries []git.StatusEntry) []string {
	lines := make([]string, len(entries))
	for index, entry := range entries {
		lines[index] = paint.literal(entry.Path) + ": " + describeStatus(entry)
	}

	return lines
}

// leftToRun shows each command that is left to run, as a line that a
// shell runs as the same command.
func leftToRun(paint palette, commands [][]string) []string {
	lines := make([]string, len(commands))
	for index, argv := range commands {
		lines[index] = "left to run: " + paint.literal(process.Quote(argv))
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

// helpOf returns the help on how to fix an error, or nothing.
func helpOf(err error) string {
	if isA[usageError](err) {
		return usageHelp
	}

	if helping, ok := errors.AsType[helpingError](err); ok {
		return helping.Help()
	}

	return ""
}
