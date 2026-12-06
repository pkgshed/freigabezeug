# Commands

This reference describes each command of `frz`, its flags, its output, and its exit statuses. For the configuration that the commands read, see [Configuration](configuration.md).

## Overview

A release has four steps. `frz release` runs them in a row on your machine. A release bot runs them across a merge request instead:

| Step | Command | Changes |
|---|---|---|
| Plan | `frz plan` | Nothing |
| Prepare | `frz prepare --plan FILE` | The files that the engine writes, such as the changelog |
| Commit | `git commit`, or `frz release` | A commit `release VERSION` |
| Finalize | `frz finalize` | The tag of the release |

`frz check` and `frz notes` stand apart from the steps. `frz check` runs the check of the engine in CI, and `frz notes` prints the notes of a release, for example for the release on a forge. `frz setup` comes before all of them: it creates the configuration of a project once.

## Global flags

Every command takes the following flags:

| Flag | Meaning |
|---|---|
| `-C DIR`, `--directory=DIR` | Run as if frz started in `DIR`. frz looks for the configuration from `DIR` upwards, and relative paths in `--out` and `--plan` resolve against `DIR`. |
| `--json` | Print exactly one JSON value on stdout. |
| `-v`, `--verbose` | Log each command that frz runs to stderr. |
| `--version` | Print the version and quit. |
| `-h`, `--help` | Show the help of frz or of a command. `frz help COMMAND` shows the same as `frz COMMAND --help`. |

## Output

Each command prints text for people by default. With `--json`, it prints exactly one JSON value on stdout instead. The rules match those of wandelzeug:

- Without a terminal, the JSON is compact, on one line, and the text has no colours.
- On a terminal, the JSON is indented, and its keys and nulls have colours. The text has colours too. `NO_COLOR` or a `TERM` of `dumb` turns the colours off.
- A line of text starts with what happened, such as `released`, in green for something done, in yellow for a change, and faint where nothing changed. Versions are red, and what you could type, such as a tag, a commit, or a quoted command, is cyan.
- A note on stderr says why a command has nothing to do, or what to do next, after `frz: note:`.
- When a command fails, stdout stays empty. The error goes to stderr after `frz: error:`, followed by the problems behind it, such as the changed files of a working tree, and by help on how to fix it after `help:`.
- Each message of frz on stderr starts with `frz:`, its label, and the part of frz that reports it, as in `frz: error: prepare:` or `frz: note: plan:`. That part is the command that runs, or `engine` for an error of the engine, such as an engine that exits with an unexpected status. The name `frz` sets the message apart from the output of the engine, git, the tag helper, and the hooks, which write to stderr too. The further lines of a message, such as the stderr of a failed engine, and the problems and the help of an error, are indented.

For example, a working tree with an untracked file stops `frz prepare` with the following error:

```
frz: error: prepare: the working tree has changes
  notes.txt: untracked
  help: commit or remove them first, untracked files too, because "git add --all" would otherwise stage them into the release commit
```

Commands that you might want to watch, such as `git commit` with its git hooks, the tag helper with its signing prompts, and the commands of the [hooks](configuration.md#hooks), write their output to stderr. stdout therefore keeps its single value.

## frz setup

Creates `.changes/freigabezeug.yaml` in the working directory, to onboard a project:

```
frz setup
```

`setup` takes the following steps:

1. It refuses to run if `.changes/freigabezeug.yaml` exists already, before it asks anything. It never replaces a configuration.
2. It picks the engine. With `.changes/wandelzeug.yaml` in place, the engine is wandelzeug, which `setup` writes as `name: wandelzeug`. Otherwise `setup` asks which engine to use: wandelzeug, or another executable that speaks the [engine contract](engine-contract.md), whose command line it then asks for and writes as `command`. The command line splits at spaces. For arguments with spaces, edit the file afterwards. `setup` doesn't write a command per operation: see [A command per operation](configuration.md#a-command-per-operation) to write one by hand.
3. It asks how releases get tagged: with an annotated git tag, the default, or with the [semverkzeug preset](tag-helpers.md#preset-semverkzeug). For semverkzeug, it writes the preset into the file. For git, it writes no `tagHelper` setting, because the default applies.
4. It writes the file, with comments that explain each setting, and creates `.changes` if needed.

The questions need a terminal on stdin and stderr. They draw on stderr, so stdout keeps its single value with `--json`. Without a terminal, `setup` keeps the default tag helper, and fails when it has to ask for the engine.

`setup` never runs the engine and never commits. When you pick wandelzeug for a project without `.changes/wandelzeug.yaml`, the next steps tell you to run `wlz init`.

With `--json`, `setup` prints what it wrote. `engine` has the shape of the setting, with `name` or `command`, and `detected` is `true` when `.changes/wandelzeug.yaml` picked the engine:

```json
{"path":"/src/project/.changes/freigabezeug.yaml","engine":{"name":"wandelzeug"},"detected":true,"tagHelper":"git"}
```

## frz plan

Asks the engine for the next release and changes nothing:

```
frz plan [BUMP] [--date DATE] [--force] [--out FILE]
```

- `BUMP`: optional. Overrides the bump with `major`, `minor`, or `patch`. Without it, the engine decides. The engine refuses a bump below the one that the unreleased changes need, unless `--force` comes with it.
- `--date DATE`: dates the release `DATE`, as `YYYY-MM-DD`, instead of today, for example for a backfill. See [Inputs of the engine](#inputs-of-the-engine).
- `--force`: applies a `BUMP` below the one that the unreleased changes need. Without a `BUMP`, it has no effect. See [Inputs of the engine](#inputs-of-the-engine).
- `--out FILE`: stores the plan in `FILE` for `frz prepare`. frz writes the file through a temporary file and a rename, so it never holds half a plan.

`plan` also applies the [replacements](configuration.md#replacements) to the current files in memory, without writing them, so that a missing file or a pattern without a match fails now instead of in `prepare`. It renders the commands of the [hooks](configuration.md#hooks) without running them, so that a value that isn't set fails now too.

The text shows the next release, its tag and bump, the release it follows, the state token of the engine, and what `frz prepare` would do with the plan, including the files that the replacements would update:

```
planned 1.5.0 with tag v1.5.0, dated 2026-11-26, a minor bump after 1.4.2
state wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY

"frz prepare --plan FILE" would, without a commit:
  1. refuse a working tree with changes or untracked files
  2. refuse to run if the tag v1.5.0 exists already
  3. have the engine write 1.5.0, provided that its change data still has the state wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY
```

With nothing to release, `plan` prints nothing on stdout and says so in a note on stderr, as `wlz next` does.

With `--json`, frz prints the plan document, byte for byte what `--out` stores:

```json
{"format":"freigabezeug.plan/1","override":null,"inputs":{"date":null,"force":false},"plan":{"version":"1.5.0","tag":"v1.5.0","date":"2026-11-26","bump":"minor","previousVersion":"1.4.2","previousTag":"v1.4.2","state":"wlz1:OUhjG2e8jv3KpN0xGd5gq4fR7uDqXbSs1-L9mA2cZtY"}}
```

The document has the following fields:

| Field | Value |
|---|---|
| `format` | `freigabezeug.plan/1`, the version of the format. |
| `override` | The bump override, or `null`. |
| `inputs` | The inputs of the engine that the plan was made with: `date` is the date of `--date`, or `null`, and `force` says whether `--force` was set. `frz prepare` passes them to the engine again. |
| `plan` | The answer of the engine, with the fields of the [engine contract](engine-contract.md#plan-the-next-release) in their order: `version`, `tag`, `date`, and `bump` are `null` when there's nothing to release. `date` is the date that a write would give the release now. |

The document has no timestamps, so the same plan gives the same bytes. Reading a plan file is strict: another format or an unknown field fails.

Nothing to release is not a failure for `plan`: it exits with status 0.

### Inputs of the engine

`--date` and `--force` are inputs of the [engine contract](engine-contract.md#inputs): frz hands them to the engine, which decides the release with them. Not every engine takes every input. Before frz passes one, it asks the engine which inputs it takes, and an input that the engine doesn't take stops the command with exit status 12, before the engine plans anything:

```
frz: error: engine: the engine doesn't take the date input
  help: leave --date out, or use an engine that takes it
```

frz passes the same inputs to the plan and to the write. The plan file keeps them, so `frz prepare` needs no options for them. With `--date`, frz also checks that the release got that date.

When a `BUMP` is below the one that the unreleased changes need, the command fails with exit status 6. If the engine takes `--force`, the help of the error says so.

Store a plan file outside the working tree, for example in a temporary directory or in the `.git` directory. A plan file inside the working tree is an untracked file, so `frz prepare` refuses to run.

## frz prepare

Has the engine write the release of a plan, without committing it:

```
frz prepare --plan FILE
```

- `--plan FILE`: required. The plan file that `frz plan --out FILE` stored.

`prepare` takes the following steps, and stops at the first one that fails:

1. It refuses a working tree that isn't clean, before it calls the engine. Untracked files count too, because `git add --all` would otherwise stage them into the release commit.
2. It refuses a plan without a release.
3. It refuses to run if the tag of the planned release exists already.
4. It runs the `check` command of the tag helper, if there is one. See [Tag helpers](tag-helpers.md).
5. It applies the [replacements](configuration.md#replacements) in memory, and stops when a file is missing or a pattern finds nothing.
6. It renders the commands of the [hooks](configuration.md#hooks), and runs the `beforeWrite` hook. It stops when a command fails, and before the engine writes when a command changed the working tree.
7. It has the engine write the release with the bump override and the [inputs](#inputs-of-the-engine) of the plan, its state token, and its version. The engine changes nothing when its change data changed since the plan, or when the release would get another version.
8. It writes the files of the replacements, each through a temporary file and a rename. When the engine changed one of these files too, `prepare` writes none of them and says so.
9. It runs the `afterWrite` hook. When a command fails, the error lists the commands that are left to run. See [After the write](configuration.md#after-the-write).

`prepare` doesn't commit. Besides the engine, only the replacements and the `afterWrite` hook write. The engine writes the release atomically.

With `--json`, `prepare` prints the release that the engine wrote, and the files that the replacements updated:

```json
{"version":"1.5.0","tag":"v1.5.0","bump":"minor","updated":["package.json"]}
```

## frz finalize

Tags the release commit with the latest release of the engine:

```
frz finalize [--commit REV]
```

- `--commit REV`: the release commit. It defaults to `HEAD`, and it must be the checked-out commit.

The engine reads only the working tree, so `finalize` never reads files from another revision. It takes the following steps:

1. It refuses a commit that isn't checked out, and a working tree that isn't clean.
2. It asks the engine for its latest release, and fails when there is none.
3. It looks up the tag of that release. When the tag exists on the commit, `finalize` succeeds and does nothing. When the tag exists on another commit, it fails. It looks the tag up before it renders any template, so a tagged baseline without a bump still succeeds.
4. It renders the tag message with the notes of the engine and keeps it in the git directory, as `FRZ_TAG_MESSAGE`.
5. It runs the `check` command of the tag helper, if there is one, and then its `create` command.
6. It confirms that the tag points at the commit, and removes the tag message file.

When tagging fails, the tag message file stays, and the error names it.

With `--json`, `finalize` prints the tagged release. `created` is `false` when the tag existed already:

```json
{"version":"1.5.0","tag":"v1.5.0","commit":"373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d","created":true}
```

## frz release

Plans, prepares, commits, and finalizes a release in one go, on your machine:

```
frz release [BUMP] [--date DATE] [--force] [--dry-run]
```

- `BUMP`: optional. Overrides the bump, as for `frz plan`.
- `--date DATE` and `--force`: the [inputs of the engine](#inputs-of-the-engine), as for `frz plan`.
- `--dry-run`, `-n`: runs the checks and prints what the release would do, but changes nothing. See [Check a release without changing anything](#check-a-release-without-changing-anything).

`release` stops at the first failure. Before the commit, nothing has changed except what the engine, the replacements, and the `afterWrite` hook wrote, as for `prepare`. To commit, it stages every change with `git add --all` and commits as `release VERSION`. The working tree was clean before, so the commit holds only the release, the files of the replacements, and what the `afterWrite` hook changed. Your git configuration applies, including git hooks and commit signing.

After the commit, `release` checks that the engine names the written release as its latest one, and tags the commit as `finalize` does. When tagging fails after the commit, the error names the untagged commit, and its help names the command that finishes the release, the tag helper command that tags the commit directly, and the file that keeps the tag message, such as:

```
frz: error: release: commit 373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d of release 1.5.0 stays untagged: tag helper create: exit status 128: git tag --annotate --cleanup=whitespace --file /src/project/.git/FRZ_TAG_MESSAGE v1.5.0 373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d
  help: fix the problem, then run "frz -C /src/project finalize --commit 373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d", or tag the commit directly with: git tag --annotate --cleanup=whitespace --file /src/project/.git/FRZ_TAG_MESSAGE v1.5.0 373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d, the tag message stays in /src/project/.git/FRZ_TAG_MESSAGE
```

With `--json`, `release` prints the release, its commit, and the files that the replacements updated:

```json
{"version":"1.5.0","tag":"v1.5.0","bump":"minor","commit":"373a0da6d0f9f3a7f7e2b197835aa270eec7ed1d","updated":["package.json"]}
```

### Check a release without changing anything

With `--dry-run`, `release` runs the checks that come before the engine writes, and then stops. It refuses a working tree that isn't clean, plans, applies the [replacements](configuration.md#replacements) in memory, renders the commands of the [hooks](configuration.md#hooks), refuses to run if the tag exists already, and runs the `check` command of the tag helper, if there is one. It runs no hook, because hooks may take long or act outside the working tree. A failed check exits with the same status as without `--dry-run`, and so does a plan without a release, with status 3.

The text lists the checks that passed and what `release` would do:

```
planned 1.5.0 with tag v1.5.0, dated 2026-11-26, a minor bump after 1.4.2
checked that the working tree is clean
checked that the tag v1.5.0 is new
ran the check command of the tag helper
checked the replacements in package.json

"frz release" would, without --dry-run:
  1. have the engine write 1.5.0
  2. update the version in package.json
  3. commit as "release 1.5.0"
  4. tag the commit as v1.5.0 through the tag helper
```

With `--json` and `--dry-run`, `release` prints the plan document, byte for byte what [`frz plan --json`](#frz-plan) prints.

## frz notes

Prints the notes of a release as the engine renders them:

```
frz notes [VERSION] [--format FORMAT]
```

- `VERSION`: optional. A released version, as the engine names it, such as `1.5.0`. Without it, `notes` prints the notes of the latest release.
- `--format FORMAT`: `markdown`, the default, which suits the description of a release on a forge, or `tag`, which suits the message of a tag.

`notes` passes the notes operation of the [engine contract](engine-contract.md#render-the-notes-of-a-release) through, and prints the notes unchanged. A release workflow can therefore describe a release on a forge without naming the engine:

```sh
frz notes "${GITHUB_REF_NAME#v}" > notes.md
```

A version without notes, such as a baseline from before the engine, fails with exit status 7. Without a version and without any release, `notes` fails with exit status 1.

With `--json`, `notes` prints the version, the format, and the notes:

```json
{"version":"1.5.0","format":"markdown","notes":"## 1.5.0 (2026-11-26)\n\n- Added the thing.\n"}
```

## frz check

Runs the check of the engine, so that the CI configuration stays the same when the engine changes:

```
frz check --since REF
```

- `--since REF`: required. The engine also checks the changes on the commits since `HEAD` forked from `REF`, such as `origin/main`.

frz passes the check through to the engine. When the check fails, the error shows what the engine reported. Then frz checks that each [replacement](configuration.md#replacements) finds its pattern in its file, so that CI notices a broken pattern before a release does.

With `--json`, `check` prints the reference it checked against:

```json
{"since":"origin/main"}
```

## frz completion

Prints a completion script for your shell:

```
frz completion SHELL
```

- `SHELL`: required. One of `bash`, `zsh`, `fish`, `pwsh`, and `nu`.

With the script installed, Tab completes the commands, their options, the bumps, the formats of `frz notes`, and the directory of `-C`. To install the script, see [Shell completion](completion.md).

## Exit statuses

frz exits with one of the following statuses. Statuses 3 to 6 match those of `wlz`:

| Status | Meaning |
|---|---|
| 0 | Success, including `plan` with nothing to release and `finalize` on a commit that has its tag already |
| 1 | Any other failure, such as a failure of the engine, of git, or of the configuration, or a `setup` that refuses an existing configuration |
| 2 | A mistake in the command line, or the reserved `frz engine` command |
| 3 | `prepare` or `release` has nothing to release |
| 4 | The plan is stale: the change data of the engine changed since the plan |
| 5 | The engine would release another version than the plan |
| 6 | The bump override is below the bump that the unreleased changes need, and `--force` isn't set |
| 7 | The engine has no notes for the version, for example for a baseline from before the engine, in `finalize` or `notes` |
| 8 | The working tree isn't clean, a `beforeWrite` hook changed it, or the commit to finalize isn't checked out |
| 9 | The tag exists already: on another commit for `finalize`, or at all for `prepare` and `release` |
| 10 | The tag helper failed. After a commit of `release`, the error also names the untagged commit |
| 11 | A command of a [hook](configuration.md#hooks) failed or didn't start. After the engine wrote, the error also lists the commands that are left to run |
| 12 | The engine doesn't take an [input](#inputs-of-the-engine) of the command, such as `--date` |

After status 4, plan again. Don't conclude from a stale plan that nothing is left to release.

## frz engine

`frz engine` is reserved for exposing the engines compiled into frz through the engine contract, for other tools. It exits with status 2.
