package cli

import (
	"context"

	"github.com/alecthomas/kong"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/planfile"
)

// BumpArg parses the optional bump override of plan and release.
type BumpArg struct {
	Override engine.Override
}

// Decode implements [kong.MapperValue].
func (b *BumpArg) Decode(ctx *kong.DecodeContext) error {
	var text string
	if err := ctx.Scan.PopValueInto("bump", &text); err != nil {
		return err
	}

	bump, err := engine.ParseBump(text)
	if err != nil {
		return err
	}

	b.Override = engine.OverrideWith(bump)

	return nil
}

// PlanCmd asks the engine for the next release.
type PlanCmd struct {
	Bump BumpArg `arg:"" optional:"" help:"Override the bump: major, minor, or patch. Without one, the engine decides."`
	Out  string  `placeholder:"FILE" help:"Store the plan in FILE for \"frz prepare --plan FILE\"."`
}

// Run prints the plan and stores it with --out.
func (c *PlanCmd) Run(ctx context.Context, app *App) error {
	cfg, steps, err := app.project(ctx)
	if err != nil {
		return err
	}

	doc, err := steps.Plan(ctx, c.Bump.Override)
	if err != nil {
		return err
	}

	if c.Out != "" {
		path, err := app.resolve(c.Out)
		if err != nil {
			return err
		}

		if err := planfile.Write(path, doc); err != nil {
			return err
		}
	}

	return printPlan(app.printer(), doc, cfg.TagHelper.HasCheck())
}

// PrepareCmd has the engine write the release of a plan.
type PrepareCmd struct {
	Plan string `required:"" placeholder:"FILE" help:"The plan file that \"frz plan --out FILE\" stored."`
}

// Run writes the release of the plan without committing it.
func (c *PrepareCmd) Run(ctx context.Context, app *App) error {
	path, err := app.resolve(c.Plan)
	if err != nil {
		return err
	}

	doc, err := planfile.Read(path)
	if err != nil {
		return err
	}

	_, steps, err := app.project(ctx)
	if err != nil {
		return err
	}

	written, err := steps.Prepare(ctx, doc)
	if err != nil {
		return err
	}

	return printPrepared(app.printer(), written)
}

// FinalizeCmd tags the release commit.
type FinalizeCmd struct {
	Commit string `default:"HEAD" placeholder:"REV" help:"The release commit, which must be checked out in a clean working tree."`
}

// Run tags the commit, or does nothing when its tag exists already.
func (c *FinalizeCmd) Run(ctx context.Context, app *App) error {
	_, steps, err := app.project(ctx)
	if err != nil {
		return err
	}

	finalized, err := steps.Finalize(ctx, c.Commit)
	if err != nil {
		return err
	}

	return printFinalized(app.printer(), finalized)
}

// ReleaseCmd runs plan, prepare, commit, and finalize in a row.
type ReleaseCmd struct {
	Bump BumpArg `arg:"" optional:"" help:"Override the bump: major, minor, or patch. Without one, the engine decides."`
}

// Run releases in one go and stops at the first failure.
func (c *ReleaseCmd) Run(ctx context.Context, app *App) error {
	_, steps, err := app.project(ctx)
	if err != nil {
		return err
	}

	released, err := steps.Release(ctx, c.Bump.Override)
	if err != nil {
		return err
	}

	return printReleased(app.printer(), released)
}

// CheckCmd runs the check of the engine.
type CheckCmd struct {
	Since string `required:"" placeholder:"REF" help:"Also check the changes on the commits since HEAD forked from REF."`
}

// Run passes the check through to the engine.
func (c *CheckCmd) Run(ctx context.Context, app *App) error {
	_, steps, err := app.project(ctx)
	if err != nil {
		return err
	}

	since := engine.Ref(c.Since)
	if err := steps.Engine.Check(ctx, since); err != nil {
		return err
	}

	return printChecked(app.printer(), since)
}

// EngineCmd reserves "frz engine OP", which will expose the builtin engines
// through the engine contract for other consumers.
type EngineCmd struct {
	Args []string `arg:"" optional:"" passthrough:""`
}

// ReservedCommandError reports a command that is reserved for later.
type ReservedCommandError struct {
	Command string
}

func (e *ReservedCommandError) Error() string {
	return "\"frz " + e.Command + "\" is reserved for exposing builtin engines through the engine contract and isn't available yet"
}

// Run refuses the reserved command.
func (*EngineCmd) Run() error {
	return &ReservedCommandError{Command: "engine"}
}
