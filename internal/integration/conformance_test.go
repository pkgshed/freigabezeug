//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The conformance tests check an engine against the engine contract of
// docs/engine-contract.md. They run its commands directly, without frz,
// and check its answers, so a failure points at the engine.
//
// They run against the fake engine by default, which keeps the fake engine
// honest. FRZ_CONFORMANCE_ENGINE selects another engine, such as "wlz",
// whose driver below knows how to set up its change data:
//
//	FRZ_CONFORMANCE_ENGINE=wlz go test -tags integration -run '^TestConformance' ./internal/integration/

// conformanceEngineVar names the variable that selects the engine.
const conformanceEngineVar = "FRZ_CONFORMANCE_ENGINE"

// conformanceEngine drives an engine for the conformance tests. The
// contract leaves the change data to the engine, so each engine needs a
// driver that sets up a project and records a change of a given bump.
type conformanceEngine struct {
	// argv is the absolute program of the engine and its arguments.
	argv []string
	// init sets up the engine in a new project.
	init func(p *project)
	// addChange records a change that needs bump, minor or patch.
	addChange func(p *project, name, bump string)
}

// selectedEngine returns the engine that FRZ_CONFORMANCE_ENGINE names, the
// fake engine without it.
func selectedEngine(t *testing.T) conformanceEngine {
	t.Helper()

	switch name := os.Getenv(conformanceEngineVar); name {
	case "", "fake":
		return conformanceEngine{
			argv:      []string{fakeEngine()},
			init:      func(p *project) { p.initEngine("{}") },
			addChange: func(p *project, name, bump string) { p.addChange(name, bump, "Did "+name+".") },
		}
	case "wlz":
		return wlzEngine(t)
	default:
		t.Fatalf("%s=%q: want fake or wlz", conformanceEngineVar, name)

		return conformanceEngine{}
	}
}

// wlzEngine drives the wlz on the PATH of the test, by its absolute path,
// so that no stand-in on the PATH of a project replaces it.
func wlzEngine(t *testing.T) conformanceEngine {
	t.Helper()

	program, err := exec.LookPath("wlz")
	require.NoError(t, err, "%s=wlz needs wlz on PATH", conformanceEngineVar)

	kinds := map[string]string{"minor": "Added", "patch": "Fixed"}
	sequence := 0

	return conformanceEngine{
		argv: []string{program},
		init: func(p *project) { p.run(program, "init") },
		addChange: func(p *project, name, bump string) {
			kind, ok := kinds[bump]
			require.True(p.t, ok, "the wlz driver records minor and patch changes, not %s", bump)

			sequence++
			path := fmt.Sprintf(".changes/unreleased/%03d-aaaaa-%s.md", sequence, name)
			p.write(path, "---\nkind: "+kind+"\n---\nDid "+name+".\n")
		},
	}
}

// conformanceProject creates a repository with the engine set up, and
// commits it.
func conformanceProject(t *testing.T) (*project, conformanceEngine) {
	t.Helper()

	engine := selectedEngine(t)
	p := newBareProject(t)
	engine.init(p)
	p.commitAll("set up the engine")

	return p, engine
}

func (e conformanceEngine) run(p *project, args ...string) result {
	p.t.Helper()

	return p.exec(nil, slices.Concat(e.argv, args)...)
}

// contractRelease is the object of next, batch, and latest. latest has no
// state.
type contractRelease struct {
	Version         *string `json:"version"`
	Tag             *string `json:"tag"`
	Date            *string `json:"date"`
	Bump            *string `json:"bump"`
	PreviousVersion *string `json:"previousVersion"`
	PreviousTag     *string `json:"previousTag"`
	State           *string `json:"state,omitempty"`
}

// The fields of the objects of the contract, in their order.
var (
	nextFields   = []string{"version", "tag", "date", "bump", "previousVersion", "previousTag", "state"}
	latestFields = []string{"version", "tag", "date", "bump", "previousVersion", "previousTag"}
)

var calendarDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// requireObject checks that res succeeded with one compact JSON object on
// one line, with exactly the fields in their order, and decodes it.
func requireObject(t *testing.T, res result, fields []string) contractRelease {
	t.Helper()

	require.Equal(t, 0, res.code, "stderr: %s", res.stderr)
	require.True(t, strings.HasSuffix(res.stdout, "\n"), "stdout ends with a line break: %q", res.stdout)
	require.Equal(t, 1, strings.Count(res.stdout, "\n"), "stdout is one line: %q", res.stdout)
	assert.Equal(t, fields, objectKeys(t, res.stdout), "the fields and their order")

	var release contractRelease
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &release))

	if release.Date != nil {
		assert.Regexp(t, calendarDate, *release.Date)
	}

	return release
}

// objectKeys lists the keys of the JSON object in text, in their order.
func objectKeys(t *testing.T, text string) []string {
	t.Helper()

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(text), &raw), "stdout is a JSON object: %q", text)

	decoder := json.NewDecoder(strings.NewReader(text))
	_, err := decoder.Token()
	require.NoError(t, err)

	var keys []string
	for decoder.More() {
		key, keyErr := decoder.Token()
		require.NoError(t, keyErr)
		keys = append(keys, fmt.Sprint(key))

		var value json.RawMessage
		require.NoError(t, decoder.Decode(&value))
	}

	return keys
}

// requireFailure checks that res failed with status and left stdout empty.
func requireFailure(t *testing.T, res result, status int) {
	t.Helper()

	assert.Equal(t, status, res.code, "stdout: %s\nstderr: %s", res.stdout, res.stderr)
	assert.Empty(t, res.stdout, "a failure prints nothing on stdout")
}

// plan runs next and returns its release, which must exist.
func (e conformanceEngine) plan(p *project, args ...string) contractRelease {
	p.t.Helper()

	next := requireObject(p.t, e.run(p, slices.Concat([]string{"next"}, args, []string{"--json"})...), nextFields)
	require.NotNil(p.t, next.Version, "want a release to plan")

	return next
}

// write runs batch with the state and the version of next, and the same
// arguments as next.
func (e conformanceEngine) write(p *project, next contractRelease, args ...string) result {
	p.t.Helper()

	batch := slices.Concat([]string{"batch"}, args, []string{
		"--expect-state", *next.State, "--expect-version", *next.Version, "--json",
	})

	return e.run(p, batch...)
}

// capabilities runs "capabilities --json" and returns the inputs.
func (e conformanceEngine) capabilities(p *project) []string {
	p.t.Helper()

	res := e.run(p, "capabilities", "--json")
	require.Equal(p.t, 0, res.code, "stderr: %s", res.stderr)
	require.Equal(p.t, 1, strings.Count(res.stdout, "\n"), "stdout is one line: %q", res.stdout)

	var answer struct {
		Inputs []string `json:"inputs"`
	}
	require.NoError(p.t, json.Unmarshal([]byte(res.stdout), &answer), "stdout: %q", res.stdout)

	return answer.Inputs
}

// requireInput skips the test unless the engine takes input, which the
// contract leaves optional.
func (e conformanceEngine) requireInput(p *project, input string) {
	p.t.Helper()

	if !slices.Contains(e.capabilities(p), input) {
		p.t.Skipf("the engine doesn't take the %s input", input)
	}
}

func TestConformanceNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)

	// Act
	next := requireObject(t, engine.run(p, "next", "--json"), nextFields)
	latest := requireObject(t, engine.run(p, "latest", "--json"), latestFields)
	batch := engine.run(p, "batch", "--expect-state", *next.State, "--expect-version", "0.1.0", "--json")

	// Assert
	assert.Equal(t, contractRelease{State: next.State}, next, "nothing to release is a value")
	assert.NotEmpty(t, *next.State)
	assert.Equal(t, contractRelease{}, latest, "every field is null before the first release")
	requireFailure(t, batch, 3)
}

func TestConformanceFirstRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	p.commitAll("add a change")

	// Act
	next := engine.plan(p)
	written := requireObject(t, engine.write(p, next), nextFields)
	latest := requireObject(t, engine.run(p, "latest", "--json"), latestFields)
	markdown := engine.run(p, "notes", *next.Version, "--format", "markdown")
	tag := engine.run(p, "notes", *next.Version, "--format", "tag")
	after := requireObject(t, engine.run(p, "next", "--json"), nextFields)

	// Assert
	assert.Equal(t, new("minor"), next.Bump)
	assert.Nil(t, next.PreviousVersion, "a first release follows none")
	assert.Nil(t, next.PreviousTag)
	assert.Equal(t, next.Version, written.Version, "batch writes the release of next")
	assert.Equal(t, next.Tag, written.Tag)
	assert.Equal(t, next.Bump, written.Bump)
	assert.Equal(t, next.State, written.State, "batch names the state that it consumed")
	if next.Date != nil {
		assert.NotNil(t, written.Date, "an engine that dates the plan dates the release")
	}

	wantLatest := written
	wantLatest.State = nil
	assert.Equal(t, wantLatest, latest, "latest repeats batch without its state")

	require.Equal(t, 0, markdown.code, markdown.stderr)
	assert.NotEmpty(t, strings.TrimSpace(markdown.stdout))
	require.Equal(t, 0, tag.code, tag.stderr)
	assert.NotEmpty(t, strings.TrimSpace(tag.stdout))

	assert.Nil(t, after.Version, "the release consumed the change")
	assert.Equal(t, written.Version, after.PreviousVersion, "nothing to release names the latest release")
	assert.Equal(t, written.Tag, after.PreviousTag)
}

func TestConformanceSecondReleaseFollowsTheFirst(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	first := requireObject(t, engine.write(p, engine.plan(p)), nextFields)
	engine.addChange(p, "a-fix", "patch")

	// Act
	next := engine.plan(p)
	second := requireObject(t, engine.write(p, next), nextFields)
	latest := requireObject(t, engine.run(p, "latest", "--json"), latestFields)

	// Assert
	assert.Equal(t, new("patch"), second.Bump)
	assert.Equal(t, first.Version, second.PreviousVersion)
	assert.Equal(t, first.Tag, second.PreviousTag)
	assert.NotEqual(t, first.Version, second.Version)
	assert.Equal(t, second.Version, latest.Version)
	assert.Equal(t, first.Version, latest.PreviousVersion, "latest names the release below it")
}

func TestConformanceBatchRefusesAStaleState(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	next := engine.plan(p)
	engine.addChange(p, "another-thing", "minor")
	before := p.status()

	// Act
	res := engine.write(p, next)

	// Assert
	requireFailure(t, res, 4)
	assert.Equal(t, before, p.status(), "a failed batch changes nothing")
	assert.NotEqual(t, next.State, engine.plan(p).State, "another change changes the state")
}

func TestConformanceAStaleStateWinsOverNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange: the plan of a release that batch wrote already
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	next := engine.plan(p)
	requireObject(t, engine.write(p, next), nextFields)

	// Act
	res := engine.write(p, next)

	// Assert
	requireFailure(t, res, 4)
}

func TestConformanceBatchRefusesAnotherVersion(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	next := engine.plan(p)
	next.Version = new("99.0.0")
	before := p.status()

	// Act
	res := engine.write(p, next)

	// Assert
	requireFailure(t, res, 5)
	assert.Equal(t, before, p.status(), "a failed batch changes nothing")
}

func TestConformanceAnOverrideAboveTheFloorApplies(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "a-fix", "patch")
	auto := engine.plan(p)

	// Act
	minor := engine.plan(p, "minor")
	major := engine.plan(p, "major")
	written := requireObject(t, engine.write(p, minor, "minor"), nextFields)

	// Assert
	assert.Equal(t, new("patch"), auto.Bump)
	assert.Equal(t, new("minor"), minor.Bump)
	assert.Equal(t, new("major"), major.Bump)
	assert.Equal(t, auto.State, minor.State, "the override stays out of the state")
	assert.Equal(t, minor.Version, written.Version)
	assert.Equal(t, new("minor"), written.Bump)
}

func TestConformanceAnOverrideBelowTheFloorFails(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	next := engine.plan(p)
	before := p.status()

	// Act
	planned := engine.run(p, "next", "patch", "--json")
	written := engine.write(p, next, "patch")

	// Assert
	requireFailure(t, planned, 6)
	requireFailure(t, written, 6)
	assert.Equal(t, before, p.status(), "a failed batch changes nothing")
}

func TestConformanceNotesOfAnUnknownVersion(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)

	// Act
	res := engine.run(p, "notes", "99.0.0", "--format", "markdown")

	// Assert
	requireFailure(t, res, 7)
}

func TestConformanceCapabilities(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)

	// Act
	res := engine.run(p, "capabilities", "--json")

	// Assert
	require.Equal(t, 0, res.code, "stderr: %s", res.stderr)
	assert.Equal(t, 1, strings.Count(res.stdout, "\n"), "stdout is one line: %q", res.stdout)
	var answer map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &answer), "stdout: %q", res.stdout)
	var inputs []string
	require.NoError(t, json.Unmarshal(answer["inputs"], &inputs), "inputs is a list of names: %s", answer["inputs"])
}

func TestConformanceRejectsAnInputItDoesNotTake(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	taken := engine.capabilities(p)
	options := map[string][]string{"date": {"--date", "2020-02-03"}, "force": {"--force"}}

	for _, input := range []string{"date", "force"} {
		if slices.Contains(taken, input) {
			continue
		}

		// Act
		res := engine.run(p, slices.Concat([]string{"next"}, options[input], []string{"--json"})...)

		// Assert
		requireFailure(t, res, 2)
	}
}

func TestConformanceTheDateInputDatesTheRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.requireInput(p, "date")
	engine.addChange(p, "the-thing", "minor")
	plain := engine.plan(p)

	// Act
	next := engine.plan(p, "--date", "2020-02-03")
	invalid := engine.run(p, "next", "--date", "2020-02-30", "--json")
	written := requireObject(t, engine.write(p, next, "--date", "2020-02-03"), nextFields)
	latest := requireObject(t, engine.run(p, "latest", "--json"), latestFields)

	// Assert
	assert.Equal(t, new("2020-02-03"), next.Date)
	assert.Equal(t, plain.State, next.State, "the date stays out of the state")
	requireFailure(t, invalid, 2)
	assert.Equal(t, new("2020-02-03"), written.Date)
	assert.Equal(t, new("2020-02-03"), latest.Date)
}

func TestConformanceTheForceInputAppliesAnOverrideBelowTheFloor(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.requireInput(p, "force")
	engine.addChange(p, "the-thing", "minor")
	plain := engine.plan(p)

	// Act
	withoutOverride := engine.plan(p, "--force")
	forced := engine.plan(p, "patch", "--force")
	written := requireObject(t, engine.write(p, forced, "patch", "--force"), nextFields)

	// Assert
	assert.Equal(t, plain, withoutOverride, "force without an override has no effect")
	assert.Equal(t, new("patch"), forced.Bump)
	assert.Equal(t, plain.State, forced.State, "force stays out of the state")
	assert.Equal(t, forced.Version, written.Version)
	assert.Equal(t, new("patch"), written.Bump)
}

func TestConformanceCheckAcceptsAChangeAndItsRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")
	p.commitAll("add a change")

	// Act
	withChange := engine.run(p, "check", "--since", "HEAD~1")
	requireObject(t, engine.write(p, engine.plan(p)), nextFields)
	p.commitAll("release")
	withRelease := engine.run(p, "check", "--since", "HEAD~1")

	// Assert
	assert.Equal(t, 0, withChange.code, "stderr: %s", withChange.stderr)
	assert.Equal(t, 0, withRelease.code, "a release commit passes the check: %s", withRelease.stderr)
}

func TestConformanceTheSameChangeDataGivesTheSameBytes(t *testing.T) {
	t.Parallel()

	// Arrange
	p, engine := conformanceProject(t)
	engine.addChange(p, "the-thing", "minor")

	// Act
	first := engine.run(p, "next", "--json")
	second := engine.run(p, "next", "--json")

	// Assert
	require.Equal(t, 0, first.code, first.stderr)
	assert.Equal(t, first.stdout, second.stdout)
	assert.NotContains(t, first.stdout, "\x1b", "no colours without a terminal")
}
