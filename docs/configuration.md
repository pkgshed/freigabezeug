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
| `engine.operations` | | A command line per operation of the engine contract: `plan`, `write`, `latest`, `notes`, and `check`. |
| `tagHelper` | No | The commands that tag a release. Without it, frz creates an annotated git tag. See [Tag helpers](tag-helpers.md). |
| `tagHelper.create` | With `tagHelper` | The command that creates the tag. |
| `tagHelper.check` | No | A command that runs before anything changes. |
| `tagHelper.env` | No | Extra environment variables for both commands. |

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

`engine.operations` spells out the command line of each operation of the engine contract, for an engine with another command line. All five operations are required:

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

## Strict parsing

frz reads the file strictly, so that a typo never goes unnoticed:

- An unknown key, such as `tagHelpers`, fails.
- A key that appears twice fails.
- A file with several YAML documents fails.
- A command must be a list, such as `[wlz]`, not a string.
- A template that names an unknown value, or a value that its command doesn't see, fails when frz loads the file. See [Template values](tag-helpers.md#template-values) and [A command per operation](#a-command-per-operation).
