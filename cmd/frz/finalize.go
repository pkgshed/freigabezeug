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

	if !finalized.Created {
		return rt.printText(fmt.Sprintf("Tag %s of release %s is on commit %s already, so there is nothing to do.\n",
			finalized.Release.Tag, finalized.Release.Version, finalized.Commit))
	}

	return rt.printText(fmt.Sprintf("Tagged commit %s as %s, for release %s.\n",
		finalized.Commit, rt.strong(string(finalized.Release.Tag)), finalized.Release.Version))
}
