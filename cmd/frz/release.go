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

func (*releaseCmd) Help() string {
	return "Plans, prepares, commits as \"release VERSION\", and finalizes in one go, " +
		"and stops at the first failure. " +
		"Before the commit, only the engine, the replacements, and the afterWrite hook write, " +
		"and the commit holds what they wrote. " +
		"When tagging fails after the commit, the error names the untagged commit, " +
		"the file that keeps the tag message, and the command that finishes the release."
}

// releasedJSON is the release that "release --json" prints.
type releasedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
	Commit  string         `json:"commit"`
	Updated []string       `json:"updated"`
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
			Updated: nonNil(released.Updated),
		})
	}

	paint := rt.palette()
	rt.println(fmt.Sprintf("%s %s as %s in commit %s", paint.success("released"),
		paint.number(string(released.Release.Version)), paint.literal(string(released.Release.Tag)),
		paint.literal(string(released.Commit))))

	return nil
}
