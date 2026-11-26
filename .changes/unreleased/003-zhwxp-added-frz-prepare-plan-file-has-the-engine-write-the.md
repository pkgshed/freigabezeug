---
kind: Added
---
* `frz prepare --plan FILE` has the engine write the release of a plan, only when nothing changed since the plan, and leaves the commit to you. It refuses a working tree with changes or untracked files, and a tag that exists already.
