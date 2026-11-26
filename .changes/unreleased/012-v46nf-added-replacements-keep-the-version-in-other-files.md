---
kind: Added
---
* Replacements keep the version in other files, such as `package.json`, in step with each release. `frz prepare` updates them after the engine wrote the release, and `frz plan` and `frz check` report a pattern that finds nothing. They take the settings of the replacements of wandelzeug, except the release date.
