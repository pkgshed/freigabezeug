# Development

This page is for contributors to freigabezeug. It lists the checks, the two kinds of tests, and how to record the fixtures of the contract adapter.

## Before you begin

You need the following tools on your `PATH`:

- [Go](https://go.dev) 1.27 or later. The `go.mod` files pin the toolchain `go1.27.4`, which an older go command fetches and switches to by itself, unless `GOTOOLCHAIN` is set to `local`.
- [just](https://just.systems), which runs the recipes in the `justfile`.
- git.
- `wlz` from [wandelzeug](https://github.com/pkgshed/wandelzeug), in a version that speaks the engine contract in [engine-contract.md](engine-contract.md). The integration tests fail without it.
- `ssh-keygen`, which one integration test uses to sign a tag.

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
| `just test-integration` | Runs the integration tests against the `wlz` on `PATH`. |
| `just changes` | Checks the change files with the `wlz` on `PATH`. |
| `just fmt` | Formats the code. |
| `just build` | Builds `frz` into `dist/frz`. |
| `just install` | Builds `frz` and installs it into `~/.local/bin`. See [Install from the checkout](#install-from-the-checkout). |
| `just record-fixtures` | Records the fixtures of the contract adapter again. |

## Record your changes

freigabezeug keeps its own changelog with wandelzeug, as wandelzeug does. To record a change that users notice, run `wlz new` in the checkout, and commit the change file together with the change. Work without anything notable gets `wlz new --empty --reason TEXT`. The [skill of wandelzeug](https://github.com/pkgshed/wandelzeug/blob/main/plugins/wandelzeug/skills/wandelzeug/SKILL.md) says which changes are notable and how to word their entries.

Never edit `CHANGELOG.md` by hand: the releases come from the change files.

## Install from the checkout

`just install` builds `frz` and installs it into `~/.local/bin`. `--prefix` sets another installation prefix, and the command goes into its `bin` directory. For a distribution package, `--destdir` stages the installation into a build root, as in `just install --prefix=/usr --destdir="$pkgdir"`.

## Tests

The unit tests run without an engine. The tests of the contract adapter replay fixtures, and the tests of the output compare against golden files under `testdata`. To update the golden files after an intended change of the output, run `go test -update` on the package whose golden files changed, such as `go test ./cmd/frz -update`, and review the diff. Only packages with golden files know the `-update` flag.

The tests of the questions of `frz setup` run the test binary as frz in a pseudo-terminal, as the tests of `wlz new` do in wandelzeug. They answer the queries that the questions send to the terminal, wait for each question, and type the keys. They run on Unix only.

The integration tests in `internal/integration` sit behind the `integration` build tag. They build `frz`, then run it against the real `wlz` in temporary git repositories, with the git configuration of the host kept out.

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
3. Have the engines implement the change, such as wandelzeug.
4. Record the fixtures again from the new `wlz` with `just record-fixtures`, update the state constants and `recordedOn` in the tests of the adapter, and run `just ci`.
