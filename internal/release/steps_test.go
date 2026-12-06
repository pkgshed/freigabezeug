package release_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
)

// errUnused marks an operation that a test doesn't expect.
var errUnused = errors.New("unexpected operation")

// fakeEngine answers plans and capabilities from fixed values, and records
// what it was asked.
type fakeEngine struct {
	capabilities    engine.Capabilities
	capabilitiesErr error
	plan            engine.Plan
	planErr         error
	latest          *engine.Latest
	notes           map[engine.Version]string

	planned              []engine.Request
	askedForCapabilities int
}

func (f *fakeEngine) Capabilities(context.Context) (engine.Capabilities, error) {
	f.askedForCapabilities++

	return f.capabilities, f.capabilitiesErr
}

func (f *fakeEngine) Plan(_ context.Context, request engine.Request) (engine.Plan, error) {
	f.planned = append(f.planned, request)

	return f.plan, f.planErr
}

func (*fakeEngine) Write(context.Context, engine.Request, engine.Expectation) (*engine.Proposal, error) {
	return nil, errUnused
}

func (f *fakeEngine) Latest(context.Context) (*engine.Latest, error) { return f.latest, nil }

// Notes renders the notes of the versions in notes, with the format in
// front, and fails for any other version.
func (f *fakeEngine) Notes(_ context.Context, version engine.Version, format engine.NotesFormat) (string, error) {
	notes, ok := f.notes[version]
	if !ok {
		return "", &engine.UnknownVersionError{Version: version}
	}

	return string(format) + ": " + notes, nil
}

func (*fakeEngine) Check(context.Context, engine.Ref) error { return errUnused }

var (
	takesBoth = engine.Capabilities{Inputs: []engine.Input{engine.InputDate, engine.InputForce}}
	takesDate = engine.Capabilities{Inputs: []engine.Input{engine.InputDate}}
)

// backdated asks for a forced patch release on 2026-01-02.
var backdated = engine.Request{
	Override: engine.OverrideWith(engine.BumpPatch),
	Inputs:   engine.Inputs{Date: new(engine.Date("2026-01-02")), Force: true},
}

// planDated is a plan whose release has the date, or none for "".
func planDated(date engine.Date) engine.Plan {
	next := &engine.Proposal{
		Version: "1.4.3",
		Tag:     "v1.4.3",
		Bump:    engine.BumpPatch,
	}
	if date != "" {
		next.Date = &date
	}

	return engine.Plan{Next: next, State: "s1"}
}

func TestPlanPassesTheInputsThatTheEngineTakes(t *testing.T) {
	t.Parallel()

	// Arrange
	fake := &fakeEngine{capabilities: takesBoth, plan: planDated("2026-01-02")}
	steps := release.Steps{Engine: fake}

	// Act
	doc, err := steps.Plan(t.Context(), backdated)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []engine.Request{backdated}, fake.planned)
	assert.Equal(t, backdated, doc.Request, "the plan keeps the request for prepare")
}

func TestPlanWithoutInputsDoesNotAskForCapabilities(t *testing.T) {
	t.Parallel()

	// Arrange
	fake := &fakeEngine{capabilitiesErr: errUnused, plan: planDated("2026-12-06")}
	steps := release.Steps{Engine: fake}

	// Act
	_, err := steps.Plan(t.Context(), engine.Request{Override: engine.OverrideWith(engine.BumpPatch)})

	// Assert
	require.NoError(t, err)
	assert.Zero(t, fake.askedForCapabilities)
}

func TestPlanRefusesAnInputBeforeTheEnginePlans(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		capabilities engine.Capabilities
		want         engine.Input
	}{
		{name: "an engine without inputs refuses the first one", want: engine.InputDate},
		{name: "an engine that takes dates refuses force", capabilities: takesDate, want: engine.InputForce},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			fake := &fakeEngine{capabilities: tt.capabilities}
			steps := release.Steps{Engine: fake}

			// Act
			_, err := steps.Plan(t.Context(), backdated)

			// Assert
			assert.Equal(t, &engine.UnsupportedInputError{Input: tt.want}, err)
			assert.Empty(t, fake.planned, "the engine planned nothing")
		})
	}
}

func TestPlanReportsCapabilitiesThatTheEngineCannotTell(t *testing.T) {
	t.Parallel()

	// Arrange
	incompatible := &engine.IncompatibleEngineError{Op: engine.OpCapabilities}
	fake := &fakeEngine{capabilitiesErr: incompatible}
	steps := release.Steps{Engine: fake}

	// Act
	_, err := steps.Plan(t.Context(), backdated)

	// Assert
	require.ErrorIs(t, err, incompatible)
	assert.Empty(t, fake.planned)
}

func TestPlanRefusesAReleaseWithAnotherDateThanTheInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  engine.Date
		want *engine.DateMismatchError
	}{
		{
			name: "another date",
			got:  "2026-12-06",
			want: &engine.DateMismatchError{
				Op:        engine.OpPlan,
				Requested: "2026-01-02",
				Got:       new(engine.Date("2026-12-06")),
			},
		},
		{
			name: "no date",
			want: &engine.DateMismatchError{Op: engine.OpPlan, Requested: "2026-01-02"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			fake := &fakeEngine{capabilities: takesBoth, plan: planDated(tt.got)}
			steps := release.Steps{Engine: fake}

			// Act
			_, err := steps.Plan(t.Context(), backdated)

			// Assert
			assert.Equal(t, tt.want, err)
		})
	}
}

func TestABumpBelowTheFloorIsForceableWhenTheEngineTakesForce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		capabilities    engine.Capabilities
		capabilitiesErr error
		want            bool
	}{
		{name: "the engine takes force", capabilities: takesBoth, want: true},
		{name: "the engine takes no force", capabilities: takesDate, want: false},
		{name: "the engine can't tell", capabilitiesErr: errUnused, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			belowFloor := &engine.BelowFloorError{Op: engine.OpPlan, Requested: engine.BumpPatch}
			fake := &fakeEngine{
				capabilities:    tt.capabilities,
				capabilitiesErr: tt.capabilitiesErr,
				planErr:         belowFloor,
			}
			steps := release.Steps{Engine: fake}
			request := engine.Request{Override: engine.OverrideWith(engine.BumpPatch)}

			// Act
			_, err := steps.Plan(t.Context(), request)

			// Assert
			require.ErrorIs(t, err, belowFloor)
			assert.Equal(t, tt.want, belowFloor.Forceable)
		})
	}
}

func TestNotesRendersTheNotesOfAVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		version     engine.Version
		wantVersion engine.Version
		wantNotes   string
	}{
		{name: "a version", version: "1.4.2", wantVersion: "1.4.2", wantNotes: "tag: Fixed a bug.\n"},
		{name: "the latest release", version: "", wantVersion: "1.5.0", wantNotes: "tag: Added a thing.\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			fake := &fakeEngine{
				latest: &engine.Latest{Version: "1.5.0", Tag: "v1.5.0"},
				notes: map[engine.Version]string{
					"1.4.2": "Fixed a bug.\n",
					"1.5.0": "Added a thing.\n",
				},
			}
			steps := release.Steps{Engine: fake}

			// Act
			version, notes, err := steps.Notes(t.Context(), tt.version, engine.NotesTag)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantVersion, version)
			assert.Equal(t, tt.wantNotes, notes)
		})
	}
}

func TestNotesFailWithoutARelease(t *testing.T) {
	t.Parallel()

	// Arrange
	steps := release.Steps{Engine: &fakeEngine{}}

	// Act
	_, _, latestErr := steps.Notes(t.Context(), "", engine.NotesMarkdown)
	_, _, unknownErr := steps.Notes(t.Context(), "9.9.9", engine.NotesMarkdown)

	// Assert
	assert.Equal(t, &release.NoReleaseError{Step: release.StepNotes}, latestErr)
	assert.EqualError(t, latestErr, "notes: the engine has no release yet")
	assert.Equal(t, &engine.UnknownVersionError{Version: "9.9.9"}, unknownErr)
}
