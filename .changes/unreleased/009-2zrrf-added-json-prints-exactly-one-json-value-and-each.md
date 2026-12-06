---
kind: Added
---
* `--json` prints exactly one JSON value, and each failure that frz tells apart exits with a status of its own, as `docs/commands.md` lists. Messages on stderr start with `frz:`, then `error:` or `note:`, then the command that reports them, or `engine` for an error of the engine, as in `frz: error: prepare: the working tree has changes`. On a terminal, the output and the errors are in colour.
