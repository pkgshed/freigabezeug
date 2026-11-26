package cli

import (
	"errors"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// The exit statuses of frz. Statuses 3 to 6 match those of wlz.
const (
	ExitSuccess          = 0
	ExitFailure          = 1
	ExitUsage            = 2
	ExitNothingToRelease = 3
	ExitStaleState       = 4
	ExitVersionMismatch  = 5
	ExitBelowFloor       = 6
	ExitUnknownVersion   = 7
	ExitWorktree         = 8
	ExitTagConflict      = 9
	ExitTagHelper        = 10
)

// ExitCode returns the exit status for the result of a command. A wrapped
// error counts, so a release commit that failed to tag because its tag
// helper failed exits with [ExitTagHelper].
func ExitCode(err error) int {
	switch {
	case err == nil:
		return ExitSuccess
	case isA[*ReservedCommandError](err):
		return ExitUsage
	case isA[*release.NothingToReleaseError](err):
		return ExitNothingToRelease
	case isA[*engine.StateMismatchError](err):
		return ExitStaleState
	case isA[*engine.VersionMismatchError](err):
		return ExitVersionMismatch
	case isA[*engine.BelowFloorError](err):
		return ExitBelowFloor
	case isA[*engine.UnknownVersionError](err):
		return ExitUnknownVersion
	case isA[*release.DirtyWorktreeError](err), isA[*release.NotCheckedOutError](err):
		return ExitWorktree
	case isA[*release.TagExistsError](err), isA[*release.TagConflictError](err):
		return ExitTagConflict
	case isA[*taghelper.HelperError](err):
		return ExitTagHelper
	default:
		return ExitFailure
	}
}

func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)

	return ok
}
