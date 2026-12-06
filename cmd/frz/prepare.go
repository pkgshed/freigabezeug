package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/release"
)

type prepareCmd struct {
	Plan string `required:"" placeholder:"FILE" help:"The plan file that \"frz plan --out FILE\" stored."`
}

func (*prepareCmd) Help() string {
	return "Has the engine write the release of a plan file, " +
		"provided that the change data of the engine still has the state of the plan, " +
		"and that the release gets the version of the plan. " +
		"It first refuses a working tree with changes or untracked files, " +
		"and a planned tag that exists already, " +
		"runs the check command of the tag helper, " +
		"checks that the replacements apply, " +
		"and runs the beforeWrite hook, which must leave the working tree as it found it. " +
		"After the engine wrote the release, " +
		"it updates the files of the replacements and runs the afterWrite hook. " +
		"prepare doesn't commit. " +
		"A stale plan fails with exit status 4 and changes nothing. " +
		"A failed hook command fails with exit status 11."
}

// preparedJSON is the release that "prepare --json" prints, with the files
// that the replacements updated.
type preparedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
	Updated []string       `json:"updated"`
}

func (c *prepareCmd) Run(ctx context.Context, rt *runtime) error {
	path, err := rt.Resolve(c.Plan)
	if err != nil {
		return err
	}

	doc, err := planfile.Read(path)
	if err != nil {
		return err
	}

	_, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	prepared, err := steps.Prepare(ctx, doc)
	if err != nil {
		return err
	}

	return rt.printPrepared(prepared)
}

func (rt *runtime) printPrepared(prepared release.Prepared) error {
	written := prepared.Release
	if rt.json {
		return rt.PrintJSON(preparedJSON{
			Version: written.Version,
			Tag:     written.Tag,
			Bump:    written.Bump,
			Updated: nonNil(prepared.Updated),
		})
	}

	paint := rt.Palette()
	rt.Println(fmt.Sprintf("%s %s with tag %s%s, a %s bump, through the engine",
		paint.Change("wrote"), paint.Number(string(written.Version)), paint.Literal(string(written.Tag)),
		dated(paint, written.Date), written.Bump))

	for _, path := range prepared.Updated {
		rt.Println(paint.Change("updated") + " " + paint.Literal(path))
	}

	rt.Note(`nothing is committed yet, so commit the release, then run "frz finalize"`)

	return nil
}

// nonNil returns an empty list for nil, so that JSON shows [] instead of
// null for a list without entries.
func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}

	return items
}
