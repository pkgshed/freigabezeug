# golangci_lint runs the linter pinned in its own module, from any directory
# of this repository.
golangci_lint := "go tool -modfile=" + quote(justfile_directory() / "tools/golangci-lint/go.mod") + " golangci-lint"

# List the recipes.
_default:
    @just --list

# Run everything that the CI pipeline runs.
ci: quality checks

# Lint the code with the pinned golangci-lint, which also checks the format.
quality:
    cd tools/golangci-lint && go mod tidy -diff
    {{ golangci_lint }} run ./...

# Verify the module graph, run the unit and integration tests, and check
# the change files.
checks: verify test test-integration changes

# Check that the module is tidy and resolves without changes.
verify:
    go mod tidy -diff
    go list -m -mod=readonly all

# Run the unit tests with the race detector.
test:
    go test -race -count 1 ./...

# Run the integration tests against the fake engine, which needs python3.
# They need no real engine.
test-integration:
    go test -race -count 1 -tags integration ./internal/integration/...

# Check an engine against the engine contract: fake, the default, or wlz.
conformance ENGINE="fake":
    FRZ_CONFORMANCE_ENGINE={{ quote(ENGINE) }} go test -count 1 -tags integration -run '^TestConformance' ./internal/integration/

# Format the code with the formatters of the linter configuration.
fmt:
    {{ golangci_lint }} fmt ./...

# Check the change files of freigabezeug with the wlz on PATH.
changes:
    wlz check

# Record the fixtures of the contract adapter from the wlz on PATH.
record-fixtures:
    scripts/record-engine-fixtures.sh

# Build frz into dist/frz for this machine.
build:
    scripts/build.sh dist/frz

# Distribution packaging stages the installation into a build root, for
# example: just install --prefix=/usr --destdir="$pkgdir"
[doc("Build and install the command into DESTDIR/PREFIX/bin, by default ~/.local/bin.")]
[arg("PREFIX", long="prefix", help="Absolute installation prefix; the command goes into PREFIX/bin")]
[arg("DESTDIR", long="destdir", help="Staging root prepended to PREFIX, for distribution packaging")]
install PREFIX=(home_directory() / ".local") DESTDIR="": build
    ./scripts/install.sh {{ quote(PREFIX) }} {{ quote(DESTDIR) }}
