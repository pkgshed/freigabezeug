package contract

import (
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// The names of the values that the templates of the operations see.
const (
	ValueBump    template.Name = "bump"
	ValueState   template.Name = "state"
	ValueVersion template.Name = "version"
	ValueFormat  template.Name = "format"
	ValueSince   template.Name = "since"
	ValueRoot    template.Name = "root"
)

// autoBump is the value of bump without an override, which leaves the bump
// to the engine, as "auto" does for wlz.
const autoBump = "auto"

// OperationCommands are the command lines of the operations as the
// configuration spells them: argv lists of templates.
type OperationCommands struct {
	Plan   []string
	Write  []string
	Latest []string
	Notes  []string
	Check  []string
}

// Operations are the parsed command lines of the operations.
type Operations struct {
	plan   template.Command
	write  template.Command
	latest template.Command
	notes  template.Command
	check  template.Command
}

// NewOperations parses the command line of every operation. Each needs a
// program, and each template may only name the values of its operation.
func NewOperations(commands OperationCommands) (Operations, error) {
	var (
		ops Operations
		err error
	)

	parsers := []struct {
		op      engine.Op
		command []string
		known   []template.Name
		into    *template.Command
	}{
		{
			op:      engine.OpPlan,
			command: commands.Plan,
			known:   []template.Name{ValueBump, ValueRoot},
			into:    &ops.plan,
		},
		{
			op:      engine.OpWrite,
			command: commands.Write,
			known:   []template.Name{ValueBump, ValueState, ValueVersion, ValueRoot},
			into:    &ops.write,
		},
		{
			op:      engine.OpLatest,
			command: commands.Latest,
			known:   []template.Name{ValueRoot},
			into:    &ops.latest,
		},
		{
			op:      engine.OpNotes,
			command: commands.Notes,
			known:   []template.Name{ValueVersion, ValueFormat, ValueRoot},
			into:    &ops.notes,
		},
		{
			op:      engine.OpCheck,
			command: commands.Check,
			known:   []template.Name{ValueSince, ValueRoot},
			into:    &ops.check,
		},
	}

	for _, parser := range parsers {
		*parser.into, err = parseOperation(parser.op, parser.command, parser.known)
		if err != nil {
			return Operations{}, err
		}
	}

	return ops, nil
}

// parseOperation parses the command line of an operation, and names its
// setting in its errors, such as "engine.operations.plan: unknown value".
func parseOperation(op engine.Op, command []string, known []template.Name) (template.Command, error) {
	cmd, err := template.ParseCommand(command, known)
	if err != nil {
		return template.Command{}, fmt.Errorf("engine.operations.%s: %w", op, err)
	}

	return cmd, nil
}

// templated renders the command lines of operations in a project root.
type templated struct {
	ops  Operations
	root string
}

// Templated returns the invocations that ops render. root is the project
// root, the value of root.
func Templated(ops Operations, root string) Invocations {
	return templated{ops: ops, root: root}
}

// Plan renders the plan command with bump and root.
func (t templated) Plan(override engine.Override) ([]string, error) {
	return render(engine.OpPlan, t.ops.plan, template.Values{
		ValueBump: bumpValue(override),
		ValueRoot: t.root,
	})
}

// Write renders the write command with bump, state, version, and root.
func (t templated) Write(override engine.Override, expect engine.Expectation) ([]string, error) {
	return render(engine.OpWrite, t.ops.write, template.Values{
		ValueBump:    bumpValue(override),
		ValueState:   string(expect.State),
		ValueVersion: string(expect.Version),
		ValueRoot:    t.root,
	})
}

// Latest renders the latest command with root.
func (t templated) Latest() ([]string, error) {
	return render(engine.OpLatest, t.ops.latest, template.Values{
		ValueRoot: t.root,
	})
}

// Notes renders the notes command with version, format, and root.
func (t templated) Notes(version engine.Version, format engine.NotesFormat) ([]string, error) {
	return render(engine.OpNotes, t.ops.notes, template.Values{
		ValueVersion: string(version),
		ValueFormat:  string(format),
		ValueRoot:    t.root,
	})
}

// Check renders the check command with since and root.
func (t templated) Check(since engine.Ref) ([]string, error) {
	return render(engine.OpCheck, t.ops.check, template.Values{
		ValueSince: string(since),
		ValueRoot:  t.root,
	})
}

// bumpValue is the bump of an override, or "auto" without one, so that a
// command line needs no optional arguments.
func bumpValue(override engine.Override) string {
	if bump, ok := override.Bump(); ok {
		return string(bump)
	}

	return autoBump
}

func render(op engine.Op, cmd template.Command, values template.Values) ([]string, error) {
	rendered, err := cmd.Render(values)
	if err != nil {
		return nil, fmt.Errorf("render operation %s: %w", op, err)
	}

	return rendered, nil
}
