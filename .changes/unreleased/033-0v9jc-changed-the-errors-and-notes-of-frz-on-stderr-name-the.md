---
kind: Changed
---
* The errors and notes of frz on stderr name the part of frz that reports them after their label, as in `frz: error: prepare: the working tree has changes` or `frz: note: plan: nothing to release after 1.4.2`. That part is the command that runs, or `engine` for an error of the engine, as in `frz: error: engine: notes: no notes for version 9.9.9`. The further lines of a message are indented below it.
