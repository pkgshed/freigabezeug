//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newProjectWithInputs creates a project whose fake engine takes the
// inputs, a JSON list such as ["date", "force"], with a change to release.
func newProjectWithInputs(t *testing.T, inputs string) *project {
	t.Helper()

	p := newBareProject(t)
	p.initEngine(`{"inputs": ` + inputs + `}`)
	p.write(".changes/freigabezeug.yaml", "engine:\n  command: [fake-engine]\n")
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("init")

	return p
}

func TestReleaseWithADateBackdatesTheRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProjectWithInputs(t, `["date", "force"]`)

	// Act
	dryRun := p.frz("release", "--dry-run", "--date", "2020-02-03")
	res := p.frz("--json", "release", "--date", "2020-02-03")

	// Assert
	require.Equal(t, exitSuccess, dryRun.code, dryRun.stderr)
	assert.Contains(t, dryRun.stdout, "planned 0.1.0 with tag v0.1.0, dated 2020-02-03 by --date, a minor bump")
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Contains(t, p.read("CHANGELOG.md"), "## 0.1.0 (2020-02-03)")
	assert.Equal(t, p.head(), p.tagCommit("v0.1.0"))
	assert.Empty(t, p.status())
}

func TestThePlanFileCarriesTheDateToPrepare(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProjectWithInputs(t, `["date"]`)
	planFile := planToFile(t, p, "--date", "2020-02-03")
	plan := p.frz("--json", "plan", "--date", "2020-02-03")

	// Act
	res := p.frz("prepare", "--plan", planFile)

	// Assert
	require.Equal(t, exitSuccess, plan.code, plan.stderr)
	planned := decode[planJSON](t, plan)
	assert.Equal(t, new("2020-02-03"), planned.Inputs.Date)
	assert.False(t, planned.Inputs.Force)
	assert.Equal(t, new("2020-02-03"), planned.Plan.Date)
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Contains(t, res.stdout, "wrote 0.1.0 with tag v0.1.0, dated 2020-02-03,")
	assert.Contains(t, p.read("CHANGELOG.md"), "## 0.1.0 (2020-02-03)")
}

func TestAnInputThatTheEngineDoesNotTakeStopsBeforeTheEngineRuns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		inputs     string
		args       []string
		wantStderr string
	}{
		{
			name:   "a date for an engine without inputs",
			inputs: `[]`,
			args:   []string{"plan", "--date", "2020-02-03"},
			wantStderr: "frz: error: engine: the engine doesn't take the date input\n" +
				"  help: leave --date out, or use an engine that takes it\n",
		},
		{
			name:   "force for an engine that only takes dates",
			inputs: `["date"]`,
			args:   []string{"release", "patch", "--force"},
			wantStderr: "frz: error: engine: the engine doesn't take the force input\n" +
				"  help: leave --force out, or use an engine that takes it\n",
		},
		{
			name:   "a dry run with force",
			inputs: `["date"]`,
			args:   []string{"release", "--dry-run", "--date", "2020-02-03", "--force"},
			wantStderr: "frz: error: engine: the engine doesn't take the force input\n" +
				"  help: leave --force out, or use an engine that takes it\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			p := newProjectWithInputs(t, tt.inputs)
			head := p.head()

			// Act
			res := p.frz(tt.args...)

			// Assert
			assert.Equal(t, exitUnsupportedInput, res.code)
			assert.Empty(t, res.stdout)
			assert.Equal(t, tt.wantStderr, res.stderr)
			assert.Empty(t, p.status(), "nothing was written")
			assert.Equal(t, head, p.head(), "nothing was committed")
		})
	}
}

func TestABumpBelowTheFloorOffersForceWhenTheEngineTakesIt(t *testing.T) {
	t.Parallel()

	// Arrange
	forceable := newProjectWithInputs(t, `["date", "force"]`)
	plain := newProjectWithInputs(t, `["date"]`)

	// Act
	offered := forceable.frz("plan", "patch")
	withheld := plain.frz("plan", "patch")

	// Assert
	assert.Equal(t, exitBelowFloor, offered.code, offered.stderr)
	assert.Contains(t, offered.stderr, ", or pass --force to release with this bump anyway\n")
	assert.Equal(t, exitBelowFloor, withheld.code, withheld.stderr)
	assert.Contains(t, withheld.stderr, "  help: leave the bump out for the bump that the changes need\n")
}

func TestOperationsDeclareTheirInputsWithoutCapabilities(t *testing.T) {
	t.Parallel()

	// Arrange: the engine takes both inputs, but the configuration only
	// declares the date, so frz must refuse force without asking.
	p := newBareProject(t)
	p.initEngine("{}")
	p.useConfig("operations.yaml")
	p.write(".changes/freigabezeug.yaml", p.read(".changes/freigabezeug.yaml")+`    inputs:
      date: [--date, "{{date}}"]
`)
	p.addChange("added-the-thing", "minor", "Added the thing.")
	p.commitAll("init")

	// Act
	forced := p.frz("plan", "patch", "--force")
	res := p.frz("release", "--date", "2020-02-03")

	// Assert
	assert.Equal(t, exitUnsupportedInput, forced.code, "the configuration declares no arguments for force")
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Contains(t, p.read("CHANGELOG.md"), "## 0.1.0 (2020-02-03)")
}

func TestReleaseWithForceAppliesABumpBelowTheFloor(t *testing.T) {
	t.Parallel()

	// Arrange: the change needs a minor bump.
	p := newProjectWithInputs(t, `["date", "force"]`)

	// Act
	refused := p.frz("release", "patch")
	res := p.frz("--json", "release", "patch", "--force")

	// Assert
	assert.Equal(t, exitBelowFloor, refused.code, refused.stderr)
	require.Equal(t, exitSuccess, res.code, res.stderr)
	released := decode[releasedJSON](t, res)
	assert.Equal(t, "0.0.1", released.Version)
	assert.Equal(t, "patch", released.Bump)
	assert.Contains(t, p.read("CHANGELOG.md"), "## 0.0.1 (2030-01-02)\n\n- Added the thing.\n")
	assert.Equal(t, p.head(), p.tagCommit("v0.0.1"))
}
