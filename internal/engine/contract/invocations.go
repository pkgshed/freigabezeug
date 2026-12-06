package contract

import (
	"slices"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// Invocations build the command line of each operation of the engine
// contract, and say how the client learns the capabilities of the engine.
// The client runs every command line in the project root and reads its
// result the same way, whoever built it.
type Invocations interface {
	ReleaseInvocations
	// Discovery says how to learn the capabilities of the engine.
	Discovery() Discovery
}

// ReleaseInvocations build the command lines of the operations on the
// change data.
type ReleaseInvocations interface {
	Plan(request engine.Request) ([]string, error)
	Write(request engine.Request, expect engine.Expectation) ([]string, error)
	Latest() ([]string, error)
	Notes(version engine.Version, format engine.NotesFormat) ([]string, error)
	Check(since engine.Ref) ([]string, error)
}

// Discovery is how the client learns the capabilities of an engine. With
// an Argv, the client runs it and reads the answer of the engine. With a
// nil Argv, the configuration declares the capabilities, and Declared
// holds them.
type Discovery struct {
	Argv     []string
	Declared engine.Capabilities
}

// prefixed sends the documented commands and arguments of the engine
// contract to an executable, such as wlz.
type prefixed struct {
	command []string
}

// Prefixed returns the invocations of an executable that speaks the engine
// contract, such as ["wlz"]. It appends exactly the commands and arguments
// that the contract documents to command.
func Prefixed(command []string) Invocations {
	return prefixed{command: slices.Clone(command)}
}

// Plan builds "next [BUMP] [INPUTS] --json".
func (p prefixed) Plan(request engine.Request) ([]string, error) {
	return p.with(withRequest([]string{"next"}, request, "--json")), nil
}

// Write builds "batch [BUMP] [INPUTS] --expect-state STATE --expect-version
// VERSION --json".
func (p prefixed) Write(request engine.Request, expect engine.Expectation) ([]string, error) {
	args := withRequest([]string{"batch"}, request,
		"--expect-state", string(expect.State),
		"--expect-version", string(expect.Version),
		"--json",
	)

	return p.with(args), nil
}

// Discovery asks the engine with "capabilities --json".
func (p prefixed) Discovery() Discovery {
	return Discovery{Argv: p.with([]string{"capabilities", "--json"})}
}

// Latest builds "latest --json".
func (p prefixed) Latest() ([]string, error) {
	return p.with([]string{"latest", "--json"}), nil
}

// Notes builds "notes VERSION --format FORMAT".
func (p prefixed) Notes(version engine.Version, format engine.NotesFormat) ([]string, error) {
	return p.with([]string{"notes", string(version), "--format", string(format)}), nil
}

// Check builds "check --since REF".
func (p prefixed) Check(since engine.Ref) ([]string, error) {
	return p.with([]string{"check", "--since", string(since)}), nil
}

func (p prefixed) with(args []string) []string {
	return slices.Concat(p.command, args)
}

// withRequest builds the arguments of a command that takes a request: the
// bump override as its first positional argument, then the options of the
// inputs in the order of the contract. Without an override, its argument
// stays out, so the engine decides the bump, and an input that isn't set
// leaves its option out.
func withRequest(command []string, request engine.Request, rest ...string) []string {
	if bump, ok := request.Override.Bump(); ok {
		command = append(command, string(bump))
	}

	if date := request.Inputs.Date; date != nil {
		command = append(command, "--date", string(*date))
	}

	if request.Inputs.Force {
		command = append(command, "--force")
	}

	return append(command, rest...)
}
