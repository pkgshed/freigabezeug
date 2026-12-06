package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// writeConfig writes the configuration fixture name into a new project root
// and returns the root.
func writeConfig(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".changes"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, config.RelativePath), data, 0o600))

	return root
}

func TestReadValid(t *testing.T) {
	t.Parallel()

	commands := contract.OperationCommands{
		Plan: []string{"wlz", "next", "{{bump}}", "--json"},
		Write: []string{
			"wlz", "batch", "{{bump}}",
			"--expect-state", "{{state}}", "--expect-version", "{{version}}", "--json",
		},
		Latest: []string{"wlz", "latest", "--json"},
		Notes:  []string{"wlz", "notes", "{{version}}", "--format", "{{format}}"},
		Check:  []string{"wlz", "check", "--since", "{{since}}"},
	}
	operations, err := contract.NewOperations(commands)
	require.NoError(t, err)

	commands.Inputs = contract.InputArguments{
		Date:  []string{"--date", "{{date}}"},
		Force: []string{"--force"},
	}
	operationsWithInputs, err := contract.NewOperations(commands)
	require.NoError(t, err)

	tests := []struct {
		fixture       string
		wantEngine    config.EngineSpec
		wantHasCheck  bool
		wantIsDefault bool
	}{
		{
			fixture:       "minimal.yaml",
			wantEngine:    config.NamedEngine{Name: config.EngineWandelzeug},
			wantIsDefault: true,
		},
		{
			fixture:      "semverkzeug.yaml",
			wantEngine:   config.NamedEngine{Name: config.EngineWandelzeug},
			wantHasCheck: true,
		},
		{
			fixture:    "git-cliff.yaml",
			wantEngine: config.NamedEngine{Name: config.EngineGitCliff},
		},
		{
			fixture: "command-with-arguments.yaml",
			wantEngine: config.CommandEngine{
				Command: []string{"go", "run", "github.com/pkgshed/wandelzeug/cmd/wlz@latest"},
			},
		},
		{
			fixture:    "operations.yaml",
			wantEngine: config.OperationsEngine{Operations: operations},
		},
		{
			fixture:    "operations-with-inputs.yaml",
			wantEngine: config.OperationsEngine{Operations: operationsWithInputs},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			root := writeConfig(t, tt.fixture)

			// Act
			cfg, err := config.Read(root)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, root, cfg.Root)
			assert.Equal(t, filepath.Join(root, ".changes", "freigabezeug.yaml"), cfg.Path)
			assert.Equal(t, tt.wantEngine, cfg.Engine)
			assert.Equal(t, tt.wantHasCheck, cfg.TagHelper.HasCheck())
			if tt.wantIsDefault {
				assert.Equal(t, taghelper.Default(), cfg.TagHelper)
			}
		})
	}
}

func TestReadInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		wantErr string
	}{
		{fixture: "empty.yaml", wantErr: "the file is empty, want at least engine"},
		{fixture: "no-engine.yaml", wantErr: "engine is required"},
		{fixture: "both-engines.yaml", wantErr: "engine needs exactly one of name, command, and operations"},
		{fixture: "neither-engine.yaml", wantErr: "engine needs exactly one of name, command, and operations"},
		{
			fixture: "unknown-name.yaml",
			wantErr: `engine.name: unknown engine "changie", want one of wandelzeug, git-cliff`,
		},
		{
			fixture: "operations-without-check.yaml",
			wantErr: "engine.operations.check: want a program and its arguments",
		},
		{
			fixture: "operations-unknown-value.yaml",
			wantErr: "engine.operations.plan: unknown value version, want one of bump, root",
		},
		{fixture: "operations-unknown-key.yaml", wantErr: "field release not found"},
		{
			fixture: "operations-empty-input.yaml",
			wantErr: "engine.operations.inputs.force: want the arguments that pass the input",
		},
		{fixture: "operations-unknown-input.yaml", wantErr: "field prerelease not found"},
		{
			fixture: "operations-input-unknown-value.yaml",
			wantErr: "engine.operations.inputs.date: unknown value version, want one of date, root",
		},
		{fixture: "replacement-without-replace.yaml", wantErr: "replacements[0].replace is required"},
		{
			fixture: "replacement-outside-root.yaml",
			wantErr: `replacements[0].path: want a relative path inside the project root, ` +
				`got "../package.json"`,
		},
		{fixture: "replacement-unknown-value.yaml", wantErr: "replacements[0].replace: unknown value commit"},
		{fixture: "empty-command.yaml", wantErr: "engine.command needs a program"},
		{fixture: "command-string.yaml", wantErr: "cannot construct !!str `wlz` into []string"},
		{fixture: "unknown-key.yaml", wantErr: "field tagHelpers not found"},
		{fixture: "duplicate-key.yaml", wantErr: `mapping key "engine" already defined`},
		{fixture: "two-documents.yaml", wantErr: "expected single document, found multiple"},
		{fixture: "tag-helper-without-create.yaml", wantErr: "tag helper: create is required"},
		{fixture: "commit-in-check.yaml", wantErr: "tag helper check: unknown value commit"},
		{fixture: "hook-without-command.yaml", wantErr: "hooks.afterWrite[1].command is required"},
		{
			fixture: "hook-empty-command.yaml",
			wantErr: "hooks.beforeWrite[0].command: want a program and its arguments",
		},
		{fixture: "hook-unknown-name.yaml", wantErr: "field afterTag not found"},
		{fixture: "hook-unknown-key.yaml", wantErr: "field run not found"},
		{fixture: "hook-command-list.yaml", wantErr: "cannot construct !!seq into config.hookFile"},
		{fixture: "hook-unknown-value.yaml", wantErr: "hooks.afterWrite[0].command: unknown value commit"},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			root := writeConfig(t, tt.fixture)

			// Act
			_, err := config.Read(root)

			// Assert
			target, ok := errors.AsType[*config.InvalidError](err)
			require.True(t, ok, "want an InvalidError, got %#v", err)
			assert.Equal(t, filepath.Join(root, config.RelativePath), target.Path)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestUnknownEngineIsTyped(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "unknown-name.yaml")

	// Act
	_, err := config.Read(root)

	// Assert
	target, ok := errors.AsType[*config.UnknownEngineError](err)
	require.True(t, ok, "want an UnknownEngineError, got %#v", err)
	assert.Equal(t, &config.UnknownEngineError{Name: "changie", Known: config.KnownEngines()}, target)
}

func TestFindWalksUp(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "minimal.yaml")
	nested := filepath.Join(root, "cmd", "tool")
	require.NoError(t, os.MkdirAll(nested, 0o750))

	// Act
	got, err := config.Find(nested)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, root, got)
}

func TestFindStopsAtTheClosestProject(t *testing.T) {
	t.Parallel()

	// Arrange
	outer := writeConfig(t, "minimal.yaml")
	inner := filepath.Join(outer, "mod")
	require.NoError(t, os.MkdirAll(filepath.Join(inner, ".changes"), 0o750))
	innerConfig := filepath.Join(inner, config.RelativePath)
	require.NoError(t, os.WriteFile(innerConfig, []byte("engine: {command: [wlz]}\n"), 0o600))

	// Act
	got, err := config.Find(inner)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, inner, got)
}

func TestFindNamesTheExpectedPath(t *testing.T) {
	t.Parallel()

	// Arrange
	start := t.TempDir()

	// Act
	_, err := config.Find(start)

	// Assert
	assert.Equal(t, &config.NotFoundError{Start: start}, err)
	assert.EqualError(t, err, "find .changes/freigabezeug.yaml: none in "+start+" or any parent directory")
}

func TestFindIgnoresADirectoryOfTheSameName(t *testing.T) {
	t.Parallel()

	// Arrange
	start := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(start, config.RelativePath), 0o750))

	// Act
	_, err := config.Find(start)

	// Assert
	assert.Equal(t, &config.NotFoundError{Start: start}, err)
}

func TestReadReplacements(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "replacements.yaml")

	// Act
	cfg, err := config.Read(root)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"package.json", "Cargo.toml"}, cfg.Replacements.Paths())
}

func TestReadWithoutReplacements(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "minimal.yaml")

	// Act
	cfg, err := config.Read(root)

	// Assert
	require.NoError(t, err)
	assert.Empty(t, cfg.Replacements.Paths())
}

func TestReadHooks(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "hooks.yaml")
	want, err := hooks.New(
		[]hooks.Entry{{Command: []string{"just", "ci"}}},
		[]hooks.Entry{
			{Command: []string{"npm", "install", "--package-lock-only"}},
			{Command: []string{"./scripts/update-docs", "{{version}}", "{{date}}"}},
		},
	)
	require.NoError(t, err)

	// Act
	cfg, err := config.Read(root)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, want, cfg.Hooks)
}

func TestReadWithoutHooks(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "minimal.yaml")

	// Act
	cfg, err := config.Read(root)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, hooks.Set{}, cfg.Hooks)
}
