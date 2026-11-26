package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/prompts"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

const (
	engineQuestion    = "Which changelog engine does this project use?"
	commandQuestion   = "Command line of the engine, split at spaces"
	tagHelperQuestion = "How do releases get tagged?"
)

// newRoot creates a project root, with a configuration of wandelzeug when
// withWandelzeug is true.
func newRoot(t *testing.T, withWandelzeug bool) string {
	t.Helper()

	root := t.TempDir()
	if withWandelzeug {
		require.NoError(t, os.MkdirAll(filepath.Join(root, ".changes"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, ".changes", "wandelzeug.yaml"), []byte("{}\n"), 0o600))
	}

	return root
}

func TestSetupPicksWandelzeugFromItsConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, true)
	asker := &scriptedAsker{}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	require.Equal(t, exitSuccess, res.status, res.stderr)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"wlz"}, cfg.Engine.Command)
	assert.Equal(t, taghelper.Default(), cfg.TagHelper, "without a terminal, the default tag helper applies")
	assert.Empty(t, asker.asked, "nothing to ask without a terminal")
	assert.Contains(t, res.stdout, "Engine:     wlz, because .changes/wandelzeug.yaml exists\n")
	assert.NotContains(t, res.stdout, "wlz init")
}

func TestSetupAsksOnlyForTheTagHelperWithWandelzeug(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, true)
	asker := &scriptedAsker{interactive: true, choices: []int{1}}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	require.Equal(t, exitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{tagHelperQuestion}, asker.asked)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.True(t, cfg.TagHelper.HasCheck(), "the semverkzeug preset has a check")
	assert.Contains(t, res.stdout, "Tag helper: semverkzeug\n")
}

func TestSetupAsksForTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	asker := &scriptedAsker{interactive: true, choices: []int{engineWandelzeug, 0}}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	require.Equal(t, exitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{engineQuestion, tagHelperQuestion}, asker.asked)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"wlz"}, cfg.Engine.Command)
	assert.Contains(t, res.stdout, `Run "wlz init" to set up wandelzeug and the changelog.`)
}

func TestSetupTakesACustomEngineCommand(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	asker := &scriptedAsker{
		interactive: true,
		choices:     []int{engineCustom, 0},
		texts:       []string{"  go run ./cmd/wlz  "},
	}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "--json", "setup")

	// Assert
	require.Equal(t, exitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{engineQuestion, commandQuestion, tagHelperQuestion}, asker.asked)
	path := filepath.Join(root, ".changes", "freigabezeug.yaml")
	want := `{"path":"` + path + `","command":["go","run","./cmd/wlz"],"detected":false,"tagHelper":"git"}` + "\n"
	assert.Equal(t, want, res.stdout)
}

func TestSetupNeedsATerminalWithoutWandelzeug(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)

	// Act
	res := runFrz(t, "-C", root, "setup")

	// Assert
	assert.Equal(t, exitFailure, res.status)
	assert.Contains(t, res.stderr, "setup asks which engine to use, but stdin and stderr are no terminal to ask on")
	assert.NoFileExists(t, filepath.Join(root, ".changes", "freigabezeug.yaml"))
}

func TestSetupRefusesAnExistingConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, true)
	path := filepath.Join(root, ".changes", "freigabezeug.yaml")
	require.NoError(t, os.WriteFile(path, []byte("engine: {command: [mine]}\n"), 0o600))
	asker := &scriptedAsker{interactive: true}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	assert.Equal(t, exitFailure, res.status)
	assert.Equal(t, "frz: setup: "+path+" exists already, so setup changes nothing\n", res.stderr)
	assert.Empty(t, asker.asked, "setup refuses before it asks")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "engine: {command: [mine]}\n", string(content))
}

func TestSetupCancelled(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	asker := &scriptedAsker{interactive: true, err: &prompts.CancelledError{}}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	assert.Equal(t, exitFailure, res.status)
	assert.Equal(t, "frz: setup: cancelled, so nothing changed\n", res.stderr)
	assert.NoDirExists(t, filepath.Join(root, ".changes"))
}

func TestValidateCommandLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line    string
		wantErr error
	}{
		{line: "wlz", wantErr: nil},
		{line: "go run ./cmd/wlz", wantErr: nil},
		{line: "", wantErr: errEmptyCommand},
		{line: "   ", wantErr: errEmptyCommand},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			// Act
			err := validateCommandLine(tt.line)

			// Assert
			assert.Equal(t, tt.wantErr, err)
		})
	}
}

func TestSetupText(t *testing.T) {
	t.Parallel()

	const path = "/project/.changes/freigabezeug.yaml"

	tests := []struct {
		golden string
		engine engineChoice
		preset taghelper.PresetName
	}{
		{
			golden: "setup-detected.txt",
			engine: engineChoice{command: []string{"wlz"}, detected: true},
			preset: taghelper.PresetGit,
		},
		{
			golden: "setup-needs-init.txt",
			engine: engineChoice{command: []string{"wlz"}, needsInit: true},
			preset: taghelper.PresetSemverkzeug,
		},
		{
			golden: "setup-custom.txt",
			engine: engineChoice{command: []string{"./tools/my engine", "--fast"}},
			preset: taghelper.PresetGit,
		},
	}

	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Act
			got := setupText(path, tt.engine, tt.preset)

			// Assert
			golden.Assert(t, got, tt.golden)
		})
	}
}
