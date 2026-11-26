// Package contract implements [engine.Engine] for an executable that speaks
// the engine contract, such as wlz. docs/engine-contract.md holds the copy of
// the contract that this package follows.
//
// The client sends exactly the commands and arguments that the contract
// documents, parses the compact JSON that the engine prints without a
// terminal, and turns each documented exit status into its typed error. No
// exit status or stderr text reaches the caller as something to branch on.
package contract

import (
	"context"
	"fmt"
	"slices"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/process"
)

// The exit statuses of the engine contract.
const (
	exitSuccess          = 0
	exitUsage            = 2
	exitNothingToRelease = 3
	exitStateMismatch    = 4
	exitVersionMismatch  = 5
	exitBelowFloor       = 6
	exitUnknownVersion   = 7
)

// Runner runs the engine. [process.Exec] runs it on the host.
type Runner interface {
	Capture(ctx context.Context, inv process.Invocation) (process.Result, error)
}

// Client talks to an executable that speaks the engine contract.
type Client struct {
	command []string
	dir     string
	runner  Runner
}

var _ engine.Engine = (*Client)(nil)

// New returns a client that runs command, such as ["wlz"], in dir, the root
// of the project.
func New(command []string, dir string, runner Runner) *Client {
	return &Client{
		command: slices.Clone(command),
		dir:     dir,
		runner:  runner,
	}
}

// Plan runs "next [BUMP] --json".
func (c *Client) Plan(ctx context.Context, override engine.Override) (engine.Plan, error) {
	args := withOverride([]string{"next"}, override, "--json")
	result, err := c.run(ctx, engine.OpPlan, args)
	if err != nil {
		return engine.Plan{}, err
	}

	switch result.ExitCode {
	case exitSuccess:
		return decodePlan(engine.OpPlan, result.Stdout)
	case exitBelowFloor:
		return engine.Plan{}, belowFloor(engine.OpPlan, override, result)
	default:
		return engine.Plan{}, failure(engine.OpPlan, result)
	}
}

// Write runs "batch [BUMP] --expect-state STATE --expect-version VERSION
// --json".
func (c *Client) Write(ctx context.Context, override engine.Override, expect engine.Expectation) (*engine.Proposal, error) {
	args := withOverride([]string{"batch"}, override,
		"--expect-state", string(expect.State),
		"--expect-version", string(expect.Version),
		"--json",
	)
	result, err := c.run(ctx, engine.OpWrite, args)
	if err != nil {
		return nil, err
	}

	switch result.ExitCode {
	case exitSuccess:
		return decodeWritten(result.Stdout)
	case exitNothingToRelease:
		return nil, nil
	case exitStateMismatch:
		return nil, &engine.StateMismatchError{Expected: expect.State}
	case exitVersionMismatch:
		return nil, &engine.VersionMismatchError{Expected: expect.Version}
	case exitBelowFloor:
		return nil, belowFloor(engine.OpWrite, override, result)
	default:
		return nil, failure(engine.OpWrite, result)
	}
}

// Latest runs "latest --json".
func (c *Client) Latest(ctx context.Context) (*engine.Latest, error) {
	result, err := c.run(ctx, engine.OpLatest, []string{"latest", "--json"})
	if err != nil {
		return nil, err
	}

	if result.ExitCode != exitSuccess {
		return nil, failure(engine.OpLatest, result)
	}

	return decodeLatest(result.Stdout)
}

// Notes runs "notes VERSION --format FORMAT".
func (c *Client) Notes(ctx context.Context, version engine.Version, format engine.NotesFormat) (string, error) {
	args := []string{"notes", string(version), "--format", string(format)}
	result, err := c.run(ctx, engine.OpNotes, args)
	if err != nil {
		return "", err
	}

	switch result.ExitCode {
	case exitSuccess:
		return string(result.Stdout), nil
	case exitUnknownVersion:
		return "", &engine.UnknownVersionError{Version: version}
	default:
		return "", failure(engine.OpNotes, result)
	}
}

// Check runs "check --since REF".
func (c *Client) Check(ctx context.Context, since engine.Ref) error {
	result, err := c.run(ctx, engine.OpCheck, []string{"check", "--since", string(since)})
	if err != nil {
		return err
	}

	if result.ExitCode != exitSuccess {
		return failure(engine.OpCheck, result)
	}

	return nil
}

func (c *Client) run(ctx context.Context, op engine.Op, args []string) (process.Result, error) {
	inv := process.Invocation{
		Dir:  c.dir,
		Argv: slices.Concat(c.command, args),
	}

	result, err := c.runner.Capture(ctx, inv)
	if err != nil {
		return process.Result{}, fmt.Errorf("engine %s: %w", op, err)
	}

	return result, nil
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

// belowFloor maps exit status 6. Only an explicit bump can be below the
// floor, so the status without an override breaks the contract and counts
// as any other failure.
func belowFloor(op engine.Op, override engine.Override, result process.Result) error {
	bump, ok := override.Bump()
	if !ok {
		return failure(op, result)
	}

	return &engine.BelowFloorError{Op: op, Requested: bump}
}

// failure maps the exit statuses that every operation shares.
func failure(op engine.Op, result process.Result) error {
	if result.ExitCode == exitUsage {
		return &engine.IncompatibleEngineError{Op: op, Stderr: string(result.Stderr)}
	}

	return &engine.CommandError{
		Op:       op,
		ExitCode: result.ExitCode,
		Stderr:   string(result.Stderr),
	}
}
