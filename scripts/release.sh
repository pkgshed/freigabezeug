#!/usr/bin/env bash
# Builds the release of a tag with goreleaser and publishes it on GitHub,
# with the notes that frz renders from the changelog. The tag must be
# checked out. Arguments after the tag go to goreleaser, such as
# --skip=publish, which builds the release without publishing it.
# Publishing needs GITHUB_TOKEN. It needs the engine of the project, wlz,
# and goreleaser and syft on PATH, see scripts/install-release-tools.sh.
set -euo pipefail

tag="${1:?usage: release.sh TAG [GORELEASER_ARGS...]}"
shift

# The tags of freigabezeug are "v" and the version.
version="${tag#v}"

mkdir -p dist
scripts/build.sh dist/frz
dist/frz notes "${version}" >dist/release-notes.md

GORELEASER_CURRENT_TAG="${tag}" goreleaser release --clean --release-notes dist/release-notes.md "$@"
