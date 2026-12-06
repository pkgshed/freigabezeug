package main

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

type checkCmd struct {
	Since refValue `required:"" placeholder:"REF" help:"Also check the changes on the commits since HEAD forked from REF."`
}

func (*checkCmd) Help() string {
	return "Passes the check through to the engine, " +
		"so that the configuration of CI stays the same when the engine changes. " +
		"When the check fails, the error shows what the engine reported. " +
		"Then it checks that every replacement still finds its pattern in its file."
}

// checkedJSON is what "check --json" prints.
type checkedJSON struct {
	Since engine.Ref `json:"since"`
}

func (c *checkCmd) Run(ctx context.Context, rt *runtime) error {
	cfg, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	if err := steps.Check(ctx, c.Since.ref); err != nil {
		return err
	}

	return rt.printChecked(c.Since.ref, cfg.Replacements.Paths())
}

// printChecked reports the check, with the files of the replacements that
// it checked, if any.
func (rt *runtime) printChecked(since engine.Ref, replaced []string) error {
	if rt.json {
		return rt.printJSON(checkedJSON{Since: since})
	}

	paint := rt.palette()
	line := fmt.Sprintf("%s the changes since %s with the engine", paint.success("checked"), paint.literal(string(since)))
	if len(replaced) > 0 {
		line += ", and the replacements in " + listOf(paint, replaced)
	}

	rt.println(line)

	return nil
}
