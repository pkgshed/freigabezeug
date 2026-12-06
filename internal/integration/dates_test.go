//go:build integration

package integration

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wrappedWlz returns the engine command of wlz behind a wrapper that gives
// its releases the date, or no date with "none", so that the dates of the
// tests don't depend on the clock or on the version of wlz.
func wrappedWlz(t *testing.T, date string) string {
	t.Helper()

	script, err := filepath.Abs(filepath.Join("testdata", "wlz-with-date.sh"))
	require.NoError(t, err)

	return "[sh, " + script + ", " + date + "]"
}

// newDatedProject creates a project whose engine reports release dates,
// with a replacement and a tag message that use the date.
func newDatedProject(t *testing.T) *project {
	t.Helper()

	p := newBareProject(t)
	p.run("wlz", "init")
	p.write(".changes/freigabezeug.yaml", `engine:
  command: `+wrappedWlz(t, "2030-01-02")+`
tagHelper:
  create: [git, tag, --annotate, --message, "release {{tag}} of {{date}}", "{{tag}}", "{{commit}}"]
replacements:
  - path: VERSION
    find: '^\d+\.\d+\.\d+ \(.*\)$'
    replace: '{{version}} ({{date}})'
`)
	p.write("VERSION", "0.0.0 (unreleased)\n")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("init")

	return p
}

func TestTheReleaseDateOfTheEngineReachesTheTemplates(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newDatedProject(t)

	// Act
	planned := p.frz("--json", "plan")
	released := p.frz("release")

	// Assert
	require.Equal(t, exitSuccess, planned.code, planned.stderr)
	assert.Equal(t, new("2030-01-02"), decode[planJSON](t, planned).Plan.Date)
	require.Equal(t, exitSuccess, released.code, released.stderr)
	assert.Equal(t, "0.1.0 (2030-01-02)\n", p.read("VERSION"))
	subject := p.run("git", "tag", "--list", "--format=%(contents:subject)", "v0.1.0")
	assert.Equal(t, "release v0.1.0 of 2030-01-02", subject)
}

func TestADateTemplateFailsWithoutADateFromTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.write("VERSION", "0.0.0 (unreleased)\n")
	p.write(".changes/freigabezeug.yaml", `engine:
  command: `+wrappedWlz(t, "none")+`
replacements:
  - path: VERSION
    find: '^\d+\.\d+\.\d+ \(.*\)$'
    replace: '{{version}} ({{date}})'
`)
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a dated replacement")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Contains(t, res.stderr, "error: replacements[0].replace: value date is not set")
}
