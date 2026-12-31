---
status: "accepted"
date: 2026-12-30
decision-makers: owner
consulted: the P2 G-mutate run reports and logs, acp-go-sdk2's `cmd/generate/internal/mutate`
---
# Make G-mutate runs fast: staged test selection over each mutant's reverse test dependencies, sharded runs, and every FAIL confirmed by the reference method

## Context and Problem Statement

G-mutate is the mutation gate of
[0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md), decided by row S48 of
[0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md): "The split passes
when it kills every mutant the lift kills". S48 also fixes how both sides run: one dedicated host, the same seed, a
20-minute per-mutant timeout and the same `-j`. The gate runs once on the verbatim lift and once on the split. Then
`scripts/mutate_parity.py` maps the two runs' mutants site by site. P3 and every later phase run G-mutate again,
because each phase's gates include P2's.

The runner is `internal/mutate`, lifted from acp-go-sdk2's `cmd/generate/internal/mutate`. Its non-test files are
byte-identical to that copy; only `mutate_test.go` differs, rewritten in P2's review fix. For each mutant it runs
one `go test -overlay=<file> -count=1 -failfast -json -timeout=<t> [-skip=<re>] <pkgs>` (`internal/mutate/exec.go`
lines 83 to 87), with `-pkgs` defaulting to `./...` (`main.go` line 67). Each mutant therefore tests the whole module,
inside one deadline of the timeout plus a two-minute grace (`exec.go` lines 51 and 81). The overlay means the tree is
never written, and the build cache is the host's shared one. Today's G-mutate command is `go run ./internal/mutate
-seed 1 -j 20 -timeout 20m -dir . -skip "^TestGeneratedFilesUpToDate$" -files <globs>` on `<bench-host>` (the first
Windows laptop, 32 CPUs).

### What a run costs today (measured)

| Measure | Value | Source |
| :--- | :--- | :--- |
| Clean `go test -count=1 ./...`, `<bench-host>` | 99 s (P2 pass 3); 121 s elapsed (2026-12-26) | 0001 PLAN, "Phase P2, pass 3"; the Windows test log of the review fix |
| Clean time per package, `<bench-host>` | `paritygen` 116.1 s; `internal/mutate` 19.0 s; `output` 12.1 s; `acpemit` 9.3 s; `emit` 9.3 s; every other package under 1 s | the same log |
| Clean `paritygen`, other hosts | 26 to 27 s on this macOS machine (10 CPUs); 45 s on the Linux host (4 CPUs) | the review fix's macOS and Linux test logs |
| One mutant at `-j 20`, `<bench-host>`, full split run (2,128 progress lines) | killed: median 391 s, p90 694 s; survived: median 632 s; timeout: 22, at 1,204 to 1,242 s; invalid: median 3 s | the second full split run's log in `<scratch>/schemagen-combine/` (its file name carries the host alias) |
| One mutant at `-j 20`, the 917-site re-run (first 52) | killed: median 252 s; survived: median 548 s; all: median 276 s | `<scratch>/schemagen-p2-fix/mutate-rerun2.log` |
| Merged P2 split report, 2,929 mutants | killed 2,491; survived 370; timeout 38; invalid 30. Worker time 1,275,084 s (killed 78 %, survived 18 %, timeout 3.7 %), about 17.7 h at `-j 20` | `<scratch>/schemagen-combine/merged-split.json` |
| Throughput | about two mutants a minute; two runs (lift and split) about 32 h | 0001 PLAN, "P2, review fix pass" and pass 3 |
| Load artefacts | the 9 split timeouts, re-run alone, were killed in 62 to 134 s; one lift kill (`model/schema.go:282:39`) was a failure under load; P0's 2,848 kills all name `TestEngineBehaviour`, which passes unmutated | 0001 PLAN deviation entries of 2026-12-23 and 2026-12-26 |

Two properties of `go test` explain the numbers. `-failfast` is a flag of each test binary: it stops one package's
binary, but the go command still waits for every other package. So a mutant killed by `model`'s 0.3-second tests
still waits for `paritygen`'s 116 seconds, plus `internal/mutate`'s 19, whose tests cannot contain engine code. And
the go command runs up to `-p` test binaries at once, `-p` defaulting to the CPU count. At `-j 20`, twenty go
commands each run up to 32 binaries, and `paritygen` and `output` start nested go commands of their own. A survivor
then takes about 630 s against 99 to 121 s alone.

### Which tests kill (replayed from the P2 split report)

Each failed test name in the merged report was mapped to the package that declares it at the current tree. The tree
has 247 top-level test names and no name in two packages. P2's review fix moved some tests, so the split below is
approximate. "Closure" is the set of test packages whose test binary depends on the mutated package (next table).

| Kills (of 2,491) | First place a failing test sits |
| ---: | :--- |
| 1,636 (66 %) | the mutated package's own tests |
| 530 (21 %) | another package of the closure, not `paritygen` |
| 324 (13 %) | only `paritygen` (173 of them only `TestEngineBehaviour`) |
| 1 | no test name recorded (a package-level failure) |

Six kills also name `internal/mutate` tests (`TestRun`, `TestOnly`, `TestRunAllInterrupted`). Those binaries contain
no engine code, so they were failures under load, and every one of the six also had a failing test inside its
closure. No kill had failing tests only outside its closure.

### Reverse test-dependency closures (`go list -test -deps ./...` at the review-fix tree)

| Mutated package | Test packages whose binary contains it |
| :--- | :--- |
| `model` | `model`, `emit`, `output`, `acpemit`, `acpload`, `acpmodel`, `paritygen` (7 of 12) |
| `load` | those 7 and `load` |
| `emit` | `emit`, `output`, `acpemit`, `paritygen` |
| `output` | `output`, `paritygen` |
| `acpload` | `acpload`, `acpmodel`, `acpemit`, `paritygen` |
| `acpmodel` | `acpmodel`, `acpemit`, `paritygen` |
| `acpemit` | `acpemit`, `paritygen` |

`paritygen` sits in every closure, so selection alone does not remove the 116-second package. Stopping at the first
stage that kills does.

### What the gate can and cannot absorb

S48 compares two sides. The reference side (the lift, or any baseline whose kills the other side must keep) defines
what must be killed. The candidate side (the split) must match it. The direction of an error decides whether it
weakens the gate:

* a technique that can only *lose* candidate kills produces extra FAIL lines, never a false pass, and each FAIL can
  be re-run with the reference method;
* a technique that can lose *reference* kills weakens the gate, because fewer kills have to be kept;
* a technique that can *add* candidate kills the reference method would not report can hide a weakening.

The decision below keeps every technique on the first side of that line, or puts the case to the owner.

## Decision Drivers

* S48 must not weaken: every kill the lift makes must still be checked against a candidate result that the
  reference method would also give, or a stricter one.
* Future runs (P3 onward; *2026-12-29: from the first of P3 and P4*) should take minutes to about an hour, not 7 to 32 hours.
* The method must be exact by construction where possible. Where it is not, it must be checked against the
  reference method on real sites, and that check must have been seen to fail.
* The progress-log format must stay the same: `mutate_parity.py`, the allow file and the P2 history parse it.
* Fleet hosts differ by a factor of four on the dominant package. Spreading work must not make results depend on
  the host without saying so.
* Collecting, merging and carrying results are recurring work. That tooling belongs in `scripts/` with tests, not
  in a session's scratch directory.
* Token and host cost: no new reference runs where existing results answer the question.

## Considered Options

* Staged per-mutant test selection over the reverse test-dependency closure, cheapest first, stopping at the first kill
* Coverage-guided skipping of sites no test executes
* A shorter per-mutant timeout, scaled to clean test time
* Build-cache work: a per-run cache, pre-warmed, with the overlay kept
* Sharding across hosts as a standard step, with committed shard, merge and confirmation tools
* Incremental re-runs keyed by enclosing function (P2's `carry.py` method)
* Per-host concurrency calibration (`-j`)
* Narrower selection: the mutated package only, or the closure without `paritygen`, or `-short`
* Mutant schemata: every mutant compiled into one binary behind a runtime switch
* Keep today's method

## Decision Outcome

Chosen option: "Staged per-mutant test selection over the reverse test-dependency closure, cheapest first,
stopping at the first kill", combined with the build-cache work, sharding with committed tools, and per-host `-j`
calibration (the last two as row F26 rules), with every candidate FAIL confirmed by the reference method, because
this combination is exact by construction for the work it skips: a test binary outside the closure is the same
binary as for the unmutated tree. It removes the dominant cost, `paritygen` plus whole-module overload, from the
roughly 74 % of mutants that cheaper tests kill. The techniques that change S48's fixed method or carry results
forward were put to the owner and ruled on 2026-12-26 (see "Owner rulings"): a scaled timeout (F12), sharding over
four hosts (F26), carry by function and killing test (F30), a measured coverage skip (F31), reproduction of
paritygen-only kills (F32), and the one case where staging classifies a mutant differently from the reference
method (F10). Two lessons of the P2 run are rows too (F40, F41). Narrower selection, mutant schemata and today's
method are rejected.

The decided design:

1. **Selection.** `internal/mutate` gains `-select=closure`. The default stays `-select=module`, today's behaviour,
   so existing callers and the reference side are unchanged. Under `closure`, a mutant of package P is tested only
   by the test packages whose test binary (internal and external tests) depends on P. The closure is computed once
   per run from `go list -test -deps -json`, intersected with `-pkgs`.
2. **Stages.** Stage 1 is P's own tests. Stage 2 is the rest of the closure except the packages named by `-last`.
   Stage 3 is the closure's `-last` packages; G-mutate passes `-last ./internal/parity/cmd/paritygen`. The first
   stage whose go command reports a kill ends the mutant. A mutant survives only when every stage passes. One
   deadline (the timeout plus grace) spans all stages.
3. **Pre-flight.** Before any mutant, the tool runs the union of the closures unmutated, with the run's flags. It
   refuses to start (exit 1, no report) if that run fails, because a failing tree would credit every mutant with a
   kill. The run also records each package's clean time and pre-warms the cache.
4. **Cache and disk.** `GOCACHE` is a per-run directory under the work directory, warmed by the pre-flight and
   removed at the end. Before each mutant, free space on that volume is checked against `-min-free` (default 5 GiB).
   Below the floor the run stops like an interrupt: no report, exit non-zero. An earlier P2 attempt lost 421 results
   to a full disk, and a test that cannot write its temporary files fails, which would be a false kill.
5. **Identity and lists.** The log's first line becomes `mutate: method select=... last=... j=... timeout=...
   skip=... tree=<sha256 over the tracked files' paths and blob ids, F17> goos=... go=...`; `LINE_RE` ignores it. Each result also records its origin (F47) and `goos` (F44). The floor and cap are settings (F12). The JSON report gains the same `method` object and
   a per-mutant `stage` (0 when no stage ran). Progress lines are unchanged. `-list` prints the site list without
   running anything. `-only-file` reads sites from a file, replacing the 300-site chunks that Windows' command-line
   limit forced in P2.
6. **Committed tools** (Python 3.12, standard library, each with a `test_*.py` run by `make test-scripts`):
   * `scripts/mutate_shard.py` splits a `-list` site list into weighted `-only-file` shards and chunks, writes a
     manifest of them, and with `--redeal` re-deals a pulled host's sites over the remaining hosts (F23, F41);
   * `scripts/mutate_run_shard.py` runs all of one host's chunks, in order, inside one process that detaches itself
     on that host, holds a host lock, and writes a pid, a heartbeat and a status file per chunk (F40, F45);
   * `scripts/check_goos_tests.py` is the scan gate for GOOS conditions in `_test.go` files (F44);
   * `scripts/mutate_merge.py` merges shard reports into one complete log and report, refusing a tree or method
     mismatch, a missing or duplicated site, a missing chunk named in the manifest and an incomplete shard, and
     flagging a host whose invalid rate is anomalous (F25, F40, F41);
   * `scripts/mutate_equiv.py` compares a candidate run with a reference run of the same tree, with a FAIL for each
     reference kill the candidate lacks;
   * `scripts/mutate_parity.py` gains `--fail-sites FILE`, writing the split sites of every FAIL as an `-only-file`.
     It also FAILs on a lift log whose method line names anything but `select=module`.
7. **Confirmation.** Every split site that `mutate_parity.py` FAILs is re-run with `-select=module` and G-mutate's
   reference flags on the S48 host. The newest result decides, as P2's rulings did. The gate's verdict is
   `mutate_parity.py` over the merged log after confirmation.

### Expected speed-up (estimates; FM2 measures the real figure)

Serial seconds per mutant on `<bench-host>` with nothing else running: stage 1 about 5 s, stage 2 about 20 s, stage
3 about 120 s. These come from the clean per-package times plus build and link. The whole module takes 99 to 121 s.

| Mutants (P2 split, 2,929) | Reference method | Staged |
| :--- | ---: | ---: |
| 1,636 killed in stage 1 | 110 s each | 5 s |
| 530 killed in stage 2 | 110 s | 25 s |
| 325 killed in stage 3 | 110 s | 145 s |
| 370 survived | 110 s | 145 s |
| 30 invalid | about 3 s | about 3 s |
| Total, timeouts aside | about 322,000 s | about 122,000 s (2.6 times less work) |

At today's effective parallelism on `<bench-host>` (about 5), a staged split run there alone is about 6.7 h, against
about 17.7 h. The same work on this macOS machine is about 3 h (`paritygen` 27 s). With the candidate side sharded
over all four hosts (row F26, ruled), a full run is about 80 minutes. That is the sum of the four hosts' rates, the
Linux host's included, and timeouts are left aside. Survivors are 44 % of the staged work, so rows F30 and F31 cut a
phase's re-run further. P2's carry kept 2,098 of 3,015 sites, leaving about 25
minutes.

### Owner rulings

Recorded 2026-12-26, verbatim, each as the owner's answer to one question. The rows below carry the outcomes.

* **F26:** "Shard across 4 hosts (Recommended)". S48 is amended (in phase FM4) so the split run is sharded across
  four hosts with the committed merge tool; the reference lift run stays on one host.
* **F12:** "10x clean time, 2-20 min (Recommended)". The per-package timeout is 10 times the clean test time, at least
  2 minutes and at most 20. Every FAIL is re-checked at the flat 20 minutes.
* **F10:** "Count killed, list it (Recommended)". A stage kill counts as killed even if a later, unrun stage would
  have timed out; the report lists such sites.
* **F30:** "By function + killing-test check (Recommended)". A site's result is carried only if its enclosing function
  is unchanged and the tests that killed it are unchanged.
* **F31:** "Measure first, build if >=10% (Recommended)". FM0 measures the uncovered sites; the coverage skip is built
  only if it saves 10 % or more.
* **F32:** "Re-check paritygen-only kills (Recommended)". The kills that only `paritygen` made (about 325) are re-run,
  unloaded.

Two lessons of the P2 relaunch (2026-12-26) are recorded as rows F40 and F41:

* An ssh drop mid-run killed one Windows shard's second chunk; its first chunk survived. Sharded launches must
  survive dropped connections, and the merge tool must detect missing chunks (F40).
* One Windows host returned spurious `invalid` results (6 of 14) and was pulled, and its sites were re-dealt. The
  tool must flag a host whose invalid rate is anomalous, and the shard script must support re-dealing (F41).

**Owner rulings (2026-12-27, missing-case review).** The record review found 9 missing cases. The owner ruled on
each, verbatim:

* **Case 1, tree hash (F17, F42):** "Tracked files only (Recommended)". The hash covers the content of `git ls-files`
  and a dirty tracked tree is refused. `mutate_equiv.py` refuses a reference tree not proven equal, and records the
  commit of the P2 re-run.
* **Case 2, OS and Go version (F26, F43):** "Allow any OS, require same Go (Recommended)". `goos` is exempt from the
  method comparison, the Go version must match, and `mutate_shard.py` checks every host's Go version before launch.
* **Case 3, OS-gated tests (F44):** "List and re-check them (Recommended)". Each mutant records its `goos`;
  `mutate_parity.py` lists gated split kills made off Windows whose failing tests are OS-gated, and they are re-run
  on the Windows reference host. A scan gate FAILs on an unlisted GOOS condition in a `_test.go` file.
* **Case 4, detaching (F40, F45, F46):** "Driver detaches itself, holds a host lock (Recommended)". The driver
  detaches itself on each OS, runs in its own directory, takes a host lock that `run-heavy` honours, and writes a pid
  and heartbeat. The lock needs an available-dev-hosts record (F46).
* **Case 5, merge inputs that differ by design (F25, F47):** "Every result records its origin (Recommended)". Carried
  and re-run inputs enter only through named flags and are listed; `--redeal` writes a superseding manifest.
* **Case 6, floor and cap (F11, F12):** "Floor and cap become settings (Recommended)". Defaults 2 minutes and 20
  minutes; tests use small values; F11 uses a hanging stage or an injected context.
* **Case 7, F41 thresholds:** "≥3 invalids and >3x max(pooled, 1%) (Recommended)". With at least 5 results.
* **Case 8, plants (F05, F06, F15, F18, F19, F24, F26, F27, F41):** "One plant per row (Recommended)".
* **Case 9, carry detail (F30):** "Re-run on any test-side change (Recommended)".

**Status.** The missing-case record review has run (2026-12-27) and every case is ruled. The MADR is `accepted` with no
open row. ~~The PLAN stays `proposed`, awaiting the owner's approval.~~ *(The PLAN was approved later on 2026-12-27; note added 2026-12-29.)*

**Owner ruling on the tree hash (2026-12-27, after the FM1 code review).** The review found that pass 1's content hash
let an untracked directory run as `tree=none`, turned git errors into "no tree" silently, and could hash a symlink or a
CRLF checkout differently by operating system. Asked how the tree hash should work, the owner answered verbatim "Hash
git blob ids (Recommended)". Row F17 carries the amendment: sha256 over path and blob id from `git ls-files -s`; a
directory with no tracked file, or any git error, refuses the run with the real reason; no `tree=none`; shards ship
`.git`; the merge refuses an input without a tree hash.

**Owner rulings on the host-lock record (2026-12-27).** The record F46 waits for is dotfiles
`0056-MADR-host-lock-for-detached-heavy-jobs.md`. The owner ruled four of its rows, verbatim: HL01 "The queue's own run
lock (Recommended)"; HL14 "The detached wrapper (Recommended)"; HL15 "Skip it unless --host names it (Recommended)";
HL16 "run-on-host --detach hands it over (Recommended)". They amend rows F45 and F46 below (dated notes): the host
lock is the run lock held by a detached `run-heavy --detached` ticket whose child is the driver; the driver runs in the
work root `run-on-host --detach` hands over; the detached wrapper, not the driver, keeps the host awake; and
`pick-host` skips a host a detached job holds unless `--host` names it. Sharded runs still wait for that record to be
accepted and built (F46).

**FM0's drift (2026-12-27).** HEAD has 3,017 sites and the P2 re-run's reports hold 919 unique sites, where this record
said 3,015 and 917; the two extra sites are the final review-fix tree's (the 0001 PLAN's final P2 record). F21's and
F42's reference results are the final tree's 919 sites. No row's outcome changes.

### State table

| Row | Case | State | Outcome | Test or plant |
| :--- | :--- | :--- | :--- | :--- |
| F01 | Which packages test a mutant under `-select=closure` | decided | The test packages whose test binary, internal and external tests included, depends on the mutated package (`go list -test -deps`). A package outside that set builds the same binary as for the unmutated tree, so its result cannot change | `TestClosure` on a fixture module: `a`; `b` imports `a`; `c` imports `b` only in an external test; `d` unrelated. The closure of `a` is `a`, `b`, `c`. Plant FM2-01: the closure computed without `-test` drops `c`, and `TestClosure` and `TestStagedRun` fail |
| F02 | Stage order and stopping | decided | Stage 1 is the own package; stage 2 the rest of the closure less `-last`; stage 3 the `-last` packages in the closure. The first stage that kills ends the mutant, and the report's `stage` names it; survived needs every stage passing | `TestStagedRun`: a mutant killed by `a`'s own test is decided in stage 1, and the stage 2 and 3 tests never run (marker files absent); a mutant killed only by the `-last` package is decided in stage 3. Plant FM2-02: stop after stage 1 whatever its result, and the stage 3 kill is reported survived |
| F03 | The mutated package is named by `-last`, or has no tests of its own | decided | `-last` wins and stage 1 is empty; an empty stage is skipped | `TestStagedRun` case with `-last ./a` and a test-less package `e` |
| F04 | No test binary contains the mutated package | decided | survived, `stage` 0, no go test run. ~~The reference method would also report survived, because every binary it runs passes as it does unmutated~~ **Amended 2026-12-28 (FM2 pass 4, owner: "Pass 4: add a build stage (Recommended)"):** that claim was false for a mutant that breaks compilation. `go test ./...` also compiles a package in `-pkgs` that has no test files, so the reference method reports such a mutant `invalid`, while the closure holds only packages some test binary depends on and read it `survived`, stage 0. Stage 0 now runs `go build -overlay` (output discarded) over the packages go test compiles and no test binary of the closure does: the mutated package itself when it is in `-pkgs` and no test binary holds it, and every package in `-pkgs` with no test files that imports it. The build runs before stage 1 under the mutant's one deadline (F11). A build failure is `invalid`, stage 0, with the build's output; a deadline that ends it is `timeout`; a build that passes goes on to the stages, or, with none, to `survived`, stage 0. A package a test binary holds needs no build of its own: its binary does not build with it broken, and the stage that runs it reports `invalid`. Cost: one `go build` of the test-less packages per mutant that has any, none for a mutant whose package is held and has no test-less importer | `TestStagedRun` case: package `f` with no dependents' tests; `TestBuildStage` on the fixture's test-less `g` (a mutant that breaks its compilation is `invalid`, stage 0, no go test run; one that compiles is `survived`, stage 0, after the build of `g` and its test-less importer `h`; held packages have no build); `TestClosure` asserts the build targets. Plant FM2-13: the stage skipped, and the broken mutant reads `survived`. **Pass 6 (2026-12-28, owner: "Pass 6: test both, fix minor (Recommended)"):** no outcome text changes; the two claims it makes are now tested. `TestBuildStage` ends the mutant's deadline through the deadline seam as its `go build` is made (event-ordered, no clock) and requires `timeout`, stage 0, no error text, no go test run; a mutant of `g.Size` that compiles in `g` and breaks only its importer `h` is `invalid`, stage 0, found through the outcome. Plants FM2-15 (the timeout case deleted), FM2-16 (the build under a context the deadline does not cancel) and FM2-18 (the importers left out of the build targets) |
| F05 | `-pkgs` narrower than `./...` | decided | The closure is intersected with the packages `-pkgs` names | `TestClosure` case with `-pkgs ./a/... ./b/...`. Plant FM2-08: the intersection dropped, and the case reports `c`, which `-pkgs` excludes |
| F06 | Can a mutant change the import graph? | decided | No. The operators (`sites.go` lines 26 to 34) swap tokens and identifiers or add the standard `errors` import, so the closure is computed once per run | `TestSites` (existing) pins the operator set; `TestClosure` asserts one `go list` call per run through the test seam. Plant FM2-09: the closure recomputed for each mutant, and the call-count assertion fails |
| F07 | Tests that read sources from disk, or start nested go commands | decided | The same outcome under both methods. The overlay reaches only the mutant's own go command, so `os.ReadFile` and nested commands see the unmutated file either way. `TestEngineBehaviour`'s nested `go test` builds generated code, and its runtime files come from `testdata/sdk`; `output.Check` builds generated code | pinned by F21's equivalence check on real sites |
| F08 | The P2 kills credited only outside the closure | decided | None exist. The 6 kills naming `internal/mutate` tests each had an in-closure killer; those binaries cannot contain engine code, so their failures were load failures, which closure selection removes | F21's check reports any reference kill lost; F22 triages it |
| F09 | A stage ends invalid (build failure) or timeout before any kill | decided | The mutant takes that outcome, and later stages do not run. The reference method gives the same: `classify` makes any build failure invalid and any timeout a timeout (`exec.go` lines 133 to 141) | `TestStagedRun`: a mutant that does not compile is invalid in stage 1; a hanging own-package test is a timeout in stage 1 |
| F10 | A stage kills, and a later stage that never runs would have timed out or failed to build | decided | **Owner ruling 2026-12-26:** count it killed. The reference method reports timeout or invalid (`classify` puts both ahead of a kill) and staging reports killed, because a test failed with no timeout panic. The merge and equivalence summaries list every site whose candidate outcome is killed and whose reference outcome (where one exists) is timeout or invalid. Cost: none at run time; it can turn a reference-method FAIL into a pass only where a split test really fails | `TestStagedRun` case with a kill in stage 1 and a hanging `-last` test: the mutant is killed, stage 1, and the hanging test never runs; `test_mutate_equiv.py` case: a candidate kill against a reference timeout is listed in the summary. Plant FM2-06: after a stage kill, run the remaining stages to classify, and the hanging-stage case reports timeout |
| F11 | The deadline across stages | decided | One context of the timeout plus grace per mutant spans every stage; `-timeout` reaches each test binary as today. **Owner ruling 2026-12-27 (case 6):** no wall clock decides the test | `TestStagedRun`: a stage 2 whose test hangs (a fixture test that blocks until its `-timeout` panics) under the small-value config, or a context the test cancels through an injected seam, uses up the deadline and gives a timeout, and stage 3 does not start. Plant FM2-05 (per-stage deadline) |
| F12 | Timeout length | decided | **Owner ruling 2026-12-26:** for each stage's go command, the timeout is 10 times the clean time of the packages it tests (from the pre-flight, on the same host), at least 2 minutes and at most 20 minutes. `go test` takes one `-timeout` per command, so a stage with several packages gets the largest of their bounds. Every FAIL whose split outcome is timeout is re-checked at the flat 20 minutes (F24). Amends S48's fixed 20 minutes (FM4). Cost: a kill slower than the bound becomes a timeout, which the F24 confirmation re-runs. Even at `-j 20` overload P2's slowest kills took 9.8 times (split) and 10.9 times (lift remainder) the 110-second clean time; a true hang on a fast host holds a slot about 5 minutes, not 22 | `TestScaledTimeout`: a table of clean times gives the bound (below 2 minutes gives 2, above 20 gives 20, between gives 10 times), asserted on the `-timeout` flag handed to the stage's go command through the test seam; a fixture package with a hanging test ends as timeout. No wall-clock deadline decides. Plant FM2-07: the flat 20 minutes used, and the table case fails. **Owner ruling 2026-12-27 (case 6):** the floor and the cap are config fields, `floor` (flag `-timeout-floor`, default 2m) and `cap` (the existing `-timeout` flag, default 20m); the bound is 10 times the clean time clamped to `[floor, cap]`. Tests set small values (for example floor 1s, cap 5s) so the `-race -count=50` repeats of `TestStagedRun` fit run-heavy's 7,200 s cap. `TestScaledTimeout` adds a case with a small floor and cap read from the config. Plant FM2-11: the floor and cap constants hard-coded and the config ignored, and the small-value case fails |
| F13 | Pre-flight on an unmutated tree that fails | decided | The run refuses before any mutant: exit 1, no report, the failing packages named. **Amended 2026-12-28 (FM2 pass 6, owner: "Pass 6: test both, fix minor (Recommended)"):** under `-select=closure` the pre-flight also builds, unmutated, the packages stage 0 builds for the chosen mutants (F04), which no test package's run compiles; a failure refuses the run the same way, naming the packages, so a test-less package already broken never reads as every importing mutant `invalid` | `TestPreflightRefusesFailingTree`; `TestPreflightBuilds` (a test-less package, broken before mutation, importing the mutated package). Plant FM1-01: the pre-flight skipped, and the fixture reports every mutant killed. Plant FM2-17: the build's failure ignored |
| F14 | Interrupt or SIGTERM during a staged mutant | decided | As D11 today: the running stage's go command ends, no other stage or mutant starts, the temporary files go, and no report is written | `TestRunAllInterrupted`, extended to `-select=closure` (event waits, as P2's ruling 4 requires). Plant FM2-03: the stage loop ignores the context, and the test fails rather than waiting out the go test timeout. *Note 2026-12-27 (FM2 pass 1, inside the row):* the closure cases are two subtests: the run ended, through the command seam, as a mutant's stage 2 command is made (its tests never run), and the run ended while stage 1 blocks; the first runs first, so a stage loop that ignores the context fails it and the second, which would hang, is not run. A worker that receives a mutant after the context ended does not start it, because the hand-over and the end can be ready at once |
| F15 | `-skip` | decided | It applies to the pre-flight and to every stage | ~~`TestSkip` (existing), extended to `-select=closure`,~~ `TestSkip`, new (*corrected 2026-12-27, FM2 pass 1:* no `TestSkip` existed; the module selection's `-skip` case is inside `TestRun`), asserting the `-skip` flag on the pre-flight and on each stage's go command under `-select=closure`. Plant FM2-10: `-skip` left off the stage commands, and the ~~extended~~ case fails |
| F16 | Log and report format | decided | Progress lines are unchanged byte for byte. A first `mutate: method ...` line and the JSON `method` object and `stage` field are added | `TestProgressLineFormat`: a fixture run's lines match `mutate_parity.py`'s `LINE_RE`, copied into the test. Plant FM1-02: append a space and `stage=N` to the progress line, and the test fails |
| F17 | Tree identity | decided | ~~sha256 over every file under `-dir` in sorted relative-path order, `.git` skipped~~ (struck 2026-12-27). **Owner ruling 2026-12-27 (case 1):** sha256 over the path and content of every file in `git ls-files` (tracked files only) in sorted order, recorded in the method line. A tracked file that differs from the index or HEAD (a dirty tracked tree) is refused: exit 1, no report. Ignored and untracked files (Python caches, open logs) do not enter the hash, so this macOS machine's in-place shard and a remote copy agree. ~~(FM1 pass 1, a decision inside the row:) a directory outside any git work tree runs with `tree=none`, which the merge refuses~~ (struck 2026-12-27). **Amended 2026-12-27 (owner ruling, after the FM1 code review: "Hash git blob ids (Recommended)"):** the hash is sha256 over each tracked path (relative to `-dir`, `/` separators) and its blob id, each NUL-terminated, in byte order of path, read from `git ls-files -s`. A blob id hashes the content as git stores it, after line-ending conversion, so a commit hashes the same on every operating system (a Windows checkout with CRLF files included), and F42 can recompute it at a commit from `git ls-tree -r`. A directory with no tracked file, and any git error (not a git work tree, git missing), refuses the run with the real reason: exit 1, no report. There is no `tree=none`: `mutate_merge.py` refuses any input whose `tree` is missing or is not 64 lowercase hex digits. Shards ship `.git` (`run-on-host --with-git`). The tree's index is never rewritten by a run (git runs with `GIT_OPTIONAL_LOCKS=0`) | `TestTreeHash` (fixture git repo): stable across file order; changes when a tracked `testdata` file changes; unchanged by an ignored or untracked file; a modified tracked file is refused. Plant FM1-03: hash only `.go` files, and the `testdata` case fails. Plant FM1-32: hash every file under `-dir`, and the ignored-file case fails. Plant FM1-33: the dirty-tree refusal removed, and the refusal case fails. *Added 2026-12-27 (blob-id ruling):* `TestTreeHash` also requires the hash equal to one recomputed from `git ls-tree -r` at the commit, the same hash for an autocrlf checkout whose files have CRLF endings, and a staged, uncommitted change refused; `TestTreeHashRefuses` requires a directory outside git refused with git's reason, a git work tree with no tracked file refused, and no report from either run; `test_mutate_merge.py` `test_input_without_a_tree_hash_fails` (shard `tree=none`, a shard with no field, a carried input with an upper-case hash). Plant FM1-32 now stages every file, ignored ones included, before listing, and the ignored-file case fails. Plants FM1-35 (the working files' content hashed instead of blob ids, and the CRLF and `ls-tree` cases fail), FM1-36 (a tree with no tracked file hashed), FM1-37 (a git error turned into `tree=none`) and FM1-38 (the merge's tree-hash check removed). *Amended 2026-12-27 (FM1 pass 3, minor finding):* the refusal of a dirty tree names every path git status reports, parsed from the `-z` records; a staged rename or copy (`R` or `C` in either status column) is two records, the second the original path with no status prefix, and both are named whole. `TestTreeHashRefusalNamesBothSidesOfARename` (a staged `git mv`, and the record parser on a rename record followed by a modified file). Plant FM1-51 (the record after a rename read as a prefixed one, so its path is mangled) |
| F18 | Listing and reading sites | decided | `-list` prints `file:line:col op orig -> repl` for every site and runs nothing; `-only-file` takes sites separated by newlines or commas and means exactly what `-only` means | `TestListMatchesSites`, `TestOnlyFile` (the same mutants as `-only`). Plant FM1-04: `-only-file` drops a last line with no newline, and `TestOnlyFile` fails. Plant FM1-30 (own clause of `-list`): `-list` omits one site, or starts a go test run, and `TestListMatchesSites` fails (it asserts the list equals the sites and that no go command ran). *Added 2026-12-27 (FM1 code review: FM1-30 planted only the omitted site):* plant FM1-34 runs a go command during `-list`, and the no-command assertion fails |
| F19 | Default selection | decided | `-select=module`, today's behaviour, so `TestRun`, `TestOnly` and every existing caller are unchanged | `TestRun` and `TestOnly` (existing) pass unchanged; a new `TestDefaultSelectModule` asserts a config with no `-select` runs one whole-module go command. Plant FM1-28: the default changed to `closure`, and `TestDefaultSelectModule` fails. *Note 2026-12-27 (consequence of F17's blob-id ruling):* a run now refuses a directory with no tracked file, so the fixture module of `TestRun` and `TestOnly` is written by `writeModule`, which commits it to a new git repository; their assertions are unchanged |
| F20 | Reference-side runs | decided | A run whose kills the other side must keep (the lift, or any later baseline) uses `-select=module`, no coverage skipping and no carry. `mutate_parity.py` FAILs on a lift log whose method line says otherwise; a log with no method line (the P2 lift) counts as `module` | `test_mutate_parity.py`: a lift log with `select=closure` gives a FAIL. Plant FM1-05: the check removed, and that case fails |
| F21 | Proof that closure selection kills what the whole module kills | decided | `scripts/mutate_equiv.py` FAILs for each site the reference kills and the candidate does not. FM2 runs the staged method over the review-fix tree and compares the ~~917~~ 919 sites (FM0's drift, 2026-12-27: the final tree's) the P2 re-run decided with the reference method. No new reference run is needed | `test_mutate_equiv.py`. Plant FM2-04: one candidate kill changed to survived in a copy of a log, and a FAIL line names the site |
| F22 | A reference kill that the candidate loses in F21's check | decided | That site is re-run with `-select=module` at `-j 1` on the reference host. If it kills again, that is a blocker (a selection bug), and the work stops for the owner. If not, the original kill is recorded as a load failure in the execution record | the PLAN's FM2 procedure; F01's plant shows the check catching a real selection bug. *Note 2026-12-28 (FM2 pass 3 verdict; owner ruling "Record as env crash; FM2 passes (Recommended)"):* the one lost kill of the covered check, `internal/parity/acp/acpemit/gates.go:333:17`, is not a lost kill. The reference's kill of it was an out-of-memory crash (no failing test; the mutant recurses without end), which this row's re-run branch records as an environment crash, not a load failure as the row's wording says; the covered check has 0 lost kills. 1,240 sites stay unchecked. Record: `0003-PLAN-fast-mutation-runs.md`, "FM2, pass 3", verdict |
| F23 | Shard planning | decided | `mutate_shard.py` splits a `-list` site list into one `-only-file` per host, in proportion to the given weights and interleaved in site order. Every site lands in exactly one shard | `test_mutate_shard.py`: union equals input, no duplicates, shares within one site of the weights. Plant FM1-06: the remainder dropped, and the union case fails |
| F24 | Confirming FAILs | decided | `mutate_parity.py --fail-sites` writes the split sites of every FAIL. They are re-run with `-select=module` and G-mutate's reference flags on the S48 host, and `mutate_merge.py --rerun` lays the result over, newest deciding | `test_mutate_parity.py` (a FAIL whose split outcome is timeout is listed); `test_mutate_merge.py` (rerun precedence). Plant FM1-07: timeouts left out of `--fail-sites`, and the case fails. Plant FM1-31 (own clause, precedence): the oldest result wins over the `--rerun` result, and the precedence case fails. Re-run inputs enter only through `--rerun` and are listed in the report (F47) |
| F25 | Merging shards | decided | `mutate_merge.py` writes one complete log, renumbered `[i/N]` with a closing `mutate: N of M sites run` line, and one report. It FAILs on a tree hash or a method (other than `j`, host and `goos`, F26) that differs between shards, a site missing or duplicated against the `-list` list, or an incomplete shard. Every result carries its origin (F47). | `test_mutate_merge.py`, one case each. Plant FM1-08: the tree-hash comparison removed; the mismatched shards merge, and the test fails |
| F26 | Hosts, `-j` and sharding against S48's one host and one `-j` | decided | **Owner ruling 2026-12-26:** shard across four hosts. S48 is amended (FM4): the candidate (split) side runs sharded over this macOS machine, both Windows laptops and the Linux host, each at the `-j` FM2's sweep finds best, with `-select=closure`, and the shards are merged with `mutate_merge.py`. The reference side (the lift run) and every F24 confirmation stay on one host, `<bench-host>`, with `-select=module`, `-j 20` and the flat 20 minutes. Cost: one S48 amendment; a full run about 80 minutes. **Owner ruling 2026-12-27 (case 2):** the method line carries `goos=` and `go=`; the merge exempts `goos` (the shards run on three operating systems) and requires the same `go` version, because go.mod has no toolchain line (see F43) | `test_mutate_merge.py`: shards that differ only in `j`, host and `goos` merge; a shard that differs in tree hash or any other method field is refused (F25's plant FM1-08 covers the hash). Plant FM1-29 (own clause, another field): the comparison covers the hash only, and the case with a differing `skip` field fails |
| F27 | Files with build constraints, and shards on different operating systems | decided | The engine and plug-in packages have none today (no `//go:build` line and no GOOS or GOARCH file suffix outside test data). `mutate_shard.py` FAILs when a site list names such a file and the shards' operating systems differ | `test_mutate_shard.py` case with a `_windows.go` site, shards on different operating systems, expecting the FAIL; a site list of unconstrained files passes. Plant FM1-27: the constraint check removed, and the `_windows.go` case fails |
| F28 | Build cache | decided | `GOCACHE` is per run, under the work directory, warmed by the pre-flight, removed at the end; nested go commands inherit it; the overlay is kept | `TestRunUsesOwnCache`: the fixture's test writes the `GOCACHE` it sees, which lies under the work directory, and the directory is gone afterwards. Plant FM1-09: `GOCACHE` not set, and the test fails |
| F29 | Disk filling during a run | decided | Free space is checked before each mutant; below `-min-free` the run stops starting mutants and exits non-zero with no report, so `mutate_merge.py` refuses the shard as incomplete | `TestMinFreeStops`, through an injected free-space function that drops below the floor after the first mutant. Plant FM1-10: the check made only at start, and the test fails. *Added 2026-12-27 (FM1 code review):* a `-min-free` size that does not fit in 64 bits is refused, not wrapped (`TestParseSize`; plant FM1-39: the overflow check removed); the free-space file builds on 32-bit targets (`make cross-check` vets `internal/mutate` for linux/386, linux/arm and windows/386, and runs in `make pre-add-check`; plant FM1-40: `widen` without `int32`, and linux/386 fails) |
| F30 | Carrying results from one phase's tree to the next | decided | **Owner ruling 2026-12-26:** carry by function with a killing-test check. `scripts/mutate_carry.py` (from the P2 session's `carry.py`) carries a site's result only if its enclosing function is unchanged and the tests that killed it are unchanged (each killing test's function body, by name). A changed body, a changed or removed killing test, or a site outside any function is re-run. Survivors and timeouts carry as in P2. Cost: about 20 to 30 minutes a phase. Residual risk: a change elsewhere, such as a caller that now returns early, can stop a carried kill from happening, unseen. **Owner ruling 2026-12-27 (case 9):** "Re-run on any test-side change (Recommended)". A killing test name `TestX/case` maps to its top-level test `TestX`. A carried kill re-runs when any `_test.go` file or `testdata` file of the killing test's package changed (package-level tables, helpers and testdata included, not only the test body), and on any rename or move of a killing test or of the site's function. The by-name body check above is replaced by this package-level check | `test_mutate_carry.py`: an unchanged function with an unchanged test package carries; a changed body, a changed killing test, a removed killing test and a site outside any function each re-run; a subtest name `TestX/case` re-runs when `TestX`'s package changed; a changed package-level table or helper, a changed `testdata` file, and a renamed or moved test or function each re-run. Plant FM3-01: carry keyed on the function only, and the changed-killing-test case fails. Plant FM3-05: subtest names not mapped to their top-level test (the carry looks up `TestX/case`, finds none and carries), and the subtest case fails. Plant FM3-06: only test bodies compared, and the changed-table and `testdata` cases fail. Plant FM3-07: renames and moves ignored, and the rename case fails |
| F31 | Coverage-guided skipping | decided | **Owner ruling 2026-12-26:** measure first, build if the saving is 10 % or more. FM0 takes one `-coverpkg` profile of the review-fix tree and counts the sites in zero-count blocks. FM3 builds the skip, on the candidate side only (outcome `uncovered`, a fifth outcome `mutate_parity.py` treats as not killed, confirmed by F24), only if those sites hold at least 10 % of a staged run's estimated work; otherwise FM3 strikes it and the execution record says so. Edge cases when built: package-level initialisers and sites outside any function always run; the profile is taken with the run's `-skip` and on the run's operating system. Cost: one coverage run (about 2 minutes on a fast host) | FM0: the recorded count and share. If built: `test_mutate_cover.py` (zero-count block skipped, counted block run, site outside every block run, no profile entry for the file runs it). Plant FM3-02: a site with no profile entry is skipped, and that case fails |
| F32 | False kills under load on the candidate side | decided | **Owner ruling 2026-12-26:** re-check paritygen-only kills. A spurious split kill can hide a lift kill the split no longer makes (P0's 2,848 kills all named a test that passes unmutated; one lift kill was a load failure). Every split kill of a gated site (its lift counterpart killed) whose failing tests all sit in the `-last` stage (about 325 in P2) is re-run once with `-select=module` at `-j 1`, unloaded, and counts as survived if it does not kill again. Cost: about 325 runs, roughly 10 to 15 minutes of fleet time; it can only make the gate stricter | `test_mutate_parity.py` case for `--confirm-sites`: a gated kill with failing tests only in `-last` is listed; a kill with an earlier-stage failing test is not. Plant FM3-03: the listing drops the sites whose failing tests are all in `-last`, and the case fails |
| F33 | Narrower selection | decided | Rejected. On P2's split, own-package-only selection would lose 855 of 2,491 kills, dropping `paritygen` would lose 325, and `-short` (which skips `TestEngineBehaviour`) at least 173 | none (not built) |
| F34 | Mutant schemata | decided | Rejected: it changes the code under test at every site and means rewriting the runner, while staging reaches the goal with the runner as it is | none (not built) |
| F35 | acp-go-sdk2's copy of the runner | decided | No upstream change. Its non-test files are identical (only `mutate_test.go` differs). acp-go-sdk2 deletes its engine and runner when it adopts go-schemagen (0001 PLAN, "Follow-on records in other repositories", row 1). Its `mutation-generated` target mutates generated files with `-pkgs .`, one package, where staging gains nothing. Where that target gets its runner after adoption is a follow-up for acp-go-sdk2's adoption record | none (no change) |
| F36 | Which runs this applies to | decided | P3 onward, the next phase whose gates (P2's, plus its own) include G-mutate; FM1 and FM2 must land before P3's G-mutate run starts. Not the P2 relaunch: the owner has ruled "Stop run, fix, relaunch sharded" with today's runner and the session's collectors, and it starts before FM1 can land. *(2026-12-29, owner: "P4 first (Recommended)": "P3 onward" reads "the first of P3 and P4, and every phase after it"; FM1, FM2 and FM4's records land before that first run. It runs on one host unless the F46 record has landed.)* | none (scope) |
| F37 | Waits in new tests | decided | Event waits throughout, as P2's ruling 4 requires. The timeout-outcome fixtures use a hanging test and a short `-timeout`, as `TestRun` does today | review of the FM1 and FM2 tests |
| F38 | Ordering tests inside stage 3 | out of scope | Splitting `paritygen` (for example `TestEngineBehaviour` last) waits for FM0's per-test timings and a later amendment | none |
| F39 | Windows hosts take four times as long on `paritygen` | out of scope | The cause is not established; file-system and scanner overhead is likely. Any host-configuration change is a host record, not this one | none |
| F40 | A connection drops during a sharded run | decided | **Owner lesson 2026-12-26** (an ssh drop killed one Windows shard's second chunk; chunk 0 survived). Every host's chunks run in one detached remote process (`mutate_run_shard.py`), which runs the chunks in order, writes a status file per chunk (`done`, `failed` or `not started`), and goes on after a failed chunk. `mutate_shard.py` writes a manifest naming every chunk, and `mutate_merge.py` reads it: a chunk with no complete log, or a status other than `done`, is a named FAIL, never a silent gap. The other chunks' results are kept, and only the missing chunk's sites are re-run. Cost: one more small script. **Amended 2026-12-27 (case 4):** the driver detaches itself and holds a host lock, and a chunk's status also has `running`, kept alive by a heartbeat (F45) | `test_mutate_run_shard.py`: a failing first chunk does not stop the second, and each status file is written; `test_mutate_merge.py`: a manifest chunk with no log is refused, naming the chunk. Plants FM1-11 (merge ignores a missing chunk) and FM1-14 (driver stops after the first failed chunk) |
| F41 | One host returns anomalous invalid results | decided | **Owner lesson 2026-12-26** (one Windows host returned spurious `invalid` for 6 of 14 and was pulled, its sites re-dealt). ~~`mutate_merge.py` flags a host whose invalid share exceeds three times the pooled invalid share of the other hosts, once that host has at least 5 results~~ (struck 2026-12-27). **Owner ruling 2026-12-27 (case 7):** "≥3 invalids and >3x max(pooled, 1%) (Recommended)". `mutate_merge.py` flags a host that has at least 5 results, at least 3 invalid results, and an invalid share strictly over 3 × max(the other hosts' pooled invalid share, 1 %). A flagged host's results are not merged until the owner or the execution record rules on it (a FAIL with the host and its rate). `mutate_shard.py --redeal` takes the manifest, the pulled host and the sites it has not decided, and deals them over the remaining hosts by weight, each site exactly once (and see F47). The thresholds are constants pinned by the tests. P2's baseline is 30 invalid of 2,929 (about 1 %); P2's bad host (6 of 14, 43 %) still flags | `test_mutate_merge.py`, with the others at 0 % and at 1 %: 6 of 14 on one host is flagged; 2 of 5 (under 3 invalids) is not; 3 of 5 is flagged; 3 of 100 against others at 1 % (3 % is not over 3 %) is not, and 4 of 100 is; the 1 % floor holds when the others are at 0 % (4 of 100 flagged, 3 of 100 not); a host at the pooled rate is not; 4 invalids among 4 results (fewer than 5) is not. `test_mutate_shard.py`: a re-deal keeps every undecided site exactly once. Plants FM1-12 (the flag check removed), FM1-13 (the re-deal drops the pulled host's last site), FM1-24 (the 5-result minimum removed, and the 4-of-4 case fails), FM1-25 (the 3-invalid minimum removed, and the 2-of-5 case fails) and FM1-26 (the 1 % floor removed, and the others-at-0 % case fails) |
| F42 | The reference tree and the candidate tree must be the same tree | decided | **Owner ruling 2026-12-27 (case 1):** the P2 reference results (FM2's ~~917~~ 919 sites, the final tree's: FM0's drift, 2026-12-27) carry no hash. `mutate_equiv.py` takes `--reference-commit` (the commit the P2 re-run ran at, recorded in the execution record) and the candidate's method-line hash, recomputes the tracked-file hash at that commit, and refuses (FAIL, no comparison) unless the two are equal. It records the commit in its output and in the report | `test_mutate_equiv.py`: equal trees compare; a candidate hash that differs from the reference commit's is refused; a missing `--reference-commit` is refused. Plant FM2-12: the tree check removed, and the mismatched-tree case fails. **Amended 2026-12-27 (FM2 pass 2, owner ruling "One-way check vs d3b21cc (Recommended)"):** the premise that the 919 reference sites ran on the tree of one commit was false. Commit d3b21cc differs in `.go` files from the tree the eight re-run reports (916 sites) ran on in two test files, `model/defaults_test.go` and `internal/parity/acp/acpload/merge_edges_test.go`, which gained the tests that closed P2's three FAILs; the last 3 sites ran on a tree that differs from d3b21cc in the second file only (169 `.go` files each, compared one by one). No commit holds either tree. The check runs against d3b21cc as the reference commit, the candidate run on d3b21cc's tree, and is one-way: any reference kill the candidate loses is a FAIL (F22 triage applies), and an extra candidate kill is allowed and listed with the two-file difference as its stated reason, because tests added to a tree can add kills and not remove them. The proof of F42 is therefore not that the trees are equal but that the candidate's tree is d3b21cc's and the reference's difference from it is the two files named, recorded here. `mutate_equiv.py` already compares one-way (a lost kill is a FAIL; a candidate kill where the reference survived is listed, exit 0): `test_a_lost_reference_kill_is_a_fail_naming_the_site` and `test_equal_trees_compare_and_keep_every_kill` pin both directions, so no new mode is added. **Note 2026-12-28 (FM2 pass 3, owner: "only run chunk 8, then aggregate the results, not a complete new run. this is exhausting."):** the check ran on the covered subset only, 1,777 of the 3,017 sites, the results the Linux machine's run recorded before its free-space guard stopped seven of the eight chunks; 1,240 reference sites are unchecked. Result and method: `0003-PLAN-fast-mutation-runs.md`, "FM2, pass 3" |
| F43 | Go version and OS across shards | decided | **Owner ruling 2026-12-27 (case 2):** "Allow any OS, require same Go (Recommended)". `mutate_merge.py` ignores `goos` and refuses shards whose `go=` differ (FAIL naming both). `mutate_shard.py` checks every host's Go version (`go env GOVERSION` through the host's run mechanism) before launching any shard and refuses unless all match | `test_mutate_merge.py`: shards on different `goos` merge; different `go=` are refused. `test_mutate_shard.py`: the version check through an injected probe: a mismatched host is refused before any launch. Plants FM1-15 (`goos` compared, so OS-differing shards are refused, and the merge case fails), FM1-16 (`go=` not compared) and FM1-17 (the launch check removed) |
| F44 | Tests that assert only off Windows, and mutants killed only by them | decided | **Owner ruling 2026-12-27 (case 3):** "List and re-check them (Recommended)". Today three tests are gated on the operating system: `output/write_test.go` lines 82 and 161 to 162 and `output/check_test.go` line 293; the Windows reference host skips or relaxes them, and a macOS or Linux shard can kill mutants the reference cannot, which could hide a real weakening. Each mutant's progress record and report entry carries the `goos` it ran on. `mutate_parity.py` lists (`--gated-sites FILE`, an `-only-file`) the split kills made off Windows, of a gated site, whose failing tests are all OS-gated; they are re-run once on the Windows reference host with `-select=module`, as F32 does, and count as survived if they do not kill there. The gated test names come from the scan (below) | `test_mutate_parity.py`: a gated kill made on a non-Windows host whose failing test is OS-gated is listed; the same kill made on Windows is not; a kill with one non-gated failing test is not. `test_check_goos_tests.py` (scan gate `scripts/check_goos_tests.py`): a `_test.go` fixture with a `runtime.GOOS` or `GOOS`-conditioned branch that is not in the committed list `testdata/goos-gated-tests.txt` FAILs; a listed one passes. Plants FM3-04 (the listing drops OS-gated kills, and the parity case fails) and FM1-18 (the scan ignores `runtime.GOOS` conditions, and the unlisted-fixture case fails). *Amended 2026-12-27 (FM1 code review: the scan missed a condition in a helper, in a method, and through an alias):* a test is a top-level `func TestX(` with no receiver; a condition anywhere else (a helper such as `skipOnWindows(t)`, a method, `func (s *S) TestX(` included, or a package-level declaration) FAILs, because the list names tests and cannot name the tests a helper gates; a name assigned from `runtime.GOOS` or the `GOOS` variable is followed as an alias, inside its function and, when declared at package level, across the package's test files. `test_check_goos_tests.py`: a helper and a package-level condition FAIL; a method's condition FAILs as the method's, not the function before it; `goos := runtime.GOOS` followed by `if g == ...` through a second alias, and a package-level alias used in another file, each gate their test. Plants FM1-43 (conditions outside a test ignored), FM1-44 (methods not matched), FM1-45 (a local alias not followed) and FM1-46 (a package-level alias not followed). *Amended 2026-12-27 (FM1 pass 3, the delta review's three missed forms):* (a) a function with no parameters whose body returns a reference (`func hostOS() string { return runtime.GOOS }`, or one returning a local alias) is a getter, and a call `hostOS()` is a reference; (b) a call that passes a reference as an argument (`skipIf(t, runtime.GOOS)`, on one line or across lines) makes the callee's parameter at that position an alias inside the callee, so `if goos == "windows"` in the helper is a condition outside a test and FAILs; (c) comments are cut by a scan that respects string, raw string and rune literals, so `u == "http://x" \|\| runtime.GOOS == ...` keeps its condition, while a `//` or `/* */` comment holds none. Getters, parameters and package-level aliases are followed to one fixed point per package. A signature must open its parameter list on its `func` line (stated in the script's docstring). `test_check_goos_tests.py`: `test_the_operating_system_passed_as_a_parameter_taints_the_callee` (one-line and multi-line call; the same helper called with a constant passes), `test_a_getter_returning_the_operating_system_is_a_reference` (direct and through a local), `test_a_double_slash_inside_a_string_does_not_cut_the_line` (URL, rune `'"'`, raw string, line and block comments). Plants FM1-48 (getters not followed), FM1-49 (parameters not tainted) and FM1-50 (comments cut without regard to strings) |
| F45 | The driver detaches itself, holds a host lock and shows it is alive | decided | **Owner ruling 2026-12-27 (case 4):** "Driver detaches itself, holds a host lock (Recommended)". The launcher run through `run-on-host` returns once the driver is started; `run-on-host` then deletes its work root (`run-on-host` lines 114 to 119 and 170 to 180) and frees the queue slot, so the driver runs ~~in its own directory, outside that root,~~ in the root `run-on-host --detach` hands over (HL16, amended 2026-12-27) and holds its own **host lock** so a second heavy run cannot land on the same host (`run-heavy` honours the lock: F46). Detaching per OS: POSIX hosts use `start_new_session=True`~~, with `caffeinate -i` on macOS and a `systemd-inhibit` on Linux so a sleeping laptop does not stop it~~ (keep-awake moved to the detached wrapper, HL14, amended 2026-12-27); Windows uses the breakaway creation flags (`CREATE_NEW_PROCESS_GROUP`, `DETACHED_PROCESS`, `CREATE_BREAKAWAY_FROM_JOB`) and falls back to a one-shot `schtasks` job when breakaway is refused. The driver writes `driver.pid` and a heartbeat file (a timestamp, rewritten at a fixed interval, and a chunk status of `running`). `mutate_merge.py` treats a `running` chunk whose heartbeat is older than the allowed age as `failed` (named), and a live one as incomplete (named, not merged). Cost: a Windows and a POSIX start path, each tested on its own OS. **Amended 2026-12-27 (dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`, owner rulings HL01, HL14, HL16, HL22):** the host lock is the queue's own run lock, held by a detached ticket: the detached process is `run-heavy --detached --label ... --ready-file ... --log ... --timeout ... [--max-wait ...] [--work-root ... --retain ...] -- <driver>`, the driver is that wrapper's child, and the seam is the wrapping command. The launcher returns once the ready file exists. With `DEV_HOST_DETACH_DIR` set (HL16) the ready file and the wrapper's log go there and `--work-root` names the handed-over root. A second detached job on the same host queues behind the first (HL22); the driver passes `--max-wait` when told to, and then the second wrapper refuses with exit 75 in its log and the second driver's chunks stay `not started`. The stale-lock takeover is `run-heavy`'s stale rule (HL10 to HL12), not this repository's. *Amended 2026-12-30 (owner: "Diagnose and fix (Recommended)"; CI's Windows runner refuses breakaway, see the PLAN's deviation of that day):* a scheduled task starts with the user's own environment, not the launcher's, so the fallback's task runs `mutate_run_shard.py task-start` on a spec in the user's `%LOCALAPPDATA%` (the wrapping command, its working directory and the launcher's whole environment), which it deletes as it reads it; the wrapper's output is appended to the `.launch` file. The task is registered from XML with no trigger, runs as the launching user in that user's session, starts on battery, keeps running when the power goes and has no execution limit (the wrapper's `--timeout` bounds the job). The launcher deletes the task once its ready wait ends, on every path; a task that never started is named (exit 1) and its spec removed, so it cannot start later; a refused `schtasks` step exits 2 and leaves no task and no spec. *Added 2026-12-30 (pass 2, the review's findings):* a failed write of the spec or the definition leaves neither. A launcher killed outright deletes nothing, so each launch holds a lock on an owner file beside its spec until its task is deleted, and `launch` first sweeps the tasks and specs whose owner file can be locked or is gone; only tasks with a file in the launching user's directory are touched. *Added 2026-12-30 (owner: "Push fix now, nested next (Recommended)"):* breakaway is decided by the innermost job, so a start that succeeds can leave the wrapper in an outer job. The wrapper is therefore started suspended and resumed only when `IsProcessInJob` (NULL job) says it is in no job; in every other case it is ended unrun and the scheduled task is used (the PLAN's deviation of that day, the nested job). | `test_mutate_run_shard.py`: the driver survives the end of the launcher process (a child that exits, the driver still writes the next status); it writes `driver.pid` and refreshes the heartbeat; ~~a second driver started on the same host while the lock is held refuses (exit 75); a stale lock whose pid is dead is taken over.~~ (amended 2026-12-27, HL01 and HL22:) the driver runs only as the child of its wrapping command, with the label, ready file, log, timeout and `--max-wait` it was given, and `--work-root` when a root was handed over; a second driver on the same host, through a stand-in wrapper that holds a lock and honours `--max-wait 0`, leaves its wrapper's exit 75 in the log and its chunks `not started`. `test_mutate_merge.py`: a `running` chunk with a stale heartbeat is a named FAIL. The detach test runs on this macOS machine, the Linux host and a Windows laptop (the FM1 gate lists all three, one run each). Plants FM1-19 (no heartbeat or pid written, and the heartbeat case fails) and FM1-20 (the lock not taken, and the second-driver case fails). *Added 2026-12-27 (FM1 code review):* on Windows a replace fails with PermissionError while a reader holds the target, so a status or heartbeat write retries a fixed number of times (50, a short pause apart; the count bounds it, not a clock) and then raises; a heartbeat that still cannot be written is reported on stderr and the next one tried, so the heartbeat thread never dies silently. `test_mutate_run_shard.py`: a replace refused three times lands on the fourth try; one refused every time raises after exactly the retry count; a heartbeat write that fails leaves the thread writing the next. The test's stand-in wrapper releases its stdout, stderr and working directory before its last signal, so the test's cleanup never races the wrapper's exit on Windows (seen as WinError 32 on the Windows laptop), and the stand-in runner's guard against a hang is ten times the test's wait bound, so no clock decides a case. Plants FM1-41 (the retry removed), FM1-42 (the heartbeat thread ends on an error) and FM1-47 (the runner's guard below the test's bound). *Added 2026-12-30:* on Windows the launch tests run again with each launcher inside a job object that refuses breakaway (`scripts/no_breakaway_job.py`), so every Windows host, CI's included, takes the fallback and checks that no task is left; on every OS a stand-in for `schtasks` checks that the task carries the environment, working directory and output, is deleted on every path, runs on battery with no limit, that a task that never starts is named and cannot start later, and that a refused scheduler leaves nothing. Plants FM1-57 to FM1-62. *Added 2026-12-30 (pass 2):* a killed launcher's spec and task are swept and a live one's are not, through the stand-in on every OS and through the real Task Scheduler on Windows; a failed write leaves nothing; the definition's run level is pinned. Plants FM1-63 to FM1-72. *Added 2026-12-30 (the nested job):* on Windows the launch tests also run in a job that allows breakaway inside one that refuses it (`no_breakaway_job.py --nested`), and stand-ins on every OS decide the resume, the given-up cases and their order. Plants FM1-73 to FM1-77. *Added 2026-12-30:* a launcher killed between that start and the resume is row F48. |
| F46 | Cross-record dependency: the host lock on the `run-heavy` side | decided | **Owner ruling 2026-12-27 (case 4).** The lock in F45 binds only if `run-heavy` and `run-on-host` honour it, and they belong to the available-dev-hosts skill, not this repository. That change needs its own record there: ~~`<available-dev-hosts record: host lock that run-heavy honours (number and slug to be assigned in that repository)>`~~ dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md` (named 2026-12-27; `proposed` that day). This MADR does not decide it. FM1 builds this repository's side (~~the driver takes and releases the lock through a documented lock file and a seam~~ amended 2026-12-27, HL01: the driver runs under the wrapping command `run-heavy --detached ... -- <driver>`, a seam the tests replace with a stand-in). FM2's sharded evidence run (step 7) and any G-mutate run sharded over hosts **wait** until that record is accepted and its change has landed; FM1 and the unsharded FM2 work do not | none in this repository beyond F45's tests; FM2's step 7 opens with a check that the record is cited by filename in the PLAN's execution record, and the run is not started otherwise |
| F47 | Merge inputs that differ by design, and re-dealing a pulled host | decided | **Owner ruling 2026-12-27 (case 5):** "Every result records its origin (Recommended)". Every result line and report entry records its origin: the tree hash, the method fields and the host. The inputs to a merge are the manifest's shards, and nothing else enters except through a named flag: `--carried FILE` (results carried from the previous tree, F30), `--rerun FILE` (F24 and F32 re-checks, F44's Windows re-check). Each flagged input is allowed to differ in tree (carried) or method (re-run), is marked with its origin, and is listed in the report. A merge with an unflagged input of a different tree or method is refused (F25). `mutate_shard.py --redeal` writes a **new manifest** that supersedes the old one (naming it), retires the pulled host's chunks so they are no longer required to be `done`, and returns that host's already-decided sites to the pool, to be re-run on the remaining hosts. Sites the pulled host decided and the owner has not accepted (F41) are re-run, none kept silently | `test_mutate_merge.py`: results carry origin fields; a carried input without `--carried` is refused; with the flag it merges and is listed in the report; a re-run input merges only through `--rerun`; a merge against the superseding manifest passes though the pulled host's chunks were never `done`, and fails against the old manifest. `test_mutate_shard.py`: the new manifest names the old one, lists the retired chunks, and every site of the pulled host (decided or not) appears exactly once among the remaining hosts. Plants FM1-21 (a carried input merged without its flag), FM1-22 (the old manifest's chunks still required after `--redeal`) and FM1-23 (the pulled host's decided sites not returned to the pool) |
| F48 | A launcher is killed between starting the wrapper suspended and resuming it | decided | **Owner word 2026-12-30:** "We should work on this in parallel: the go-schemagen suspended-process sweep (about 40 lines". The suspended process never runs, and holds its working directory and the inherited `.launch` handle until logoff. Before the start the launcher takes an owner lock (the one F45's sweep uses), writes `<task prefix><ns>.suspended` (PID and process creation time) before the resume, and removes it after. The next `launch` sweeps a marker whose owner lock is free: it acts only on a process with that PID and that creation time, ~~suspends every thread, ends the process only when every thread was already suspended (it never ran), and otherwise undoes its own suspends~~ (superseded by the amendment below). What cannot be decided (a refused open, ~~suspend~~ query or terminate) is reported and kept for the next sweep. Known limits: a launcher killed between `CreateProcess` and the marker write leaves no marker (no PID exists to record before the start)~~; a sweep killed between suspending and resuming a running process leaves it suspended, and the next sweep ends it~~ (no longer true: the sweep never suspends, amendment below). **Amended 2026-12-30 (pass 2, owner ruling verbatim: "Read suspend count (Recommended)"):** the code review found that a sweep that suspends can itself freeze a wrapper: a sweep killed, or stopped by Ctrl-C, between its suspends and its resumes leaves a running wrapper partly or wholly suspended, and a marker left on a running wrapper (its removal after the resume failed) invites exactly that sweep. The sweep therefore never calls `SuspendThread`. It opens the process with `PROCESS_QUERY_LIMITED_INFORMATION` and `SYNCHRONIZE` only, compares the creation time, and reads each thread's suspend count with `NtQueryInformationThread` class 35, `ThreadSuspendCount`, through a handle opened with `THREAD_QUERY_LIMITED_INFORMATION` alone; a thread whose id now names another process's thread (`GetProcessIdOfThread` differs) is ~~skipped~~ a thread that has exited (amended 2026-12-31, pass 4 below). It ends the process only when every thread reads 1 or more (never resumed), asking for `PROCESS_TERMINATE` in a second open made while the first handle is held, so the PID cannot have been reused between the check and the end. Any thread at 0 (running): the marker is removed and the process left alone. A refused or failed open, query or terminate, or no thread of the process found: the marker is kept, the failure reported, nothing changed. Every handle is closed on every path. `ThreadSuspendCount` is **undocumented by Microsoft**: its class number and `ULONG` result come from a third party, System Informer's native API headers (phnt, `ntpsapi.h`, `THREADINFOCLASS`: "ThreadSuspendCount, // q: ULONG // since WINBLUE", that is Windows 8.1, the floor Python 3.12 already requires). A read-only probe on a Windows laptop (Windows 10.0.26300, Python 3.14) confirmed it, 8 checks of 8: a process created suspended reads 1, 2 after one more `SuspendThread`, 0 once resumed, every thread of a running process reads 0, a read does not change the count, and `THREAD_QUERY_LIMITED_INFORMATION` alone suffices. Cost: the sweep relies on an undocumented class; `test_the_suspend_count_is_read_without_changing_it` pins it on Windows. Known limit, still true: a launcher killed between `CreateProcess` and the marker write leaves no marker. Follow-up: a PID reused by a process that refuses even the limited open (another user's, or a protected one) keeps its marker and owner file for good, reported at every launch; nothing removes it. **Amended 2026-12-31 (pass 4, owner ruling verbatim: "Pass 4: wire + fix the race (Recommended)"):** a thread the snapshot listed that is gone before its open (`OpenThread` fails with `ERROR_INVALID_PARAMETER`: no thread has the id) has exited, which a thread of a process never resumed cannot do by itself; the process has run, or is being ended from outside. It is therefore left alone and the marker removed, as for a thread at 0, and no other thread is read. The remaining threads do not decide: a running process whose only thread at 0 exited while another sat at 1 or more would read "never resumed" and be ended, which the sweep must never do. The ruling's word "skipped" is met in its effect (the marker no longer kept) and not in that literal reading, which breaks the invariant; owner ruling on that reading, verbatim (2026-12-31): "Accept (Recommended)". A thread id from the snapshot that now names another process's thread is the same evidence (this process's thread with that id has exited), so it is treated as a gone thread, not skipped; owner ruling verbatim (2026-12-31): "Treat reused ID like gone (Recommended)". `resume_process` still skips such a thread. Every other refusal of the open, access denied included, still keeps the marker and is reported. A read-only probe on a Windows laptop: an exited thread's id gave `ERROR_INVALID_PARAMETER` in 176 of 200 rounds and opened the exited thread itself in the other 24; a handle held while its thread exited read a suspend count of 0 in 50 of 50, so a thread that exits after its open already leaves the process alone. Cost: a process never resumed whose extra thread, injected from outside, has exited stays suspended and unswept until logoff, as before this row | `SuspendedMarkerTest`, `EndSuspendedTest` on every OS; `SweepSchedulerTest` on Windows. Plants FM1-78 to FM1-81. The PLAN's deviation of 2026-12-30, the suspended process, holds the case table. *Amended 2026-12-30 (pass 2):* `EndSuspendedTest` checks on every case that no thread was suspended, no handle left open and every thread opened for the limited query only; the PLAN's deviation "pass 2 of the suspended-process sweep" holds the new case table. Plants FM1-80 and FM1-81 re-anchored on the read counts, FM1-82 (the owner check removed) and FM1-83 (a suspend reintroduced) added. *Amended 2026-12-30 (pass 3, owner ruling "Pass 3: test + flake + plant (Recommended)"):* `EndSuspendedTest` refuses a thread's open or owner read on a later thread and checks that every handle already kept is closed (plant FM1-84); the two Windows tests that read counts after a resume and after the sweep read the child's main thread alone, named by the id the child prints, so no loader thread decides ~~them~~ the tests' own reads (corrected 2026-12-31: the sweep inside `test_a_running_process_is_left_running` still read every thread, and a loader thread that exited before its open kept the marker until pass 4); the Windows-only plants are kept in `testdata/plants-windows.json` (FM1-78w, FM1-79w, FM1-80w, FM1-83w, ~~FM1-84w~~; FM1-84w removed in pass 4 as a duplicate of FM1-84). *Amended 2026-12-31 (pass 4):* `test_a_thread_gone_before_its_open_leaves_the_process_alone` and `test_a_gone_thread_removes_the_marker_and_a_refused_one_keeps_it` on every OS, `test_an_id_that_names_no_thread_is_gone` on Windows; `test_a_reused_thread_id_leaves_the_process_alone` (renamed from `test_a_reused_thread_id_is_skipped`) and `test_a_reused_thread_id_removes_the_marker_and_leaves_the_process_alone`; plants FM1-85 (the gone thread no longer caught), FM1-86w (the gone thread taken for a refusal) and FM1-87 (the reused id skipped again), FM1-82 now expecting the renamed test; `make plants-windows` runs the Windows plants. The PLAN's deviation "pass 4 of the suspended-process sweep" holds the case table |

## Consequences

* Good, because about 74 % of mutants (those killed in stages 1 and 2) never wait for `paritygen`, and no mutant
  runs `internal/mutate`'s 19-second tests, which cannot contain engine code.
* Good, because the skipped work is exact by construction (F01, F07), checked on 917 real sites against the
  reference method (F21), and every candidate FAIL is confirmed by that method (F24). A faster run can add work for
  the owner, but it cannot turn a weakening into a pass, F10 aside.
* Good, because the pre-flight closes a hole that exists today: a tree that fails unmutated would credit every
  mutant with a kill.
* Good, because shard, merge and equivalence tooling becomes committed, tested code instead of per-session
  scratch.
* Good, because lower load removes a known source of false kills (F08, F32).
* Neutral, because `-select=module` stays the default, so the reference side and every existing caller run exactly
  as now.
* Bad, because staging alone leaves a run on `<bench-host>` at about 6.7 h. The hour-scale goal needs the S48
  amendment (F26, ruled) and F30, with F31 if FM0 measures a 10 % saving.
* Bad, because sharded runs wait on a record in the available-dev-hosts repository (F46), the host lock that
  `run-heavy` honours.
* Bad, because the runner and about seven scripts grow, with tests and plants to maintain.
* Bad, because a per-run cache pays a cold standard-library build at each run's start, about one to three minutes
  a host (FM1 measures it).

## Confirmation

* FM1 and FM2 build every decided row with the test named in its row, each seen failing first, and every plant
  caught (`python3 scripts/plants.py --phase FM1` and `--phase FM2`).
* FM2's equivalence run: `mutate_equiv.py` over the staged run of the review-fix tree and the P2 re-run's 917
  reference results exits 0, or each lost kill is triaged under F22 and none reproduces.
* FM2 records the measured wall time of a full staged run and of each host's shard, and compares them with the
  estimate above. A measured full run over 90 minutes under F26 is reported to the owner as a deviation.
* The first later phase that runs G-mutate (P3) records its wall time, its confirmation re-runs and
  `mutate_parity.py`'s exit after confirmation.

## Pros and Cons of the Options

### Staged per-mutant test selection over the reverse test-dependency closure

* Good, because it is exact by construction: binaries outside the closure do not contain the mutant.
* Good, because the stop at the first kill is what removes `paritygen` from 74 % of mutants, the larger part of
  the 2.6-times cut in work.
* Neutral, because survivors still pay every stage.
* Bad, because the first-kill stop differs from the reference classification in one case (F10).

### Coverage-guided skipping of sites no test executes

* Good, because it is exact for code in a function body that no test reaches, and costs one coverage run.
* Bad, because the gain is unknown until measured, and only survivors gain.
* Bad, because flaky coverage can mark a reachable site uncovered. That is safe on the candidate side with
  confirmation, and a weakening on the reference side (hence F20).

### A shorter per-mutant timeout, scaled to clean test time

* Good, because a true hang holds a slot minutes instead of 22.
* Bad, because a kill slower than the bound becomes a timeout, which is safe only with confirmation, and because
  it amends S48's fixed 20 minutes.

### Build-cache work: a per-run cache, pre-warmed, with the overlay kept

* Good, because it bounds disk use, keeps mutant artefacts out of the host's shared cache, and pairs with the
  pre-flight.
* Neutral, because the overlay is already in place; this is not a speed-up by itself.
* Bad, because each run pays a cold standard-library build.

### Sharding across hosts as a standard step, with committed shard, merge and confirmation tools

* Good, because the fleet's four hosts together finish a staged run in about 80 minutes, and the P2 collectors
  become tested code.
* Bad, because it amends S48's one-host rule (ruled, F26), and the hosts differ in speed and operating system (F27),
  and a dropped connection or a misbehaving host must be survivable (F40, F41).

### Incremental re-runs keyed by enclosing function

* Good, because a phase re-runs only about a third of the sites.
* Bad, because a carried kill rests on the assumption that nothing outside its function changed whether it is
  killed.

### Per-host concurrency calibration (`-j`)

* Good, because today's `-j 20` with `-p 32` overloads `<bench-host>` and produced timeouts and false kills.
* Bad, because S48 fixes "the same `-j`" on both sides.

### Narrower selection: the mutated package only, or the closure without `paritygen`, or `-short`

* Good, because it would be faster still.
* Bad, because on P2's data it loses 855, 325 or at least 173 kills: a weakening.

### Mutant schemata: every mutant compiled into one binary behind a runtime switch

* Good, because it removes per-mutant builds.
* Bad, because it changes the code under test at every site, rewrites the runner, and is not needed for the goal.

### Keep today's method

* Good, because it needs no change.
* Bad, because a split run takes about 17.7 h and a lift-plus-split pair about 32 h, and the overload it runs
  under has produced timeouts and false kills.

## More Information

* Analysis scripts (session scratch, not committed): a log-timing summary, a kill-attribution replay over the merged
  P2 split report, and a reverse-dependency listing from `go list -test -deps -json ./...`. Their figures are
  quoted above. FM0 re-takes the per-package and per-test figures on every host.
* The runner's interrupt behaviour (D11) and operators (D5) come from acp-go-sdk2's records, as cited in
  `internal/mutate/main.go`.
* Implementation: [0003-PLAN-fast-mutation-runs.md](0003-PLAN-fast-mutation-runs.md).
