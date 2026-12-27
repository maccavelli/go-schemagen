---
status: "proposed"
date: 2026-12-26
associated-madr: "0003-MADR-fast-mutation-runs.md"
---
# Implement fast G-mutate runs: staged closure selection, sharded runs, confirmed FAILs

Associated MADR: [0003-MADR-fast-mutation-runs.md](0003-MADR-fast-mutation-runs.md)

## Grounding Reference

* The MADR above: its decided design (items 1 to 7) and its state table, rows F01 to F41.
* Row S48 of [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md), and the
  G-mutate gate row and the "P2, review fix pass" G-mutate section of
  [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md).
* Code cited by the MADR, re-read at HEAD in FM0: `internal/mutate/exec.go` lines 51, 81 to 87 and 101 to 142;
  `internal/mutate/main.go` lines 67 and 73; `internal/mutate/sites.go` lines 26 to 34; `scripts/mutate_parity.py`
  lines 47 to 52.

## Prerequisites

* P2 of the 0001 PLAN is committed, so this work does not share a working tree with P2's uncommitted changes. FM1
  starts on its own branch from that commit.
* The owner has ruled the former open rows (F10, F12, F26, F30, F31, F32) on 2026-12-26. The MADR awaits the
  missing-case record review, then the owner's acceptance of it and approval of this PLAN; then `proceed` or
  `do phase FMn`.
* The P2 re-run's complete results for the review-fix tree (the 917 re-run sites, reference method) are collected:
  FM2's equivalence check reads them.

## Goal

Cut G-mutate from about 17.7 h a split run to about an hour, from P3 on, without weakening S48: build the decided
rows, each with a test seen failing first and its plant caught, and measure the result on the review-fix tree
against the P2 re-run's reference results.

## Scope

**Applies to:** every G-mutate run from P3 onward (row F36). Not the P2 relaunch: the owner ruled "Stop run, fix,
relaunch sharded" with today's runner and the session's collectors, and it starts before FM1 can land. FM1's
`mutate_merge.py` may collect it only if FM1 has landed first and the owner says so.

**In:** `internal/mutate` (`main.go`, `exec.go`, a new `closure.go`, `freespace_unix.go` and
`freespace_windows.go`, `mutate_test.go`, new fixtures under `internal/mutate/testdata/`); `scripts/mutate_shard.py`,
`scripts/mutate_merge.py`, `scripts/mutate_equiv.py` and their tests; `scripts/mutate_parity.py` and
`scripts/test_mutate_parity.py`; `testdata/plants.json` (phases FM1, FM2, FM3); in FM3 only as ruled,
`scripts/mutate_carry.py`, `scripts/mutate_cover.py` and their tests; in FM4, the 0001 records' S48 row and G-mutate
gate row, `docs/architecture.md` and `docs/README.md`.

**Out:** acp-go-sdk2 (row F35); ordering tests inside stage 3 (F38); host configuration (F39); any change to the
operators or to the P2 allow file.

## Row-to-test map

| Row | Phase | Test | Plant |
| :--- | :--- | :--- | :--- |
| F01 | FM2 | `TestClosure` | FM2-01 closure without `-test` |
| F02 | FM2 | `TestStagedRun` (stage 1 and stage 3 kills, marker files) | FM2-02 stop after stage 1 |
| F03 | FM2 | `TestStagedRun` (`-last ./a`, test-less `e`) | FM2-01, FM2-02 |
| F04 | FM2 | `TestStagedRun` (package `f`, no dependents' tests) | FM2-02 |
| F05 | FM2 | `TestClosure` (`-pkgs` subset) | FM2-01 |
| F06 | FM2 | `TestSites` (existing); `TestClosure` (one `go list` per run) | FM2-01 |
| F07 | FM2 | FM2's equivalence run (F21) | FM2-04 |
| F08 | FM2 | FM2's equivalence run and F22 triage | FM2-04 |
| F09 | FM2 | `TestStagedRun` (invalid and timeout in stage 1) | FM2-02 |
| F10 | FM2 | `TestStagedRun` (stage 1 kill, hanging `-last` test); `test_mutate_equiv.py` (the listed site) | FM2-06 remaining stages run after a kill |
| F11 | FM2 | `TestStagedRun` (deadline used up in stage 2) | FM2-05 per-stage deadline |
| F12 | FM2 | `TestScaledTimeout` (bound table on the `-timeout` flag; hanging fixture) | FM2-07 flat 20 minutes |
| F13 | FM1 | `TestPreflightRefusesFailingTree` | FM1-01 pre-flight skipped |
| F14 | FM2 | `TestRunAllInterrupted` (`-select=closure`) | FM2-03 stage loop ignores the context |
| F15 | FM2 | `TestSkip` (`-select=closure`) | FM2-02 |
| F16 | FM1 | `TestProgressLineFormat` | FM1-02 extra field on the progress line |
| F17 | FM1 | `TestTreeHash` | FM1-03 `.go` files only |
| F18 | FM1 | `TestListMatchesSites`, `TestOnlyFile` | FM1-04 last line dropped |
| F19 | FM1 | `TestRun`, `TestOnly` (existing, unchanged) | FM1-01 |
| F20 | FM1 | `test_mutate_parity.py` (lift log with `select=closure`) | FM1-05 check removed |
| F21 | FM2 | `test_mutate_equiv.py`; FM2's equivalence run | FM2-04 candidate kill made a survivor |
| F22 | FM2 | FM2 step 8 (procedure) | FM2-01 |
| F23 | FM1 | `test_mutate_shard.py` (incl. `--redeal`, manifest) | FM1-06 remainder dropped; FM1-13 re-deal drops a site |
| F24 | FM1 | `test_mutate_parity.py` (`--fail-sites`), `test_mutate_merge.py` (`--rerun`) | FM1-07 timeouts left out |
| F25 | FM1 | `test_mutate_merge.py` | FM1-08 tree hash not compared |
| F26 | FM2 | `test_mutate_merge.py` (shards differing only in `j` and host) | FM1-08 |
| F27 | FM1 | `test_mutate_shard.py` (`_windows.go` site) | FM1-06 |
| F28 | FM1 | `TestRunUsesOwnCache` | FM1-09 `GOCACHE` not set |
| F29 | FM1 | `TestMinFreeStops` | FM1-10 checked only at start |
| F30 | FM3 | `test_mutate_carry.py` | FM3-01 carry keyed on the function only |
| F31 | FM0, FM3 | FM0's measured count; if built, `test_mutate_cover.py` | FM3-02 site with no profile entry skipped |
| F32 | FM3 | `test_mutate_parity.py` (`--confirm-sites`) | FM3-03 paritygen-only kills dropped from the listing |
| F33 to F39 | none | rejected, unchanged or out of scope | none |
| F40 | FM1 | `test_mutate_run_shard.py`; `test_mutate_merge.py` (missing chunk) | FM1-11 missing chunk ignored; FM1-14 driver stops after a failed chunk |
| F41 | FM1 | `test_mutate_merge.py` (anomalous invalid rate); `test_mutate_shard.py` (`--redeal`) | FM1-12 flag check removed; FM1-13 |

Each plant is an entry in `testdata/plants.json` (an anchor, a replacement, the command and the expected FAIL text),
written with the code it plants into, and run by `python3 scripts/plants.py --phase FMn`. A plant is never applied
to the working tree; `plants.py` works on a scratch copy.

## Phase FM0: re-ground and measure (no code)

**Steps:**

1. Re-read every line the Grounding Reference cites at HEAD, and the S48 row and the G-mutate gate row. Record any
   drift as a deviation before FM1.
2. Re-take the per-package and per-test clean times on each host the owner's F26 ruling names, and on
   `<bench-host>` in any case (the four hosts of the F26 ruling): `go test -json -count=1 -skip "^TestGeneratedFilesUpToDate$" ./...`, through
   `run-on-host --host <h>` on each host in turn, never two heavy runs on one host. Keep the `-json` streams in the
   session scratch; record per package and the ten slowest tests of `paritygen`.
3. Re-run the closure listing (`go list -test -deps -json ./...`) and the kill-attribution replay over the P2
   split report; record the stage split.
4. For F31: one `go test -count=1 -coverpkg=<the seven mutated packages> -coverprofile=<scratch> -skip
   "^TestGeneratedFilesUpToDate$" ./...` through `run-on-host` on one host; count the sites in zero-count blocks and
   their share of the staged estimate. Record the count and share: F31 is ruled, so FM3 builds the skip only if the
   share is 10 % or more, and the execution record states which.

**Files:** none in the tree; this PLAN's execution record.
**Exit:** every cited line re-read; numbers recorded; no drift, or drift recorded as a deviation and ruled.
**Gates:** `make check-records markdownlint` on the execution-record edit; G-ident.

## Phase FM1: runner plumbing and committed tools

**Steps:**

1. Red first for each FM1 row: write the tests in the map, run them, and record each failure.
2. `-list` and `-only-file` (F18).
3. Tree hash and the method line; the JSON `method` object and `stage` field (always 0 in this phase) (F16, F17).
4. Pre-flight under `-select=module`: one unmutated `go test` of `-pkgs` with the run's flags before any mutant;
   refuse on failure (F13). It runs with the per-run `GOCACHE` (F28), which it warms.
5. Free-space guard through a seam that tests can replace: `freespace_unix.go` (`syscall.Statfs`) and
   `freespace_windows.go` (`GetDiskFreeSpaceExW` through `syscall.NewLazyDLL`), standard library only (F29).
6. `scripts/mutate_shard.py` (F23, F27; the manifest and `--redeal` of F40 and F41), `scripts/mutate_merge.py` (F25,
   F24's `--rerun`; the missing-chunk check of F40 and the anomalous-invalid-rate flag of F41),
   `scripts/mutate_run_shard.py` (F40: one detached process per host that runs every chunk of that host in order and
   writes a status file per chunk), each with its test file; the Python ignore rules already exist in `.gitignore`.
   The detached start is the host's own mechanism, recorded in FM2's evidence run; the driver itself holds no
   connection.
7. `scripts/mutate_parity.py`: `--fail-sites FILE`, and the lift-method check (F20, F24); new cases in
   `scripts/test_mutate_parity.py`.
8. Plants FM1-01 to FM1-14 in `testdata/plants.json`; run `python3 scripts/plants.py --phase FM1`.

**Files:** in `internal/mutate/`, `main.go`, `exec.go`, `freespace_unix.go`, `freespace_windows.go` and
`mutate_test.go`; in `scripts/`, `mutate_shard.py`, `test_mutate_shard.py`, `mutate_merge.py`,
`test_mutate_merge.py`, `mutate_run_shard.py`, `test_mutate_run_shard.py`, `mutate_parity.py` and
`test_mutate_parity.py`; `testdata/plants.json`.
**Exit:** no blocker; F13, F16 to F20, F23 to F25, F27 to F29, F40 and F41 each tested, red then green; plants
FM1-01 to FM1-14 caught; `TestRun` and `TestOnly` unchanged and passing.

**Gates:**

| Gate | Command | Host |
| :--- | :--- | :--- |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine |
| package tests | `go test -count=1 ./internal/mutate` (single package) | this macOS machine |
| scripts | `make test-scripts`; on Windows `make PYTHON=python test-scripts` through `run-on-host --host <h>` | this macOS machine; one Windows laptop |
| race | `GOMAXPROCS=2 go test -race -count=50 -run '^TestMinFreeStops$' ./internal/mutate`, then the same for `^TestPreflightRefusesFailingTree$`, each through `run-heavy` | this macOS machine |
| plants | `python3 scripts/plants.py --phase FM1` through `run-heavy` | this macOS machine |
| Windows build | `make PYTHON=python ci-local` through `run-on-host --host <h> --race` (the Windows free-space file compiles and its test runs) | one Windows laptop |
| records | `make check-records markdownlint`; G-ident | this macOS machine |

## Phase FM2: staged closure selection, equivalence and measurement

**Steps:**

1. Red first: `TestClosure`, `TestStagedRun`, the `-select=closure` cases of `TestSkip` and
   `TestRunAllInterrupted`, `test_mutate_equiv.py`, and the F10 and F12 cases. Record each failure.
2. Fixture modules under `internal/mutate/testdata/`, written to a temporary directory by the tests (packages `a`
   to `f` as the rows describe; each stage's test writes a marker file so a test can see which stages ran).
3. `closure.go`: one `go list -test -deps -json` per run, the `.test` binaries' dependencies, intersected with
   `-pkgs` (F01, F05, F06).
4. `-select=closure` and `-last`: the stage loop, one deadline per mutant, per-stage classification, `stage` in the
   report (F02 to F04, F09, F11, F14, F15), F10 (stage kill counts as killed, listed by `mutate_equiv.py`) and F12
   (scaled per-stage timeout, 2 to 20 minutes).
5. `scripts/mutate_equiv.py` and its test (F21).
6. Plants FM2-01 to FM2-07; run `python3 scripts/plants.py --phase FM2`.
7. **Evidence run.** On a scratch snapshot of the review-fix tree (the P2 re-run's tree, its Go files byte-equal):
   `-list` the 3,015 sites, `mutate_shard.py` them over the four hosts of the F26 ruling, with weights from FM0's
   `paritygen` times, run as `mutate_run_shard.py` started detached on each host (F40); a host flagged by
   `mutate_merge.py` (F41) is pulled and its undecided sites re-dealt with `mutate_shard.py --redeal`. Run each shard as `go run ./internal/mutate -select=closure -last
   ./internal/parity/cmd/paritygen -seed 1 -j <host's> -timeout 20m -dir . -skip "^TestGeneratedFilesUpToDate$"
   -only-file <shard>`, through `run-on-host --host <h> --timeout <s>`, one per host. Merge them with
   `mutate_merge.py`. Before the full shards, run a `-j` sweep on each host: a fixed 60-site sample at a quarter, a
   half, three quarters and all of the CPU count. Record mutants per hour; the best `-j` is that host's.
8. **Equivalence.** `mutate_equiv.py --reference <the P2 re-run's merged log for the 917 sites> --candidate <the
   merged staged log>`. For each FAIL (a reference kill lost), run F22: re-run that site with `-select=module -j 1`
   on `<bench-host>`. A site that kills again is a blocker: stop, and report to the owner with the site, both
   outcomes and the failed tests. A site that does not kill again is recorded as a load failure. Also record every
   candidate kill the reference did not make (F10's list, load-failure corrections).
9. Record the measured wall time per shard and for the whole run, against the MADR's estimate (about 80 minutes
   under F26). Over 90 minutes is a deviation for the owner, not a blocker for correctness.

**Files:** in `internal/mutate/`, `closure.go`, `main.go`, `exec.go`, `mutate_test.go` and the fixtures under
`testdata/`; `scripts/mutate_equiv.py` and `scripts/test_mutate_equiv.py`; `testdata/plants.json`.
**Exit:** no blocker; F01 to F12, F14, F15 and F21 tested; plants caught; equivalence exits 0, or
every lost kill was triaged under F22 and none reproduced; wall time recorded.

**Gates:**

| Gate | Command | Host |
| :--- | :--- | :--- |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine |
| package tests | `go test -count=1 ./internal/mutate` | this macOS machine |
| race | `GOMAXPROCS=2 go test -race -count=50 -run '^TestStagedRun$' ./internal/mutate`, then the same for `^TestRunAllInterrupted$`, each through `run-heavy`; the same on the Linux host through `run-on-host --host <linux-host> --race` before any push (a lower count if 50 does not fit the host's cap) | this macOS machine; the Linux host |
| plants | `python3 scripts/plants.py --phase FM2` through `run-heavy` | this macOS machine |
| three operating systems | `make ci-local` through `run-heavy`; `make PYTHON=python ci-local` through `run-on-host --host <h> --race`; `make ci-local` through `run-on-host --host <linux-host> --race`; once, before a push | each |
| evidence | step 7, one shard per host through `run-on-host --host <h>` | the four hosts (F26) |
| records | `make check-records markdownlint`; G-ident | this macOS machine |

## Phase FM3: ruled tools (F31 conditional on FM0's measurement)

**Steps**, each red first with its plant:

1. F30: `scripts/mutate_carry.py` (from the P2 session's `carry.py`, with the killing-test check) and
   `test_mutate_carry.py`. It writes the carried log and the `-only-file` of sites to re-run. Plant FM3-01.
2. F31: only if FM0's count meets the owner's 10 % bar: `scripts/mutate_cover.py` (profile and
   `-list` in; an `-only-file` of covered sites out, plus `uncovered` progress lines for `mutate_merge.py`), and
   `test_mutate_cover.py`; `mutate_parity.py` and `mutate_merge.py` accept the fifth outcome `uncovered`, and
   `mutate_equiv.py` treats it as not killed. Plant FM3-02. Otherwise struck, with FM0's measurement recorded as the
   reason.
3. F32: `mutate_parity.py --confirm-sites FILE` lists the gated split kills whose failing tests all sit in the
   `-last` stage, to re-run with `-select=module` at `-j 1`; a case in `test_mutate_parity.py`. Plant FM3-03.

**Files:** as the ruled steps name; `testdata/plants.json` (phase FM3).
**Exit:** no blocker; F30 and F32 tested, F31 tested or struck on FM0's measurement; plants FM3-01 to FM3-03
caught (FM3-02 only if built); a struck step is recorded in the execution record with its measurement.
**Gates:** FM1's gates for the scripts changed; G-plants `--phase FM3`.

## Phase FM4: records and docs

**Steps:**

1. Amend row S48 of the 0001 MADR and the G-mutate gate row of the 0001 PLAN to the ruled method: the candidate
   command (`-select=closure -last ./internal/parity/cmd/paritygen`, sharded over four hosts, `-j` per host from
   FM2's sweep, the scaled 2 to 20 minute timeout of F12), the reference run unchanged on one host, confirmation of
   FAILs at the flat 20 minutes (F24), and F30 to F32 and F40 to F41 as ruled. Use a dated amendment entry; the earlier
   text is struck through, not rewritten.
2. `docs/architecture.md`: the runner's flags, the four scripts, and the gate's sequence (list, shard, run, merge,
   parity, confirm, parity). `docs/README.md`: an "I want to…" row for each new script, and this pair's index rows
   if the coordinator has not added them.

**Files:** the 0001 MADR and PLAN, `docs/architecture.md`, `docs/README.md`.
**Exit:** the records describe what was built; `make check-records markdownlint` exits 0.
**Gates:** G-records, G-ident.

## Verification

* Every decided row's test, seen failing first; every plant caught by `plants.py --phase FM1`, `FM2` and `FM3`.
* FM2's equivalence run exits 0 after F22 triage, with no lost kill that reproduces.
* FM2's measured wall time recorded against the estimate.
* The first G-mutate run of P3 uses the new method and records its wall time, its confirmation re-runs and
  `mutate_parity.py`'s exit after confirmation.

## Rollout

FM1 to FM3 change no default: `-select=module` stays the runner's default, so nothing changes for a caller until
FM4 amends G-mutate's command. FM4 lands before P3's G-mutate run. Pushes and tags follow the owner's word, as
always.

## Rollback

Each phase is one commit after its pre-add checks; reverting it restores the earlier runner and scripts. G-mutate
can return to the reference method at any time by dropping `-select=closure` and `-last` from its command, with an
amendment of the 0001 gate row. No release, tag or published artefact depends on these phases.

## Completion Criteria

No blocker; every decided row of the MADR tested and every plant caught; each ruled row built (FM2, FM3), F31 built
or struck on FM0's measurement, recorded; FM2's equivalence run green after triage; the measured full-run time
recorded; the 0001 records amended (FM4); the repository's own gates exit 0 on the three operating systems before
any push.

## Execution Record

Not started. The MADR is `proposed` with no open row; it awaits the missing-case record review before acceptance.
This PLAN stays `proposed`.

### Amendment 2026-12-26 (owner rulings and P2-run lessons)

* Rows F10, F12, F26, F30, F31 and F32 were ruled as the recommended options; F31 is conditional on FM0's measurement
  (build only if the coverage skip saves 10 % or more). The MADR's "Owner rulings" section records the words.
* Rows F40 (a dropped connection mid-run: one detached process per host, status files, the merge tool detecting
  missing chunks) and F41 (flagging a host with an anomalous invalid rate; `--redeal` in the shard script) were added
  from the P2 relaunch. They add `scripts/mutate_run_shard.py` and plants FM1-11 to FM1-14 to FM1, and FM2's evidence
  run uses them.
* FM3 now builds F30 and F32 outright and F31 conditionally; F26 and F12 amend S48 in FM4.
