package main

import (
	"errors"

	"github.com/pkgshed/freigabezeug/internal/engine"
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
