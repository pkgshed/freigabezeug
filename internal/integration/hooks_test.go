//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newHookedProject creates a project with the frz configuration from
// configName, a VERSION file, and a change to release.
func newHookedProject(t *testing.T, configName string) *project {
	t.Helper()

	p := newProject(t, configName)
	p.write("VERSION", "0.0.0\n")
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("add a change")

	return p
}

func (p *project) exists(path string) bool {
	p.t.Helper()

	_, err := os.Stat(filepath.Join(p.dir, path))

	return err == nil
}

func TestReleaseRunsTheHooksAroundTheWrite(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hooks.yaml")

	// Act
	res := p.frz("--json", "release")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Equal(t, "0.1.0", decode[releasedJSON](t, res).Version)
	wantLog := "beforeWrite 0.1.0 v0.1.0 minor change:pending\n" +
		"afterWrite 0.1.0 change:consumed VERSION:0.1.0\n"
	assert.Equal(t, wantLog, p.read(".git/frz-hooks.log"),
		"beforeWrite runs before the engine, afterWrite after the replacements")
	assert.Contains(t, res.stderr, "hook beforeWrite: sh -c ")
	assert.Contains(t, res.stderr, "frz: hook afterWrite: cp VERSION version.txt\n")
	assert.Equal(t, "0.1.0\n", p.read("version.txt"))
	assert.Empty(t, p.status(), "the release commit holds what afterWrite wrote")
	assert.Contains(t, p.run("git", "show", "--name-only", "--format=", "HEAD"), "version.txt")
	assert.Equal(t, p.head(), p.tagCommit("v0.1.0"))
}

func TestPrepareStopsWhenBeforeWriteChangesTheWorktree(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hook-changes-worktree.yaml")
	planFile := planToFile(t, p)

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitWorktree, res.code)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr,
		"frz: error: prepare: hook beforeWrite: it changed the working tree, so the engine didn't write\n")
	assert.Contains(t, res.stderr, "  generated.txt: untracked\n")
	assert.Contains(t, res.stderr, "help: beforeWrite must leave the working tree as it found it")
	assert.Equal(t, "?? generated.txt", p.status(), "the engine didn't write")
}

func TestReleaseStopsAtAFailedBeforeWriteHook(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hook-fails-before-write.yaml")
	head := p.head()

	// Act
	res := p.frz("release")

	// Assert
	assert.Equal(t, exitHook, res.code)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr, "the checks failed\n", "the output of the hook reaches the user")
	assert.Contains(t, res.stderr,
		"frz: error: release: hook beforeWrite: exit status 1: sh -c 'echo the checks failed >&2; exit 1'\n")
	assert.Empty(t, p.status(), "nothing changed")
	assert.Equal(t, head, p.head())
	assert.Empty(t, p.tagCommit("v0.1.0"))
	assert.False(t, p.exists("never.txt"), "afterWrite didn't run")
}

func TestReleaseReportsAFailedAfterWriteHook(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hook-fails-after-write.yaml")
	head := p.head()

	// Act
	res := p.frz("release")

	// Assert
	assert.Equal(t, exitHook, res.code)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr,
		"frz: error: release: release 0.1.0 is written but not committed: "+
			"hook afterWrite: exit status 3: sh -c 'exit 3'\n")
	assert.Contains(t, res.stderr, "  left to run: sh -c 'exit 3'\n  left to run: touch never.txt\n")
	assert.Contains(t, res.stderr, "help: the working tree holds the release that the engine wrote, "+
		`so fix the problem, run the commands that are left, commit the release, then run "frz finalize"`)
	assert.Contains(t, p.status(), " M CHANGELOG.md", "the release waits in the working tree")
	assert.Equal(t, head, p.head(), "nothing is committed")
	assert.Empty(t, p.tagCommit("v0.1.0"))
	assert.False(t, p.exists("never.txt"), "the hook stopped at the failed command")
}

func TestPlanFailsOnAHookThatDoesntRender(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newHookedProject(t, "hook-needs-previous.yaml")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr,
		"frz: error: plan: render hooks.afterWrite[0].command: value previousTag is not set\n")
}
