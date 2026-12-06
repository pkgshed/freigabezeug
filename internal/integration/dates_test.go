//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newDatedProject creates a project whose engine reports release dates,
// with a replacement and a tag message that use the date. The fake engine
// dates releases on fakeToday.
func newDatedProject(t *testing.T) *project {
	t.Helper()

	p := newBareProject(t)
	p.initEngine("{}")
	p.write(".changes/freigabezeug.yaml", `engine:
  command: [fake-engine]
tagHelper:
  create: [git, tag, --annotate, --message, "release {{tag}} of {{date}}", "{{tag}}", "{{commit}}"]
replacements:
  - path: VERSION
    find: '^\d+\.\d+\.\d+ \(.*\)$'
    replace: '{{version}} ({{date}})'
`)
	p.write("VERSION", "0.0.0 (unreleased)\n")
	p.addChange("added-the-thing", "minor", "Added the thing.")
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
	p.initEngine(`{"dates": false}`)
	p.write("VERSION", "0.0.0 (unreleased)\n")
	p.write(".changes/freigabezeug.yaml", `engine:
  command: [fake-engine]
replacements:
  - path: VERSION
    find: '^\d+\.\d+\.\d+ \(.*\)$'
    replace: '{{version}} ({{date}})'
`)
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("add a dated replacement")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Contains(t, res.stderr, "frz: error: plan: replacements[0].replace: value date is not set")
}
