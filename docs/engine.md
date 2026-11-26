# Engines

This page is for contributors who work on how freigabezeug talks to changelog engines, or who add an engine. It describes the engine interface in Go, how the contract adapter maps the engine contract onto it, and how a new adapter fits in. To choose the engine of a project, see [Configuration](configuration.md#the-engine-command).

## The rule

The engine decides the version and the release notes. freigabezeug never works out a version or a bump on its own. It asks the engine, keeps the answer, and passes it back unchanged. Versions, tags, and state tokens are opaque to freigabezeug: it compares and stores them, but never parses one.

## The engine interface

The `internal/engine` package defines the interface that every adapter implements:

```go
type Engine interface {
	Plan(ctx context.Context, override Override) (Plan, error)
	Write(ctx context.Context, override Override, expect Expectation) (*Proposal, error)
	Latest(ctx context.Context) (*Latest, error)
	Notes(ctx context.Context, version Version, format NotesFormat) (string, error)
	Check(ctx context.Context, since Ref) error
}
```

The operations do the following:

- `Plan` asks for the next release and changes nothing. Its `Plan` has a nil `Next` when there's nothing to release.
- `Write` writes the next release when the inputs still meet the expectation: the state token and the version of the plan. It returns the release it wrote, or nil when there was nothing to release.
- `Latest` returns the newest release, or nil when there's no release and no baseline. Its `Bump` is nil for a baseline.
- `Notes` renders the notes of a released version, as Markdown or as a tag message.
- `Check` validates the change data, including the changes since a git reference.

`Plan` and `Write` take the same `Override`, so a write yields the release that its plan showed. `NoOverride` leaves the bump to the engine, and `OverrideWith(BumpMinor)` asks for a minor bump.

Nothing to release is a value, not an error: a nil `Next` from `Plan`, and a nil proposal from `Write`.

## Typed errors

Each failure that the engine contract tells apart has its own error type with structured fields. The rest of frz checks them with `errors.AsType` and never sees an exit status or the text of stderr as something to branch on:

| Error | Fields | Meaning |
|---|---|---|
| `StateMismatchError` | `Expected` | The inputs changed since the plan. Plan again. |
| `VersionMismatchError` | `Expected` | The release would get another version than the plan. |
| `BelowFloorError` | `Op`, `Requested` | The bump override is below the bump that the changes need. |
| `UnknownVersionError` | `Version` | The engine has no notes for the version. |
| `IncompatibleEngineError` | `Op`, `Stderr` | The engine rejected the command line, so it may not speak the contract. |
| `MalformedOutputError` | `Op`, `Output`, `Err` | The output isn't what the contract describes. |
| `CommandError` | `Op`, `ExitCode`, `Stderr` | Any other failure. The exit status and stderr are there for display only. |

After a failure, the contract prints nothing on stdout. The fields therefore hold what frz sent, such as the expected state, and not what the engine found.

## The contract adapter

The `internal/engine/contract` package implements the interface for an executable that speaks the [engine contract](engine-contract.md), such as `wlz`. The `engine.command` setting selects it. The adapter appends exactly the documented arguments to the command and runs it in the project root, without a shell:

| Operation | Arguments | Exit statuses that the adapter maps |
|---|---|---|
| `Plan` | `next [BUMP] --json` | 6 to `BelowFloorError` |
| `Write` | `batch [BUMP] --expect-state STATE --expect-version VERSION --json` | 3 to nothing to release, 4 to `StateMismatchError`, 5 to `VersionMismatchError`, 6 to `BelowFloorError` |
| `Latest` | `latest --json` | None |
| `Notes` | `notes VERSION --format FORMAT` | 7 to `UnknownVersionError` |
| `Check` | `check --since REF` | None |

For every operation, status 2 maps to `IncompatibleEngineError`, and any other non-zero status to `CommandError`. Status 6 without an override breaks the contract, so it counts as a `CommandError` too.

The adapter parses the compact JSON that the engine prints without a terminal. It tolerates unknown fields, so the engine can add fields without breaking frz. It rejects output that breaks the documented shape with a `MalformedOutputError`, for example:

- Anything other than exactly one JSON object.
- A release with a version but no tag or bump.
- A previous release with a version but no tag.
- A plan without a state token.
- A bump other than `major`, `minor`, or `patch`.

The copy of the contract in `docs/engine-contract.md` is the reference for the adapter. When the contract leaves something open, that's a gap in the documentation of the engine: ask for it to be fixed there instead of guessing.

## Add an adapter

A new engine fits in one of two ways:

- **An executable that speaks the contract** needs no code. Point `engine.command` at it.
- **An adapter compiled into frz**, a builtin, implements `engine.Engine` in a package of its own next to `internal/engine/contract`. The `engine.builtin` setting will select it by name. It is reserved and fails until frz has a builtin.

A builtin adapter for an engine with another command line, such as git-cliff, maps that command line onto the same five operations. For example, it derives its own state token from the inputs of a release, so that `Write` can refuse a stale plan. The steps of a release don't change, because they see only the interface.

`frz engine OP` is reserved for exposing the builtin adapters through the engine contract, so that other tools can use them as a `command` engine. It isn't available yet.
