#!/usr/bin/env bash
# Record what the wlz on PATH answers to the commands of the engine contract,
# as fixtures for the unit tests of the contract adapter.
#
# Each fixture is a directory with the arguments after the program name
# (one per line), stdout, stderr, and the exit status. The scenarios write
# change files with fixed names and date setup releases, so that the state
# tokens only change with the version of wlz.
set -euo pipefail

out="$(cd "$(dirname "$0")/.." && pwd)/internal/engine/contract/testdata/recorded"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Keep the git configuration of the host out of the scenarios.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=frz GIT_AUTHOR_EMAIL=frz@example.invalid
export GIT_COMMITTER_NAME=frz GIT_COMMITTER_EMAIL=frz@example.invalid

new_repo() {
	mkdir "$work/$1"
	cd "$work/$1"
	git init --quiet --initial-branch=main
}

commit() {
	git add --all
	git commit --quiet --message "$1"
}

add_change() {
	printf -- '---\nkind: %s\n---\n%s\n' "$2" "$3" >".changes/unreleased/$1"
}

state() {
	wlz next --json | sed -n 's/.*"state":"\([^"]*\)".*/\1/p'
}

record() {
	local dir="$out/$1"
	shift
	mkdir -p "$dir"
	printf '%s\n' "$@" >"$dir/args"
	local status=0
	wlz "$@" >"$dir/stdout" 2>"$dir/stderr" || status=$?
	echo "$status" >"$dir/exit"
}

rm -rf "$out"
mkdir -p "$out"
wlz --version >"$out/VERSION"

# A project without wandelzeug.
new_repo bare
record next-no-config next --json

# A first release, from an empty changelog to 0.1.0.
new_repo first
wlz init >/dev/null 2>&1
commit init
record latest-empty latest --json
record next-empty next --json
record notes-missing notes 1.0.0 --format tag
add_change 001-aaaaa-added-the-thing.md Added "Added the thing."
commit "add a change"
record next-minor next --json
record next-override-major next major --json
record next-below-floor next patch --json
first_state="$(state)"
record batch-state-mismatch batch --expect-state wlz1:stale --expect-version 0.1.0 --json
record batch-version-mismatch batch --expect-state "$first_state" --expect-version 9.9.9 --json
record batch-below-floor batch patch --expect-state "$first_state" --expect-version 0.1.0 --json
record batch-written batch --expect-state "$first_state" --expect-version 0.1.0 --json
record latest-first latest --json
record notes-markdown notes 0.1.0 --format markdown
record notes-tag notes 0.1.0 --format tag
commit "release 0.1.0"
record check-release-diff check --since HEAD~1
record check-missing-change check --since HEAD

# A second release, which follows a dated first one.
new_repo second
wlz init >/dev/null 2>&1
add_change 001-aaaaa-added-the-thing.md Added "Added the thing."
wlz batch --date 2026-01-02 >/dev/null
commit "release 0.1.0"
record next-nothing next --json
record batch-nothing batch --expect-state "$(state)" --expect-version 0.1.1 --json
add_change 001-bbbbb-fixed-a-bug.md Fixed "Fixed a bug."
commit "add a change"
record next-patch next --json
wlz batch --date 2026-01-03 >/dev/null
commit "release 0.1.1"
record latest-second latest --json

# A changelog from before wandelzeug, with 1.0.0 as its baseline.
new_repo baseline
printf '# Changelog\n\n## [1.0.0] - 2025-01-02\n\n### Added\n\n- The first thing.\n' >CHANGELOG.md
wlz init --baseline 1.0.0 >/dev/null 2>&1
commit init
record latest-baseline latest --json
record notes-baseline notes 1.0.0 --format tag

echo "recorded the fixtures of $(cat "$out/VERSION") in $out"
