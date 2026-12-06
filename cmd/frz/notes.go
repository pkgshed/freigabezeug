package main

import (
	"context"
	"io"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

type notesCmd struct {
	Version string `arg:"" optional:"" help:"The released version as the engine names it, the latest by default."`
	Format  string `enum:"markdown,tag" default:"markdown" placeholder:"FORMAT" help:"markdown or tag."`
}

func (*notesCmd) Help() string {
	return "Prints the notes of a released version as the engine renders them, " +
		"so that a release workflow can describe a release on a forge without naming the engine. " +
		"markdown suits the description of a release on a forge, and tag the message of a tag. " +
		"A version without notes, such as a baseline from before the engine, fails with exit status 7."
}

// notesJSON is what "notes --json" prints.
type notesJSON struct {
	Version engine.Version     `json:"version"`
	Format  engine.NotesFormat `json:"format"`
	Notes   string             `json:"notes"`
}

func (c *notesCmd) Run(ctx context.Context, rt *runtime) error {
	_, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	format := engine.NotesFormat(c.Format)

	version, notes, err := steps.Notes(ctx, engine.Version(c.Version), format)
	if err != nil {
		return err
	}

	return rt.printNotes(version, format, notes)
}

// printNotes prints the notes as the engine rendered them, unchanged, or
// in JSON mode the object with the version and the format.
func (rt *runtime) printNotes(version engine.Version, format engine.NotesFormat, notes string) error {
	if rt.json {
		return rt.PrintJSON(notesJSON{Version: version, Format: format, Notes: notes})
	}

	_, err := io.WriteString(rt.Stdout, notes)

	return err
}
