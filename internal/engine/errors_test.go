package engine_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// componentError is an error that names the part of frz that reports it.
type componentError interface {
	error
	Component() string
}

func TestErrorsNameTheEngineAsTheirComponent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
	}{
		{name: "operation", err: &engine.OpError{Op: engine.OpPlan, Err: errors.New("boom")}},
		{name: "state mismatch", err: &engine.StateMismatchError{Expected: "wlz1:s"}},
		{name: "version mismatch", err: &engine.VersionMismatchError{Expected: "1.0.0"}},
		{name: "below floor", err: &engine.BelowFloorError{Op: engine.OpWrite, Requested: engine.BumpPatch}},
		{name: "unsupported input", err: &engine.UnsupportedInputError{Input: engine.InputDate}},
		{name: "date mismatch", err: &engine.DateMismatchError{Op: engine.OpPlan, Requested: "2026-01-02"}},
		{name: "unknown version", err: &engine.UnknownVersionError{Version: "1.0.0"}},
		{name: "incompatible engine", err: &engine.IncompatibleEngineError{Op: engine.OpNotes}},
		{
			name: "malformed output",
			err:  &engine.MalformedOutputError{Op: engine.OpLatest, Err: errors.New("boom")},
		},
		{name: "any other failure", err: &engine.CommandError{Op: engine.OpCheck, ExitCode: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			named, ok := errors.AsType[componentError](fmt.Errorf("wrapped: %w", tt.err))

			// Assert
			require.True(t, ok, "%T names no component", tt.err)
			assert.Equal(t, "engine", named.Component())
		})
	}
}

func TestOperationErrorsStartWithTheOperation(t *testing.T) {
	t.Parallel()

	// Arrange
	cause := errors.New("start wlz next --json: executable file not found in $PATH")
	failed := &engine.OpError{Op: engine.OpPlan, Err: cause}
	rejected := &engine.CommandError{Op: engine.OpCheck, ExitCode: 1, Stderr: "error: check: 1 problem\nfix it\n"}

	// Assert
	assert.EqualError(t, failed, "plan: start wlz next --json: executable file not found in $PATH")
	assert.ErrorIs(t, failed, cause)
	assert.EqualError(t, rejected, "check: exit status 1\n  error: check: 1 problem\n  fix it",
		"the stderr of the engine follows, indented once, as the layout of a message indents it once more")
}
