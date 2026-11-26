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
	return "Passes the check through to the engine, so that the configuration of CI stays the same when the engine changes. When the check fails, the error shows what the engine reported."
}

// checkedJSON is what "check --json" prints.
type checkedJSON struct {
	Since engine.Ref `json:"since"`
}

func (c *checkCmd) Run(ctx context.Context, rt *runtime) error {
	_, steps, err := rt.openProject(ctx)
	if err != nil {
		return err
	}

	if err := steps.Engine.Check(ctx, c.Since.ref); err != nil {
		return err
	}

	return rt.printChecked(c.Since.ref)
}

func (rt *runtime) printChecked(since engine.Ref) error {
	if rt.json {
		return rt.printJSON(checkedJSON{Since: since})
	}

	paint := rt.palette()
	rt.println(fmt.Sprintf("%s the changes since %s with the engine", paint.success("checked"), paint.literal(string(since))))

	return nil
}
