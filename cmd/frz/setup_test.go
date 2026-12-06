package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/pkgshed/grundzeug/prompts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/config"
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
		wandelzeugConfig := filepath.Join(root, ".changes", "wandelzeug.yaml")
		require.NoError(t, os.WriteFile(wandelzeugConfig, []byte("{}\n"), 0o600))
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
	require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, wandelzeug, cfg.Engine)
	assert.Equal(t, taghelper.Default(), cfg.TagHelper, "without a terminal, the default tag helper applies")
	assert.Empty(t, asker.asked, "nothing to ask without a terminal")
	assert.Contains(t, res.stdout, "├─ engine wandelzeug, because .changes/wandelzeug.yaml exists\n")
	assert.NotContains(t, res.stderr, "wlz init")
}

func TestSetupAsksOnlyForTheTagHelperWithWandelzeug(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, true)
	asker := &scriptedAsker{interactive: true, choices: []int{1}}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{tagHelperQuestion}, asker.asked)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.True(t, cfg.TagHelper.HasCheck(), "the semverkzeug preset has a check")
	assert.Contains(t, res.stdout, "└─ tag helper semverkzeug\n")
}

func TestSetupAsksForTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	asker := &scriptedAsker{interactive: true, choices: []int{engineWandelzeug, 0}}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{engineQuestion, tagHelperQuestion}, asker.asked)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, wandelzeug, cfg.Engine)
	assert.Contains(t, res.stderr, `frz: note: setup: run "wlz init" to set up wandelzeug and the changelog`)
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
	require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
	assert.Equal(t, []string{engineQuestion, commandQuestion, tagHelperQuestion}, asker.asked)
	path := filepath.Join(root, ".changes", "freigabezeug.yaml")
	want := `{"path":"` + path + `","engine":{"command":["go","run","./cmd/wlz"]},` +
		`"detected":false,"tagHelper":"git"}` + "\n"
	assert.Equal(t, want, res.stdout)
}

func TestSetupNeedsATerminalWithoutWandelzeug(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)

	// Act
	res := runFrz(t, "-C", root, "setup")

	// Assert
	assert.Equal(t, cliapp.ExitFailure, res.status)
	assert.Contains(t, res.stderr, "setup asks which engine to use, but there is no terminal to ask on")
	assert.Contains(t, res.stderr, `help: run "frz setup" in a terminal`)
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
	assert.Equal(t, cliapp.ExitFailure, res.status)
	want := "frz: error: setup: " + path + " exists already\n" +
		"  help: edit the configuration, or remove it to set up again\n"
	assert.Equal(t, want, res.stderr)
	assert.Empty(t, asker.asked, "setup refuses before it asks")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "engine: {command: [mine]}\n", string(content))
}

func TestSetupCancelled(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	asker := &scriptedAsker{interactive: true, err: prompts.ErrCancelled}

	// Act
	res := runFrzAsking(t, asker, "-C", root, "setup")

	// Assert
	assert.Equal(t, cliapp.ExitFailure, res.status)
	assert.Equal(t, "frz: error: setup: cancelled, nothing written\n", res.stderr)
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
