---
kind: Added
---
* Hooks run commands of your own around the release: `hooks.beforeWrite` right before the engine writes, such as your tests, and `hooks.afterWrite` after it wrote, such as an update of a lock file. What `afterWrite` changes goes into the release commit, and a failed hook command exits with status 11.
