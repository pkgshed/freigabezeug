#!/bin/sh
# Runs wlz with the arguments after the first, and gives each JSON object
# with a release the date that the first argument names, such as
# 2030-01-02, whether wlz reports a date or not. With "none", the objects
# lose their date, as from an engine that reports no dates. The exit status
# of wlz stays.
date=$1
shift
out=$(wlz "$@")
status=$?
if [ -n "$out" ]; then
    out=$(printf '%s\n' "$out" | sed 's/"date":"[^"]*",//; s/"date":null,//')
    if [ "$date" != none ]; then
        out=$(printf '%s\n' "$out" | sed "s/\"tag\":\"\([^\"]*\)\",/\"tag\":\"\1\",\"date\":\"$date\",/")
    fi
    printf '%s\n' "$out"
fi
exit "$status"
