package contract_test

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/process"
)

func proposal(version, tag string, bump engine.Bump) *engine.Proposal {
	return &engine.Proposal{
		Release: release(version, tag),
		Bump:    bump,
	}
}

// recordedProposal is a release that the recording planned or wrote, which
// wlz dates on the day of the recording.
func recordedProposal(version, tag string, bump engine.Bump) *engine.Proposal {
	p := proposal(version, tag, bump)
	p.Date = new(recordedOn)

	return p
}

func release(version, tag string) engine.Release {
	return engine.Release{Version: engine.Version(version), Tag: engine.Tag(tag)}
}

func TestClientPlan(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		request engine.Request
		want    engine.Plan
	}{
		{
			fixture: "recorded/next-empty",
			want:    engine.Plan{State: stateEmpty},
		},
		{
			fixture: "recorded/next-minor",
			want: engine.Plan{
				Next:  recordedProposal("0.1.0", "v0.1.0", engine.BumpMinor),
				State: stateFirst,
			},
		},
		{
			fixture: "recorded/next-override-major",
			request: engine.Request{Override: engine.OverrideWith(engine.BumpMajor)},
			want: engine.Plan{
				Next:  recordedProposal("1.0.0", "v1.0.0", engine.BumpMajor),
				State: stateFirst,
			},
		},
		{
			fixture: "recorded/next-patch",
			want: engine.Plan{
				Next:     recordedProposal("0.1.1", "v0.1.1", engine.BumpPatch),
				Previous: new(release("0.1.0", "v0.1.0")),
				State:    statePatch,
			},
		},
		{
			fixture: "recorded/next-nothing",
			want: engine.Plan{
				Previous: new(release("0.1.0", "v0.1.0")),
				State:    stateNothing,
			},
		},
		{
			fixture: "synthetic/next-with-date",
			want: engine.Plan{
				Next: &engine.Proposal{
					Release: release("1.5.0", "v1.5.0"),
					Bump:    engine.BumpMinor,
					Date:    new(engine.Date("2026-11-26")),
				},
				Previous: new(release("1.4.2", "v1.4.2")),
				State:    "wlz1:s",
			},
		},
		{
			fixture: "synthetic/next-extra-field",
			want: engine.Plan{
				Next:     proposal("2.0.0", "v2.0.0", engine.BumpMajor),
				Previous: new(release("1.0.0", "v1.0.0")),
				State:    "wlz1:s",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Plan(t.Context(), tt.request)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientPlanFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		request engine.Request
		wantErr func(fx fixture) error
	}{
		{
			fixture: "recorded/next-below-floor",
			request: engine.Request{Override: engine.OverrideWith(engine.BumpPatch)},
			wantErr: func(fixture) error {
				return &engine.BelowFloorError{Op: engine.OpPlan, Requested: engine.BumpPatch}
			},
		},
		{
			fixture: "recorded/next-no-config",
			wantErr: func(fx fixture) error {
				return &engine.CommandError{Op: engine.OpPlan, ExitCode: 1, Stderr: fx.stderr()}
			},
		},
		{
			fixture: "synthetic/next-old-engine",
			wantErr: func(fx fixture) error {
				return &engine.IncompatibleEngineError{Op: engine.OpPlan, Stderr: fx.stderr()}
			},
		},
		{
			fixture: "synthetic/next-below-floor-without-override",
			wantErr: func(fx fixture) error {
				return &engine.CommandError{Op: engine.OpPlan, ExitCode: 6, Stderr: fx.stderr()}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Plan(t.Context(), tt.request)

			// Assert
			assert.Equal(t, tt.wantErr(fx), err)
			assert.Zero(t, got)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientMalformedOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture    string
		call       func(ctx context.Context, c *contract.Client) error
		wantOp     engine.Op
		wantReason string
	}{
		{fixture: "synthetic/next-null", wantReason: "want one JSON object"},
		{fixture: "synthetic/next-truncated", wantReason: "unexpected EOF"},
		{
			fixture:    "synthetic/next-partial-release",
			wantReason: "want version, tag, and bump all set or all null",
		},
		{
			fixture:    "synthetic/next-partial-previous",
			wantReason: "want previousVersion and previousTag both set or both null",
		},
		{fixture: "synthetic/next-missing-state", wantReason: "want a state"},
		{fixture: "synthetic/next-empty-tag", wantReason: "want non-empty strings"},
		{fixture: "synthetic/next-trailing-data", wantReason: "want nothing after the JSON object"},
		{fixture: "synthetic/next-unknown-bump", wantReason: `invalid bump "huge"`},
		{fixture: "synthetic/next-bad-date", wantReason: `invalid date "26.11.2026": want YYYY-MM-DD`},
		{fixture: "synthetic/next-orphan-date", wantReason: "want date null without a release"},
		{
			fixture: "synthetic/batch-nothing-written",
			call: func(ctx context.Context, c *contract.Client) error {
				expect := engine.Expectation{State: "wlz1:s", Version: "1.0.1"}
				_, err := c.Write(ctx, engine.Request{}, expect)

				return err
			},
			wantOp:     engine.OpWrite,
			wantReason: "want the written release, not null",
		},
		{
			fixture: "synthetic/latest-orphan-previous",
			call: func(ctx context.Context, c *contract.Client) error {
				_, err := c.Latest(ctx)

				return err
			},
			wantOp:     engine.OpLatest,
			wantReason: "want date, bump, and the previous release null without a release",
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)
			call, wantOp := tt.call, tt.wantOp
			if call == nil {
				call = func(ctx context.Context, c *contract.Client) error {
					_, err := c.Plan(ctx, engine.Request{})

					return err
				}
				wantOp = engine.OpPlan
			}

			// Act
			err := call(t.Context(), client)

			// Assert
			target, ok := errors.AsType[*engine.MalformedOutputError](err)
			require.True(t, ok, "want a MalformedOutputError, got %#v", err)
			assert.Equal(t, wantOp, target.Op)
			assert.Equal(t, string(fx.result.Stdout), target.Output)
			assert.ErrorContains(t, err, tt.wantReason)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		request engine.Request
		expect  engine.Expectation
		want    *engine.Proposal
		wantErr error
	}{
		{
			fixture: "recorded/batch-written",
			expect:  engine.Expectation{State: stateFirst, Version: "0.1.0"},
			want:    recordedProposal("0.1.0", "v0.1.0", engine.BumpMinor),
		},
		{
			fixture: "recorded/batch-nothing",
			expect:  engine.Expectation{State: stateNothing, Version: "0.1.1"},
			want:    nil,
		},
		{
			fixture: "recorded/batch-state-mismatch",
			expect:  engine.Expectation{State: "wlz1:stale", Version: "0.1.0"},
			wantErr: &engine.StateMismatchError{Expected: "wlz1:stale"},
		},
		{
			fixture: "recorded/batch-version-mismatch",
			expect:  engine.Expectation{State: stateFirst, Version: "9.9.9"},
			wantErr: &engine.VersionMismatchError{Expected: "9.9.9"},
		},
		{
			fixture: "recorded/batch-below-floor",
			request: engine.Request{Override: engine.OverrideWith(engine.BumpPatch)},
			expect:  engine.Expectation{State: stateFirst, Version: "0.1.0"},
			wantErr: &engine.BelowFloorError{Op: engine.OpWrite, Requested: engine.BumpPatch},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Write(t.Context(), tt.request, tt.expect)

			// Assert
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, tt.want, got)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientLatest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		want    *engine.Latest
	}{
		{
			fixture: "recorded/latest-empty",
			want:    nil,
		},
		{
			fixture: "recorded/latest-first",
			want: &engine.Latest{
				Release: release("0.1.0", "v0.1.0"),
				Bump:    new(engine.BumpMinor),
				Date:    new(recordedOn),
			},
		},
		{
			fixture: "recorded/latest-second",
			want: &engine.Latest{
				Release:  release("0.1.1", "v0.1.1"),
				Bump:     new(engine.BumpPatch),
				Date:     new(engine.Date("2026-01-03")),
				Previous: new(release("0.1.0", "v0.1.0")),
			},
		},
		{
			fixture: "synthetic/latest-with-date",
			want: &engine.Latest{
				Release:  release("1.5.0", "v1.5.0"),
				Bump:     new(engine.BumpMinor),
				Date:     new(engine.Date("2026-11-26")),
				Previous: new(release("1.4.2", "v1.4.2")),
			},
		},
		{
			fixture: "recorded/latest-baseline",
			want: &engine.Latest{
				Release: release("1.0.0", "v1.0.0"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Latest(t.Context())

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientNotes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		version engine.Version
		format  engine.NotesFormat
		wantErr error
	}{
		{
			fixture: "recorded/notes-markdown",
			version: "0.1.0",
			format:  engine.NotesMarkdown,
		},
		{
			fixture: "recorded/notes-tag",
			version: "0.1.0",
			format:  engine.NotesTag,
		},
		{
			fixture: "recorded/notes-missing",
			version: "1.0.0",
			format:  engine.NotesTag,
			wantErr: &engine.UnknownVersionError{Version: "1.0.0"},
		},
		{
			fixture: "recorded/notes-baseline",
			version: "1.0.0",
			format:  engine.NotesTag,
			wantErr: &engine.UnknownVersionError{Version: "1.0.0"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Notes(t.Context(), tt.version, tt.format)

			// Assert
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, string(fx.result.Stdout), got, "notes pass through as the engine renders them")
			assertRan(t, runner, fx)
		})
	}
}

func TestClientCheck(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		since   engine.Ref
		wantErr func(fx fixture) error
	}{
		{
			fixture: "recorded/check-release-diff",
			since:   "HEAD~1",
			wantErr: func(fixture) error { return nil },
		},
		{
			fixture: "recorded/check-missing-change",
			since:   "HEAD",
			wantErr: func(fx fixture) error {
				return &engine.CommandError{Op: engine.OpCheck, ExitCode: 1, Stderr: fx.stderr()}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			err := client.Check(t.Context(), tt.since)

			// Assert
			assert.Equal(t, tt.wantErr(fx), err)
			assertRan(t, runner, fx)
		})
	}
}

// unstartable fails every command as a missing program does.
type unstartable struct{}

func (unstartable) Capture(_ context.Context, inv process.Invocation) (process.Result, error) {
	return process.Result{}, &process.StartError{Argv: inv.Argv, Err: exec.ErrNotFound}
}

func TestClientEngineMissing(t *testing.T) {
	t.Parallel()

	// Arrange
	client := contract.New(contract.Prefixed([]string{"wlz"}), projectDir, unstartable{})

	// Act
	_, err := client.Latest(t.Context())

	// Assert
	target, ok := errors.AsType[*process.StartError](err)
	require.True(t, ok, "want a StartError, got %#v", err)
	assert.Equal(t, []string{"wlz", "latest", "--json"}, target.Argv)
	assert.ErrorIs(t, err, exec.ErrNotFound)
	assert.EqualError(t, err, `latest: start wlz latest --json: executable file not found in $PATH`)
	failed, ok := errors.AsType[*engine.OpError](err)
	require.True(t, ok, "want an OpError, got %#v", err)
	assert.Equal(t, engine.OpLatest, failed.Op)
}
