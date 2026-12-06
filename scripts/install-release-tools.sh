#!/usr/bin/env bash
# Installs the tools that build a release into the given directory:
# goreleaser, which builds and publishes the release, and syft, which
# writes its SBOMs. Only CI runs them, so they are pinned release binaries
# for Linux on x86-64, each checked against the SHA-256 of its official
# release, rather than Go tools under tools/, whose sources would fill
# every developer cache. Put the directory on PATH afterwards.
set -euo pipefail

dir="${1:?usage: install-release-tools.sh DIR}"

goreleaser_version=2.20.5
goreleaser_sha256=ec0820f23721d75a7ab89286ef21d5bcc4693c499c8a4e2872de34bc7289fa7f
syft_version=1.57.2
syft_sha256=ad92bd3ec1b94a3df01d4d0aec199afa9c42b72e86da436ff5f837914d32706b

if [ "$(uname -s)-$(uname -m)" != "Linux-x86_64" ]; then
  echo "install-release-tools: the pinned binaries are for Linux on x86-64, not $(uname -s) on $(uname -m)" >&2
  exit 1
fi

download="$(mktemp -d)"
trap 'rm -rf "${download}"' EXIT

# install URL SHA256 BINARY downloads the archive at URL, checks it, and
# extracts BINARY into the directory.
install() {
  local url="$1" sha256="$2" binary="$3"
  local archive="${download}/${url##*/}"

  curl --fail --silent --show-error --location --output "${archive}" "${url}"
  echo "${sha256}  ${archive}" | sha256sum --check --strict --quiet
  tar --extract --gzip --file "${archive}" --directory "${dir}" "${binary}"
}

mkdir -p "${dir}"
install "https://github.com/goreleaser/goreleaser/releases/download/v${goreleaser_version}/goreleaser_Linux_x86_64.tar.gz" \
  "${goreleaser_sha256}" goreleaser
install "https://github.com/anchore/syft/releases/download/v${syft_version}/syft_${syft_version}_linux_amd64.tar.gz" \
  "${syft_sha256}" syft

echo "installed goreleaser ${goreleaser_version} and syft ${syft_version} into ${dir}"
