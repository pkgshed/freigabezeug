# freigabezeug

freigabezeug runs releases on top of a changelog engine. The engine, such as [wandelzeug](https://github.com/pkgshed/wandelzeug), owns the change data and decides the next version and the release notes. freigabezeug asks the engine, keeps its answer, has it write the release only when nothing changed in between, commits, and tags through a tag helper of your choice. It installs as the `frz` command.

This README is for maintainers who release a project that keeps its changes with a changelog engine. Projects without a changelog don't need freigabezeug: use `semverkzeug bump` instead.

## How it fits together

- **The changelog engine** owns the changes and decides the version and the notes. freigabezeug talks to it only through the [engine contract](docs/engine-contract.md). wandelzeug, with its `wlz` command, is the first engine.
- **freigabezeug** runs the steps of a release: plan, prepare, commit, and finalize. It never works out a version on its own. The only files that it writes are those of its [replacements](docs/configuration.md#replacements), which keep the version in other files, such as `package.json`, in step with each release. Its [hooks](docs/configuration.md#hooks) run commands of your own before and after the engine writes.
- **The tag helper** creates the tag. By default it creates an annotated git tag. [semverkzeug](https://github.com/0x5a17ed/semverkzeug) is one alternative.

A release bot can run the same steps across a merge request: `frz plan` and `frz prepare` on a release branch, then `frz finalize` after the merge.

## Install

To install the `frz` command with [Go](https://go.dev) 1.27 or later, run the following command:

```sh
go install github.com/pkgshed/freigabezeug/cmd/frz@latest
```

Go puts `frz` into the `bin` directory of `go env GOPATH`, which must be on your `PATH`. freigabezeug also needs git and the engine on your `PATH`, such as `wlz`.

To install without Go, download the archive for your system from the [releases](https://github.com/pkgshed/freigabezeug/releases), and put the `frz` from it into a directory on your `PATH`. Each release lists the checksums of its archives in `SHA256SUMS`, and has an SPDX SBOM for each archive. To check that an archive was built by the release workflow of this repository, run the following command:

```sh
gh attestation verify ARCHIVE --repo pkgshed/freigabezeug
```

Replace `ARCHIVE` with the path of the downloaded archive.

To install from a checkout with [just](https://just.systems), run `just install`, which builds `frz` and puts it into `~/.local/bin`. To install it under another prefix, such as `/usr/local`, pass `--prefix`.

To complete commands and options with Tab, install the completion script for your shell, see [Shell completion](docs/completion.md).

## Get started

This section takes a project that uses wandelzeug to its first release with `frz`.

1. In the project root, create the configuration. frz picks wandelzeug because `.changes/wandelzeug.yaml` exists, and asks how releases get tagged:

   ```sh
   frz setup
   ```

2. Record at least one change with `wlz new`, and commit it together with `.changes/freigabezeug.yaml`. `frz release` needs a clean working tree.
3. Look at the plan, which changes nothing:

   ```sh
   frz plan
   ```

   To also run the checks of the release, such as the one that refuses an existing tag, run `frz release --dry-run`, which changes nothing either.

4. Release, which writes the changelog through the engine, commits it as `release VERSION`, and tags the commit:

   ```sh
   frz release
   ```

To confirm the release, run `git show --stat HEAD` and `git tag --list`. freigabezeug doesn't push: push the commit and the tag yourself.

## The `.changes` directory

`.changes` is a shared directory for release tooling. Each tool owns only the entries named after itself, and leaves every other entry alone:

| Entry | Owner |
|---|---|
| `freigabezeug.yaml` | freigabezeug, see [Configuration](docs/configuration.md) |
| `wandelzeug.yaml` | wandelzeug, its configuration |
| `unreleased/` | wandelzeug, its change files |
| `.draft.md`, `.gitignore` | wandelzeug, see its documentation |

A new tool keeps its configuration in `.changes/TOOL.yaml`, where `TOOL` is its name. wandelzeug reserves `config.yaml`, the old name of its configuration. The entries of other tools stay out of the state token of wandelzeug, so adding `freigabezeug.yaml` never makes a plan stale.

## Documentation

- [Commands](docs/commands.md): `setup`, `plan`, `prepare`, `finalize`, `release`, and `check`, their output, and their exit statuses.
- [Configuration](docs/configuration.md): `.changes/freigabezeug.yaml`, how frz finds it, the engine setting, the replacements that keep the version in other files in step, and the hooks that run your commands around the write.
- [Shell completion](docs/completion.md): the completion scripts for bash, zsh, fish, PowerShell, and Nushell, and how to install them.
- [Tag helpers](docs/tag-helpers.md): the commands that tag a release, their values, and presets for git and semverkzeug.
- [Engines](docs/engine.md): the engine interface, how frz uses the engine contract, and how a new adapter fits in.
- [Engine contract](docs/engine-contract.md): the interface of freigabezeug that engines implement.
- [Development](docs/development.md): the checks, the tests, and the fixtures.

## Licence

freigabezeug is available under the [0BSD licence](LICENSE).
