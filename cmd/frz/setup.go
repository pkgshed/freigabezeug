package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/pkgshed/grundzeug/prompts"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/setup"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

type setupCmd struct{}

func (*setupCmd) Help() string {
	return "Creates .changes/freigabezeug.yaml in the working directory. " +
		"With .changes/wandelzeug.yaml in place, the engine is wandelzeug. " +
		"Otherwise setup asks for the engine, which needs a terminal. " +
		"On a terminal, it also asks how releases get tagged. " +
		"Without one, the default annotated git tag applies. " +
		"setup never replaces an existing configuration and never runs the engine."
}

// asker asks the user questions. main passes the terminal to withAsker,
// and tests use a fake.
type asker interface {
	// Interactive reports whether there is a terminal to ask on.
	Interactive() bool
	// Choice asks for one of the labels and returns its index.
	Choice(ctx context.Context, message string, labels []string) (int, error)
	// Text asks for one line of text, which validate accepts.
	Text(ctx context.Context, message, placeholder string, validate func(string) error) (string, error)
}

// noTerminal is the asker of a runtime without a terminal. setup asks it
// whether it is interactive first, so it never gets a question. If it got
// one anyway, it would answer with the error that setup reports for a
// missing terminal.
type noTerminal struct{}

func (noTerminal) Interactive() bool { return false }

func (noTerminal) Choice(context.Context, string, []string) (int, error) {
	return 0, &noTerminalError{}
}

func (noTerminal) Text(context.Context, string, string, func(string) error) (string, error) {
	return "", &noTerminalError{}
}

// The answers to the engine question, in the order of their labels.
const (
	engineWandelzeug = iota
	engineCustom
)

var engineLabels = []string{
	"wandelzeug (wlz)",
	"Another executable that speaks the engine contract",
}

// tagHelperPresets are the answers to the tag helper question, in the order
// of tagHelperLabels.
var tagHelperPresets = []func() taghelper.Preset{taghelper.GitPreset, taghelper.SemverkzeugPreset}

var tagHelperLabels = []string{
	"Annotated git tag (default)",
	"semverkzeug, which also checks that the version follows from the tags",
}

// engineChoice is the engine that setup picked, and how.
type engineChoice struct {
	spec config.EngineSpec
	// detected is true when .changes/wandelzeug.yaml picked the engine.
	detected bool
	// needsInit is true for wandelzeug without its configuration yet.
	needsInit bool
}

// setupJSON is what "setup --json" prints.
type setupJSON struct {
	Path      string               `json:"path"`
	Engine    engineJSON           `json:"engine"`
	Detected  bool                 `json:"detected"`
	TagHelper taghelper.PresetName `json:"tagHelper"`
}

// engineJSON describes the engine in the shape of its setting: a name, or
// a command.
type engineJSON struct {
	Name    config.EngineName `json:"name,omitempty"`
	Command []string          `json:"command,omitempty"`
}

// wandelzeug is the engine that setup writes for wandelzeug.
var wandelzeug = config.NamedEngine{Name: config.EngineWandelzeug}

// noTerminalError reports a question that setup can't ask without a
// terminal.
type noTerminalError struct{}

func (*noTerminalError) Error() string {
	return "without .changes/wandelzeug.yaml, setup asks which engine to use, " +
		"but there is no terminal to ask on"
}

// Help says how to set up without a terminal.
func (*noTerminalError) Help() string {
	return `run "frz setup" in a terminal, or write .changes/freigabezeug.yaml by hand`
}

var errEmptyCommand = errors.New("enter a program, and any arguments after it")

// errCancelled says what a cancelled question of setup leaves undone.
var errCancelled = fmt.Errorf("%w, nothing written", prompts.ErrCancelled)

// written words a cancelled question for setup, and leaves other errors as
// they are.
func written(err error) error {
	if errors.Is(err, prompts.ErrCancelled) {
		return errCancelled
	}

	return err
}

func (c *setupCmd) Run(ctx context.Context, rt *runtime) error {
	root, err := rt.AbsoluteDirectory()
	if err != nil {
		return err
	}

	err = setup.RefuseExisting(root)
	if err != nil {
		return err
	}

	engine, err := rt.chooseEngine(ctx, root)
	if err != nil {
		return written(err)
	}

	preset, err := rt.chooseTagHelper(ctx)
	if err != nil {
		return written(err)
	}

	path, err := setup.Write(root, setup.Choices{Engine: engine.spec, TagHelper: preset})
	if err != nil {
		return err
	}

	return rt.printSetup(path, engine, preset.Name)
}

// chooseEngine picks wandelzeug when the project has its configuration,
// and asks otherwise.
func (rt *runtime) chooseEngine(ctx context.Context, root string) (engineChoice, error) {
	usesWandelzeug, err := setup.UsesWandelzeug(root)
	if err != nil {
		return engineChoice{}, err
	}

	if usesWandelzeug {
		return engineChoice{spec: wandelzeug, detected: true}, nil
	}

	if !rt.asker.Interactive() {
		return engineChoice{}, &noTerminalError{}
	}

	answer, err := rt.asker.Choice(ctx, "Which changelog engine does this project use?", engineLabels)
	if err != nil {
		return engineChoice{}, err
	}

	if answer == engineWandelzeug {
		return engineChoice{spec: wandelzeug, needsInit: true}, nil
	}

	line, err := rt.asker.Text(ctx, "Command line of the engine, split at spaces", "wlz", validateCommandLine)
	if err != nil {
		return engineChoice{}, err
	}

	return engineChoice{spec: config.CommandEngine{Command: strings.Fields(line)}}, nil
}

func validateCommandLine(line string) error {
	if len(strings.Fields(line)) == 0 {
		return errEmptyCommand
	}

	return nil
}

// chooseTagHelper asks how releases get tagged. Without a terminal, it
// keeps the default annotated git tag, which applies without a tagHelper
// setting anyway.
func (rt *runtime) chooseTagHelper(ctx context.Context) (taghelper.Preset, error) {
	if !rt.asker.Interactive() {
		return taghelper.GitPreset(), nil
	}

	answer, err := rt.asker.Choice(ctx, "How do releases get tagged?", tagHelperLabels)
	if err != nil {
		return taghelper.Preset{}, err
	}

	return tagHelperPresets[answer](), nil
}

func (rt *runtime) printSetup(path string, engine engineChoice, preset taghelper.PresetName) error {
	if rt.json {
		return rt.PrintJSON(setupJSON{
			Path:      path,
			Engine:    describeEngineJSON(engine.spec),
			Detected:  engine.detected,
			TagHelper: preset,
		})
	}

	paint := rt.Palette()
	rt.PrintLines(formatCreated(paint, config.RelativePath, setupFacts(paint, engine, preset)))

	for _, step := range nextSteps(engine) {
		rt.Note(step)
	}

	return nil
}

// The tree connectors that hang the facts of a result from its path.
const (
	factConnector     = "├─"
	lastFactConnector = "└─"
)

// formatCreated describes a created file as "wlz init" does: a line with
// the action and the path, and below it a line for each fact. The facts
// hang from the path on faint tree connectors, so that they recede behind
// the values they hold.
func formatCreated(paint cliapp.Palette, path string, facts []string) []string {
	const action = "created"

	lines := []string{paint.Success(action) + " " + paint.Literal(path)}
	indent := strings.Repeat(" ", len(action)+1)

	for index, fact := range facts {
		connector := factConnector
		if index == len(facts)-1 {
			connector = lastFactConnector
		}

		lines = append(lines, indent+paint.Muted(connector)+" "+fact)
	}

	return lines
}

// describeEngineJSON describes the engine settings that setup writes.
func describeEngineJSON(spec config.EngineSpec) engineJSON {
	switch spec := spec.(type) {
	case config.NamedEngine:
		return engineJSON{Name: spec.Name}
	case config.CommandEngine:
		return engineJSON{Command: spec.Command}
	default:
		return engineJSON{}
	}
}

// describeEngine words the engine settings that setup writes, such as
// "wandelzeug" or "command ./tools/wlz".
func describeEngine(paint cliapp.Palette, spec config.EngineSpec) string {
	switch spec := spec.(type) {
	case config.NamedEngine:
		return paint.Literal(string(spec.Name))
	case config.CommandEngine:
		return "command " + paint.Literal(process.Quote(spec.Command))
	default:
		return fmt.Sprintf("%T", spec)
	}
}

// setupFacts says which engine and which tag helper setup picked.
func setupFacts(paint cliapp.Palette, engine engineChoice, preset taghelper.PresetName) []string {
	engineFact := "engine " + describeEngine(paint, engine.spec)
	if engine.detected {
		engineFact += ", because " + paint.Literal(".changes/wandelzeug.yaml") + " exists"
	}

	helperFact := "tag helper " + paint.Literal(string(preset))
	if preset == taghelper.PresetGit {
		helperFact += ", the default annotated tag"
	}

	return []string{engineFact, helperFact}
}

// nextSteps says what to do after setup.
func nextSteps(engine engineChoice) []string {
	var steps []string
	if engine.needsInit {
		steps = append(steps, `run "wlz init" to set up wandelzeug and the changelog`)
	}

	next := fmt.Sprintf(`commit %s, then run "frz plan" to see the next release`, config.RelativePath)

	return append(steps, next)
}
