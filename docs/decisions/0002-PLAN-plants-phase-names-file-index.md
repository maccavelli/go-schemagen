---
status: "implemented"
date: 2026-12-24
associated-madr: "0002-MADR-plants-phase-names-file-index.md"
---
# Implement: Make plants.py report a plant's position in the file, not in the filtered list

Associated MADR: [0002-MADR-plants-phase-names-file-index.md](0002-MADR-plants-phase-names-file-index.md)

## Grounding Reference

The MADR above. Its cited lines are re-read at HEAD as step 1 before anything is built.

## Prerequisites

* The owner accepts the MADR, rules its open rows, and approves this plan.
* The owner says `proceed` or `do phase 1`.

## Goal

Land the decided rows of the MADR's state table, each with a test seen failing first. Open rows wait for the owner's ruling.

## Scope

Only the tool and its tests named in the MADR, and this repository's records index. Nothing else changes.

## Implementation Steps

1. Re-ground `select` and the loop at HEAD.
2. Test first, red.
3. Fix.
4. Plant: restore the filtered enumerate in a scratch copy.

Exit criterion: no blocker, every decided row tested, plants caught.

## Verification

* The script's tests exit 0.
* `python3 scripts/check_records.py --check-all` exits 0.

## Rollback

One commit per phase after the pre-add checks; revert the commit to roll back. No release or tag is involved.

## Completion Criteria

No blocker, every decided row tested, every plant caught, the repository's own gates exit 0, and each open row ruled and built or struck.

## Execution record

### Phase 1, pass 1 (2026-12-24)

* Step 1, re-ground: `select` returned the filtered list and `main` ran `enumerate(chosen)`. Amendment recorded in the MADR: a malformed object entry named no position, so I1 adds `malformed (entry N)`.
* Step 2, red: `test_phase_mode_names_file_position_of_malformed_entry`, `test_phase_mode_names_file_position_of_non_object_entry` and `test_all_mode_names_file_position` failed on the unfixed tool (3 failures; the FAIL lines said `plant entry 2` for file position 5, and no position for the malformed object).
* Step 3, fix: `select` returns `(file position, entry)` pairs; `main` iterates them; the malformed line carries the position.
* Step 4, plants, each on a scratch copy of `scripts/`, each caught: the HEAD `plants.py` restored (3 tests fail), the `(entry N)` text dropped (I1 and I2 fail), the filtered enumerate restored (I1 and I3 fail).
* Verification: `python3 -m unittest test_plants` in `scripts/`: 25 tests OK. Repository gate results are in the handoff.
