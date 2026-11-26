package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
)

type planCmd struct {
	Bump *bumpValue `arg:"" optional:"" help:"Override the bump: major, minor, or patch. Without one, the engine decides."`
	Out  string     `placeholder:"FILE" help:"Store the plan in FILE for \"frz prepare --plan FILE\"."`
}

func (*planCmd) Help() string {
	return "Asks the engine for the next release and prints it with what prepare would do, without changing anything. --out stores the plan as a plan file for prepare, byte for byte what --json prints. With nothing to release, plan prints nothing on stdout, says so on stderr, and exits with status 0. A bump below the bump that the unreleased changes need fails with exit status 6."
}

func (c *planCmd) Run(ctx context.Context, rt *runtime) error {
	cfg, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	doc, err := steps.Plan(ctx, c.Bump.override())
	if err != nil {
		return err
	}

	if c.Out != "" {
		path, err := rt.resolve(c.Out)
		if err != nil {
			return err
		}

		if err := planfile.Write(path, doc); err != nil {
			return err
		}
	}

	extras := prepareExtras{tagHelperCheck: cfg.TagHelper.HasCheck(), replaced: cfg.Replacements.Paths()}

	return rt.printPlan(doc, extras)
}

// prepareExtras is what prepare does besides having the engine write: the
// check of the tag helper, and the files of the replacements.
type prepareExtras struct {
	tagHelperCheck bool
	replaced       []string
}

// printPlan prints the plan document, which is the plan file itself in
// JSON mode. Without a release, it notes so on stderr, as "wlz next" does.
func (rt *runtime) printPlan(doc planfile.Document, extras prepareExtras) error {
	if rt.json {
		data, err := planfile.Marshal(doc)
		if err != nil {
			return err
		}

		return rt.writeJSON(data)
	}

	if doc.Plan.Next == nil {
		rt.note(nothingToRelease(doc.Plan.Previous))

		return nil
	}

	rt.printLines(planLines(rt.palette(), doc, extras))

	return nil
}

func nothingToRelease(previous *engine.Release) string {
	if previous == nil {
		return "nothing to release"
	}

	return fmt.Sprintf("nothing to release after %s", previous.Version)
}

func planLines(paint palette, doc planfile.Document, extras prepareExtras) []string {
	plan := doc.Plan
	next := plan.Next

	lines := []string{
		fmt.Sprintf("%s %s with tag %s%s, %s",
			paint.success("planned"), paint.number(string(next.Version)), paint.literal(string(next.Tag)),
			dated(paint, next.Date), describeBump(paint, next.Bump, doc.Override, plan.Previous)),
		fmt.Sprintf("%s %s", paint.muted("state"), paint.literal(string(plan.State))),
		"",
		paint.commands(`"frz prepare --plan FILE" would, without a commit:`),
	}

	for i, step := range prepareSteps(paint, plan, extras) {
		lines = append(lines, fmt.Sprintf("  %d. %s", i+1, step))
	}

	return lines
}

// dated words the release date, when the engine reports one.
func dated(paint palette, date *engine.Date) string {
	if date == nil {
		return ""
	}

	return ", dated " + paint.number(string(*date))
}

// describeBump words the bump of the next release and what it follows.
func describeBump(paint palette, bump engine.Bump, override engine.Override, previous *engine.Release) string {
	how := ""
	if _, ok := override.Bump(); ok {
		how = " by override"
	}

	if previous == nil {
		return fmt.Sprintf("a %s bump%s, as the first release", bump, how)
	}

	return fmt.Sprintf("a %s bump%s after %s", bump, how, paint.number(string(previous.Version)))
}

// prepareSteps lists what prepare does with a plan that has a release.
func prepareSteps(paint palette, plan engine.Plan, extras prepareExtras) []string {
	steps := []string{
		"refuse a working tree with changes or untracked files",
		fmt.Sprintf("refuse to run if the tag %s exists already", paint.literal(string(plan.Next.Tag))),
	}

	if extras.tagHelperCheck {
		steps = append(steps, "run the check command of the tag helper")
	}

	write := fmt.Sprintf("have the engine write %s, provided that its inputs still have the state %s",
		paint.number(string(plan.Next.Version)), paint.literal(string(plan.State)))
	steps = append(steps, write)

	if len(extras.replaced) > 0 {
		steps = append(steps, "update the version in "+listOf(paint, extras.replaced))
	}

	return steps
}

// listOf words a list of paths, as in "a, b, and c".
func listOf(paint palette, paths []string) string {
	painted := make([]string, len(paths))
	for i, path := range paths {
		painted[i] = paint.literal(path)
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
