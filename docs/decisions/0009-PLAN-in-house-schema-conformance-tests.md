---
status: "accepted"
date: 2026-12-29
associated-madr: "0009-MADR-in-house-schema-conformance-tests.md"
---
# Implement the in-house schema conformance corpus alongside P4

Associated MADR: [0009-MADR-in-house-schema-conformance-tests.md](0009-MADR-in-house-schema-conformance-tests.md)

~~This PLAN is proposed. It approves no implementation until it is approved and the owner says `proceed`,
`execute the plan` or `do phase CNn`.~~ *(Approved 2026-12-29, owner: "Approve, start with P4 (Recommended)". Approved and waiting: its phases start with 0001 P4, which is approved and runs after 0005 and 0003's FM4. Not started.)* The MADR was accepted on 2026-12-29 with no open row. Phase names are `CN0` to
`CN5` (conformance), chosen to collide with neither the 0001 PLAN's `P0` to `P7`, the 0003 PLAN's `FM0` to `FM4`, nor
the 0005 PLAN's `EH0` to `EH6`; `testdata/plants.json` uses them as the `phase` field. It replaces the withdrawn first
draft's PLAN (phases `TS0` to `TS3`), which was never approved or committed.

## Goal

A test-only package, `internal/conformance`, holds hand-written cases traced to the 0001 keyword table and the decided
rows of the 0001 and 0005 records. A light test, `TestConformanceCoverage`, fails on any in-scope row or keyword with no
case. A heavy test, `TestConformance`, generates each case through the plug-in-free engine, compiles it, runs its
instances, and compares every outcome with the case's expectation and `testdata/xfail.txt`. A planted engine bug fails a
case. P4 starts from a measured baseline and moves it.

## Scope

In scope: the `internal/conformance` package (the case type and shape check, the Go case tables, row-source reader,
coverage check, generation, the run, verdicts, the expected-failure compare); its `testdata/` (`xfail.txt`,
`outside.txt`, `pending.txt` while building, the row-source fixtures); `testdata/plants.json` entries for phases `CN1`
to `CN4`; the records pointers; the docs rows.

Out of scope: any engine change (P4's, or a later record's); any third-party test data, download or dependency (row
CT1); the existing engine cases and unit tests (CT26); cross-file `$ref` and the caps (CT15); a `v0.1.0` gate beyond
what row CT23 decides.

## Grounding Reference

- The MADR above, accepted 2026-12-29: 28 rows, CT1 to CT28, none open; CT1, CT3, CT14, CT20, CT23 and CT24 decided
  by the owner's words of that day.
- [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md): the keyword table
  ("Keyword policy") and the state table, S1 to S55.
- [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md): the gate table
  ("Gates"), the keyword-policy rows KP01 to KP38, phase P4 with its note pointing here, and P7's `v0.1.0` contents.
- [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md):
  the state table (F, C, B, X rows) and the refusal format in "More Information", "Issue #1" (line 251).
- Code read at drafting (2026-12-29, with 0005 EH3's work uncommitted in the tree): `load/limits.go` `ParseSchema`
  (line 247); `engine_test.go` `TestEngineHasNoProtocol` (line 112); `load/load.go` `Schema` (lines 20 to 22) and `Definition` (lines 31 to 101); `model/schema.go`
  `RefPrefix` (line 14); `model/model.go` `Build` (line 353); `emit/file.go` `Render` (line 256); `emit/types.go`
  `TypesFile` (line 58); `emit/runtime.go` `RuntimeFileBuild` (line 32); `enginetest/api.go` `API` (line 125); `internal/parity/cmd/paritygen/behaviour_test.go`
  `TestEngineBehaviour` (lines 26 to 97); `internal/parity/cmd/paritygen/engine_test.go` (`want.err` lines 89 to 93);
  `Makefile` (`test`, line 36; `ci-local`, line 94); `.gitattributes` (line 12).

## Prerequisites

- The MADR is `accepted` (met, 2026-12-29).
- This PLAN is approved, and the owner has said `proceed` or `do phase CNn`.
- 0005 EH3 is committed, so `load` and `model` are not being edited by another stream while CN2 records a baseline.
  CN0 checks `git status --porcelain` for `load/`, `model/`, `emit/` and `output/`.
- For CN5: 0001 P4 is approved and running.
- Hosts: heavy runs through `run-on-host` (pick-host chooses the idlest host; never WSL: `--no-wsl`), one heavy run per
  host at a time. The pre-push run covers this Mac, the Linux machine and the Windows laptop, once, before a push.
  Records name host classes, never host names.

## Gates

Each phase runs the gates its section names. Names from the 0001 PLAN's gate table keep their meaning there.

| Gate | Command | Checks |
| :--- | :--- | :--- |
| G-records | `make check-records`, `make markdownlint` | exit 0 |
| G-pre-add | `make pre-add-check` | exit 0 over the changed packages |
| G-mod | `python3 scripts/check_module.py` | exit 0, unchanged: no `require`, `NOTICE` gains no entry (CT1) |
| G-unit | `go test -short -count=1 ./internal/conformance` (light: the case shapes, the row sources, the coverage check, the verdict tests; one package, may stay on this Mac) | exit 0 |
| G-conformance | `run-on-host --need any --no-wsl -- go test -run '^TestConformance$' -count=1 ./internal/conformance` (row CT20: the same test also runs in every `go test ./...` without `-short`) | exit 0: every outcome matches its case or its `xfail.txt` entry; the log names the host class and the wall time |
| G-plants | `python3 scripts/plants.py --phase CNn`; for a phase with engine plants, `run-on-host --need any --no-wsl -- python3 scripts/plants.py --phase CNn` | every plant of the phase caught in a scratch clone; an uncaught or stale plant is a FAIL line |
| G-ident | `python3 ~/.claude/skills/workspace-scaffolding/scripts/scan_identifiers.py .` | clean |

G-conformance is heavy (row CT19). It never shares a host with another heavy run, and no wall time decides its result.

## Phase CN0: re-ground (read-only)

1. Re-read every line the MADR and this PLAN cite (Grounding Reference) at `HEAD`; record each moved line in the
   execution record. A cited behaviour that no longer holds is a deviation: stop.
2. Confirm the MADR is `accepted` with rows CT3, CT14, CT20 and CT23 as ruled, and the 0001 `$ref` pointer present.
3. Re-derive, from `load.Definition` at `HEAD`, the keywords of the 0001 table the loader does not read (the MADR's
   list has fifteen), and the rows of the three row sources (S1 to S55, KP01 to KP38, the 0005 F, C, B and X rows).
   Record both lists; a difference from the MADR is recorded, and a row added since drafting is classed in the
   execution record before CN1.

**Exit:** the lists are recorded; no blocker. No commit unless the records changed (then a records-only commit).

## Phase CN1: the case format and the coverage check, first

**Files:** `internal/conformance/doc.go`, `case.go`, `rows.go`, `coverage.go`, their `_test.go` files;
`cases_structure_test.go` (one seed case); `internal/conformance/testdata/outside.txt`, `pending.txt`, `rowsources/`;
`testdata/plants.json`.

**Rows:** CT1, CT2, CT4, CT5, CT6 (the kind checks), CT9 (the keyword-in-text rule), CT12 (the tag checks), CT21,
CT22, CT27, CT28.

Every test below is written first and seen failing before the code that makes it pass.

1. Records first: the 0001 keyword table's `$ref` pointer (CT14) was added with the MADR's acceptance on
   2026-12-29; confirm it is there.
2. `TestCaseShape` (CT2, CT3): the case and instance struct types (identifier, rows, keywords, interaction tags, root,
   `spec`, schema bytes, valid and invalid instances with name, bytes, boundary kind, stage and expected re-encoding,
   expected error, expected API, the not-JSON mark); every malformed shape of CT2 fails naming the case and the fault,
   the "schema parses as JSON" pre-check included. Then the types and the check. One aggregate holds every group's
   cases, read by the coverage check and the run alike.
3. `TestCaseIDs` (CT21, CT22) and `TestListsSorted` (CT22): the aggregate's identifiers, run in sorted order; a
   `\`-separated identifier, a name outside `^[a-z0-9]+(-[a-z0-9]+)*$`, a case-folded collision and a generated
   directory collision each refused; the `testdata/` lists sorted.
4. `TestRowSources` (CT5, CT28): over fixture copies of the three tables in `testdata/rowsources/` (copies of the
   records' table lines, written by the test's own fixture builder, so the test does not depend on the live records'
   wording), the reader returns each row's ID and ruling; an `out of scope` ruling is recognised.
5. `TestConformanceCoverage` (CT4, CT5, CT6, CT9, CT12, CT27) over the live records, the case aggregate and `testdata/`: unknown,
   undecided and out-of-scope citations; uncovered rows; rows both cited and outside; classes outside the closed list;
   stale `pending.txt` entries; required kinds per keyword class; interaction tags; the keyword in a refusal's text; the
   `spec` field. Seen failing first with an empty `pending.txt` (every in-scope row named), then `pending.txt` is
   filled with every in-scope row, `outside.txt` with the MADR's classes, and one seed case (`structure/type-string`,
   row KP21) is written; the check passes.
6. `TestNoExternalInputs` (CT1): the package's files import no `net` package, and every path the harness opens is
   under `testdata/` through `os.DirFS` or is one of CT5's record files.
7. Plants, phase `CN1`, each run by G-plants in a scratch clone: CN1-01 remove the seed case (KP21 uncovered and not
   pending: the check fails naming KP21); CN1-02 cite `S99`; CN1-03 cite `F10`; CN1-04 list KP21 in `outside.txt` as
   well; CN1-05 leave KP21 in `pending.txt` (stale); CN1-06 an unsorted `outside.txt`; CN1-07 a `\`-separated ID in the
   seed case; CN1-08 a `net/http` import in `case.go`; CN1-09 the seed case's schema loses its closing brace.

**Gates:** G-pre-add, G-unit, G-mod, G-plants (`CN1`), G-records, G-ident.
**Exit:** no blocker; CN1's rows tested; CN1-01 to CN1-09 caught; commit.

## Phase CN2: the harness, the baseline, and the structure group

**Files:** `internal/conformance/generate.go`, `run.go`, `verdict.go`, `xfail.go`, their tests,
`conformance_test.go` (`TestConformance`); `testdata/xfail.txt`; `cases_structure_test.go`;
`pending.txt`; `testdata/plants.json`.

**Rows:** CT7, CT8, CT9, CT10, CT16, CT18, CT19; cases for KP03, KP04 (`#/$defs/<name>`), KP13, KP15, KP21, KP22, S5,
S46, S51, F1, F7, and the CT12 interactions of `type`, `enum`, `const`, `required` and `items`.

1. Verdicts over hand-made outcomes, before any generation: `TestVerdictValid` (CT7), `TestVerdictInvalid` (CT8, the
   named stage and a panic), `TestRefusalCases` (CT9, exact text), `TestExpectedFailures` (CT10: unlisted, stale,
   undecided row, phase missing), `TestOutcomeOfBuildFailure` (CT18) over a recorded `go test -json` stream.
2. Generation: for each case, `load.ParseSchema` with no extensions beyond the engine's, `model.Build` with a nil
   plug-in, `emit.Render` with `emit.TypesFile` and `emit.RuntimeFileBuild`, into a package of one temporary module
   whose `go` line is the root `go.mod`'s; a generated `case_test.go` per package runs CT7 and CT8 for each instance file
   written beside it, byte for byte. Its template text keeps clear of the protocol terms (CT19).
3. `TestConformance` (CT19): generation in parallel subtests, one `go test -json -count=1 ./...` with `GOWORK=off`,
   `GOFLAGS=-mod=mod`, `GOTOOLCHAIN=local`, `GOPROXY=off`; results mapped to case and instance identifiers; each
   difference reported as one error naming the identifier, the expected and the observed outcome; a failed module kept
   in the artifact directory. Skipped under `-short` (CT20).
4. The structure group: cases written from the 0001 table, the cited rows and the draft 2020-12 text, expectations
   first (CT11, CT27). Remove each covered row from `pending.txt`.
5. Baseline: run G-conformance. Each difference is investigated under CT11: a wrong case is fixed with its reason in the
   execution record; an engine defect stops the phase (deviation). A difference backed by a decided row whose phase is
   not built becomes an `xfail.txt` line naming the row and phase. Re-run: exit 0. Record the wall time, the host class
   and the counts per outcome.
6. Harness plants, phase `CN2`: CN2-01 count a panic as a refusal (CT8); CN2-02 compare refusal text by substring
   (CT9); CN2-03 drop the second decode of CT7 (with engine plant CN2-07 then uncaught, the verdict test fails); CN2-04
   accept a stale `xfail.txt` entry (CT10); CN2-05 map a build failure to a pass (CT18); CN2-06 load a case with a
   non-nil plug-in stub (CT16; the refusal case for an unregistered `x-*` changes).
7. Engine plants, phase `CN2`, each failing G-conformance in a scratch clone: CN2-07 an encoder that drops one
   declared member (a CT7 round trip fails); CN2-08 enums generated open (S5: an invalid `enum` instance passes);
   CN2-09 the `required` presence check removed (an invalid `required` instance passes). A plant no case catches is a
   deviation.
8. No `Makefile` target, build tag or CI job is added (CT20).

**Gates:** G-pre-add, G-unit, G-conformance (one host), G-plants (`CN2`), G-records, G-ident.
**Exit:** no blocker; CN2's rows tested; CN2-01 to CN2-09 caught; baseline recorded; commit.

## Phase CN3: assertion, annotation and refused keyword groups

**Files:** `cases_<group>_test.go` for the groups below; `xfail.txt`; `pending.txt`; `testdata/plants.json`.

**Rows:** KP01, KP02, KP05 to KP07, KP12, KP14, KP16 to KP18, KP20, KP23 to KP36, KP38; S1, S6, S12, S13, S39, S50,
S53; F6; CT13; CT14; and each group's CT12 interactions.

Each group is its own commit, in this order, with its cases written expectations first (boundary and interaction families from
helpers, CT3) and its covered rows removed from `pending.txt`:

1. Numeric bounds (KP23, S50, S53, F6): at the bound and one past, fractional and exact-token bounds, integer defaults
   kept to the digit.
2. String bounds and pattern (KP25, KP26, S12, S13, S39): multi-byte strings at each length bound; an accepted
   allow-listed pattern with matching and non-matching instances; one refusal per refused construct family.
3. Array and object bounds (KP27, KP28): any bound, expected failures backed by KP27 and KP28 until P4.
4. Annotations and `format` (KP02, KP06, KP29 to KP35, CT13): an instance a checking reading would refuse is accepted;
   `want.api` where the table decides generated text.
5. `$ref` forms (KP04, CT14): `#/$defs/<name>` accepted; `#`, `#/$defs/A/properties/b` and `#/properties/x` refused
   with exact texts, citing KP04; meta keywords (KP01, KP05).
6. Refused keywords (KP07, KP12, KP16, KP18, KP20, KP24, KP36, KP38, S1, S6): one refusal case per keyword, its text
   naming it.
7. Engine plants, phase `CN3`, each failing G-conformance in a scratch clone: CN3-01 code points counted with `len`
   (S13: a multi-byte case at the bound fails); CN3-02 a bound compared with `<` for `<=` (a case at the bound fails);
   CN3-03 S1's unknown-keyword refusal skipped (the refused cases generate).

**Gates:** per group commit: G-pre-add, G-unit, G-conformance (one host), G-records; at the phase's end, G-plants
(`CN3`) and G-ident.
**Exit:** no blocker; every CN3 row covered or an expected failure with its row; CN3-01 to CN3-03 caught.

## Phase CN4: combinators, nullability, closed objects and the remaining rows

**Files:** `cases_<group>_test.go`; `xfail.txt`; `pending.txt` (deleted at the end); `testdata/plants.json`.

**Rows:** KP08 to KP11, KP19, KP37; S2 to S4, S14, S21, S32, S43, S45, S49, S54, S55; F2 to F5, F11 to F14; B13;
the remaining CT12 interactions; CT5's final form.

1. `allOf` and cycles (KP08, S2, S45, B13).
2. Unions (KP09, KP37, S3, S49): signatures, discriminators, refused indistinguishable variants, union cycles.
3. Nullability and booleans (S4, S21, F1 to F7, F12, F13): null members, null defaults, `false` refused at each
   position.
4. Restricted forms (KP10, KP11, KP17, KP19, S14, S32, F4, F11): allowed forms with instances; one refusal per other
   shape.
5. Closed objects, repeated names and case (S54, S55, F3, CT12): every placement the rows name; open-object contrasts.
6. The recursion cap (S43: a value nested 65 deep) and several refusals at once (F14).
7. Remove the last entries from `pending.txt` and delete the file; in the same commit the coverage check takes its
   final form (CT5): it fails when `pending.txt` exists at all.
8. Plant, phase `CN4`: CN4-01 restore a `pending.txt` holding one uncovered row; the check fails naming the file.

**Gates:** per group commit: G-pre-add, G-unit, G-conformance (one host), G-records; at the phase's end, G-plants
(`CN4`) and G-ident.
**Exit:** no blocker; every in-scope row and keyword covered with the required kinds; `pending.txt` gone; CN4-01
caught; every engine plant of CN2 and CN3 still caught on the full corpus.

## Phase CN5: alongside P4

This phase has no code of its own. It runs while 0001 P4 runs, and closes with P4.

1. Each P4 commit that touches `load`, `model` or `emit` runs G-conformance before it is committed, and carries the
   `xfail.txt` diff (CT24). An entry P4 clears is removed in that commit. S1's error-format migration updates the
   refusal texts in the same commit (CT9).
2. A new FAIL that P4 introduces is a P4 deviation (stop and prompt under P4's rules), never a new `xfail.txt` entry.
3. At P4's exit, record the counts per outcome and the remaining `xfail.txt` entries, each with its row and phase.

**Gates:** G-conformance on each such P4 commit; G-records.
**Exit:** P4's exit; the counts recorded; every remaining entry names the record and phase that will clear it.

## Docs

In CN2's commit: `docs/architecture.md` (Gates: the coverage check and G-conformance, inside `go test ./...`; the package
table: `internal/conformance`, test-only); `docs/README.md` "I want to…" row (run the conformance corpus);
`CHANGELOG.md` (Unreleased: the corpus, test-only). In CN1's commit: the 0001 PLAN's P7 gets a dated pointer
stating CT23's ruling (a corpus regression or stale expected failure blocks the tag; an incomplete corpus does not).
Nothing in the public API changes.

## Rollout

Test-only. Nothing reaches an adopter: no exported API, no generated byte, no `NOTICE` entry, and the module zip gains
only this repository's own test data. Each phase commits on one host's gates; the pre-push host run adds
G-conformance on the Linux machine and the Windows laptop once, before the push. Pushes and tags need the owner's word
in that turn.

## Rollback

Revert the CN commits in reverse order. No exported API, generated byte or adopter depends on `internal/conformance`.
The 0001 pointers stay as history, struck through with the date of the revert.

## Completion Criteria

- The MADR is accepted with no open row, and every decided row has its test.
- CN1 to CN4 committed with every plant caught (CN1-01 to CN1-09, CN2-01 to CN2-09, CN3-01 to CN3-03, CN4-01).
- `TestConformanceCoverage` passes with no `pending.txt`; G-conformance passes on one host at CN4's exit and on the
  three OS hosts in the next pre-push run.
- CN5 closed at P4's exit with the counts recorded.
- `docs/README.md` row and `docs/architecture.md` updated; this PLAN's status moves to `complete`.

## Execution Record

Not started. Drafted 2026-12-29 on the owner's rulings of that day: "New record, built alongside P4 (Recommended)"
(C-1), then "We need to write our own tests. I do not want this additional dependency. It creates a 3rd party
dependency a gate will depend on." and "I do not want to use this suite", which replaced the first draft.

2026-12-29, records only: the owner ruled the MADR's four open rows ("Go table tests (Recommended)", "Inside go test
./... (Recommended)", "Pin today's refusal (Recommended)", "Regressions block, gaps don't (Recommended)"); the MADR
was accepted, the CN phases rewritten for Go tables, and the 0001 `$ref` pointer added. This PLAN stays `proposed`.

2026-12-29, later: the owner approved this PLAN, quoted: "Approve, start with P4 (Recommended)". Status `accepted`: approved, waiting for 0001 P4 to start. The prerequisite that 0005 EH3 be committed is met (`68aea49`).

### Deviations

None.
