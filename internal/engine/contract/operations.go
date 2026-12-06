package contract

import (
	"errors"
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
	ValueDate    template.Name = "date"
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
	Inputs InputArguments
}

// InputArguments are the arguments of the inputs that the engine takes, as
// the configuration spells them. Declaring the arguments of an input
// declares that the engine takes it, and nil declares that it doesn't.
type InputArguments struct {
	// Date holds the arguments that pass the date, such as
	// ["--date", "{{date}}"].
	Date []string
	// Force holds the arguments that force a bump, such as ["--force"].
	Force []string
}

// Operations are the parsed command lines of the operations, and the
// arguments of the inputs that the engine takes.
type Operations struct {
	plan   template.Command
	write  template.Command
	latest template.Command
	notes  template.Command
	check  template.Command
	// date and force are nil for an input that the engine doesn't take.
	date  *template.Command
	force *template.Command
}

// errNoInputArguments reports an input that the configuration declares
// without any argument to pass it with.
var errNoInputArguments = errors.New("want the arguments that pass the input")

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

	ops.date, err = parseInput(engine.InputDate, commands.Inputs.Date, []template.Name{ValueDate, ValueRoot})
	if err != nil {
		return Operations{}, err
	}

	ops.force, err = parseInput(engine.InputForce, commands.Inputs.Force, []template.Name{ValueRoot})
	if err != nil {
		return Operations{}, err
	}

	return ops, nil
}

// parseInput parses the arguments of an input, and names its setting in
// its errors, such as "engine.operations.inputs.date". Nil arguments leave
// the input undeclared.
func parseInput(input engine.Input, arguments []string, known []template.Name) (*template.Command, error) {
	if arguments == nil {
		return nil, nil
	}

	if len(arguments) == 0 {
		return nil, fmt.Errorf("engine.operations.inputs.%s: %w", input, errNoInputArguments)
	}

	parsed, err := template.ParseCommand(arguments, known)
	if err != nil {
		return nil, fmt.Errorf("engine.operations.inputs.%s: %w", input, err)
	}

	return &parsed, nil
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

// Plan renders the plan command with bump and root, and appends the
// arguments of the inputs of the request.
func (t templated) Plan(request engine.Request) ([]string, error) {
	argv, err := render(engine.OpPlan, t.ops.plan, template.Values{
		ValueBump: bumpValue(request.Override),
		ValueRoot: t.root,
	})
	if err != nil {
		return nil, err
	}

	return t.withInputs(engine.OpPlan, argv, request.Inputs)
}

// Write renders the write command with bump, state, version, and root, and
// appends the arguments of the inputs of the request.
func (t templated) Write(request engine.Request, expect engine.Expectation) ([]string, error) {
	argv, err := render(engine.OpWrite, t.ops.write, template.Values{
		ValueBump:    bumpValue(request.Override),
		ValueState:   string(expect.State),
		ValueVersion: string(expect.Version),
		ValueRoot:    t.root,
	})
	if err != nil {
		return nil, err
	}

	return t.withInputs(engine.OpWrite, argv, request.Inputs)
}

// Discovery declares the inputs that the configuration has arguments for.
// Nothing asks the engine.
func (t templated) Discovery() Discovery {
	var names []string
	if t.ops.date != nil {
		names = append(names, string(engine.InputDate))
	}

	if t.ops.force != nil {
		names = append(names, string(engine.InputForce))
	}

	return Discovery{Declared: engine.NewCapabilities(names)}
}

// withInputs appends the arguments of each input that is set to argv, in
// the order of the contract. An input without declared arguments fails,
// because the engine doesn't take it.
func (t templated) withInputs(op engine.Op, argv []string, inputs engine.Inputs) ([]string, error) {
	if date := inputs.Date; date != nil {
		arguments, err := t.inputArguments(op, engine.InputDate, t.ops.date, template.Values{
			ValueDate: string(*date),
			ValueRoot: t.root,
		})
		if err != nil {
			return nil, err
		}

		argv = append(argv, arguments...)
	}

	if inputs.Force {
		arguments, err := t.inputArguments(op, engine.InputForce, t.ops.force, template.Values{
			ValueRoot: t.root,
		})
		if err != nil {
			return nil, err
		}

		argv = append(argv, arguments...)
	}

	return argv, nil
}

func (templated) inputArguments(
	op engine.Op, input engine.Input, arguments *template.Command, values template.Values,
) ([]string, error) {
	if arguments == nil {
		return nil, &engine.UnsupportedInputError{Input: input}
	}

	return render(op, *arguments, values)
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
