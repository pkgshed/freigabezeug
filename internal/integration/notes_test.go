//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newReleasedProject creates a project whose engine released 0.1.0.
func newReleasedProject(t *testing.T) *project {
	t.Helper()

	p := newReleasableProject(t, "default.yaml")
	res := p.frz("release")
	require.Equal(t, exitSuccess, res.code, res.stderr)

	return p
}

func TestNotesPassTheNotesOfTheEngineThrough(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReleasedProject(t)

	// Act
	latest := p.frz("notes")
	tag := p.frz("notes", "0.1.0", "--format", "tag")
	asJSON := p.frz("--json", "notes", "0.1.0")

	// Assert
	require.Equal(t, exitSuccess, latest.code, latest.stderr)
	assert.Equal(t, p.run(fakeEngine(), "notes", "0.1.0", "--format", "markdown")+"\n", latest.stdout,
		"without a version, the notes of the latest release, unchanged")
	require.Equal(t, exitSuccess, tag.code, tag.stderr)
	assert.Equal(t, "release v0.1.0\n\n- Added the thing.\n", tag.stdout)
	require.Equal(t, exitSuccess, asJSON.code, asJSON.stderr)
	wantJSON := `{"version":"0.1.0","format":"markdown",` +
		`"notes":"## 0.1.0 (2030-01-02)\n\n- Added the thing.\n"}`
	assert.JSONEq(t, wantJSON, asJSON.stdout)
}

func TestNotesOfAVersionWithoutNotes(t *testing.T) {
	t.Parallel()

	// Arrange
	released := newReleasedProject(t)
	empty := newProject(t, "default.yaml")

	// Act
	unknown := released.frz("notes", "9.9.9")
	none := empty.frz("notes")

	// Assert
	assert.Equal(t, exitUnknownVersion, unknown.code, unknown.stderr)
	assert.Empty(t, unknown.stdout)
	assert.Contains(t, unknown.stderr, "frz: error: engine: notes: no notes for version 9.9.9\n")
	assert.Equal(t, exitFailure, none.code, none.stderr)
	assert.Contains(t, none.stderr, "frz: error: notes: the engine has no release yet\n")
}
