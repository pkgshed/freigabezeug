# Copy of the wandelzeug engine contract

This file copies the "Engine contract" section of `docs/releases.md` from wandelzeug at commit `f4163e7de3140bd0f117d2822de5a38aa463e248` (the merge of `contract-follow-ups` into `main` on 2026-11-26). freigabezeug was built against this copy and `wlz` version `0.4.1-0.20261126164248-f4163e7de314`. Everything below the rule is the section word for word. Don't edit it here: when the contract changes, copy the section again and update this note. Its relative links point into the wandelzeug repository, so they don't resolve here.

---

## Engine contract

A release orchestrator can leave the version to wandelzeug. It asks for the next release, keeps the answer, and has wandelzeug write the release only when nothing changed in between. It uses the following commands:

| Operation | Command |
|---|---|
| Plan | `wlz next [BUMP] --json` |
| Latest | `wlz latest --json` |
| Write | `wlz batch [BUMP] --expect-state STATE [--expect-version VERSION] --json` |
| Notes | `wlz notes VERSION` |
| Check | `wlz check --since REF` |

Everything in this section is stable, so new versions of wandelzeug keep it: the commands and their arguments, the bump override, the JSON objects with their fields in their order, the exit statuses, the order of the checks of `batch`, and the rules for the `.changes` directory. An orchestrator never works out a version or a bump on its own.

### Override the bump

`next` and `batch` take an override of the bump as their first positional argument: `major`, `minor`, or `patch`. Without one, the bump defaults to `auto`, so the unreleased changes decide. An override below the bump that the changes need fails with exit status 6, and one above it applies. An orchestrator that overrides the bump passes the same override to both commands, unchanged:

```sh
wlz next minor --json
wlz batch minor --expect-state "$STATE" --expect-version "$VERSION" --json
```

### Plan the next release

`wlz next --json` prints the next release as one JSON object on stdout, and nothing else:

```json
{"version":"1.5.0","tag":"v1.5.0","bump":"minor","previousVersion":"1.4.2","previousTag":"v1.4.2","state":"wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY"}
```

The object has these fields, in this order:

| Field | Value |
|---|---|
| `version` | The name of the next release, with the `versionPrefix`, or `null` when there's nothing to release |
| `tag` | The tag of the next release, with the `tagPrefix`, or `null` |
| `bump` | The bump that yields the next release, after the `bumpStrategy`, or `null` |
| `previousVersion`, `previousTag` | The release that the next one follows, or the latest release when there's nothing to release, or `null` before the first release |
| `state` | The state token of the inputs |

Nothing to release is a value, not an error: `version`, `tag`, and `bump` are `null`, and the command exits with status 0. Without a terminal, the object is compact and has no colours, and the same inputs give the same bytes, which is the form to parse. On a terminal, the same object is indented, and coloured unless `NO_COLOR` is set. When a command fails, stdout stays empty, and the error goes to stderr.

### Ask for the latest release

`wlz latest --json` prints the newest release in the changelog, or the baseline, as one JSON object:

```json
{"version":"1.5.0","tag":"v1.5.0","bump":"minor","previousVersion":"1.4.2","previousTag":"v1.4.2"}
```

The fields mean what they mean for `next --json`, which has `state` besides, so after a release, `latest --json` repeats what `batch --json` printed without its `state`:

| Field | Value |
|---|---|
| `version` | The latest release as the changelog spells it |
| `tag` | Its tag, with the `tagPrefix` |
| `bump` | The most significant part that changed from the latest stable release below it, or from 0.0.0 for a first release, which is the bump that yielded it. A baseline has `null`, because wandelzeug didn't release it. |
| `previousVersion`, `previousTag` | The highest release below it, or `null` when there's none |

Before the first release and without a baseline, every field is `null`, and the command exits with status 0.

### Write the release

`wlz batch --expect-state STATE` writes the release only when the inputs still have the state token of the plan. It reads the inputs once, compares their token, and renders the release from the same bytes, so the release is the one that the plan predicted:

```sh
wlz batch --expect-state "$STATE" --expect-version "$VERSION" --json
```

- When the inputs changed since the plan, for example because a change file arrived, the command fails with exit status 4 and changes nothing.
- With nothing to release, the command fails with exit status 3.
- With an override below the bump that the changes need, the command fails with exit status 6.
- With `--expect-version`, a release that would get another version fails with exit status 5 and changes nothing.

`batch` checks in this order and stops at the first failure, before it changes anything: the state, then whether there's anything to release, then the floor of the override, then the expected version. A stale state thus wins over nothing to release, so an orchestrator plans again before it concludes that nothing is left.
- With `--json`, it prints the same object as `next --json`. Its `state` is the token of the inputs that the release consumed, the one that `--expect-state` names. To get the state after the release, run `wlz next --json` again.

The same inputs give the same changelog, byte for byte. wandelzeug dates the release today in UTC. `--date` exists for tests and backfills, and `wlz batch VERSION` with a semantic version still works, but neither is part of the contract.

### Render the notes of a release

`wlz notes VERSION` renders the notes of a release from its data block, so it works after `batch` deleted the change files. `--format markdown`, the default, suits the description of a release on a forge, and `--format tag` the message of a tag. A version that the changelog lacks, and a release without a data block, fail with exit status 7, see [Show the notes of a release](changelog.md#show-the-notes-of-a-release).

### Check the release branch

`wlz check --since REF` accepts a branch that releases the changes: one whose commits delete change files and add releases that hold exactly their entries, see [Release diffs](changes.md#release-diffs). So the release branch of a bot passes the same check as every other branch.

### State token

The state token, such as `wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY`, is opaque: store it and pass it back, but don't parse it or build one. It covers every input that can change what a release writes: the configuration, the changelog, the unreleased change files, and the files of the replacements. It also covers the name and the version of wandelzeug, so a token from another version never matches. Times, git, the environment, and the entries of other tools in `.changes` stay out, because they don't change what a release writes, see [The `.changes` directory](changes.md#the-changes-directory).

### Exit statuses

The exit statuses are stable:

| Status | Meaning |
|---|---|
| 0 | Success, including nothing to release for `next` |
| 1 | Any other failure |
| 2 | A mistake in the command line |
| 3 | `batch` has nothing to release |
| 4 | `batch` found another state than `--expect-state` names |
| 5 | `batch` would release another version than `--expect-version` names |
| 6 | `next`, `batch`, or `release` got an explicit bump below the bump that the unreleased changes need |
| 7 | `notes` found no release of the version, or one without a data block |
