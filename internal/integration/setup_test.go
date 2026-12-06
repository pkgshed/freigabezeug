//go:build integration

package integration

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetupOnboardsAWandelzeugProject(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newBareProject(t)
	p.withWlzStandIn()
	p.initEngine("{}")
	p.write(".changes/wandelzeug.yaml", "# Marks a project of wandelzeug, whose wlz the fake stands in for.\n")
	p.addChange("added-the-thing", "minor", "Added the thing.")

	// Act
	setup := p.frz("setup")
	p.commitAll("set up the release tooling")
	plan := p.frz("--json", "plan")

	// Assert
	require.Equal(t, exitSuccess, setup.code, setup.stderr)
	assert.Contains(t, setup.stdout, "because .changes/wandelzeug.yaml exists")
	assert.Contains(t, p.read(".changes/freigabezeug.yaml"), "  name: wandelzeug\n")
	require.Equal(t, exitSuccess, plan.code, plan.stderr)
	assert.Equal(t, new("0.1.0"), decode[planJSON](t, plan).Plan.Version)
}

func TestSetupWithoutWandelzeugNeedsATerminal(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newBareProject(t)

	// Act
	res := p.frz("setup")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Contains(t, res.stderr, "no terminal to ask on")
	assert.NoFileExists(t, filepath.Join(p.dir, ".changes", "freigabezeug.yaml"))
}
