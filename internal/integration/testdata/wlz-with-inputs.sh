#!/bin/sh
# Stands in for a wlz that takes the inputs of the engine contract, until
# wlz takes them itself. The first argument lists the inputs that it
# advertises, such as "date,force", or "none". The rest is the command
# line of the contract:
#
# - "capabilities --json" prints the advertised inputs.
# - "next" takes "--date DATE", which wlz lacks, and dates the release so.
# - Everything else goes to wlz as it is, such as "batch --date DATE".
#
# The exit status of wlz stays.
advertised=$1
shift

if [ "$1" = capabilities ]; then
    if [ "$advertised" = none ]; then
        printf '{"inputs":[]}\n'
    else
        printf '{"inputs":["%s"]}\n' "$(printf '%s' "$advertised" | sed 's/,/","/g')"
    fi
    exit 0
fi

if [ "$1" != next ]; then
    exec wlz "$@"
fi

# Take "--date DATE" out of the arguments of next, and keep the rest.
date=
count=$#
while [ "$count" -gt 0 ]; do
    argument=$1
    shift
    count=$((count - 1))
    if [ "$argument" = --date ]; then
        date=$1
        shift
        count=$((count - 1))
    else
        set -- "$@" "$argument"
    fi
done

out=$(wlz "$@")
status=$?
if [ -n "$out" ] && [ -n "$date" ]; then
    out=$(printf '%s\n' "$out" | sed "s/\"date\":\"[^\"]*\"/\"date\":\"$date\"/")
fi
if [ -n "$out" ]; then
    printf '%s\n' "$out"
fi
exit "$status"
