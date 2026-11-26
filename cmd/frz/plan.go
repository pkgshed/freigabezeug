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

	return rt.printPlan(doc, cfg.TagHelper.HasCheck())
}

// printPlan prints the plan document, which is the plan file itself in
// JSON mode.
func (rt *runtime) printPlan(doc planfile.Document, hasCheck bool) error {
	if !rt.json {
		return rt.printText(rt.planText(doc, hasCheck))
	}

	data, err := planfile.Marshal(doc)
	if err != nil {
		return err
	}

	return rt.writeJSON(data)
}

func (rt *runtime) planText(doc planfile.Document, hasCheck bool) string {
	plan := doc.Plan
	if plan.Next == nil {
		return nothingText(plan)
	}

	var text strings.Builder

	next := plan.Next
	fmt.Fprintf(&text, "Next release:     %s\n", rt.strong(string(next.Version)))
	fmt.Fprintf(&text, "Tag:              %s\n", next.Tag)
	fmt.Fprintf(&text, "Bump:             %s%s\n", next.Bump, overrideNote(doc.Override))
	fmt.Fprintf(&text, "Previous release: %s\n", describe(plan.Previous))
	fmt.Fprintf(&text, "State:            %s\n", plan.State)
	text.WriteString("\nWith this plan, \"frz prepare --plan FILE\" would:\n")

	for i, step := range prepareSteps(plan, hasCheck) {
		fmt.Fprintf(&text, "  %d. %s\n", i+1, step)
	}

	text.WriteString("It would not commit.\n")

	return text.String()
}

func nothingText(plan engine.Plan) string {
	return "Nothing to release.\n" +
		fmt.Sprintf("Latest release: %s\n", describe(plan.Previous)) +
		fmt.Sprintf("State:          %s\n", plan.State)
}

// prepareSteps lists what prepare does with a plan that has a release.
func prepareSteps(plan engine.Plan, hasCheck bool) []string {
	steps := []string{
		"refuse to run unless the working tree is clean",
		fmt.Sprintf("refuse to run if tag %s exists already", plan.Next.Tag),
	}

	if hasCheck {
		steps = append(steps, "run the check command of the tag helper")
	}

	write := fmt.Sprintf("have the engine write release %s, provided that its inputs still have state %s",
		plan.Next.Version, plan.State)

	return append(steps, write)
}

func overrideNote(override engine.Override) string {
	bump, ok := override.Bump()
	if !ok {
		return ""
	}

	return fmt.Sprintf(" (override: %s)", bump)
}

func describe(r *engine.Release) string {
	if r == nil {
		return "none"
	}

	return fmt.Sprintf("%s (tag %s)", r.Version, r.Tag)
}
