# Engine fixtures

The unit tests of the contract adapter replay these fixtures instead of running an engine. Each directory holds the arguments after the program name, one per line, and the `stdout`, `stderr`, and `exit` status of the command.

- `recorded/` holds what a real `wlz` answered. `scripts/record-engine-fixtures.sh` writes it from the `wlz` on `PATH`, whose version `recorded/VERSION` names. Don't edit these fixtures by hand: run `just record-fixtures` again instead. The state tokens change with the version of `wlz`, and `wlz` dates the releases that it plans or writes on the day of the recording, so a new recording can need new state constants and a new `recordedOn` in the tests.
- `synthetic/` holds output written by hand that a correct engine never prints, such as broken JSON, so that the tests show how the adapter rejects it. `next-old-engine` repeats what a `wlz` from before the engine contract printed for `--json`.
