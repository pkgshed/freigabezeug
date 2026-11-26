package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/prompts"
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
	return "setup: without .changes/wandelzeug.yaml, setup asks which engine to use, but stdin and stderr are no terminal to ask on"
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
		return cancelled(err)
	}

	preset, err := rt.chooseTagHelper(ctx)
	if err != nil {
		return cancelled(err)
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

// cancelled adds that nothing changed to a cancelled question.
func cancelled(err error) error {
	if isA[*prompts.CancelledError](err) {
		return fmt.Errorf("setup: %w, so nothing changed", err)
	}

	return err
}

func (rt *runtime) printSetup(path string, engine engineChoice, preset taghelper.PresetName) error {
	if rt.json {
		return rt.printJSON(setupJSON{Path: path, Command: engine.command, Detected: engine.detected, TagHelper: preset})
	}

	return rt.printText(setupText(path, engine, preset))
}

func setupText(path string, engine engineChoice, preset taghelper.PresetName) string {
	var text strings.Builder

	root := filepath.Dir(filepath.Dir(path))
	fmt.Fprintf(&text, "Created %s in %s.\n", config.RelativePath, root)

	detected := ""
	if engine.detected {
		detected = ", because .changes/wandelzeug.yaml exists"
	}

	fmt.Fprintf(&text, "Engine:     %s%s\n", process.Quote(engine.command), detected)
	fmt.Fprintf(&text, "Tag helper: %s\n", preset)
	text.WriteString("\nNext steps:\n")

	for i, step := range nextSteps(engine) {
		fmt.Fprintf(&text, "  %d. %s\n", i+1, step)
	}

	return text.String()
}

func nextSteps(engine engineChoice) []string {
	var steps []string
	if engine.needsInit {
		steps = append(steps, `Run "wlz init" to set up wandelzeug and the changelog.`)
	}

	commit := fmt.Sprintf("Commit %s.", config.RelativePath)
	try := `Run "frz plan" to see the next release.`

	return append(steps, commit, try)
}
