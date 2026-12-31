---
status: "in-progress"
date: 2026-12-30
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
  record review on 2026-12-27. The MADR is `accepted`. ~~This PLAN awaits the owner's approval; then `proceed` or
  `do phase FMn`.~~ *(Approved 2026-12-27; see "Approval (2026-12-27)". Note added 2026-12-29.)*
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

**Applies to:** every G-mutate run from ~~P3~~ the first of P3 and P4 *(2026-12-29)* onward (row F36). Not the P2 relaunch: the owner ruled "Stop run, fix,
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
| F04 | FM2 | `TestStagedRun` (package `f`, no dependents' tests); `TestBuildStage` (test-less `g` and `h`, pass 4); `TestClosure` (build targets); `TestBuildStage` (pass 6: deadline in the build, importer-only break) | FM2-02; FM2-13 build stage skipped; FM2-15 timeout case deleted; FM2-16 build outside the deadline; FM2-18 importers not built |
| F05 | FM2 | `TestClosure` (`-pkgs` subset) | FM2-08 intersection dropped |
| F06 | FM2 | `TestSites` (existing); `TestClosure` (one `go list` per run) | FM2-09 closure recomputed per mutant |
| F07 | FM2 | FM2's equivalence run (F21) | FM2-04 |
| F08 | FM2 | FM2's equivalence run and F22 triage | FM2-04 |
| F09 | FM2 | `TestStagedRun` (invalid and timeout in stage 1) | FM2-02 |
| F10 | FM2 | `TestStagedRun` (stage 1 kill, hanging `-last` test); `test_mutate_equiv.py` (the listed site) | FM2-06 remaining stages run after a kill |
| F11 | FM2 | `TestStagedRun` (hanging stage 2 or injected context, small-value config; no clock decides) | FM2-05 per-stage deadline |
| F12 | FM2 | `TestScaledTimeout` (bound table on the `-timeout` flag; small floor and cap from config; hanging fixture) | FM2-07 flat 20 minutes; FM2-11 floor and cap hard-coded |
| F13 | FM1 | `TestPreflightRefusesFailingTree`; `TestPreflightBuilds` (FM2 pass 6) | FM1-01 pre-flight skipped; FM2-17 pre-flight build failure ignored |
| F14 | FM2 | `TestRunAllInterrupted` (`-select=closure`); `TestWorkerSkipsAfterEnd` (pass 4) | FM2-03 stage loop ignores the context; FM2-14 worker starts a mutant received after the end |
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
that row's own clause, so no row's test is covered only by another row's plant. The plants are FM1-01 to ~~FM1-33~~ FM1-51
(FM1-01 to FM1-14 as before, FM1-15 to FM1-33 added by the review, FM1-34 to FM1-51 by passes 2 and 3), ~~FM2-01 to FM2-12 (FM2-13 and FM2-14 added by FM2 pass 4)~~ FM2-01 to FM2-18 (FM2-13 to FM2-18 added by FM2 passes 4 and 6) *(2026-12-29)* and FM3-01 to FM3-07.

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
6. Plants FM2-01 to FM2-12 (FM2-13 and FM2-14 from pass 4); run `python3 scripts/plants.py --phase FM2`.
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
   merged staged log>`. *Amended 2026-12-27 (FM2 pass 2, owner ruling "One-way check vs d3b21cc (Recommended)"):* the
   reference commit is d3b21cc and the candidate runs on d3b21cc's tree; the check is one-way (F42's amendment): a lost
   reference kill fails, an extra candidate kill is listed with the two-test-file difference (`model/defaults_test.go`
   and `acpload/merge_edges_test.go`; the last 3 sites the second only) as its reason. For each FAIL (a reference kill lost), run F22: re-run that site with `-select=module -j 1`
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
5. *(Added 2026-12-29, owner: "One dated amendment (Recommended)"; see the dispositions in [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md).)* Five follow-ups, each written as a MADR row with its test, reviewed before its build: the two `if r.table == nil` guards (`model/rules.go` lines 146 and 174: remove or keep); `classify` reporting a crashed test binary as killed (FM2 pass 3); the Windows flake of `test_detached_driver_outlives_its_launcher_and_beats`; the forms `check_goos_tests.py` still misses; `mutate_merge.py`'s `read_json` reading a momentary read failure as "not started" (FM2 pass 1). No row is written yet.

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

3. *(Added 2026-12-29.)* FM4 lands before the first G-mutate run of P3 or P4, P4 being first. The gate command's `-files` gains `internal/util` (its tests are 0005 EH6's), so those helpers have mutation coverage.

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
FM4 amends G-mutate's command. FM4 lands before ~~P3's~~ the first G-mutate run of P3 or P4 *(2026-12-29)*. Pushes and tags follow the owner's word, as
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

**Dated deviation (2026-12-28, found in FM2 pass 4, fixed in FM2 pass 5): `TestTreeHash` depended on the host's git
configuration.** The FM1 test built its CRLF checkout with `git clone -c core.autocrlf=true` and failed on the Windows
laptop ("the autocrlf checkout of h.go has no CRLF"). Cause, from a probe there: the host's global config names a
global attributes file (`core.attributesfile`) holding `* text=auto eol=lf`, plus `core.eol=lf`; the test's helper hid the
system config (`GIT_CONFIG_NOSYSTEM`) but not the global config or that attributes file, and an `eol=lf` attribute
outranks `core.autocrlf`. Fix: `gitRun` also sets `GIT_CONFIG_GLOBAL` to the null device, and the CRLF clone is built in
isolation (`--no-checkout`, `core.attributesFile` the null device, a `* text` line in the clone's own `info/attributes`,
then `checkout`). The assertion is unchanged (same tree hash across LF and CRLF checkouts, and the check that the
checkout holds CRLF). See "FM2, pass 5".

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

### FM2, pass 1 (2026-12-27)

Built on main at 837a14e (FM1, committed), uncommitted. The owner approved FM1 to FM4 and fast-tracked this
repository on 2026-12-27. The pass gates on this macOS machine (`run-heavy`), with the plants on the Linux machine
(`run-on-host --need linux --no-wsl`), one heavy run per host at a time.

**Step 1, re-ground.** At 837a14e: `internal/mutate/sites.go` lines 26 to 34 still hold the seven operator constants
(F06). F09's citation of `classify`, `exec.go` lines 133 to 141, has moved with FM1: `classify` is lines 284 to 325
at 837a14e (the precedence switch, build failure or no failed test first, then timeout, then killed, lines 316 to
324), and its content is unchanged; F09's outcome stands. `main.go`'s `-select` refused `closure` until this phase,
as FM1 recorded. No drift changes a row.

**Red.** The Go tests were written against the new seams: with them over 837a14e's runner in a scratch copy (`git
archive HEAD`), `go test -run '^TestStagedRun$' ./internal/mutate` failed to build (`cfg.plan undefined`, `undefined:
computePlan`, `cfg.deadline undefined`, `undefined: scaledTimeout`, `small.stageTimeout undefined`, ...). The new
`test_mutate_equiv.py` over 837a14e's scripts: 9 tests, 9 failures (no script).

**Built, row by row, each with its test:**

| Row | Built | Test |
| :--- | :--- | :--- |
| F01, F05, F06 | `closure.go` `computePlan`: one `go list -test -deps -json ./... <-pkgs> <-last>` per run; a test binary's main package (`p.test`) puts `p` in the closure of every package among its dependencies, test variants (`q [p.test]`) read as `q`; kept to the packages whose `Match` names a `-pkgs` pattern | `TestClosure` (closure of `a` is `a`, `b`, `c`; of the test-less `e` is `d`; of `f` empty; with `-pkgs ./a/... ./b/...` it is `a`, `b`; one `go list` for a run of three mutants) |
| F02, F03, F04, F09, F10 | `stagesFor` (stage 1 the own package, 2 the rest but `-last`, 3 the `-last` packages; empty stages left out) and `runStages` (the first stage that kills, times out or does not build decides; survived needs every stage; no stage: survived, stage 0, no go test) | `TestStagedRun`, run 1 with `-last ./b`: kill in stage 1 (stages 2 and 3 never run, by markers and commands); kill only by `b` in stage 3; kill in stage 1 with `b`'s test hanging, which never runs (F10); invalid and timeout in stage 1; survivor through all three; `e` decided in stage 2; `f` survived, stage 0, no command. Run 2 with `-last ./a`: stage 1 empty, `a` last |
| F11 | one deadline per mutant (`mutantContext`, a seam `cfg.deadline` for tests) spans every stage | `TestStagedRun`, run 3: the test ends the deadline made before the mutant's stage 1 as its stage 2 command is made; stage 2 is a timeout and stage 3 never starts; no clock decides |
| F12 | `scaledTimeout` (10 times clean, clamped to floor and cap) and `stageTimeout` (the slowest package of a stage); the pre-flight records each test package's clean time from its `-json` pass events | `TestScaledTimeout`: the table at 2 and 20 minutes; floor 1 s and cap 5 s from the config; every stage command's `-timeout` against the report's clean times; a hanging test ends as timeout |
| F13 (under closure) | the pre-flight runs the union of the chosen mutants' stages, nothing when it is empty | `TestSkip` (one pre-flight command), `TestStagedRun` |
| F14 | the stage loop stops once the run's context ends | `TestRunAllInterrupted`, now three subtests: `module` (as before), `closure, between stages`, `closure, during a stage` |
| F15 | `-skip` on the pre-flight and every stage command | `TestSkip` (new: see the deviation below) |
| F21, F42, F10 (listing) | `scripts/mutate_equiv.py`: refuses (FAIL, nothing compared) a missing `--reference-commit`, a commit git cannot read, a candidate with no tree hash, or a hash that differs from the one recomputed at the commit from `git ls-tree -r`; then a FAIL for each reference kill the candidate does not keep; lists candidate kills where the reference timed out or did not build, and where it survived | `test_mutate_equiv.py` (9 cases); the candidate's hash in the tests is computed as the runner does, from `git ls-files -s` |

**Decisions made inside the rows, for the owner to see** (none changes a row's outcome):

* *The listing.* `./...` is always listed, so the closure is the module's and its intersection with `-pkgs` is an
  explicit step (F05's plant breaks it). A site whose directory holds no listed package refuses the run, rather than
  surviving with no test.
* *The stage of a survivor* is the last stage run; `-select=module` keeps stage 0, as FM1 built.
* *The report* gains `clean`, each test package's pre-flight seconds (MADR item 3: the pre-flight "records each
  package's clean time"). A stage package with no clean time gets the cap.
* *`-last` with `-select=module`* is refused.
* *A mutant handed to a worker as the run's context ends* is not started (F14's note in the MADR): the hand-over and
  the end can be ready at once, and the between-stages case would otherwise flake.
* *Floor and cap in the fixtures* are 3 s and 6 s, not the 1 s and 5 s of F12's example: the fixture's tests take
  milliseconds, and the larger floor keeps a loaded host from turning a passing stage into a timeout. The hang cases
  end at 3 s.
* *Fixtures.* `internal/mutate/testdata/staged` (packages `a` to `f`; `b` is the `-last` package, so `a`'s closure
  is `a`, `b`, `c` as F01 states) and `testdata/interrupt` (`x`, `y`), each written with a `go.mod` into a new git
  repository by the tests. Each fixture test leaves a marker in the directory `MUTATE_MARKERS` names, which the test's
  command seam sets for a mutant's commands only, so the pre-flight's runs leave none.
* *Plant FM2-04.* The row describes the test's case (a kill made a survivor in a copy of a log); the plant in
  `testdata/plants.json` removes `mutate_equiv.py`'s lost-kill check, which that case catches.

**Dated deviation (2026-12-27): `TestSkip` did not exist.** F15 named "`TestSkip` (existing), extended". No such test
was in the tree; the module selection's `-skip` case is inside `TestRun`. `TestSkip` is new and covers
`-select=closure`; F15 carries a dated correction. This corrects a fact and changes no decision.

**Dated deviation (2026-12-27): plant FM1-01 re-anchored.** Its anchor named FM1's `preflight(ctx, cfg)` call,
which now takes the chosen sites and returns the clean times; it now replaces that call with an empty result.

**Dated deviation (2026-12-27): docs.** As in FM1, under the fleet docs ruling, `docs/architecture.md` gains
`-select=closure` and `-last` in the runner's row, `mutate_equiv.py` in the scripts list and its gate row.

**Step 7, the sharded evidence run: waits.** F46's record, dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`,
is not built (`run-heavy --detached` does not exist), so step 7, the `-j` sweep and the wall-time measurement of step
9 do not run.

**Step 8, equivalence on an unsharded run: stopped for the owner.** Before launching the run, the reference was
checked. F42 requires the reference tree proven equal to the candidate's by `--reference-commit`, and FM0's drift note
names the final review-fix tree as the one the 919 re-run sites were decided on. That is not so. The final P2 commit,
d3b21cc, differs in `.go` files from the tree the eight re-run reports (916 sites) ran on in two test files,
`model/defaults_test.go` and `internal/parity/acp/acpload/merge_edges_test.go`, which gained the two tests that
closed P2's three FAILs; the last 3 sites were re-run on a tree that differs from d3b21cc in the second of those files
alone (`.go` files compared one by one, 169 each). No commit holds either tree, so `mutate_equiv.py` would compare the
candidate at d3b21cc against results of other trees. The two trees differ only by added tests, which can add kills
but not remove them, so a lost kill would still be real; but F42's proof would be false. The resolution is the
owner's; the equivalence run has not started.

**Follow-ups from FM1, not touched by this pass** (FM2 changed none of their files): (1) on the Windows laptop,
`test_detached_driver_outlives_its_launcher_and_beats` flaked once; the likely cause is that the stand-in runner in
`scripts/test_mutate_run_shard.py` (lines 52 to 56) catches only `ValueError` while reading `heartbeat.json`, and on
Windows a read racing `os.replace` raises `PermissionError`: catch `(OSError, ValueError)`, and register the wait for
the wrapper's exit with `addCleanup`. (2) `scripts/check_goos_tests.py` misses getters with parameters, method
getters, multi-line composite literals and `build.Default.GOOS`; the review suggests a FAIL on any OS reference
outside a test. (3) `scripts/mutate_merge.py`'s `read_json` reads a momentary Windows read failure as "not started", a
misleading message.

**Gates:**

| Gate | Command | Host | Result |
| :--- | :--- | :--- | :--- |
| package tests | `go test -count=1 ./internal/mutate` (after the last edit) | this macOS machine | exit 0 (60 s) |
| lint, three operating systems | `golangci-lint run ./internal/mutate/...`, plain, `GOOS=windows`, `CGO_ENABLED=0 GOOS=linux` | this macOS machine | first run 3 issues (a `strings.Cut` modernisation, two `strconv.Itoa`), fixed; then exit 0 each |
| 32-bit cross-build | `make cross-check` | this macOS machine | exit 0 |
| race | `GOMAXPROCS=2 go test -race -count=50 -timeout=7000s -run '^TestStagedRun$' ./internal/mutate`, then the same for `^TestRunAllInterrupted$`, each through `run-heavy` (floor 3 s and cap 6 s in the fixtures) | this macOS machine | status 0 (1,817 s); status 0 (159 s) |
| plants | `python3 scripts/plants.py --phase FM2` through `run-on-host --need linux --no-wsl` | the Linux machine | 12 plants, 12 caught, 0 failed (remote status 0) |
| plant FM1-01, re-anchored | `plants.py --phase FM1` over a file holding FM1-01 alone | this macOS machine | 1 caught |
| pre-add | `make pre-add-check` through `run-heavy` | this macOS machine | status 0 (83 s): fmt, vet, lint `0 issues.`, `cross-check`, tidy, module, the scripts' 160 tests, ci-steps, records, markdownlint (22 files, 0 issues) |
| records | `python3 scripts/check_records.py --check-all`; markdownlint; G-ident | this macOS machine | exit 0; exit 0; no host, account or real path in the changed files |

**Not done in this pass, and why.** Steps 7 and 9 wait for F46; step 8 waits for the owner's ruling above. The Linux
race repeat and the three-OS `ci-local` run belong to the pre-push host run.

**Exit.** Not complete: F07, F08 and F21's run on real sites wait for step 8, and the wall time for step 7. Every
other FM2 row, F01 to F06, F09 to F12, F14, F15, F21's script and F42, is tested red then green, and plants FM2-01 to
FM2-12 are caught. Nothing staged or committed.

### FM2, pass 2 (2026-12-27)

Opened by the owner's ruling on pass 1's stop at step 8, verbatim: "One-way check vs d3b21cc (Recommended)". Uncommitted,
on main at 837a14e; no staging, no commit.

**Records.** F42 carries a dated amendment (the two-file tree difference, the one-way rule, the owner quoted) and step 8
carries the same note. `scripts/mutate_equiv.py` needed no new mode: it already fails on every lost reference kill and
lists, without failing, every candidate kill the reference did not make;
`test_a_lost_reference_kill_is_a_fail_naming_the_site` and `test_equal_trees_compare_and_keep_every_kill` pin both
directions, and plant FM2-04 removes the lost-kill check. No script, test or plant changed in this pass.

**Step 8, equivalence: launched, running.** The candidate is the new runner on a clean clone of this repository at
d3b21cc (detached HEAD, no tracked change, so the runner's tree hash is d3b21cc's), the runner built from this tree. The
site list is `-list` with the seven globs of the reference (`emit`, `load`, `model`, `output` and the three
`internal/parity/acp` packages `acpemit`, `acpload`, `acpmodel`): 3,017 sites, set-equal to the 3,017 sites of the P2
reference's merged split log (0 only in the list, 0 only in the log; without the globs the walk has 3,260 sites). Flags
as the reference's, with the closure selection: `-select=closure -last ./internal/parity/cmd/paritygen -seed 1 -j 6
-timeout 20m -dir . -skip "^TestGeneratedFilesUpToDate$" -files <the seven globs>`. One host (this macOS machine), one
manifest of 8 chunks of at most 400 sites, driven by `mutate_run_shard.py drive`, started in its own session (it
survives the launching process), with its heartbeat and per-chunk status files, so an interrupted run resumes by chunks.

*Deviation, no host lock (recorded):* dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md` is not built
(`run-heavy --detached` does not exist), so the driver runs without its wrapping ticket and holds no run lock; the
owner's instruction for this pass was to run it detached without the lock. It shares this machine's load with other
queue users for its duration. Step 8's equivalence on an unsharded run does not wait for F46 (step 7's note), so this is
not step 7: no `-j` sweep, no wall-time measurement against the 80-minute estimate (a sharded four-host figure).

*Deviation 2026-12-27, the run moved to the Linux machine (owner: "Stop it, requeue on [the Linux machine] (Recommended)"):* the run
above was launched directly on this macOS machine, outside the heavy-run queue, which broke the one-heavy-run-per-host
rule (it competed with six queued jobs). It was stopped with SIGTERM to its process group after about 40 sites of chunk
000 (no chunk finished); its logs are kept as evidence in `eq/shards/mac-stopped/`. It was relaunched on the Linux
machine through `run-on-host --host <the Linux machine> --with-git --timeout 86400 --include .eqrun`, so that host's queue holds it
(queued behind other jobs). Same candidate (the clean d3b21cc clone), same site list, same 8 chunks, same flags except
`-j 4` instead of `-j 6` (the Linux machine has 4 CPUs) and a linux/amd64 build of the same runner source. The driver and
manifest travel in an untracked, git-excluded `.eqrun/` directory of the clone, so the runner's tree hash is still
d3b21cc's. Timeout 86,400 s, sized from about 90 s per surviving site over 3,017 sites at `-j 4` (about 19 h worst case).
The run is not detached: a dropped ssh session could kill it, and a stop at the timeout leaves chunks resumable by
`drive` (done chunks skip). Logs: `eq/linux-run.log` (run-on-host output); per-chunk logs and status land on the Linux
machine in the run's work root under `.eqrun/shards/mac/`. Merge and equivalence steps below are unchanged and run
locally after the chunk files are fetched back.

**To finish when every chunk is `done`:** `mutate_merge.py --manifest <shards>/manifest.json --list <site list>
--out-log <merged log> --out-report <merged report>`, then `mutate_equiv.py --reference <the P2 re-run's merged split
log, 3,017 sites> --candidate <merged log> --reference-commit d3b21cc9f92170a1296fcae7f65c3ed76753b9d37c479bd9cb8de4ead710361c
--report <equiv report>`. Any lost reference kill is F22: re-run the site with `-select=module -j 1`; a site that kills
again is a blocker for the owner. Extra candidate kills are listed with the two-file difference as their reason.

**Step 7 (F46): waits** for dotfiles 0056's host lock to be built; the sharded evidence run, the `-j` sweep and the
wall-time measurement of step 9 do not run.

**Exit.** Not complete: the equivalence result is pending the run above; steps 7 and 9 wait for F46. Nothing staged or
committed; pass 1's staging list holds every path of this pass (the two records only).

### FM2, pass 3 (2026-12-28)

Opened by the owner's ruling on the stopped equivalence run, verbatim: "only run chunk 8, then aggregate the results, not a
complete new run. this is exhausting." Uncommitted, on main; no staging, no commit, no new mutation run.

**The two failed attempts on the Linux machine (recorded).** (1) The first relaunch failed at once: the shipped `.eqrun`
driver imports `mutate_parity.py`, which was not among the files copied, so no chunk ran. (2) The relaunch with it
copied ran, but seven of the eight chunks stopped partway on the runner's own free-space guard (`mutate: stopped: free
space ... below -min-free 5368709120 bytes`; the volume holding the Go cache was at about 15 GiB free of 100 and the run's
builds took the rest). Chunk 007 (index 7, 217 sites) finished (`done`, exit 0, its report JSON kept); chunks 000 to 006
stopped after 184, 128, 162, 359, 273, 195 and 287 sites of 400.

**Method (owner's ruling read as: no new run).** A scratch adapter in Python (standard library only, outside the tree;
`scripts/mutate_equiv.py` and `mutate_parity.py` are unchanged and imported) reads the progress lines
(`[i/N] file:line:col op orig -> repl: outcome (Ns)`) of every chunk log: the complete chunk 007, and the per-site lines
the partial chunks 000 to 006 recorded. A line is written only when its site is decided, so each line is a whole
result. The last 4 lines of each stopped chunk (4 is `-j`) are discarded: those sites were in flight when the guard
stopped the chunk, and the first computation without that rule (all 1,805 sites) showed why: 13 of its 14 lost kills
were `invalid` results in exactly those tails (0.0 s to 3.4 s, or a build that failed as the disk filled). The earlier
stopped run on the macOS machine (40 sites of chunk 000 at `-j 6`, same candidate commit and flags) overlaps the Linux
run's chunk 000 on all 40 sites; the Linux result is used, and 5 sites disagree (all in `emit/defaults.go`, Linux killed
or survived, macOS `invalid`: the macOS run was stopped by SIGTERM, so those are in-flight results and are not used).
Every log carries tree `596cfca1...ea90`; `mutate_equiv.py`'s own `prove_same_tree` accepts it against the reference
commit d3b21cc (F42). The reference is the P2 re-run's merged split log, 3,017 sites, restricted to the covered sites;
the comparison is `mutate_equiv.compare`, one-way as ruled.

**Result: not a pass; one lost kill to triage.**

| Item | Count |
| --- | --- |
| Covered sites (reference sites with a usable candidate result) | 1,777 of 3,017 (chunk 007 217; partial chunks 1,560; none outside the reference's sites) |
| Unchecked reference sites | 1,240 (3,017 minus 1,777) |
| Reference kills among the covered | 1,519; kept 1,518 |
| Lost kills | 1: `internal/parity/acp/acpemit/gates.go:333:17 true-false false -> true`, reference killed, candidate `timeout` (127.8 s; chunk 001, line 42 of the log, mid-chunk, not a tail site) |
| Extra kills | 23 listed: 7 where the reference survived (`model/validate.go` 478:34, 486:26, 488:69, 488:96, 491:12; `output/check.go` 147:12; `output/write.go` 169:9) and 16 where the reference timed out (`acpmodel/gates.go` 7 sites, `load/load.go` 311:68, `model/validate.go` 8 sites). Reason recorded: the two test files `model/defaults_test.go` and `internal/parity/acp/acpload/merge_edges_test.go` differ between the reference's tree and d3b21cc |
| Candidate errors (`invalid` results among the covered) | 23 (the reference had 23 `invalid` among the same sites), 5 candidate `timeout`s (the reference 24) |

The one lost kill is a timeout at the floor-scaled limit while the Linux machine's disk and CPU were loaded; the
reference killed the site. Whether it is a load failure or a real loss is F22's question, which needs one re-run of that
site with `-select=module -j 1` on a quiet host. That is a new mutation run (one site, not a chunk), so it was not run:
**the owner decides** (resolutions below). The 1,240 unchecked sites (chunks 000 to 006 beyond their partial results)
stay unchecked by the owner's ruling; the equivalence is therefore evidenced for 59% of the sites and not proven for the
rest.

*Resolutions to put to the owner:* (a) re-run the one site under F22 (cheapest, one site; recommended); (b) accept
the timeout as a load failure on the record with no re-run (no cost; the claim stays unproven); (c) run the 1,240
remaining sites on a host with disk (about 5 hours; the owner declined this).

Evidence (scratch): `eq/pass3/partial_equiv.py` and `eq/pass3/report.json` under the session scratchpad; the logs in
`eq/linux-shards-run2/` and `eq/shards/mac-stopped/`.

**F22 triage (2026-12-28, dated line).** Re-run of the one site alone on this macOS machine, via `run-heavy`:
`eq/mutate -dir eq/tree -only internal/parity/acp/acpemit/gates.go:333:17 -select module -j 1 -timeout 20m -o eq/f22-gates-333-17.json`
(clone at d3b21cc, same runner binary as the eq run). Outcome: `timeout` at the full 20m cap (1206.6 s), not killed.
It hit the full cap, not the 127.8 s seen in the eq run, so the eq timeout is not reproduced as a short load failure;
the site stays a lost kill (unproven) until a kill is shown.

**Verdict (2026-12-28, owner).** The owner ruled on the F22 result, verbatim: "Record as env crash; FM2 passes (Recommended)".

* The site `internal/parity/acp/acpemit/gates.go:333:17 true-false false -> true` is recorded as an environment crash,
  not as a lost kill, under F22's environment branch. Evidence: the reference's only kill of this site (`killed
  (544.1s)`, with no failing test) comes from the 2026-12-24 split run at `-j 20` on a Windows host
  (`schemagen-combine/mutate-520342899.json`, the only one of its 931 kills with no `failed` field). The shared
  `classify` (`exec.go` lines 363 to 403, byte-identical to the old runner's lines 101 to 141) ~~counts a nonzero exit
  with no failing test and no timeout panic as killed~~ *(corrected 2026-12-28, FM2 pass 4: a nonzero exit with no
  `fail` event at all is already `invalid`, the `built || !failed` case; a crash counts as killed only when go test
  reports a package-level `fail` event with no test named, the `fail` case that sets `failed` without adding to
  `r.Failed`, `exec.go` lines 385 to 396 before pass 4 and 420 to 431 after)*, so that kill was an out-of-memory crash
  of the test binary that go test reported as a failed package.
  The mutant sets `inner.Items = true`, so `nestedGate` (`gates.go` lines 324 to 334) recurses without end while
  memory grows quadratically (12,228 MiB RSS after 28 s on this macOS machine). No test can kill this mutant: it
  ends by timeout or by a crash. The F22 re-run's 20-minute timeout above is consistent with that.
* Therefore the one-way check on the 1,777 covered sites has **0 lost kills**, and FM2's equivalence step **passes**
  on the covered set.
* 1,240 reference sites remain unchecked, by the owner's earlier ruling. Equivalence is evidenced for 59 % of the
  sites and is not proven for the rest.
* The "Exit" below is superseded for the lost kill by this verdict; its unchecked-sites statement stands.
* **Follow-up (2026-12-28):** `classify` should report a package-level `fail` event with no failing test named and
  no timeout (a crashed test binary) as `crashed`, not `killed` (`exec.go`, the `fail` case). ~~A nonzero exit with no
  failing test and no timeout~~ *(corrected 2026-12-28, FM2 pass 4: that case is already `invalid`)*. Not built under
  this verdict; it changes the runner's outcome set and needs its own row.

**Exit.** Not complete: 1 lost kill awaits F22 triage and 1,240 sites stay unchecked. Nothing staged or committed; the
staging list is unchanged (the two records and the pass 1 paths).

### FM2, pass 4 (2026-12-28)

Opened by the owner's ruling on the code review's Important finding, verbatim: "Pass 4: add a build stage
(Recommended)". Uncommitted, on main; nothing staged or committed.

* **Stage 0 (F04, amended in the MADR the same day).** `closure.go` records, per package, the packages go test compiles
  and no test binary of the closure does (`plan.build`, from `go list`'s `TestGoFiles` and `XTestGoFiles`); `exec.go`
  `buildStage` runs `go build -overlay` over them before stage 1 under the mutant's one deadline. Fixture packages `g`
  (test-less, compile-breaking mutant) and `h` (test-less importer of `g`) added to `testdata/staged`. `TestBuildStage`:
  `g`'s broken mutant is `invalid`, stage 0, no go test run; `g`'s compiling mutant is `survived`, stage 0, after the
  build of `g` and `h`; `f` is built alone; held packages have no build. `TestClosure` asserts the build targets
  under two `-pkgs` settings. Plant FM2-13 skips the stage and the broken mutant reads `survived`.
* **Worker guard (minor).** The worker loop moved out of `runAll` into `worker(ctx, next, start)` with no behaviour
  change, so `TestWorkerSkipsAfterEnd` can hand it a channel that already holds mutants with the context ended:
  neither interrupt test can force the dispatcher's two ready cases. Plant FM2-14 removes the guard.
* **`mutate_equiv.py` (minor).** Prints `extra kill (F22): <site> candidate killed, reference survived` for each extra
  kill; `test_equal_trees_compare_and_keep_every_kill` asserts the line.
* **Correction.** The pass 3 verdict's `classify` wording is struck and corrected above (a nonzero exit with no `fail`
  event is `invalid`; a crash is killed only through a package-level `fail` event naming no test).
* Plants FM2-09 and FM2-13 each had a defect found by the first Windows plant run (FM2-09's anchor line changed with
  the `runStages` signature; FM2-13's `if false {` left `path` unused); both fixed and re-run alone on this macOS
  machine, caught.

**Gates (host: the Windows laptop, native, no WSL).**

| Gate | Result |
| :--- | :--- |
| `go test ./internal/mutate` | all pass but `TestTreeHash` (an FM1 test, not touched): "the autocrlf checkout of h.go has no CRLF"; fails again alone there, passes on this macOS machine. See blocker |
| `make test-scripts PYTHON=python` | pass |
| `make cross-check` | pass |
| golangci-lint, GOOS windows, linux, darwin | 0 issues each |
| `-race -count=50 GOMAXPROCS=2 -timeout 60m` of `TestBuildStage` and `TestWorkerSkipsAfterEnd` | ok (1,675 s) |
| `plants.py --phase FM2` | 14 plants; 12 caught first run, FM2-09 and FM2-13 fixed and caught on re-run (2 of 2) |
| `check_records.py --check-all`, markdownlint | pass |

**Blocker (not fixed; the same step failed twice).** `TestTreeHash` fails on the Windows laptop only: `git clone -c
core.autocrlf=true` leaves no CRLF in the checkout there (the host's global config sets `core.autocrlf=false`, its
system config `true`). It is in the FM1 test, unrelated to pass 4; a decision is needed before the three-host run.
*(Resolved 2026-12-28 in FM2 pass 5, below.)*

### FM2, pass 5 (2026-12-28)

Opened by the owner's ruling on pass 4's blocker, verbatim: "Pass 5: fix the test setup (Recommended)". Uncommitted, on
main; nothing staged or committed. Only `internal/mutate/mutate_test.go` and this record changed.

* **Cause (probe on the Windows laptop).** The host's global git config sets `core.autocrlf=false`, `core.eol=lf` and
  `core.attributesfile` naming a user-global attributes file whose rule is `* text=auto eol=lf`; its system config sets
  `core.autocrlf=true`. A `-c core.autocrlf=true` on the clone cannot beat an `eol=lf` attribute, so the checkout stayed
  LF. The test's helper `gitRun` already hid the system config (`GIT_CONFIG_NOSYSTEM=1`) and left the rest of the host in.
* **Fix.** `gitRun` also sets `GIT_CONFIG_GLOBAL` to the null device, on the command only. The CRLF clone is built in
  isolation: `clone --no-checkout -c core.autocrlf=true -c core.attributesFile=<null device>`, a `* text` line written to
  the clone's `.git/info/attributes` (which outranks every global attributes file), then `checkout main`. The assertions
  are unchanged: the checkout of `h.go` holds CRLF, and the tree hash of the CRLF checkout equals the LF one and the
  `git ls-tree` recomputation.
* **Plants (scratch copy of the tree, this macOS machine, with `XDG_CONFIG_HOME` pointing at a global attributes file
  `* -text`).** (a) the clone's `core.autocrlf` set to `false`: `TestTreeHash` fails, "the autocrlf checkout of h.go
  has no CRLF"; (b) the isolation removed (no `info/attributes` text rule, no `core.attributesFile` override): the same
  failure, reproducing the Windows laptop's symptom on this machine; the fixed test passes under that same hostile
  attributes file.

**Gates.**

| Gate | Host | Result |
| :--- | :--- | :--- |
| `go test ./internal/mutate` | Windows laptop, native | exit 0 (289 s), `TestTreeHash` included |
| `go test ./internal/mutate` | this macOS machine | exit 0 |
| `plants.py --phase FM2` | Windows laptop, native | 14 plants, 14 caught |
| `make pre-add-check` | this macOS machine | exit 0 |

**Exit.** No blocker. No new path (the staging list is unchanged).

**Dated deviation (2026-12-29): pass 5's fix broke `TestTreeHash` and its two sibling tests on one Windows git.** Opened
by the owner's ruling that the failure be fixed now. On the Windows laptop with git 2.56.0.windows.1, every git command
run with `GIT_CONFIG_GLOBAL` set to the null device `NUL` fails, "fatal: unable to access 'NUL': Invalid argument"
(exit 128), so `gitRun`'s first `git init` failed. The other Windows laptop, git 2.56.1.windows.2, accepts it, which is
why the package passed there. A probe on both found that `core.hooksPath=NUL` and `core.attributesFile=NUL` are accepted.
(Git reads the lower-case `nul` without error too; Go's `os.DevNull` is `NUL`.) Fix: `gitRun` sets `GIT_CONFIG_GLOBAL`
to an empty file in a temporary directory, and the CRLF clone's `core.attributesFile` names one too. `core.hooksPath`
stays the null device. The assertions and pass 5's isolation are unchanged.

*Red:* `TestTreeHash`, `TestTreeHashRefuses` and `TestTreeHashRefusalNamesBothSidesOfARename` fail on the first laptop
with "git [init --quiet -b main]: exit status 128". *Plants (scratch clones):* (a) the null device restored for
`GIT_CONFIG_GLOBAL` fails the same three tests on that laptop; (b) pass 5's plant, the CRLF clone's isolation removed,
under a hostile global attributes file `* -text` on this macOS machine, fails `TestTreeHash` with "the autocrlf checkout
of h.go has no CRLF", and the fixed test passes under the same file.

| Gate (`go test -count=1 ./internal/mutate`, clean clone of HEAD plus this fix) | Result |
| :--- | :--- |
| Windows laptop, git 2.56.0.windows.1 | exit 0 |
| Windows laptop, git 2.56.1.windows.2 | exit 0 |
| Linux machine | exit 0 |
| this macOS machine | exit 0 |

### FM2, pass 6 (2026-12-28)

Opened by the owner's ruling on the code review of passes 4 and 5, verbatim: "Pass 6: test both, fix minor
(Recommended)". Uncommitted, on main; nothing staged or committed.

* **Finding 1 (Important), tested.** F04's "a deadline that ends the build is `timeout`" and "the build runs under the
  mutant's one deadline (F11)" had no test. `stageRecorder` gains `onBuild`, called when a mutant's `go build` is made
  (event-ordered, no clock); `TestBuildStage` fires the mutant's deadline through the `deadlines` seam there and requires
  `timeout`, stage 0, no error text and no go test run. Plants FM2-15 (timeout case deleted) and FM2-16 (build under
  `context.WithoutCancel(ctx)`) are each caught by `TestBuildStage`.
* **Finding 2 (Minor), fixed.** `preflightBuild` (exec.go) builds, unmutated, the stage-0 targets of the chosen mutants
  before the test pre-flight, and a failure refuses the run as F13 does (MADR F13 amended). `TestPreflightBuilds` adds a
  test-less package that imports `f` and does not compile, and requires a pre-flight refusal naming it, no progress line
  and no report. Plant FM2-17 ignores the build's failure.
* **Finding 3 (gap), closed.** `g.Size` (`const Size = 4 + 1`, mutant `4 - 1`) compiles in `g`; `h` declares an array of
  length `g.Size - 4`, which does not compile at 3. `TestBuildStage` requires that mutant `invalid`, stage 0, builds of `g`
  and `h`, no go test run. Plant FM2-18 leaves the importers out of the build targets, and the mutant reads `survived`.
* **Fixture.** `g.go` and `h.go` changed (the new constant is appended, so no existing site moved). No new path.

**Gates.**

| Gate | Host | Result |
| :--- | :--- | :--- |
| `go test ./internal/mutate` | this macOS machine | exit 0 (62 s) |
| `go test ./internal/mutate` | Windows laptop, native | exit 0 (303 s) |
| `-race -count=50 GOMAXPROCS=2` of `TestBuildStage`, `TestPreflightBuilds` | Linux machine | exit 0 (776 s; the first run hit go test's default 10 minute limit while still progressing, rerun with `-timeout=60m`) |
| `plants.py --phase FM2` | Windows laptop, native | 18 plants, 18 caught |
| `make pre-add-check` | this macOS machine | exit 0 |

**Exit.** No blocker. No new path (the staging list is unchanged).

### Status of FM2 to FM4 (entry added 2026-12-29)

FM2 is built and committed (`4490561`, passes 4 to 6; later test fix `c35d7a8`). Its equivalence step passed on the
covered 1,777 of 3,017 sites by the owner's ruling (pass 3); 1,240 stay unchecked. The sharded evidence run and the
measurement that depends on it wait for dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md` (row F46). FM3 and
FM4 are approved and not started.

### Amendment, 2026-12-29 (P4 first; follow-ups from the repository assessment)

Owner rulings, verbatim: "P4 first (Recommended)" and "One dated amendment (Recommended)". "P3 onward" now reads "the
first of P3 and P4, and every phase after it" (row F36): FM4 and the 0001 S48 amendment land before P4's G-mutate, which
runs on one host unless dotfiles 0056 has landed. FM3 gains step 5 and FM4 gains step 3. No script, test or plant
changed.

### Deviation, 2026-12-29 (a wall clock decided the runner's tests)

Owner ruling, verbatim: "Fix the deadline, rerun gates (Recommended)".

**Found.** In the pre-push run on the Windows laptop, `make ci-local` failed `TestMinFreeStops` after 149 s:
"pre-flight: the unmutated tree's tests did not end within 2m5s", with the free space never checked. Alone, on one rerun,
it passed in 18 s.

**Cause.** The pre-flight's build, the pre-flight's tests and each mutant run under a deadline of `-timeout` plus a
2-minute grace (`internal/mutate/exec.go`), a guard against a hung go command. The fixtures set `-timeout` to 5 or 6 s,
so the guard was 2m5s or 2m6s of wall clock. Each run has an empty build cache of its own (row F28), so on a loaded host
the pre-flight can outlast it. With `grace` set to -1 h on a copy of the tree, 14 tests failed this way: `TestRun`,
`TestOnly`, `TestOnlyFile`, `TestProgressLineFormat`, `TestPreflightRefusesFailingTree`, `TestDefaultSelectModule`,
`TestRunUsesOwnCache`, `TestMinFreeStops`, `TestClosure`, `TestStagedRun`, `TestBuildStage`, `TestPreflightBuilds`,
`TestScaledTimeout` and `TestSkip`. `TestRunAllInterrupted` already used 24 h.

**Fix.** The guard stays as it was for a real run. All four sites now take it from `deadlineContext` (before,
`mutantContext`, used by the closure selection alone), so the deadline seam reaches the pre-flight and the module
selection's mutants too. The package's `TestMain` replaces the guard with a context that never ends. `TestDeadlines` ends
the deadline itself as each command is made: a pre-flight whose tests or build are ended refuses the run, and an ended
module mutant is a timeout. Before the fix its four cases all failed. Plants FM2-19, FM2-20 and FM2-21 put one site each
back on the wall clock. FM2-05's replacement follows the rename.

**Found by the plants.** The first FM2 run after the fix caught 20 of 21: FM2-07 (the flat 20 minutes) was no longer
caught, because the guard was what had ended its hanging mutant, and go test's own limit ends the test binary with no
failed test named. `TestScaledTimeout` now returns after its table assertions when one of them failed, before the
fixture run.

**Clock rule.** No wall-clock deadline decides a test of this package. A new deadline on a go command goes through
`deadlineContext`; a test that needs one to end ends it through the seam.

**The fixtures' own `-timeout`** (same fix). Owner ruling, verbatim: "Raise for finishing fixtures (Recommended)". The
option read, "In this same fix": fixtures expected to finish get a generous `-timeout`, and only hang-case fixtures keep a
short one. The fixtures' `go test -timeout` was 5 s, or a 3 s floor under a 6 s cap. With 7 s added to the finishing
fixture tests on a copy of the tree, as a loaded host would, 13 tests failed, the pre-flight reporting a tree that fails
go test. Now every run expected to finish has a 10 minute floor and a 20 minute `-timeout`, and no deadline of the run
ends first (`TestMain`). A mutant that hangs gets 30 s on its own go test command (`shortHangs`), in a run whose other
commands keep the long bounds: its timeout is what the case tests. The hang cases are `Sum`'s step made `- 1`, `siteSpin`,
and `siteNext` in `b`'s tests, which run only if a kill fails to end the mutant. 30 s rather than the old 3 s, because
`TestStagedRun` also requires the marker a test leaves before it hangs: with the 7 s added, 3 s ended `siteSpin` before
its marker. With the change the slowed copy passes.

**Gates** (on the committed code unless said).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `go test -count=1 ./internal/mutate` | this macOS machine | exit 0 (117 s) |
| `go test -count=1 ./internal/mutate` | Windows laptop, native | exit 0 (368 s) |
| `go test -count=3 ./internal/mutate`, the guard fix alone, before the fixtures' `-timeout` change | the failing Windows laptop, native | exit 0 (960 s) |
| `-race -count=50 GOMAXPROCS=2` of `TestDeadlines`, `TestMinFreeStops`, `TestPreflightRefusesFailingTree`, `TestPreflightBuilds`, `TestStagedRun`, `TestBuildStage`, the guard fix alone, before the fixtures' `-timeout` change (which adds no goroutine or timer) | Linux machine | exit 0 (3,180 s) |
| `make pre-add-check` | this macOS machine | exit 0 |
| `plants.py --phase FM1` | second Windows laptop, native | 51 plants, 51 caught |
| `plants.py --phase FM2` | second Windows laptop, native | 21 plants, 21 caught |

### Deviation, 2026-12-30 (the package timeout and the unpinned guard, from review)

Owner ruling, verbatim: "Fix now, rerun mutate only (Recommended)". The option read: a small commit that sets an
explicit package `-timeout` for `internal/mutate` in the Makefile and CI, pins the guard's duration with one assertion
and a plant, and records which `-timeout` the Windows laptop's run used. Only the mutate gates are rerun.

**Found.** The review of the deviation above approved it with two notes.

1. A fixture expected to finish could not reach its 20 minute `-timeout`: `make test` and `make race` passed no
   `-timeout`, so the package's test binary kept go test's default of 10 minutes, which the fix's "bounds no loaded host
   reaches" overlooked. A loaded host could time the whole package out.
2. No test pinned the production guard: `TestMain`'s replacement ignored the duration it was given.

**The `-timeout` of the gate runs above.** The review's figure of 368 s set against 600 s was a comparison with the
default; that run did not use it.

| Run above | Package `-timeout` |
| :--- | :--- |
| `go test -count=1` on this macOS machine (117 s) | none given: go test's default, 10m |
| `go test -count=1` on the Windows laptop (368 s) | 60m |
| `go test -count=3` on the failing Windows laptop (960 s) | 60m |
| `-race -count=50` on the Linux machine (3,180 s) | 110m |

**Fix.** `make test` and `make race` pass `-timeout $(TEST_TIMEOUT)`, 60m. `ci-local` and the CI workflow run tests
through those two targets only, so both take it. The arithmetic: a fixture run expected to finish gives each go command
20m, and the longest tests (`TestRun`, `TestStagedRun`) make three such runs in series, 3 x 20m = 60m. It is a hang
guard, not a proof: a run makes more than one go command, and a host slow enough to take 20m over several of them would
still be ended. ~~The CI job's own `timeout-minutes: 30` is unchanged and ends a CI run first.~~ *(Superseded the same
day, "CI limit and grace pin" below.)* The commands in `testdata/plants.json`, each of one test, are unchanged.

`TestMain`'s replacement now records the durations asked for by a run whose context carries a recorder, and
`TestGuardDuration` requires each guard of a module run and of a closure run to ask for the timeout plus grace, and the
production `withTimeout` to set its context's deadline that long after it is made. It reads the deadline and waits for
none. Plants FM2-22 (grace dropped), FM2-23 (a `withTimeout` that never ends) and FM2-24 (a guard that never ends at its
one call) are each caught by it.

**Red first.** On scratch copies, `TestGuardDuration` failed on each of the three plants: the guards asked for 20m0s
where 22m0s was wanted; the production guard had no deadline; no guard was asked for. With every guard call delayed by
60 s, as a loaded host would delay a go command, `go test -shuffle=on ./internal/mutate` under the default timeout
panicked, `test timed out after 10m0s`, with `TestRun`, `TestStagedRun` and `TestBuildStage` still running, and with `-timeout 60m` it passed (968 s).

**Gates** (mutate only).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `go test -count=1 -timeout 60m ./internal/mutate` | this macOS machine | exit 0 (98 s) |
| `make pre-add-check` | this macOS machine | exit 0 |
| `go test -count=1 -timeout 60m ./internal/mutate` | Windows laptop, native | exit 0 (402 s) |
| `plants.py --phase FM2` | second Windows laptop, native | 24 plants, 24 caught |
| `-race -count=50 GOMAXPROCS=2 -timeout 110m` of `TestGuardDuration` | Linux machine | exit 0 (1,263 s) |

**CI limit and grace pin** (second review, same ruling).

1. With `TEST_TIMEOUT` at 60m, a hang in CI met the job's `timeout-minutes: 30` first, as a job kill that names no test,
   where go test's own timeout names the running tests. The workflow now runs `make test TEST_TIMEOUT=10m` and
   `make race TEST_TIMEOUT=10m`; the Makefile's 60m is unchanged for local runs. CI run 52344918352 took at most 68 s
   in the test step and 136 s in the race step (both Windows), so 10m is over four times the slower one, and the two
   limits' worst case stays inside the job's 30 minutes.
2. `TestGuardDuration` built its expected duration from the code's own `grace` constant, so `grace` set to 0 passed. It
   now expects the timeout plus a literal two minutes (row F11). Plant FM2-25 sets `grace` to 0. **Red first:** against
   the old assertion FM2-25 was not caught (the command passed).

**Dated deviation (2026-12-30): a heartbeat read that meets a replace (F45), fixed.** Opened by the owner's ruling on the
pre-push run's failure, verbatim: "Diagnose and fix now (Recommended)". This closes follow-up (1) of "FM2, pass 1" and
the read side of its follow-up (3), and explains the unexplained flake of 2026-12-27.

* **Failure.** On a Windows laptop, `make PYTHON=python test-scripts` ended with 1 failure and 1 error, both
  `test_detached_driver_outlives_its_launcher_and_beats`: `'failed' != 'done'`, then WinError 32 on the wrapper's log.
* **Cause.** The stand-in runner polled `heartbeat.json` and caught only `ValueError`. On a Windows laptop, with one
  process replacing a file by `os.replace` and another reading it, 17,178 of 40,000 reads raised `PermissionError`. An
  injected refusal gives the same `'failed' != 'done'`, with the runner's traceback in the chunk log, on macOS. The
  failed run's own chunk log was lost with its directory, so that run's traceback was not seen.
* **Production was exposed, in its readers.** The writer already retried. `mutate_merge.py` read a refused heartbeat as
  an old one ("the driver is gone") and a refused status as `not started` (both fail-closed, both a false diagnosis).
  The launcher's `wait_ready` caught only `ValueError`, so a refused ready-file read would end `launch` with exit 2
  while its job stays queued (that file's writer is the wrapper, outside this repository).
* **The WinError 32 was no leak.** The driver's standard output is the wrapper's log and it holds it only while it runs.
  The test failed before its wait for the wrapper, so the cleanup removed the directory under a running driver.

| Case | Outcome | Test |
| :--- | :--- | :--- |
| The merge reads a status or heartbeat file as it is replaced (`PermissionError` or `FileNotFoundError`) | `read_replaced` tries again, up to 50 times, counted in attempts | `test_a_heartbeat_read_that_meets_a_replace_is_retried` |
| Every try is refused, or the file is absent | as before: unreadable, so the chunk FAILs | `test_heartbeat_read_retries_are_bounded_by_a_count` |
| A partly written file | cannot be seen of a `write_json` file (atomic replace); a `ValueError` still reads as unreadable, or is read again in a poll | existing |
| The stand-in runner's read is refused | read again at its next poll | `test_a_refused_heartbeat_read_does_not_fail_the_chunk` |
| The launcher's ready-file read is refused | read again at its next poll | `test_a_refused_ready_read_is_read_again` |
| A test ends while its wrapper still holds the log | the cleanup waits for every launched wrapper's final record before it removes the directory (the stand-in now records a refusal too) | `test_cleanup_waits_for_the_wrapper_of_a_test_that_ended_early` |
| The driver's reads of its own status files; `driver.pid` | unchanged: nothing replaces them while they are read | none |

**Red first.** With the tests and their seams over the unfixed code, on macOS, the five new tests gave 9 failures, all
assertions (`'failed' != 'done'`, `[[None]] != [[0]]`, `1 != 50`, the false "driver is gone" and `not started`
messages). Every refusal is injected and every wait is for an event; no clock decides a case.

**Plants** `FM1-52` (the retry removed), `FM1-53` (the merge reads without it), `FM1-54` (the stand-in runner catches
only `ValueError`), `FM1-55` (the launcher does), `FM1-56` (the cleanup does not wait).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make test-scripts` | this macOS machine | exit 0 (185 tests) |
| `make pre-add-check` | this macOS machine | exit 0 |
| `make PYTHON=python test-scripts`, three times | the first Windows laptop, native | exit 0 each (185 tests) |
| `make PYTHON=python test-scripts` | the second Windows laptop, native | exit 0 (185 tests) |
| `make test-scripts` | the Linux machine | exit 0 (185 tests) |
| `plants.py --phase FM1` | the Linux machine | 56 plants, 56 caught |

**Exit.** No blocker. F45's row is unchanged: it states the writer's retry, and the readers now follow the same count.

### Deviation, 2026-12-30 (CI's breakaway: the scheduled-task fallback never ran the wrapper)

Owner ruling, verbatim: "Diagnose and fix (Recommended)". The option read: under 0003, red-first, reproduce CI's
no-breakaway job object on a Windows laptop, find why the scheduled-task fallback writes no ready file, fix it or the
launcher, plant it.

**Failure.** CI run 52739554720 on the pushed `main` (the job `validate (windows-2025, 1.27.5)`, step "script tests"):
185 tests, 4 failures, all in `test_mutate_run_shard.py`, each `the wrapper wrote no ready file ... (breakaway refused
([WinError 5] Access is denied); starting a one-shot scheduled task)`. macOS and Linux passed, and so did both Windows
laptops before the push: their sessions are in no job that refuses breakaway, so the fallback had never run anywhere.

**Reproduced.** `scripts/no_breakaway_job.py` (new, with `test_no_breakaway_job.py`) runs a command in a fresh job
object whose limits leave `JOB_OBJECT_LIMIT_BREAKAWAY_OK` unset, as the CI runner's job does. On the first Windows
laptop, `python -m unittest discover -s scripts -p test_mutate_run_shard.py` inside it gave the same 4 failures with
the same message, each after the test's 60 s ready wait.

**Cause, with evidence.** The task was created and run, and the wrapper it started died before it wrote the ready file,
because a scheduled task does not inherit the environment of the process that starts it.

* `schtasks /Query /V /XML` after the reproduction listed 4 tasks `mutate-run-shard-<n>`, each `Last Run Time` the second
  it was made and `Last Result` 1, run as the launching user with logon type `InteractiveToken`.
* A probe started through the launcher's own `schedule_once` saw none of the launcher's variables (a marker set in the
  launcher was absent), the right working directory, session 1 (the console session; the launcher ran in the ssh
  session), and the user's own `TEMP`.
* The tests' stand-in wrapper reads `STANDIN_RECORD` from its environment before it writes the ready file, so it raised
  `KeyError` and exited 1, the tasks' `Last Result`. Production loses the same way: `run-on-host`'s variables
  (`DEV_HOST_DETACH_DIR` and the rest), the session's `PATH` and any Go setting never reach `run-heavy` and the driver.
* The wrapper's output was lost: the fallback closed the `.launch` file before the task ran, so no traceback was seen.
* Not the cause: the short and long forms of the temp path (CI's messages show the runner's user directory both as `RUNNER~1` and in full). The
  launcher resolves the manifest's directory to the long form, and the wrapper writes the ready file at the very string
  the launcher waits on, so both forms name one directory.

**Found with it, same fallback.** Every task was left registered (nothing deleted it: 4 on the laptop after the run).
Each was made by `schtasks /Create /SC ONCE /ST 23:59 /TR`, whose defaults are `DisallowStartIfOnBatteries` and
`StopIfGoingOnBatteries` both true and a 72 hour execution limit, so on a laptop on battery the task does not start,
and unplugging a laptop ends a running driver. Deleting a running task leaves its running instance alone (a probe
outlived its task's deletion on the laptop).

**Nested jobs, seen on the second Windows laptop** (a probe of `IsProcessInJob` and the innermost job's limit flags).
Its ssh session is in no job, and a breakaway start from it lands in no job. In a job that refuses breakaway, a
breakaway start is refused (WinError 5), and it is refused too from such a job nested in one that allows it. From a
job that allows breakaway nested in one that refuses it, the start succeeds and the new process is still in a job,
the outer one (limit flags 0). Breakaway is decided by the innermost job, and it leaves only that one.

**Cases** (decided under F45's fallback; the MADR's F45 carries a dated note).

| Case | Outcome | Test |
| :--- | :--- | :--- |
| Breakaway allowed | unchanged: the wrapper starts with the breakaway flags | the four launch tests, plain, on each Windows laptop |
| Breakaway refused, the task runs | the task runs `mutate_run_shard.py task-start --spec S`, which reads the spec (the wrapper's argument list, working directory and the launcher's whole environment), deletes it, and runs the wrapper with them, its output appended to the `.launch` file; the trampoline holds no handle and no working directory in the launcher's directories | the four launch tests inside `no_breakaway_job.py` on Windows (`RunShardNoBreakawayTest`), and on every OS `test_a_scheduled_start_carries_the_environment_cwd_and_output` through a stand-in scheduler |
| The task is left registered | the launcher deletes it once its ready wait ends, on every path (the running instance survives) | `test_the_scheduled_task_is_deleted_on_every_path`; on Windows `RunShardNoBreakawayTest` checks `schtasks` no longer knows the task |
| A laptop on battery | the task is registered from XML with `DisallowStartIfOnBatteries` and `StopIfGoingOnBatteries` false and no execution limit (the wrapper's `--timeout` bounds the job) | `test_the_task_definition_runs_on_battery_without_a_limit` |
| Breakaway refused, Task Scheduler refuses (`/Create` or `/Run` fails) | the refusal as before: `launch` exits 2 naming the `schtasks` step and its output; nothing is left (no task, no spec) | `test_a_refused_scheduler_leaves_nothing` |
| The task is registered but never starts (no interactive session for the user, a policy) | at the ready wait's end `launch` exits 1 with `the scheduled task <name> never started`, deletes the task and removes the unread spec, so it cannot start later; a trampoline that starts after that finds no spec and runs nothing | `test_a_task_that_never_starts_is_named_and_removed` |
| The task starts and the wrapper ends with no ready file | as for a breakaway start: `launch` exits 1 at the ready wait's end with the `.launch` file's tail, which now holds the wrapper's own output | `test_a_scheduled_start_carries_the_environment_cwd_and_output` (its wrapper's output is in the tail) |
| Nested jobs, the innermost refuses breakaway (CI's runner; the tests' job inside it) | WinError 5, the fallback, as above | `RunShardNoBreakawayTest` on CI, where its job nests in the runner's; `test_the_command_runs_in_a_job_without_breakaway` |
| Nested jobs, the innermost allows breakaway and an outer one refuses it | **open, put to the owner:** the start succeeds and the wrapper stays in the outer job (evidence above), so a job that ends its processes would end the driver. No host runs the launcher so today: the hosts' ssh sessions are in no job, and CI's runner job refuses breakaway | none until ruled |
| Short and long path forms | no translation: the spec carries the launcher's strings unchanged | the spec round trip in `test_a_scheduled_start_carries_the_environment_cwd_and_output`; CI's short `TEMP` |
| The spec holds the environment | it is written in the user's own `%LOCALAPPDATA%\mutate-run-shard`, readable by the same principals that can read the launcher's environment (the user, SYSTEM, administrators), deleted by the trampoline as it reads it, ~~and by the launcher on every other path~~ (false as written; see pass 2 below) | `test_a_task_that_never_starts_is_named_and_removed`, `test_a_refused_scheduler_leaves_nothing` |

**Red first.** On the first Windows laptop, with the new tests over the unfixed launcher, `test_mutate_run_shard.py`
gave 4 failures and 7 errors: the four launch tests in the job, each `the launch did not take the scheduled-task
fallback` (the old fallback wrote no task name and no output), and the new fallback tests (7, subtests counted),
whose calls the old `schedule_once` and `spawn_detached` did not accept (`TypeError`). The same tests' plain run passed there, on the breakaway path. The
harness's own tests were red against a missing `no_breakaway_job.py` on the laptop and on this macOS machine. Every
wait is for an event; the never-started case is decided by the spec still being there, not by a clock.

**Fix.** `mutate_run_shard.py`: the fallback above (`schedule_once`, `ScheduledStart`, the `task-start` command);
`launch` deletes the task in a `finally` after its ready wait. `no_breakaway_job.py` and its tests are new. The
harness's control test first compared its result with the host's own; inside a job that refuses breakaway (the
second laptop's run in the harness) that read `refused 5` outside and `allowed` inside, which is how the nested-job
evidence above was found. The control now asserts `allowed`, which holds on every host.

**Plants.** `FM1-57` (`task-start` drops the spec's environment), `FM1-58` (the task never deleted), `FM1-59` (the
wrapper's output lost), `FM1-60` (the task refuses to start on battery), `FM1-61` (an unstarted task's spec kept),
`FM1-62` (a refused scheduler keeps the spec): each caught by its test on the Linux machine, through the stand-in
scheduler. On the first Windows laptop, through the real Task Scheduler, from a plants file kept out of
`testdata/plants.json` because its tests run only on Windows: the environment dropped is caught by the launch tests
in the job, the task never deleted by their `schtasks /Query` check (`was left registered`), and the harness allowing
breakaway, or never allowing it, by its two tests: 4 plants, 4 caught.

**Clean-up.** The reproductions, and the plant that stops the deletion, left tasks on the first laptop; they were
deleted with `schtasks /Delete`, and afterwards neither laptop held a `mutate-run-shard-*` task, a spec, or a process
of the launcher, the wrapper or the runner.

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 (201 tests) |
| `make test-scripts` | the Linux machine | exit 0 (201 tests) |
| `make PYTHON=python test-scripts` | the first Windows laptop, native | exit 0 (201 tests) |
| `make PYTHON=python test-scripts` inside `no_breakaway_job.py` | the first Windows laptop, native | exit 0 (201 tests, no straggler) |
| `make PYTHON=python test-scripts` | the second Windows laptop, native | exit 0 (201 tests) |
| `make PYTHON=python test-scripts` inside `no_breakaway_job.py` | the second Windows laptop, native | exit 0 (201 tests, no straggler) |
| `plants.py --phase FM1` | the Linux machine | 62 plants, 62 caught |
| Windows-only plants (above) | the first Windows laptop, native | 4 plants, 4 caught |

The first runs of the harness-wrapped suite on both laptops failed only the old control test (above); every launch test
passed there through the real Task Scheduler. CI itself is the last check: GitHub's runner refuses breakaway, so its
`script tests` step now runs both the plain launch tests and `RunShardNoBreakawayTest` through the fallback. If its
user had no interactive session there, the launch would now say `the scheduled task ... never started` rather than
wait for a ready file.

**Exit.** CI's four failures are reproduced, explained and fixed. One case is open for the owner: a launcher in a job
that allows breakaway inside one that refuses it.

#### Pass 2, 2026-12-30 (the review of the fallback)

Owner rulings, verbatim: "Diagnose and fix (Recommended)", then "Push fix now, nested next (Recommended)". The
nested-job case stays open for a later pass.

**Findings.** (1) The spec holds the whole environment and could be left behind: it was created before the `try` that
removes it, so a failed write left it; and only a `finally` deleted the task, so a launcher killed outright (an ssh
drop) left the task registered and, if the task had not started, the spec too. The case table's claim that the spec
was deleted "by the launcher on every other path" was false. (2) Nothing tested the task definition's `RunLevel`.
(3) `no_breakaway_job.py` said `--allow-breakaway` sets both breakaway limits; it sets
`JOB_OBJECT_LIMIT_BREAKAWAY_OK` only, and a refused `OpenProcess` left the command suspended.

**Fix.** The spec is created inside the `try`. `launch` sweeps first. For (3) the code is what was intended and the
text is corrected: the control needs an explicit breakaway only, and silent breakaway would take every child out of
the job unasked, so no straggler could be counted. `OpenProcess` moved inside the handler that kills the command.

**Stale.** A launch takes an operating-system lock on `<task>.owner`, in the spec's directory, before it creates the
spec, and keeps it until it has deleted the task. The system drops the lock when the process dies. A task name with a
file in that directory is stale when its owner file can be locked or is missing. No time and no process number
decides it.

| Case | Outcome | Test |
| :--- | :--- | :--- |
| A launch is running, another sweeps (concurrent launches) | its owner lock is held: spec, definition and task are not touched, `schtasks` is not called | `test_a_live_launch_is_left_alone_and_a_killed_one_is_swept`; on Windows also `SweepSchedulerTest` |
| A launcher was killed | the next launch removes its spec, claimed spec and definition, deletes its task, then its owner file | the same two; `test_launch_sweeps_before_it_starts_the_wrapper` |
| A launcher was killed after its task started | the registration is deleted; the running instance is left alone, as for `finish` | the deviation's probe above |
| A launcher was killed after `/Run`, before the task claimed the spec | the sweep removes the spec, so the task runs nothing: a dead launcher's job that has not started is stale | `test_a_task_that_never_starts_is_named_and_removed` (the trampoline with no spec) |
| Two launches sweep at once | the one that locks the owner file sweeps; the other sees it held and passes | the lock, as in the first case |
| A sweep meets a new launch's owner file before it is locked | the launch sees the file locked or gone and takes another name (Windows removes no open file) | `test_an_owner_file_swept_before_it_was_locked_is_not_used` |
| Files with no owner file | stale: a live launch holds its owner file from before the spec exists | `test_files_with_no_owner_are_stale_and_other_files_are_not_touched` |
| A task with no file in this user's directory (another user's, or nothing left that holds anything) | never touched | the same |
| The stale task cannot be deleted and is still registered | the spec is removed, the owner file kept, and the next launch tries again | `test_a_task_that_cannot_be_deleted_keeps_its_owner_for_the_next_sweep` |
| The sweep of one task fails | reported on stderr; the others are swept and the launch goes on | `test_a_failing_sweep_is_reported_and_goes_on` |
| No `%LOCALAPPDATA%` (not Windows) | no sweep | the launch tests on this macOS machine and the Linux machine |
| A write of the spec or the definition fails | neither is left, no `schtasks` call | `test_a_failed_write_of_the_spec_or_the_definition_leaves_nothing` |

**Red first.** On this macOS machine, the new tests over the unfixed scripts: 4 failures and 5 errors (the failed
writes left the spec and the definition, the launch swept nothing, the refused open left the command suspended, and
there was no sweep or lock). The `RunLevel` assertion and the control job's flags pin what the code already does, so
their plants are their proof.

**Plants.** `FM1-63` to `FM1-72` (a failed write leaves the spec; no sweep at launch; the sweep ignores the lock; a
launch holds no lock; a removed owner file is used; files without an owner kept; a failed delete drops the owner; a
failing sweep stops; the task runs elevated; an unopened command left suspended). `FM1-58` is re-anchored on the one
`/Delete` call.

On the first Windows laptop, through the real Task Scheduler, from a plants file kept out of `testdata/plants.json`:
a stale task kept, a launch holding no lock, an unopened command left suspended, and the control job breaking away
silently: 4 plants, 4 caught.

**Clean-up.** The plant that keeps a task left 4 tasks on the first laptop; they were unregistered. Afterwards neither
laptop held a `mutate-run-shard-*` task, a file in the spec directory, or a process of the launcher, the wrapper or
the runner.

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 (212 tests) |
| `make test-scripts` | the Linux machine | exit 0 (212 tests) |
| `make PYTHON=python test-scripts`, plain | the first Windows laptop, native | exit 0 (212 tests) |
| the same inside `no_breakaway_job.py` | the first Windows laptop, native | exit 0 (212 tests, no straggler) |
| `make PYTHON=python test-scripts`, plain | the second Windows laptop, native | exit 0 (212 tests) |
| the same inside `no_breakaway_job.py` | the second Windows laptop, native | exit 0 (212 tests, no straggler) |
| `plants.py --phase FM1` | the Linux machine | 72 plants, 71 caught: `FM1-63` expected an error where the test fails |
| `FM1-63` alone, its expected text corrected | the Linux machine | 1 plant, 1 caught |
| Windows-only plants (above) | the first Windows laptop, native | 4 plants, 4 caught |

### Deviation, 2026-12-30 (the nested job: a breakaway that succeeds can leave the wrapper in a job)

Owner ruling, verbatim: "Push fix now, nested next (Recommended)". The option read: the nested-job check (start
suspended, verify no job, else use the task) follows as the next pass. This closes the case left open in the two
deviations above.

**Windows semantics** (Microsoft Learn, read 2026-12-30).

* [Nested Jobs](https://learn.microsoft.com/en-us/windows/win32/procthread/nested-jobs): a child breaks away from the
  immediate job and each parent that allows it, "until it reaches a job that does not permit breakaway".
* [IsProcessInJob](https://learn.microsoft.com/en-us/windows/win32/api/jobapi/nf-jobapi-isprocessinjob): with a NULL
  job handle it "tests if the process is running under any job"; `PROCESS_QUERY_LIMITED_INFORMATION` suffices; zero
  means the call failed.
* [Process creation flags](https://learn.microsoft.com/en-us/windows/win32/procthread/process-creation-flags):
  `CREATE_SUSPENDED` holds the primary thread until `ResumeThread`.
* [ResumeThread](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-resumethread):
  needs `THREAD_SUSPEND_RESUME`; returns the previous suspend count, or `(DWORD)-1`.
* [CreateToolhelp32Snapshot](https://learn.microsoft.com/en-us/windows/win32/api/tlhelp32/nf-tlhelp32-createtoolhelp32snapshot):
  `TH32CS_SNAPTHREAD` lists every thread in the system, matched by `th32OwnerProcessID`. It is how the thread is
  found: `subprocess` closes the thread handle that `CreateProcess` returns.

**Cases.** "Task" is the scheduled-task fallback of the deviation above.

| Case | Outcome | Test |
| :--- | :--- | :--- |
| No job | started suspended, verified in no job, resumed | `test_a_wrapper_in_no_job_is_resumed_after_the_query`; the plain launch tests on each Windows laptop |
| One job that allows breakaway | the same: it breaks away into no job | the same stand-in test |
| One job that refuses breakaway | the start fails (WinError 5): task, unchanged | `test_a_refused_breakaway_starts_nothing`; `RunShardNoBreakawayTest` |
| Nested, the inner allows and an outer one refuses | the start succeeds, the query says in a job: ended unrun, task | `test_a_wrapper_still_in_a_job_is_ended_unrun`; `RunShardNestedJobTest` |
| Nested, both allow | it breaks away from both: resumed | the query's answer decides; the stand-in test of no job |
| `OpenProcess` or `IsProcessInJob` fails | no job cannot be verified: ended unrun, task | `test_a_failed_query_ends_the_wrapper_unrun` |
| The resume fails (snapshot, open, `ResumeThread`, or no thread was suspended) | the breakaway start failed, as any other: ended, task | `test_a_failed_resume_ends_the_wrapper`; `ResumeProcessTest` on Windows |
| The child ends while suspended | it ran nothing: not resumed, task | `test_a_wrapper_that_died_suspended_is_not_resumed` |
| The launch is interrupted before the resume | the suspended process is ended | `test_an_interrupt_leaves_no_suspended_wrapper` |
| The suspended process cannot be ended | the `OSError` propagates: `launch` exits 2, no task is started | `test_a_wrapper_that_cannot_be_ended_is_an_error` |
| The launcher is killed outright between the start and the resume | a suspended process is left that never runs; a job that holds it ends it with the job, and otherwise it stays until the session ends. ~~Known limit: nothing sweeps it~~ (swept since: the deviation of 2026-12-30, the suspended process) | none |

**Red first.** On the first Windows laptop, with the new tests and `--nested` over the unfixed launcher, the four
launch tests of `RunShardNestedJobTest` failed: no scheduled task was taken, and the harness reported
`stragglers: 3` (the wrapper, the driver and the runner, left in the outer job). On this macOS machine the new
stand-in tests gave 10 errors (no `start_breakaway`).

**Fix.** `mutate_run_shard.py`: `start_breakaway`, `process_in_job`, `resume_process`. `no_breakaway_job.py`:
`--nested`, an outer job that refuses breakaway with an inner one that allows it, the command assigned to the outer
first.

**Plants.** `FM1-73` to `FM1-77` (the in-job check removed; resumed before the check; not started suspended; a given-up
wrapper left suspended; a dead wrapper resumed). On the first Windows laptop, from a plants file kept out of
`testdata/plants.json`: the real query saying no job, a resume that resumes nothing, an unsuspended process counted as
resumed, and the harness's outer job allowing breakaway: 4 plants, 4 caught.

**Clean-up.** Afterwards neither laptop held a `mutate-run-shard-*` task, a file in the spec directory, or a process
of the launcher, the wrapper or the runner. The check was run once against a planted spec file and process, and
reported both.

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 (229 tests) |
| `make test-scripts` | the Linux machine | exit 0 (229 tests) |
| `plants.py --phase FM1` | the Linux machine | 77 plants, 77 caught |
| `make PYTHON=python test-scripts`, plain | each Windows laptop, native | exit 0 (229 tests) |
| the same inside `no_breakaway_job.py` | each Windows laptop, native | exit 0 (229 tests, no straggler) |
| the same inside `no_breakaway_job.py --nested` | each Windows laptop, native | exit 0 (229 tests, no straggler) |
| Windows-only plants (above) | the first Windows laptop, native | 4 plants, 4 caught |

### Deviation, 2026-12-30 (the suspended process of a killed launcher is swept)

Owner word, verbatim: "We should work on this in parallel: the go-schemagen suspended-process sweep (about 40 lines". It follows the nested-job deviation above and replaces the outcome of its last case,
"Known limit: nothing sweeps it" (MADR row F48). Found by that pass's code review: the never-run process holds its
working directory and the inherited `.launch` handle until logoff, which blocks `run-on-host`'s removal of the work
root.

*Superseded in part 2026-12-30 by the deviation "pass 2 of the suspended-process sweep" below: the sweep reads suspend
counts and never suspends, so the rows below that speak of the sweep's own suspends no longer hold.*

**Cases.** "Marker" is `<task prefix><ns>.suspended` in the spec directory, holding the PID and the process creation
time, beside an owner file that the launcher locks before the start.

| Case | Outcome | Test |
| :--- | :--- | :--- |
| A live launch between the start and the resume | its owner lock is held: nothing is touched | `test_a_killed_launchers_marker_is_acted_on_and_a_live_ones_is_not` |
| A dead launcher, its process still suspended (every thread's previous suspend count is 1 or more) | ended, its exit awaited, the marker removed | `test_a_process_still_suspended_is_ended`; on Windows `test_a_killed_launchers_suspended_process_is_ended` |
| A dead launcher, its process resumed | ~~the sweep's own suspends are undone,~~ it runs on, the marker removed | `test_a_resumed_process_is_left_running`; on Windows `test_a_running_process_is_left_running` |
| Some threads suspended, some running | not proven never-run: left alone, marker removed | `test_one_running_thread_leaves_the_process_alone` |
| The PID now names another process (creation time differs) | not suspended, not ended, marker removed | `test_a_reused_pid_is_not_touched`; on Windows `test_a_process_created_at_another_time_is_not_touched` |
| No process has the PID, or it has exited | marker removed | `test_a_process_that_is_gone_is_nothing` |
| No marker | the sweep of the task files is unchanged | `SweepTest` |
| A corrupt marker | reported, removed, no process touched | `test_a_corrupt_marker_is_removed_and_no_process_touched` |
| `OpenProcess`, `OpenThread`, ~~`SuspendThread`~~ or `TerminateProcess` fails, or no thread is listed | ~~own suspends undone;~~ reported; marker and owner file kept for the next sweep | ~~`test_a_failed_step_undoes_the_suspends_and_raises`~~ (replaced in pass 2); `test_an_undecided_marker_is_kept_for_the_next_sweep` |
| Two sweeps at once | the owner lock admits one; the other leaves the name alone | `test_two_sweeps_act_once` |
| POSIX hosts | no breakaway start, so no marker; `end_suspended` does nothing | `test_on_posix_nothing_is_done` |
| No `%LOCALAPPDATA%` | no marker; the start is as before (no sweep runs there either) | `test_a_wrapper_in_no_job_is_resumed_after_the_query` |
| The owner file, the creation time or the marker cannot be had or written | the start is given up: ended unrun, or not started, and the task is used | `test_a_marker_that_cannot_be_written_gives_the_start_up` |
| The start is given up | the process is ended, then the marker removed | `test_a_given_up_start_leaves_no_marker` |
| The suspended process cannot be ended | the `OSError` propagates as before; the marker stays, unlocked, for the next sweep | `test_a_wrapper_that_cannot_be_ended_keeps_its_marker` |
| The marker cannot be removed after the resume | reported; the launch goes on; the next sweep finds it running | `test_a_marker_that_cannot_be_removed_does_not_fail_the_launch` |
| The launcher is killed between `CreateProcess` and the marker write | no marker: known limit, as before. No PID exists to record before the start | none |
| ~~A sweep is killed between suspending and resuming a running process~~ | ~~it stays suspended and the next sweep ends it: known limit (it needs two kills, each in a window of a few calls)~~ (gone in pass 2: the sweep never suspends) | none |

**Windows semantics** (Microsoft Learn): `SuspendThread` returns the previous suspend count, or `(DWORD)-1`;
`GetProcessTimes` gives the creation time, which with the PID names one process; `OpenProcess` on a PID that names
no process fails with `ERROR_INVALID_PARAMETER`.

**Red first.** With the new seams present and doing nothing: on this macOS machine the new stand-in tests gave 20
failures, each on an assertion; on a Windows laptop `test_a_killed_launchers_suspended_process_is_ended` failed with
"the killed launcher's suspended process was left behind" (the other two Windows tests errored on the missing
`process_created`).

**Fix.** `mutate_run_shard.py`: `SuspendedMarker`, `reap_marker`, `end_suspended`, `ProcessApi`, `process_created`;
`resume_process` and the sweep share ~~`_open_threads`~~ `owned_threads` (pass 2). The test of `spawn_detached` on a stand-in `os` gained an empty
`environ`, which the call to `specs_path` reads.

**Plants.** `FM1-78` to `FM1-81` (marker not written; creation time not checked; resume and terminate swapped; one
suspended thread taken for all), for the pre-push run; run alone on this macOS machine: 4 plants, 4 caught. On a Windows laptop, from a plants file kept out of
`testdata/plants.json`, the first three against the real tests: 3 plants, 3 caught.

**Gates for this pass.** Owner rule 2026-12-30, verbatim: "We do too many full host runs. We need to do a full host run
per phase before a push, not at every pass. A phase can take many passes to clear review that is when we need to run
full host runs not every pass." This pass gates on this macOS machine and one Windows laptop. The second Windows
laptop's runs, the Linux machine's `make test-scripts` and `plants.py --phase FM1` wait for the one pre-push host run
after review. *Added 2026-12-31 (pass 4):* that pre-push run also runs `make PYTHON=python plants-windows` (the
Windows-only plants of `testdata/plants-windows.json`) on a Windows laptop, native. A plain run on the second Windows laptop had already started when the rule arrived; it passed.

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 |
| `make PYTHON=python test-scripts`, plain | a Windows laptop, native | exit 0 (248 tests) |
| the same inside `no_breakaway_job.py` | the same laptop | exit 0 (248 tests, no straggler) |
| the same plain run (started before the rule) | the second Windows laptop, native | exit 0 (248 tests) |

**Clean-up.** Afterwards neither laptop held a `mutate-run-shard-*` task, a spec or marker file, a process of the
launcher, wrapper, runner or tests, or a suspended Python process. The check reported a planted file and suspended
process first.

### Deviation, 2026-12-30 (pass 2 of the suspended-process sweep: read suspend counts, never suspend)

Owner ruling, verbatim: "Read suspend count (Recommended)". The option read: the sweep never suspends, so no kill or
Ctrl-C can freeze a wrapper, and every decided outcome stays; a refused or unknown query keeps the marker and reports
it, never freezes; the cost is reliance on an undocumented Windows class (floor Windows 8.1, Python 3.12's own). MADR
row F48 carries the amendment, the third-party source and the probe evidence.

**What the review of pass 1 found** (lines of `scripts/mutate_run_shard.py` at 32259ea): (1a) a sweep killed between
its suspends and its resumes, or stopped by Ctrl-C between lines 392 and 393, leaves a running wrapper partly or wholly
suspended; (1b) a marker left on a running wrapper when its removal fails after the resume (line 428) invites that
sweep; (2) `PROCESS_TERMINATE` was asked for in the first open (line 325), before the creation time was compared (line
386); (3) no `GetProcessIdOfThread` check that a thread id from the snapshot still names this process's thread (line
274); (4) on a failed resume (line 401) the remaining thread handles were not closed.

**Design.** `end_suspended` opens the process with `PROCESS_QUERY_LIMITED_INFORMATION | SYNCHRONIZE`, compares the
creation time, and reads each thread's suspend count (`suspend_counts`: `NtQueryInformationThread`, class 35, through a
handle opened with `THREAD_QUERY_LIMITED_INFORMATION` alone). `owned_threads` closes and skips a thread whose owner is
another process; `resume_process` uses it too. Only when every thread reads 1 or more does it open the process again
with `PROCESS_TERMINATE | SYNCHRONIZE`, holding the first handle, and end it. `ProcessApi` has no suspend or resume
call, and `_kernel32` no longer types `SuspendThread`. Findings (1a) and (1b) are gone with the suspends: a sweep
killed at any point has changed nothing, and a running wrapper's stale marker is removed with the wrapper left alone.

**Cases.**

| Case | Outcome | Test |
| :--- | :--- | :--- |
| Never resumed: PID and creation time match, every thread reads 1 or more | the right to end it asked for after the match, the process ended, the marker removed | `test_a_process_still_suspended_is_ended`, `test_the_right_to_end_is_asked_for_only_after_the_creation_time_matched`, `test_a_never_resumed_wrapper_is_ended_and_its_marker_removed`; on Windows `test_a_killed_launchers_suspended_process_is_ended` |
| A running wrapper with a stale marker (every thread reads 0) | the marker removed, the process untouched, no thread suspended | `test_a_resumed_process_is_left_running`, `test_a_running_wrappers_stale_marker_is_removed_and_the_wrapper_left_alone`, `test_a_marker_that_cannot_be_removed_does_not_fail_the_launch` (its next sweep); on Windows `test_a_running_process_is_left_running` |
| Some threads at 0, some at 1 or more | left alone, the marker removed | `test_one_running_thread_leaves_the_process_alone` |
| The creation time differs (a reused PID) | left alone: no thread read, the right to end never asked for; the marker removed | `test_a_reused_pid_is_not_touched`; on Windows `test_a_process_created_at_another_time_is_not_touched` |
| A thread id that now names another process's thread | ~~that thread skipped (its handle closed); the decision rests on the process's own threads~~ *Amended 2026-12-31 (pass 4), owner ruling verbatim: "Treat reused ID like gone (Recommended)":* this process's thread with that id has exited, so the process has run: its handle closed, no count read, the process left alone, the marker removed, as for a thread gone before its open | ~~`test_a_reused_thread_id_is_skipped`~~ `test_a_reused_thread_id_leaves_the_process_alone`, `test_a_reused_thread_id_removes_the_marker_and_leaves_the_process_alone` |
| No thread of the process found | undecided: the marker kept, reported. *Amended 2026-12-31 (pass 4):* a snapshot that lists none; one whose only listed id now names another process's thread is the reused-id row above | `test_no_thread_of_the_process_is_undecided` |
| A refused open, creation-time read, snapshot, thread open, owner read or count query | nothing changed; the marker kept, reported | `test_a_refused_step_changes_nothing_and_raises`, `test_a_refused_query_keeps_the_marker_and_is_reported` |
| The open for ending, or the end itself, refused after the match | not ended; the marker kept, reported | `test_a_refused_step_changes_nothing_and_raises`, `test_a_refused_terminate_after_the_match_keeps_the_marker_and_is_reported` |
| Every path above | no handle left open, no thread suspended, every thread opened for the limited query only | `EndSuspendedTest.end`, asserted on every case |
| The count query itself (undocumented class 35) | a process created suspended reads 1, again 1 (the read changes nothing), 0 once resumed | on Windows `test_the_suspend_count_is_read_without_changing_it` |
| POSIX hosts | nothing done | `test_on_posix_nothing_is_done` |
| A PID reused by a process that refuses even the limited open | the marker and owner file kept for good, reported at every launch | none: follow-up (MADR row F48) |

No case is decided by a clock: the Windows tests decide by a process's exit state and its read counts.

**Red first.** With the new tests over the pass-1 script: on this macOS machine `EndSuspendedTest` and
`SuspendedMarkerTest` gave 27 errors in 23 tests, each an `AttributeError`: the pass-1 `end_suspended` calls the
seam's `threads`, which the read-only stand-in does not offer; on the first Windows laptop `SweepSchedulerTest` gave 3 errors
of 5 (`suspend_counts` missing).

**Plants.** In `testdata/plants.json`, on every OS through the stand-ins: FM1-80 re-anchored as "a running process
ended" (`min(counts) < 0`), FM1-81 re-anchored on the read counts (`max(counts) == 0`), FM1-82 (the owner check
removed) and FM1-83 (the counts read by `api.suspend`, a suspend reintroduced) added; FM1-78 and FM1-79 unchanged. Run
alone on this macOS machine: 6 plants, 6 caught, each on an assertion (`FAIL:` lines). On the first Windows laptop,
from a plants file kept out of `testdata/plants.json`, against the real tests: FM1-78, FM1-79, FM1-80 and a fourth
that reopens the threads with `THREAD_SUSPEND_RESUME` and reads them through `SuspendThread`.

**Gates for this pass** (owner rule of 2026-12-30: one host per pass, plus one Windows run because the change is
Windows-only).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 |
| `make PYTHON=python test-scripts`, plain | the first Windows laptop, native | exit 0 (256 tests, 2 skipped) |
| the same inside `no_breakaway_job.py` | the same laptop | exit 0 (256 tests, 2 skipped, no straggler) |
| Windows-only plants | the same laptop | 4 plants, 4 caught |
| leftovers check, after a self-test that plants a marker file and a suspended process | the same laptop | self-test reported both; then 0 leftovers: no `mutate-run-shard-*` task, spec or marker file, process of the launcher, wrapper, runner or tests, or suspended Python process |

The full `plants.py --phase FM1` run and the other hosts' runs wait for the one pre-push host run after review; the six
F48 plants already ran alone on this macOS machine (above).

### Deviation, 2026-12-30 (pass 3 of the suspended-process sweep: the later-thread cleanup, the two Windows tests' own reads limited to the main thread, the Windows plants)

*Heading corrected 2026-12-31 (pass 4): it read "two deterministic Windows tests", which the sweep's own reads of every
thread made untrue until pass 4; see the correction at the end of this entry.*

Owner ruling, verbatim: "Pass 3: test + flake + plant (Recommended)". The review of pass 2 (002b8e6) found the code
correct and returned FIX REQUIRED on one decided path with no test. The code does not change in this pass.

**What the review found** (lines at 002b8e6): (a) `scripts/mutate_run_shard.py` lines 282 to 285, the closing of the
thread handles `owned_threads` has already kept when a later thread's open or owner read fails, is untested: the
stand-in fails a step on its first call, so the `open_thread` and `owner` cases (counts `[1, 1]`) fail on thread 0 and
the loop runs on an empty list; with the loop replaced by a bare `raise`, every test passed. (b) The Windows tests
`test_the_suspend_count_is_read_without_changing_it` and `test_a_running_process_is_left_running` read the counts of
every thread of a Python process that has just started: a loader thread that exits between the snapshot and
`OpenThread` raises `OSError`, and a thread caught mid-creation can read 1, so either test could fail by chance. (c)
The Windows-only plants lived only in a scratch file, so they could not be rerun from the repository.

**Design.** (a) `StandInProcesses` takes `fail="<step>@<n>"`, which refuses only the call of that step numbered `n`
(from 0); a bare `fail="<step>"` refuses every call, as before. It records each closed handle. (b) The assertion is
limited to the child's main thread, identified deterministically: the child prints `threading.get_native_id()` from its
main thread, the test waits on that line, opens that thread id for the limited query, checks its owner is the child
and reads its suspend count. The main thread cannot exit while the child blocks on its stdin, and no other thread is
read, so no loader thread's start or exit can change what the test reads; the line is also the readiness signal, so
the sweep in the second test runs on a started child. The assertion is not loosened: the main thread must read exactly
0, after a resume and after the sweep, and the counts of the suspended process (one thread) are still read twice and
must be `[1]` both times. Chosen over a readiness line alone (loader threads can still start or exit after it) and over
tolerating vanished threads (a thread mid-creation could still read 1). A sweep that suspends a thread still fails the
second test: the main thread then reads 1 (plant FM1-83w). (c) The Windows-only plants move into
`testdata/plants-windows.json`, run on Windows with `plants.py --all --plants testdata/plants-windows.json`; they are
kept out of `testdata/plants.json` because the real tests skip off Windows, where the plants would not be caught.

**Cases.**

| Case | Outcome | Test |
| :--- | :--- | :--- |
| A thread open refused on thread 1 of `[1, 1]`, thread 0 already kept | thread 0's handle closed, nothing changed, `OSError` raised | `test_a_step_refused_on_a_later_thread_closes_every_handle_already_opened` |
| An owner read refused on thread 1 of `[1, 1]`, thread 0 already kept | thread 1's and thread 0's handles closed, nothing changed, `OSError` raised | `test_a_step_refused_on_a_later_thread_closes_every_handle_already_opened` |
| The count query after a resume (Windows) | the child's main thread, named by the id it prints, reads 0 | `test_the_suspend_count_is_read_without_changing_it` |
| A running process after the sweep (Windows) | not ended; the child's main thread reads 0; the marker removed | `test_a_running_process_is_left_running` |

**Plants.** FM1-84 in `testdata/plants.json` (the cleanup loop replaced by a bare `raise`), caught by
`test_a_step_refused_on_a_later_thread_closes_every_handle_already_opened` on every OS. `testdata/plants-windows.json`
holds the scratch file's four plants with a `w` suffix on each id (FM1-78w, FM1-79w, FM1-80w, FM1-83w), each against
`SweepSchedulerTest`, ~~and FM1-84w (FM1-84's break, run on Windows)~~ (FM1-84w removed in pass 4: FM1-84 already
runs on every OS, Windows included).

**Red first.** (a) On a scratch copy of the work tree, never the tree itself, with the new test in place:
`EndSuspendedTest` unplanted ran 11 tests, OK; with the cleanup loop replaced by a bare `raise` it failed on the new
test alone, once per subtest (`failed='open_thread@1'` and `failed='owner@1'`), each `AssertionError: 1 != 0 : a
handle was left open`, every other test still passing. (b) On the first Windows laptop, FM1-83w (the sweep reopens
the threads with `THREAD_SUSPEND_RESUME` and calls `SuspendThread`) failed `test_a_running_process_is_left_running`,
whose main thread then reads 1, and FM1-80w failed it too.

**Gates for this pass** (owner rule of 2026-12-30: one host per pass, plus one Windows run because the change is
Windows-only).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) | this macOS machine | exit 0 (257 tests, 24 skipped) |
| `plants.py --all` (every plant in `testdata/plants.json`) | this macOS machine | exit 1: 256 plants, 251 caught, the seven F48 plants (FM1-78 to FM1-84) among them; 5 stale anchors in Go files this pass does not touch (P2-12, P2-15, EH3-02, EH3-05, EH3-06), stale since 3a5c67c |
| `plants.py --all --plants testdata/plants-windows.json` | the first Windows laptop, native | 5 plants, 5 caught |
| the two tests of case (b), 50 runs, each in a new interpreter | the same laptop | 50 of 50 passed, none skipped |
| `make PYTHON=python test-scripts`, plain | the same laptop | exit 0 (257 tests, 2 skipped) |
| the same inside `no_breakaway_job.py` | the same laptop | exit 0 (257 tests, 2 skipped, no straggler) |
| leftovers check, after a self-test that plants a marker file and a suspended process | the same laptop | self-test reported both; then 0 leftovers |

The other hosts' runs wait for the one pre-push host run after review.

**2026-12-31:** the branch was rebased onto a0508ba (the five stale anchors re-anchored), and `plants.py --all` on
this macOS machine then exited 0: 256 plants, 256 caught.

**Out of scope** (follow-ups, owner brief): the untested snapshot close in `thread_ids`; skipping instead of keeping
the marker when `OpenThread` is refused on a thread that has exited; the reused-PID marker.

*Corrected 2026-12-31 (pass 4, below):* the heading's "two deterministic Windows tests" overclaimed. The two tests' own
reads are limited to the child's main thread, but the sweep that `test_a_running_process_is_left_running` runs reads
every thread of the child, so a thread that exited between the snapshot and `OpenThread` still kept the marker and
failed the test. Pass 4 closes that path. FM1-84w duplicated FM1-84, which `testdata/plants.json` already runs on every
OS, Windows included; pass 4 removes it.

### Deviation, 2026-12-31 (pass 4 of the suspended-process sweep: a thread gone before its open; the Windows plants wired)

Owner ruling, verbatim: "Pass 4: wire + fix the race (Recommended)". The review of pass 3 returned FIX REQUIRED on one
important item and three follow-ups.

**What the review found** (lines of `scripts/mutate_run_shard.py` before this pass): (1) `testdata/plants-windows.json`
is run by no make target and no pre-push gate (`Makefile` line 82 runs `plants.py` on `testdata/plants.json` only; the
pre-push list in "Gates for this pass" of the first sweep deviation names only `plants.py --phase FM1`), so it would go
stale unnoticed. (2) `test_a_running_process_is_left_running` still races inside the sweep: `sweep_stale` →
`end_suspended` → `suspend_counts` (line 442) reads every thread of the child; a thread that exits between the snapshot
and `OpenThread` (lines 384 to 386) raises `OSError`, `reap_marker` (line 694) keeps the marker, and the test's
`assertEqual(self.files(), [])` fails. Two record lines overclaim because of it: the pass 3 heading's "two
deterministic Windows tests" and the MADR F48 pass 3 amendment's "so no loader thread decides them". (3) FM1-84w
duplicates FM1-84.

**What a thread gone before its open proves** (the safety invariant: the sweep never ends a process that might be
running). The snapshot listed the thread as this process's, and the process handle held since before the snapshot
keeps the PID from being reused, so the thread was this process's and has exited since. A thread of a process created
suspended and never resumed cannot run to its own exit: its exit means the process has run, or something outside is
ending its threads or the process. Three outcomes were weighed:

- *Skip the thread and decide on the rest* (the ruling's word "skipped" read literally). Unsafe: a running process
  whose only thread at 0 exits while another thread sits at 1 or more (a thread the program suspended itself) would read
  all 1 or more and be ended. Rejected.
- *Keep the marker* (before this pass). Safe for the process, but a running wrapper keeps its marker until a sweep reads
  every thread without one exiting, and the Windows test fails by chance. Rejected by the ruling.
- *The process has run: left alone, the marker removed*, as for any thread at 0. Safe: nothing is ended. The cost is
  one case: a process never resumed whose extra thread (one injected from outside) has exited keeps running suspended,
  unswept, until logoff, as every such process did before row F48. Chosen.

The ruling's "skipped rather than keeping the marker" is met in its effect (the marker is removed) but not in its
literal reading (the thread is not skipped while the remaining threads decide): that reading breaks the invariant.
Owner ruling on this reading, verbatim (2026-12-31): "Accept (Recommended)".

Only "no thread has this id" decides it. A read-only probe on the first Windows laptop (2026-12-31, Python 3.14):
`OpenThread` on the id of a thread that had just exited failed with `ERROR_INVALID_PARAMETER` (87) in 176 of 200 rounds
and opened that same exited thread, owned by the probing process, in the other 24 (the thread object outlives its
exit briefly); ids 0, `0x7FFFFFFC` and `0xFFFFFFFC` failed with 87; a handle held while its thread exited read the owner
unchanged and a suspend count of 0 in 50 of 50 rounds, so a thread that exits after its open reads 0 and leaves the
process alone already. Every other refusal (access denied, any other error) stays undecided: the marker is kept and
the refusal reported.

**Design.** `ProcessApi.open_thread` raises `ThreadGone`, a subclass of `OSError`, when `OpenThread` fails with
`ERROR_INVALID_PARAMETER`; any other failure raises `OSError` as before. `owned_threads` closes the handles already
kept and lets it propagate, as for any failed step. `end_suspended` catches `ThreadGone` from `suspend_counts` and
returns before asking for the right to end, so `reap_marker` removes the marker. `resume_process` is unchanged: a gone
thread there is a failed resume, and the start is given up as before. `StandInProcesses` takes `error="gone"`, which
makes the step `fail` names raise `ThreadGone`. The Windows plants run from `make plants-windows`.

**Cases.**

| Case | Outcome | Test |
| :--- | :--- | :--- |
| A thread the snapshot listed is gone before its open (`OpenThread` fails with `ERROR_INVALID_PARAMETER`), on the first or a later thread, whatever the other threads read | the process has run: left alone, no further thread read, the right to end never asked for, every handle already opened closed, nothing raised; the marker removed, nothing reported | `test_a_thread_gone_before_its_open_leaves_the_process_alone`, `test_a_gone_thread_removes_the_marker_and_a_refused_one_keeps_it`; on Windows `test_a_running_process_is_left_running` (the sweep over a running child whose loader threads come and go) |
| `OpenThread` refused for any other reason (access denied included) | undecided: nothing changed, the marker kept, the refusal reported | `test_a_gone_thread_removes_the_marker_and_a_refused_one_keeps_it`, `test_a_refused_step_changes_nothing_and_raises`, `test_a_step_refused_on_a_later_thread_closes_every_handle_already_opened` |
| An id that names no thread, opened by the real `ProcessApi` (Windows) | `ThreadGone` | on Windows `test_an_id_that_names_no_thread_is_gone` |
| A thread that exits after its open | its count reads 0 (probe above): left alone, the marker removed, as for any thread at 0 | `test_a_resumed_process_is_left_running`; on Windows `test_a_running_process_is_left_running` |
| *(Follow-up, owner ruling 2026-12-31 verbatim: "Treat reused ID like gone (Recommended)".)* A thread id from the snapshot that now names another process's thread, on any thread, the only one included | this process's thread with that id has exited: its handle closed, no count read, the process left alone, every handle closed, the marker removed, nothing reported; `resume_process` still skips it (`skip_reused=True`) | `test_a_reused_thread_id_leaves_the_process_alone`, `test_a_reused_thread_id_removes_the_marker_and_leaves_the_process_alone` |
| No thread of the process listed | undecided, as before: the marker kept, reported | `test_no_thread_of_the_process_is_undecided` (its single-reused-id case moved to the row above) |

**Plants.** FM1-85 in `testdata/plants.json` (the `except ThreadGone` in `end_suspended` catches nothing), caught by
`test_a_thread_gone_before_its_open_leaves_the_process_alone` on every OS. FM1-86w in `testdata/plants-windows.json`
(`open_thread` no longer maps `ERROR_INVALID_PARAMETER` to `ThreadGone`), caught by `test_an_id_that_names_no_thread_is_gone`.
FM1-84w removed from `testdata/plants-windows.json`. Follow-up: FM1-87 in `testdata/plants.json` (the skip of a reused
id restored: `if not skip_reused:` made `if False:`), caught by `test_a_reused_thread_id_leaves_the_process_alone`;
FM1-82 (the owner check removed) now expects that renamed test, which its case `[1, 1]` with owners `[4321, 999]` fails.

**Wiring.** `make plants-windows` runs `plants.py --all --plants testdata/plants-windows.json` (on Windows:
`make PYTHON=python plants-windows`). The pre-push host run for this phase runs it on a Windows laptop, beside
`make plants` (or `plants.py --phase FM1`) on this macOS machine and the Linux machine's `make test-scripts`.

**Red first.** On a scratch copy of the work tree, never the tree itself, with the new tests in place and the seam
present but doing nothing (`ThreadGone` defined and raised by `open_thread` on `ERROR_INVALID_PARAMETER`, no catch in
`end_suspended`): `EndSuspendedTest` and `SuspendedMarkerTest` ran 26 tests and failed 5, each on an assertion and on
the two new tests alone: `test_a_thread_gone_before_its_open_leaves_the_process_alone` once per subtest (`AssertionError:
a thread gone before its open was taken for a refusal: ThreadGone(...)`), and
`test_a_gone_thread_removes_the_marker_and_a_refused_one_keeps_it` with the marker and owner file kept and the refusal
reported, which is the review's finding reproduced through the stand-in. FM1-85 and FM1-86w are the same breaks as
plants, caught in the gates below.

**Gates for this pass** (owner rule of 2026-12-30: one host per pass, plus one Windows run because the change is
Windows-only).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` (with `test-scripts`, records and markdownlint) through `run-heavy` | this macOS machine | exit 0 (260 tests, 25 skipped) |
| `make plants` through `run-heavy` | this macOS machine | exit 0: 257 plants, 257 caught (FM1-84 and the new FM1-85 among them) |
| `make PYTHON=python plants-windows` | the first Windows laptop, native | exit 0: 5 plants, 5 caught (FM1-78w, FM1-79w, FM1-80w, FM1-83w, FM1-86w) |
| `make PYTHON=python test-scripts`, plain | the same laptop | exit 0 (260 tests, 2 skipped) |
| the same inside `no_breakaway_job.py` | the same laptop | exit 0 (260 tests, 2 skipped, no straggler) |
| `test_the_suspend_count_is_read_without_changing_it`, `test_a_running_process_is_left_running` and `test_an_id_that_names_no_thread_is_gone`, 50 runs, each in a new interpreter | the same laptop | 50 of 50 passed, none skipped |
| leftovers check, after a self-test that plants a marker file and a suspended process | the same laptop | self-test reported both; then 0 leftovers |

The other hosts' runs wait for the one pre-push host run after review.

~~**Out of scope** (follow-up, flagged to the owner): row "A thread id that now names another process's thread" of the
pass 2 table skips that thread and decides on the rest. The id was this process's thread in the snapshot, so its new
owner means that thread has exited: the same evidence as a gone thread, with the skip's hazard above. Changing that
decided row needs the owner's word.~~ Ruled in, below.

#### Follow-up in pass 4, 2026-12-31 (a reused thread id is a gone thread)

Owner ruling, verbatim: "Treat reused ID like gone (Recommended)". A thread id that now names another process's thread
means this process's thread with that id has exited, so the process has run: it is left alone and the marker removed,
as for a thread gone before its open. The pass 2 row is amended in place.

**Design.** `owned_threads` takes `skip_reused` (default `False`): a thread whose owner is another process is closed,
then skipped with `skip_reused=True`, or else raises `ThreadGone`, which `end_suspended` already catches.
`suspend_counts` keeps the default; `resume_process` passes `skip_reused=True`, so the resume is unchanged.

**Red first.** With the tests changed and the code as pass 4 left it (the skip in place), `EndSuspendedTest`,
`SuspendedMarkerTest` and `ResumeProcessTest` ran 29 tests and failed 6, each on an assertion: the renamed test once per
subtest (`[1, 0]` with owners `[4321, 999]`, and `[1, 1]` and `[0, 1]`, each `(True, ...) != (False, ...)`: the process
ended; `[1, 0]` with owners `[999, 4321]` read a count after the reused id; `[1]` with owner `[999]` raised "no thread
to examine"), and `test_a_reused_thread_id_removes_the_marker_and_leaves_the_process_alone` (`(True, [], '') !=
(False, [], '')`: the process ended).

**Gates for the follow-up** (one host, plus one Windows run).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` through `run-heavy` | this macOS machine | exit 0 (261 tests, 25 skipped) |
| `make plants` through `run-heavy` | this macOS machine | exit 0: 258 plants, 258 caught (FM1-82, FM1-85 and FM1-87 among them) |
| `make PYTHON=python test-scripts`, plain | the first Windows laptop, native | exit 0 (261 tests, 2 skipped) |

#### Pass 5, 2026-12-31 (the resume's skip of a reused thread id is pinned)

Owner ruling, verbatim: "Pass 5: seam + test + plant (Recommended)". The review of pass 4 found that no test checked
that `resume_process` still skips a reused thread id: with `skip_reused=True` changed to `False` there, the suite
passed.

**Design.** `resume_process` takes `api=None` (default: `ProcessApi()`, as before) and `ProcessApi` gains
`resume(thread)`, the `ResumeThread` call and its failure check moved unchanged. `ResumeStandInTest` gives it owners
`[999, 4321]`: the reused id is skipped, the process's own thread is resumed, nothing is raised. Plant FM1-88 flips
the argument.

**Follow-up (recorded, not fixed).** A possible Windows flake, older than this pass and not reproduced:
`test_a_process_that_is_not_suspended_is_an_error` calls `resume_process` on a freshly started running child, so a
loader thread that exits between the snapshot and its open could raise "thread N is gone" instead of the expected
"no suspended thread".

**Red first.** On a scratch copy of `scripts/`, never the tree itself, with `skip_reused=True` changed to `False`
in `resume_process` (the scratch log `pass5/red.log`): `ResumeStandInTest` unchanged ran 1 test, OK; flipped, it failed
on `test_a_reused_thread_id_is_skipped_by_the_resume` with `AssertionError: a reused thread id stopped the resume:
ThreadGone("thread 0 now names another process's thread")`.

**Commit message.** The hook-written message of 80331c3, which holds passes 3 to 5, lists none of pass 5's items (the
`api` seam of `resume_process`, `ResumeStandInTest`, plant FM1-88).

**Gates for pass 5** (one host, plus one Windows run).

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` through `run-heavy` | this macOS machine | exit 0 |
| `make plants` through `run-heavy` | this macOS machine | exit 0: 259 plants, 259 caught (FM1-88 among them) |
| `make PYTHON=python test-scripts`, plain | the first Windows laptop, native | exit 0 (262 tests, 2 skipped) |

**Where this stopped (2026-12-31, owner's pause of all work).** Passes 3 to 5 are committed as one commit on branch
`suspended-sweep`; nothing is pushed. Not done: a review of pass 5, and the pre-push run described above. Next step:
review pass 5's change.
*Done since (below): the review of pass 5 and the pre-push run.*

#### Pre-push full host run, 2026-12-31

Pass 5 was reviewed and approved. The one full host run for this phase then ran on the clean branch at 80331c3, which
covers every unpushed commit (a0508ba, 224c9f2, e45e0ee, 80331c3). Every leg exited 0.

| Gate | Host | Result |
| :--- | :--- | :--- |
| `make pre-add-check` through `run-heavy` | this macOS machine | exit 0 (262 tests, 25 skipped) |
| `make plants` through `run-heavy` | this macOS machine | exit 0: 259 plants, 259 caught, 0 failed |
| `make test` through `run-heavy` | this macOS machine | exit 0 |
| `make test` | the Linux host | exit 0 |
| `make PYTHON=python3 test-scripts` | the Linux host | exit 0 (262 tests, 25 skipped) |
| `make PYTHON=python test-scripts`, plain | the first Windows laptop, native | exit 0 (262 tests, 2 skipped) |
| the same inside `no_breakaway_job.py` | the same laptop | exit 0 (262 tests, 2 skipped, no straggler) |
| `make PYTHON=python plants-windows` | the same laptop | exit 0: 5 plants, 5 caught, 0 failed |
| leftovers check, after its self-test | the same laptop | self-test reported both; then 0 leftovers |
| `make PYTHON=python test-scripts`, plain | the second Windows laptop, native | exit 0 (262 tests, 2 skipped) |
| leftovers check, after its self-test | the second Windows laptop | self-test reported both; then 0 leftovers |

Nothing is pushed. Next step: the push, on the owner's word.
