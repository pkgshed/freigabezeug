#!/bin/sh
# Runs wlz with the given arguments and adds the release date 2030-01-02
# after the tag of each JSON object with a release, as an engine that
# reports release dates prints them. The exit status of wlz stays.
out=$(wlz "$@")
status=$?
if [ -n "$out" ]; then
    printf '%s\n' "$out" | sed 's/"tag":"\([^"]*\)",/"tag":"\1","date":"2030-01-02",/'
fi
exit "$status"
