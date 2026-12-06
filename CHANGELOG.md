# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

<!-- wlz:releases -->

<!-- BEGIN wlz:release 0.1.0 -->
## [0.1.0] (2026-12-06)

### Added

* `frz setup` creates `.changes/freigabezeug.yaml`. It picks wandelzeug when `.changes/wandelzeug.yaml` exists, and otherwise asks which engine to use. On a terminal, it also asks how releases get tagged.
* `frz plan` asks the engine for the next release and shows what `frz prepare` would do, without changing anything. `--out` stores the plan in a file, and a bump such as `minor` overrides the bump that the engine picks.
* `frz prepare --plan FILE` has the engine write the release of a plan, only when nothing changed since the plan, and leaves the commit to you. It refuses a working tree with changes or untracked files, and a tag that exists already.
* `frz finalize` tags the checked-out release commit with the latest release of the engine, with its notes as the tag message. When the commit has the tag already, there is nothing to do.
* `frz release` plans, prepares, commits as `release VERSION`, and finalizes in one go. When tagging fails after the commit, the error names the command that finishes the release.
* `frz check --since REF` runs the check of the engine, so the configuration of CI stays the same when the engine changes.
* The `engine` setting selects a known engine with `name`, such as `wandelzeug`, an executable that speaks the engine contract with `command`, or a command line for each operation of the contract with `operations`.
* Tag helpers create the tag of a release through commands of your choice, with templates for the version, the tag, the release date, the bump, the tag message, and the commit. By default, frz creates an annotated git tag, and `frz setup` offers a preset that tags through semverkzeug.
* `--json` prints exactly one JSON value, and each failure that frz tells apart exits with a status of its own, as `docs/commands.md` lists. Messages on stderr start with `frz:`, then `error:` or `note:`, then the command that reports them, or `engine` for an error of the engine, as in `frz: error: prepare: the working tree has changes`. On a terminal, the output and the errors are in colour.
* `frz help COMMAND` shows the help of a command, and `frz --version` prints the installed version. `-C DIR` runs frz as if it started in `DIR`, and `--verbose` logs each command that frz runs.
* `just install` builds `frz` from a checkout and installs it into `~/.local/bin`. `--prefix` sets another installation prefix, and `--destdir` stages the installation for a distribution package.
* Replacements keep the version in other files, such as `package.json`, in step with each release. `frz prepare` updates them after the engine wrote the release, and `frz plan` and `frz check` report a pattern that finds nothing. They take the same settings as the replacements that wandelzeug had before 0.5.0, so a list moves over as it is.
* The engine contract belongs to freigabezeug, and engines such as wandelzeug implement it, as `docs/engine-contract.md` describes. Engines report release dates, which the tag helper, the replacements, and the hooks see as `{{date}}`.
* Hooks run commands of your own around the release: `hooks.beforeWrite` right before the engine writes, such as your tests, and `hooks.afterWrite` after it wrote, such as an update of a lock file. What `afterWrite` changes goes into the release commit, and a failed hook command exits with status 11.
* `frz release --dry-run` runs the checks of a release, including the `check` command of the tag helper, and prints what the release would do, without changing anything. It runs no hook, and with `--json` it prints the plan document, as `frz plan --json` does.
* `frz plan` and `frz release` take `--date DATE`, which dates a release another day than today, such as for a backfill, and `--force`, which applies a bump below the one that the unreleased changes need. Both are inputs of the engine contract: an engine says which inputs it takes, and an input that it doesn't take stops the command with exit status 12 before anything runs. For `engine.operations`, the `inputs` key declares them.
* `frz notes [VERSION]` prints the notes of a release as the engine renders them, as Markdown or, with `--format tag`, as a tag message. Without a version, it prints the notes of the latest release. A release workflow can use it to describe a release on a forge without naming the engine.
* `frz completion SHELL` prints a completion script for bash, zsh, fish, PowerShell, or Nushell. With the script installed, Tab completes the commands of `frz`, their options, the bumps, the formats of `frz notes`, and the directory of `-C`. To install the script, see `docs/completion.md`.
* Each release on GitHub has archives of `frz` for Linux, macOS, and Windows, on amd64 and arm64, so frz installs without Go. The checksums of the archives in `SHA256SUMS`, an SBOM for each archive, and provenance attestations come with them.

<!-- wlz:data date=2026-12-06 hash=h1:sB5alWChmwxV6yGrQYrBjQ
Added:
  - body: "* `frz setup` creates `.changes/freigabezeug.yaml`. It picks wandelzeug when `.changes/wandelzeug.yaml` exists, and otherwise asks which engine to use. On a terminal, it also asks how releases get tagged."
  - body: "* `frz plan` asks the engine for the next release and shows what `frz prepare` would do, without changing anything. `--out` stores the plan in a file, and a bump such as `minor` overrides the bump that the engine picks."
  - body: "* `frz prepare --plan FILE` has the engine write the release of a plan, only when nothing changed since the plan, and leaves the commit to you. It refuses a working tree with changes or untracked files, and a tag that exists already."
  - body: "* `frz finalize` tags the checked-out release commit with the latest release of the engine, with its notes as the tag message. When the commit has the tag already, there is nothing to do."
  - body: "* `frz release` plans, prepares, commits as `release VERSION`, and finalizes in one go. When tagging fails after the commit, the error names the command that finishes the release."
  - body: "* `frz check --since REF` runs the check of the engine, so the configuration of CI stays the same when the engine changes."
  - body: "* The `engine` setting selects a known engine with `name`, such as `wandelzeug`, an executable that speaks the engine contract with `command`, or a command line for each operation of the contract with `operations`."
  - body: "* Tag helpers create the tag of a release through commands of your choice, with templates for the version, the tag, the release date, the bump, the tag message, and the commit. By default, frz creates an annotated git tag, and `frz setup` offers a preset that tags through semverkzeug."
  - body: "* `--json` prints exactly one JSON value, and each failure that frz tells apart exits with a status of its own, as `docs/commands.md` lists. Messages on stderr start with `frz:`, then `error:` or `note:`, then the command that reports them, or `engine` for an error of the engine, as in `frz: error: prepare: the working tree has changes`. On a terminal, the output and the errors are in colour."
  - body: "* `frz help COMMAND` shows the help of a command, and `frz --version` prints the installed version. `-C DIR` runs frz as if it started in `DIR`, and `--verbose` logs each command that frz runs."
  - body: "* `just install` builds `frz` from a checkout and installs it into `~/.local/bin`. `--prefix` sets another installation prefix, and `--destdir` stages the installation for a distribution package."
  - body: "* Replacements keep the version in other files, such as `package.json`, in step with each release. `frz prepare` updates them after the engine wrote the release, and `frz plan` and `frz check` report a pattern that finds nothing. They take the same settings as the replacements that wandelzeug had before 0.5.0, so a list moves over as it is."
  - body: "* The engine contract belongs to freigabezeug, and engines such as wandelzeug implement it, as `docs/engine-contract.md` describes. Engines report release dates, which the tag helper, the replacements, and the hooks see as `{{date}}`."
  - body: "* Hooks run commands of your own around the release: `hooks.beforeWrite` right before the engine writes, such as your tests, and `hooks.afterWrite` after it wrote, such as an update of a lock file. What `afterWrite` changes goes into the release commit, and a failed hook command exits with status 11."
  - body: "* `frz release --dry-run` runs the checks of a release, including the `check` command of the tag helper, and prints what the release would do, without changing anything. It runs no hook, and with `--json` it prints the plan document, as `frz plan --json` does."
  - body: "* `frz plan` and `frz release` take `--date DATE`, which dates a release another day than today, such as for a backfill, and `--force`, which applies a bump below the one that the unreleased changes need. Both are inputs of the engine contract: an engine says which inputs it takes, and an input that it doesn't take stops the command with exit status 12 before anything runs. For `engine.operations`, the `inputs` key declares them."
  - body: "* `frz notes [VERSION]` prints the notes of a release as the engine renders them, as Markdown or, with `--format tag`, as a tag message. Without a version, it prints the notes of the latest release. A release workflow can use it to describe a release on a forge without naming the engine."
  - body: "* `frz completion SHELL` prints a completion script for bash, zsh, fish, PowerShell, or Nushell. With the script installed, Tab completes the commands of `frz`, their options, the bumps, the formats of `frz notes`, and the directory of `-C`. To install the script, see `docs/completion.md`."
  - body: "* Each release on GitHub has archives of `frz` for Linux, macOS, and Windows, on amd64 and arm64, so frz installs without Go. The checksums of the archives in `SHA256SUMS`, an SBOM for each archive, and provenance attestations come with them."
-->
<!-- END wlz:release 0.1.0 -->

<!-- BEGIN wlz:links -->
[0.1.0]: https://github.com/pkgshed/freigabezeug/releases/tag/v0.1.0
<!-- END wlz:links -->
