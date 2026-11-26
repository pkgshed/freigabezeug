package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/config"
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

	tests := []struct {
		fixture       string
		wantCommand   []string
		wantHasCheck  bool
		wantIsDefault bool
	}{
		{
			fixture:       "minimal.yaml",
			wantCommand:   []string{"wlz"},
			wantIsDefault: true,
		},
		{
			fixture:      "semverkzeug.yaml",
			wantCommand:  []string{"wlz"},
			wantHasCheck: true,
		},
		{
			fixture:     "command-with-arguments.yaml",
			wantCommand: []string{"go", "run", "github.com/pkgshed/wandelzeug/cmd/wlz@latest"},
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
			assert.Equal(t, tt.wantCommand, cfg.Engine.Command)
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
		{fixture: "both-engines.yaml", wantErr: "engine needs exactly one of command and builtin"},
		{fixture: "neither-engine.yaml", wantErr: "engine needs exactly one of command and builtin"},
		{fixture: "empty-command.yaml", wantErr: "engine.command needs a program"},
		{fixture: "command-string.yaml", wantErr: "cannot construct !!str `wlz` into []string"},
		{fixture: "unknown-key.yaml", wantErr: "field tagHelpers not found"},
		{fixture: "duplicate-key.yaml", wantErr: `mapping key "engine" already defined`},
		{fixture: "two-documents.yaml", wantErr: "expected single document, found multiple"},
		{fixture: "tag-helper-without-create.yaml", wantErr: "tag helper: create is required"},
		{fixture: "commit-in-check.yaml", wantErr: "tag helper check: unknown value commit"},
		{fixture: "builtin.yaml", wantErr: `engine.builtin "git-cliff" is not available`},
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

func TestBuiltinIsTyped(t *testing.T) {
	t.Parallel()

	// Arrange
	root := writeConfig(t, "builtin.yaml")

	// Act
	_, err := config.Read(root)

	// Assert
	target, ok := errors.AsType[*config.BuiltinUnavailableError](err)
	require.True(t, ok, "want a BuiltinUnavailableError, got %#v", err)
	assert.Equal(t, "git-cliff", target.Name)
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
	require.NoError(t, os.WriteFile(filepath.Join(inner, config.RelativePath), []byte("engine: {command: [wlz]}\n"), 0o600))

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
