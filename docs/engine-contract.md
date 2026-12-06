# Engine contract

This contract defines how freigabezeug talks to a changelog engine. It is the interface of freigabezeug: freigabezeug owns it, and any engine that implements it works with frz. wandelzeug, with its `wlz` command, implements it. This page is for authors of engines and for contributors to freigabezeug.

An engine owns the change data of a project. It decides the next version and the release notes, and it writes the release. frz asks it, keeps the answer, and has it write the release only when nothing changed in between. frz never works out a version, a bump, or a date on its own.

## Operations

An engine provides six operations. An engine that speaks the contract as an executable answers the following command lines, where `ENGINE` stands for the executable and its arguments, such as `wlz`:

| Operation | Command line |
|---|---|
| Plan | `ENGINE next [BUMP] [INPUTS] --json` |
| Latest | `ENGINE latest --json` |
| Write | `ENGINE batch [BUMP] [INPUTS] --expect-state STATE --expect-version VERSION --json` |
| Notes | `ENGINE notes VERSION --format FORMAT` |
| Check | `ENGINE check --since REF` |
| Capabilities | `ENGINE capabilities --json` |

`INPUTS` stands for the options of the inputs that frz passes, see [Inputs](#inputs).

frz runs every command in the project root, without a shell. An engine with other command lines can still implement the contract: the `engine.operations` setting of frz spells out a command line for each operation, see [A command per operation](configuration.md#a-command-per-operation). Whatever the command line, the output and the exit statuses follow this contract. For such an engine, the setting also declares the inputs that the engine takes, in place of the `capabilities` operation.

The following rules apply to every operation:

- Without a terminal, the JSON of an operation is one compact object on stdout, and nothing else, without colours. The same change data gives the same bytes. frz always reads this form.
- On a terminal, an engine may indent and colour the JSON.
- When an operation fails, stdout stays empty, and the error goes to stderr. frz shows stderr to the user, but never parses it.
- A field without a value is `null`. frz reads a missing field as `null`, and passes over fields that it doesn't know.

## Override the bump

`next` and `batch` take an override of the bump as their first positional argument: `major`, `minor`, or `patch`. Without one, the engine decides the bump from the changes. An override below the bump that the changes need fails with exit status 6, unless the `force` [input](#inputs) comes with it, and one above it applies. frz passes the same override to both commands, unchanged:

```sh
ENGINE next minor --json
ENGINE batch minor --expect-state "$STATE" --expect-version "$VERSION" --json
```

## Inputs

An input is a value that frz hands to the engine for one release, besides the override of the bump. An engine takes an input or it doesn't, and it says which ones it takes, see [Ask for the capabilities](#ask-for-the-capabilities). frz passes only inputs that the engine advertises. It passes the same inputs to `next` and to `batch`, unchanged, after the override of the bump and in the order of the following table:

```sh
ENGINE next patch --date 2026-01-02 --force --json
ENGINE batch patch --date 2026-01-02 --force --expect-state "$STATE" --expect-version "$VERSION" --json
```

The contract defines these inputs:

| Input | Option | Meaning |
|---|---|---|
| `date` | `--date YYYY-MM-DD` | The date of the release, for a release that gets another date than today, such as a backfill. With it, the `date` of `next` and of `batch` is this date. |
| `force` | `--force` | Applies an override of the bump even when it is below the bump that the changes need, instead of failing with exit status 6. Without an override, it has no effect. |

An engine that gets an input that it doesn't take rejects the command line with exit status 2.

## Ask for the capabilities

`capabilities --json` prints what the engine supports beyond the operations, as one JSON object:

```json
{"inputs":["date","force"]}
```

| Field | Value |
|---|---|
| `inputs` | The names of the [inputs](#inputs) that `next` and `batch` take. An engine that takes none prints an empty list. |

frz passes over names that it doesn't know, so an engine can take inputs that this contract doesn't define yet. frz asks for the capabilities only when it needs them, for example before it passes an input.

## Plan the next release

`next --json` prints the next release as one JSON object:

```json
{"version":"1.5.0","tag":"v1.5.0","date":"2026-11-26","bump":"minor","previousVersion":"1.4.2","previousTag":"v1.4.2","state":"wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY"}
```

The object has these fields, in this order:

| Field | Value |
|---|---|
| `version` | The name of the next release as the engine spells it, with any prefix, or `null` when there's nothing to release |
| `tag` | The tag of the next release, or `null` |
| `date` | The date that `batch` would give the release if it ran now, or `null`. See [Dates](#dates). |
| `bump` | The bump that yields the next release, `major`, `minor`, or `patch`, or `null` |
| `previousVersion`, `previousTag` | The release that the next one follows, or the latest release when there's nothing to release, or `null` before the first release |
| `state` | The state token of the change data, see [State token](#state-token) |

Nothing to release is a value, not an error: `version`, `tag`, `date`, and `bump` are `null`, and the command exits with status 0.

## Ask for the latest release

`latest --json` prints the newest release of the change data, or the baseline that the change data starts from, as one JSON object:

```json
{"version":"1.5.0","tag":"v1.5.0","date":"2026-11-26","bump":"minor","previousVersion":"1.4.2","previousTag":"v1.4.2"}
```

The fields mean what they mean for `next --json`, which has `state` besides. After a release, `latest --json` repeats what `batch --json` printed, without its `state`:

| Field | Value |
|---|---|
| `version` | The latest release as the engine spells it |
| `tag` | Its tag |
| `date` | Its release date, or `null` when the engine doesn't know it, such as for a baseline from before the engine |
| `bump` | The most significant part that changed from the latest stable release below it, or from 0.0.0 for a first release, which is the bump that yielded it. A baseline has `null`, because the engine didn't release it. |
| `previousVersion`, `previousTag` | The highest release below it, or `null` when there's none |

Before the first release and without a baseline, every field is `null`, and the command exits with status 0.

## Write the release

`batch --expect-state STATE --expect-version VERSION` writes the release only when the change data still has the state token of the plan, and only when the release gets the version of the plan. It reads the change data once, compares its token, and renders the release from the same bytes, so the release is the one that the plan predicted.

`batch` checks in this order and stops at the first failure, before it changes anything:

1. When the change data changed since the plan, for example because a change arrived, the command fails with exit status 4.
2. With nothing to release, the command fails with exit status 3.
3. With an override below the bump that the changes need, and without the `force` input, the command fails with exit status 6.
4. When the release would get another version than `--expect-version` names, the command fails with exit status 5.

A stale state thus wins over nothing to release, so frz plans again before it concludes that nothing is left.

With `--json`, `batch` prints the same object as `next --json`. Its `date` is the date that the written release got, and its `state` is the token of the change data that the release consumed, the one that `--expect-state` names.

The write is atomic: when `batch` fails, it has changed nothing. The same change data on the same date gives the same files, byte for byte.

## Render the notes of a release

`notes VERSION --format FORMAT` renders the notes of a released version on stdout. It works after `batch` removed the changes that the release consumed.

- `--format markdown` suits the description of a release on a forge.
- `--format tag` suits the message of a tag, which forges show as plain text.

A version that the change data lacks, or one that the engine can't render the notes of, such as a release from before the engine, fails with exit status 7.

## Check the release branch

`check --since REF` validates the change data, including the changes on the commits since `HEAD` forked from `REF`. It also accepts a branch that releases the changes, one whose commits consume changes and add the releases that hold them, so the release branch of a bot passes the same check as every other branch.

## Dates

A date is an ISO 8601 calendar date, such as `2026-11-26`. The engine dates releases, and frz passes the dates on to the templates of the tag helper and the replacements:

- The `date` of `next` is the date that `batch` would give the release if it ran now, so it can differ from the date of the write, unless the `date` input names it.
- The `date` of `batch` is the date that the written release got. It is the date of the release.
- The `date` of `latest` is the date of the latest release, or `null` when the engine doesn't know it.

An engine dates a release today in UTC, unless frz passes the `date` [input](#inputs), which names the date of the release.

## State token

The state token, such as `wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY` from wandelzeug, is opaque: frz stores it and passes it back, but never parses it or builds one.

The token covers the change data and everything else that can change what a release writes, such as the configuration of the engine, the changelog, and the unreleased changes. It also covers the name and the version of the engine, so a token from another engine or another version never matches. Times, git, the environment, and the entries of other tools in the `.changes` directory stay out, because they don't change what a release writes. The override of the bump and the [inputs](#inputs) stay out too, because frz passes them to `batch` as it passed them to `next`.

## The `.changes` directory

`.changes` is a shared directory for release tooling. An engine that keeps its data there follows these rules:

- It names its own entries after itself, such as `wandelzeug.yaml`.
- It never reads, checks, creates, or deletes an entry of another tool, such as `freigabezeug.yaml`.
- The entries of other tools stay out of its state token.

## Check an engine against the contract

The repository of freigabezeug holds conformance tests, which check an engine against this contract. They run the commands of the engine directly and check its answers: the fields and their order, the exit statuses, the order of the checks of `batch`, and the inputs that the engine advertises. To check `wlz`, run `just conformance wlz` in a checkout of freigabezeug. To check another engine, add a driver for it, see the [development guide](development.md#check-an-engine-against-the-contract).

## Exit statuses

| Status | Meaning |
|---|---|
| 0 | Success, including nothing to release for `next` |
| 1 | Any other failure |
| 2 | A mistake in the command line, such as an input that the engine doesn't take |
| 3 | `batch` has nothing to release |
| 4 | `batch` found another state than `--expect-state` names |
| 5 | `batch` would release another version than `--expect-version` names |
| 6 | `next` or `batch` got an override below the bump that the changes need, without the `force` input |
| 7 | `notes` can't render the notes of the version |
