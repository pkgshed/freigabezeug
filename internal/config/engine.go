package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine/contract"
)

// EngineSpec selects the changelog engine in one of three ways: a known
// engine by name ([NamedEngine]), an executable that speaks the engine
// contract ([CommandEngine]), or a command line per operation
// ([OperationsEngine]).
type EngineSpec interface {
	isEngineSpec()
}

// EngineName names an engine that frz knows.
type EngineName string

// The engines that frz knows.
const (
	EngineWandelzeug EngineName = "wandelzeug"
	EngineGitCliff   EngineName = "git-cliff"
)

// KnownEngines lists the engines that frz knows, in the order of the docs.
func KnownEngines() []EngineName {
	return []EngineName{EngineWandelzeug, EngineGitCliff}
}

// NamedEngine selects an engine that frz knows, such as wandelzeug.
type NamedEngine struct {
	Name EngineName
}

// CommandEngine selects an executable that speaks the engine contract.
type CommandEngine struct {
	// Command is the argv prefix of the executable, such as ["wlz"].
	Command []string
}

// OperationsEngine selects an engine by a command line per operation of
// the engine contract.
type OperationsEngine struct {
	Operations contract.Operations
}

func (NamedEngine) isEngineSpec()      {}
func (CommandEngine) isEngineSpec()    {}
func (OperationsEngine) isEngineSpec() {}

// UnknownEngineError reports an engine.name that frz doesn't know.
type UnknownEngineError struct {
	Name  string
	Known []EngineName
}

func (e *UnknownEngineError) Error() string {
	known := make([]string, len(e.Known))
	for i, name := range e.Known {
		known[i] = string(name)
	}

	return fmt.Sprintf("engine.name: unknown engine %q, want one of %s", e.Name, strings.Join(known, ", "))
}

var (
	errMissingEngine = errors.New("engine is required")
	errEngineChoice  = errors.New("engine needs exactly one of name, command, and operations")
	errEmptyCommand  = errors.New("engine.command needs a program")
)

// engineFile mirrors the engine setting.
type engineFile struct {
	Name       *string         `yaml:"name"`
	Command    []string        `yaml:"command"`
	Operations *operationsFile `yaml:"operations"`
}

// operationsFile mirrors engine.operations, with a key per operation, and
// the inputs that the engine takes.
type operationsFile struct {
	Plan   []string    `yaml:"plan"`
	Write  []string    `yaml:"write"`
	Latest []string    `yaml:"latest"`
	Notes  []string    `yaml:"notes"`
	Check  []string    `yaml:"check"`
	Inputs *inputsFile `yaml:"inputs"`
}

// inputsFile mirrors engine.operations.inputs, with a key per input. A key
// holds the arguments that pass the input, and declares that the engine
// takes it. A missing key reads as nil.
type inputsFile struct {
	Date  []string `yaml:"date"`
	Force []string `yaml:"force"`
}

func parseEngine(raw *engineFile) (EngineSpec, error) {
	if raw == nil {
		return nil, errMissingEngine
	}

	choices := 0
	for _, set := range []bool{raw.Name != nil, raw.Command != nil, raw.Operations != nil} {
		if set {
			choices++
		}
	}

	if choices != 1 {
		return nil, errEngineChoice
	}

	switch {
	case raw.Name != nil:
		return parseName(*raw.Name)
	case raw.Command != nil:
		return parseCommand(raw.Command)
	default:
		return parseOperations(*raw.Operations)
	}
}

func parseName(text string) (EngineSpec, error) {
	name := EngineName(text)
	if !slices.Contains(KnownEngines(), name) {
		return nil, &UnknownEngineError{Name: text, Known: KnownEngines()}
	}

	return NamedEngine{Name: name}, nil
}

func parseCommand(command []string) (EngineSpec, error) {
	if len(command) == 0 || command[0] == "" {
		return nil, errEmptyCommand
	}

	return CommandEngine{Command: command}, nil
}

func parseOperations(raw operationsFile) (EngineSpec, error) {
	var inputs contract.InputArguments
	if raw.Inputs != nil {
		inputs = contract.InputArguments{Date: raw.Inputs.Date, Force: raw.Inputs.Force}
	}

	ops, err := contract.NewOperations(contract.OperationCommands{
		Plan:   raw.Plan,
		Write:  raw.Write,
		Latest: raw.Latest,
		Notes:  raw.Notes,
		Check:  raw.Check,
		Inputs: inputs,
	})
	if err != nil {
		return nil, err
	}

	return OperationsEngine{Operations: ops}, nil
}
