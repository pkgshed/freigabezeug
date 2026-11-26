package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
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
	// exitStaleState is a plan whose engine inputs changed since.
	exitStaleState = 4
	// exitVersionMismatch is a write that would release another version
	// than the plan.
	exitVersionMismatch = 5
	// exitBelowFloor is a bump override below the bump that the unreleased
	// changes need.
	exitBelowFloor = 6
	// exitUnknownVersion is a version without notes.
	exitUnknownVersion = 7
	// exitWorktree is a dirty working tree, or a commit to finalize that
	// isn't checked out.
	exitWorktree = 8
	// exitTagConflict is a tag that exists already.
	exitTagConflict = 9
	// exitTagHelper is a failed tag helper command.
	exitTagHelper = 10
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
	case isA[*release.DirtyWorktreeError](err), isA[*release.NotCheckedOutError](err):
		return exitWorktree
	case isA[*release.TagExistsError](err), isA[*release.TagConflictError](err):
		return exitTagConflict
	case isA[*taghelper.HelperError](err):
		return exitTagHelper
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

// problem is something wrong that a command found, such as a changed file.
type problem struct {
	subject string
	message string
}

// describeError describes an error as wlz does, as cargo does: the error
// behind an "error:" label, the problems behind it, and help on how to fix
// them behind a "help:" label.
func describeError(paint palette, err error) []string {
	lines := []string{paint.errorLabel("error:") + " " + paint.commands(err.Error())}

	problems := problemsOf(err)
	for index, found := range problems {
		if index == maxListedProblems {
			lines = append(lines, fmt.Sprintf("  and %d more", len(problems)-maxListedProblems))

			break
		}

		lines = append(lines, fmt.Sprintf("  %s: %s", paint.literal(found.subject), found.message))
	}

	help := helpOf(err)
	if help == "" {
		return lines
	}

	return append(lines, "  "+paint.helpLabel("help:")+" "+paint.commands(help))
}

// problemsOf lists the problems behind an error: the changed files of a
// dirty working tree.
func problemsOf(err error) []problem {
	dirty, ok := errors.AsType[*release.DirtyWorktreeError](err)
	if !ok {
		return nil
	}

	problems := make([]problem, len(dirty.Entries))
	for index, entry := range dirty.Entries {
		problems[index] = problem{subject: entry.Path, message: describeStatus(entry)}
	}

	return problems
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
