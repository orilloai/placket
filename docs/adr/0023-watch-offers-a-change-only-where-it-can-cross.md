# 0023. Watch offers a change only where it can cross

Status: accepted. Date: 2026-12-18. Changes record 0012.

## Context

Record 0012 has `placket watch` print each question with the `placket answer`, `change` and `decline` lines that answer it. On some Accords a changed version cannot cross to the asker. In the `merge` example the person gives the agent only `answer` and `comment`, so a change is blocked by the terms, `no-match`, and the question closes as a decline would. A person who runs the printed `change` line there gets a result the line did not suggest.

Each party keeps its own view of the Accord in its state directory (setup-contract-14), and the view says what will cross for it: for each kind its own terms select and each counterpart, whether the crossing `crosses`, is `asked` or is `blocked`. A part formed on an `asked` row is blocked with reason `maybe` (composition-5), so of the three only `crosses` lets a changed version through.

Section 11's `watch` row names all three lines in each question's `commands`, and changing that row is a change to the requirement text.

## Decision

- **The printed block.** `watch` prints the `change` line only where the watched key's kept view has a crossing row whose `counterpart` is the question's asker, with `dir` `give`, `kind` `changed-version` and `outcome` `crosses`. An `asked` or `blocked` row, or no row, leaves the line out; the `answer` and `decline` lines are printed as before.
- **No usable view.** Where no view is kept, or the kept view cannot be read, or is not this key's view of this Accord, `watch` prints the `change` line, as before: no view says the change cannot cross.
- **`--json`.** Each question's `commands` keeps all three lines, as section 11 requires. Leaving `change` out there is left for a later protocol version.
- **How it reads the view.** Once per label, when that label's loop starts, through the state directory's reader, which takes no lock and writes nothing (`state-lock`). A founded Accord's view does not change.
- **Only the asker.** `watch` reads only the row toward the asker. Whether a changed version would also reach another receiver is not read.

## Consequences

- A person on the `merge` example is no longer offered a command whose only outcome is a block.
- A script that reads the printed block and expects three command lines after `deadline` reads two on such an Accord; one that reads `watch --json` sees no change.
- `watch` still writes nothing and holds no lock, so it runs beside the key's other commands as before.
