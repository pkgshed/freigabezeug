package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
)

type prepareCmd struct {
	Plan string `required:"" placeholder:"FILE" help:"The plan file that \"frz plan --out FILE\" stored."`
}

func (*prepareCmd) Help() string {
	return "Has the engine write the release of a plan file, provided that the inputs of the engine still have the state of the plan, and that the release gets the version of the plan. It first refuses a working tree with changes or untracked files, and a planned tag that exists already, and runs the check command of the tag helper. prepare writes no file itself and doesn't commit. A stale plan fails with exit status 4 and changes nothing."
}

// preparedJSON is the release that "prepare --json" prints.
type preparedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
}

func (c *prepareCmd) Run(ctx context.Context, rt *runtime) error {
	path, err := rt.resolve(c.Plan)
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

	written, err := steps.Prepare(ctx, doc)
	if err != nil {
		return err
	}

	return rt.printPrepared(written)
}

func (rt *runtime) printPrepared(written engine.Proposal) error {
	if rt.json {
		return rt.printJSON(preparedJSON{Version: written.Version, Tag: written.Tag, Bump: written.Bump})
	}

	paint := rt.palette()
	rt.println(fmt.Sprintf("%s %s with tag %s, a %s bump, through the engine",
		paint.change("wrote"), paint.number(string(written.Version)), paint.literal(string(written.Tag)), written.Bump))
	rt.note(`nothing is committed yet, so commit the release, then run "frz finalize"`)

	return nil
}
