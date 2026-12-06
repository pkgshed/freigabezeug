package planfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
)

var documents = []struct {
	golden string
	doc    planfile.Document
}{
	{
		golden: "release.json",
		doc: planfile.Document{
			Request: engine.Request{},
			Plan: engine.Plan{
				Next: &engine.Proposal{
					Version: "1.5.0",
					Tag:     "v1.5.0",
					Bump:    engine.BumpMinor,
					Date:    new(engine.Date("2026-11-26")),
				},
				Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
				State:    "wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY",
			},
		},
	},
	{
		golden: "first-release-with-override.json",
		doc: planfile.Document{
			Request: engine.Request{Override: engine.OverrideWith(engine.BumpMajor)},
			Plan: engine.Plan{
				Next: &engine.Proposal{
					Version: "1.0.0",
					Tag:     "v1.0.0",
					Bump:    engine.BumpMajor,
				},
				State: "wlz1:vzvUXOJCxu2MxTzub6dR8iEGOUeY21ejHkCyngpbteI",
			},
		},
	},
	{
		golden: "release-with-inputs.json",
		doc: planfile.Document{
			Request: engine.Request{
				Override: engine.OverrideWith(engine.BumpPatch),
				Inputs:   engine.Inputs{Date: new(engine.Date("2026-01-02")), Force: true},
			},
			Plan: engine.Plan{
				Next: &engine.Proposal{
					Version: "1.4.3",
					Tag:     "v1.4.3",
					Bump:    engine.BumpPatch,
					Date:    new(engine.Date("2026-01-02")),
				},
				Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
				State:    "wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY",
			},
		},
	},
	{
		golden: "nothing.json",
		doc: planfile.Document{
			Plan: engine.Plan{
				Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
				State:    "wlz1:<&>",
			},
		},
	},
}

func TestMarshal(t *testing.T) {
	t.Parallel()

	for _, tt := range documents {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Act
			got, err := planfile.Marshal(tt.doc)

			// Assert
			require.NoError(t, err)
			golden.AssertBytes(t, got, tt.golden)
		})
	}
}

func TestUnmarshalRoundTrip(t *testing.T) {
	t.Parallel()

	for _, tt := range documents {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Arrange
			data, err := os.ReadFile(filepath.Join("testdata", tt.golden))
			require.NoError(t, err)

			// Act
			got, err := planfile.Unmarshal(data)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.doc, got)
		})
	}
}

func TestUnmarshalRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fixture string
		wantErr string
	}{
		{
			fixture: "invalid/other-format.json",
			wantErr: `unsupported plan format "freigabezeug.plan/2", want "freigabezeug.plan/1"`,
		},
		{fixture: "invalid/no-format.json", wantErr: `unsupported plan format "", want "freigabezeug.plan/1"`},
		{fixture: "invalid/unknown-field.json", wantErr: `json: unknown field "prepare"`},
		{
			fixture: "invalid/partial-release.json",
			wantErr: "want plan.version, plan.tag, and plan.bump all set or all null",
		},
		{
			fixture: "invalid/partial-previous.json",
			wantErr: "want plan.previousVersion and plan.previousTag both set or both null",
		},
		{fixture: "invalid/no-state.json", wantErr: "want a plan.state"},
		{
			fixture: "invalid/bad-override.json",
			wantErr: `override: invalid bump "auto": want major, minor, or patch`,
		},
		{
			fixture: "invalid/bad-bump.json",
			wantErr: `plan.bump: invalid bump "huge": want major, minor, or patch`,
		},
		{fixture: "invalid/trailing-data.json", wantErr: "want nothing after the JSON object"},
		{fixture: "invalid/empty-tag.json", wantErr: "want non-empty strings"},
		{fixture: "invalid/bad-date.json", wantErr: `plan.date: invalid date "2026-11-31": want YYYY-MM-DD`},
		{fixture: "invalid/orphan-date.json", wantErr: "want plan.date null without a release"},
		{fixture: "invalid/no-inputs.json", wantErr: "want inputs"},
		{
			fixture: "invalid/bad-input-date.json",
			wantErr: `inputs.date: invalid date "02.01.2026": want YYYY-MM-DD`,
		},
		{fixture: "invalid/unknown-input.json", wantErr: `json: unknown field "prerelease"`},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()

			// Arrange
			data, err := os.ReadFile(filepath.Join("testdata", tt.fixture))
			require.NoError(t, err)

			// Act
			_, err = planfile.Unmarshal(data)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestWriteAndRead(t *testing.T) {
	t.Parallel()

	// Arrange
	path := filepath.Join(t.TempDir(), "plan.json")
	doc := documents[0].doc

	// Act
	writeErr := planfile.Write(path, doc)
	got, readErr := planfile.Read(path)

	// Assert
	require.NoError(t, writeErr)
	require.NoError(t, readErr)
	assert.Equal(t, doc, got)
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file stays behind")
}

func TestReadNamesTheFile(t *testing.T) {
	t.Parallel()

	// Arrange
	path := filepath.Join("testdata", "invalid", "no-state.json")

	// Act
	_, err := planfile.Read(path)

	// Assert
	target, ok := errors.AsType[*planfile.InvalidError](err)
	require.True(t, ok, "want an InvalidError, got %#v", err)
	assert.Equal(t, path, target.Path)
}
