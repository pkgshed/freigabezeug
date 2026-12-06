---
kind: Added
---
* `frz release --dry-run` runs the checks of a release, including the `check` command of the tag helper, and prints what the release would do, without changing anything. It runs no hook, and with `--json` it prints the plan document, as `frz plan --json` does.
