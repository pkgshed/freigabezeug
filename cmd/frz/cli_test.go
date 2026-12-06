package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/pkgshed/grundzeug/cli"
	"github.com/stretchr/testify/assert"
)

func TestRunVersion(t *testing.T) {
	t.Parallel()

	// Act
	res := runFrz(t, "prepare", "--version")

	// Assert
	assert.Equal(t, cli.ExitSuccess, res.status, "the version prints before kong checks the required flags")
	assert.Equal(t, cli.Version(version)+"\n", res.stdout)
	assert.Empty(t, res.stderr)
}

func TestRunHelp(t *testing.T) {
	t.Parallel()

	// Act
	res := runFrz(t, "--help")

	// Assert
	assert.Equal(t, cli.ExitSuccess, res.status)
	assert.Contains(t, res.stdout, "Usage\n    frz <command> [flags]")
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
			wantStderr: "frz: error: missing command\n  help: run \"frz --help\" for usage\n",
		},
		{
			name:       "an unknown command",
			args:       []string{"publish"},
			wantStderr: "frz: error: unexpected argument publish\n  help: run \"frz --help\" for usage\n",
		},
		{
			name: "an invalid bump",
			args: []string{"plan", "huge"},
			wantStderr: "frz: error: plan: [<bump>]: invalid bump \"huge\": want major, minor, or patch\n" +
				"  help: run \"frz --help\" for usage\n",
		},
		{
			name: "a reference that passes for an option",
			args: []string{"check", "--since=--all"},
			wantStderr: "frz: error: check: --since: expected a git revision that doesn't start with -, " +
				"but got \"--all\"\n" +
				"  help: run \"frz --help\" for usage\n",
		},
		{
			name: "a date that is no calendar date",
			args: []string{"plan", "--date", "2026-02-30"},
			wantStderr: "frz: error: plan: --date: invalid date \"2026-02-30\": want YYYY-MM-DD\n" +
				"  help: run \"frz --help\" for usage\n",
		},
		{
			name: "prepare without a plan",
			args: []string{"prepare"},
			wantStderr: "frz: error: prepare: missing flags: --plan=FILE\n" +
				"  help: run \"frz --help\" for usage\n",
		},
		{
			name: "the reserved engine command",
			args: []string{"engine", "next", "--json"},
			wantStderr: "frz: error: engine: \"frz engine\" is reserved for exposing builtin engines " +
				"through the engine contract and isn't available yet\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			res := runFrz(t, tt.args...)

			// Assert
			assert.Equal(t, cli.ExitUsage, res.status)
			assert.Empty(t, res.stdout)
			assert.Equal(t, tt.wantStderr, res.stderr)
		})
	}
}

func TestParseFailureReportsAUsageError(t *testing.T) {
	t.Parallel()

	// Arrange
	fromParser := errors.New("unexpected argument publish")
	fromValidate := cli.Usagef("--out and --json exclude each other")
	// kong puts the path of the command in front of the error of a
	// Validate method, which the component of the message names already.
	withPath := fmt.Errorf("plan: %w", fromValidate)

	// Act
	parserFailure := parseFailure(fromParser)
	validateFailure := parseFailure(withPath)

	// Assert
	assert.Equal(t, &cli.UsageError{Err: fromParser}, parserFailure)
	assert.Same(t, fromValidate, validateFailure, "the error of Validate is reported without the path")
}

func TestRunWithoutConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	dir := t.TempDir()

	// Act
	res := runFrz(t, "-C", dir, "--json", "plan")

	// Assert
	assert.Equal(t, cli.ExitFailure, res.status)
	assert.Empty(t, res.stdout, "a failure prints nothing on stdout")
	want := "frz: error: plan: find .changes/freigabezeug.yaml: none in " + dir + " or any parent directory\n" +
		"  help: create one with \"frz setup\"\n"
	assert.Equal(t, want, res.stderr)
}

func TestRunHelpCommand(t *testing.T) {
	t.Parallel()

	// Act
	viaCommand := runFrz(t, "help", "plan")
	viaFlag := runFrz(t, "plan", "--help")

	// Assert
	assert.Equal(t, cli.ExitSuccess, viaCommand.status, viaCommand.stderr)
	assert.Equal(t, viaFlag.stdout, viaCommand.stdout, "help COMMAND shows what COMMAND --help shows")
	assert.Contains(t, viaCommand.stdout, "Asks the engine for the next release")
}
