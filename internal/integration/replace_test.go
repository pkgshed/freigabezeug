//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// packageJSON is a file that repeats the version, as package.json does.
const packageJSON = `{
  "name": "example",
  "version": "0.0.0",
  "private": true
}
`

// newReplacingProject creates a project with files that repeat the version,
// the frz configuration from configName, and a change to release.
func newReplacingProject(t *testing.T, configName string) *project {
	t.Helper()

	p := newProject(t, configName)
	p.write("package.json", packageJSON)
	p.write("VERSION", "0.0.0\n")
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("add files and a change")

	return p
}

func TestReleaseUpdatesTheReplacementsInTheReleaseCommit(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReplacingProject(t, "replacements.yaml")

	// Act
	res := p.frz("--json", "release")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Equal(t, []string{"package.json", "VERSION"}, decode[releasedJSON](t, res).Updated)
	assert.Contains(t, p.read("package.json"), `  "version": "0.1.0",`)
	assert.Equal(t, "0.1.0\n", p.read("VERSION"))
	assert.Empty(t, p.status(), "the release commit holds the replacements")
	committed := p.run("git", "show", "--name-only", "--format=", "HEAD")
	assert.Contains(t, committed, "package.json")
	assert.Contains(t, committed, "VERSION")
	assert.Equal(t, p.head(), p.tagCommit("v0.1.0"))
}

func TestPrepareUpdatesTheReplacementsAfterTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReplacingProject(t, "replacements.yaml")
	planFile := planToFile(t, p)

	// Act
	res := p.frz("--json", "prepare", "--plan", planFile)

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	want := preparedJSON{
		Version: "0.1.0",
		Tag:     "v0.1.0",
		Bump:    "minor",
		Updated: []string{"package.json", "VERSION"},
	}
	assert.Equal(t, want, decode[preparedJSON](t, res))
	assert.Contains(t, p.status(), " M CHANGELOG.md")
	assert.Contains(t, p.status(), " M package.json")
	assert.Contains(t, p.status(), " M VERSION")
}

func TestPlanFailsOnAPatternWithoutAMatch(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReplacingProject(t, "replacement-no-match.yaml")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Empty(t, res.stdout)
	assert.Contains(t, res.stderr,
		`frz: error: plan: replacements[0].find: no match for /^  "release": "[^"]*",$/ in package.json`)
	assert.Contains(t, res.stderr, "help: fix the pattern or the file")
}

func TestCheckFailsOnAPatternWithoutAMatch(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReplacingProject(t, "replacement-no-match.yaml")
	passing := newReplacingProject(t, "replacements.yaml")

	// Act
	failed := p.frz("check", "--since", "HEAD~1")
	passed := passing.frz("check", "--since", "HEAD~1")

	// Assert
	assert.Equal(t, exitFailure, failed.code)
	assert.Contains(t, failed.stderr, "no match for")
	require.Equal(t, exitSuccess, passed.code, passed.stderr)
	wantChecked := "checked the changes since HEAD~1 with the engine, " +
		"and the replacements in package.json and VERSION\n"
	assert.Equal(t, wantChecked, passed.stdout)
}

func TestPrepareRefusesAReplacementOfAFileThatTheEngineWrites(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newReplacingProject(t, "replacement-of-changelog.yaml")
	planFile := planToFile(t, p)

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Contains(t, res.stderr,
		"frz: error: prepare: replace in CHANGELOG.md: the engine changed the file too, so frz changed no file")
	assert.Contains(t, res.stderr, `help: undo the release in the working tree with "git restore ."`)
}
