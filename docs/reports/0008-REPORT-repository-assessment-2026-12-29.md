# Repository assessment, 2026-12-29: reports against records, records against code, docs against HEAD

Date: 2026-12-29
Scope: `main` at `2dd0cdd`, 8 commits ahead of `origin/main` (`cf0ed33`). Two changes were uncommitted and are
treated as in flight, not assessed: phase EH3 pass 2 of
[0005-PLAN-public-engine-fidelity-confinement-and-bounds.md](../decisions/0005-PLAN-public-engine-fidelity-confinement-and-bounds.md)
and a fix to `internal/mutate/mutate_test.go` for git on the native Windows laptop.
Question: are the findings of [0004](0004-REPORT-engine-performance-and-hardening-assessment.md),
[0006](0006-REPORT-strict-decode-default.md) and [0007](0007-REPORT-ecosystem-and-standards-assessment.md) decided,
planned, built and tested; is each record's status true of the tree; are the documents true of HEAD; what comes next.
Method: every record and report read whole; HEAD checked from a `git archive` snapshot apart from the working tree;
`go build ./...`, `go vet ./...`, `go fix -diff ./...`, `go mod tidy -diff`, `scripts/check_records.py --check-all`;
exported API listed with `go doc -short`; plants counted from `testdata/plants.json`; row tests looked up by name;
GitHub runs, tags and issues read with `gh`. No test, race run, plant, parity, mutation or benchmark was run.

This report records observations. It decides nothing and approves no implementation.

## Later work (note, 2026-12-29)

Added when this report was committed. The findings below stand as observed at `2dd0cdd`; the following have since
been overtaken.

- EH3 is committed (`68aea49`, five passes); the Windows git fix is committed (`5a93252`, record 0003). Plants at that
  commit: 197.
- The test-suite pair is written: the external suite was rejected, and record 0009 (an in-house corpus) is accepted and
  its PLAN approved.
- go-mcp-lib's licence seam has a record, `0035-MADR-add-a-root-licence.md` (repository go-mcp-lib), accepted.
- All four candidate decisions are ruled: the unpushed history is rewritten without the host alias; P4 is approved to run
  first; `v0.1.0` follows P4 and P7's tag is `v0.2.0`; each unreflected item and follow-up has a disposition in
  [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](../decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
- The document and record corrections listed below are applied in the same change as this report.

## Summary

| # | Finding | Evidence |
| :--- | :--- | :--- |
| 1 | 0005 and 0003 are on plan: EH0, EH1 and EH2 are committed (`0b61a3d`, `3b7fdb3`, `a4db428`), FM1 and FM2 are committed (`6d7a4e9`, `cc661a0`); EH3 is in flight | git log; execution records |
| 2 | 0001's P3 to P7 are not approved for execution ("Approve; run P0-P2"), and P3's entry (go-mcp-lib's `LICENSE`, row S42) has no record in go-mcp-lib | [0001 PLAN](../decisions/0001-PLAN-shared-go-stdlib-schema-generator.md) "Approval (2026-12-22)"; go-mcp-lib has no root `LICENSE` |
| 3 | go-mcp-lib's `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md` waits for `v0.1.0`, the exit of P7; every form it needs is P4 work | 0001 PLAN P7 "`v0.1.0` contents"; 0030 S22 |
| 4 | 5 report items are neither decided nor dismissed | section "Reports against records" |
| 5 | 15 statements in `README.md`, `doc.go`, `docs/README.md`, `docs/architecture.md` and `CHANGELOG.md` are false, stale or missing at HEAD; 14 record passages are stale | sections "Documents" and "Records" |
| 6 | A fleet host alias is written into three unpushed commits' record text | 0003 PLAN, FM2 pass 2 and pass 3; 0005 PLAN, EH1 pass 4 and EH2 pass 2 |
| 7 | Build, vet, `go fix -diff`, `go mod tidy -diff` and the records check are clean at HEAD; CI is green on the last pushed commit; no tag exists | commands above; runs `52155714895`, `52344918352` |

## Reports against records

Key: decided (row), planned (phase), built (commit), tested (test, plant).

| Item | Source | Decided | Planned | Built | Tested |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Caps in the existing token walk; single-pass rewrite deferred | 0004 P1 | 0005 B9 | EH3 | in flight | in flight; EH3-05, EH3-06, EH3-13 |
| One formatting pass | 0004 P2 | 0005 B10, out of scope with reason | none | no | n/a |
| Export-data importer; bounded `FileSet` | 0004 P3 | B11 out of scope; B12 decided | EH5 | no | planned; EH5-01 to EH5-04 |
| Generated-decoder hot spots | 0004 | 0005 X1, out of scope (S22) | E3 on the 0001 plan | no | n/a |
| `model.subschemas` allocations, repeated model walks | 0004 | **none** | none | no | n/a |
| Baselines before engine change | 0004 | 0005 B9 | EH0 | `0b61a3d` | `scripts/test_bench_runs.py` |
| `false` and `null` fidelity | 0004 H1 | 0005 F1 to F14 | EH1 | `3b7fdb3` | EH1-01 to EH1-22, 22 caught |
| JSON Schema Test Suite | 0004 H1, 0007 Q2 | ruled 2026-12-29: a new pair alongside P4 | before P4 | not drafted | n/a |
| Output confinement | 0004 H2 | 0005 C1 to C13 | EH2 | `a4db428` | EH2-01 to EH2-16, 16 caught |
| Context on public operations; `CommandContext` | 0004 H3 | 0005 B4 to B6, B14, B18, B19 | EH4 | no | planned; EH4-01 to EH4-10 |
| Load limits | 0004 H3 | 0005 B1, B7, B8, B13, B15, B16; B17 to P4; B2 out of scope | EH3 | in flight | in flight; EH3-01 to EH3-14 |
| Sealed model | 0004 | 0005 X2, out of scope, own record | none | no | n/a |
| README drift | 0004, 0007 D1, D2 | 0005 X3 (and `doc.go`, 2026-12-29) | EH6 | half (`docs/README.md`, `cc661a0`) | X3 docs check |
| `testing/synctest` | 0004 | **none** | none | no | n/a |
| Goroutine-leak profiles | 0004 | **none** | none | no | n/a |
| Strict decode, default on, exact case | 0006 | 0001 S54 | 0001 P4 step 7 | no | planned `emit.TestStrictDecodeRefusesUnknown`, `TestStrictDecodeExactCase` |
| Closed shapes the probe skipped; invert F3's case | 0006 | S54 conditions | P4 step 7 | no | planned |
| Repeated keys in closed objects | 0007 assessment | 0001 S55 | P4 step 7 | no | planned `emit.TestStrictDecodeRefusesDuplicate` |
| `<bench-host>` names two machines | 0007 Q4 | notes in both PLANs | n/a | `2dd0cdd` | n/a |
| Records tooling: line citations, index status | 0007 Q6, D5, D6 | **none** | none | no | n/a |
| `internal/util`: no test, no mutation coverage | 0007 F4 | **none** | none | no | none |
| `testdata/bench/` never created | 0007 F5 | deviation, moved to P7 | P7 step 1 | no | `bench_gate.py` |
| `v0.1.0` forms for go-mcp-lib 0030 | 0007 assessment | widened 2026-12-29 | P7 exit | no | P7 scratch check |

Recorded follow-ups with no phase or row: two unreachable `if r.table == nil` guards (`model/rules.go` lines 146 and
174); a crashed test binary counted as killed by `classify` (0003 PLAN, FM2 pass 3); a Windows flake of the detached
driver test, `check_goos_tests.py` misses and a `mutate_merge.py` message (0003 PLAN, FM2 pass 1); untested cleanup
after a failed `MkdirAll` (0005 PLAN, EH2 pass 4); a Windows laptop's invalid mutation outcomes (0001 PLAN, P2 review
fix pass 2).

## Records against the tree

| Record, phase | Actual | Passes | Plants |
| :--- | :--- | ---: | :--- |
| 0001 P0, P1 | done (`3337d8d`, `9bfe421`) | 3, 4 | P1 18 |
| 0001 P2 | final parity 0 FAIL (2026-12-27); `0efa4f0`, `d3b21cc`, `cf0ed33`; no closing entry | 3 + 2 review fix + closures | P2 46 |
| 0001 P3 to P7 | not started, not approved | 0 | none |
| 0002 | implemented (`5f91c74`) | 1 | scratch only |
| 0003 FM0, FM1 | done (`83794ea`, `6d7a4e9`) | 1, 3 | FM1 51 |
| 0003 FM2 | `cc661a0`; equivalence passed on 1,777 of 3,017 sites by ruling; steps 7 and 9 wait for dotfiles' host-lock record | 6 | FM2 18 |
| 0003 FM3, FM4 | approved, not started | 0 | none |
| 0005 EH0, EH1, EH2 | `0b61a3d`, `3b7fdb3`, `a4db428` | 2, 4, 4 | EH0 1, EH1 22, EH2 16 |
| 0005 EH3 | pass 1 stopped on two cases, ruled; pass 2 in flight | 1 + | EH3 14 (uncommitted) |
| 0005 EH4 to EH6 | not started | 0 | none |

Plants at HEAD: 172, no duplicate id. No `plants.py --all` has run since EH1 changed code that P2 plants anchor; that
every earlier plant is still caught is not verified here. 0005's "Pass budget" asks a dated deviation entry for a
third pass; EH1 and EH2 each ran four, with the owner's word quoted, and no such entry.

Sequencing is coherent as written (EH3 to EH6, FM3 alongside, FM4 after 0005 and before the first G-mutate of the
0001 plan, the test-suite pair before P4, then P3 to P7). Three gaps: 0003 assumes P3 runs the next G-mutate, but P4
may start first; sharded G-mutate waits for the dotfiles host-lock record; and P3's licence seam has no record. go-mcp-lib
0030's lines on repeated keys still cite S54 and call the `v0.1.0` contents line unchanged; that is go-mcp-lib's to
correct. acp-go-sdk2 parity last held at EH2 pass 4 ("920 files compared, identical").

## Documents against HEAD

| # | File and line | Statement | Correction |
| :--- | :--- | :--- | :--- |
| R1 | `README.md` 6-7 | "no engine code yet" | the engine packages exist (X3, EH6) |
| R2 | `README.md` 3-4 | Go types to schema, present tense | phase P5, not built |
| G1 | `doc.go` 9-13 | "This package holds no code. The engine packages (load, model, codec, emit, output, reflector, toolschema and cli) arrive in later phases" | four exist, four do not (X3, EH6) |
| I1 | `docs/README.md`, 0001 MADR row | amended through 2026-12-27 | S54 (2026-12-28) and S55 (2026-12-29) |
| I2 | `docs/README.md`, 0001 PLAN row | P2 final parity only | the 2026-12-28 and 2026-12-29 amendments; P3 to P7 not approved |
| I3 | `docs/README.md`, 0003 PLAN row | FM2 committed | FM2 steps 7 and 9 wait; FM3, FM4 not started |
| I4 | `docs/README.md`, 0005 MADR row | rulings of 2026-12-28 | rows C12 and C13 |
| I5 | `docs/README.md`, 0005 PLAN row | "EH2 to EH6 wait" | EH2 complete (`a4db428`); EH3 started |
| I6 | `docs/README.md`, 0007 row | "none ruled" | four items ruled 2026-12-29 |
| A1 | `docs/architecture.md` 90 | C13 refuses `_gen.go` and `_gen_test.go` segments | any segment ending in `.go`, ASCII case-folded, since EH2 pass 4 |
| A2 | `docs/architecture.md` 236-238 | "Linux runs the rest" | `test-scripts` runs on every OS (`ci.yml`, "script tests") |
| A3 | `docs/architecture.md`, Tree | scripts and test data | add `scripts/bench_runs.py`, `testdata/stubgo/`, `testdata/term-rules.txt`, `engine_test.go` |
| A4 | `docs/architecture.md` 10-12 | Go struct to schema covered | planned (P5); the file's own last section says so |
| A5 | `docs/architecture.md` 32, 35 | `load`, `output` rows | `HasConst`, `HasDefault`, `ClearDefault`, `BoolSchema`, `DecodeStrict`, `DuplicateKey`; `FindGoMod` and the two sentinels |
| C1 | `CHANGELOG.md` 45-47 | C13 as `_gen` names only | add the `.go`-named folder refusal |

## Records against themselves

| # | Record | Stale passage |
| :--- | :--- | :--- |
| 1 | 0001 MADR | no Amendments bullet for S55; front-matter date |
| 2 | 0001 PLAN | "44 state-table rows" (55) |
| 3 | 0001 PLAN | S10's test name (the execution record names the real one) |
| 4 | 0001 PLAN | the P2 Files pointer names "Deviations"; the entry is "Amendment, 2026-12-29" |
| 5 | 0001 PLAN | the row-to-test note names S54 in P4 step 7, not S55 |
| 6 | 0001 PLAN | no P2 closing entry |
| 7 | 0003 MADR | "The PLAN stays `proposed`" |
| 8 | 0003 PLAN | "This PLAN awaits the owner's approval" |
| 9 | 0003 PLAN | plant list stops at FM1-33 and FM2-14 (51 and 18 exist) |
| 10 | 0003 PLAN | no FM2 status line |
| 11 | 0005 PLAN | "49 rows, 35 decided", "47 declared plants" (51 rows, 37 decided) |
| 12 | 0005 PLAN | Plants table lacks EH1-13 to EH1-22; "12 in EH1"; two diverged totals (declared: 67 in `plants.json` plus EH6-01) |
| 13 | 0005 PLAN | Execution Record opening: EH0 "not closed", "EH2 to EH6 have not run" |
| 14 | 0005 PLAN | no "Pass budget" deviation entries for EH1 and EH2 passes 3 and 4 |

## Codebase

- `go build ./...`, `go vet ./...`: exit 0 at HEAD and in the working tree. `go fix -diff ./...`: no output.
  `go mod tidy -diff`: exit 0. `check_records.py --check-all`: exit 0; `--next` is `0008`.
- Exported API matches the seam rows SM01 to SM20 and rows C1, C10, F5, F6, S52, except `output.FindGoMod`, exported
  and named by no row. The five public operations take no `context.Context` yet (EH4).
- No `TODO` or `FIXME` in engine, plug-in, mutate, util or script files. Dead code: the two guards above.
- 76 row tests looked up by name: 75 found; S10's under the name its execution record gives.
- Still present by decision: the double format (B10), the process-global source importer (EH5), `exec.Command` in
  `Check` (EH4), the later loader passes (B9).

## Repository

- 8 commits unpushed. CI on `cf0ed33`: push run and weekly run both `success`. No tag. Issue #1 open.
- A pre-push run needs, besides 0005's list (three-OS `make ci-local` with `test-scripts`, parity on three, the C10
  leg and path set, `go mod tidy -diff`, the identifier scan and the disclosure guard): EH3 committed or excluded; the
  Windows fix to `internal/mutate`'s git helper landed; the Linux race repeat of `TestStagedRun` and
  `TestRunAllInterrupted`; the host alias out of the outgoing history.

## Candidate decisions

None is ruled. Recommended option first.

1. **The host alias in unpushed history.** (1) Rewrite the unpushed range with fixups and re-point the 57 hash
   citations in a final commit; (2) a redaction commit on top, which still publishes the alias in history; (3) treat
   it as non-identifying.
2. **Approval of P3 to P7.** (1) P4 first, once 0005, FM4 and the test-suite pair are done, with go-mcp-lib's licence
   record written now; (2) P3 and P4 together, waiting for the licence; (3) hold 0001 until the pre-push run.
3. **What go-mcp-lib 0030 waits for.** (1) An interim `v0.1.0` after P4, P7's tag retitled `v0.2.0`; (2) keep
   `v0.1.0` at P7; (3) go-mcp-lib pins a pseudo-version after P4.
4. **The five undecided report items and the homeless follow-ups.** (1) One dated 0005 and 0003 amendment giving each
   a disposition; (2) a separate hygiene pair; (3) leave them as report text.

## Evidence

Scratch only, never committed: the HEAD snapshot, the build, vet, fix, tidy and records logs, the API listings, the
plant counter, the test-name lookup and the GitHub run listing.
