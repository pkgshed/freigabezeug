package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/setup"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

type setupCmd struct{}

func (*setupCmd) Help() string {
	return "Creates .changes/freigabezeug.yaml in the working directory. With .changes/wandelzeug.yaml in place, the engine is wandelzeug. Otherwise setup asks for the engine, which needs a terminal. On a terminal, it also asks how releases get tagged. Without one, the default annotated git tag applies. setup never replaces an existing configuration and never runs the engine."
}

// asker asks the user questions. main sets the terminal, and tests a fake.
type asker interface {
	// Interactive reports whether there is a terminal to ask on.
	Interactive() bool
	// Choice asks for one of the labels and returns its index.
	Choice(ctx context.Context, message string, labels []string) (int, error)
	// Text asks for one line of text, which validate accepts.
	Text(ctx context.Context, message, placeholder string, validate func(string) error) (string, error)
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
	command []string
	// detected is true when .changes/wandelzeug.yaml picked the engine.
	detected bool
	// needsInit is true for wandelzeug without its configuration yet.
	needsInit bool
}

// setupJSON is what "setup --json" prints.
type setupJSON struct {
	Path      string               `json:"path"`
	Command   []string             `json:"command"`
	Detected  bool                 `json:"detected"`
	TagHelper taghelper.PresetName `json:"tagHelper"`
}

// noTerminalError reports a question that setup can't ask without a
// terminal.
type noTerminalError struct{}

func (*noTerminalError) Error() string {
	return "setup: without .changes/wandelzeug.yaml, setup asks which engine to use, but there is no terminal to ask on"
}

// Help says how to set up without a terminal.
func (*noTerminalError) Help() string {
	return `run "frz setup" in a terminal, or write .changes/freigabezeug.yaml by hand`
}

var errEmptyCommand = errors.New("enter a program, and any arguments after it")

func (c *setupCmd) Run(ctx context.Context, rt *runtime) error {
	root, err := rt.absoluteDirectory()
	if err != nil {
		return err
	}

	err = setup.RefuseExisting(root)
	if err != nil {
		return err
	}

	engine, err := rt.chooseEngine(ctx, root)
	if err != nil {
		return err
	}

	preset, err := rt.chooseTagHelper(ctx)
	if err != nil {
		return err
	}

	path, err := setup.Write(root, setup.Choices{EngineCommand: engine.command, TagHelper: preset})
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
		return engineChoice{command: setup.WandelzeugCommand(), detected: true}, nil
	}

	if !rt.asker.Interactive() {
		return engineChoice{}, &noTerminalError{}
	}

	answer, err := rt.asker.Choice(ctx, "Which changelog engine does this project use?", engineLabels)
	if err != nil {
		return engineChoice{}, err
	}

	if answer == engineWandelzeug {
		return engineChoice{command: setup.WandelzeugCommand(), needsInit: true}, nil
	}

	line, err := rt.asker.Text(ctx, "Command line of the engine, split at spaces", "wlz", validateCommandLine)
	if err != nil {
		return engineChoice{}, err
	}

	return engineChoice{command: strings.Fields(line)}, nil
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
		return rt.printJSON(setupJSON{Path: path, Command: engine.command, Detected: engine.detected, TagHelper: preset})
	}

	paint := rt.palette()
	rt.printLines(formatCreated(paint, config.RelativePath, setupFacts(paint, engine, preset)))

	for _, step := range nextSteps(engine) {
		rt.note(step)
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
func formatCreated(paint palette, path string, facts []string) []string {
	const action = "created"

	lines := []string{paint.success(action) + " " + paint.literal(path)}
	indent := strings.Repeat(" ", len(action)+1)

	for index, fact := range facts {
		connector := factConnector
		if index == len(facts)-1 {
			connector = lastFactConnector
		}

		lines = append(lines, indent+paint.muted(connector)+" "+fact)
	}

	return lines
}

// setupFacts says which engine and which tag helper setup picked.
func setupFacts(paint palette, engine engineChoice, preset taghelper.PresetName) []string {
	engineFact := "engine " + paint.literal(process.Quote(engine.command))
	if engine.detected {
		engineFact += ", because " + paint.literal(".changes/wandelzeug.yaml") + " exists"
	}

	helperFact := "tag helper " + paint.literal(string(preset))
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
