package contract_test

import (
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
	Plan:   []string{"wlz", "next", "{{bump}}", "--json"},
	Write:  []string{"wlz", "batch", "{{bump}}", "--expect-state", "{{state}}", "--expect-version", "{{version}}", "--json"},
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
			build: func(inv contract.Invocations) ([]string, error) { return inv.Plan(engine.NoOverride) },
			want:  []string{"wlz", "next", "auto", "--json"},
		},
		{
			name: "plan with an override",
			build: func(inv contract.Invocations) ([]string, error) {
				return inv.Plan(engine.OverrideWith(engine.BumpMajor))
			},
			want: []string{"wlz", "next", "major", "--json"},
		},
		{
			name: "write",
			build: func(inv contract.Invocations) ([]string, error) {
				return inv.Write(engine.NoOverride, engine.Expectation{State: "wlz1:s", Version: "1.5.0"})
			},
			want: []string{"wlz", "batch", "auto", "--expect-state", "wlz1:s", "--expect-version", "1.5.0", "--json"},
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
	written, err := client.Write(t.Context(), engine.NoOverride, expect)

	// Assert
	assert.Nil(t, written)
	assert.Equal(t, &engine.StateMismatchError{Expected: "wlz1:stale"}, err)
	want := []process.Invocation{{
		Dir:  projectDir,
		Argv: []string{"wlz", "batch", "auto", "--expect-state", "wlz1:stale", "--expect-version", "0.1.0", "--json"},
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
		wantErr  error
	}{
		{
			name:     "a missing operation",
			commands: without(func(c *contract.OperationCommands) { c.Check = nil }),
			wantErr:  &contract.MissingOperationError{Op: engine.OpCheck},
		},
		{
			name:     "a value of another operation",
			commands: without(func(c *contract.OperationCommands) { c.Plan = []string{"engine", "{{state}}"} }),
			wantErr: &contract.UnknownValueError{
				Op:    engine.OpPlan,
				Name:  "state",
				Known: []template.Name{contract.ValueBump, contract.ValueRoot},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := contract.NewOperations(tt.commands)

			// Assert
			assert.Equal(t, tt.wantErr, err)
		})
	}
}

func TestOperationErrorsNameTheSetting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		err     error
		wantMsg string
	}{
		{
			name:    "missing",
			err:     &contract.MissingOperationError{Op: engine.OpNotes},
			wantMsg: "engine.operations.notes: want a program and its arguments",
		},
		{
			name: "unknown value",
			err: &contract.UnknownValueError{
				Op:    engine.OpPlan,
				Name:  "commit",
				Known: []template.Name{contract.ValueBump, contract.ValueRoot},
			},
			wantMsg: "engine.operations.plan: unknown value commit, want one of bump, root",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Assert
			assert.EqualError(t, tt.err, tt.wantMsg)
		})
	}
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
