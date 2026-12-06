package contract_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// backdatedPatch asks for a patch release with both inputs of the contract.
var backdatedPatch = engine.Request{
	Override: engine.OverrideWith(engine.BumpPatch),
	Inputs:   engine.Inputs{Date: new(engine.Date("2026-01-02")), Force: true},
}

// backdatedProposal is the release that the fixtures with inputs answer.
func backdatedProposal() *engine.Proposal {
	p := proposal("1.4.3", "v1.4.3", engine.BumpPatch)
	p.Date = new(engine.Date("2026-01-02"))

	return p
}

func TestClientPlanPassesTheInputs(t *testing.T) {
	t.Parallel()

	// Arrange
	client, runner, fx := replayFixture(t, "synthetic/next-with-inputs")

	// Act
	got, err := client.Plan(t.Context(), backdatedPatch)

	// Assert
	require.NoError(t, err)
	want := engine.Plan{
		Next:     backdatedProposal(),
		Previous: new(release("1.4.2", "v1.4.2")),
		State:    "wlz1:s",
	}
	assert.Equal(t, want, got)
	assertRan(t, runner, fx)
}

func TestClientWritePassesTheInputs(t *testing.T) {
	t.Parallel()

	// Arrange
	client, runner, fx := replayFixture(t, "synthetic/batch-with-inputs")
	expect := engine.Expectation{State: "wlz1:s", Version: "1.4.3"}

	// Act
	got, err := client.Write(t.Context(), backdatedPatch, expect)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, backdatedProposal(), got)
	assertRan(t, runner, fx)
}

func TestClientCapabilities(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		want    engine.Capabilities
	}{
		{
			fixture: "synthetic/capabilities-date-and-force",
			want:    engine.Capabilities{Inputs: []engine.Input{engine.InputDate, engine.InputForce}},
		},
		{fixture: "synthetic/capabilities-none", want: engine.Capabilities{}},
		{fixture: "synthetic/capabilities-without-inputs", want: engine.Capabilities{}},
		{
			fixture: "synthetic/capabilities-unknown-input",
			want:    engine.Capabilities{Inputs: []engine.Input{engine.InputForce}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			client, runner, fx := replayFixture(t, tt.fixture)

			// Act
			got, err := client.Capabilities(t.Context())

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assertRan(t, runner, fx)
		})
	}
}

func TestClientCapabilitiesFailures(t *testing.T) {
	t.Parallel()

	// Arrange
	oldEngine, _, oldFx := replayFixture(t, "synthetic/capabilities-old-engine")
	malformed, _, _ := replayFixture(t, "synthetic/capabilities-not-an-object")

	// Act
	_, oldErr := oldEngine.Capabilities(t.Context())
	_, malformedErr := malformed.Capabilities(t.Context())

	// Assert
	assert.Equal(t, &engine.IncompatibleEngineError{Op: engine.OpCapabilities, Stderr: oldFx.stderr()}, oldErr)
	target, ok := errors.AsType[*engine.MalformedOutputError](malformedErr)
	require.True(t, ok, "want a MalformedOutputError, got %#v", malformedErr)
	assert.Equal(t, engine.OpCapabilities, target.Op)
}

// operationsWithInputs spells the commands of wlz with the arguments of
// both inputs, as a project whose engine takes them would.
func operationsWithInputs(t *testing.T) contract.Operations {
	t.Helper()

	commands := wlzOperations
	commands.Inputs = contract.InputArguments{
		Date:  []string{"--date", "{{date}}"},
		Force: []string{"--force"},
	}

	ops, err := contract.NewOperations(commands)
	require.NoError(t, err)

	return ops
}

func TestTemplatedAppendsTheArgumentsOfTheInputs(t *testing.T) {
	t.Parallel()

	// Arrange
	inv := contract.Templated(operationsWithInputs(t), projectDir)
	expect := engine.Expectation{State: "wlz1:s", Version: "1.4.3"}

	// Act
	plan, planErr := inv.Plan(backdatedPatch)
	write, writeErr := inv.Write(backdatedPatch, expect)
	plain, plainErr := inv.Plan(engine.Request{})

	// Assert
	require.NoError(t, planErr)
	require.NoError(t, writeErr)
	require.NoError(t, plainErr)
	assert.Equal(t, []string{"wlz", "next", "patch", "--json", "--date", "2026-01-02", "--force"}, plan)
	wantWrite := []string{
		"wlz", "batch", "patch",
		"--expect-state", "wlz1:s", "--expect-version", "1.4.3", "--json",
		"--date", "2026-01-02", "--force",
	}
	assert.Equal(t, wantWrite, write)
	assert.Equal(t, []string{"wlz", "next", "auto", "--json"}, plain, "an input that isn't set adds nothing")
}

func TestTemplatedDeclaresTheInputsWithArguments(t *testing.T) {
	t.Parallel()

	// Arrange
	onlyForce := wlzOperations
	onlyForce.Inputs = contract.InputArguments{Force: []string{"--force"}}
	forceOps, err := contract.NewOperations(onlyForce)
	require.NoError(t, err)

	// Act
	both := contract.Templated(operationsWithInputs(t), projectDir).Discovery()
	one := contract.Templated(forceOps, projectDir).Discovery()
	none := templatedInvocations(t).Discovery()

	// Assert
	wantBoth := contract.Discovery{
		Declared: engine.Capabilities{Inputs: []engine.Input{engine.InputDate, engine.InputForce}},
	}
	assert.Equal(t, wantBoth, both)
	wantOne := contract.Discovery{Declared: engine.Capabilities{Inputs: []engine.Input{engine.InputForce}}}
	assert.Equal(t, wantOne, one)
	assert.Equal(t, contract.Discovery{}, none)
}

func TestTemplatedRefusesAnInputWithoutArguments(t *testing.T) {
	t.Parallel()

	// Arrange
	inv := templatedInvocations(t)

	// Act
	_, dateErr := inv.Plan(engine.Request{Inputs: engine.Inputs{Date: new(engine.Date("2026-01-02"))}})
	_, forceErr := inv.Write(engine.Request{Inputs: engine.Inputs{Force: true}}, engine.Expectation{})

	// Assert
	assert.Equal(t, &engine.UnsupportedInputError{Input: engine.InputDate}, dateErr)
	assert.Equal(t, &engine.UnsupportedInputError{Input: engine.InputForce}, forceErr)
}

func TestClientTakesDeclaredCapabilitiesWithoutAskingTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &replay{}
	client := contract.New(contract.Templated(operationsWithInputs(t), projectDir), projectDir, runner)

	// Act
	got, err := client.Capabilities(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, engine.Capabilities{Inputs: []engine.Input{engine.InputDate, engine.InputForce}}, got)
	assert.Empty(t, runner.got, "the configuration declares the inputs")
}

func TestNewOperationsRejectsBrokenInputs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		inputs  contract.InputArguments
		wantErr string
	}{
		{
			name:    "an input without arguments",
			inputs:  contract.InputArguments{Force: []string{}},
			wantErr: "engine.operations.inputs.force: want the arguments that pass the input",
		},
		{
			name:    "a value of an operation",
			inputs:  contract.InputArguments{Date: []string{"--date", "{{version}}"}},
			wantErr: "engine.operations.inputs.date: unknown value version, want one of date, root",
		},
		{
			name:    "the date in force",
			inputs:  contract.InputArguments{Force: []string{"--force={{date}}"}},
			wantErr: "engine.operations.inputs.force: unknown value date, want one of root",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			commands := wlzOperations
			commands.Inputs = tt.inputs

			// Act
			_, err := contract.NewOperations(commands)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestUnknownValueOfAnInputIsTyped(t *testing.T) {
	t.Parallel()

	// Arrange
	commands := wlzOperations
	commands.Inputs = contract.InputArguments{Date: []string{"{{day}}"}}

	// Act
	_, err := contract.NewOperations(commands)

	// Assert
	target, ok := errors.AsType[*template.UnknownValueError](err)
	require.True(t, ok, "want an UnknownValueError, got %#v", err)
	assert.Equal(t, template.Name("day"), target.Name)
}
