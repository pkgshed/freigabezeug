package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/grundzeug/cliapp"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/release"
)

type releaseCmd struct {
	requestFlags `embed:""`

	DryRun bool `short:"n" name:"dry-run" help:"Run the checks and print the steps, but change nothing."`
}

func (*releaseCmd) Help() string {
	return "Plans, prepares, commits as \"release VERSION\", and finalizes in one go, " +
		"and stops at the first failure. " +
		"Before the commit, only the engine, the replacements, and the afterWrite hook write, " +
		"and the commit holds what they wrote. " +
		"When tagging fails after the commit, the error names the untagged commit, " +
		"the file that keeps the tag message, and the command that finishes the release. " +
		"--dry-run runs the checks that come before the write, including the check command " +
		"of the tag helper, prints what the release would do, and changes nothing. " +
		"It runs no hook, and with --json it prints the plan document, as \"frz plan --json\" does. " +
		"--date and --force are inputs of the engine, as for plan."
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
	cfg, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	if c.DryRun {
		doc, dryRunErr := steps.DryRun(ctx, c.request())
		if dryRunErr != nil {
			return dryRunErr
		}

		return rt.printDryRun(doc, prepareExtrasOf(cfg))
	}

	released, err := steps.Release(ctx, c.request())
	if err != nil {
		return err
	}

	return rt.printReleased(released)
}

func (rt *runtime) printReleased(released release.Released) error {
	if rt.json {
		return rt.PrintJSON(releasedJSON{
			Version: released.Release.Version,
			Tag:     released.Release.Tag,
			Bump:    released.Release.Bump,
			Commit:  string(released.Commit),
			Updated: nonNil(released.Updated),
		})
	}

	paint := rt.Palette()
	rt.Println(fmt.Sprintf("%s %s as %s in commit %s", paint.Success("released"),
		paint.Number(string(released.Release.Version)), paint.Literal(string(released.Release.Tag)),
		paint.Literal(string(released.Commit))))

	return nil
}

// printDryRun prints the checks that a dry run passed and what the release
// would do. In JSON mode, it prints the plan document, as plan does.
func (rt *runtime) printDryRun(doc planfile.Document, extras prepareExtras) error {
	if rt.json {
		data, err := planfile.Marshal(doc)
		if err != nil {
			return err
		}

		return rt.WriteJSON(data)
	}

	paint := rt.Palette()
	lines := []string{plannedLine(paint, doc)}
	lines = append(lines, dryRunChecks(paint, doc.Plan, extras)...)
	lines = append(lines, "", paint.Commands(`"frz release" would, without --dry-run:`))

	for i, step := range releaseSteps(paint, doc.Plan, extras) {
		lines = append(lines, fmt.Sprintf("  %d. %s", i+1, step))
	}

	rt.PrintLines(lines)

	return nil
}

// dryRunChecks lists the checks that a dry run passed.
func dryRunChecks(paint cliapp.Palette, plan engine.Plan, extras prepareExtras) []string {
	checked := paint.Success("checked")
	lines := []string{
		checked + " that the working tree is clean",
		fmt.Sprintf("%s that the tag %s is new", checked, paint.Literal(string(plan.Next.Tag))),
	}

	if extras.tagHelperCheck {
		lines = append(lines, paint.Success("ran")+" the check command of the tag helper")
	}

	if len(extras.replaced) > 0 {
		lines = append(lines, checked+" the replacements in "+listOf(paint, extras.replaced))
	}

	if extras.beforeWrite > 0 || extras.afterWrite > 0 {
		lines = append(lines, checked+" that the commands of the hooks render")
	}

	return lines
}

// releaseSteps lists what release does after its checks passed.
func releaseSteps(paint cliapp.Palette, plan engine.Plan, extras prepareExtras) []string {
	planned := string(plan.Next.Version)

	var steps []string
	if extras.beforeWrite > 0 {
		before := runHook(hooks.BeforeWrite, extras.beforeWrite)
		steps = append(steps, before+", which must leave the working tree as it found it")
	}

	steps = append(steps, "have the engine write "+paint.Number(planned))

	if len(extras.replaced) > 0 {
		steps = append(steps, "update the version in "+listOf(paint, extras.replaced))
	}

	if extras.afterWrite > 0 {
		steps = append(steps, runHook(hooks.AfterWrite, extras.afterWrite))
	}

	tag := paint.Literal(string(plan.Next.Tag))
	steps = append(steps,
		fmt.Sprintf("commit as %s", paint.Literal(`"release `+planned+`"`)),
		fmt.Sprintf("tag the commit as %s through the tag helper", tag),
	)

	return steps
}
