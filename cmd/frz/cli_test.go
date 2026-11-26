package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunVersion(t *testing.T) {
	t.Parallel()

	// Act
	res := runFrz(t, "prepare", "--version")

	// Assert
	assert.Equal(t, exitSuccess, res.status, "the version prints before kong checks the required flags")
	assert.Equal(t, programVersion()+"\n", res.stdout)
	assert.Empty(t, res.stderr)
}

func TestRunHelp(t *testing.T) {
	t.Parallel()

	// Act
	res := runFrz(t, "--help")

	// Assert
	assert.Equal(t, exitSuccess, res.status)
	assert.Contains(t, res.stdout, "Usage: frz <command> [flags]")
	assert.NotContains(t, res.stdout, "  engine", "the reserved command stays hidden")
}

func TestRunUsageMistakes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{
			name:       "no command",
			args:       nil,
			wantStderr: "frz: missing command\n  run \"frz --help\" for usage\n",
		},
		{
			name:       "an unknown command",
			args:       []string{"publish"},
			wantStderr: "frz: unexpected argument publish\n  run \"frz --help\" for usage\n",
		},
		{
			name:       "an invalid bump",
			args:       []string{"plan", "huge"},
			wantStderr: "frz: [<bump>]: invalid bump \"huge\": want major, minor, or patch\n  run \"frz --help\" for usage\n",
		},
		{
			name: "a reference that passes for an option",
			args: []string{"check", "--since=--all"},
			wantStderr: "frz: --since: expected a git revision that doesn't start with -, but got \"--all\"\n" +
				"  run \"frz --help\" for usage\n",
		},
		{
			name:       "prepare without a plan",
			args:       []string{"prepare"},
			wantStderr: "frz: missing flags: --plan=FILE\n  run \"frz --help\" for usage\n",
		},
		{
			name:       "the reserved engine command",
			args:       []string{"engine", "next", "--json"},
			wantStderr: "frz: \"frz engine\" is reserved for exposing builtin engines through the engine contract and isn't available yet\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			res := runFrz(t, tt.args...)

			// Assert
			assert.Equal(t, exitUsage, res.status)
			assert.Empty(t, res.stdout)
			assert.Equal(t, tt.wantStderr, res.stderr)
		})
	}
}

func TestRunWithoutConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	dir := t.TempDir()

	// Act
	res := runFrz(t, "-C", dir, "--json", "plan")

	// Assert
	assert.Equal(t, exitFailure, res.status)
	assert.Empty(t, res.stdout, "a failure prints nothing on stdout")
	assert.Equal(t, "frz: find .changes/freigabezeug.yaml: none in "+dir+" or any parent directory\n", res.stderr)
}
