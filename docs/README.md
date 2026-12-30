# Documentation

This tree holds three kinds of document:

- reports that measured something;
- the decisions behind the work;
- guides you follow to do a thing.

- **[architecture.md](architecture.md)** — how the pieces fit together, as they are now: the module, its
  engine, gates and CI.
- **[guides/](guides/)** — task-shaped walkthroughs: [skill-authoring.md](guides/skill-authoring.md).
- **[decisions/](decisions/)** — numbered MADR/PLAN pairs. The founding decision is
  [0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md).
- **[reports/](reports/)** — what was observed, deciding nothing. The first report is
  [0004-REPORT-engine-performance-and-hardening-assessment.md](reports/0004-REPORT-engine-performance-and-hardening-assessment.md).

## Records

| Number | Kind | Record | Status |
| :--- | :--- | :--- | :--- |
| 0001 | MADR | [Share one Go-stdlib schema generator across the fleet, split out of acp-go-sdk2's generator](decisions/0001-MADR-shared-go-stdlib-schema-generator.md) | accepted; rows S47, S48, S49 and SM18 amended through 2026-12-27; keyword-table pointers 2026-12-28 and 2026-12-29; S54 added and decided 2026-12-28; S55 and the interim-tag amendment 2026-12-29 |
| 0001 | PLAN | [Implement the shared Go-stdlib schema generator](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md) | in-progress; P0 to P2 done (P2 final parity 0 FAIL, 2026-12-27); amended 2026-12-28 and 2026-12-29 (S54, S55, `testdata/bench/` moved to P7, interim `v0.1.0` after P4, P7 tags `v0.2.0`); P4 approved 2026-12-29, to start after 0005, 0003's FM4 and 0009's acceptance; P3 and P5 to P7 not approved |
| 0002 | MADR | [Make plants.py report a plant's position in the file](decisions/0002-MADR-plants-phase-names-file-index.md) | accepted 2026-12-24; rows I1 to I3 decided, no open row |
| 0002 | PLAN | [Implement: Make plants.py report a plant's position in the file](decisions/0002-PLAN-plants-phase-names-file-index.md) | implemented 2026-12-24 (pass 1: 3 tests red then green, 3 plants caught) |
| 0003 | MADR | [Make G-mutate runs fast: staged test selection over each mutant's reverse test dependencies, sharded runs, and every FAIL confirmed by the reference method](decisions/0003-MADR-fast-mutation-runs.md) | accepted 2026-12-27; no open row; the missing-case review has run and the owner ruled all 9 cases; F45 and F46 amended 2026-12-27 for dotfiles 0056's rulings; 2026-12-29: F36 reads "the first of P3 and P4" |
| 0003 | PLAN | [Implement fast G-mutate runs: staged closure selection, sharded runs, confirmed FAILs](decisions/0003-PLAN-fast-mutation-runs.md) | in-progress; approved 2026-12-27 (FM0, then "Yes, FM1 to FM4"); FM0 done; FM1 pass 1 committed 2026-12-27; FM2 passes 4 to 6 (stage-0 build, 2026-12-28) committed as `4490561`; equivalence passed on 1,777 of 3,017 sites by ruling; sharded runs wait on dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`; FM3 and FM4 not started (follow-ups added 2026-12-29) |
| 0004 | REPORT | [Engine performance and hardening assessment](reports/0004-REPORT-engine-performance-and-hardening-assessment.md) | observed 2026-12-27; follow-up issue [#1](https://github.com/maccavelli/go-schemagen/issues/1); recommendations not approved |
| 0005 | MADR | [Correct value-schema fidelity, confine output paths, and apply the already-decided load caps before P3 or adoption](decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md) | accepted 2026-12-28; grounding review 2026-12-28 corrected 10 claims and added 9 rows; owner ruled F3, C10, B9, B12 and B15 on 2026-12-28 (B20 added); C12 ruled 2026-12-28; C13 and B21 2026-12-29; EH3 rulings and the dispositions of the unreflected report items 2026-12-29; no open row |
| 0005 | PLAN | [Implement value-schema fidelity, output-path confinement and the decided load caps in the public engine](decisions/0005-PLAN-public-engine-fidelity-confinement-and-bounds.md) | in-progress; approved 2026-12-28; EH0 closed (closure commit 8e0012f: citations re-read, no drift; toolchain premises hold; E1/E2 baseline recorded; 0001 pointers landed; EH0-01 caught); EH1 complete 2026-12-28 in four passes (F1 to F8 and F11 to F14 tested; null branches refused unless proven; key presence read from decoded keys; refusals carry JSON Pointers; EH1-01 to EH1-22 caught; ACP output unchanged); EH2 complete 2026-12-29 in four passes (`6e43454`; EH2-01 to EH2-16 caught); EH3 complete 2026-12-29 in five passes (`f96e517`; load and build bounds; EH3-01 to EH3-25 caught); EH4 complete 2026-12-30 in two passes (context on every public operation; EH4-01 to EH4-12 caught); EH5 and EH6 wait |
| 0006 | REPORT | [Strict decode of closed objects: should it be on by default, everywhere?](reports/0006-REPORT-strict-decode-default.md) | observed 2026-12-28; ACP schemas hold 0 closed objects and the strict-decode probe regenerates acp-go-sdk2 byte-identically (920 files); owner ruled S54 "On everywhere, follows schema (Recommended)" on 2026-12-28, conditional on that empty diff, which holds |
| 0007 | REPORT | [Ecosystem and standards assessment: Go stdlib JSON Schema engines](reports/0007-REPORT-ecosystem-and-standards-assessment.md) | observed 2026-12-28 at `78310a4`; re-grounds the engine and records at HEAD (loader still multi-pass, double format and shared importer as 0005 B9 to B12 decide; `testdata/bench/` absent; root `README.md` and `doc.go` still deny the engine); corrects 0004's E2 per-definition unit (2.9 to 4.4 ms, not microseconds); lists index and benchmark-host alias drift; sibling practice in codex, goose, opencode, kilocode and pi proven by path and line; six candidate questions (next record, JSON-Schema-Test-Suite gate, interpreter scope, benchmark-host alias, reproducible strict-decode probe, records tooling); Q2 ruled 2026-12-29 (answered by 0009's in-house corpus), the `doc.go` and `testdata/bench/` items ruled and S55 decided from its assessment; records tooling handed to the coordinator |
| 0008 | REPORT | [Repository assessment, 2026-12-29: reports against records, records against code, docs against HEAD](reports/0008-REPORT-repository-assessment-2026-12-29.md) | observed 2026-12-29 at `e246692` (EH3 pass 2 and the Windows git fix in flight, not assessed); 0005 and 0003 on plan (EH0 to EH2, FM1, FM2 committed); 0001 P3 to P7 not approved and P3's licence seam unrecorded, so `v0.1.0`, which go-mcp-lib 0030 waits for, has no path; 5 report items neither decided nor dismissed; 15 document statements and 14 record passages stale; a host alias in three unpushed commits; build, vet, `go fix -diff`, tidy and records checks clean; CI green on `cf0ed33`, no tag; four candidate decisions, all ruled 2026-12-29; several findings since superseded (dated note in the report) |
| 0009 | MADR | [Test the engine against an in-house conformance corpus, hand-written and traced to the keyword table and the decided rows, built alongside P4](decisions/0009-MADR-in-house-schema-conformance-tests.md) | accepted 2026-12-29; replaces the withdrawn JSON-Schema-Test-Suite draft on the owner's words "We need to write our own tests. I do not want this additional dependency." and "I do not want to use this suite" (C-1's "New record, built alongside P4" superseded for the source of the tests only); rows CT1 to CT28, none open: Go table tests, inside `go test ./...`, other local `$ref` forms refused, regressions block the tag and gaps do not |
| 0009 | PLAN | [Implement the in-house schema conformance corpus alongside P4](decisions/0009-PLAN-in-house-schema-conformance-tests.md) | accepted: approved 2026-12-29 ("Approve, start with P4"), waiting for P4; phases CN0 (re-ground), CN1 (case format and coverage check first), CN2 (harness, baseline, structure group), CN3 and CN4 (keyword groups and interactions), CN5 (alongside P4); not started |

## I want to…

| I want to… | Start here |
| :--- | :--- |
| understand how this fits together | [architecture.md](architecture.md) |
| know the rules agents follow in this repository | [CLAUDE.md](../CLAUDE.md) |
| know why this module exists and what it decides | [0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md) |
| run every check CI runs, before a push | `make ci-local`; the list is in [architecture.md, Gates](architecture.md#gates) |
| run the checks before staging | `make pre-add-check` |
| check the module, the toolchain pin and the licence files | `make module-check` (`scripts/check_module.py`) |
| see that every plant of a phase is caught | `make plants PHASE=P1` (`scripts/plants.py`, plants in `testdata/plants.json`) |
| check the scratch source clones a phase reads | `python3 scripts/check_sources.py --root <dir>` |
| check that CI and `make ci-local` run the same targets | `make ci-steps-check` (`scripts/check_ci_steps.py`) |
| compare a split engine's mutation run with the lift's, site by site | `python3 scripts/mutate_parity.py` (see [architecture.md, Gates](architecture.md#gates)) |
| measure a benchmark by row S43's method (11 runs, first discarded, median and spread of the other 10), warm or cold | `python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package internal/parity/cmd/paritygen` (`scripts/bench_runs.py`; baseline in [0005-PLAN](decisions/0005-PLAN-public-engine-fidelity-confinement-and-bounds.md), EH0) |
| see the measured performance and hardening findings | [0004-REPORT-engine-performance-and-hardening-assessment.md](reports/0004-REPORT-engine-performance-and-hardening-assessment.md) |
| see where the records, the code and the documents stood on 2026-12-29 | [0008-REPORT-repository-assessment-2026-12-29.md](reports/0008-REPORT-repository-assessment-2026-12-29.md) |
| know how the engine will be tested for conformance | [0009-MADR-in-house-schema-conformance-tests.md](decisions/0009-MADR-in-house-schema-conformance-tests.md) |
| know what issue #1 should change, and what it should not | [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md) |
