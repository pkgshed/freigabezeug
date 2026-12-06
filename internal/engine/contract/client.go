// Package contract implements [engine.Engine] for engines that speak the
// engine contract, such as wlz. docs/engine-contract.md holds the contract,
// which freigabezeug owns and engines implement.
//
// [Invocations] build the command line of each operation: [Prefixed] sends
// the documented commands and arguments to an executable, and [Templated]
// renders a command per operation from the configuration. Either way, the
// client parses the compact JSON that the engine prints without a terminal,
// and turns each documented exit status into its typed error. No exit
// status or stderr text reaches the caller as something to branch on.
package contract

import (
	"context"
	"fmt"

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

// Client talks to an engine that speaks the engine contract.
type Client struct {
	invocations Invocations
	dir         string
	runner      Runner
}

var _ engine.Engine = (*Client)(nil)

// New returns a client that runs the command lines of invocations in dir,
// the root of the project.
func New(invocations Invocations, dir string, runner Runner) *Client {
	return &Client{
		invocations: invocations,
		dir:         dir,
		runner:      runner,
	}
}

// Plan asks for the next release.
func (c *Client) Plan(ctx context.Context, request engine.Request) (engine.Plan, error) {
	argv, err := c.invocations.Plan(request)
	if err != nil {
		return engine.Plan{}, fmt.Errorf("engine %s: %w", engine.OpPlan, err)
	}

	result, err := c.run(ctx, engine.OpPlan, argv)
	if err != nil {
		return engine.Plan{}, err
	}

	switch result.ExitCode {
	case exitSuccess:
		return decodePlan(engine.OpPlan, result.Stdout)
	case exitBelowFloor:
		return engine.Plan{}, belowFloor(engine.OpPlan, request.Override, result)
	default:
		return engine.Plan{}, failure(engine.OpPlan, result)
	}
}

// Write writes the next release when the change data still meets expect.
func (c *Client) Write(
	ctx context.Context, request engine.Request, expect engine.Expectation,
) (*engine.Proposal, error) {
	argv, err := c.invocations.Write(request, expect)
	if err != nil {
		return nil, fmt.Errorf("engine %s: %w", engine.OpWrite, err)
	}

	result, err := c.run(ctx, engine.OpWrite, argv)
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
		return nil, belowFloor(engine.OpWrite, request.Override, result)
	default:
		return nil, failure(engine.OpWrite, result)
	}
}

// Latest asks for the newest release.
func (c *Client) Latest(ctx context.Context) (*engine.Latest, error) {
	argv, err := c.invocations.Latest()
	if err != nil {
		return nil, fmt.Errorf("engine %s: %w", engine.OpLatest, err)
	}

	result, err := c.run(ctx, engine.OpLatest, argv)
	if err != nil {
		return nil, err
	}

	if result.ExitCode != exitSuccess {
		return nil, failure(engine.OpLatest, result)
	}

	return decodeLatest(result.Stdout)
}

// Notes renders the notes of a released version.
func (c *Client) Notes(ctx context.Context, version engine.Version, format engine.NotesFormat) (string, error) {
	argv, err := c.invocations.Notes(version, format)
	if err != nil {
		return "", fmt.Errorf("engine %s: %w", engine.OpNotes, err)
	}

	result, err := c.run(ctx, engine.OpNotes, argv)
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

// Check validates the change data since a git reference.
func (c *Client) Check(ctx context.Context, since engine.Ref) error {
	argv, err := c.invocations.Check(since)
	if err != nil {
		return fmt.Errorf("engine %s: %w", engine.OpCheck, err)
	}

	result, err := c.run(ctx, engine.OpCheck, argv)
	if err != nil {
		return err
	}

	if result.ExitCode != exitSuccess {
		return failure(engine.OpCheck, result)
	}

	return nil
}

// Capabilities reports what the engine supports. It asks the engine,
// unless the configuration declares the capabilities.
func (c *Client) Capabilities(ctx context.Context) (engine.Capabilities, error) {
	discovery := c.invocations.Discovery()
	if discovery.Argv == nil {
		return discovery.Declared, nil
	}

	result, err := c.run(ctx, engine.OpCapabilities, discovery.Argv)
	if err != nil {
		return engine.Capabilities{}, err
	}

	if result.ExitCode != exitSuccess {
		return engine.Capabilities{}, failure(engine.OpCapabilities, result)
	}

	return decodeCapabilities(result.Stdout)
}

func (c *Client) run(ctx context.Context, op engine.Op, argv []string) (process.Result, error) {
	inv := process.Invocation{
		Dir:  c.dir,
		Argv: argv,
	}

	result, err := c.runner.Capture(ctx, inv)
	if err != nil {
		return process.Result{}, fmt.Errorf("engine %s: %w", op, err)
	}

	return result, nil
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
