---
status: "in-progress"
date: 2026-12-27
associated-madr: "0003-MADR-fast-mutation-runs.md"
---
# Implement fast G-mutate runs: staged closure selection, sharded runs, confirmed FAILs

Associated MADR: [0003-MADR-fast-mutation-runs.md](0003-MADR-fast-mutation-runs.md)

## Grounding Reference

* The MADR above: its decided design (items 1 to 7) and its state table, rows F01 to F47.
* Row S48 of [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md), and the
  G-mutate gate row and the "P2, review fix pass" G-mutate section of
  [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md).
* Code cited by the MADR, re-read at HEAD in FM0: `internal/mutate/exec.go` lines 51, 81 to 87 and 101 to 142;
  `internal/mutate/main.go` lines 67 and 73; `internal/mutate/sites.go` lines 26 to 34; `scripts/mutate_parity.py`
  lines 47 to 52.

## Prerequisites

* P2 of the 0001 PLAN is committed, so this work does not share a working tree with P2's uncommitted changes. FM1
  starts on its own branch from that commit.
* The owner has ruled the former open rows (F10, F12, F26, F30, F31, F32) on 2026-12-26 and the 9 missing cases of the
  record review on 2026-12-27. The MADR is `accepted`. This PLAN awaits the owner's approval; then `proceed` or
  `do phase FMn`.
* **Cross-record dependency (F46):** FM2's sharded evidence run (step 7) and every sharded G-mutate run wait for the
  available-dev-hosts record ~~`<available-dev-hosts record: host lock that run-heavy honours (number and slug to be
  assigned in that repository)>`~~ dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md` (named 2026-12-27;
  `proposed` that day, every row decided) to be accepted and its change to land. FM0, FM1, FM3, FM4 and FM2's steps 1
  to 6 and 8 do not wait. The execution record cites the record by filename once it exists.
* The P2 re-run's complete results for the review-fix tree (the ~~917~~ 919 re-run sites, reference method; the final
  tree's, FM0 2026-12-27) are collected: FM2's equivalence check reads them.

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
| F05 | FM2 | `TestClosure` (`-pkgs` subset) | FM2-08 intersection dropped |
| F06 | FM2 | `TestSites` (existing); `TestClosure` (one `go list` per run) | FM2-09 closure recomputed per mutant |
| F07 | FM2 | FM2's equivalence run (F21) | FM2-04 |
| F08 | FM2 | FM2's equivalence run and F22 triage | FM2-04 |
| F09 | FM2 | `TestStagedRun` (invalid and timeout in stage 1) | FM2-02 |
| F10 | FM2 | `TestStagedRun` (stage 1 kill, hanging `-last` test); `test_mutate_equiv.py` (the listed site) | FM2-06 remaining stages run after a kill |
| F11 | FM2 | `TestStagedRun` (hanging stage 2 or injected context, small-value config; no clock decides) | FM2-05 per-stage deadline |
| F12 | FM2 | `TestScaledTimeout` (bound table on the `-timeout` flag; small floor and cap from config; hanging fixture) | FM2-07 flat 20 minutes; FM2-11 floor and cap hard-coded |
| F13 | FM1 | `TestPreflightRefusesFailingTree` | FM1-01 pre-flight skipped |
| F14 | FM2 | `TestRunAllInterrupted` (`-select=closure`) | FM2-03 stage loop ignores the context |
| F15 | FM2 | `TestSkip` (`-select=closure`, `-skip` on every stage) | FM2-10 `-skip` left off the stages |
| F16 | FM1 | `TestProgressLineFormat` | FM1-02 extra field on the progress line |
| F17 | FM1 | `TestTreeHash` (tracked files only; dirty tree refused) | FM1-03 `.go` files only; FM1-32 ignored files hashed; FM1-33 dirty tree not refused |
| F18 | FM1 | `TestListMatchesSites`, `TestOnlyFile` | FM1-04 last line dropped; FM1-30 `-list` omits a site or runs |
| F19 | FM1 | `TestRun`, `TestOnly` (existing, unchanged); `TestDefaultSelectModule` | FM1-28 default changed to `closure` |
| F20 | FM1 | `test_mutate_parity.py` (lift log with `select=closure`) | FM1-05 check removed |
| F21 | FM2 | `test_mutate_equiv.py`; FM2's equivalence run | FM2-04 candidate kill made a survivor |
| F22 | FM2 | FM2 step 8 (procedure) | FM2-01 |
| F23 | FM1 | `test_mutate_shard.py` (incl. `--redeal`, manifest) | FM1-06 remainder dropped; FM1-13 re-deal drops a site |
| F24 | FM1 | `test_mutate_parity.py` (`--fail-sites`), `test_mutate_merge.py` (`--rerun`) | FM1-07 timeouts left out; FM1-31 oldest result wins |
| F25 | FM1 | `test_mutate_merge.py` | FM1-08 tree hash not compared |
| F26 | FM2 | `test_mutate_merge.py` (shards differing only in `j`, host and `goos`; another field refused) | FM1-29 only the hash compared |
| F27 | FM1 | `test_mutate_shard.py` (`_windows.go` site) | FM1-27 constraint check removed |
| F28 | FM1 | `TestRunUsesOwnCache` | FM1-09 `GOCACHE` not set |
| F29 | FM1 | `TestMinFreeStops` | FM1-10 checked only at start |
| F30 | FM3 | `test_mutate_carry.py` (incl. subtests, package-level test changes, renames) | FM3-01 function only; FM3-05 subtests not mapped; FM3-06 bodies only; FM3-07 renames ignored |
| F31 | FM0, FM3 | FM0's measured count; if built, `test_mutate_cover.py` | FM3-02 site with no profile entry skipped |
| F32 | FM3 | `test_mutate_parity.py` (`--confirm-sites`) | FM3-03 paritygen-only kills dropped from the listing |
| F33 to F39 | none | rejected, unchanged or out of scope | none |
| F40 | FM1 | `test_mutate_run_shard.py`; `test_mutate_merge.py` (missing chunk, stale `running` chunk) | FM1-11 missing chunk ignored; FM1-14 driver stops after a failed chunk |
| F41 | FM1 | `test_mutate_merge.py` (anomalous invalid rate, boundary cases); `test_mutate_shard.py` (`--redeal`) | FM1-12 flag check removed; FM1-13; FM1-24 5-result minimum removed; FM1-25 3-invalid minimum removed; FM1-26 1 % floor removed |
| F42 | FM2 | `test_mutate_equiv.py` (reference tree not proven equal is refused) | FM2-12 tree check removed |
| F43 | FM1 | `test_mutate_merge.py` (`goos` exempt, `go=` required); `test_mutate_shard.py` (Go version check before launch) | FM1-15 `goos` compared; FM1-16 `go=` not compared; FM1-17 launch check removed |
| F44 | FM1, FM3 | `test_check_goos_tests.py` (scan gate); `test_mutate_parity.py` (`--gated-sites`) | FM1-18 scan ignores GOOS conditions; FM3-04 listing drops OS-gated kills |
| F45 | FM1 | `test_mutate_run_shard.py` (detach, pid, heartbeat, lock) on three operating systems; `test_mutate_merge.py` (stale `running`) | FM1-19 no heartbeat or pid; FM1-20 lock not taken (amended 2026-12-27, HL01: the driver run without its wrapping `run-heavy --detached` ticket) |
| F46 | none | cross-record dependency; FM2 step 7 checks the record is cited | none |
| F47 | FM1 | `test_mutate_merge.py` (origin, `--carried`, `--rerun`, superseding manifest); `test_mutate_shard.py` (`--redeal` manifest) | FM1-21 carried input merged unflagged; FM1-22 old manifest still required; FM1-23 decided sites not returned |

One plant per row (owner ruling 2026-12-27, case 8): every decided row that has a test also has a plant that breaks
that row's own clause, so no row's test is covered only by another row's plant. The plants are FM1-01 to FM1-33
(FM1-01 to FM1-14 as before, FM1-15 to FM1-33 added by the review), FM2-01 to FM2-12 and FM3-01 to FM3-07.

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
3. Tree hash over ~~`git ls-files` content~~ the paths and blob ids of `git ls-files -s` (amended 2026-12-27, F17's
   blob-id ruling: a directory with no tracked file and any git error refused, no `tree=none`), refusing a dirty
   tracked tree; the method line; the JSON `method` object,
   `stage` field (always 0 in this phase) and each result's `goos` and origin (F16, F17, F44, F47). The `-timeout`
   cap and the new `-timeout-floor` become config fields now, defaults 20m and 2m (F12; the scaling lands in FM2).
4. Pre-flight under `-select=module`: one unmutated `go test` of `-pkgs` with the run's flags before any mutant;
   refuse on failure (F13). It runs with the per-run `GOCACHE` (F28), which it warms.
5. Free-space guard through a seam that tests can replace: `freespace_unix.go` (`syscall.Statfs`) and
   `freespace_windows.go` (`GetDiskFreeSpaceExW` through `syscall.NewLazyDLL`), standard library only (F29).
6. `scripts/mutate_shard.py` (F23, F27; the manifest, the Go-version check before launch of F43, and `--redeal`
   with a superseding manifest of F40, F41 and F47), `scripts/mutate_merge.py` (F25, F26's `goos` exemption and F43's
   `go=` check, `--rerun`, `--carried` and origin fields of F24 and F47; the missing-chunk and stale-`running` checks
   of F40 and F45 and the anomalous-invalid-rate flag of F41 with its ruled thresholds),
   `scripts/mutate_run_shard.py` (F40, F45: one process per host that detaches itself, holds the host lock, writes
   `driver.pid`, a heartbeat and a status file per chunk, and runs every chunk in order), each with its test file;
   the Python ignore rules already exist in `.gitignore`. Detaching: POSIX `start_new_session` ~~with `caffeinate` or
   `systemd-inhibit`~~; Windows breakaway flags with a one-shot `schtasks` fallback. ~~The driver runs in its own
   directory, not in `run-on-host`'s work root, which `run-on-host` deletes when the launcher returns. The lock is a
   documented lock file behind a seam; the `run-heavy` side is F46's record, not built here.~~ *Amended 2026-12-27
   (dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`, owner rulings HL01, HL14, HL16):* the detached process
   is `run-heavy --detached --label ... --ready-file ... --log ... --timeout ... [--max-wait ...] [--work-root ...
   --retain ...] -- <driver>`, so the host lock is the queue's own run lock, held by that detached ticket with the
   driver as its child; the seam is the wrapping command, which tests replace with a stand-in. The launcher returns
   once the ready file exists. The driver runs in the work root that `run-on-host --detach` hands over
   (`DEV_HOST_DETACH_DIR`), not in a directory of its own. Keeping the host awake is the detached wrapper's (HL14), not
   the driver's. `run-heavy --detached` itself is F46's record, not built here.
6a. `scripts/check_goos_tests.py` and `test_check_goos_tests.py`: the scan gate for GOOS conditions in `_test.go`
   files against `testdata/goos-gated-tests.txt`, seeded with the three known tests (F44). Wired into `make
   test-scripts`.
7. `scripts/mutate_parity.py`: `--fail-sites FILE`, and the lift-method check (F20, F24); new cases in
   `scripts/test_mutate_parity.py`.
8. Plants FM1-01 to ~~FM1-33~~ ~~FM1-47~~ FM1-51 (amended 2026-12-27, passes 2 and 3) in `testdata/plants.json`; run `python3
   scripts/plants.py --phase FM1`.

**Files:** in `internal/mutate/`, `main.go`, `exec.go`, `freespace_unix.go`, `freespace_windows.go` and
`mutate_test.go`; in `scripts/`, `mutate_shard.py`, `test_mutate_shard.py`, `mutate_merge.py`,
`test_mutate_merge.py`, `mutate_run_shard.py`, `test_mutate_run_shard.py`, `check_goos_tests.py`,
`test_check_goos_tests.py`, `mutate_parity.py` and `test_mutate_parity.py`; `testdata/goos-gated-tests.txt`;
`testdata/plants.json`; `Makefile` (`cross-check`, added 2026-12-27 in pass 2 for the code review's 32-bit finding).
**Exit:** no blocker; F13, F16 to F20, F23 to F25, F27 to F29, F40, F41 and F43 to F45 and F47 each tested, red then
green; plants FM1-01 to ~~FM1-33~~ ~~FM1-47~~ FM1-51 (amended 2026-12-27, passes 2 and 3) caught; `TestRun` and `TestOnly` unchanged and
passing (their fixture committed to git since pass 2, assertions unchanged).

**Gates:**

| Gate | Command | Host |
| :--- | :--- | :--- |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine |
| package tests | `go test -count=1 ./internal/mutate` (single package) | this macOS machine |
| scripts | `make test-scripts` (includes the GOOS scan gate); on Windows `make PYTHON=python test-scripts` through `run-on-host --host <h>`; on the Linux host through `run-on-host --host <linux-host>` (F45's detach test runs on each of the three operating systems) | this macOS machine; one Windows laptop; the Linux host |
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
   (scaled per-stage timeout clamped to the config's floor and cap, default 2 to 20 minutes). Tests use small values
   (floor and cap of a few seconds) and a hanging fixture stage or an injected context, so `TestStagedRun` under
   `-race -count=50` fits run-heavy's 7,200 s cap and no wall clock decides (F11).
5. `scripts/mutate_equiv.py` and its test (F21), with `--reference-commit` and the tree-equality refusal (F42).
6. Plants FM2-01 to FM2-12; run `python3 scripts/plants.py --phase FM2`.
7. **Evidence run.** First check that the available-dev-hosts record of F46 is accepted, its host lock has landed
   and the execution record cites it by filename; if not, stop here and report (the run waits; steps 1 to 6 and 8's
   equivalence on an unsharded run do not). On a scratch snapshot of the review-fix tree (the P2 re-run's tree, its Go files byte-equal;
   *amended 2026-12-27, FM0's drift:* the reference is the final review-fix tree, the one the P2 re-run's 919 sites
   were decided on, and F42's `--reference-commit` proves it):
   `-list` the ~~3,015~~ 3,017 sites, `mutate_shard.py` them over the four hosts of the F26 ruling, with weights from FM0's
   `paritygen` times, after `mutate_shard.py` has checked that every host has the same Go version (F43), run as
   `mutate_run_shard.py`, which detaches itself and holds the host lock on each host (F40, F45); a host flagged by
   `mutate_merge.py` (F41) is pulled and its undecided sites re-dealt with `mutate_shard.py --redeal`. Run each shard as `go run ./internal/mutate -select=closure -last
   ./internal/parity/cmd/paritygen -seed 1 -j <host's> -timeout 20m -dir . -skip "^TestGeneratedFilesUpToDate$"
   -only-file <shard>`, through `run-on-host --host <h> --timeout <s>`, one per host. Merge them with
   `mutate_merge.py`. Before the full shards, run a `-j` sweep on each host: a fixed 60-site sample at a quarter, a
   half, three quarters and all of the CPU count. Record mutants per hour; the best `-j` is that host's.
8. **Equivalence.** `mutate_equiv.py --reference-commit <the commit the P2 re-run ran at, recorded in the execution
   record> --reference <the P2 re-run's merged log for the ~~917~~ 919 sites of the final tree> --candidate <the
   merged staged log>`. For each FAIL (a reference kill lost), run F22: re-run that site with `-select=module -j 1`
   on `<bench-host>`. A site that kills again is a blocker: stop, and report to the owner with the site, both
   outcomes and the failed tests. A site that does not kill again is recorded as a load failure. Also record every
   candidate kill the reference did not make (F10's list, load-failure corrections).
9. Record the measured wall time per shard and for the whole run, against the MADR's estimate (about 80 minutes
   under F26). Over 90 minutes is a deviation for the owner, not a blocker for correctness.

**Files:** in `internal/mutate/`, `closure.go`, `main.go`, `exec.go`, `mutate_test.go` and the fixtures under
`testdata/`; `scripts/mutate_equiv.py` and `scripts/test_mutate_equiv.py`; `testdata/plants.json`.
**Exit:** no blocker; F01 to F12, F14, F15, F21 and F42 tested; plants caught; equivalence exits 0, or
every lost kill was triaged under F22 and none reproduced; wall time recorded.

**Gates:**

| Gate | Command | Host |
| :--- | :--- | :--- |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine |
| package tests | `go test -count=1 ./internal/mutate` | this macOS machine |
| race | `GOMAXPROCS=2 go test -race -count=50 -run '^TestStagedRun$' ./internal/mutate` (small-value floor and cap, F12), then the same for `^TestRunAllInterrupted$`, each through `run-heavy`; the same on the Linux host through `run-on-host --host <linux-host> --race` before any push (a lower count if 50 does not fit the host's cap) | this macOS machine; the Linux host |
| plants | `python3 scripts/plants.py --phase FM2` through `run-heavy` | this macOS machine |
| three operating systems | `make ci-local` through `run-heavy`; `make PYTHON=python ci-local` through `run-on-host --host <h> --race`; `make ci-local` through `run-on-host --host <linux-host> --race`; once, before a push | each |
| evidence | step 7, one shard per host through `run-on-host --host <h>` | the four hosts (F26) |
| records | `make check-records markdownlint`; G-ident | this macOS machine |

## Phase FM3: ruled tools (F31 conditional on FM0's measurement)

**Steps**, each red first with its plant:

1. F30: `scripts/mutate_carry.py` (from the P2 session's `carry.py`, with the killing-test check) and
   `test_mutate_carry.py`. A subtest name maps to its top-level test; a carry is re-run when the killing test's
   package changed in any `_test.go` or `testdata` file, and on any rename or move. It writes the carried log (origin
   marked, merged only through `--carried`, F47) and the `-only-file` of sites to re-run. Plants FM3-01, FM3-05 to
   FM3-07.
2. F31: only if FM0's count meets the owner's 10 % bar: `scripts/mutate_cover.py` (profile and
   `-list` in; an `-only-file` of covered sites out, plus `uncovered` progress lines for `mutate_merge.py`), and
   `test_mutate_cover.py`; `mutate_parity.py` and `mutate_merge.py` accept the fifth outcome `uncovered`, and
   `mutate_equiv.py` treats it as not killed. Plant FM3-02. Otherwise struck, with FM0's measurement recorded as the
   reason.
3. F32: `mutate_parity.py --confirm-sites FILE` lists the gated split kills whose failing tests all sit in the
   `-last` stage, to re-run with `-select=module` at `-j 1`; a case in `test_mutate_parity.py`. Plant FM3-03.
4. F44: `mutate_parity.py --gated-sites FILE` lists the split kills made off Windows whose failing tests are all
   OS-gated (names from `testdata/goos-gated-tests.txt`), to be re-run once on the Windows reference host with
   `-select=module`; cases in `test_mutate_parity.py`. Plant FM3-04.

**Files:** as the ruled steps name; `testdata/plants.json` (phase FM3).
**Exit:** no blocker; F30, F32 and F44's listing tested, F31 tested or struck on FM0's measurement; plants FM3-01 to
FM3-07 caught (FM3-02 only if built); a struck step is recorded in the execution record with its measurement.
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

The MADR is `accepted` (2026-12-27) with no open row, after the missing-case record review.

### Approval (2026-12-27)

The owner approved this PLAN on 2026-12-27. Question: the PLAN is ready (FM0 measure, FM1 tool plumbing and scripts,
FM2 staged selection plus a check against P2, FM3, FM4 records), sharded runs (FM2 step 7) wait on a small
host-lock record in the dev-hosts skill; approve and start? Answer, verbatim: "Approve; start FM0 (Recommended)".
Option text: fresh agent per phase; FM0 measures (including the coverage skip savings), FM1 builds the tools, and the
host-lock record is drafted in parallel. The approval starts FM0. FM1 and later phases each wait for the owner's
`do phase FMn`; sharded runs still wait for F46's record. This PLAN is `in-progress` from this entry.

### FM0, pass 1 (2026-12-27)

No product code changed; every measurement ran on a scratch copy of HEAD (`git archive HEAD`, tree e50e3af) and its
scripts stay in the session scratch (`<scratch>/fastmut/`), as the PLAN names none for the repository.

**Step 1, re-ground.** Every cited line re-read at e50e3af: `internal/mutate/exec.go` line 51 (`const grace`), 81 to 87
(the deadline, the `go test` arguments, `-skip`, the packages), 101 to 142 (`classify`); `main.go` line 67 (`-pkgs`) and
73 (`-timeout`); `sites.go` lines 26 to 34 (the operator constants); `scripts/mutate_parity.py` lines 47 to 52
(`OUTCOMES`, `LINE_RE`, `SUMMARY_RE`). All hold. Row S48 of the 0001 MADR (line 595) and the G-mutate gate row of the
0001 PLAN (line 166) hold as the MADR quotes them. Two count drifts, neither changing a row: (a) HEAD's walk has 3,017
sites (`internal/mutate`'s own `sites` over the seven globs, listed by a scratch test), not the 3,015 this PLAN's step 7
and the MADR's carry text name, and the P2 re-run reports hold 919 unique sites, not 917; the 0001 PLAN's final P2
record explains the two extra sites (the empty-field checks of the final tree), so FM2's reference results are the final
tree's, and step 7's "3,015" and step 8's "917" read 3,017 and 919 there. F42's reference-commit proof still applies
unchanged. (b) The `-list` flag does not exist yet (FM1), so the site list came from a scratch test in a scratch copy.
`internal/mutate`'s own test-time bound (16 to 26 s a run) is not a mutated package.

**Step 2, clean times** (`go test -json -count=1 -skip "^TestGeneratedFilesUpToDate$" ./...`, exit 0 on each; this
macOS machine through `run-heavy`, the other three through `run-on-host --host <alias>`, one at a time; the `-json`
streams are in the scratch). Per-package elapsed, seconds, slowest packages:

| Package | macOS | Linux | Windows laptop 1 | Windows laptop 2 |
| :--- | ---: | ---: | ---: | ---: |
| `internal/parity/cmd/paritygen` | 26.8 | 44.5 | 119.3 | 141.2 |
| `internal/mutate` (not mutated) | 16.3 | 13.2 | 18.6 | 25.8 |
| `output` | 2.4 | 2.4 | 11.5 | 17.4 |
| `emit` | 2.3 | 1.2 | 8.8 | 15.2 |
| `internal/parity/acp/acpemit` | 2.6 | 2.3 | 8.7 | 16.9 |
| `internal/parity/acp/acpmodel` | 1.2 | 0.8 | 0.8 | 3.1 |
| `internal/parity/acp/acpload` | 0.7 | 0.2 | 0.5 | 1.7 |
| `model` | 0.5 | 0.2 | (below 1) | (below 1) |
| `load` | 0.4 | (below 1) | (below 1) | (below 1) |

`paritygen` is one test: `TestEngineBehaviour` takes 19.1 s (macOS), 35.3 s (Linux), 66.0 s and 91.9 s (the two Windows
laptops) of the package's time; the other nine of the ten slowest are its `generate/accept-*` subtests, 2.4 s each on
macOS and 17 to 28 s each on the Windows laptops; the next test outside it, `TestGoldenDeterministic`, takes 2.5 s on
Linux. F12's input: the slowest package is `paritygen`, 27 s on macOS and 141 s on the slowest laptop, so 10 times its
clean time is 268 s on macOS, 445 s on Linux, and on the laptops 1,193 s and 1,412 s, which the 20-minute cap (1,200 s)
clamps at or near; every other package is
under 26 s even on a laptop, which the 2-minute floor covers. This agrees with the MADR's 110-second clean time of the
P2 split run; no F12 premise changes.

**Step 3, stage split** (`go list -test -deps -json ./...` once at HEAD, exit 0: the reverse test dependencies equal the
`CLOSURE` table the drafting replay used; each mutated package's closure is as in F01). Kill attribution over the P2
re-run's eight reports, unioned by site (919 unique sites; 784 killed, 103 survived, 31 invalid, 1 timeout), each kill
credited to the first stage holding one of its failed tests (stage 1 the mutated package's own tests, stage 2 the rest of
its closure but `paritygen`, stage 3 `paritygen`): stage 1 506 (64.5 %), stage 2 192 (24.5 %), stage 3 86 (11.0 %), none
lost, none credited only to a package outside the closure. The same replay over the older pass-3 split log (2,929 sites,
2,491 kills): stage 1 1,636 (65.7 %), stage 2 530 (21.3 %), stage 3 324 (13.0 %), one kill with no recorded failed test
(not attributable), six kills whose failed tests also name `internal/mutate`'s same-named tests (credited to the closure
package as well). The stage split matches the MADR's estimate.

**Step 4, F31 coverage skip** (one `go test -count=1 -coverpkg=<the seven mutated packages> -coverprofile=<scratch>
-skip "^TestGeneratedFilesUpToDate$" ./...`, exit 0, on this macOS machine through `run-heavy`, 28 s). A site is
uncovered when every profile block holding its line and column has count 0. Of the 3,017 sites: **79 uncovered (2.62 %)**,
2,658 covered, 280 with no containing block (package-level initialisers and similar, which F31 says always run, counted
as covered). In the P2 re-run's 919 sites, 36 rows fall at uncovered sites; all 36 survived (a consistency check: no
kill at a never-executed block), and they hold 8.52 % of the reference run's recorded seconds. Share of the staged
estimate, with each mutant costing the clean time of the packages of the stages it runs (this macOS machine's times
above) plus B seconds of build per stage, a kill stopping at its stage and every other valid outcome running all stages:
extrapolated to all 3,017 sites with the 919-row averages, the 79 uncovered sites hold 10.00 % at B = 0, 7.60 % at
B = 5 s, 6.73 % at B = 10 s and 6.02 % at B = 20 s; the 919-row sample alone (which holds more uncovered sites than the
walk, 3.9 % against 2.6 %) gives 14.4 %, 11.1 %, 9.9 % and 8.9 %. Cost is dominated by survivors, which a coverage skip
does not speed up elsewhere. **F31 verdict: do not build.** The share is below the owner's 10 % bar for every
build cost above zero, and reaches it only in the limit of free builds; the bar's hardest reading (the full walk, B = 5 s,
7.6 %) is well under. FM3 step 2 and plant FM3-02 are struck on this measurement; FM3 builds F30, F32 and F44. A strike
is recorded in the FM3 exit as the PLAN says. If the owner reads the measurement differently, the skip is a one-script
addition (`mutate_cover.py`, the profile and the `-list`), not a redesign.

**Exit:** every cited line re-read; numbers recorded; the two count drifts recorded above (3,017 and 919 for 3,015 and
917), neither a row change. No blocker.

**Gates:** `python3 scripts/check_records.py --check-all` and markdownlint over the two changed files: see the hand-back;
G-ident: this entry names no host, account or real path.

### Amendment 2026-12-26 (owner rulings and P2-run lessons)

* Rows F10, F12, F26, F30, F31 and F32 were ruled as the recommended options; F31 is conditional on FM0's measurement
  (build only if the coverage skip saves 10 % or more). The MADR's "Owner rulings" section records the words.
* Rows F40 (a dropped connection mid-run: one detached process per host, status files, the merge tool detecting
  missing chunks) and F41 (flagging a host with an anomalous invalid rate; `--redeal` in the shard script) were added
  from the P2 relaunch. They add `scripts/mutate_run_shard.py` and plants FM1-11 to FM1-14 to FM1, and FM2's evidence
  run uses them.
* FM3 now builds F30 and F32 outright and F31 conditionally; F26 and F12 amend S48 in FM4.

### Amendment 2026-12-27 (missing-case review: 9 cases ruled)

* Owner rulings, recorded verbatim in the MADR's "Owner rulings (2026-12-27, missing-case review)": case 1 "Tracked
  files only (Recommended)"; case 2 "Allow any OS, require same Go (Recommended)"; case 3 "List and re-check them
  (Recommended)"; case 4 "Driver detaches itself, holds a host lock (Recommended)"; case 5 "Every result records its
  origin (Recommended)"; case 6 "Floor and cap become settings (Recommended)"; case 7 "≥3 invalids and >3x max(pooled,
  1%) (Recommended)"; case 8 "One plant per row (Recommended)"; case 9 "Re-run on any test-side change (Recommended)".
* MADR rows amended: F05, F06, F11, F12, F15, F17, F18, F19, F24, F25, F26, F27, F30, F40, F41. Rows added: F42 (equiv
  refuses an unproven reference tree), F43 (`goos` exempt, same Go), F44 (OS-gated tests), F45 (self-detaching driver,
  host lock, heartbeat), F46 (cross-record dependency), F47 (origins, flagged inputs, superseding manifest).
* New tool: `scripts/check_goos_tests.py` with `testdata/goos-gated-tests.txt`. New flags: `-timeout-floor`,
  `mutate_equiv.py --reference-commit`, `mutate_merge.py --carried`, `mutate_parity.py --gated-sites`.
* New plants: FM1-15 to FM1-33, FM2-08 to FM2-12, FM3-04 to FM3-07 (FM1-01 to FM1-14, FM2-01 to FM2-07 and FM3-01 to
  FM3-03 unchanged except where a row now names its own plant).
* Cross-record order: F46's available-dev-hosts record (host lock honoured by `run-heavy`) is written and accepted in
  that repository first. ~~FM1's driver side builds against its documented lock file;~~ FM1's driver runs under the
  wrapping command of HL01 (amendment of 2026-12-27, below); FM2 step 7 and every sharded run wait for it.

### Amendment 2026-12-27 (FM0's drift; the owner's rulings on dotfiles 0056)

* **FM0's drift.** HEAD has 3,017 sites and the P2 re-run's reports hold 919 unique sites, where this PLAN said 3,015
  and 917 (FM0 pass 1, step 1). Steps 7 and 8 and the Prerequisites now read 3,017 and 919, and name the final
  review-fix tree as the reference: the tree those 919 sites were decided on, whose commit F42's
  `--reference-commit` proves equal to the candidate's.
* **Dotfiles 0056.** The host-lock record F46 waits for is dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`
  (`proposed` on 2026-12-27, every row decided). The owner ruled four of its rows on 2026-12-27, verbatim:
  HL01 "The queue's own run lock (Recommended)"; HL14 "The detached wrapper (Recommended)"; HL15 "Skip it unless
  --host names it (Recommended)"; HL16 "run-on-host --detach hands it over (Recommended)". They change this PLAN as
  follows, and the MADR's rows F45 and F46 by a dated note:
  * HL01: the host lock is the run lock held by a detached `run-heavy --detached` ticket, not a lock file. Step 6's "a
    documented lock file behind a seam" is struck; the seam is the wrapping command.
  * HL16: `run-on-host --detach` hands its work root to the job. Step 6's "not in `run-on-host`'s work root" and F45's
    "outside that root" are struck; the driver runs in the handed-over root.
  * HL14: the detached wrapper keeps the host awake (`caffeinate`, `systemd-inhibit`, `SetThreadExecutionState`); the
    driver does not.
  * HL15: `pick-host` skips a host a detached job holds unless `--host` names it. FM2 step 7 places every shard with
    `run-on-host --host <h> --detach`, so a sharded run is unaffected; while it holds all four hosts, other heavy runs
    get the session host or exit 75.
  * Sharded runs (FM2 step 7) still wait for that record to be accepted and built (F46).
* **Approval of FM1 to FM4.** The owner, asked on 2026-12-27 whether the approval should cover the whole build after
  FM0's agent recorded it as FM0 only, answered verbatim "Yes, FM1 to FM4 (Recommended)". FM1 to FM4 no longer wait
  for a `do phase FMn` each; FM2 step 7 still waits for F46.

### FM1, pass 1 (2026-12-27)

Built on main at 83794ea, uncommitted; every gate ran on this macOS machine (owner ruling 2026-12-20, "Full host runs
before pushes"), heavy ones through `run-heavy`. The two amendments above were written first.

**Red.** The Go tests were written first: `go vet ./internal/mutate` exited 1 (`runAll returns 1 value`, and the new
fields and functions undefined). The new and changed Python test files, run against HEAD's scripts in a scratch copy
(`git archive HEAD scripts testdata`), gave 37 failures and 2 errors.

**Built, row by row, each with its test:**

| Row | Built | Test |
| :--- | :--- | :--- |
| F13 | `preflight`: one unmutated `go test` of `-pkgs` with the run's flags and cache before any mutant; refusal names the failing packages | `TestPreflightRefusesFailingTree` |
| F16 | the `mutate: method ...` first line; the report's `method` object, `stage` (0) and `goos` per mutant; progress lines unchanged | `TestProgressLineFormat` (LINE_RE copied) |
| F17 | `treeHash`: sha256 over path and content of `git ls-files`, sorted; a dirty tracked tree refused by `treeHash` and `run` | `TestTreeHash` |
| F18 | `-list` (prints every site, runs no command) and `-only-file` (newlines or commas; refused beside `-only`) | `TestListMatchesSites`, `TestOnlyFile` |
| F19 | `-select` with `module` the default; `closure` refused until FM2 | `TestDefaultSelectModule`; `TestRun`, `TestOnly` unchanged and passing |
| F20, F24 | `mutate_parity.py`: lift method check; `--fail-sites` | `test_mutate_parity.py` (5 new cases) |
| F23, F27, F41, F43, F47 | `mutate_shard.py` `plan`, `redeal`, `launch` | `test_mutate_shard.py` (10 cases) |
| F24, F25, F26, F40, F41, F43, F45, F47 | `mutate_merge.py` | `test_mutate_merge.py` (20 cases) |
| F40, F45 | `mutate_run_shard.py` `launch` and `drive` | `test_mutate_run_shard.py` (5 cases) |
| F44 | `check_goos_tests.py` and `testdata/goos-gated-tests.txt` (the three known tests); its test file scans this tree, so `make test-scripts` runs the gate | `test_check_goos_tests.py` (7 cases) |
| F28 | a `GOCACHE` per run under the work directory, removed at the end, inherited by nested go commands | `TestRunUsesOwnCache` |
| F29 | `-min-free` (default 5 GiB) checked before each mutant through a seam; `freespace_unix.go` (`syscall.Statfs`), `freespace_windows.go` (`GetDiskFreeSpaceExW`) | `TestMinFreeStops` |
| F12 (settings only) | `-timeout` default 20m (the cap); `-timeout-floor`, default 2m, or `-timeout` when that is less; refused above the cap | through `TestProgressLineFormat`'s method fields; the scaling is FM2's |

**Plants.** Run 1 (`plants.py --phase FM1` through `run-heavy`): 33 plants, 32 caught, 1 failed: FM1-22 "not caught:
the command passed". Cause: `redeal` both dropped the pulled host's chunks from the new manifest and listed them as
retired, so the merge's retired check was redundant and its plant could not fail. Fix inside the row: the new manifest
keeps every old chunk and retirement is the one mechanism that frees a merge of them (F47's own words). FM1-22 alone
then: caught (`FAIL: test_superseding_manifest_needs_no_retired_chunk`). Run 2 of all 33: see the gates.

**Decisions made inside the rows, for the owner to see** (none changes a row's outcome):

* ~~*Not a git work tree.* F17 decides tracked trees only. `TestRun` and `TestOnly`, which this PLAN requires unchanged,
  run in temporary directories outside git, so such a directory runs with `tree=none`, and `mutate_merge.py` refuses
  any shard with `tree=none` (the stricter reading). A sharded run therefore needs `run-on-host --with-git`.~~
  Superseded 2026-12-27 by the owner's blob-id ruling (F17's amendment; "FM1, pass 2" below): no `tree=none`.
* *The method line* carries `floor=` as well as the fields MADR item 5 lists, because F12 (case 6) makes the floor a
  setting and so part of the method. The host is not in the line: the merge takes it from the manifest, and
  `--carried-host` and `--rerun-host` name it for flagged inputs. F47's "every result line" is met by the report's
  per-mutant `origin` (input, kind, host, tree, method, goos), because F16 keeps progress lines byte for byte.
* *`--accept-host`* in `mutate_merge.py` is the way a flagged host's results enter once the owner or the execution
  record has ruled on it (F41).
* *PWD.* Setting `cmd.Env` from `os.Environ()` dropped the implicit `PWD` of `cmd.Dir`, so on a symlinked temporary
  directory the go command resolved the module elsewhere, `-overlay` missed, and every mutant survived; seen in the
  first green attempt. The cache variable is now added to `cmd.Environ()`, which keeps `PWD`.
* *`freespace_unix.go`* builds on darwin and linux only: `Statfs_t`'s fields differ on the other Unix systems.
* *`mutate_shard.py launch`* takes its probe and launch commands as required JSON argument lists, so no host command
  is committed.

**Dated deviation (docs, 2026-12-27).** Under the fleet docs ruling ("Always in the same commit"), FM1 updated
`docs/architecture.md` (the runner's row, the new scripts and list in the tree, the `test-scripts` and
`mutate_parity.py` gate rows) and this pair's rows in `docs/README.md`; FM4 still writes the gate's sequence and the
"I want to…" rows.

**Not done in this pass, and why.** The scripts gate on Windows and Linux, and F45's detach test on those two
operating systems, are not run: a pass gates on this Mac only, and those runs belong to the pre-push host run. The
Windows code compiles and lints (`GOOS=windows go vet` and `golangci-lint` over `internal/mutate`, both exit 0), but
the breakaway and scheduled-task paths of `mutate_run_shard.py` are untested until then. `run-heavy --detached` does
not exist yet (F46), so `mutate_run_shard.py launch` with its default wrapper cannot run on a host until dotfiles
`0056-MADR-host-lock-for-detached-heavy-jobs.md` is built; its tests use a stand-in wrapper.

**Gates (this macOS machine):**

| Gate | Command | Result |
| :--- | :--- | :--- |
| package tests | `go test -count=1 ./internal/mutate` | exit 0 (42 s) |
| lint, three operating systems | `golangci-lint run ./internal/mutate/...`, plain, `GOOS=windows` and `CGO_ENABLED=0 GOOS=linux` | exit 0 each |
| test | `make test` through `run-heavy` | status 0 (51 s) |
| pre-add | `make pre-add-check` through `run-heavy` (fmt, vet, lint, tidy with go.mod still require-free, module, the scripts' 142 tests including the GOOS scan, ci-steps, records, markdownlint) | status 0 (50 s) |
| race | `GOMAXPROCS=2 go test -race -count=50 -run '^TestMinFreeStops$' ./internal/mutate`, then the same for `^TestPreflightRefusesFailingTree$`, each through `run-heavy`, with the small timeout settings (`-timeout` 5s, floor 1s) | status 0 (310 s), status 0 (312 s) |
| plants | `python3 scripts/plants.py --phase FM1` through `run-heavy`, run 2 | 33 plants, 33 caught, 0 failed |
| records | `python3 scripts/check_records.py --check-all`; markdownlint; G-ident | exit 0; exit 0; no host, account or real path in the changed files |

**Exit.** No blocker. F13, F16 to F20, F23 to F25, F27 to F29, F40, F41, F43 to F45 and F47 tested, red then green
(F26's merge case too, built here with its plant FM1-29); plants FM1-01 to FM1-33 caught; `TestRun` and `TestOnly`
unchanged and passing. Nothing staged or committed.

### FM1, pass 2 (2026-12-27)

The code review of pass 1 returned FIX REQUIRED: one critical, three important and three minor findings, and one plant
gap. The owner ruled on the tree hash ("Hash git blob ids (Recommended)", F17's amendment in the MADR). Built on main
at cf0ed33 (the Windows `remove_tree` fix, committed and pushed), over pass 1's uncommitted tree. The MADR rows F17,
F18, F19, F29, F44 and F45 carry dated amendments or notes, and this PLAN's FM1 steps 3 and 8, Files and Exit are
annotated. The pass gates on this macOS machine; the Windows legs ran on the first Windows laptop.

**Fixes, each with its test and plant:**

| Finding | Fix | Test | Plant |
| :--- | :--- | :--- | :--- |
| Critical: on Windows the stand-in wrapper of `test_mutate_run_shard.py` wrote its last signal (the `exit` record, or the exit-75 line) while still holding its stdout, the launcher's `.launch` file, and its working directory, the test's temporary directory; the cleanup raced its exit (WinError 32) | before its last signal the stand-in points fds 1 and 2 at the null device and leaves the temporary directory; the test reads a record still being written as not there yet. No `ignore_cleanup_errors` | the three tests that wait for the wrapper, on the Windows laptop | the release removed in a scratch copy, run on the Windows laptop: `ERROR: test_driver_runs_only_under_its_wrapping_command`, `PermissionError: [WinError 32] ... wrapper-h-<n>.log.launch` (8 tests, errors=1). Not in `plants.json`: it fails only on Windows, and `plants.py` runs on this macOS machine |
| Important: `write_json`'s `os.replace` raises PermissionError on Windows while a reader holds the target; the heartbeat thread died on any OSError | the replace is retried up to 50 times, 0.02 s apart (the count bounds it), then the error is raised; the heartbeat loop reports an OSError on stderr, counts it and goes on | `test_permission_error_is_retried_until_the_replace_lands`, `test_retries_are_bounded_by_a_count`, `test_a_failed_write_does_not_end_the_heartbeat` | FM1-41, FM1-42 |
| Important: `treeHash` turned git errors and untracked directories into `tree=none` | the owner's ruling: sha256 over path and blob id from `git ls-files -s`; no tracked file, or any git error, refuses with the reason; git runs with `GIT_OPTIONAL_LOCKS=0`; `mutate_merge.py` refuses any input whose `tree` is missing or not 64 lowercase hex digits | `TestTreeHash` (adds the `ls-tree` recomputation, an autocrlf CRLF checkout, a staged change), `TestTreeHashRefuses`, `test_input_without_a_tree_hash_fails` | FM1-03 and FM1-32 re-anchored; FM1-35, FM1-36, FM1-37, FM1-38 |
| Important: the GOOS scan missed a condition in a helper, in a method, and through an alias | a condition outside a top-level `TestX` (helper, method, package level) FAILs; methods are matched; aliases are followed in a function and across a package's test files | three new cases in `test_check_goos_tests.py` | FM1-43, FM1-44, FM1-45, FM1-46; FM1-18 re-anchored (`GOOS_REF` now a separate string) |
| Minor: `widen` left out `int32`, so linux/386 did not build | `~int32` added; `make cross-check` vets `internal/mutate` for linux/386, linux/arm and windows/386 (`CGO_ENABLED=0`), run by `make pre-add-check` | `make cross-check` | FM1-40 |
| Minor: `parseSize` wrapped on overflow | `bits.Mul64`, refused when the high word is not zero | `TestParseSize` | FM1-39 |
| Minor: the stand-in runner's 20 s guard was below the test's 60 s wait bound | the guard is `RUNNER_BOUND_S = 10 * BOUND_S` | the run-shard tests | FM1-47 (a zero guard, and the detach test fails) |
| Plant gap: FM1-30 planted only the omitted site | none needed in the code | `TestListMatchesSites` (unchanged) | FM1-34 (a go command run during `-list`) |

**Dated deviation (2026-12-27): `TestRun` and `TestOnly`.** F19 requires them unchanged. The blob-id ruling refuses a
directory with no tracked file, and both ran in plain temporary directories, which pass 1 had covered with
`tree=none`. Their fixture lines now call `writeModule`, which commits the module to a new git repository; every
assertion is unchanged. `TestRun`'s before-and-after snapshot now covers `.git` too and still matches, which shows the
run writes nothing to the repository (`GIT_OPTIONAL_LOCKS=0`). This follows from the ruling and needed no other choice,
so it is recorded rather than put to the owner.

**Dated deviation (2026-12-27): `Makefile`.** The 32-bit finding asked for a cross-build check. `cross-check` is a
new target in `make pre-add-check`, not in `ci-local`, so `.github/workflows/ci.yml` and `check_ci_steps.py` do not
change. `Makefile` joins the FM1 files.

**Plants.** Run 1 (all 47, through `run-heavy`): 45 caught, 2 failed, both in the plant definitions, not the code:
FM1-18 was stale (its anchor named the regex line that pass 2 split into `GOOS_REF` and `GOOS_REF_RE`), and FM1-41
was caught but under an `ERROR:` line, because the unretried PermissionError is raised, not asserted. Both were fixed
in `testdata/plants.json` and run alone: 2 of 2 caught. Run 2: see the gates.

**Gates:**

| Gate | Command | Host | Result |
| :--- | :--- | :--- | :--- |
| package tests | `go test -count=1 ./internal/mutate` | this macOS machine | exit 0 |
| lint, three operating systems | `golangci-lint run ./internal/mutate/...`, plain, `GOOS=windows` and `CGO_ENABLED=0 GOOS=linux` | this macOS machine | exit 0 each |
| 32-bit cross-build | `make cross-check` | this macOS machine | exit 0 |
| test | `make test` through `run-heavy` | this macOS machine | status 0 (51 s) |
| scripts | `make test-scripts` | this macOS machine | exit 0 (148 tests) |
| scripts, Windows (F45's detach tests included) | `make test-scripts PYTHON=python` through `run-on-host --host <windows-laptop> --with-git` | the first Windows laptop | remote status 0 (148 tests, 254 s) |
| repeats | no new Go goroutine or timer test in this pass; the new Python thread test and the retry test repeated 50 times in one process | this macOS machine | 50 runs, 0 FAIL |
| plants | `python3 scripts/plants.py --phase FM1` through `run-heavy`, run 2 | this macOS machine | 47 plants, 47 caught, 0 failed (status 0, 473 s) |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine | status 0 (55 s): fmt, vet, lint, `cross-check`, tidy, module, the scripts' 148 tests including the GOOS scan, ci-steps, records, markdownlint |
| records | `python3 scripts/check_records.py --check-all`; markdownlint; G-ident | this macOS machine | exit 0; exit 0; no host, account or real path in the changed files (run on the final text) |

**Not done in this pass, and why.** The Linux run of the scripts gate and F45's Linux detach test belong to the
pre-push host run. `mutate_run_shard.py launch` with its default wrapper still waits for dotfiles
`0056-MADR-host-lock-for-detached-heavy-jobs.md` (F46).

**Exit.** No blocker. Every finding of the review fixed, each with a test and a plant (the critical one's plant seen on
the Windows laptop); F17's blob-id ruling built and tested; plants FM1-01 to FM1-47 caught; `TestRun` and `TestOnly`
passing with unchanged assertions. Nothing staged or committed.

### FM1, pass 3 (2026-12-27)

The delta review of pass 2 approved it and listed three OS-condition forms `check_goos_tests.py` still missed (each
exited 0 with "0 gated tests" on the reviewer's probes), one minor finding in `exec.go`, and one docs gap. The owner
ruled "Fix them first (pass 3)" on 2026-12-27. Built on main at cf0ed33 over passes 1 and 2's uncommitted tree. F44
and F17 in the MADR carry dated amendments.

| Finding | Fix | Test | Plant |
| :--- | :--- | :--- | :--- |
| The OS passed as a parameter: `skipIf(t, runtime.GOOS)`, `if goos == "windows"` inside the helper | a call that passes a reference as an argument (one line or several) taints the callee's parameter at that position; the helper's condition is then outside a test and FAILs | `test_the_operating_system_passed_as_a_parameter_taints_the_callee` (also: the same helper called with a constant passes) | FM1-49 |
| A getter: `func hostOS() string { return runtime.GOOS }`, `if hostOS() == ...` | a function with no parameters whose body returns a reference is a getter; a call of it is a reference (also one returning a local alias) | `test_a_getter_returning_the_operating_system_is_a_reference` | FM1-48 |
| A URL in the same condition: `code_lines` cut each line at the first `//` | `strip_comments` removes `//` and `/* */` comments with a scan that copies string, raw string and rune literals whole | `test_a_double_slash_inside_a_string_does_not_cut_the_line` (URL, rune `'"'`, raw string, line and block comments) | FM1-50 |
| Minor: `exec.go` `names = append(names, e[3:])` mangled or dropped the second `-z` record of a staged rename | `porcelainPaths` parses the records; after an `R` or `C` status the next record is the original path alone and is named whole | `TestTreeHashRefusalNamesBothSidesOfARename` (a staged `git mv`, and the parser on a rename record) | FM1-51 |
| Docs: the Gates table lacked `cross-check` | a `cross-check` row in `docs/architecture.md` | `check-records` and markdownlint | none (docs) |

`package_aliases` became `package_facts`, which follows aliases, getters and tainted parameters to one fixed point.
Stated limits: a signature must open its parameter list on its `func` line, and a function literal's parameters are not
followed (the scan reads top-level functions).

**Dated deviation (2026-12-27): `FM1-46` re-anchored.** The plant's anchor named `package_aliases`, which pass 3
replaced; the first plant run reported it stale (50 of 51 caught). It now breaks the package-level alias loop in
`package_facts`; run alone with FM1-18 and FM1-43 to FM1-45: 5 of 5 caught. `FM1-51` was first written against code that did not exist; it
was corrected before the run.

**Dated deviation (2026-12-27): Windows run, first attempt.** `make test-scripts PYTHON=python` on the Windows laptop
failed once, in F45's `test_detached_driver_outlives_its_launcher_and_beats` ("the heartbeat did not refresh", plus
the temporary-directory cleanup `PermissionError` that follows it). No file of that test or of `mutate_run_shard.py` was
touched in this pass. The identical command, run once more, passed (151 tests, 253 s). The first failure is recorded
as a flake of that detach test on Windows, not explained; it is a follow-up for the pre-push host run.

**Gates (this macOS machine unless named):**

| Gate | Command | Result |
| :--- | :--- | :--- |
| scripts | `make test-scripts` through `run-heavy` | exit 0 (151 tests) |
| scripts, Windows | `make test-scripts PYTHON=python` through `run-on-host` on the Windows laptop | attempt 1 status 2 (the flake above); attempt 2 status 0 (151 tests) |
| package tests | `go test -count=1 ./internal/mutate` | exit 0 |
| lint, three operating systems | `golangci-lint run ./internal/mutate/...`, plain, `GOOS=windows`, `CGO_ENABLED=0 GOOS=linux` | exit 0 each |
| plants | `python3 scripts/plants.py --phase FM1` through `run-heavy`, then FM1-46 re-anchored | 51 plants: 50 caught and 1 stale; FM1-46 caught on the re-run |
| 32-bit cross-build | `make cross-check` | exit 0 |
| pre-add | `make pre-add-check` through `run-heavy` | status 0 (fmt, vet, lint, `cross-check`, tidy, module, the scripts' 151 tests, ci-steps, records, markdownlint); an earlier run failed markdownlint MD038 in the new MADR text, fixed and re-run |

**Exit.** No blocker; the three missed forms and the rename finding each fixed with a
test and a plant; plants FM1-01 to FM1-51 caught. Nothing staged or committed. The staging list is
`staging-fm1.txt` in the coordinator's scratch folder; pass 3 added no new path.
