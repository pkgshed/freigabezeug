package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
)

type releaseCmd struct {
	Bump *bumpValue `arg:"" optional:"" help:"Override the bump: major, minor, or patch. Without one, the engine decides."`
}

// releasedJSON is the release that "release --json" prints.
type releasedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
	Commit  string         `json:"commit"`
}

func (c *releaseCmd) Run(ctx context.Context, rt *runtime) error {
	_, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	released, err := steps.Release(ctx, c.Bump.override())
	if err != nil {
		return err
	}

	return rt.printReleased(released)
}

func (rt *runtime) printReleased(released release.Released) error {
	if rt.json {
		return rt.printJSON(releasedJSON{
			Version: released.Release.Version,
			Tag:     released.Release.Tag,
			Bump:    released.Release.Bump,
			Commit:  string(released.Commit),
		})
	}

	return rt.printText(fmt.Sprintf("Released %s: committed it as %s and tagged that commit as %s.\n",
		rt.strong(string(released.Release.Version)), released.Commit, released.Release.Tag))
}
