#!/usr/bin/env bash
# Rehearses a release of freigabezeug from the current commit in a clone of
# the checkout, so neither the release commit nor the tag reaches the
# repository. It records a change when nothing is pending, releases it with
# the frz of the commit, builds the release with goreleaser without
# publishing it, and shows what the release workflow would publish. It
# needs wlz, goreleaser, and syft on PATH, see
# scripts/install-release-tools.sh.
set -euo pipefail

# json FIELD... prints a field of the JSON object on stdin, such as
# "plan version", or nothing for null.
json() {
  python3 -c 'import json, sys
value = json.load(sys.stdin)
for key in sys.argv[1:]:
    value = value[key]
print(value or "")' "$@"
}

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

# A clone holds exactly the current commit, without the changes of the
# working tree, which would stop frz.
git clone --quiet --no-checkout . "${work}"
git -C "${work}" checkout --quiet --detach "$(git rev-parse HEAD)"
cd "${work}"

# The commit and the tag of a rehearsal need an identity, but no signature.
export GIT_AUTHOR_NAME="freigabezeug rehearsal"
export GIT_AUTHOR_EMAIL="rehearsal@freigabezeug.invalid"
export GIT_COMMITTER_NAME="${GIT_AUTHOR_NAME}"
export GIT_COMMITTER_EMAIL="${GIT_AUTHOR_EMAIL}"
git config commit.gpgSign false
git config tag.gpgSign false

mkdir -p dist
scripts/build.sh dist/frz
if [ -z "$(dist/frz --json plan | json plan version)" ]; then
  wlz new --kind Fixed --no-breaking --body "* Rehearse the release."
  git add .changes
  git commit --quiet --message "record a change for the rehearsal"
fi

released="$(dist/frz --json release)"
tag="$(printf '%s' "${released}" | json tag)"
version="$(printf '%s' "${released}" | json version)"

scripts/release.sh "${tag}" --skip=publish

built="$(dist/release/frz_linux_amd64_v1/frz --version)"
if [ "${built}" != "${version}" ]; then
  echo "rehearse-release: the build reports version ${built}, but the release is ${version}" >&2
  exit 1
fi

echo "--- release commit"
git show --stat --format="%h %s" HEAD
echo "--- tag message"
git for-each-ref --format="%(contents)" "refs/tags/${tag}"
echo "--- release notes"
cat dist/release-notes.md
echo "--- assets"
(cd dist/release && ls -1 ./*.tar.gz ./*.sbom.json SHA256SUMS)
echo "--- checksums"
cat dist/release/SHA256SUMS

if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  {
    echo "## Release rehearsal of ${tag}"
    echo
    cat dist/release-notes.md
    echo
    echo '```'
    cat dist/release/SHA256SUMS
    echo '```'
  } >>"${GITHUB_STEP_SUMMARY}"
fi
