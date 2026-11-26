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

	return rt.printText(fmt.Sprintf("The engine wrote release %s (tag %s, bump %s). Nothing is committed yet.\n",
		rt.strong(string(written.Version)), written.Tag, written.Bump))
}
