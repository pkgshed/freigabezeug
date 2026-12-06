package engines_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/engines"
	"github.com/pkgshed/freigabezeug/internal/process"
)

const root = "/project"

// recorder answers every command with nothing to release and records the
// commands it got.
type recorder struct {
	got []process.Invocation
}

func (r *recorder) Capture(_ context.Context, inv process.Invocation) (process.Result, error) {
	r.got = append(r.got, inv)

	stdout := `{"version":null,"tag":null,"bump":null,"previousVersion":null,"previousTag":null,"state":"s"}`

	return process.Result{Stdout: []byte(stdout)}, nil
}

func TestOpenRunsTheSelectedEngine(t *testing.T) {
	t.Parallel()

	ops, err := contract.NewOperations(contract.OperationCommands{
		Plan:   []string{"my-engine", "plan", "{{bump}}", "{{root}}"},
		Write:  []string{"my-engine", "write"},
		Latest: []string{"my-engine", "latest"},
		Notes:  []string{"my-engine", "notes"},
		Check:  []string{"my-engine", "check"},
	})
	require.NoError(t, err)

	tests := []struct {
		name     string
		spec     config.EngineSpec
		wantArgv []string
	}{
		{
			name:     "wandelzeug by name runs wlz",
			spec:     config.NamedEngine{Name: config.EngineWandelzeug},
			wantArgv: []string{"wlz", "next", "--json"},
		},
		{
			name:     "a command gets the arguments of the contract",
			spec:     config.CommandEngine{Command: []string{"./tools/wlz-fork", "--quiet"}},
			wantArgv: []string{"./tools/wlz-fork", "--quiet", "next", "--json"},
		},
		{
			name:     "operations render their own command lines",
			spec:     config.OperationsEngine{Operations: ops},
			wantArgv: []string{"my-engine", "plan", "auto", root},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			runner := &recorder{}

			// Act
			opened, err := engines.Open(tt.spec, root, runner)
			require.NoError(t, err)
			_, planErr := opened.Plan(t.Context(), engine.NoOverride)

			// Assert
			require.NoError(t, planErr)
			assert.Equal(t, []process.Invocation{{Dir: root, Argv: tt.wantArgv}}, runner.got)
		})
	}
}

func TestOpenGitCliffIsNotAvailableYet(t *testing.T) {
	t.Parallel()

	// Act
	_, err := engines.Open(config.NamedEngine{Name: config.EngineGitCliff}, root, &recorder{})

	// Assert
	assert.Equal(t, &engines.UnavailableError{Name: config.EngineGitCliff}, err)
	assert.EqualError(t, err, "engine git-cliff is not available yet")
}
