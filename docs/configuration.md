# Configuration

This reference describes `.changes/freigabezeug.yaml`, the configuration of freigabezeug, and how `frz` finds it. For the tag helper settings in detail, see [Tag helpers](tag-helpers.md).

## Location

The configuration lives in `.changes/freigabezeug.yaml` in the project root. The file is required: without it, every command except `frz setup` fails and names the path it looked for.

frz looks for `.changes/freigabezeug.yaml` in the current directory and then in each parent directory, as wandelzeug does. You can therefore run frz anywhere inside a project. The directory that holds `.changes` is the project root: the engine and the tag helper run there. To work on another project, pass `-C DIR`, and frz looks from `DIR` upwards instead.

In a monorepo, each project keeps its own `.changes` directory, and frz uses the closest one.

`.changes` is shared with other release tooling, and freigabezeug owns only `freigabezeug.yaml` in it. See [The `.changes` directory](../README.md#the-changes-directory).

## Create the configuration

To create the configuration with a few questions, run `frz setup` in the project root. See [frz setup](commands.md#frz-setup). You can also write the file by hand.

## Example

The following configuration uses wandelzeug as the engine and the default tag helper:

```yaml
engine:
  name: wandelzeug
```

The following configuration also tags through semverkzeug and sets the committer of the tag:

```yaml
engine:
  name: wandelzeug
tagHelper:
  check: [semverkzeug, -C, "{{root}}", bump, "{{bump}}", --expect, "{{version}}", --dry-run]
  create: [semverkzeug, -C, "{{root}}", bump, "{{bump}}", --expect, "{{version}}", --message-file, "{{messageFile}}"]
  env:
    GIT_COMMITTER_EMAIL: release@example.com
```

## Settings

The file has the following settings:

| Setting | Required | Meaning |
|---|---|---|
| `engine` | Yes | The changelog engine, with exactly one of `name`, `command`, and `operations`. See [Select the engine](#select-the-engine). |
| `engine.name` | | A known engine: `wandelzeug`, or `git-cliff`, which isn't available yet. |
| `engine.command` | | An executable that speaks the [engine contract](engine-contract.md), as an argv list, such as `[./tools/wlz]`. |
| `engine.operations` | | A command line per operation of the engine contract: `plan`, `write`, `latest`, `notes`, and `check`, and the arguments of the `inputs` that the engine takes. |
| `tagHelper` | No | The commands that tag a release. Without it, frz creates an annotated git tag. See [Tag helpers](tag-helpers.md). |
| `tagHelper.create` | With `tagHelper` | The command that creates the tag. |
| `tagHelper.check` | No | A command that runs before anything changes. |
| `tagHelper.env` | No | Extra environment variables for both commands. |
| `replacements` | No | Files that repeat the version, such as `package.json`, which `frz prepare` keeps in step with each release. See [Replacements](#replacements). |
| `hooks` | No | Commands of your own that `frz prepare` and `frz release` run before and after the engine writes. See [Hooks](#hooks). |
| `hooks.beforeWrite` | No | Commands that run right before the engine writes, such as your tests. They must leave the working tree as they found it. |
| `hooks.afterWrite` | No | Commands that run after the engine wrote the release and frz updated the replacements. What they change goes into the release commit. |

Nothing else has a default. In particular, a `tagHelper` setting takes nothing from the default tag helper: when you set `tagHelper`, set `create` too.

## Select the engine

`engine` selects the changelog engine in one of three ways. Every engine runs in the project root, without a shell. A program without a slash comes from your `PATH`, and a relative path resolves against the project root.

### A known engine

`engine.name` selects an engine that frz knows:

```yaml
engine:
  name: wandelzeug
```

- `wandelzeug` runs `wlz` from your `PATH` through the engine contract.
- `git-cliff` is reserved for an adapter that frz doesn't have yet. It fails with an error that says so.

An unknown name fails when frz loads the file, and the error lists the known names.

### An executable that speaks the engine contract

`engine.command` is the start of a command line, for an engine that speaks the [engine contract](engine-contract.md) as `wlz` does, such as a fork of wandelzeug under another path. frz appends the documented arguments of each operation, such as `next --json`:

```yaml
engine:
  command: [go, run, github.com/pkgshed/wandelzeug/cmd/wlz@latest]
```

An engine that rejects the command line of the contract, such as a `wlz` from before the contract, fails with an error that says that it may not speak the contract.

### A command per operation

`engine.operations` spells out the command line of each operation of the engine contract, for an engine with another command line. The command lines of `plan`, `write`, `latest`, `notes`, and `check` are all required. The sixth operation of the contract, `capabilities`, has no command line here, because the `inputs` key declares the inputs instead, see [Inputs of the operations](#inputs-of-the-operations):

```yaml
engine:
  operations:
    plan: [my-engine, next, "{{bump}}", --json]
    write: [my-engine, batch, "{{bump}}", --state, "{{state}}", --version, "{{version}}"]
    latest: [my-engine, latest, --json]
    notes: [my-engine, notes, "{{version}}", --format, "{{format}}"]
    check: [my-engine, check, --since, "{{since}}"]
```

Each argument is a template, as in the tag helper. The operations see the following values:

| Operation | Values |
|---|---|
| `plan` | `bump`, `root` |
| `write` | `bump`, `state`, `version`, `root` |
| `latest` | `root` |
| `notes` | `version`, `format`, `root` |
| `check` | `since`, `root` |

The values mean the following:

- `bump`: the bump override, `major`, `minor`, or `patch`, or `auto` without an override, which leaves the bump to the engine.
- `state` and `version`: the state token and the version of the plan, which `write` must still find.
- `format`: `markdown` or `tag`, the format of the notes.
- `since`: the git revision that `frz check --since` names.
- `root`: the project root.

Only the command lines are free. The commands print what the engine contract describes, and exit with its statuses. `plan` and `write` print the object of the next release, `latest` the object of the latest release, and `notes` the text of the notes.

#### Inputs of the operations

`--date` and `--force` of `frz plan` and `frz release` are [inputs of the engine](commands.md#inputs-of-the-engine), which an engine takes or doesn't. An engine behind `engine.name` or `engine.command` says itself which inputs it takes. For `engine.operations`, you declare them: list the arguments that pass each input that your engine takes under `inputs`:

```yaml
engine:
  operations:
    plan: [my-engine, next, "{{bump}}", --json]
    # write, latest, notes, and check
    inputs:
      date: [--date, "{{date}}"]
      force: [--force]
```

frz appends the arguments of an input to the command lines of `plan` and `write` when a command sets the input, the date before the force. An input without an entry is one that the engine doesn't take, so its option fails with exit status 12. The arguments are templates: `date` sees `date`, the date as `YYYY-MM-DD`, and `root`, and `force` sees `root`.

## Replacements

Some files repeat the version of a release, such as the `version` field in `package.json`. To have `frz prepare` and `frz release` update them, list them under `replacements`:

```yaml
replacements:
  - path: package.json
    find: '^  "version": "[^"]*",$'
    replace: '  "version": "{{version}}",'
```

Each replacement needs these keys:

- `path`: the file, relative to the project root. It must stay inside the project root.
- `find`: a regular expression in the [syntax of Go](https://pkg.go.dev/regexp/syntax), which has no lookaround and no backreferences. `^` and `$` match at line breaks, so a pattern can anchor to a line.
- `replace`: a template with the values `version`, `tag`, `date`, `bump`, `previousVersion`, and `previousTag` of the release, as in the tag helper. `date` is the date that the engine gave the release. The rendered text replaces every match as it is, so a `$` in it stays a `$`. A value that isn't set fails, such as `previousTag` for the first release, or `date` with an engine that reports no dates.

Several replacements of one file apply in their order. A missing file or a pattern that matches nothing stops `plan`, `prepare`, and `release` before anything changes, so no file keeps an old version unnoticed, and `frz check` reports it too. `prepare` writes the files only after the engine wrote the release, and writes none of them when the engine changed one of them too, such as the changelog.

The settings match the replacements of wandelzeug. To move the replacements of a project from wandelzeug to frz, move the `replacements` list from `.changes/wandelzeug.yaml` to `.changes/freigabezeug.yaml` in one commit. While both keep a replacement of the same file, `frz prepare` stops with an error that says so.

## Hooks

Hooks run commands of your own before and after the engine writes a release, such as your tests before, and an update of a lock file after. `frz prepare` and `frz release` run them. `frz plan` only checks that their commands render, and `frz finalize` and `frz check` run none:

```yaml
hooks:
  beforeWrite:
    - command: [just, ci]
  afterWrite:
    - command: [npm, install, --package-lock-only]
    - command: [./scripts/update-docs, "{{version}}", "{{date}}"]
```

`hooks` has two settings, and each is optional:

- `beforeWrite`: commands that run once the checks of `prepare` passed, right before the engine writes. See [Before the write](#before-the-write).
- `afterWrite`: commands that run after the engine wrote the release and frz updated the files of the replacements. See [After the write](#after-the-write).

Each entry of a hook needs a `command` key: the program and its arguments, as a list. The entry is an object, so that later versions of frz can add keys to it.

The commands of a hook run in their order, in the project root, without a shell. They are connected to your terminal, as the tag helper is, and their output goes to stderr, so that `--json` keeps stdout to one JSON value. Before each command, frz names it on stderr, such as `frz: hook afterWrite: npm install --package-lock-only`. The first command that fails or doesn't start stops the hook, and frz exits with status 11.

### Values of the hooks

Each argument is a template, as in the tag helper. The commands see the values `version`, `tag`, `date`, `bump`, `previousVersion`, `previousTag`, and `root`:

- `beforeWrite` sees the planned release. Its `date` is the date that the engine would have given the release when frz planned it.
- `afterWrite` sees the release that the engine wrote, with the date that the release got.

A template that names an unknown value fails when frz loads the file. A value that isn't set fails in `frz plan`, and in `frz prepare` before anything changes, such as `previousTag` for the first release, or `date` with an engine that reports no dates.

To use a value in a shell script, pass it to the script as an argument instead of writing it into the script, so that the shell never parses the value:

```yaml
hooks:
  afterWrite:
    - command: [sh, -c, 'echo "$1" > VERSION.txt', sh, "{{version}}"]
```

### Before the write

`beforeWrite` suits checks that may take a while, such as a test suite. frz runs it after the checks that take little time: the clean working tree, the new tag, the check of the tag helper, and the replacements. When a command fails, nothing has changed.

The commands must leave the working tree as they found it. After the hook, frz checks the working tree again. When a command changed or added a file, `prepare` stops before the engine writes, with exit status 8, and names the files. Ignored files don't count, so build output in an ignored directory is fine. Commands that change files belong in `afterWrite`.

The engine still compares its change data with the plan when it writes. A change that arrives while the hook runs therefore stops the write with exit status 4.

### After the write

`afterWrite` updates files that follow from the release, such as a lock file that repeats the version of `package.json`. It runs after the replacements, so it sees their files updated. `frz release` stages every change with `git add --all`, so the release commit holds what the commands changed, untracked files too. A command that changes the files of the engine, such as a formatter that rewrites the changelog, must leave them readable for the engine, because `frz finalize` asks the engine for the release.

When a command of `afterWrite` fails, the engine has written the release already, and frz can't undo that. The working tree holds the release, uncommitted, and the error lists the commands that are left to run, starting with the one that failed:

```
frz: error: release: release 1.5.0 is written but not committed: hook afterWrite: exit status 1: npm install --package-lock-only
  left to run: npm install --package-lock-only
  left to run: ./scripts/update-docs 1.5.0 2026-11-26
  help: the working tree holds the release that the engine wrote, so fix the problem, run the commands that are left, commit the release, then run "frz finalize"
```

To start over instead, undo the changes in the working tree, for example with `git restore .`, and remove the files that the commands added.

## Strict parsing

frz reads the file strictly, so that a typo never goes unnoticed:

- An unknown key, such as `tagHelpers`, fails.
- A key that appears twice fails.
- A file with several YAML documents fails.
- A command must be a list, such as `[wlz]`, not a string.
- An entry of a hook must be an object with a `command` key, such as `{command: [just, ci]}`, not a bare list.
- A template that names an unknown value, or a value that its command doesn't see, fails when frz loads the file. See [Template values](tag-helpers.md#template-values) and [A command per operation](#a-command-per-operation).
