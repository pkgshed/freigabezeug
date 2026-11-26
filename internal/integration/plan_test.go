//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/cli"
)

func TestPlanWithNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")

	// Act
	res := p.frz("--json", "plan")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	plan := decode[planJSON](t, res)
	assert.Equal(t, "freigabezeug.plan/1", plan.Format)
	assert.Nil(t, plan.Plan.Version)
	assert.Nil(t, plan.Plan.Tag)
	assert.Nil(t, plan.Plan.Bump)
	assert.NotEmpty(t, plan.Plan.State)
}

func TestPlanShowsTheNextRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("--json", "plan", "major")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	plan := decode[planJSON](t, res)
	assert.Equal(t, new("major"), plan.Override)
	assert.Equal(t, new("1.0.0"), plan.Plan.Version)
	assert.Equal(t, new("v1.0.0"), plan.Plan.Tag)
	assert.Equal(t, new("major"), plan.Plan.Bump)
	assert.Nil(t, plan.Plan.PreviousVersion)
	assert.Empty(t, p.status(), "plan writes nothing")
}

func TestPlanIsDeterministic(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := filepath.Join(t.TempDir(), "plan.json")

	// Act
	first := p.frz("--json", "plan", "--out", planFile)
	second := p.frz("--json", "plan")
	firstText := p.frz("plan")
	secondText := p.frz("plan")

	// Assert
	require.Equal(t, cli.ExitSuccess, first.code, first.stderr)
	assert.Equal(t, first.stdout, second.stdout)
	assert.Equal(t, firstText.stdout, secondText.stdout)
	stored, err := os.ReadFile(planFile)
	require.NoError(t, err)
	assert.Equal(t, first.stdout, string(stored), "the plan file holds what plan --json prints")
}

func TestPlanBelowTheFloor(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("--json", "plan", "patch")

	// Assert
	assert.Equal(t, cli.ExitBelowFloor, res.code, res.stderr)
	assert.Empty(t, res.stdout, "a failure prints nothing on stdout")
	assert.Contains(t, res.stderr, "bump patch is below the bump that the unreleased changes need")
}

func TestDirectoryFlagResolvesPathsInTheDirectory(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	elsewhere := newBareProject(t)
	require.NoError(t, os.MkdirAll(filepath.Join(p.dir, ".git", "frz"), 0o750))

	// Act
	res := elsewhere.frz("-C", p.dir, "plan", "--out", ".git/frz/plan.json")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	assert.Contains(t, p.read(".git/frz/plan.json"), `"version":"0.1.0"`)
}

func TestMissingConfiguration(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newBareProject(t)
	p.run("wlz", "init")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, cli.ExitFailure, res.code)
	assert.Contains(t, res.stderr, "find .changes/freigabezeug.yaml: none in "+p.dir+" or any parent directory")
}
