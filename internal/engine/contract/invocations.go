package contract

import (
	"slices"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// Invocations build the command line of each operation of the engine
// contract. The client runs every command line in the project root and reads
// its result the same way, whoever built it.
type Invocations interface {
	Plan(override engine.Override) ([]string, error)
	Write(override engine.Override, expect engine.Expectation) ([]string, error)
	Latest() ([]string, error)
	Notes(version engine.Version, format engine.NotesFormat) ([]string, error)
	Check(since engine.Ref) ([]string, error)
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

// Plan builds "next [BUMP] --json".
func (p prefixed) Plan(override engine.Override) ([]string, error) {
	return p.with(withOverride([]string{"next"}, override, "--json")), nil
}

// Write builds "batch [BUMP] --expect-state STATE --expect-version VERSION
// --json".
func (p prefixed) Write(override engine.Override, expect engine.Expectation) ([]string, error) {
	args := withOverride([]string{"batch"}, override,
		"--expect-state", string(expect.State),
		"--expect-version", string(expect.Version),
		"--json",
	)

	return p.with(args), nil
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

// withOverride builds the arguments of a command that takes the bump
// override as its first positional argument. Without an override, the
// argument stays out, so the engine decides the bump.
func withOverride(command []string, override engine.Override, rest ...string) []string {
	if bump, ok := override.Bump(); ok {
		command = append(command, string(bump))
	}

	return append(command, rest...)
}
