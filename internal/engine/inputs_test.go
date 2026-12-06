package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

func TestInputsNamesTheInputsThatAreSet(t *testing.T) {
	t.Parallel()

	date := engine.Date("2026-01-02")

	tests := []struct {
		name   string
		inputs engine.Inputs
		want   []engine.Input
	}{
		{name: "none", inputs: engine.Inputs{}, want: nil},
		{name: "a date", inputs: engine.Inputs{Date: &date}, want: []engine.Input{engine.InputDate}},
		{name: "force", inputs: engine.Inputs{Force: true}, want: []engine.Input{engine.InputForce}},
		{
			name:   "both, in the order of the contract",
			inputs: engine.Inputs{Date: &date, Force: true},
			want:   []engine.Input{engine.InputDate, engine.InputForce},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := tt.inputs.Names()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewCapabilitiesKeepsTheKnownInputsInContractOrder(t *testing.T) {
	t.Parallel()

	// Act
	got := engine.NewCapabilities([]string{"prerelease", "force", "date", "force"})

	// Assert
	assert.Equal(t, engine.Capabilities{Inputs: []engine.Input{engine.InputDate, engine.InputForce}}, got)
	assert.True(t, got.Takes(engine.InputDate))
	assert.False(t, engine.NewCapabilities(nil).Takes(engine.InputDate))
}

func TestInputErrorsSayWhatToDo(t *testing.T) {
	t.Parallel()

	// Arrange
	got := engine.Date("2026-12-06")
	unsupported := &engine.UnsupportedInputError{Input: engine.InputDate}
	mismatch := &engine.DateMismatchError{Op: engine.OpPlan, Requested: "2026-01-02", Got: &got}
	undated := &engine.DateMismatchError{Op: engine.OpWrite, Requested: "2026-01-02"}
	belowFloor := &engine.BelowFloorError{Op: engine.OpPlan, Requested: engine.BumpPatch}
	forceable := &engine.BelowFloorError{Op: engine.OpPlan, Requested: engine.BumpPatch, Forceable: true}

	// Assert
	assert.EqualError(t, unsupported, "engine: the engine doesn't take the date input")
	assert.Equal(t, "leave --date out, or use an engine that takes it", unsupported.Help())
	assert.EqualError(t, mismatch,
		"engine plan: the release is dated 2026-12-06, but the date input asked for 2026-01-02")
	assert.EqualError(t, undated, "engine write: the release has no date, but the date input asked for 2026-01-02")
	withoutForce := "leave the bump out for the bump that the changes need"
	assert.Equal(t, withoutForce, belowFloor.Help())
	assert.Equal(t, withoutForce+", or pass --force to release with this bump anyway", forceable.Help())
}
