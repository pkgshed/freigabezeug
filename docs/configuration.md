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
  command: [wlz]
```

The following configuration also tags through semverkzeug and sets the committer of the tag:

```yaml
engine:
  command: [wlz]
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
| `engine` | Yes | The changelog engine, with exactly one of `command` and `builtin`. |
| `engine.command` | | An executable that speaks the [engine contract](engine-contract.md), as an argv list, such as `[wlz]`. |
| `engine.builtin` | | Reserved for engines compiled into frz. There are none yet, so this setting fails. |
| `tagHelper` | No | The commands that tag a release. Without it, frz creates an annotated git tag. See [Tag helpers](tag-helpers.md). |
| `tagHelper.create` | With `tagHelper` | The command that creates the tag. |
| `tagHelper.check` | No | A command that runs before anything changes. |
| `tagHelper.env` | No | Extra environment variables for both commands. |

Nothing else has a default. In particular, a `tagHelper` setting takes nothing from the default tag helper: when you set `tagHelper`, set `create` too.

## The engine command

`engine.command` is the start of a command line, without a shell. frz appends the arguments of the engine contract, such as `next --json`, and runs the command in the project root. A program without a slash comes from your `PATH`, and a relative path resolves against the project root:

```yaml
engine:
  command: [go, run, github.com/pkgshed/wandelzeug/cmd/wlz@latest]
```

An engine that rejects the command line of the contract, such as a `wlz` from before the contract, fails with an error that says that it may not speak the contract.

## Strict parsing

frz reads the file strictly, so that a typo never goes unnoticed:

- An unknown key, such as `tagHelpers`, fails.
- A key that appears twice fails.
- A file with several YAML documents fails.
- A command must be a list, such as `[wlz]`, not a string.
- A template that names an unknown value, or a value that its command doesn't see, fails when frz loads the file. See [Template values](tag-helpers.md#template-values).
