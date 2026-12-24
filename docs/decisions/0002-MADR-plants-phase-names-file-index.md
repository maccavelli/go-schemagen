---
status: "accepted"
date: 2026-12-24
decision-makers: owner
---
# Make plants.py report a plant's position in the file, not in the filtered list

## Context and Problem Statement

With `--phase`, `plants.py` numbers plants by their index in the filtered list (`for index, plant in enumerate(chosen)`, line ~225), so a FAIL line for a malformed entry names a position that does not exist in the plants file. Carried since the 2026-12-23 pause point.

## Decision Drivers

* A silent wrong answer in a gate or tool is worse than a loud one.
* Each fix is small and needs a test seen failing first.
* Fleet records name no host, account or real path.

## Considered Options

* Enumerate the original list and filter inside the loop (recommended)
* Print the id only
* Leave as listed

## Decision Outcome

Chosen option: "Enumerate the original list and filter inside the loop", because keep the file index on every entry before filtering.

Status is `accepted` (2026-12-24): the owner ruled "Accept and build all 7 (Recommended)", whose option reads "Write the rulings, mark each MADR accepted, then build each pair with red-to-green tests and planted bugs". No row is open.

Facts at HEAD: `select` returns the filtered list and `main` numbers it with `enumerate(chosen)`, so only a non-object entry names an index, and it names the filtered one. A malformed object entry names no position at all (`FAIL <id> (<row>): malformed: ...`). Row I1 therefore adds the file position to the malformed-object line as well: `malformed (entry N): ...`.

### State table

| Row | Case | State | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| I1 | `--phase P2`, malformed object entry at file position 7 | decided | the FAIL line says `malformed (entry 7)` | `test_phase_mode_names_file_position_of_malformed_entry`: 8 entries, phases mixed |
| I2 | `--all` | decided | unchanged: file position equals the list position; the malformed line also says `(entry N)` | `test_all_mode_names_file_position`, plus the existing tests |
| I3 | non-object entry (kept to be reported) | decided | reported with its file position | `test_phase_mode_names_file_position_of_non_object_entry`: scalar at position 5, earlier entries of other phases |

## Consequences

* Good, because each decided row has one test that fails on the unfixed tool.
* Bad, because an open row waits for the owner and its fix is not built until then.
