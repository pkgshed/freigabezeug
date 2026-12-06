package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/pkgshed/grundzeug/terminal"
	"github.com/stretchr/testify/assert"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

func TestExitStatus(t *testing.T) {
	t.Parallel()

	helperFailed := &taghelper.HelperError{Step: taghelper.StepCreate, Argv: []string{"git", "tag"}, ExitCode: 128}
	hookFailed := &hooks.CommandError{Hook: hooks.AfterWrite, Argv: []string{"npm", "install"}, ExitCode: 1}

	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "any other failure", err: errors.New("boom"), want: cliapp.ExitFailure},
		{
			name: "engine catch-all",
			err:  &engine.CommandError{Op: engine.OpCheck, ExitCode: 1},
			want: cliapp.ExitFailure,
		},
		{name: "mistake in the command line", err: cliapp.Usagef("missing command"), want: cliapp.ExitUsage},
		{name: "reserved command", err: &reservedCommandError{command: "engine"}, want: cliapp.ExitUsage},
		{name: "nothing to release", err: &release.NothingToReleaseError{}, want: exitNothingToRelease},
		{name: "stale state", err: &engine.StateMismatchError{Expected: "wlz1:s"}, want: exitStaleState},
		{
			name: "version mismatch",
			err:  &engine.VersionMismatchError{Expected: "1.0.0"},
			want: exitVersionMismatch,
		},
		{
			name: "below floor",
			err:  &engine.BelowFloorError{Op: engine.OpWrite, Requested: engine.BumpPatch},
			want: exitBelowFloor,
		},
		{name: "unknown version", err: &engine.UnknownVersionError{Version: "1.0.0"}, want: exitUnknownVersion},
		{
			name: "dirty working tree",
			err:  &release.DirtyWorktreeError{Step: release.StepPrepare},
			want: exitWorktree,
		},
		{name: "commit not checked out", err: &release.NotCheckedOutError{Rev: "main"}, want: exitWorktree},
		{name: "planned tag exists", err: &release.TagExistsError{Tag: "v1.0.0"}, want: exitTagConflict},
		{name: "tag on another commit", err: &release.TagConflictError{Tag: "v1.0.0"}, want: exitTagConflict},
		{name: "tag helper failed", err: helperFailed, want: exitTagHelper},
		{
			name: "beforeWrite hook changed the working tree",
			err:  &release.HookChangedWorktreeError{Hook: hooks.BeforeWrite},
			want: exitWorktree,
		},
		{name: "hook failed", err: hookFailed, want: exitHook},
		{
			name: "an input that the engine doesn't take",
			err:  &engine.UnsupportedInputError{Input: engine.InputDate},
			want: exitUnsupportedInput,
		},
		{
			name: "uncommitted release after a failed hook",
			err:  &release.UncommittedReleaseError{Version: "1.0.0", Err: hookFailed},
			want: exitHook,
		},
		{
			name: "uncommitted release after a command that didn't render",
			err:  &release.UncommittedReleaseError{Version: "1.0.0", Err: errors.New("render")},
			want: cliapp.ExitFailure,
		},
		{
			name: "untagged release commit after a failed tag helper",
			err: &release.UntaggedReleaseError{
				Commit: "abc",
				Err:    &release.TaggingError{Tag: "v1.0.0", Err: helperFailed},
			},
			want: exitTagHelper,
		},
		{
			name: "wrapped stale state",
			err:  fmt.Errorf("prepare: %w", &engine.StateMismatchError{Expected: "wlz1:s"}),
			want: exitStaleState,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := exitStatus(tt.err)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// describe describes an error as frz reports it while command runs, with
// painter for stderr.
func describe(command string, painter terminal.Painter, err error) []string {
	rt := newTestRuntime()
	rt.Command = command
	rt.StderrPainter = painter

	return rt.Describe(err, explainer)
}

func TestDescribeError(t *testing.T) {
	t.Parallel()

	manyEntries := make([]git.StatusEntry, 12)
	for index := range manyEntries {
		manyEntries[index] = git.StatusEntry{Code: "??", Path: fmt.Sprintf("file-%02d", index)}
	}

	tests := []struct {
		golden  string
		command string
		err     error
	}{
		{
			golden:  "error-plain.txt",
			command: "check",
			err: &engine.CommandError{
				Op:       engine.OpCheck,
				ExitCode: 1,
				Stderr:   "error: check: 1 problem\n",
			},
		},
		{
			golden: "error-usage.txt",
			err:    cliapp.Usagef("missing command"),
		},
		{
			golden:  "error-dirty-prepare.txt",
			command: "prepare",
			err: &release.DirtyWorktreeError{Step: release.StepPrepare, Entries: []git.StatusEntry{
				{Code: " M", Path: "CHANGELOG.md"},
				{Code: "D ", Path: ".changes/unreleased/001-a.md"},
				{Code: "??", Path: "notes.txt"},
			}},
		},
		{
			golden:  "error-dirty-finalize-capped.txt",
			command: "finalize",
			err:     &release.DirtyWorktreeError{Step: release.StepFinalize, Entries: manyEntries},
		},
		{
			golden:  "error-untagged.txt",
			command: "release",
			err: &release.UntaggedReleaseError{
				Commit:  testCommit,
				Version: "1.5.0",
				Finish:  []string{"frz", "-C", "/src/project", "finalize", "--commit", testCommit},
				TagCommand: []string{
					"git", "tag", "--annotate",
					"--file", "/src/project/.git/FRZ_TAG_MESSAGE", "v1.5.0", testCommit,
				},
				Err: &release.TaggingError{
					Tag:         "v1.5.0",
					Commit:      testCommit,
					MessageFile: "/src/project/.git/FRZ_TAG_MESSAGE",
					Err: &taghelper.HelperError{
						Step:     taghelper.StepCreate,
						Argv:     []string{"git", "tag"},
						ExitCode: 128,
					},
				},
			},
		},
		{
			golden:  "error-untagged-engine.txt",
			command: "release",
			err: &release.UntaggedReleaseError{
				Commit:  testCommit,
				Version: "1.5.0",
				Finish:  []string{"frz", "-C", "/src/project", "finalize", "--commit", testCommit},
				Err: &engine.CommandError{
					Op:       engine.OpNotes,
					ExitCode: 1,
					Stderr:   "wlz: error: notes: the changelog is unreadable\n",
				},
			},
		},
		{
			golden:  "error-unsupported-input.txt",
			command: "plan",
			err:     &engine.UnsupportedInputError{Input: engine.InputForce},
		},
		{
			golden:  "error-below-floor-forceable.txt",
			command: "plan",
			err: &engine.BelowFloorError{
				Op:        engine.OpPlan,
				Requested: engine.BumpPatch,
				Forceable: true,
			},
		},
		{
			golden:  "error-hook-changed-worktree.txt",
			command: "release",
			err: &release.HookChangedWorktreeError{Hook: hooks.BeforeWrite, Entries: []git.StatusEntry{
				{Code: " M", Path: "go.sum"},
				{Code: "??", Path: "coverage.out"},
			}},
		},
		{
			golden:  "error-uncommitted.txt",
			command: "release",
			err: &release.UncommittedReleaseError{
				Version: "1.5.0",
				Remaining: [][]string{
					{"npm", "install", "--package-lock-only"},
					{"./scripts/update-docs", "1.5.0", "release notes"},
				},
				Err: &hooks.CommandError{
					Hook:     hooks.AfterWrite,
					Argv:     []string{"npm", "install", "--package-lock-only"},
					ExitCode: 1,
					Pending:  [][]string{{"./scripts/update-docs", "1.5.0", "release notes"}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Act
			lines := describe(tt.command, terminal.Painter{}, tt.err)

			// Assert
			golden.Assert(t, strings.Join(lines, "\n")+"\n", tt.golden)
		})
	}
}

func TestDescribeErrorPaintsForATerminal(t *testing.T) {
	t.Parallel()

	// Arrange
	err := &release.DirtyWorktreeError{
		Step:    release.StepPrepare,
		Entries: []git.StatusEntry{{Code: "??", Path: "notes.txt"}},
	}

	// Act
	lines := describe("prepare", terminal.ActivePainter(), err)

	// Assert
	want := []string{
		"frz: \x1b[1;31merror:\x1b[0m prepare: the working tree has changes",
		"  \x1b[36mnotes.txt\x1b[0m: untracked",
		"  \x1b[1;36mhelp:\x1b[0m commit or remove them first, untracked files too, " +
			"because \"\x1b[36mgit add --all\x1b[0m\" would otherwise stage them into the release commit",
	}
	assert.Equal(t, want, lines)
}
