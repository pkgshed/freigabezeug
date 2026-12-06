package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
)

type finalizeCmd struct {
	Commit string `default:"HEAD" placeholder:"REV" help:"The release commit, which must be checked out in a clean working tree."`
}

func (*finalizeCmd) Help() string {
	return "Tags the release commit with the latest release of the engine, through the tag helper, " +
		"with the notes of the engine as the tag message. " +
		"The commit must be checked out in a clean working tree, " +
		"because the engine reads only the working tree. " +
		"A tag that exists already on the commit leaves nothing to do. " +
		"A tag on another commit fails with exit status 9."
}

// finalizedJSON is the release that "finalize --json" prints.
type finalizedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Commit  string         `json:"commit"`
	Created bool           `json:"created"`
}

func (c *finalizeCmd) Run(ctx context.Context, rt *runtime) error {
	_, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	finalized, err := steps.Finalize(ctx, c.Commit)
	if err != nil {
		return err
	}

	return rt.printFinalized(finalized)
}

func (rt *runtime) printFinalized(finalized release.Finalized) error {
	if rt.json {
		return rt.printJSON(finalizedJSON{
			Version: finalized.Release.Version,
			Tag:     finalized.Release.Tag,
			Commit:  string(finalized.Commit),
			Created: finalized.Created,
		})
	}

	paint := rt.palette()
	verb := paint.success("tagged")
	if !finalized.Created {
		verb = paint.muted("kept")
	}

	rt.println(fmt.Sprintf("%s %s as %s in commit %s", verb,
		paint.number(string(finalized.Release.Version)), paint.literal(string(finalized.Release.Tag)),
		paint.literal(string(finalized.Commit))))

	return nil
}
