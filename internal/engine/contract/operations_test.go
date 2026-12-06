package contract_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// wlzOperations spells the commands of wlz as operations, as a project that
// wraps wlz would configure them.
var wlzOperations = contract.OperationCommands{
	Plan: []string{"wlz", "next", "{{bump}}", "--json"},
	Write: []string{
		"wlz", "batch", "{{bump}}",
		"--expect-state", "{{state}}", "--expect-version", "{{version}}", "--json",
	},
	Latest: []string{"wlz", "-C", "{{root}}", "latest", "--json"},
	Notes:  []string{"wlz", "notes", "{{version}}", "--format", "{{format}}"},
	Check:  []string{"wlz", "check", "--since", "{{since}}"},
}

func templatedInvocations(t *testing.T) contract.Invocations {
	t.Helper()

	ops, err := contract.NewOperations(wlzOperations)
	require.NoError(t, err)

	return contract.Templated(ops, projectDir)
}

func TestTemplatedCommandLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(inv contract.Invocations) ([]string, error)
		want  []string
	}{
		{
			name:  "plan without an override passes auto",
			build: func(inv contract.Invocations) ([]string, error) { return inv.Plan(engine.Request{}) },
			want:  []string{"wlz", "next", "auto", "--json"},
		},
		{
			name: "plan with an override",
			build: func(inv contract.Invocations) ([]string, error) {
				return inv.Plan(engine.Request{Override: engine.OverrideWith(engine.BumpMajor)})
			},
			want: []string{"wlz", "next", "major", "--json"},
		},
		{
			name: "write",
			build: func(inv contract.Invocations) ([]string, error) {
				expect := engine.Expectation{State: "wlz1:s", Version: "1.5.0"}

				return inv.Write(engine.Request{}, expect)
			},
			want: []string{
				"wlz", "batch", "auto",
				"--expect-state", "wlz1:s", "--expect-version", "1.5.0", "--json",
			},
		},
		{
			name:  "latest with the root",
			build: func(inv contract.Invocations) ([]string, error) { return inv.Latest() },
			want:  []string{"wlz", "-C", projectDir, "latest", "--json"},
		},
		{
			name: "notes",
			build: func(inv contract.Invocations) ([]string, error) {
				return inv.Notes("1.5.0", engine.NotesTag)
			},
			want: []string{"wlz", "notes", "1.5.0", "--format", "tag"},
		},
		{
			name:  "check",
			build: func(inv contract.Invocations) ([]string, error) { return inv.Check("origin/main") },
			want:  []string{"wlz", "check", "--since", "origin/main"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			inv := templatedInvocations(t)

			// Act
			got, err := tt.build(inv)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTemplatedResultsReadAsTheContractSays(t *testing.T) {
	t.Parallel()

	// Arrange
	fx := loadFixture(t, "recorded/batch-state-mismatch")
	runner := &replay{result: fx.result}
	client := contract.New(templatedInvocations(t), projectDir, runner)
	expect := engine.Expectation{State: "wlz1:stale", Version: "0.1.0"}

	// Act
	written, err := client.Write(t.Context(), engine.Request{}, expect)

	// Assert
	assert.Nil(t, written)
	assert.Equal(t, &engine.StateMismatchError{Expected: "wlz1:stale"}, err)
	want := []process.Invocation{{
		Dir: projectDir,
		Argv: []string{
			"wlz", "batch", "auto",
			"--expect-state", "wlz1:stale", "--expect-version", "0.1.0", "--json",
		},
	}}
	assert.Equal(t, want, runner.got)
}

func TestNewOperationsRejects(t *testing.T) {
	t.Parallel()

	without := func(change func(c *contract.OperationCommands)) contract.OperationCommands {
		commands := wlzOperations
		change(&commands)

		return commands
	}

	tests := []struct {
		name     string
		commands contract.OperationCommands
		wantIs   error
		wantMsg  string
	}{
		{
			name:     "a missing operation",
			commands: without(func(c *contract.OperationCommands) { c.Check = nil }),
			wantIs:   template.ErrEmptyCommand,
			wantMsg:  "engine.operations.check: want a program and its arguments",
		},
		{
			name:     "an empty operation",
			commands: without(func(c *contract.OperationCommands) { c.Notes = []string{} }),
			wantIs:   template.ErrEmptyCommand,
			wantMsg:  "engine.operations.notes: want a program and its arguments",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := contract.NewOperations(tt.commands)

			// Assert
			require.ErrorIs(t, err, tt.wantIs)
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestNewOperationsRejectsAValueOfAnotherOperation(t *testing.T) {
	t.Parallel()

	// Arrange
	commands := wlzOperations
	commands.Plan = []string{"engine", "{{state}}"}

	// Act
	_, err := contract.NewOperations(commands)

	// Assert
	target, ok := errors.AsType[*template.UnknownValueError](err)
	require.True(t, ok, "want an UnknownValueError, got %#v", err)
	want := &template.UnknownValueError{
		Name:  "state",
		Known: []template.Name{contract.ValueBump, contract.ValueRoot},
	}
	assert.Equal(t, want, target)
	assert.EqualError(t, err, "engine.operations.plan: unknown value state, want one of bump, root")
}

func TestNewOperationsReportsABrokenTemplate(t *testing.T) {
	t.Parallel()

	// Arrange
	commands := wlzOperations
	commands.Notes = []string{"wlz", "notes", "{{version"}

	// Act
	_, err := contract.NewOperations(commands)

	// Assert
	assert.EqualError(t, err, `engine.operations.notes: parse template "{{version" at offset 0: missing }}`)
}
