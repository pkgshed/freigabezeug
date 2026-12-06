//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newReleasableProject creates a project with the frz configuration from
// configName and a change to release.
func newReleasableProject(t *testing.T, configName string) *project {
	t.Helper()

	p := newProject(t, configName)
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("add a change")

	return p
}

func TestReleaseDryRunChangesNothingAndRunsNoHook(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hooks.yaml")
	head := p.head()

	// Act
	res := p.frz("release", "--dry-run")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Contains(t, res.stdout, "planned 0.1.0 with tag v0.1.0")
	assert.Contains(t, res.stdout, "checked the replacements in VERSION\n")
	assert.Contains(t, res.stdout, "  6. tag the commit as v0.1.0 through the tag helper\n")
	assert.Empty(t, res.stderr, "no hook announced a command")
	assert.False(t, p.exists(".git/frz-hooks.log"), "no hook ran")
	assert.Empty(t, p.status(), "nothing was written")
	assert.Equal(t, head, p.head(), "nothing was committed")
	assert.Empty(t, p.tagCommit("v0.1.0"), "nothing was tagged")
}

func TestReleaseDryRunPrintsThePlanDocumentAsJSON(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReleasableProject(t, "default.yaml")
	plan := p.frz("--json", "plan", "minor")
	require.Equal(t, exitSuccess, plan.code, plan.stderr)

	// Act
	res := p.frz("--json", "release", "--dry-run", "minor")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Equal(t, plan.stdout, res.stdout)
}

func TestReleaseDryRunRunsTheCheckOfTheTagHelper(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReleasableProject(t, "failing-check.yaml")

	// Act
	res := p.frz("release", "--dry-run")

	// Assert
	assert.Equal(t, exitTagHelper, res.code, res.stderr)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr, "tag helper check: exit status 1: false 0.1.0")
	assert.Empty(t, p.status())
}

func TestReleaseDryRunRefusesAnExistingTag(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReleasableProject(t, "default.yaml")
	p.run("git", "tag", "v0.1.0")

	// Act
	res := p.frz("release", "--dry-run")

	// Assert
	assert.Equal(t, exitTagConflict, res.code, res.stderr)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr,
		"frz: error: release: the tag v0.1.0 of the planned release exists already, on commit ")
}

func TestReleaseDryRunRefusesADirtyWorkingTree(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReleasableProject(t, "default.yaml")
	p.write("notes.txt", "draft\n")

	// Act
	res := p.frz("release", "--dry-run")

	// Assert
	assert.Equal(t, exitWorktree, res.code, res.stderr)
	assert.Empty(t, res.stdout)
	wantFirst := "frz: error: release: the working tree has changes\n"
	assert.True(t, strings.HasPrefix(res.stderr, wantFirst), res.stderr)
	assert.Contains(t, res.stderr, "  notes.txt: untracked\n")
}

func TestReleaseDryRunWithNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")

	// Act
	res := p.frz("release", "--dry-run")

	// Assert
	assert.Equal(t, exitNothingToRelease, res.code, res.stderr)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr, "frz: error: release: nothing to release")
}
