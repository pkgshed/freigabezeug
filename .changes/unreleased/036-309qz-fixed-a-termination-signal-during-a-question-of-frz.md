---
kind: Fixed
---
* A termination signal during a question of `frz setup` cancels the question, and setup writes nothing. Before, the question ended with its preselected answer or with a timeout error, or it hung.
