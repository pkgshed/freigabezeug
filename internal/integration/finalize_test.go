//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/cli"
)

// preparedAndCommitted plans and prepares a release, then commits it by hand,
// as a bot does when it merges a release branch.
func preparedAndCommitted(t *testing.T, p *project) {
	t.Helper()

	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p)
	res := p.frz("prepare", "--plan", planFile)
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	p.commitAll("release 0.1.0")
}

func TestFinalizeTagsTheReleaseCommit(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	preparedAndCommitted(t, p)

	// Act
	res := p.frz("--json", "finalize")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	head := p.head()
	assert.Equal(t, finalizedJSON{Version: "0.1.0", Tag: "v0.1.0", Commit: head, Created: true}, decode[finalizedJSON](t, res))
	assert.Equal(t, head, p.tagCommit("v0.1.0"))
}

func TestFinalizeIsIdempotent(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	preparedAndCommitted(t, p)
	first := p.frz("finalize")
	require.Equal(t, cli.ExitSuccess, first.code, first.stderr)
	tagObject := p.run("git", "rev-parse", "v0.1.0")

	// Act
	res := p.frz("--json", "finalize", "--commit", "HEAD")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	assert.False(t, decode[finalizedJSON](t, res).Created)
	assert.Equal(t, tagObject, p.run("git", "rev-parse", "v0.1.0"), "the tag stays as it was")
}

func TestFinalizeRefusesATagOnAnotherCommit(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	preparedAndCommitted(t, p)
	first := p.frz("finalize")
	require.Equal(t, cli.ExitSuccess, first.code, first.stderr)
	released := p.head()
	p.write("README.md", "after the release\n")
	p.commitAll("work after the release")

	// Act
	res := p.frz("finalize")

	// Assert
	assert.Equal(t, cli.ExitTagConflict, res.code, res.stderr)
	assert.Contains(t, res.stderr, "tag v0.1.0 of the latest release 0.1.0 is on commit "+released)
}

func TestFinalizeRefusesACommitThatIsNotCheckedOut(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	preparedAndCommitted(t, p)
	p.write("README.md", "after the release\n")
	p.commitAll("work after the release")

	// Act
	res := p.frz("finalize", "--commit", "HEAD~1")

	// Assert
	assert.Equal(t, cli.ExitWorktree, res.code, res.stderr)
	assert.Contains(t, res.stderr, "check out the release commit first")
	assert.Empty(t, p.tagCommit("v0.1.0"))
}

func TestFinalizeRefusesADirtyWorkingTree(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	preparedAndCommitted(t, p)
	p.write("CHANGELOG.md", "edited\n")

	// Act
	res := p.frz("finalize")

	// Assert
	assert.Equal(t, cli.ExitWorktree, res.code, res.stderr)
	assert.Contains(t, res.stderr, "the working tree has to match the release commit")
	assert.Empty(t, p.tagCommit("v0.1.0"))
}

// newBaselineProject creates a project whose changelog predates wandelzeug,
// with 1.0.0 as its baseline.
func newBaselineProject(t *testing.T, configName string) *project {
	t.Helper()

	p := newBareProject(t)
	p.write("CHANGELOG.md", "# Changelog\n\n## [1.0.0] - 2025-01-02\n\n### Added\n\n- The first thing.\n")
	p.run("wlz", "init", "--baseline", "1.0.0")
	p.useConfig(configName)
	p.commitAll("init")

	return p
}

func TestFinalizeLeavesATaggedBaselineAlone(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newBaselineProject(t, "needs-bump.yaml")
	p.run("git", "tag", "v1.0.0")

	// Act
	res := p.frz("--json", "finalize")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, "an unset bump must not matter for an existing tag:\n%s", res.stderr)
	assert.Equal(t, finalizedJSON{Version: "1.0.0", Tag: "v1.0.0", Commit: p.head()}, decode[finalizedJSON](t, res))
}

func TestFinalizeCannotTagAnUntaggedBaseline(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newBaselineProject(t, "needs-bump.yaml")

	// Act
	res := p.frz("finalize")

	// Assert
	assert.Equal(t, cli.ExitUnknownVersion, res.code, res.stderr)
	assert.Contains(t, res.stderr, "engine has no notes for version 1.0.0")
	assert.Empty(t, p.tagCommit("v1.0.0"))
}

func TestFinalizeWithoutAnyRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")

	// Act
	res := p.frz("finalize")

	// Assert
	assert.Equal(t, cli.ExitFailure, res.code, res.stderr)
	assert.Contains(t, res.stderr, "the engine has no release to tag yet")
}
