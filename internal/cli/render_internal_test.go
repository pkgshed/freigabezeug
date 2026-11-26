package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/output"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/release"
)

const testCommit = "373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d"

var nextRelease = &engine.Proposal{
	Release: engine.Release{Version: "1.5.0", Tag: "v1.5.0"},
	Bump:    engine.BumpMinor,
}

var previousRelease = &engine.Release{Version: "1.4.2", Tag: "v1.4.2"}

func TestRenderOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		golden   string
		json     bool
		terminal bool
		print    func(p output.Printer) error
	}{
		{
			golden: "plan-release.txt",
			print: func(p output.Printer) error {
				doc := planfile.Document{Plan: engine.Plan{Next: nextRelease, Previous: previousRelease, State: "wlz1:s"}}

				return printPlan(p, doc, false)
			},
		},
		{
			golden: "plan-release-with-check-and-override.txt",
			print: func(p output.Printer) error {
				doc := planfile.Document{
					Override: engine.OverrideWith(engine.BumpMinor),
					Plan:     engine.Plan{Next: nextRelease, State: "wlz1:s"},
				}

				return printPlan(p, doc, true)
			},
		},
		{
			golden: "plan-nothing.txt",
			print: func(p output.Printer) error {
				return printPlan(p, planfile.Document{Plan: engine.Plan{Previous: previousRelease, State: "wlz1:s"}}, false)
			},
		},
		{
			golden: "plan-release.json",
			json:   true,
			print: func(p output.Printer) error {
				doc := planfile.Document{Plan: engine.Plan{Next: nextRelease, Previous: previousRelease, State: "wlz1:s"}}

				return printPlan(p, doc, false)
			},
		},
		{
			golden:   "plan-release-terminal.json",
			json:     true,
			terminal: true,
			print: func(p output.Printer) error {
				doc := planfile.Document{Plan: engine.Plan{Next: nextRelease, Previous: previousRelease, State: "wlz1:s"}}

				return printPlan(p, doc, false)
			},
		},
		{
			golden: "prepared.txt",
			print:  func(p output.Printer) error { return printPrepared(p, *nextRelease) },
		},
		{
			golden: "prepared.json",
			json:   true,
			print:  func(p output.Printer) error { return printPrepared(p, *nextRelease) },
		},
		{
			golden: "finalized-created.txt",
			print: func(p output.Printer) error {
				return printFinalized(p, release.Finalized{Release: nextRelease.Release, Commit: testCommit, Created: true})
			},
		},
		{
			golden: "finalized-existing.txt",
			print: func(p output.Printer) error {
				return printFinalized(p, release.Finalized{Release: nextRelease.Release, Commit: testCommit})
			},
		},
		{
			golden: "finalized.json",
			json:   true,
			print: func(p output.Printer) error {
				return printFinalized(p, release.Finalized{Release: nextRelease.Release, Commit: testCommit, Created: true})
			},
		},
		{
			golden: "released.txt",
			print: func(p output.Printer) error {
				return printReleased(p, release.Released{Release: *nextRelease, Commit: testCommit})
			},
		},
		{
			golden: "released.json",
			json:   true,
			print: func(p output.Printer) error {
				return printReleased(p, release.Released{Release: *nextRelease, Commit: testCommit})
			},
		},
		{
			golden: "checked.txt",
			print:  func(p output.Printer) error { return printChecked(p, "origin/main") },
		},
		{
			golden: "checked.json",
			json:   true,
			print:  func(p output.Printer) error { return printChecked(p, "origin/main") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Arrange
			var stdout bytes.Buffer
			printer := output.New(&stdout, output.Options{JSON: tt.json, Terminal: tt.terminal, NoColor: true})

			// Act
			err := tt.print(printer)

			// Assert
			require.NoError(t, err)
			golden.Assert(t, stdout.String(), tt.golden)
		})
	}
}
