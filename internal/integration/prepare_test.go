//go:build integration

package integration

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// planToFile stores a plan outside the working tree and returns its path.
func planToFile(t *testing.T, p *project, args ...string) string {
	t.Helper()

	planFile := filepath.Join(t.TempDir(), "plan.json")
	res := p.frz(append([]string{"plan", "--out", planFile}, args...)...)
	require.Equal(t, exitSuccess, res.code, res.stderr)

	return planFile
}

func TestPrepareWritesWithoutCommitting(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	head := p.head()
	planFile := planToFile(t, p)

	// Act
	res := p.frz("--json", "prepare", "--plan", planFile)

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	want := preparedJSON{Version: "0.1.0", Tag: "v0.1.0", Bump: "minor", Updated: []string{}}
	assert.Equal(t, want, decode[preparedJSON](t, res))
	assert.Equal(t, " D .changes/unreleased/001-aaaaa-added-the-thing.md\n M CHANGELOG.md", p.status())
	assert.Equal(t, head, p.head(), "prepare doesn't commit")
	assert.Empty(t, p.tagCommit("v0.1.0"), "prepare doesn't tag")
}

func TestPrepareKeepsTheOverride(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p, "major")

	// Act
	res := p.frz("--json", "prepare", "--plan", planFile)

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	want := preparedJSON{Version: "1.0.0", Tag: "v1.0.0", Bump: "major", Updated: []string{}}
	assert.Equal(t, want, decode[preparedJSON](t, res))
}

func TestPrepareRefusesAStalePlan(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p)
	p.addChange("002-bbbbb-added-another-thing.md", "Added", "Added another thing.")
	p.commitAll("add another change")

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitStaleState, res.code, res.stderr)
	assert.Contains(t, res.stderr, "the change data changed since the plan")
	assert.Contains(t, res.stderr, `help: plan again with "frz plan --out FILE"`)
	assert.Empty(t, p.status(), "the engine changed nothing")
}

func TestPrepareRefusesADirtyWorkingTree(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p)
	p.write("notes.txt", "scratch\n")
	changelog := p.read("CHANGELOG.md")

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitWorktree, res.code, res.stderr)
	assert.Contains(t, res.stderr, "  notes.txt: untracked")
	assert.Contains(t, res.stderr, `"git add --all" would otherwise stage them into the release commit`)
	assert.Equal(t, changelog, p.read("CHANGELOG.md"), "the engine never ran")
}

func TestPrepareWithNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	planFile := planToFile(t, p)

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitNothingToRelease, res.code, res.stderr)
	assert.Contains(t, res.stderr, "nothing to release")
	assert.Empty(t, p.status())
}

func TestPrepareRefusesAnExistingTag(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p)
	p.run("git", "tag", "v0.1.0")

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitTagConflict, res.code, res.stderr)
	assert.Contains(t, res.stderr, "tag v0.1.0 of the planned release exists already")
	assert.Empty(t, p.status())
}

func TestPrepareRunsTheCheckBeforeWriting(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "failing-check.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	planFile := planToFile(t, p)

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitTagHelper, res.code, res.stderr)
	assert.Contains(t, res.stderr, "tag helper check: exit status 1: false 0.1.0")
	assert.Empty(t, p.status(), "nothing changed")
}
