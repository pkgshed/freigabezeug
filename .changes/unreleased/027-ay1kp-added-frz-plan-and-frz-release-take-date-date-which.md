---
kind: Added
---
* `frz plan` and `frz release` take `--date DATE`, which dates a release another day than today, such as for a backfill, and `--force`, which applies a bump below the one that the unreleased changes need. Both are inputs of the engine contract: an engine says which inputs it takes, and an input that it doesn't take stops the command with exit status 12 before anything runs. For `engine.operations`, the `inputs` key declares them.
