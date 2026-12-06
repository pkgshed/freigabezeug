# Development

This page is for contributors to freigabezeug. It lists the checks, the two kinds of tests, and how to record the fixtures of the contract adapter.

## Before you begin

You need the following tools on your `PATH`:

- [Go](https://go.dev) 1.27 or later. The `go.mod` files pin the toolchain `go1.27.4`, which an older go command fetches and switches to by itself, unless `GOTOOLCHAIN` is set to `local`.
- [just](https://just.systems), which runs the recipes in the `justfile`.
- git.
- Python 3.9 or later, which runs the fake engine of the integration tests. The tests fail without it.
- [uv](https://docs.astral.sh/uv/), which runs the tools that check the fake engine in `just quality`.
- `ssh-keygen`, which one integration test uses to sign a tag.
- `wlz` from [wandelzeug](https://github.com/pkgshed/wandelzeug), which keeps the changelog of freigabezeug and checks its change files in `just ci`. The tests don't need it, but `just conformance wlz` and `just record-fixtures` run it.

golangci-lint needs no installation: its version is pinned in its own module under `tools/golangci-lint`, and the recipes run it with `go tool`.

## Run the checks

To run everything that CI runs, run the following command:

```sh
just ci
```

`just ci` lints the code, verifies the module graph, runs the unit and integration tests, and checks the change files with `wlz check`. The `justfile` also has recipes for parts of it:

| Recipe | What it does |
|---|---|
| `just quality` | Lints the code with the pinned golangci-lint, which also checks the format. |
| `just verify` | Checks that the module is tidy and resolves without changes. |
| `just test` | Runs the unit tests with the race detector. |
| `just test-integration` | Runs the integration tests against the fake engine. See [Tests](#tests). |
| `just check-fake-engine` | Checks the types and the annotations of the fake engine. See [The fake engine](#the-fake-engine). |
| `just conformance [ENGINE]` | Checks an engine against the engine contract: `fake`, the default, or `wlz`. See [Check an engine against the contract](#check-an-engine-against-the-contract). |
| `just changes` | Checks the change files with the `wlz` on `PATH`. |
| `just fmt` | Formats the code. |
| `just build` | Builds `frz` into `dist/frz`. |
| `just install` | Builds `frz` and installs it into `~/.local/bin`. See [Install from the checkout](#install-from-the-checkout). |
| `just record-fixtures` | Records the fixtures of the contract adapter again. |
| `just rehearse-release` | Rehearses a release in a clone of the checkout. See [Release freigabezeug](#release-freigabezeug). |

## Record your changes

freigabezeug keeps its own changelog with wandelzeug, as wandelzeug does. To record a change that users notice, run `wlz new` in the checkout, and commit the change file together with the change. Work without anything notable gets `wlz new --empty --reason TEXT`. The [skill of wandelzeug](https://github.com/pkgshed/wandelzeug/blob/main/plugins/wandelzeug/skills/wandelzeug/SKILL.md) says which changes are notable and how to word their entries.

Never edit `CHANGELOG.md` by hand: the releases come from the change files.

## Install from the checkout

`just install` builds `frz` and installs it into `~/.local/bin`. `--prefix` sets another installation prefix, and the command goes into its `bin` directory. For a distribution package, `--destdir` stages the installation into a build root, as in `just install --prefix=/usr --destdir="$pkgdir"`.

## Tests

The unit tests run without an engine. The tests of the contract adapter replay fixtures, and the tests of the output compare against golden files under `testdata`. To update the golden files after an intended change of the output, run `go test -update` on the package whose golden files changed, such as `go test ./cmd/frz -update`, and review the diff. Only packages with golden files know the `-update` flag.

The tests of the questions of `frz setup` run the test binary as frz in a pseudo-terminal, as the tests of `wlz new` do in wandelzeug. They answer the queries that the questions send to the terminal, wait for each question, and type the keys. They run on Unix only.

The integration tests in `internal/integration` sit behind the `integration` build tag. They build `frz`, then run it in temporary git repositories, with the git configuration of the host kept out. They run against a fake engine, not against `wlz`, so that they test frz and not an engine, and they need `python3` on `PATH` for it.

### The fake engine

`internal/integration/testdata/fake-engine/bin/fake-engine` is a minimal engine that speaks the [engine contract](engine-contract.md), written in Python 3.9 or later with the standard library only. Its docstring describes its files: a configuration in `.changes/fake-engine.json`, a change per file in `.changes/fake-engine/`, and the releases in `.changes/fake-engine/releases.json`. The configuration sets whether releases have dates, which inputs it takes, and a baseline. `FAKE_ENGINE_TODAY` sets the date of today, so the tests never depend on the clock.

The tests put the fake engine on `PATH`, so a configuration names it as `command: [fake-engine]`. For the tests of `engine.name: wandelzeug`, `withWlzStandIn` puts a `wlz` first on `PATH` that runs the fake engine.

When frz needs something new from engines, extend the fake engine with it, after the contract, see [Update the engine contract](#update-the-engine-contract).

The fake engine is fully type annotated. Its directory is a [uv](https://docs.astral.sh/uv/) project, whose `pyproject.toml` and `uv.lock` pin the tools that check it: [ty](https://docs.astral.sh/ty/) checks its types against Python 3.9, and [ruff](https://docs.astral.sh/ruff/) checks that every function is fully annotated, which ty doesn't check. `just check-fake-engine` runs both, and `just quality` runs it too. The tests don't go through uv: the fake engine needs nothing beyond the standard library, so they run it with the `python3` on `PATH`.

### Check an engine against the contract

The conformance tests in `internal/integration/conformance_test.go` check an engine against the engine contract. They run its commands directly, without frz, so a failure points at the engine. They run against the fake engine with the other integration tests, which keeps the fake engine honest. To check `wlz` instead, run the following command:

```sh
just conformance wlz
```

The contract leaves the change data to the engine, so each engine needs a small driver in the tests that sets it up and records a change. To check another engine, add a driver for it next to the one of `wlz`.

## Release freigabezeug

freigabezeug releases itself with frz and wandelzeug, and GitHub Actions publish the release:

1. On `main`, run `frz release --dry-run`, then `frz release`. frz writes the changelog through `wlz`, commits it as `release VERSION`, and tags the commit `vVERSION`, which your git configuration may sign.
2. Push the commit and the tag. The release workflow in `.github/workflows/release.yaml` runs the checks, renders the notes with `frz notes`, and has [goreleaser](https://goreleaser.com) publish the GitHub release with an archive for Linux, macOS, and Windows on amd64 and arm64, an SBOM per archive, and `SHA256SUMS`. Then it attests the provenance of the archives.

The CI workflow rehearses a release of every commit: `scripts/rehearse-release.sh` releases the commit with frz in a clone of the checkout, recording a change first when nothing is pending, and builds the release with goreleaser without publishing it. It checks that the built `frz` reports the version of the release. The job summary shows the notes and the checksums.

goreleaser and syft, which writes the SBOMs, only run in CI. They are therefore pinned release binaries, which `scripts/install-release-tools.sh` downloads and checks against their SHA-256, rather than Go tools under `tools/`: their sources would fill the module cache of every developer. To rehearse a release on Linux on x86-64, install them, and run the rehearsal with them on `PATH`:

```sh
just install-release-tools /tmp/release-tools
PATH="/tmp/release-tools:$PATH" just rehearse-release
```

CI installs the `wlz` that `wlz_version` in the `justfile` names, with `just install-wlz`.

## Record the engine fixtures

The fixtures of the contract adapter under `internal/engine/contract/testdata/recorded` come from a real `wlz`. To record them again, for example after the contract changed, run the following command:

```sh
just record-fixtures
```

The script runs fixed scenarios in temporary repositories and writes the arguments, stdout, stderr, and exit status of each command. Change files get fixed names, so the state tokens change only with the version of `wlz`. After a new version of `wlz`, update the state constants in the tests of the adapter to match. `wlz` dates the releases that it plans or writes on the day of the recording, so update `recordedOn` to that day too.

Fixtures under `testdata/synthetic` are written by hand. They hold output that a correct engine never prints, such as broken JSON.

## Update the engine contract

`docs/engine-contract.md` is the interface of freigabezeug, which engines such as wandelzeug implement. freigabezeug owns it, so a change to the contract starts here. Change it in this order:

1. Change `docs/engine-contract.md`.
2. Change the contract adapter in `internal/engine/contract` and its tests, with new hand-written fixtures where the recorded ones can't show the change yet.
3. Change the fake engine and the conformance tests to match the contract, and use the change in the integration tests. frz is then done, whatever the engines can do yet.
4. Have the engines implement the change, such as wandelzeug, and check them with `just conformance wlz`.
5. Record the fixtures again from the new `wlz` with `just record-fixtures`, update the state constants and `recordedOn` in the tests of the adapter, and run `just ci`.
