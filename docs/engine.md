# Engines

This page is for contributors who work on how freigabezeug talks to changelog engines, or who add an engine. It describes the engine interface in Go, how the contract adapter maps the engine contract onto it, and how a new adapter fits in. To choose the engine of a project, see [Select the engine](configuration.md#select-the-engine).

## The rule

The engine decides the version and the release notes. freigabezeug never works out a version or a bump on its own. It asks the engine, keeps the answer, and passes it back unchanged. Versions, tags, and state tokens are opaque to freigabezeug: it compares and stores them, but never parses one.

## The engine interface

The `internal/engine` package defines the interface that every adapter implements:

```go
type Engine interface {
	Releaser
	Describer
}

type Releaser interface {
	Plan(ctx context.Context, request Request) (Plan, error)
	Write(ctx context.Context, request Request, expect Expectation) (*Proposal, error)
	Latest(ctx context.Context) (*Latest, error)
	Notes(ctx context.Context, version Version, format NotesFormat) (string, error)
	Check(ctx context.Context, since Ref) error
}

type Describer interface {
	Capabilities(ctx context.Context) (Capabilities, error)
}
```

`Engine` joins two small interfaces: the operations on the change data, and what the engine supports beyond them. The operations do the following:

- `Plan` asks for the next release and changes nothing. Its `Plan` has a nil `Next` when there's nothing to release.
- `Write` writes the next release when the change data still meets the expectation: the state token and the version of the plan. It returns the release it wrote, or nil when there was nothing to release.
- `Latest` returns the newest release, or nil when there's no release and no baseline. Its `Bump` is nil for a baseline.
- `Notes` renders the notes of a released version, as Markdown or as a tag message.
- `Check` validates the change data, including the changes since a git reference.
- `Capabilities` reports the inputs that the engine takes, and changes nothing.

`Plan` and `Write` take the same `Request`, so a write yields the release that its plan showed. A request holds two things:

- `Override` is the bump override. `NoOverride` leaves the bump to the engine, and `OverrideWith(BumpMinor)` asks for a minor bump.
- `Inputs` are the values of the [inputs](engine-contract.md#inputs) of the contract: `Date` names the date of the release, and `Force` applies an override below the bump that the changes need.

An adapter may assume that a request only holds inputs that its `Capabilities` report. The steps of a release check that first, and they also check that a release got the date of the `Date` input.

Nothing to release is a value, not an error: a nil `Next` from `Plan`, and a nil proposal from `Write`.

## Typed errors

Each failure that the engine contract tells apart has its own error type with structured fields. The rest of frz checks them with `errors.AsType` and never sees an exit status or the text of stderr as something to branch on:

| Error | Fields | Meaning |
|---|---|---|
| `StateMismatchError` | `Expected` | The change data changed since the plan. Plan again. |
| `VersionMismatchError` | `Expected` | The release would get another version than the plan. |
| `BelowFloorError` | `Op`, `Requested`, `Forceable` | The bump override is below the bump that the changes need. `Forceable` says that the engine takes the `force` input. |
| `UnsupportedInputError` | `Input` | The engine doesn't take an input of the request. Nothing ran. |
| `DateMismatchError` | `Op`, `Requested`, `Got` | The engine took the `date` input and dated the release differently. |
| `UnknownVersionError` | `Version` | The engine has no notes for the version. |
| `IncompatibleEngineError` | `Op`, `Stderr` | The engine rejected the command line, so it may not speak the contract. |
| `MalformedOutputError` | `Op`, `Output`, `Err` | The output isn't what the contract describes. |
| `CommandError` | `Op`, `ExitCode`, `Stderr` | Any other failure. The exit status and stderr are there for display only. |

After a failure, the contract prints nothing on stdout. The fields therefore hold what frz sent, such as the expected state, and not what the engine found.

## Open the selected engine

The `internal/engines` package turns the `engine` setting into an `engine.Engine`, so the command line only calls `engines.Open`:

| Setting | Engine |
|---|---|
| `name: wandelzeug` | The contract adapter with the arguments of the contract after `wlz` |
| `name: git-cliff` | None yet: `Open` fails with an `UnavailableError` |
| `command: [...]` | The contract adapter with the arguments of the contract after the command |
| `operations: {...}` | The contract adapter with the command lines of the operations |

## The contract adapter

The `internal/engine/contract` package implements the interface for engines that speak the [engine contract](engine-contract.md). Its `Invocations` build the command line of each operation:

- `Prefixed(command)` appends exactly the documented arguments to an executable, such as `wlz`.
- `Templated(operations, root)` renders the command lines of the `engine.operations` setting. `NewOperations` parses them and rejects a missing operation or a value that an operation doesn't see.

The client runs each command line in the project root, without a shell, and reads its result the same way, whoever built the command line. `Prefixed` builds the following arguments:

| Operation | Arguments | Exit statuses that the adapter maps |
|---|---|---|
| `Plan` | `next [BUMP] --json` | 6 to `BelowFloorError` |
| `Write` | `batch [BUMP] --expect-state STATE --expect-version VERSION --json` | 3 to nothing to release, 4 to `StateMismatchError`, 5 to `VersionMismatchError`, 6 to `BelowFloorError` |
| `Latest` | `latest --json` | None |
| `Notes` | `notes VERSION --format FORMAT` | 7 to `UnknownVersionError` |
| `Check` | `check --since REF` | None |

For every operation, status 2 maps to `IncompatibleEngineError`, and any other non-zero status to `CommandError`. Status 6 without an override breaks the contract, so it counts as a `CommandError` too. A command line that doesn't render, or an engine that doesn't start, gives an `OpError`. Each of these errors names `engine` as its component, and its message starts with the operation, so frz reports it as `frz: error: engine: notes: exit status 1`, whichever command runs.

The adapter parses the compact JSON that the engine prints without a terminal. It tolerates unknown fields, so the engine can add fields without breaking frz. It rejects output that breaks the documented shape with a `MalformedOutputError`, for example:

- Anything other than exactly one JSON object.
- A release with a version but no tag or bump.
- A previous release with a version but no tag.
- A plan without a state token.
- A bump other than `major`, `minor`, or `patch`.
- A date that isn't an ISO 8601 calendar date, or a date without a release.

A missing field reads as `null`. An engine that doesn't report dates yet therefore works, and only a template that uses `date` fails, as unset.

`docs/engine-contract.md` is the contract that the adapter follows. freigabezeug owns it, and engines such as wandelzeug implement it, as a Go interface works. When the contract leaves something open, close the gap in the contract, then in the adapter and in the engines, instead of guessing.

## Add an engine

A new engine fits in one of three ways:

- **An executable that speaks the contract** needs no code. Point `engine.command` at it.
- **An engine whose command lines differ but whose results follow the contract** needs no code either. Spell out its command lines with `engine.operations`.
- **An engine that doesn't follow the contract**, such as git-cliff, needs an adapter compiled into frz. It implements `engine.Engine` in a package of its own next to `internal/engine/contract`, gets a name in `config.KnownEngines`, and `engines.Open` returns it for that name.

An adapter for an engine like git-cliff maps that engine onto the same operations, and reports the inputs that it can take. For example, it derives its own state token from the change data of a release, so that `Write` can refuse a stale plan, and it reads the latest release from the changelog, because `finalize` looks for a release without a tag. The steps of a release don't change, because they see only the interface.

`frz engine OP` is reserved for exposing the adapters compiled into frz through the engine contract, so that other tools can use them as a `command` engine. It isn't available yet.
