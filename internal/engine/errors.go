package engine

import (
	"fmt"
	"strings"
)

// Op names an operation of [Engine] in errors.
type Op string

// The operations of [Engine].
const (
	OpPlan         Op = "plan"
	OpWrite        Op = "write"
	OpLatest       Op = "latest"
	OpNotes        Op = "notes"
	OpCheck        Op = "check"
	OpCapabilities Op = "capabilities"
)

// StateMismatchError reports a write whose change data changed since the plan,
// for example because a change arrived. The engine changed nothing. Plan
// again before concluding anything.
type StateMismatchError struct {
	// Expected is the state of the plan.
	Expected State
}

func (e *StateMismatchError) Error() string {
	return fmt.Sprintf("engine write: the change data changed since the plan with state %s", e.Expected)
}

// Help says how to recover from a stale plan.
func (*StateMismatchError) Help() string { return replanHelp }

// replanHelp says how to recover from a write whose plan went stale.
const replanHelp = `plan again with "frz plan --out FILE", and prepare that plan`

// VersionMismatchError reports a write that would release another version
// than the plan. The engine changed nothing.
type VersionMismatchError struct {
	// Expected is the version of the plan.
	Expected Version
}

func (e *VersionMismatchError) Error() string {
	return fmt.Sprintf("engine write: the release would get another version than %s", e.Expected)
}

// Help says how to recover from a plan that no longer holds.
func (*VersionMismatchError) Help() string { return replanHelp }

// BelowFloorError reports a bump override below the bump that the changes
// need. The engine changed nothing.
type BelowFloorError struct {
	Op Op
	// Requested is the bump of the override.
	Requested Bump
	// Forceable says that the engine takes the force input, which applies
	// the override anyway.
	Forceable bool
}

func (e *BelowFloorError) Error() string {
	return fmt.Sprintf("engine %s: the bump %s is below the bump that the unreleased changes need",
		e.Op, e.Requested)
}

// Help says what to pass instead.
func (e *BelowFloorError) Help() string {
	help := "leave the bump out for the bump that the changes need"
	if e.Forceable {
		help += ", or pass --force to release with this bump anyway"
	}

	return help
}

// UnsupportedInputError reports an input that the engine doesn't take.
// Nothing ran.
type UnsupportedInputError struct {
	Input Input
}

func (e *UnsupportedInputError) Error() string {
	return fmt.Sprintf("engine: the engine doesn't take the %s input", e.Input)
}

// Help says how to release with this engine.
func (e *UnsupportedInputError) Help() string {
	return fmt.Sprintf("leave --%s out, or use an engine that takes it", e.Input)
}

// DateMismatchError reports an engine that took the date input and dated
// the release differently.
type DateMismatchError struct {
	Op Op
	// Requested is the date of the input.
	Requested Date
	// Got is the date of the release, or nil without one.
	Got *Date
}

func (e *DateMismatchError) Error() string {
	if e.Got == nil {
		return fmt.Sprintf("engine %s: the release has no date, but the date input asked for %s",
			e.Op, e.Requested)
	}

	return fmt.Sprintf("engine %s: the release is dated %s, but the date input asked for %s",
		e.Op, *e.Got, e.Requested)
}

// Help says where the fault lies.
func (*DateMismatchError) Help() string {
	return "the engine advertises the date input but doesn't apply it, which breaks the engine contract"
}

// UnknownVersionError reports a version without notes: one that the change
// data lacks, one from before the engine, or one without the data to render
// its notes from.
type UnknownVersionError struct {
	Version Version
}

func (e *UnknownVersionError) Error() string {
	return fmt.Sprintf("engine notes: no notes for version %s", e.Version)
}

// IncompatibleEngineError reports an engine that rejected the command line
// of an operation. Such an engine most likely doesn't speak the engine
// contract, or speaks another version of it.
type IncompatibleEngineError struct {
	Op     Op
	Stderr string
}

func (e *IncompatibleEngineError) Error() string {
	rejected := fmt.Sprintf("engine %s: the engine rejected the command line, "+
		"so it may not speak the engine contract", e.Op)

	return rejected + indent(e.Stderr)
}

// Help says what to check.
func (*IncompatibleEngineError) Help() string {
	return "check that engine.command names an engine that speaks the engine contract of freigabezeug"
}

// MalformedOutputError reports output that isn't what the engine contract
// describes.
type MalformedOutputError struct {
	Op     Op
	Output string
	Err    error
}

func (e *MalformedOutputError) Error() string {
	return fmt.Sprintf("engine %s: decode output %q: %v", e.Op, e.Output, e.Err)
}

func (e *MalformedOutputError) Unwrap() error { return e.Err }

// CommandError reports any other failure of an engine, with its exit status
// and its stderr for display.
type CommandError struct {
	Op       Op
	ExitCode int
	Stderr   string
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("engine %s: exit status %d", e.Op, e.ExitCode) + indent(e.Stderr)
}

// indent returns text below an error message, indented, or nothing for
// blank text.
func indent(text string) string {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return ""
	}

	return "\n    " + strings.ReplaceAll(text, "\n", "\n    ")
}
