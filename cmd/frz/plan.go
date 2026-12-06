package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/pkgshed/grundzeug/cliapp"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/planfile"
)

type planCmd struct {
	requestFlags `embed:""`

	Out string `placeholder:"FILE" help:"Store the plan in FILE for \"frz prepare --plan FILE\"."`
}

func (*planCmd) Help() string {
	return "Asks the engine for the next release and prints it with what prepare would do, " +
		"without changing anything. " +
		"It also checks that the replacements apply and that the commands of the hooks render. " +
		"--out stores the plan as a plan file for prepare, byte for byte what --json prints. " +
		"With nothing to release, plan prints nothing on stdout, says so on stderr, " +
		"and exits with status 0. " +
		"A bump below the bump that the unreleased changes need fails with exit status 6, " +
		"unless --force comes with it. " +
		"--date and --force are inputs of the engine: an engine that doesn't take one " +
		"fails with exit status 12 before anything runs."
}

func (c *planCmd) Run(ctx context.Context, rt *runtime) error {
	cfg, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	doc, err := steps.Plan(ctx, c.request())
	if err != nil {
		return err
	}

	if c.Out != "" {
		path, err := rt.Resolve(c.Out)
		if err != nil {
			return err
		}

		if err := planfile.Write(path, doc); err != nil {
			return err
		}
	}

	return rt.printPlan(doc, prepareExtrasOf(cfg))
}

// prepareExtras is what prepare does besides having the engine write: the
// check of the tag helper, the files of the replacements, and the number
// of commands of each hook.
type prepareExtras struct {
	tagHelperCheck bool
	replaced       []string
	beforeWrite    int
	afterWrite     int
}

// prepareExtrasOf reads the extras of prepare from the configuration.
func prepareExtrasOf(cfg config.Config) prepareExtras {
	return prepareExtras{
		tagHelperCheck: cfg.TagHelper.HasCheck(),
		replaced:       cfg.Replacements.Paths(),
		beforeWrite:    cfg.Hooks.Len(hooks.BeforeWrite),
		afterWrite:     cfg.Hooks.Len(hooks.AfterWrite),
	}
}

// printPlan prints the plan document, which is the plan file itself in
// JSON mode. Without a release, it notes so on stderr, as "wlz next" does.
func (rt *runtime) printPlan(doc planfile.Document, extras prepareExtras) error {
	if rt.json {
		data, err := planfile.Marshal(doc)
		if err != nil {
			return err
		}

		return rt.WriteJSON(data)
	}

	if doc.Plan.Next == nil {
		rt.Note(nothingToRelease(doc.Plan.Previous))

		return nil
	}

	rt.PrintLines(planLines(rt.Palette(), doc, extras))

	return nil
}

func nothingToRelease(previous *engine.Release) string {
	if previous == nil {
		return "nothing to release"
	}

	return fmt.Sprintf("nothing to release after %s", previous.Version)
}

// plannedLine words the planned release, its tag, its date, and its bump,
// and names the options behind a date or a bump that the request set.
func plannedLine(paint cliapp.Palette, doc planfile.Document) string {
	next := doc.Plan.Next

	date := dated(paint, next.Date)
	if doc.Request.Inputs.Date != nil {
		date += " by --date"
	}

	return fmt.Sprintf("%s %s with tag %s%s, %s",
		paint.Success("planned"), paint.Number(string(next.Version)), paint.Literal(string(next.Tag)),
		date, describeBump(paint, next.Bump, doc.Request, doc.Plan.Previous))
}

func planLines(paint cliapp.Palette, doc planfile.Document, extras prepareExtras) []string {
	plan := doc.Plan

	lines := []string{
		plannedLine(paint, doc),
		fmt.Sprintf("%s %s", paint.Muted("state"), paint.Literal(string(plan.State))),
		"",
		paint.Commands(`"frz prepare --plan FILE" would, without a commit:`),
	}

	for i, step := range prepareSteps(paint, plan, extras) {
		lines = append(lines, fmt.Sprintf("  %d. %s", i+1, step))
	}

	return lines
}

// dated words the release date, when the engine reports one.
func dated(paint cliapp.Palette, date *engine.Date) string {
	if date == nil {
		return ""
	}

	return ", dated " + paint.Number(string(*date))
}

// describeBump words the bump of the next release and what it follows.
func describeBump(paint cliapp.Palette, bump engine.Bump, request engine.Request, previous *engine.Release) string {
	how := ""
	if _, ok := request.Override.Bump(); ok {
		how = " by override"
		if request.Inputs.Force {
			how += " with --force"
		}
	}

	if previous == nil {
		return fmt.Sprintf("a %s bump%s, as the first release", bump, how)
	}

	return fmt.Sprintf("a %s bump%s after %s", bump, how, paint.Number(string(previous.Version)))
}

// prepareSteps lists what prepare does with a plan that has a release.
func prepareSteps(paint cliapp.Palette, plan engine.Plan, extras prepareExtras) []string {
	steps := []string{
		"refuse a working tree with changes or untracked files",
		fmt.Sprintf("refuse to run if the tag %s exists already", paint.Literal(string(plan.Next.Tag))),
	}

	if extras.tagHelperCheck {
		steps = append(steps, "run the check command of the tag helper")
	}

	if extras.beforeWrite > 0 {
		before := runHook(hooks.BeforeWrite, extras.beforeWrite)
		steps = append(steps, before+", which must leave the working tree as it found it")
	}

	write := fmt.Sprintf("have the engine write %s, provided that its change data still has the state %s",
		paint.Number(string(plan.Next.Version)), paint.Literal(string(plan.State)))
	steps = append(steps, write)

	if len(extras.replaced) > 0 {
		steps = append(steps, "update the version in "+listOf(paint, extras.replaced))
	}

	if extras.afterWrite > 0 {
		steps = append(steps, runHook(hooks.AfterWrite, extras.afterWrite))
	}

	return steps
}

// runHook words running the commands of a hook, as in "run the 2 commands
// of the afterWrite hook".
func runHook(hook hooks.Hook, commands int) string {
	if commands == 1 {
		return fmt.Sprintf("run the command of the %s hook", hook)
	}

	return fmt.Sprintf("run the %d commands of the %s hook", commands, hook)
}

// listOf words a list of paths, as in "a, b, and c".
func listOf(paint cliapp.Palette, paths []string) string {
	painted := make([]string, len(paths))
	for i, path := range paths {
		painted[i] = paint.Literal(path)
	}

	switch len(painted) {
	case 1:
		return painted[0]
	case 2:
		return painted[0] + " and " + painted[1]
	default:
		return strings.Join(painted[:len(painted)-1], ", ") + ", and " + painted[len(painted)-1]
	}
}
