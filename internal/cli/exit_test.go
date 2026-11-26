package cli_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pkgshed/freigabezeug/internal/cli"
	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

func TestExitCode(t *testing.T) {
	t.Parallel()

	helperFailed := &taghelper.HelperError{Step: taghelper.StepCreate, Argv: []string{"git", "tag"}, ExitCode: 128}

	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "success", err: nil, want: cli.ExitSuccess},
		{name: "any other failure", err: errors.New("boom"), want: cli.ExitFailure},
		{name: "engine catch-all", err: &engine.CommandError{Op: engine.OpCheck, ExitCode: 1}, want: cli.ExitFailure},
		{name: "reserved command", err: &cli.ReservedCommandError{Command: "engine"}, want: cli.ExitUsage},
		{name: "nothing to release", err: &release.NothingToReleaseError{}, want: cli.ExitNothingToRelease},
		{name: "stale state", err: &engine.StateMismatchError{Expected: "wlz1:s"}, want: cli.ExitStaleState},
		{name: "version mismatch", err: &engine.VersionMismatchError{Expected: "1.0.0"}, want: cli.ExitVersionMismatch},
		{name: "below floor", err: &engine.BelowFloorError{Op: engine.OpWrite, Requested: engine.BumpPatch}, want: cli.ExitBelowFloor},
		{name: "unknown version", err: &engine.UnknownVersionError{Version: "1.0.0"}, want: cli.ExitUnknownVersion},
		{name: "dirty working tree", err: &release.DirtyWorktreeError{Step: release.StepPrepare}, want: cli.ExitWorktree},
		{name: "commit not checked out", err: &release.NotCheckedOutError{Rev: "main"}, want: cli.ExitWorktree},
		{name: "planned tag exists", err: &release.TagExistsError{Tag: "v1.0.0"}, want: cli.ExitTagConflict},
		{name: "tag on another commit", err: &release.TagConflictError{Tag: "v1.0.0"}, want: cli.ExitTagConflict},
		{name: "tag helper failed", err: helperFailed, want: cli.ExitTagHelper},
		{
			name: "untagged release commit after a failed tag helper",
			err: &release.UntaggedReleaseError{
				Commit: "abc",
				Err:    &release.TaggingError{Tag: "v1.0.0", Err: helperFailed},
			},
			want: cli.ExitTagHelper,
		},
		{
			name: "wrapped stale state",
			err:  fmt.Errorf("prepare: %w", &engine.StateMismatchError{Expected: "wlz1:s"}),
			want: cli.ExitStaleState,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := cli.ExitCode(tt.err)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
