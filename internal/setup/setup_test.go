package setup_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/setup"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

var wandelzeug = config.NamedEngine{Name: config.EngineWandelzeug}

func TestRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		golden  string
		choices setup.Choices
	}{
		{
			golden:  "wlz-git.yaml",
			choices: setup.Choices{Engine: wandelzeug, TagHelper: taghelper.GitPreset()},
		},
		{
			golden:  "wlz-semverkzeug.yaml",
			choices: setup.Choices{Engine: wandelzeug, TagHelper: taghelper.SemverkzeugPreset()},
		},
		{
			golden: "custom-command.yaml",
			choices: setup.Choices{
				Engine: config.CommandEngine{
					Command: []string{"./tools/my engine", `say "hi"`, "{{tag}}", "#not-a-comment"},
				},
				TagHelper: taghelper.GitPreset(),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Act
			got, err := setup.Render(tt.choices)

			// Assert
			require.NoError(t, err)
			golden.AssertBytes(t, got, tt.golden)
			parsed, err := config.Parse(got)
			require.NoError(t, err)
			assert.Equal(t, tt.choices.Engine, parsed.Engine)
			assert.Equal(t, tt.choices.TagHelper.Check != nil, parsed.TagHelper.HasCheck())
		})
	}
}

func TestRenderRejectsAnEmptyCommand(t *testing.T) {
	t.Parallel()

	// Act
	_, err := setup.Render(setup.Choices{
		Engine:    config.CommandEngine{Command: nil},
		TagHelper: taghelper.GitPreset(),
	})

	// Assert
	assert.ErrorContains(t, err, "render configuration")
}

func TestRenderLeavesOperationsToTheUser(t *testing.T) {
	t.Parallel()

	// Arrange
	spec := config.OperationsEngine{}

	// Act
	_, err := setup.Render(setup.Choices{Engine: spec, TagHelper: taghelper.GitPreset()})

	// Assert
	assert.Equal(t, &setup.UnsupportedEngineError{Spec: spec}, err)
}

func TestWriteCreatesTheChangesDirectory(t *testing.T) {
	t.Parallel()

	// Arrange
	root := t.TempDir()
	choices := setup.Choices{Engine: wandelzeug, TagHelper: taghelper.GitPreset()}

	// Act
	path, err := setup.Write(root, choices)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, ".changes", "freigabezeug.yaml"), path)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, wandelzeug, cfg.Engine)
}

func TestWriteNeverReplacesAConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	root := t.TempDir()
	path := filepath.Join(root, ".changes", "freigabezeug.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("engine: {command: [mine]}\n"), 0o600))
	choices := setup.Choices{Engine: wandelzeug, TagHelper: taghelper.GitPreset()}

	// Act
	refuseErr := setup.RefuseExisting(root)
	_, writeErr := setup.Write(root, choices)

	// Assert
	assert.Equal(t, &setup.ExistsError{Path: path}, refuseErr)
	assert.Equal(t, &setup.ExistsError{Path: path}, writeErr)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "engine: {command: [mine]}\n", string(content))
}

func TestUsesWandelzeug(t *testing.T) {
	t.Parallel()

	// Arrange
	with := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(with, ".changes"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(with, ".changes", "wandelzeug.yaml"), []byte("{}\n"), 0o600))
	without := t.TempDir()
	directory := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(directory, ".changes", "wandelzeug.yaml"), 0o750))

	tests := []struct {
		name string
		root string
		want bool
	}{
		{name: "with a configuration of wandelzeug", root: with, want: true},
		{name: "without one", root: without, want: false},
		{name: "with a directory of that name", root: directory, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got, err := setup.UsesWandelzeug(tt.root)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExistsErrorIsTyped(t *testing.T) {
	t.Parallel()

	// Arrange
	err := error(&setup.ExistsError{Path: "/project/.changes/freigabezeug.yaml"})

	// Act
	target, ok := errors.AsType[*setup.ExistsError](err)

	// Assert
	require.True(t, ok)
	assert.EqualError(t, target, "setup: /project/.changes/freigabezeug.yaml exists already")
	assert.Equal(t, "edit the configuration, or remove it to set up again", target.Help())
}
