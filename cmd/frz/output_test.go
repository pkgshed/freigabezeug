package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
	"github.com/pkgshed/freigabezeug/internal/terminal"
)

const testCommit = "373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d"

var nextRelease = &engine.Proposal{
	Version: "1.5.0",
	Tag:     "v1.5.0",
	Bump:    engine.BumpMinor,
	Date:    new(engine.Date("2026-11-26")),
}

var previousRelease = &engine.Release{Version: "1.4.2", Tag: "v1.4.2"}

var planWithRelease = planfile.Document{
	Plan: engine.Plan{Next: nextRelease, Previous: previousRelease, State: "wlz1:s"},
}

// outputCase prints one result of a command.
type outputCase struct {
	golden   string
	json     bool
	terminal bool
	painted  bool
	print    func(rt *runtime) error
}

var outputCases = []outputCase{
	{
		golden: "plan-release.txt",
		print:  func(rt *runtime) error { return rt.printPlan(planWithRelease, prepareExtras{}) },
	},
	{
		golden: "plan-release-with-check-and-override.txt",
		print: func(rt *runtime) error {
			doc := planfile.Document{
				Request: engine.Request{Override: engine.OverrideWith(engine.BumpMinor)},
				Plan:    engine.Plan{Next: nextRelease, State: "wlz1:s"},
			}

			return rt.printPlan(doc, prepareExtras{tagHelperCheck: true})
		},
	},
	{
		golden: "plan-nothing.txt",
		print: func(rt *runtime) error {
			nothing := planfile.Document{Plan: engine.Plan{Previous: previousRelease, State: "wlz1:s"}}

			return rt.printPlan(nothing, prepareExtras{})
		},
	},
	{
		golden: "plan-release.json",
		json:   true,
		print:  func(rt *runtime) error { return rt.printPlan(planWithRelease, prepareExtras{}) },
	},
	{
		golden:   "plan-release-terminal.json",
		json:     true,
		terminal: true,
		print:    func(rt *runtime) error { return rt.printPlan(planWithRelease, prepareExtras{}) },
	},
	{
		golden:   "plan-release-painted.json",
		json:     true,
		terminal: true,
		painted:  true,
		print:    func(rt *runtime) error { return rt.printPlan(planWithRelease, prepareExtras{}) },
	},
	{
		golden:  "plan-release-painted.txt",
		painted: true,
		print: func(rt *runtime) error {
			extras := prepareExtras{tagHelperCheck: true, replaced: []string{"package.json"}}

			return rt.printPlan(planWithRelease, extras)
		},
	},
	{
		golden: "prepared.txt",
		print:  func(rt *runtime) error { return rt.printPrepared(release.Prepared{Release: *nextRelease}) },
	},
	{
		golden: "prepared.json",
		json:   true,
		print:  func(rt *runtime) error { return rt.printPrepared(release.Prepared{Release: *nextRelease}) },
	},
	{
		golden: "prepared-with-replacements.txt",
		print: func(rt *runtime) error {
			return rt.printPrepared(release.Prepared{
				Release: *nextRelease,
				Updated: []string{"package.json", "Cargo.toml"},
			})
		},
	},
	{
		golden: "prepared-with-replacements.json",
		json:   true,
		print: func(rt *runtime) error {
			return rt.printPrepared(release.Prepared{
				Release: *nextRelease,
				Updated: []string{"package.json", "Cargo.toml"},
			})
		},
	},
	{
		golden: "plan-release-with-replacements.txt",
		print: func(rt *runtime) error {
			extras := prepareExtras{replaced: []string{"package.json", "Cargo.toml", "README.md"}}

			return rt.printPlan(planWithRelease, extras)
		},
	},
	{
		golden: "plan-release-with-hooks.txt",
		print: func(rt *runtime) error {
			extras := prepareExtras{
				replaced:    []string{"package.json"},
				beforeWrite: 1,
				afterWrite:  2,
			}

			return rt.printPlan(planWithRelease, extras)
		},
	},
	{
		golden: "plan-release-with-inputs.txt",
		print: func(rt *runtime) error {
			doc := planWithRelease
			doc.Request = engine.Request{
				Override: engine.OverrideWith(engine.BumpMinor),
				Inputs:   engine.Inputs{Date: nextRelease.Date, Force: true},
			}

			return rt.printPlan(doc, prepareExtras{})
		},
	},
	{
		golden: "plan-release-with-inputs.json",
		json:   true,
		print: func(rt *runtime) error {
			doc := planWithRelease
			doc.Request = engine.Request{
				Override: engine.OverrideWith(engine.BumpMinor),
				Inputs:   engine.Inputs{Date: nextRelease.Date, Force: true},
			}

			return rt.printPlan(doc, prepareExtras{})
		},
	},
	{
		golden: "release-dry-run.txt",
		print: func(rt *runtime) error {
			return rt.printDryRun(planWithRelease, prepareExtras{})
		},
	},
	{
		golden: "release-dry-run-with-extras.txt",
		print: func(rt *runtime) error {
			extras := prepareExtras{
				tagHelperCheck: true,
				replaced:       []string{"package.json", "Cargo.toml"},
				beforeWrite:    1,
				afterWrite:     2,
			}

			return rt.printDryRun(planWithRelease, extras)
		},
	},
	{
		golden: "notes.md",
		print: func(rt *runtime) error {
			notes := "## 1.5.0 (2026-11-26)\n\n- Added the thing.\n"

			return rt.printNotes("1.5.0", engine.NotesMarkdown, notes)
		},
	},
	{
		golden: "notes.json",
		json:   true,
		print: func(rt *runtime) error {
			return rt.printNotes("1.5.0", engine.NotesTag, "release v1.5.0\n\n- Added the thing.\n")
		},
	},
	{
		golden: "finalized-created.txt",
		print: func(rt *runtime) error {
			return rt.printFinalized(release.Finalized{
				Release: nextRelease.Release,
				Commit:  testCommit,
				Created: true,
			})
		},
	},
	{
		golden: "finalized-existing.txt",
		print: func(rt *runtime) error {
			return rt.printFinalized(release.Finalized{Release: nextRelease.Release, Commit: testCommit})
		},
	},
	{
		golden: "finalized.json",
		json:   true,
		print: func(rt *runtime) error {
			return rt.printFinalized(release.Finalized{
				Release: nextRelease.Release,
				Commit:  testCommit,
				Created: true,
			})
		},
	},
	{
		golden: "released.txt",
		print: func(rt *runtime) error {
			return rt.printReleased(release.Released{Release: *nextRelease, Commit: testCommit})
		},
	},
	{
		golden:  "released-painted.txt",
		painted: true,
		print: func(rt *runtime) error {
			return rt.printReleased(release.Released{Release: *nextRelease, Commit: testCommit})
		},
	},
	{
		golden: "released.json",
		json:   true,
		print: func(rt *runtime) error {
			return rt.printReleased(release.Released{Release: *nextRelease, Commit: testCommit})
		},
	},
	{
		golden: "checked.txt",
		print:  func(rt *runtime) error { return rt.printChecked("origin/main", nil) },
	},
	{
		golden: "checked-with-replacements.txt",
		print: func(rt *runtime) error {
			return rt.printChecked("origin/main", []string{"package.json", "Cargo.toml"})
		},
	},
	{
		golden: "checked.json",
		json:   true,
		print:  func(rt *runtime) error { return rt.printChecked("origin/main", nil) },
	},
	{
		golden: "setup-detected.txt",
		print: func(rt *runtime) error {
			engine := engineChoice{spec: wandelzeug, detected: true}

			return rt.printSetup("/project/.changes/freigabezeug.yaml", engine, taghelper.PresetGit)
		},
	},
	{
		golden: "setup-needs-init.txt",
		print: func(rt *runtime) error {
			engine := engineChoice{spec: wandelzeug, needsInit: true}

			return rt.printSetup("/project/.changes/freigabezeug.yaml", engine, taghelper.PresetSemverkzeug)
		},
	},
	{
		golden: "setup-custom.txt",
		print: func(rt *runtime) error {
			command := config.CommandEngine{Command: []string{"./tools/my engine", "--fast"}}
			engine := engineChoice{spec: command}

			return rt.printSetup("/project/.changes/freigabezeug.yaml", engine, taghelper.PresetGit)
		},
	},
	{
		golden:  "setup-painted.txt",
		painted: true,
		print: func(rt *runtime) error {
			engine := engineChoice{spec: wandelzeug, needsInit: true}

			return rt.printSetup("/project/.changes/freigabezeug.yaml", engine, taghelper.PresetGit)
		},
	},
}

// TestPrintOutput compares what each command prints with a golden file,
// which holds stdout, and the notes on stderr after a separator.
func TestPrintOutput(t *testing.T) {
	t.Parallel()

	for _, tt := range outputCases {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			// Arrange
			rt := newTestRuntime()
			rt.json = tt.json
			rt.stdoutIsTerminal = tt.terminal
			if tt.painted {
				rt.painter = terminal.ActivePainter()
				rt.stderrPainter = terminal.ActivePainter()
			}

			// Act
			err := tt.print(rt.runtime)

			// Assert
			require.NoError(t, err)
			output := rt.stdout.String()
			if rt.stderr.Len() > 0 {
				output += "--- stderr ---\n" + rt.stderr.String()
			}

			golden.Assert(t, output, tt.golden)
		})
	}
}

func TestDryRunPrintsThePlanDocumentAsJSON(t *testing.T) {
	t.Parallel()

	// Arrange
	dryRun := newTestRuntime()
	dryRun.json = true
	plan := newTestRuntime()
	plan.json = true

	// Act
	dryRunErr := dryRun.printDryRun(planWithRelease, prepareExtras{tagHelperCheck: true})
	planErr := plan.printPlan(planWithRelease, prepareExtras{tagHelperCheck: true})

	// Assert
	require.NoError(t, dryRunErr)
	require.NoError(t, planErr)
	assert.Equal(t, plan.stdout.String(), dryRun.stdout.String())
	assert.Empty(t, dryRun.stderr.String())
}
