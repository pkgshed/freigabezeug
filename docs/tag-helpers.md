# Tag helpers

A tag helper is the pair of commands that tag a release. This guide describes when frz runs them, the values they see, and presets for git and semverkzeug.

## How a tag helper works

The `tagHelper` setting in `.changes/freigabezeug.yaml` holds the following entries:

- `create`: required. The command that creates the tag.
- `check`: optional. A command that runs before anything changes. When it fails, the step stops.
- `env`: optional. Extra environment variables for both commands, on top of those of frz.

Both commands are argv lists. They run without a shell, in the project root, attached to your terminal: they read from its stdin, which signing prompts need, and write to stderr. Each argument and each variable value is a template.

frz runs the commands at the following points:

| Step | `check` | `create` |
|---|---|---|
| `frz prepare` | Before the engine writes the release | Never |
| `frz finalize` | Before `create` | After `check` |
| `frz release` | Before the engine writes the release, and again before `create` | After the commit |

After `create`, frz checks that the tag exists and points at the release commit.

## Template values

A template holds values in double braces, such as `{{tag}}` or `{{ tag }}`. There are no sections and no escapes. A template fails for a value that isn't set, so a missing value never turns into an empty argument.

The templates see the following values:

| Value | Meaning | Seen by |
|---|---|---|
| `version` | The version of the release, as the engine spells it | `check`, `create`, `env` |
| `tag` | The tag of the release | `check`, `create`, `env` |
| `date` | The release date as the engine reports it, such as `2026-11-26`: in `prepare`, the date that the plan expects, and in `finalize`, the date of the latest release. An engine that reports no dates leaves it unset. | `check`, `create`, `env` |
| `bump` | The bump of the release: `major`, `minor`, or `patch`. A baseline from before the engine has none. | `check`, `create`, `env` |
| `previousVersion`, `previousTag` | The release before it. The first release has none. | `check`, `create`, `env` |
| `root` | The project root | `check`, `create`, `env` |
| `message` | The tag message, which the engine renders as the notes of the release in the tag format | `create` |
| `messageFile` | A file that holds the tag message | `create` |
| `commit` | The full object name of the release commit | `create` |

Only `create` sees `message`, `messageFile`, and `commit`, because they exist only after the commit and after the notes render. A template that names a value outside its command fails when frz loads the configuration.

`frz finalize` looks up the tag before it renders any template. When the tag of a baseline exists already, `finalize` succeeds even though the baseline has no `bump`.

## Default: an annotated git tag

Without a `tagHelper` setting, frz creates an annotated git tag with the following setting:

```yaml
tagHelper:
  create: [git, tag, --annotate, --cleanup=whitespace, --file, "{{messageFile}}", "{{tag}}", "{{commit}}"]
```

git signs the tag when the git setting `tag.gpgSign` is on, with your signing key and format, such as GPG or SSH.

## Preset: semverkzeug

`frz setup` writes this preset when you pick semverkzeug.

[semverkzeug](https://github.com/0x5a17ed/semverkzeug) derives versions from git tags. Use version 0.8.0 or later, which has `--expect` and `--message-file`. With the following setting, semverkzeug creates the tag and also checks that the version of the engine follows from the existing tags:

```yaml
tagHelper:
  check: [semverkzeug, -C, "{{root}}", bump, "{{bump}}", --expect, "{{version}}", --dry-run]
  create: [semverkzeug, -C, "{{root}}", bump, "{{bump}}", --expect, "{{version}}", --message-file, "{{messageFile}}"]
```

semverkzeug tags the checked-out commit, which is the release commit, because `frz finalize` requires it to be checked out.

The preset needs `bump`. A baseline from before the engine has none, so the preset can't tag an untagged baseline. A baseline that has its tag already is no problem.

In a monorepo, semverkzeug scopes the tags of a project by its directory, as in `mod/v1.2.0`. Set the tag prefix of the engine to match, such as `tagPrefix: mod/v` for wandelzeug.

## Custom tag helpers

The following setting creates the tag with an inline message and sets the committer of the tag from the release:

```yaml
tagHelper:
  create: [git, tag, --annotate, --message, "{{message}}", "{{tag}}", "{{commit}}"]
  env:
    GIT_COMMITTER_EMAIL: "release+{{version}}@example.com"
```

To run several commands, call a script of your own as the command. frz runs no shell itself, but a configured command can be one.

## Finish an untagged release

When the tag helper fails during `frz release`, the release commit exists without its tag. The error names the commit, the file in the git directory that keeps the tag message, and two ways to finish:

- Run the reported `frz finalize --commit COMMIT` command after you fix the cause, such as a missing signing key. It renders the message again and runs the tag helper.
- Run the reported tag helper command directly. It reads the kept tag message file.

`frz finalize` is idempotent, so running it again after a success does nothing.
