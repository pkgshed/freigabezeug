package engine

import (
	"fmt"
	"strings"
)

// Op names an operation of [Engine] in errors.
type Op string

// The operations of [Engine].
const (
	OpPlan   Op = "plan"
	OpWrite  Op = "write"
	OpLatest Op = "latest"
	OpNotes  Op = "notes"
	OpCheck  Op = "check"
)

// StateMismatchError reports a write whose inputs changed since the plan,
// for example because a change arrived. The engine changed nothing. Plan
// again before concluding anything.
type StateMismatchError struct {
	// Expected is the state of the plan.
	Expected State
}

func (e *StateMismatchError) Error() string {
	return fmt.Sprintf("plan is stale: the engine inputs changed since the plan with state %s", e.Expected)
}

// VersionMismatchError reports a write that would release another version
// than the plan. The engine changed nothing.
type VersionMismatchError struct {
	// Expected is the version of the plan.
	Expected Version
}

func (e *VersionMismatchError) Error() string {
	return fmt.Sprintf("engine would release another version than %s", e.Expected)
}

// BelowFloorError reports a bump override below the bump that the changes
// need. The engine changed nothing.
type BelowFloorError struct {
	Op Op
	// Requested is the bump of the override.
	Requested Bump
}

func (e *BelowFloorError) Error() string {
	return fmt.Sprintf("engine %s: bump %s is below the bump that the unreleased changes need", e.Op, e.Requested)
}

// UnknownVersionError reports a version without notes: one that the change
// data lacks, one from before the engine, or one without the data to render
// its notes from.
type UnknownVersionError struct {
	Version Version
}

func (e *UnknownVersionError) Error() string {
	return fmt.Sprintf("engine has no notes for version %s", e.Version)
}

// IncompatibleEngineError reports an engine that rejected the command line
// of an operation. Such an engine most likely doesn't speak the engine
// contract, or speaks another version of it.
type IncompatibleEngineError struct {
	Op     Op
	Stderr string
}

func (e *IncompatibleEngineError) Error() string {
	return fmt.Sprintf("engine %s: the engine rejected the command line, so it may not speak the engine contract", e.Op) +
		indent(e.Stderr)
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
