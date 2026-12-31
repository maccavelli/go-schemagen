---
status: "in-progress"
date: 2026-12-31
associated-madr: "0005-MADR-public-engine-fidelity-confinement-and-bounds.md"
---
# Implement value-schema fidelity, output-path confinement and the decided load caps in the public engine

Associated MADR: [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md)

~~This PLAN is proposed. It approves no implementation until the owner approves it; then `proceed`, `execute the plan`
or `do phase EHn`.~~ *(Approved 2026-12-28. The owner approved this PLAN on 2026-12-28: "Approve; start after FM2
lands (Recommended)", then "approved to start go-schemagen 0005 plan whenever possible". Phase EH0 ran on that word
in pass 1, 2026-12-28, and left its own artifacts uncommitted and its exit incomplete; it is not closed.)* *(Closed 2026-12-28 by `8e0012f`; see "EH0 closed" in the Execution Record.)*

*(Re-grounded 2026-12-28 at `4490561`: FM2 is committed as `4490561`, passes 4 to 6; the prerequisite below is met, and EH1 still waits for the EH0 closure commit.)* *(Status and review note, 2026-12-28: as of the pre-EH1 review, FM2 pass 4 is still uncommitted and EH0's closure
commit has not landed. Phases EH1 to EH6 start only after both the FM2 pass 4 commit and the standalone EH0 closure
commit; see "Prerequisites" and EH0 step 10. Pre-EH1 review amendment, 2026-12-28: aligned EH3's loader and ACP
run-input design with B8, B9 and B14 so direct `ParseManifest`/`parseMeta` duplicate checks survive and physical
inputs are read once per run; threaded the held generation's `FileSet` and router through EH5's helpers so
non-GOROOT imports never reach a shared importer while every host-check pass uses one source importer; made plants
EH4-05 and EH4-06 deterministic; added EH0 closure step 10. MADR rows F14, B4, B5, B8, B9, B12, B13, B14 and B16 and
C4 were amended in the same change.)*

It was drafted on 2026-12-28 on the owner's word "yes commit them and draft the 0005 plan". Phase names are `EH0`
to `EH6` (engine hardening), chosen so they collide with neither the 0001 PLAN's `P1` to `P7` nor the 0003 PLAN's
`FM0` to `FM4`; `testdata/plants.json` uses them as the `phase` field.

## Grounding Reference

- The MADR above: accepted 2026-12-28, with ~~49 state-table rows: 35 `decided`~~ 52 state-table rows *(2026-12-29: C12, C13 and B21 added)*: 38 `decided`, 14 `out of scope`, none `open`. The
  owner's rulings on F3, C10, B9, B12 and B15 are quoted in its "Owner rulings, 2026-12-28". Its "What a later PLAN
  has to re-ground" is this PLAN's phase EH0.
- [0004-REPORT-engine-performance-and-hardening-assessment.md](../reports/0004-REPORT-engine-performance-and-hardening-assessment.md):
  the observations the MADR assessed. Its percentage cuts (30% fewer E2 allocations, 20% fewer E2 bytes, 20% less
  cold E1 time) are not gates here: the MADR rules them unmeasured under S43 (decision drivers; rows B10, B11, X1).
- [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md): rows S11 (line
  558), S21 (568), S22 (569), S38 (585), S40 (587), S43 (590), S47 (594), S49 (596) and S50 (597); the keyword table's
  `additionalProperties` entry (line 169) and `unevaluatedProperties` entry (line 174); E1's accepted target (line
  454) and the corpus, runs and noise rule (line 463).
- [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md): the gate table
  (lines 154 to 175, G-test to G-bench), whose names this PLAN reuses, and its S21 and S43 rows (lines 212 and 234).
- [0003-PLAN-fast-mutation-runs.md](0003-PLAN-fast-mutation-runs.md): the phases that share files with this PLAN (see
  "Interactions").
- Tree: `HEAD` `8b7c6b8`. *(Re-grounded 2026-12-28 at `4490561`: `git diff --quiet 8b7c6b8 4490561 --` over the engine, ACP plug-in, stub, build files, root `README.md` and both 0001 records exits 0, so every engine citation stands as EH0 read it.)* Between the MADR's baseline `837a14e` and `8b7c6b8` only three documentation files changed
  (`git diff --stat 837a14e 8b7c6b8`: `docs/README.md`, the MADR, the report), so every engine line the MADR cites
  stands at `8b7c6b8` as the MADR read it. Checked while drafting on 2026-12-28; EH0 checks again at its own `HEAD`.
- Facts found while drafting, which EH0 confirms and the phases named below act on:
  - The stub `go` at `testdata/stubgo/main.go` answers only `go env GOVERSION` and a `noop` mode; it records no call
    and starts no helper (lines 1 to 12 and 33 to 39). Rows C4, C10 and B5 assume a stub that records its calls and
    one that starts a helper. EH2 adds a recording mode and EH4 a helper mode; the existing modes do not change.
  - The MADR's word "session" (B8) is a protocol term: `testdata/protocol-terms.txt` line 24, matched as a substring
    with case folded over every Go file of the module outside `internal/parity/` by `TestEngineHasNoProtocol`
    (`engine_test.go` line 112, row S47). The B8 object therefore takes a neutral name in engine code. This PLAN calls
    it `load.Loader`; a builder who picks another name records it. The same sweep refuses `request`, `response` and
    `client` in engine comments, so new engine text says "caller".
  - `output.TestCheckConcurrently` starts at `output/check_test.go` line 156 and `model.TestBooleanSchema` at
    `model/rows_test.go` line 184; the MADR's ranges (154 and 182) start at their doc comments. Not drift.

## Prerequisites

- The MADR is `accepted` (done). The owner approves this PLAN.
- Record 0003's FM2 pass 4 is committed *(met 2026-12-28: `4490561`, FM2 passes 4 to 6)* (at the 2026-12-28 pre-EH1 review it is still uncommitted in `internal/mutate/*`,
  `scripts/mutate_*`, `testdata/plants.json`, `docs/README.md`, `docs/architecture.md` and the 0003 records). Until then
  another agent edits shared files in this tree.
- **EH0 closure is complete and committed** (`EH0` marked closed in "Execution Record" with its commit hash). Closing
  EH0 includes its `testdata/plants.json` entry and `make plants PHASE=EH0` green, the `docs/README.md` rows, and
  `make pre-add-check` exit 0, committed by itself (EH0 step 10) after FM2 pass 4's commit. No phase EH1 to EH6 starts
  before that commit exists.
- One agent works in the tree at a time. The coordinator serialises 0005's phases with 0003's FM3 and FM4. Staging for
  any 0005 commit names the phase's paths explicitly; never `git add -A` or `git add .`, and never stage an FM2 path.
- A scratch clone of acp-go-sdk2 at the commit `testdata/sources.json` records, for G-parity
  (`make parity ACP_CLONE=<scratch clone>`), outside the tree.
- The benchmark host for EH0 and EH5, written `<bench-host>` here, is the same host for both phases: this macOS
  machine, darwin/arm64, Apple M1 Pro (10 logical CPUs, Go 1.27.5). The execution record names it by GOOS, GOARCH
  and CPU model and its 1/5/15-minute load averages, never by host name. EH5's E1 comparison runs on `<bench-host>`,
  not on the per-pass `pick-host` test host, through the same runner mode (`run-heavy` locally on `<bench-host>`) as EH0. *(Note, 2026-12-29, from the 0007 report's assessment: this is not the `<bench-host>` of 0001-MADR-shared-go-stdlib-schema-generator.md row S48 and the 0001 PLAN (the first Windows laptop, 32 CPUs, which holds the G-mutate reference side and P0's generation baselines): the two placeholders name different machines, and `M` is compared only with runs on this macOS machine.)*

## Goal

Build the MADR's ~~35~~ 38 *(2026-12-29)* decided rows in the public engine (`load`, `model`, `emit`, `output`) and the ACP plug-in's call
sites: new behavior seen failing first, unchanged behavior pinned green and proven by its plant, every plant caught,
ACP output byte-identical, and the path and cancellation cases green on macOS, Linux and native Windows before the push. Then the public engine refuses value
schemas it would have widened, writes only inside its output root, applies S43's load caps with a location, and
takes a context on every public operation, before P3 or an adopter uses it.

## Scope

**In:**

- `load`: presence of `const` and `default` (F5, F6, F12); S43's load caps in the existing token walk (B1, B7, B9,
  B15); one run-owned loader (`load.Loader`), `Loader.Acquire` and `Loader.DecodeSchema`, and byte budget (B8); a context on
  `ParseSchema` and the loader methods (B4, B18). Exported `ParseSchema` and `DuplicateKey` self-check as today; `Loader`
  decode helpers never re-walk bytes `Acquire` already walked.
- `model`: the value-schema refusals and the null placements (F2 to F6, F11 to F14); memoized `$ref` hops and the
  on-path pointer-cycle/depth bounds (B13, B16); a context on `Build` (B4, B18, B19).
- `emit`: a context on `Render` and `RenderFile` (B4, B14, B18). Emit's generated output does not change.
- `output`: the path contract and its sentinels (C1, C10), rooted `Write` (C2, C3), `Check`'s preflight, overlay keys
  and scratch names (C4, C5), cancellation (B4 to B6), the importer generation (B12, B19).
- The ACP plug-in and its command, for call sites and the shared loader only: `internal/parity/acp/acpload`
  (`meta.go` including `parseMeta`/`decodeMeta` and `inputs` run-input cache, `manifest.go` including `ParseManifest`/`decodeManifest`
  and `buildManifest`/`ManifestReproduces`/`readRawDefs` cache reuse, `promote.go`), `internal/parity/acp/acpmodel/plugin.go`,
  `internal/parity/acp/acpemit` (`layout.go`, `unstable.go`), `internal/parity/cmd/paritygen/main.go` (one shared input
  object across `loadSchema` and `renderUnstable`), and their tests (existing `acpload` unit tests keep their signatures
  through compatibility wrappers); one new engine case, `accept-null-const-member.txtar`.
- Test tooling: `testdata/stubgo/main.go` (new modes only), `testdata/plants.json` (phases EH0 to EH5),
  `testdata/goos-gated-tests.txt` (entries for OS-gated tests the phases add), and a benchmark runner,
  `scripts/bench_runs.py` with `scripts/test_bench_runs.py` (EH0).
- Records and documents: dated pointers into the 0001 MADR and PLAN (EH0); doc comments, `docs/architecture.md`,
  `docs/README.md`, the root `README.md` (X3) and `CHANGELOG.md` (every phase's docs step).

**Out:**

| Row or item | Why it is out |
| :--- | :--- |
| F9 | No uninhabited Go type; F2's refusal is the contract until a later record designs one |
| F10 | No JSON Schema Test Suite run; the suite covers keywords the generator refuses by policy |
| C6 | A plug-in runs as the process; confinement is a path contract, not a sandbox |
| C7 | Two `Write` calls on one directory get no new atomicity guarantee |
| C8 | P3's journaled publish: P3 reuses C1 to C3 and C10 and extends their tests when its PLAN is amended; nothing is built here |
| C9 | External `$ref` files stay refused (`model/schema.go` lines 507 to 511); no file loader is added |
| C11 | `enginetest.CopyRuntime` and `enginetest.LoadPackage` are test support with adopter-chosen names |
| B2 | No node-count or definition-count cap: S43 set no such number |
| B3 | Generated `Validate` recursion cap changes generated bytes (S38); it stays on the 0001 plan |
| B10 | One formatting pass: a render change can move bytes; revisit after an S43 baseline |
| B11 | Export-data importer: no differential shown; not a gate |
| B17 | The 4,096-byte `pattern` cap lands with P4's `pattern` keyword |
| B20 | `enginetest`'s own importer hands packages across calls; a reset would split type identity |
| X1 | `foldKeys`, map-validation sorting and streaming `skipInvalid` change generated source (S38) |
| X2 | Sealing `*Model` needs its own record (S47 keeps hooks mutable) |
| other | `internal/mutate`, `scripts/mutate_*`, the 0003 records; any tag; any change to generated bytes (S22) |

## How ACP output stays byte-identical

The MADR promises that ACP output and inventory do not move (row F8; rows S11, S38). It holds by construction: the
pinned ACP schemas contain no form this PLAN changes (no schema-position `false`, no `const: null`, no `default: null`,
no `additionalProperties: false`, no `unevaluatedProperties: false`, nesting at most 11, 7 `enum` lists of one entry,
five files of 853,727 bytes; measured in the MADR). Every phase proves it, and a difference in any check is a stop
(S22), never a fix inside the phase:

1. `TestGeneratedFilesUpToDate` and `TestGoldenDeterministic` (`internal/parity/cmd/paritygen`) pass inside
   `make test`: the committed `*_gen.go` files and their inventory compare byte for byte with an in-memory render.
2. `make parity ACP_CLONE=<scratch clone>` exits 0 on the phase host: G-parity, row S38's bytes, inventory, no
   carriage return and the toolchain gate.
3. `git diff --stat HEAD -- '*_gen.go'` prints nothing, and `git status --porcelain --
   internal/parity/cmd/paritygen/testdata/engine` lists only new (`??`) case files. No existing engine case changes:
   F3 and F6 name `accept-additional-properties.txtar` and `accept-default-null.txtar` unchanged.
4. Plant EH1-08 changes one ACP output byte and must be caught, so the gate is seen to fail.

The pre-push run repeats checks 1 and 2 on macOS, Linux and native Windows (G-3os).

## Phase order and why

| Order | Phase | Rows | Why here |
| :--- | :--- | :--- | :--- |
| 1 | EH0 re-ground, baseline, records | X4, and B9's baseline | B9 requires the E1 and E2 baseline before any loader or importer change; drift must be named before any edit; the 0001 pointers are the MADR's "first records step" |
| 2 | EH1 fidelity | F1 to F8, F11 to F14 (F14's model half) | The silent wrong-code bugs, the most severe class; `model` and `load`'s presence path only, so the smallest diff and no signature change |
| 3 | EH2 confinement | C1 to C5, C10 | Writes and deletes outside the output root, the next most severe; `output` only, disjoint from EH1's files |
| 4 | EH3 bounds | B1, B7, B8, B9, B13, B15, B16, F14's load half, B14's loader half | Changes `load`'s acquisition and walk and the ACP plug-in's reads; after EH1 because both edit `load/load.go` (EH1 `splitNode`, EH3 `DuplicateKey` and `ParseSchema`) and both are serial |
| 5 | EH4 context | B4, B5, B6, B14's `RenderFile` half, B18, B19's model half | Every public signature and every call site changes; after EH2 and EH3 so each checkpoint is placed once, in the rooted `Write` (B6) and the capped walk and loader (B4), rather than placed and moved |
| 6 | EH5 importer | B12, B19's `Check` half | Needs `Check`'s context and the pause hook; its E1 comparison is against EH0's baseline on the final engine, so it lands last of the code |
| 7 | EH6 documents and close | X3 | Corrects the false sentences once the engine's contracts are final; ~~`docs/README.md` and `docs/architecture.md` are 0003's files until FM2 pass 4 lands~~ FM2 landed at `4490561`; FM4 still edits both files and the 0001 records, so it runs after 0005 or with a re-ground of 0005's 0001 citations *(2026-12-28)* |

EH1 and EH2 touch disjoint source files and could run in two worktrees, but both append to `testdata/plants.json`
and both write `docs/architecture.md`; the PLAN runs them in order. Each phase is one commit after its gates pass.

## Row-to-test map

Every decided row maps to its named test and the phase that builds it. A test named "existing" is kept or amended as
stated, in the same commit as the code. Plant identifiers are detailed under "Plants".

| Row | Phase | Test | Plants |
| :--- | :--- | :--- | :--- |
| F1 | EH1 | existing `model.TestBooleanSchema`, true half kept; existing engine case `accept-additional-properties.txtar` (`TestOpenKeepsExtra`) unchanged | EH1-01 |
| F2 | EH1 | `model.TestFalseSchemaRefused`: a `false` case per position (definition, property, `items`, `anyOf`, `oneOf` and `allOf` member, at depth, under `not`, a fragment passed straight to `Build`) and literal `false` in a valid default, which builds; existing `model.TestBooleanSchema` false half inverted | EH1-02 |
| F3 | EH1 | `model.TestClosedObjectContract`: definition, inline object property and union variant with `additionalProperties: false` build the same model as without it; existing `TestClosedAndPlainDropExtra` (`accept-additional-properties.txtar` lines 100 to 111) unchanged | EH1-03 |
| F4 | EH1 | `model.TestNotFalseRefused`: on a definition and on a catch-all; an S32 `not` of an enum still builds | EH1-04 |
| F5 | EH1 | `model.TestNullConstMember`; new engine case `accept-null-const-member.txtar` (decode, `Validate`, routing and marshal of the null branch; a duplicate or overlapping null branch fails `Build`) | EH1-05 |
| F6 | EH1 | `model.TestNullDefaultPlacement` (absence, explicit null, supplied value; a non-nullable string and a nullable type with a non-null const refused); existing `load.TestDefaultKeepsDigits` amended to assert presence with the nil value; `accept-default-null.txtar` unchanged | EH1-06 |
| F7 | EH1 | existing engine cases `accept-null-variant.txtar`, `accept-null-member.txtar`, `accept-nullable.txtar` unchanged | EH1-07 |
| F8 | every phase | the four checks of "How ACP output stays byte-identical" | EH1-08 |
| F11 | EH1 | `model.TestUnevaluatedFalseRefused` (at a catch-all and outside one; the `true` catch-all of `accept-catch-all-variant.txtar` still builds); existing `load.TestParseSchemaKeepsModeledKeywords` unchanged | EH1-09 |
| F12 | EH1 | `model.TestNullPlacementsRefused`: unsupported placements and assertion conflicts, through direct `Build` and loaded input, and a const or default copied through `load.DeepCopyDefinition` and `acpload.MergeManifest` | EH1-10 |
| F13 | EH1 | `model.TestClosedEmptyObjectNotMap`: property, `items` and map-value cases refused; the definition case builds | EH1-11 |
| F14 | EH1, EH3 | `model.TestRefusalOrderDeterministic` (EH1) and `load.TestLimitErrorOrder` (EH3, refusals from the token walk only; existing `refuse-keyword-case.txtar` pins `exactKeys`'s sorted-key order): two walk violations, the same one reported across 20 runs; OS sameness by G-3os | EH1-12, EH3-11 |
| C1 | EH2 | `output.TestPathContract` (valid root and child paths; non-canonical forms; Unix and Windows spellings, asserted identically on every OS; a rejected layout reported before the root is opened); existing `output.TestWriteStagingFailureReplacesNothing` `sub/x_gen.go` case amended to a boundary rejection before any read | EH2-01 |
| C2 | EH2 | `output.TestRootPreflight` (root symlink; existing and missing child; in-root, outside and dangling child links; nonregular file; wrong kind; permission errors); its junction case in a `_windows_test.go` file, listed in `testdata/goos-gated-tests.txt` | EH2-02 |
| C3 | EH2 | `output.TestWriteRooted`, through the rooted-operation seam that replaces `writeWith` | EH2-03 |
| C4 | EH2 | `output.TestCheckPreflightNoToolLaunch` and `output.TestCheckOverlayKeys`, on fixtures containing `only_linux.go` so cross-compilation runs if preflight is bypassed (the recording stub `go` logs argv and copies `-overlay` to an evidence file before exit 0, since `compileFor` deletes scratch on return): no call on lexical, link or wrong-kind failure; exact replacement/deletion keys and index-only backing names on an accepted fixture | EH2-04, EH2-05 |
| C5 | EH2 | `output.TestLayoutDirsAllValidated` | EH2-06 |
| C8 | none | none in this PLAN: nothing is built; P3's PLAN extends `output.TestPathContract`, `output.TestRootPreflight`, `output.TestWriteRooted` and `output.TestPathCollisions` | none (MADR C8: no plant covers unwritten code) |
| C10 | EH2; cross-OS leg in the pre-push run | `output.TestPathCollisions`, through `Write` and `Check`, every case the MADR lists, each refusal by `errors.Is` on `output.ErrInvalidPath` or `output.ErrPathCollision` and its exact message, fixture listing and contents unchanged, stub `go` uncalled | EH2-07, EH2-08 |
| C12 | EH2 *(added 2026-12-28, pass 2)* | `output.TestUndeclaredFileDir`, through `Write` and `Check` | EH2-10 |
| C13 | EH2 *(added 2026-12-29, pass 3)* | `output.TestPathContract` generated-like folder cases, and its first-run case in an existing root *(2026-12-29, pass 4: and the `.go`-named folder cases and the Write-then-Check repro)* | EH2-13, EH2-16 |
| B1 | EH3 | `load.TestCaps`: each cap at and one past; lower and invalid overrides; instance data exempt from the enum tally | EH3-01 |
| B4 | EH4 | `load.TestParseCancel`, `model.TestBuildCancel`, `emit.TestRenderCancel`, `output.TestCheckCancel`, `output.TestWriteCancel`: an entry case (for `Write` also asserting the hook sequence starts at `entry` before any filesystem op, so a pre-stage check cannot mask a missing entry check) and checkpoint-hook cases each, side-effect counters, `context.Canceled` and `context.DeadlineExceeded` (a deadline already past) by `errors.Is` | EH4-01 to EH4-05 |
| B5 | EH4 | `output.TestCheckCancelReapsGo`: (1) `newCrossCompileCommand` with `waitDelay` seam set to a sentinel asserts `cmd.WaitDelay` equals it (decides EH4-06 immediately, no timer); (2) behavioral `Check` run with `waitDelay` seam 50 ms and a 4 s safety timer that only writes the helper's release file, asserting `Check` returned before release fired, `errors.Is(err, context.Canceled)`, direct child reaped and scratch removed; helper released and reaped in cleanup whatever happens | EH4-06 |
| B6 | EH4 | `output.TestWriteCancelPublication`: cancellation before the first rename, after it, after the first stale deletion, after the last operation | EH4-07 |
| B7 | EH3 | `load.TestBoundedAcquisition`; `load.TestNestingCap` (128 passes, 129 fails with a pointer, also under an `x-` value and a `default`) | EH3-02, EH3-03 |
| B8 | EH3 | `load.TestRunBudget`; `paritygen.TestSharedSession` | EH3-04 |
| B9 | EH0, EH3 | EH0's baseline; `load.TestCapsBeforeDecode`; `load.TestOneWalkPerInput` (schema, meta and manifest through one session each count 1 walk; a duplicate key inside a `default` object is still refused); existing duplicate-key, wrong-case, null-`deprecated`, extension and S50 cases in `load/load_test.go` and `acpload/load_test.go` (lines 153 to 161, direct `ParseManifest` duplicate check kept) and engine cases `refuse-duplicate-key.txtar`, `refuse-keyword-case.txtar`, `refuse-deprecated-null.txtar` unchanged | EH3-05, EH3-06, EH3-13 |
| B12 | EH5 | `output.TestCheckImporterLifetime` cases (a) to (d), with a spy on the shared generation's importer recording `(path, *types.Package)` results and the `importerLimit` and `afterFirstImport` seams; `output.TestCheckConcurrently` (parallel, no global seam mutation) extended with concurrent real CAS generation swaps; the E1 warm comparison on `<bench-host>` (median at most `1.10 * M`, where `M` is EH0's median re-recorded at `%.12g` precision in EH0 closure, spread at most 10%, no reset in set); *(2026-12-30, pass 2, owner: "Cache stdlib answers (Recommended)")* case (g), with the `classifyImport` seam counting the router's `build.Default.Import` calls per key | EH5-01 to EH5-03, EH5-05 *(2026-12-30)*, EH5-06 *(2026-12-30, pass 2)* |
| B13 | EH3 | `model.TestRefHopCap`: 64 and 65 hops, a branch, a cross-file merge, the S49 no-indirection cycles, productive pointer, array and map recursion, and a 20-level binary fan-out `$ref` DAG checked with a node-visit counter bounded well under 1,000 (memoized, no wall clock) | EH3-07, EH3-14 |
| B14 | EH3, EH4 | `load.TestOneWalkPerInput` meta and manifest cases through the session (EH3) and unchanged direct `ParseManifest` duplicate refusal in `acpload/load_test.go` line 159; `emit.TestRenderFileCancel` (EH4); B8's manifest case | EH3-12, EH4-08 |
| B15 | EH3 | `load.TestCaps` enum cases: 10,000 loads, 10,001 fails with the pointer, two lists of 6,000 load, 10,001 under `default` and under `x-` load, an override of 5, a manifest fragment through the loader | EH3-08 |
| B16 | EH3 | `model.TestBuildInputBounds`: self-referencing `Items` and `If` fail with the exact cycle message (not the depth message); a 129-level chain fails with the exact depth message; 128 levels build; one `*Definition` pointer shared by two properties builds (DAG, not cycle) | EH3-09, EH3-10 |
| B21 | EH3 | `model.TestEscapePointerAllocations`; E1 warm B/op median at most 263,062,374 *(2026-12-29, pass 5: enforced by `scripts/bench_runs.py` from `scripts/bench_bounds.json`, with E1's time bound)* | EH3-21 |
| B18 | EH4 | `TestNilContext` in `load`, `model`, `emit` and `output` | EH4-09 |
| B19 | EH4, EH5 | `model.TestBuildConcurrent` (EH4) and `output.TestCheckConcurrently` (EH5), both under `-race` | EH4-10, EH5-04 |
| X3 | EH6 | the X3 docs check: the root `README.md` and `docs/README.md` read at the commit hold no "no engine" sentence and no "no report exists" sentence | EH6-01 (by hand) |
| X4 | EH0 | `python3 scripts/check_records.py --check-all` | EH0-01 |

The out-of-scope rows are listed under "Scope"; none has a test in this PLAN. C9 stays pinned by today's non-local
`$ref` refusal, which no phase touches.

## Plants

Each plant is declared in `testdata/plants.json` with its phase, row, file, anchor and command, and runs through
`make plants PHASE=EHn` in a scratch clone; the work tree is never planted. The `expect` text is copied from the
failure observed when the plant is first run on the built phase, and recorded in the execution record. EH6-01 is a
documentation plant run by hand on a scratch copy.

| Plant | Row | Mutation | Caught by |
| :--- | :--- | :--- | :--- |
| EH0-01 | X4 | delete this PLAN's MADR | `check_records.py --check-all`: a PLAN without a same-number MADR |
| EH1-01 | F1 | the F2 check tests `BoolSchema` present instead of its value, so `true` is refused too | `model.TestBooleanSchema` true half |
| EH1-02 | F2 | omit the value-schema position check; the permissive field is generated again | `model.TestFalseSchemaRefused` |
| EH1-03 | F3 | `admitsExtra` returns true for boolean `false` | `model.TestClosedObjectContract`: every placement refused |
| EH1-04 | F4 | the catch-all skips its exclusion check for `not: false` | `model.TestNotFalseRefused` catch-all case |
| EH1-05 | F5 | drop `const` presence, so `const: null` reads as absent | `model.TestNullConstMember` and `accept-null-const-member.txtar` |
| EH1-06 | F6 | drop `default` presence, asserted through the model and the emitted default path | `model.TestNullDefaultPlacement`: the non-nullable string builds |
| EH1-07 | F7 | the null-variant detection requires `const` presence, so `type: null` without `const` is no longer a null variant | `accept-null-variant.txtar` through `TestEngineCases` |
| EH1-08 | F8 | `keepExtra` stops setting `KeepExtra` for `additionalProperties: true` | `TestGeneratedFilesUpToDate` (ACP bytes differ) |
| EH1-09 | F11 | delete the F11 refusal at the catch-all | `model.TestUnevaluatedFalseRefused` |
| EH1-10 | F12 | `load.DeepCopyDefinition` drops the presence bits | `model.TestNullPlacementsRefused` copy case |
| EH1-11 | F13 | `mapValues` returns `any` for boolean `false` | `model.TestClosedEmptyObjectNotMap` property case |
| EH1-12 | F14 | definitions are visited in map order instead of sorted order | `model.TestRefusalOrderDeterministic` |
| EH1-13 | F5 | *(Added 2026-12-28; listed here 2026-12-29.)* a type-less object with properties counts as rejecting null | `model.TestNullConstMember` |
| EH1-14 | F6 | *(Added 2026-12-28; listed here 2026-12-29.)* presence is read from the bytes again, so an escaped key is missed | `load.TestPresenceEscapedKeys` |
| EH1-15 | Issue #1 format | *(Added 2026-12-28; listed here 2026-12-29.)* a refusal's pointer drops the source name | `model.TestRefusalPointer` |
| EH1-16 | Issue #1 format | *(Added 2026-12-28; listed here 2026-12-29.)* a pointer's `~` and `/` are not escaped | `model.TestRefusalPointers` |
| EH1-17 | F6 | *(Added 2026-12-28; listed here 2026-12-29.)* a present null default is emitted as a default | `TestEngineCases/accept-default-null` |
| EH1-18 | S14 (as declared) | *(Added 2026-12-28; listed here 2026-12-29.)* `Definition` gains a field `onlyConst` never placed | `model.TestDefinitionFieldsCovered` |
| EH1-19 | F6 | *(Added 2026-12-28; listed here 2026-12-29.)* a field with a present null default loses `omitempty` | `TestNullDefault` |
| EH1-20 | F6 | *(Added 2026-12-28; listed here 2026-12-29.)* the generated nil guard of a pointer field's check is dropped | `TestNullDefaultValidate` |
| EH1-21 | S14 (as declared) | *(Added 2026-12-28; listed here 2026-12-29.)* `onlyConst` stops reading `Title` | `model.TestOnlyConstReadsEveryField` |
| EH1-22 | S14 (as declared) | *(Added 2026-12-28; listed here 2026-12-29.)* `onlyConst` stops reading `Decoding` | `model.TestOnlyConstReadsEveryField` |
| EH2-01 | C1 | the path contract skips the `..` segment check | `output.TestPathContract` |
| EH2-02 | C2 | the preflight drops its `Lstat` link check | `output.TestRootPreflight` in-root link case |
| EH2-03 | C3 | publish with `os.Rename` on joined paths instead of the rooted rename | `output.TestWriteRooted`: the seam records no rooted rename |
| EH2-04 | C4 | ~~the toolchain is launched before the preflight~~ *(2026-12-28, pass 2: a preflight failure is ignored, so the toolchain launches; the order of calls in `checkWith` cannot be planted by one small replacement)* | `output.TestCheckPreflightNoToolLaunch`: the recording stub logs a call |
| EH2-05 | C4 | the overlay backing file is named `<i>_<Name>` again | `output.TestCheckOverlayKeys`: a backing name that is not index-only |
| EH2-06 | C5 | only the selected layout directory is validated | `output.TestLayoutDirsAllValidated` |
| EH2-07 | C10 | paths are compared exactly instead of case-folded | `output.TestPathCollisions` case-only pair |
| EH2-08 | C10 | the character set admits `~` | `output.TestPathCollisions` `a~1_gen.go` case |
| EH2-09 | C10 (owner note, OPEN-1) | *(Added 2026-12-28, pass 2.)* existing entries join the compared set, so two existing entries that differ only in case are refused | `output.TestPathCollisions` existing-pair case through the seam |
| EH2-10 | C12 (owner ruling, OPEN-2) | *(Added 2026-12-28, pass 2.)* the check that a `File.Dir` is listed in `Layout.Dirs` is removed | `output.TestUndeclaredFileDir` |
| EH2-11 | C10 | *(Added 2026-12-29, pass 3.)* the folders above a `Layout.Dirs` entry are not listed for the case comparison | `output.TestPathCollisions` parent cases (on disk and through the seam) |
| EH2-12 | C10 | *(Added 2026-12-29, pass 3.)* the stale-candidate character check applies in every listed folder, not only the layout directories | `output.TestPathCollisions` root-not-in-`Dirs` case |
| EH2-13 | C13 (owner ruling, 2026-12-29) | *(Added 2026-12-29, pass 3.)* a `Layout.Dirs` segment named like a generated file is accepted | `output.TestPathContract` generated-like cases |
| EH2-16 | C13 (owner ruling, 2026-12-29: "Refuse any .go-named folder (Recommended)") | *(Added 2026-12-29, pass 4.)* a `Layout.Dirs` segment ending in `.go` (not only a generated-file name) is accepted | `output.TestPathContract` `.go`-named dir cases and the Write-then-Check repro |
| EH2-14 | C3 | *(Added 2026-12-29, pass 3.)* the temporary files staged before a failed stage are not removed | `output.TestWriteStagedFileFailureReplacesNothing` (third file fails) |
| EH2-15 | C10 | *(Added 2026-12-29, pass 3.)* the stale scan also covers the folders above a `Layout.Dirs` entry | `output.TestPathCollisions` parent-not-scanned case |
| EH3-01 | B1 | the lower-only override check is removed | `load.TestCaps` higher-override case |
| EH3-02 | B7 | acquisition reads the whole input, then checks its size | `load.TestBoundedAcquisition`: reads past the probe byte |
| EH3-03 | B7 | the walk stops counting depth inside `x-` values | `load.TestNestingCap` ignored-subtree case |
| EH3-04 | B8 | the parity manifest gets a fresh loader | `paritygen.TestSharedSession`: the combined run succeeds |
| EH3-05 | B9 | the depth count moves into `Definition.UnmarshalJSON` | `load.TestCapsBeforeDecode`: the unknown keyword is reported first |
| EH3-06 | B9 | `ParseSchema` keeps its own `DuplicateKey` call | `load.TestOneWalkPerInput`: the counter reads 2 |
| EH3-07 | B13 | the hop count resets at a flattened member | `model.TestRefHopCap` 65-hop flatten case builds |
| EH3-08 | B15 | `enum` entries are summed per document | `load.TestCaps` two-lists-of-6,000 case *(2026-12-29, pass 3: re-aimed to the single-anchor form, one decrement of the cap per entry)* |
| EH3-09 | B16 | the on-path identity set is dropped (the completed set stays) | `model.TestBuildInputBounds` exact-message assertion: the self-cycle walks to the 129-level cap and returns the depth message, not the cycle message, with no stack overflow |
| EH3-10 | B16 | the 128-level bound is dropped | `model.TestBuildInputBounds`: the 129-level chain builds |
| EH3-11 | F14 | the walk reports the last violation it finds instead of the first | `load.TestLimitErrorOrder` |
| EH3-12 | B14 | the session manifest (or meta) path calls exported `ParseManifest` (or `parseMeta`) with its `DuplicateKey` walk instead of walk-free `decodeManifest` (or `decodeMeta`) on `Acquire`d bytes | `load.TestOneWalkPerInput` manifest/meta case: the counter reads 2 (and a direct-call `ParseManifest` duplicate test still passes) |
| EH3-13 | B9 | *(Added 2026-12-29, EH3 pass 2, OPEN-1.)* the walk reads a name in `properties`, `$defs`, `patternProperties` or `dependentSchemas` as a keyword (a property named `default` hides its schema's `enum`) | `load.TestCaps` name-map cases |
| EH3-14 | B13 | *(Added 2026-12-29, EH3 pass 2, OPEN-2.)* `Build` ignores `Input.MaxRefHops` and always uses 64 | `model.TestRefHopCap` override case |
| EH3-15 | B1 | *(Added 2026-12-29, pass 3.)* a walk refusal drops the source label | `load.TestLimitErrorSource` |
| EH3-16 | B13 | *(Added 2026-12-29, pass 3.)* each definition of a cycle is closed on its own, so the count follows the order of names | `model.TestRefHopCycles` name case |
| EH3-17 | B13 | *(Added 2026-12-29, pass 3.)* the committed model's build drops `MaxRefHops` | `paritygen.TestSharedSession` run case |
| EH3-18 | B13 | *(Added 2026-12-29, pass 3.)* the unstable model's build drops `MaxRefHops` | `paritygen.TestSharedSession` unstable case |
| EH3-19 | B13 | *(Added 2026-12-29, pass 4.)* the chain refusal is returned before the cycle refusals | `model.TestRefHopCycles` many-definition group case |
| EH3-20 | B1 | *(Added 2026-12-29, pass 4.)* a walk refusal that names its file is wrapped in `parse` | `acpload.TestInputsCapsAreTheLoaders` |
| EH3-21 | B21 | *(Added 2026-12-29, pass 4.)* the escape builds a `Replacer` for every key | `model.TestEscapePointerAllocations` |
| EH3-22 | B13 | *(Added 2026-12-29, pass 5.)* any build failure of a grouped schema beats the chain refusal | `model.TestRefHopGroups` other-failure case |
| EH3-23 | B13 | *(Added 2026-12-29, pass 5.)* the hop walk stops at the first refusal | `model.TestRefHopGroups` chain-name case |
| EH3-24 | B13 | *(Added 2026-12-29, pass 5.)* every schema is treated as grouped | `model.TestRefHopGroups` no-group case (`Built` not run) |
| EH3-25 | B13 | *(Added 2026-12-29, pass 5.)* a definition that refers to itself counts as a group | `model.TestRefHopGroups` self-reference case |
| EH4-01 | B4 | omit the walk's token checkpoint | `load.TestParseCancel` mid-walk case |
| EH4-02 | B4 | omit `Build`'s checkpoint between definitions | `model.TestBuildCancel` |
| EH4-03 | B4 | omit `Render`'s checkpoint between files | `emit.TestRenderCancel` |
| EH4-04 | B4 | omit `Check`'s checkpoint before the compiler phase | `output.TestCheckCancel` |
| EH4-05 | B4 | omit `Write`'s `checkpoint("entry")` call (leaving the pre-stage context check in place) | `output.TestWriteCancel` entry case: recorded hook sequence does not start at `entry` (no staging happens in either case) |
| EH4-06 | B5 | drop `cmd.WaitDelay = waitDelay` in `newCrossCompileCommand` | `output.TestCheckCancelReapsGo` configuration subtest: `cmd.WaitDelay` is 0, not the sentinel, failing immediately with its named message (no hang, no `go test -timeout`) |
| EH4-07 | B6 | renames continue after cancellation is observed | `output.TestWriteCancelPublication` |
| EH4-08 | B14 | `RenderFile` ignores its context | `emit.TestRenderFileCancel` |
| EH4-09 | B18 | drop `Build`'s nil-context check | `model.TestNilContext`: a panic |
| EH4-10 | B19 | `Build` increments an unguarded package-level counter | `model.TestBuildConcurrent` under `-race`: a data race |
| EH4-11 | C3 | the staged temporary files are not removed when `MkdirAll` fails (step 9) | `output.TestWriteMkdirAllFailureRemovesTemps` |
| EH4-12 | B5 | `compileFor` builds its own command | `output.TestCheckCancelReapsGo` builder subtest, on its assertion |
| EH4-13 | B4 | *(Added 2026-12-30, pass 3.)* `ParseSchema`'s check before the decode ignores its error | `load.TestParseCancel` before-the-decode case |
| EH4-14 to EH4-17 | B4 | *(Added 2026-12-30, pass 3.)* one of `Check`'s four `package` checks ignores its error (the package as built, as tested, its external tests, the package under it) | `output.TestCheckCancel` `before package 1` to `4` |
| EH4-18 | B4 | *(Added 2026-12-30, pass 3.)* `Render`'s check before a build callback ignores its error | `emit.TestRenderCancel` before-a-build-callback case |
| EH4-19 | B5 | *(Added 2026-12-30, pass 3.)* the B5 test takes a connection without the helper's token | `output.TestAcceptHelperIgnoresStrangers` |
| EH5-01 | B12 | each import re-reads the current generation instead of holding the entry one | `output.TestCheckImporterLifetime` (c) |
| EH5-02 | B12 | the generation is never reset | `output.TestCheckImporterLifetime` (b) |
| EH5-03 | B12 | the router delegates non-GOROOT external imports to the shared generation's source importer instead of the per-`Check` external importer | `output.TestCheckImporterLifetime` (d): the shared-generation spy records external module imports and the second `Check` reuses the stale package |
| EH5-04 | B19 | the generation's import mutex is removed | `output.TestCheckConcurrently` under `-race`: a data race |
| EH5-05 | B12 | *(Added 2026-12-30, EH5 pass 1.)* a generation is replaced only past the limit, not at it | `output.TestCheckImporterLifetime` (b) at-the-limit case |
| EH5-06 | B12 | *(Added 2026-12-30, EH5 pass 2, owner: "Cache stdlib answers (Recommended)".)* the router skips the generation's store of standard-library answers and asks `build.Default.Import` on every pass | `output.TestCheckImporterLifetime` (g) |
| EH6-01 | X3 | put the "no engine code" sentence back into the root `README.md` on a scratch copy | the X3 docs check reports it |

~~65~~ ~~79~~ ~~81~~ ~~88~~ ~~89~~ 90 plants *(2026-12-30, EH5 pass 2: EH5-06 added, so 89 are in `testdata/plants.json` with EH5's 6, and EH6-01 by hand)* *(2026-12-30, EH5 pass 1: EH5-05 added, so 88 are in `testdata/plants.json` with EH5's 5, and EH6-01 by hand)* *(2026-12-30, EH4 pass 3: EH4-13 to EH4-19 added, so 87 are in `testdata/plants.json` when EH5's 4 land, 19 of them in EH4)* *(2026-12-30, EH4: EH4-11 (pass 1) and EH4-12 (pass 2) added, so 80 are in `testdata/plants.json` when EH5's 4 land, 12 of them in EH4)* *(2026-12-29, records pass: 78 in `testdata/plants.json` (1 in EH0, 22 in EH1, 16 in EH2, 25 in EH3, 10 in EH4, 4 in EH5) and EH6-01 by hand; the EH1 passes' running totals of 54, 57 and 58 counted a different set)* *(2026-12-28, pass 2: was 48; 2026-12-29, pass 3: was 50; pass 4: was 55; EH3 pass 2: was 56; EH3 pass
3: was 58; pass 4: was 62)*: 64 in `testdata/plants.json` (1 in EH0, 12 in
EH1, 16 in EH2 *(2026-12-29, pass 4: was 15)*, 21 in EH3 *(2026-12-29, EH3 pass 2: was 12; pass 3: was 14; pass 4: was 18)*, 10 in EH4, 4 in EH5) and EH6-01 by hand. 37 decided rows carry at least one plant *(C12
and C13 added)*; C8 carries none, as the MADR states.

## Gates

**The phase host.** A pass chooses one host with `pick-host` (race-capable, never WSL) and pins every heavy run of
that pass to it with `run-on-host --host <phase-host>`. Darwin-only steps stay on this macOS machine under
`run-heavy`. The execution record names the host as "this macOS machine", "the Linux machine" or "the Windows
laptop". One host per gate run (fleet ruling of 2026-12-20, as widened that day).

| Gate | Command | Where |
| :--- | :--- | :--- |
| pre-add | `make pre-add-check` (fmt-check, vet, lint, cross-check, tidy-check, module-check, test-scripts, ci-steps-check, check-records, markdownlint) through `run-heavy` | this macOS machine |
| lint, three GOOS | `GOOS=darwin golangci-lint run ./...`, then `GOOS=linux`, then `GOOS=windows`, at v2.15.0 (the CI pin, `.github/workflows/ci.yml` line 72) | this macOS machine |
| tests | `run-on-host --host <phase-host> -- make test` | the phase host |
| race | `run-on-host --host <phase-host> --race -- go test -race -shuffle=on <changed packages>` | the phase host |
| race50 | `run-on-host --host <phase-host> --race -- env GOMAXPROCS=2 go test -race -count=50 -run <new goroutine or timer tests> <package>` | the phase host |
| parity | the four checks of "How ACP output stays byte-identical" | the phase host |
| plants | `run-on-host --host <phase-host> -- make plants PHASE=EHn` | the phase host |
| benchmark bounds *(added 2026-12-29, pass 5; from EH3 on)* | `run-heavy -- python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package internal/parity/cmd/paritygen`; exit 0 | this macOS machine, alone in the queue |
| OS-gated list | `python3 scripts/check_goos_tests.py` when the phase adds a test that asserts by operating system | this macOS machine |
| protocol terms | `TestEngineHasNoProtocol`, inside `make test` | the phase host |
| records | `make check-records markdownlint`; G-ident (0001 PLAN gate table) | this macOS machine |

Each heavy command redirects its output to a scratch log and records the exit status before any filter.

**EH5 benchmark host.** EH5's E1 benchmark gate runs on `<bench-host>` via `run-heavy` as EH5 step 4 states, never
on the `pick-host` phase host; EH5's `tests`, `race`, `plants` and `parity` phase gates still run on `<phase-host>`.

**Race50 tests by phase.** EH4: every B4 case whose checkpoint hook runs on another goroutine, `output.TestCheckCancel`,
`output.TestCheckCancelReapsGo`, `output.TestWriteCancelPublication` and `model.TestBuildConcurrent`. EH5:
`output.TestCheckImporterLifetime` and `output.TestCheckConcurrently`. EH1 to EH3 add no goroutine or timer test; a
builder who adds one adds it to race50 and says so.

**Pre-push run, once over everything outgoing, before the owner's push** (fleet ruling of 2026-12-20):

1. G-3os: `make ci-local` on this macOS machine through `run-heavy`; `run-on-host --need linux --no-wsl --race --
   make ci-local`; `run-on-host --need windows --no-wsl --race -- make PYTHON=python ci-local`; one at a time.
2. G-parity on each of the three.
3. The C10 cross-OS leg: `go test -count=1 -run '^TestPathCollisions$' ./output` on each of the three, recorded by
   name: macOS (case-insensitive APFS), Linux (case-sensitive, showing the refusal does not rest on the file system
   folding case) and native Windows (NTFS).
4. The path and cancellation set on each of the three, by name (MADR Confirmation): `TestPathContract`,
   `TestRootPreflight` (its junction case on Windows), `TestCheckPreflightNoToolLaunch`, `TestCheckCancel`,
   `TestCheckCancelReapsGo`, `TestWriteCancel`, `TestWriteCancelPublication`, in `./output`.
5. Race50 of every new goroutine or timer test on the Linux machine, at a lower count if 50 does not fit the host's
   cap, the count recorded.
6. `go mod tidy -diff` clean; the global pre-push disclosure guard over the outgoing commits.
7. *(Added 2026-12-29, EH3 pass 5.)* The benchmark bounds gate of the table above, on this macOS machine through `run-heavy`, exit 0.

## Phase EH0: re-ground, baseline and records

**Steps:**

1. Re-read at `HEAD` every line the MADR cites, and record in the execution record each citation, what was read and
   any drift. The list: `load/load.go` 32 to 95 (44, 48, 91 to 94), 106 to 134, 126, 152 to 190, 209 to 216, 261 to
   320 (264 to 267), 353 to 379, 386 to 417 (387); `load/load_test.go` 50 to 53, 125 to 144; `model/model.go` 87,
   691, 720 to 743, 817, 824 to 832, 865 to 879, 1058 to 1109, 1338 to 1346; `model/schema.go` 267 to 341, 507 to
   511, 532, 538, 601 to 614, 621 to 640; `model/fields.go` 331, 340 to 348, 450 to 456; `model/rows_test.go` 182 to
   199; `emit/file.go` 244 to 248, 284 to 287, 301 to 306, 451 to 454, 508; `emit/decode.go` 447 to 468, 576 to 635;
   `emit/types.go` 1431 and its null dispatch and default emission; `output/write.go` 40 to 53, 56, 73, 77, 85, 94,
   115, 131, 146, 158 to 163; `output/write_test.go` 151 to 154; `output/check.go` 70, 174 to 261 (180, 213, 217,
   220, 238), 248 to 418, 555 to 561; `output/check_test.go` 154 to 173; `enginetest/api.go` 23 to 31, 36 to 62, 66
   to 118; `internal/parity/acp/acpload/meta.go` 48, 64, 78, 95; `manifest.go` 89 to 112, 117, 340, 498; `promote.go`
   39; `internal/parity/cmd/paritygen/main.go` 87, 175 to 194; `accept-additional-properties.txtar` 1 to 3 and 100 to
   111. Read `model/cycles.go` and `model/flatten.go` whole. A drift that changes a row's premise is a stop.
2. Check every dependency premise in the pinned toolchain's own source (`$GOROOT/src` of go1.27.5 under
   `GOTOOLCHAIN=local`), not from memory, a summary or `go doc` alone, and record the file and line of each:
   1. `os.Root`'s method set: no `CreateTemp`, no `ReadDir`; `OpenFile` with `O_CREATE|O_EXCL`; `Rename` within one
      root; refusal of `..`, absolute names and absolute links; Windows reserved names (`os/root*.go`).
   2. Windows `Lstat`: `ModeIrregular` for a non-symlink reparse point, `ModeSymlink` not set for a mount point
      (`os/types_windows.go`), the basis of C2's junction case.
   3. `exec.CommandContext`, `Cmd.Cancel` and `Cmd.WaitDelay`: what is reaped, and how an inherited pipe ends the
      wait (`os/exec/exec.go`), the basis of B5.
   4. `encoding/json.Decoder.Token` under the default `jsonv2` experiment and `jsontext`'s nesting limit of 10,000
      (`encoding/json/jsontext/state.go` line 53), the basis of B7 and B9.
   5. `token.FileSet.Base()` costs constant time and `token.FileSet` is safe for concurrent use (`go/token`), the basis
      of B12's limit.
   6. `importer.ForCompiler(fset, "source", nil)` is not safe for concurrent use, and `build.Package.Goroot` marks a
      GOROOT package (`go/internal/srcimporter`, `go/build`), the basis of B12's scope.
   7. `filepath.Join` on unix and windows (`path/filepath/path_unix.go`, `path_windows.go` lines 69 to 113), and
      whether `filepath.IsLocal` or `filepath.Localize` can carry part of C1.
   8. `go -overlay`: how keys are resolved and what a deletion entry means (`cmd/go/internal/fsys`), the basis of C4.
   9. A nil `context.Context` panics on its first method call, the reason for B18.

   A premise the source contradicts is a stop: the MADR is amended before code.
3. List every call site of `load.ParseSchema`, `model.Build`, `emit.Render`, `emit.RenderFile`, `output.Check` and
   `output.Write` in the module (EH4's file list), and every run of `go` that `output` makes (the stub modes EH2 and
   EH4 need).
4. Name the seams, each unexported and set only by in-package tests, never from a test marked parallel: the
   rooted-operation seam that replaces `writeWith` (C3, B6); a checkpoint hook in each of the four packages (B4); the
   `waitDelay` value and `newCrossCompileCommand` command builder (B5, EH4); the walk counter `walkCount` (B9); the
   importer limit `importerLimit` and the pause after a `Check`'s first import `afterFirstImport` (called outside the
   generation's import mutex) plus the generation importer's interface field for a test spy (B12, EH5); the stub
   `go` modes `record` (EH2) and `helper` (EH4).
5. Write `scripts/bench_runs.py` and `scripts/test_bench_runs.py`, red first: it runs one benchmark by S43's method
   from an argument list (`subprocess`, no shell), warm (`-count=11` in one process) or cold (11 processes of a
   compiled test binary at `-test.benchtime=1x`), discards the first run, and prints the median of the other 10 for
   ns/op, B/op and allocs/op (with the default `:g` formatting as built; the closure step tightens the median
   format to `%.12g` before the baseline `M` is re-recorded, so values near a threshold are not rounded away),
   their spread, and the total iterations of the set; it exits 1 when the spread is over
   10%. The runner is used here and in EH5, so it is committed (0001's P7 may fold it into `scripts/bench_gate.py`).
6. Capture the baseline on `<bench-host>` through ~~`run-on-host --host <bench-host>`~~ `run-heavy` on `<bench-host>` (as executed; *corrected 2026-12-28*): E1
   (`BenchmarkRegenerateACP`) and E2 (`BenchmarkGeneratePerDefinition`), warm and cold, kept separate. A spread over
   10% is re-run once; a second is a stop.
7. Re-run B12's sizing probe on `<bench-host>`, in a scratch clone only (the exported `Base()` read never enters the
   tree): `Base()` after each E1 iteration and the iterations in one `-count=11` set. More than 46 iterations in one
   set is a stop for a new ruling of the limit (MADR B12).
8. The records step: dated pointers, the earlier text kept, into the 0001 MADR at row S21's `false` half (line 568:
   superseded by this record's F2), at the keyword table's `additionalProperties` decode sentence (line 169: not
   implemented; F3's drop-on-decode is the contract; strict decode stays with P4's keyword policy) and at its
   `unevaluatedProperties` entry (line 174: the false form refused until P4, F11); and, this PLAN's addition so P4
   does not build them twice, into the 0001 PLAN at its S21 row (line 212: the test's `false` half inverted by F2)
   and its S43 row (line 234: B1, B7, B8, B13 and B15's load caps built by this PLAN; the pattern cap, B17, and the
   generated `Validate` depth, B3, stay with P4's keyword and `emit` recursion-cap work at 0001 PLAN lines 530 to 546 — B3 is not P7).
9. Plant EH0-01; `make plants PHASE=EH0`.
10. **EH0 closure commit (deferred by deviation 1; runs after FM2 pass 4 is committed, before any phase EH1 starts).**
    In one small commit containing only EH0/0005 record and runner files:
    1. Before staging, update the runner to full median precision: in `scripts/bench_runs.py` line 150 change
       `median={median(values):g}` to `median={median(values):.12g}` (keep min and max readable with `.12g` too),
       add a unit test to `scripts/test_bench_runs.py` asserting a value such as `396850123.5` is printed with all
       its digits (seen failing first with the old `:g` format), run
       `python3 -B -m unittest discover -s scripts -p test_bench_runs.py` and record exit 0. Then re-run E1 warm
       once on `<bench-host>` through `run-heavy` (engine code unchanged from pass 1) and record the new exact
       median `M` (in ns/op) and host load averages here in the closure entry. S43 guard: `M` must lie within
       10% of pass 1's 396.85 ms median (`0.90*396.85 ms` to `1.10*396.85 ms`); if outside that band on an
       unchanged engine, treat the host as noisy and re-measure under S43 (one rerun, then stop for the owner)
       rather than adopting a slower baseline that would loosen EH5's budget.
    2. Re-read `git status --short` and `git diff --cached --stat` after staging to prove no FM2 file is staged.
       Stage only: the 0001 MADR and PLAN (~~re-anchoring the five pointers on their post-FM2 line text~~ (FM2's commit `4490561` did not touch either 0001 file, so the five pointers stay where EH0 put them, 0001 MADR lines 169, 174 and 568 and 0001 PLAN lines 212 and 234, with no re-anchoring; 2026-12-28), with the B3 pointer
       reading P4), this MADR and this PLAN, `scripts/bench_runs.py`, `scripts/test_bench_runs.py`, `testdata/plants.json`
       (re-read after FM2's commit; merge EH0-01 without deleting or altering FM2's entries, and run the `plants.py`
       unit tests directly so EH0-01's format is checked without running FM2's plants), and `docs/README.md` (re-read
       after FM2's commit; keep FM2's edits; update the 0005 MADR row's stale "PLAN not yet written" text and add the
       0005 PLAN row at its actual status plus an "I want to…" row for `scripts/bench_runs.py`).
    3. Run `make plants PHASE=EH0` and `make pre-add-check` through `run-heavy` on this macOS machine. Commit only with
       the owner's commit word for that turn, following `sysadmin-git-branch-gates` (`git commit --no-edit`).
    4. Record the commit hash, `M` with load averages, and the green command results in "Execution Record" and mark
       EH0 closed there; EH1 checks for that record entry before touching code.

**Files:** the 0001 MADR and PLAN; this MADR (EH0 citation note); this PLAN (execution record, and its own status line);
`scripts/bench_runs.py`, `scripts/test_bench_runs.py`; `testdata/plants.json`; `docs/README.md` (the 0005 PLAN row and an
"I want to…" row for the runner, plus updating the 0005 MADR row's stale status note).
**Exit:** EH0 pass 1 met citation re-grounding, toolchain premises, warm and cold baselines with spreads at most 10%, the
iteration bound and the five pointers. **Full EH0 exit also requires step 10:** EH0-01 declared in `testdata/plants.json`
and caught by `make plants PHASE=EH0`, both `docs/README.md` updates landed on top of FM2's committed text,
`make pre-add-check` exit 0, and the standalone EH0 closure commit recorded. Until then EH0 is **not complete**.
**Docs:** the runner's docstring and its "I want to…" row.

## Phase EH1: value-schema fidelity

**Steps:**

1. Red first, each failure recorded: `model.TestFalseSchemaRefused`, `model.TestClosedObjectContract`,
   `model.TestNotFalseRefused`, `model.TestNullConstMember`, `model.TestNullDefaultPlacement`,
   `model.TestUnevaluatedFalseRefused`, `model.TestNullPlacementsRefused`, `model.TestClosedEmptyObjectNotMap`,
   `model.TestRefusalOrderDeterministic`, the engine case `accept-null-const-member.txtar`, and the amended
   `model.TestBooleanSchema` false half and `load.TestDefaultKeepsDigits`. F3, F4 and F7 pin today's behaviour: their
   tests pass before the change and their plants prove them.
2. `load`: record `const` and `default` presence from the raw object map `splitNode` builds (`load/load.go` lines
   152 to 190), its trigger widened to `const` (B9's ruling); keep S50's number text; `load.DeepCopyDefinition`
   (`load/copy.go`, whose `copyDef := *d` struct copy carries unexported presence fields automatically).
   `acpload.MergeManifest`'s `applyChange` copies properties and entries through
   `load.DeepCopyDefinition` (`manifest.go` lines 190, 230, 245 and 274 to 276), so carrying presence in `copy.go`
   reaches `MergeManifest` without changing merge logic; re-ground the `reflect.DeepEqual` comparisons that would
   otherwise refuse equal schemas for differing only in presence: `sameShape` (`merge.go` line 437, via its
   `DeepCopyDefinition` and `reflect.DeepEqual` on `withoutAnnotations` at line 438), the merge-path `reflect.DeepEqual`
   calls in `merge.go` (lines 211, 329, 356 and 369), `sameMerge`'s definition compare in `manifest.go`
   (line 471, `reflect.DeepEqual(schema.Defs[name], gotSchema.Defs[name])`), and `model/flatten.go`'s subschema
   compares (lines 169 and 173). The F12 test covers them.
3. `model`: refuse `false` at every value-schema position, including fragments passed straight to `Build` and under
   `not`, naming the position (F2); leave boolean `additionalProperties` to F3 and F13 and `not` and
   `unevaluatedProperties` to F4 and F11; refuse `unevaluatedProperties: false` at and outside a catch-all (F11);
   refuse the map-typed closed empty object as a property, `items` schema or map value (F13, `model/fields.go` lines
   331 and 340 to 348); map an exact-null member onto the existing null variant only when every other member is known
   to reject null, and refuse overlapping or unproven null branches (F5); accept a null default only on an optional
   direct nullable pointer field, emitting no default code and no "Defaults to" line, and refuse the rest (F6, F12).
   Refusal order stays sorted definitions, then `subschemas` order (F14).
4. `emit` changes only if EH0's reading of the null dispatch shows F5 needs it; any such change leaves ACP bytes
   unchanged under the parity checks.
5. Plants EH1-01 to EH1-12. *(2026-12-29: EH1-13 to EH1-22 were added by passes 2 to 4.)*

**Files:** `load/load.go`, `load/copy.go`, `load/load_test.go`; `model/schema.go`, `model/model.go`,
`model/fields.go`, `model/defaults.go` as needed, `model/rows_test.go` and new `model` test files;
`internal/parity/acp/acpload/manifest.go` and `merge.go` (presence through the merge); `model/flatten.go`
(its subschema compares); the new engine case; `emit/types.go` only
under step 4; `testdata/plants.json`; documents as below.
**Exit:** no blocker; F1 to F8 and F11 to F13 tested, F14's model half tested; ~~EH1-01 to EH1-12~~ EH1-01 to EH1-22 *(2026-12-29)* caught; the four
parity checks pass.
**Docs:** doc comments on the presence fields and on `Build`'s refusals; the comment at `load/load.go` lines 91 to 94
rewritten to F2's contract; `docs/architecture.md` on the boolean-schema and null contracts; a `CHANGELOG.md`
`Unreleased` entry (EH1 creates the file if it is absent, per the fleet docs ruling of 2026-11-14; 0001's P7 later
titles the section `v0.1.0`).

## Phase EH2: output-path confinement

**Steps:**

1. Red first: `output.TestPathContract`, `output.TestRootPreflight` (and its Windows junction file),
   `output.TestWriteRooted`, `output.TestCheckPreflightNoToolLaunch`, `output.TestCheckOverlayKeys`,
   `output.TestLayoutDirsAllValidated`, `output.TestPathCollisions`, and the amended
   `output.TestWriteStagingFailureReplacesNothing`.
2. The path contract (C1, C10) in one place in `output`, with the sentinels `output.ErrInvalidPath` and
   `output.ErrPathCollision`: validate `File.Dir`, `File.Name` and every `Layout.Dirs` entry before any I/O; refuse
   rather than clean; ASCII `[A-Za-z0-9._-]+` segments not starting with `.` or `-` for `File.Dir` (non-empty parts),
   `File.Name` and non-empty `Layout.Dirs` entries; also apply that character set to every discovered `*_gen.go` or
   `*_gen_test.go` candidate name in each layout directory, wrapping `output.ErrInvalidPath` on failure (MADR C10).
   Uniqueness under ASCII case folding (wrapping `output.ErrPathCollision`) runs across the rendered files and
   `Layout.Dirs`, then across each layout directory's existing entries (including non-ASCII hand-written names, which
   are compared by ASCII folding only) after the rooted listing and before any header read, compare, stage, rename or
   removal; both paths named in the caller's `/` spelling, sorted.
3. `Write` (C2, C3): open the caller's directory with `os.OpenRoot`; preflight with `Root.Lstat`, refusing links,
   `ModeIrregular` and nonregular candidates and wrong kinds; list, read headers, compare, stage, rename and clean up
   through that root only. Staging uses `Root.OpenFile` with `O_CREATE|O_EXCL` in the target's parent under an
   engine-made temporary name, since `os.Root` has no `CreateTemp`; no pathname fallback. The rooted-operation seam
   replaces `writeWith`.
4. `Check` (C4, C5): the same contract and preflight before the toolchain runs; overlay keys only from validated
   output-relative paths under the evaluated root; backing files and binaries in private scratch named by index
   only (`strconv.Itoa(i)` plus `.go`, never `fmt.Sprintf("%d_%s", i, f.Name)` as at `output/check.go` line 213); validate
   every `Layout.Dirs` entry and keep type-checking the first non-root package only. Both `TestCheckPreflightNoToolLaunch`
   and `TestCheckOverlayKeys` put a valid package file `only_linux.go` in the fixture: on macOS it is in Linux's list
   but not the host's, on Linux it drops out of the Windows list (Linux's own list equals the host's and is skipped),
   and on Windows it is in Linux's list — so `listFor` always differs from `seen` on every host and `compileFor`
   genuinely runs on the path being tested.
5. The stub `go` (`testdata/stubgo/main.go`, configured through new optional `.cfg` lines so existing line 1 and
   line 2 meanings never change): add a `record` mode (line 1 `"record"`) that appends the full argv to a log file
   named on `.cfg` line 3 and, when `-overlay <path>` is present, copies that overlay JSON file to the evidence path
   named on `.cfg` line 4 before exiting 0 (necessary because `compileFor` runs `defer os.RemoveAll(tmp)` and deletes
   `overlay.json` before `Check` returns). Existing `go env GOVERSION` and `noop` modes are unchanged, shown by
   `make test-scripts`. `TestCheckOverlayKeys` asserts the recorded overlay's
   `Replace` keys are exactly the expected `filepath.Join(absDir, relative)` paths, replacement values are index-only
   names inside private scratch, stale entries map to `""`, and no target file was written. The `output` tests build
   the stub once and put it first on `PATH`.
6. List the junction test in `testdata/goos-gated-tests.txt`; `python3 scripts/check_goos_tests.py` exits 0.
7. Plants ~~EH2-01 to EH2-10~~ EH2-01 to EH2-16 *(2026-12-28, pass 2: was EH2-08; EH2-09 and EH2-10 pin the owner's two rulings; 2026-12-29, pass 4: EH2-11 to EH2-15 came in pass 3 and EH2-16 in pass 4, which this line missed)*. Pass 2
   also adds `output.TestUndeclaredFileDir` (row C12); passes 3 and 4 add row C13's tests.

**Files:** `output/write.go`, `output/check.go`, a new path-contract file in `output`, `output/write_test.go`,
`output/check_test.go`, new `output` test files (one `_windows_test.go`); `testdata/stubgo/main.go`;
`testdata/goos-gated-tests.txt`; `testdata/plants.json`; documents as below.
**Exit:** no blocker; C1 to C5, C10, C12 and C13 tested; EH2-01 to EH2-16 caught *(2026-12-29, pass 4: was "C1 to C5, C10 and C12 tested; EH2-01 to EH2-10 caught")*; the four parity checks pass (the ACP run
still writes its layout through the rooted `Write`).
**Docs:** doc comments on `Write`, `Check` and the two sentinels stating the path contract and the trusted-workspace
precondition; `docs/architecture.md` on confinement; a `CHANGELOG.md` entry.

## Phase EH3: load bounds

**Steps:**

1. Red first: `load.TestCaps` (B1 and B15 cases), `load.TestBoundedAcquisition`, `load.TestNestingCap`,
   `load.TestRunBudget`, `load.TestCapsBeforeDecode`, `load.TestOneWalkPerInput`, `load.TestLimitErrorOrder`,
   `paritygen.TestSharedSession`, `model.TestRefHopCap`, `model.TestBuildInputBounds`.
2. `load.Limits` and `NewLoader(limits Limits) (*Loader, error)` (B1, B15): fields `FileBytes`, `RunBytes`, `MaxDepth`,
   `MaxEnum`, `MaxRefHops`; zero means the S43 default (16 MiB, 64 MiB, 128, 10,000, 64). A positive value below the
   default is allowed; a negative or above-default value returns an error from `NewLoader` naming the limit and cap,
   before any read. `load.Limits` holds no context.
3. `load.Loader` (B8, B9): one per run, used by one goroutine at a time, holding `limits Limits`, `rem int64` and sticky
   failure state (`failed bool, failErr error` plus a helper `fail(err error) error`). Any read, over-cap, budget,
   walk, context or decode error calls `fail` and every later method call returns immediately without reading or
   charging again; there is no reset or retry. Because `Loader` is a NEW exported type introduced in EH3, its methods
   are born with `ctx context.Context` first and check `ctx == nil` (B18) and `ctx.Err()` on entry and per token/read
   in the walk/acquisition (this also keeps EH4 from churning `Loader`'s own signature again); EH4 adds `Loader`
   coverage to `load.TestParseCancel` and `TestNilContext` as well as `ParseSchema`. Two public methods:
   - `Acquire(ctx context.Context, label string, r io.Reader) ([]byte, error)`: read through
     `io.LimitReader(r, min(int64(FileBytes), rem)+1)` into a fresh buffer — never `os.ReadFile` first and never trust
     stat size (`label` is the caller's source label for error text). Reject if `int64(len(b)) > l.limits.FileBytes`
     or `int64(len(b)) > l.rem` before walking. Charge `l.rem -= int64(len(b))` before walking/decoding, run the
     capped walk once with `l.limits` (checking `ctx.Err()` per token), and return `b`.
   - `DecodeSchema(ctx context.Context, raw []byte, ext Extensions) (*Schema, error)` (no walk and no charge;
     documented to decode bytes returned by this `Loader`'s `Acquire`): check `ctx` and `l.failed`, decode `$defs`
     strictly into a fresh `*Schema`, apply extensions exactly as `ParseSchema` does today, and call `l.fail(err)`
     on error so a failed run cannot continue decoding. Two callers never share a mutable `Definition` tree.
   `ParseSchema(b, ext)` (EH4: `ParseSchema(ctx, b, ext)`) keeps its signature shape plus context and is the
   single-input convenience over a private `Loader` with default `Limits`: check `len(b)` against `FileBytes` and
   `RunBytes`, charge `rem`, walk `b` in place once (no `io.ReadAll` round trip), then decode through the same internal
   schema decoder. `load.DuplicateKey(b []byte)` keeps its exact signature and self-contained behavior (one walk with
   default limits) for external callers. `walkCount` test seam increments once per walk invocation.
4. The walk (B9, B7, B15, F14): the existing `DuplicateKey`/`duplicateIn` walk keeps its existing `path` argument
   and `at` formatting unchanged for its duplicate-key message (`load/load.go` lines 298 to 302) and additionally
   maintains an RFC 6901 pointer-segment slice pushed and popped alongside it (`~` escaped as `~0`, `/` as `~1`,
   array elements as decimal indices), formatting the JSON Pointer only when building a CAP refusal (no per-token
   pointer string building). It counts container depth from the root container as 1 (refusing before descending past
   depth 128, so 128 passes and 129 fails), and tracks an instance-data flag for `enum` counting only: under a
   `default`, `const`, `enum`, `examples` or `x-` key, the walk STILL descends for duplicate keys and depth (so a
   duplicate key inside a `default` object still fails) but never counts `enum` arrays as keywords. Outside instance
   data, each `enum` array's element count is compared with `MaxEnum` on its own. Cap refusals return their own
   sentinel/typed error and are never swallowed by `if errors.Is(err, errNotJSON)` at lines 264 to 267. Keyword-case
   order (`exactKeys` sorted keys) and S50 `json.Number` text are unchanged.
5. The ACP plug-in run input object (B8, B9, B14) in `acpload` (a new small `inputs` file or in `meta.go`, unexported
   `type inputs struct` holding `dir string`, `loader *load.Loader` and a cache map keyed by relative file name to
   `{raw []byte; found bool}`): methods `meta`, `schema`, `unstableMeta`, `unstableSchema`, `manifest` and `rawDefs`
   methods take `ctx context.Context` first from birth (EH3's package-level wrappers pass
   `context.Background()` only at those EH3 call sites and EH4 step 2/6 replaces them with threaded caller `ctx`),
   and acquire an uncached existing JSON file once via `os.Open` + `in.loader.Acquire(ctx, path, f)` (closing the
   file and joining close errors on failure), record `found=false` without charging for an `os.ErrNotExist` optional
   file, and cache the returned `[]byte`. Each method decodes a FRESH `*Meta` / `*load.Schema` / `*Manifest` from cached `raw` on every
   call via walk-free helpers (`decodeMeta` factored out of `parseMeta` without `meta.go` line 33's `DuplicateKey`;
   `in.loader.DecodeSchema` for schemas; `decodeManifest` factored out of lines 93 to 111 of `manifest.go` without
   `ParseManifest`'s `DuplicateKey`, decoding `m.Defs` fragments via `json.Unmarshal` as today, which is safe because
   the whole manifest already passed the duplicate-key walk). `rawDefs` extracts `top.Defs` from cached
   `schema.unstable.json` bytes — no re-read of line 332/498. Existing package functions `ReadMeta`, `ReadSchema`,
   `ReadMetaUnstable`, `ReadSchemaUnstable`, `ReadUnstableManifest`, `parseMeta` and exported `ParseManifest` KEEP
   their signatures and self-checking (`DuplicateKey`) behavior by wrapping one-call private `inputs` — so
   `acpload/load_test.go` lines 153 to 161, `errors_test.go` and `manifest_test.go` pass unchanged.
   Thread one `*inputs` holding one `*load.Loader` through the multi-file run paths via unexported `...From(in *inputs)`
   helpers (`committedFrom`, `buildManifestFrom`, `manifestReproducesFrom`, `promoteFrom`): `paritygen` creates one
   `inputs` (one `Loader`) for its whole run and passes it to `loadSchema`/`committedFrom` AND `renderUnstable` (so
   `renderUnstable` lines 175 to 196 hit cache for the manifest and schema files already read, while live unstable
   files and manifest absence are still handled), `Committed(schemaDir)` delegates to `committedFrom` on fresh
   inputs for direct unit callers, `buildManifest` and `ManifestReproduces` call their `...From` forms with one shared
   `inputs` per manifest-writing run (`buildManifest` lines 313 to 328 and `ManifestReproduces` lines 403 to 418 read
   from the same cache instead of re-reading), and `PromoteStable` uses one `inputs` for `unstable-v1.json` (line 39)
   and `schema.json` (line 47) and decodes its `encodeManifest` output at line 59 via walk-free `decodeManifest`
   (output of `json.Encoder` on validated structs; owned bytes, not charged again). Plain-text `version` (line 340)
   keeps a plain `os.ReadFile` outside the JSON budget. `load.TestOneWalkPerInput` instruments the walk counter on
   schema, meta and manifest through one session (`1` each) and keeps `EH3-12` meaningful.
6. `model` (B13): count `#/$defs/` hops on the merged reference graph before expansion, also on direct `Build`;
   flattening and union branches do not reset the count, descending into a property, item or map value starts a new
   path; compute the maximum across branches with memoization keyed by target definition name (value: longest
   same-instance hop chain from that definition, computed once with an active-name recursion guard so an active-path
   revisit breaks a cycle rather than recursing forever). Keep a small `refWalkVisits` counter seam incremented per
   memoized/edge visit so `TestRefHopCap`'s 20-level binary fan-out DAG test asserts visits well under 1,000 (a
   non-memoized walk visits over 2,000,000 edges). S49's cycle refusals and productive recursion through indirection
   stay unchanged; a plain unbroken non-indirection cycle is still refused by S45/S49, and the hop cap itself never
   falsely trips on an infinite loop.
7. `model` (B16): before other work, walk all child `*Definition` fields (`Items`, `AdditionalProperties`, `Not`,
   `UnevaluatedProperties`, `If`, `Then`, `Properties` values in sorted key order, `AnyOf`/`OneOf`/`AllOf` elements),
   nil-safe, with an **on-path** identity set (added on entry, deleted on exit) AND a separate **completed** set (a
   finished subtree is not walked again). Order inside one node: check on-path repeat FIRST (returns the exact cycle
   message with path), then depth > 128 (returns the exact depth message with path). Thus one `*Definition` shared by
   two sibling properties is visited once, recognized as a DAG and allowed, while `Items`/`If` self-cycles report the
   cycle message even past 128 iterations. Dropping the on-path set (EH3-09) leaves the completed set populated only
   after finishing — a self-cycle never finishes, so the walk hits depth 129 and returns the depth message; the
   exact-message assertion catches EH3-09 deterministically without a stack overflow.
8. Plants EH3-01 to EH3-18 *(2026-12-29, EH3 pass 2: EH3-13 and EH3-14 added with the two rulings; pass 3: EH3-15
   to EH3-18 added with the review fixes, and EH3-08 re-aimed)*.

**Files:** `load/load.go`, a new limits file in `load`, `load/load_test.go` and new `load` test files;
`model/schema.go` or a new bounds file in `model`, new `model` test files; `internal/parity/acp/acpload/meta.go`,
`manifest.go`, `promote.go` and their tests; `internal/parity/cmd/paritygen/main.go` and a new test file;
`testdata/plants.json`; documents as below.
**Exit:** no blocker; B1, B7, B8, B9, B13, B15, B16, F14's load half and B14's loader half tested; ~~EH3-01 to EH3-14~~ EH3-01 to EH3-18 *(2026-12-29, pass 3)*
*(pass 4: to EH3-21, and B21's bound met)* *(pass 5: to EH3-25, and `bench_runs.py` exit 0 with both bounds)* caught; the four parity checks pass; today's duplicate-key, keyword-case, null-`deprecated`, extension and S50
cases unchanged.
**Docs:** doc comments on `Limits`, `Loader`, `ParseSchema` and `DuplicateKey`, each cap and its error; the
engine-facing text avoids the protocol terms; `docs/architecture.md` on the caps and the run budget; a `CHANGELOG.md`
entry.

## Phase EH4: context on every public operation

**Steps:**

1. Red first: the five B4 tests, `output.TestCheckCancelReapsGo`, `output.TestWriteCancelPublication`,
   `emit.TestRenderFileCancel`, `TestNilContext` in the four packages, `model.TestBuildConcurrent`.
2. Signatures: `load.ParseSchema` (`load.Loader.Acquire` and `DecodeSchema` already took `ctx` at birth in EH3),
   `model.Build`, `emit.Render`, `emit.RenderFile`, `output.Check` and `output.Write` take a non-nil
   `context.Context` first. No wrapper calls `context.Background()`. A nil context returns an error naming the
   operation before any work (B18). `acpload`'s run-input methods (`inputs.meta`, `schema`, `manifest`, etc. and the
   `...From(in *inputs)` helpers) also take `ctx` first (EH3 passed `context.Background()` only inside temporary
   package wrappers). Grep all non-test `.go` files in `load`, `model`, `emit`, `output` and `internal/parity/` and
   assert in the EH4 execution record there are zero `context.Background()` calls in production paths (tests may
   still use `context.Background()`).
3. Checkpoints (B4): on entry (`checkpoint("entry")`), per token and per read in the walk and acquisition; between
   definitions and model passes; between files; between compiler phases; before and after synchronous plug-in
   callbacks. An observed cancellation wraps `ctx.Err()` and returns no partial result. In-flight OS calls, the
   formatter, the type checker and plug-in callbacks are not preempted or detached. `output.TestWriteCancel`'s entry
   case records the `Write` checkpoint hook calls and asserts the first call is `"entry"` before any `rootOps`
   call, so a pre-stage check cannot hide a missing entry check (decides plant EH4-05 deterministically).
4. `Check` (B5): factor command construction into one unexported builder function (signature in Go:
   `newCrossCompileCommand(ctx context.Context, overlayPath, binDir string, pkgs []string) *exec.Cmd`).
   `compileFor` calls it, then attaches `cmd.Dir`, `cmd.Env` and runs `CombinedOutput`, so tests can call the
   builder directly. The builder sets `exec.CommandContext(ctx, "go", args...)`
   and `cmd.WaitDelay = waitDelay` (unexported package var defaulting to `2 * time.Second`, lowered only by
   non-parallel tests with `t.Cleanup` restore). The direct child is reaped (`CombinedOutput` waits `cmd.Process`
   then I/O goroutines), scratch removed, and an observed cancellation returns an error wrapping `ctx.Err()`
   alongside any useful subprocess diagnostic (`errors.Join` or `fmt.Errorf("%w: %v", ctx.Err(), ...)` so
   `errors.Is(err, context.Canceled)` holds even when `CombinedOutput` returned an `*exec.ExitError`); a pipe-drain
   failure (`exec.ErrWaitDelay`) without context cancellation returns a check error.
   `output.TestCheckCancelReapsGo` has two subtests (neither `t.Parallel`):
   - `wait-delay-configured`: set `waitDelay` to a distinctive sentinel (`1234 * time.Millisecond`), call
     `newCrossCompileCommand` with a fresh context, assert `cmd.WaitDelay == waitDelay` and cancel cleanup on `cmd`
     runs (nil ctx / cancel function checked), then restore. Plant EH4-06 fails HERE in milliseconds with
     `FAIL ... cmd.WaitDelay is 0, want 1.234s` (exact string recorded for `expect`), never via `go test -timeout`.
   - ~~`helper-pipe-closed-on-cancel`: set `waitDelay` seam to `50 * time.Millisecond`. Use~~
     ~~`t.Setenv("TMPDIR", scratchParent)`, `t.Setenv("TMP", scratchParent)` and `t.Setenv("TEMP", scratchParent)`~~
     ~~(non-parallel test) so `compileFor`'s `os.MkdirTemp("", ...)` lands inside `scratchParent`, a directory the~~
     ~~test can inspect without production hooks. Run `Check` (on a goroutine feeding a buffered `done` channel)~~
     ~~on a fixture carrying `only_linux.go` (so cross-compilation always runs) with stub `go` in `helper` mode.~~
     ~~In `helper` mode (new `.cfg` line 1 `"helper"`, line 3 release-file path, line 4 started-file path): the stub~~
     ~~spawns a copy of itself (`os.Executable()`, hold mode selected by an environment variable) with stdout and~~
     ~~stderr inherited from the stub (so the helper holds the write ends of the pipes `Check` reads). The helper~~
     ~~writes a readiness file and blocks polling every 20 ms for the release file. The stub waits for the~~
     ~~readiness file, writes the helper PID and `started` to the started-file path, and then blocks on its child~~
     ~~process (it does not exit early — being killed by `CommandContext` is what leaves the helper holding the pipe).~~
     ~~The main test goroutine polls for the started file (with a 10 s timeout that fails the test via `t.Fatal`~~
     ~~after cleanup if the stub never reported ready), calls `cancel()`, and runs exactly one `select` on the main~~
     ~~test goroutine:~~
     ~~`select { case err = <-done: case <-timer.C (4 s): timedOut = true; os.WriteFile(releasePath, ...); err = <-done }`~~
     ~~(`timer` is `time.NewTimer(4 * time.Second)` with `defer timer.Stop()`; `timedOut` is a plain local bool read~~
     ~~only on the main goroutine). The `<-done` after `os.WriteFile(releasePath, ...)` always completes because~~
     ~~writing the release file lets the helper exit and close its output pipe. The subtest passes iff `!timedOut`,~~
     ~~`errors.Is(err, context.Canceled)`, and `os.ReadDir(scratchParent)` is empty when `Check` returns. Otherwise~~
     ~~it fails with a named assertion (never a `go test -timeout` panic). Register `t.Cleanup` BEFORE starting `Check`~~
     ~~that idempotently writes the release file and calls `os.FindProcess(helperPID)` + `proc.Kill()` (ignoring~~
     ~~errors, never `proc.Wait()` on a grandchild PID) so no helper survives even on `t.Fatal` paths. Assert the~~
     ~~helper PID recorded in `started` is positive before relying on cleanup. Run `TestCheckCancelReapsGo` in~~
     ~~race50 as listed under Gates.~~

   *(Amended 2026-12-30, owner: "Event order, no timer (Recommended)", on EH4 pass 1's OPEN-1. The bullet above
   is superseded: its 4 s timer and 10 s poll decided the verdict.)*
   - `compileFor-uses-builder`: through the seam `commandBuilt`, called with each command the builder returns,
     require one built and run command for each run of the stub `go` (plant EH4-12).
     `canceled-before-start`: a context canceled between building the command and starting it returns
     `context.Canceled` and launches nothing.
   - `helper-pipe-closed-on-cancel`, run only when `wait-delay-configured` and `compileFor-uses-builder` passed
     (the parent fails by name otherwise): `waitDelay` 50 ms; `TMPDIR`, `TMP` and `TEMP` moved to an empty
     scratch directory; `Check` on a goroutine over `only_linux.go` with the stub `go` in `helper` mode (`.cfg`
     line 3 the release-file path, line 4 the test's loopback TCP address). The stub starts a copy of itself,
     marked by `STUBGO_HOLD`, on its own stdout and stderr, and waits for it. The helper connects to the test
     and sends its process ID: that connection is the started event, on every OS, with no poll. The test blocks
     on it (`Check` returning first closes the listener, so that is a named failure), calls `cancel()`, and
     receives `Check`'s return with no timer. It then requires an answer from the helper (alive, so holding the
     pipe), `context.Canceled`, the command waited for and the scratch directory empty. Cleanup, registered
     before `Check` starts, writes the release file, kills the helper by its process ID and waits for its
     connection to end. The helper also leaves when that connection ends, so it does not outlive a test binary
     ended by `-timeout`. Run `TestCheckCancelReapsGo` in race50 as listed under Gates.
5. `Write` (B6): check before each stage, rename and stale removal; before the first publication mutation, remove
   temps and change nothing; after one, finish the in-flight call, do no further publication mutation, clean temps
   without the canceled context, and return an error wrapping `ctx.Err()` with the replaced, pending and
   not-yet-removed lists and the actual removed list. Completed publication wins over a late cancel.
6. Every call site from EH0's list: the ACP plug-in wrappers (`acpmodel.Build`, `acpemit.Render`), `acpload`
   (including `inputs` methods replacing EH3's temporary `context.Background()` calls with caller `ctx`),
   `paritygen`, `enginetest` where it calls them, and the tests. `BenchmarkGeneratePerDefinition` in `bench_test.go`
   passes `context.Background()` (benchmark setup/call site, not an engine wrapper).
7. `TestCheckCancelReapsGo` and `TestCheckPreflightNoToolLaunch` must run identically on macOS, Linux and native
   Windows (they are in the pre-push three-OS path/cancellation set); list any OS-conditional subtest in
   `testdata/goos-gated-tests.txt` and run `python3 scripts/check_goos_tests.py`.
8. Plants EH4-01 to EH4-10; race50 for the tests named under "Gates".
9. *(Added 2026-12-29, owner: "One dated amendment (Recommended)", MADR dispositions.)* Test the cleanup after a failed `MkdirAll` in `Write` (`output/write.go` line 102) through the rooted seam, seen failing on a scratch copy, with its plant.

**Files:** `load/load.go`, `model/model.go`, `emit/file.go`, `output/check.go`, `output/write.go` and their tests;
the call sites of step 6; `testdata/stubgo/main.go`; `testdata/goos-gated-tests.txt` if step 7 applies;
`testdata/plants.json`; documents as below.
**Exit:** no blocker; B4, B5, B6, B14's `RenderFile` half, B18 and B19's model half tested; EH4-01 to EH4-10 caught;
race50 green on the phase host; the four parity checks pass.
**Docs:** doc comments on every changed signature (cancellation points, what is not preempted, B6's lists);
`docs/architecture.md` on cancellation; a `CHANGELOG.md` entry naming the v0 signature change (S40).

## Phase EH5: importer generation

**Steps:**

1. Red first: `output.TestCheckImporterLifetime` cases (a) to (d) and the extended `output.TestCheckConcurrently`.
   `TestCheckConcurrently` is `t.Parallel()` (`output/check_test.go` lines 156 to 173): remove its direct call to
   `sharedImporter()` (lines 158 to 160) and replace it with `if first, second := acquireGeneration(),
   acquireGeneration(); first != second { t.Fatal("Check calls do not share one generation") }`. Extend it to
   straddle resets WITHOUT touching global test seams (it is parallel, so seam mutation is forbidden by EH0 step 4):
   run the existing 8 concurrent `Check` calls in goroutines and, alongside them, run 8 CAS swaps of the real
   atomic generation pointer (`old := sharedGeneration.Load(); sharedGeneration.CompareAndSwap(old,
   newImportGeneration())`), so concurrent `Check`s straddle real generation resets and assert `nil` error as
   today. Under `-race -count=50` and `GOMAXPROCS=2` this proves checks neither share a reset generation wrongly
   nor break on reset. No `t.Parallel` test reads or writes `importerLimit`, `afterFirstImport` or test spies.
2. Generation and explicit threading (B12). Types and helpers in `output/check.go` (or a small `importer.go` file
   in package `output` — keep in `check.go` unless it exceeds lint size limits):
   - `func newLockedSourceImporter(fset *token.FileSet) *lockedImporter` returns
     `&lockedImporter{fset: fset, imp: importer.ForCompiler(fset, "source", nil)}`.
   - `type importGeneration struct { fset *token.FileSet; imp types.ImporterFrom }` and
     `func newImportGeneration() *importGeneration` (`fset := token.NewFileSet()`, `imp:
     newLockedSourceImporter(fset)`). The `imp` field is the standard interface `types.ImporterFrom` so an
     in-package test can wrap a generation's `imp` with a spy decorator (recording `(path, *types.Package)` on
     every `ImportFrom` and forwarding to the wrapped importer) on a generation the test created or installed
     before running non-parallel Checks.
   - Replace `sharedImporter = sync.OnceValue(...)` (`output/check.go` lines 396 to 399) and the package global
     with `var sharedGeneration atomic.Pointer[importGeneration]` and `var importerLimit = 134217728` (128 MiB;
     non-parallel tests set `importerLimit` via a small helper that restores it in `t.Cleanup`).
   - `func acquireGeneration() *importGeneration`: loop `g := sharedGeneration.Load()`; if `g == nil`, create a
     fresh generation and `sharedGeneration.CompareAndSwap(nil, fresh)`; if `g.fset.Base() < int(importerLimit)`,
     return `g`; otherwise create `fresh := newImportGeneration()` and return it on `CompareAndSwap(g, fresh)`,
     retrying the loop on CAS loss so concurrent checks all converge on the winning generation.
   - **One generation per host-check pass, threaded explicitly.** Extract `Check`'s host portion (`checkHost`,
     `output/check.go` lines 114 to 141) into `checkHostGeneration(gen *importGeneration, dir, sub, root, version
     string, rootFiles, underFiles []emit.File, l fileLists) error`. Inside it build ONE `impSet :=
     &importerSet{gen: gen, class: map[importKey]bool{}}`, pass `gen.fset` and `impSet` to every `checkPackage` and
     construct `moduleImporter` with `fset: gen.fset, next: impSet` and `servingImporter` with `next: impSet`.
     Change `checkPackage` to take `fset *token.FileSet` (replacing line 343's `sharedImporter().fset`, including
     passing `fset` to `report`) and add `fset *token.FileSet` to `moduleImporter` (replacing line 287's
     `sharedImporter().fset`). Change `moduleImporter.next` (`output/check.go` line 258) and `servingImporter.next`
     (line 326; *corrected 2026-12-28 at `4490561`, was 325*) from `*lockedImporter` to `types.ImporterFrom` so both accept `*importerSet`.
   - **Router (`importerSet`) and type identity.** Implement `Import(path string)` (delegates to
     `ImportFrom(path, ".", 0)`) and `ImportFrom(path, dir string, mode types.ImportMode)` on `*importerSet`.
     `ImportFrom` holds `s.gen` fixed from pass start and calls `s.gen.imp.ImportFrom` for GOROOT packages — never
     `acquireGeneration()` or a global load per import (plant EH5-01 changes it to `acquireGeneration()` per
     import and is caught by (c)). Classification on a shared pass (`allowExternal == false`): normalize `srcDir`
     to an absolute path the same way `srcimporter` does (`srcimporter.go` lines 68 to 70, using `dir` or `"."`),
     then memoize per `(path, absSrcDir)` the result of `build.Default.Import(path, absSrcDir, 0)` (the exact call
     `srcimporter.ImportFrom` makes at `srcimporter.go` line 71 — NOT `FindOnly` and NOT a `go list` module lookup,
     because `srcimporter` itself resolves via `&build.Default`, `go/importer/importer.go` `case "source"`).
     GOROOT iff `err == nil && bp.Goroot`. *(2026-12-30, EH5 pass 2, owner: "Cache stdlib answers (Recommended)": a
     GOROOT answer is also kept on the generation, for its life, under the per-pass memo; other answers stay per pass.
     See "EH5, pass 2 (2026-12-30)".)* GOROOT calls go to `s.gen.imp.ImportFrom`. The FIRST non-GOROOT import
     sets `s.external = true` and returns sentinel `errExternalImport` WITHOUT calling `s.gen.imp.ImportFrom`.
     After EVERY `checkPackage` call in `checkHostGeneration`, if `impSet.external` is set, discard the partial
     check result and return sentinel `errExternalRestart` immediately (do not continue to later phases of that
     partial pass, and never rely on matching `errExternalImport` inside `report`'s formatted string).
     When `allowExternal == true` (private generation pass), `ImportFrom` delegates EVERY call directly to
     `s.gen.imp.ImportFrom` without classification or `allowExternal` filtering, so stdlib and external packages
     in that pass all come from ONE source importer and one `*types.Package` per import path — no cross-importer
     type split (verified in test (d) by a value of `context.Context` or `*bytes.Buffer` passed between the root
     and the external package). The module-local packages under `m.root` are still served by `moduleImporter`
     from disk on each pass, and their external imports go through `m.next` = `impSet` (and on the private pass
     therefore also land in that private generation's single source importer).
   - `Check` (and its context-aware internal form from EH4) calls `gen := acquireGeneration()` once before host
     checks, runs `checkHostGeneration(gen, ...)`; if `errors.Is(err, errExternalRestart)` it creates a private
     `priv := newImportGeneration()` (NEVER stored in `sharedGeneration`) and calls
     `checkHostGenerationWith(priv, ..., allowExternal=true)` once for the completed host check, dropping `priv`
     when `Check` returns. Cross-platform compilation (`listFor`/`compileFor`) runs once afterward on the
     winning host `fileLists` as today (compute `host` `fileLists` before `checkHost` as now; restart only
     `checkHost`, never `compileFor`).
3. Limit reset and seams: limit is `134217728` of `gen.fset.Base()` (bytes parsed into the generation's `FileSet`
   plus one per file, including local files parsed in partial passes). Reset happens only in `acquireGeneration()`
   at pass entry, never mid-pass. Test seam `afterFirstImport func()` (package var, nil by default, called from
   `importerSet.ImportFrom` after the first `s.gen.imp.ImportFrom` call of that `Check` has returned — track a
   per-`Check` `firstImportDone bool` on the per-`Check` router state so it fires once per pass and OUTSIDE
   `lockedImporter`'s mutex) is set only by non-parallel tests and restored to nil in `t.Cleanup`. Spy on the
   shared generation's importer: for `TestCheckImporterLifetime`, install a fresh `importGeneration` into
   `sharedGeneration` whose `imp` is a spy wrapper around `newLockedSourceImporter(fset)` (non-parallel, restore
   prior `sharedGeneration` and `importerLimit` in `t.Cleanup`), so the spy sees ONLY calls made on that exact
   generation and parallel tests never run concurrently with it.
   `output.TestCheckImporterLifetime` cases (all non-parallel, event order via channels, no wall-clock waits):
   - (a) two `Check`s under the limit: spy on shared generation sees `strings` imported during both Checks and
     returns the identical `*types.Package` pointer for both; `gen` pointer unchanged.
   - (b) a fixture with a type error fails with message `E1`; set `importerLimit` below current `Base()`; a second
     `Check` gets a fresh generation (pointer differs from (a)'s) and reports byte-identical error message `E1`.
   - (c) `afterFirstImport` hook (set only for A via a one-shot test closure that disables itself before blocking
     so B's imports never block on it) signals `startedA` on a channel and blocks on `releaseA`. Run Check A on a
     goroutine; wait `<-startedA` on main goroutine; set `importerLimit = 1`; run Check B synchronously to
     completion (B resets global generation to a new pointer at entry and succeeds); record spy-A count after B,
     close `releaseA`, receive A's result from channel (buffered) and assert A returns `nil` error and A's spy
     recorded further imports on A's ORIGINAL generation only (no import on B's generation attributed to A —
     wrap B's generation or compare generation pointers in a spy map keyed by generation `fset`).
   - (d) non-GOROOT external import fixture: create a temporary GOPATH tree `gopathDir/src/nonroot.example/lib`
     containing `lib.go` (`package lib` with `func Use(*bytes.Buffer) int { return 1 }` or version 2 returning
     `"x"` so it fails to type-check against a root call expecting `int` after the edit); set `t.Setenv("GOPATH",
     gopathDir)` AND save + set `build.Default.GOPATH = gopathDir` in `t.Cleanup` restore (needed because
     `build.Default` is initialized once from env at process start and `srcimporter` holds `&build.Default`);
     `moduleImporter` serves only `m.root` so path `nonroot.example/lib` reaches the router. Root fixture's
     hand file imports both `"bytes"` (GOROOT) and `"nonroot.example/lib"` and passes a `*bytes.Buffer` to
     `lib.Use`: first `Check` succeeds on its private pass (proving stdlib `*bytes.Buffer` type identity is
     unified across root and external package — catches a two-importer mix). Assert the spy on shared `gen.imp`
     recorded ZERO calls with `path == "nonroot.example/lib"` (proves router filtered before delegating even on
     pass 1). Rewrite `lib.go` on disk so `Use` returns `string` instead of `int` (changing its exported type
     without changing file length by more than one byte — pad with a comment if needed — or simply changing
     return type); run a second `Check` and assert it fails naming the `lib.Use` type mismatch (proves fresh
     import on the second private pass, not a cached `*types.Package`). Do NOT assert shared `Base()` unchanged
     (partial pass 1 parses root's local files into `gen.fset`, and `FileSet.AddFile` always advances `Base()`).
     *(Corrected 2026-12-30, EH5 pass 1: the GOPATH fixture above cannot resolve. `build.Default` has an empty
     `Dir`, so in module mode a path outside the standard library is resolved by `go list` in the process's working
     directory, not the importing file's (`go/build/build.go` lines 1233 to 1238 in go1.27.5); GOPATH is not
     searched. (d) is built as MADR row B12 states it: a `replace`d local module beside the fixture module, with the
     test's working directory moved into the fixture module by `t.Chdir`.)*
4. The E1 comparison on `<bench-host>` (this macOS machine, Apple M1 Pro — NOT a `pick-host` test host). Run
   `python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package internal/parity/cmd/paritygen`
   through `run-heavy` on `<bench-host>` (the same runner mode and local runner command as EH0's recorded
   baseline, with no other heavy run started by this session; record 1/5/15-minute load averages at start and end).
   Prerequisite from EH0 closure step 10, item 1: `scripts/bench_runs.py` line 150 prints each metric's median with
   `%.12g` instead of `:g` (default `:g` truncates 396,850,000 to 6 significant digits `3.9685e+08`, too coarse
   to compare against a threshold near the 6th digit), with `test_bench_runs.py` asserting a full-precision
   decimal median is printed; re-record EH0's baseline median at that precision on `<bench-host>` during EH0
   closure and record THAT exact ns/op median `M` in the EH0 closure entry (same unchanged engine code before
   EH1 — and use that recorded `M` consistently for both EH3 loader checks and EH5).
   *(2026-12-29, EH3 pass 5: `scripts/bench_runs.py` now also fails over 436,535,000 ns/op, the tighter of the two time bounds, and over B21's 263,062,374 B/op, from `scripts/bench_bounds.json`. The `1.10 * M` figure below is about 442,091,948 ns, so the script's exit 0 is the stricter test. Changing a bound is a change to that file and to this PLAN.)* *(2026-12-29, owner: "Keep 436.5 ms (Recommended)": EH5's time bound is the committed 436,535,000 ns/op, not `1.10 * M`; read `1.10 * M` below and in the exit and failure lines as that fixed figure.)*
   EH5 pass bounds: printed warm `ns/op` median `<= 1.10 * M` (about 436,535,000 ns for `M` near 396.85 ms), script
   exit 0 (which already fails when ns/op spread over the 10 kept runs exceeds 10%), and ONE generation instance
   serving the whole E1 `-count=11` set (proven by re-running the scratch-clone generation-identity probe of EH0
   step 7 on a scratch clone of the EH5 commit, never an export committed to the tree: log the generation
   pointer and `Base()` after each iteration and assert one pointer throughout and `Base() < 134217728` at the
   end; expected ~31 iterations, well under the 46 bound). Record 0001's E1 line-454 target beside these numbers
   for information only. Missing the `1.10 * M` bound, spread > 10% on two runs (one rerun per S43, then stop), or
   any reset inside the set is a stop for the owner.
5. Plants EH5-01 to EH5-04 *(2026-12-30: and EH5-05 (pass 1) and EH5-06 (pass 2))*; race50 for `TestCheckImporterLifetime` and `TestCheckConcurrently`. Before running
   plants, verify `testdata/plants.json` has a `phase` field `"EH5"` for all 4 and their `command` runs only the
   relevant package tests.

**Files:** `output/check.go` (or `output/check.go` plus a new `output/importer.go` if kept cleaner, listed in Files
before commit), `output/check_test.go` and a new `output/importer_test.go` for `TestCheckImporterLifetime`;
`testdata/plants.json`; documents as below. *(2026-12-30, EH5 pass 1: `output/importer.go` is new; and
`output/cancel_test.go`, whose `recordImports` (EH4 pass 3) replaced the `sharedImporter` this phase removes.)*
**Exit:** no blocker; B12 and B19's `Check` half tested; EH5-01 to EH5-04 caught on scratch copies via `make plants
PHASE=EH5`; race50 green on the phase host; E1 comparison on `<bench-host>` green against the `1.10 * M` bound,
spread bound and zero-reset probe; the four parity checks pass. `TestCheckConcurrently` and `TestCheckImporterLifetime`
are not left racing or depending on global seams in parallel tests.
**Docs:** doc comments on `Check` (shared GOROOT generation, whole-generation reset at 128 MiB, single private
pass on non-GOROOT imports and its per-call stdlib import cost); `docs/architecture.md` on the importer;
a `CHANGELOG.md` entry.

## Phase EH6: documents and close

**Steps:**

1. X3: correct the root `README.md` (lines 6 to 7 at `8b7c6b8`) and whatever "no engine code" or "no report exists"
   sentence remains in `docs/README.md` after 0003's commits. *(Note, 2026-12-29, owner: "Add it to X3 and EH6
   (Recommended)": the root `doc.go` lines 9 to 11 still say the engine does not exist and name `codec`, `reflector`,
   `toolschema` and `cli`, none of which exist; they are corrected here too, and step 2's check reads that file as well.
   Step 3 alone would not reach it: it fixes only what EH1 to EH5 left false.)* *(2026-12-29: the root `README.md` and `doc.go` sentences were corrected early, in the records and docs pass; step 2 and EH6-01 still run, and step 1 re-reads both.)*
   *(Added 2026-12-29, owner: "One dated amendment (Recommended)", MADR dispositions.)* Add `internal/util/util_test.go`, covering each of its five exported helpers, each test seen failing on a scratch copy.
2. The X3 docs check: read both files at the commit and confirm neither sentence remains; run EH6-01 by hand on a
   scratch copy and record what the check reported.
3. Read `docs/architecture.md`, the package docs (`doc.go`, each package's doc comment) and `CHANGELOG.md` whole
   against the built engine; fix what EH1 to EH5 left false.
4. The index rows in `docs/README.md` for this pair, with their status.
5. After the pre-push run passes: this PLAN's status to `implemented`, with the date and the run's evidence.

**Files:** `README.md`, `docs/README.md`, `docs/architecture.md`, `CHANGELOG.md`, package doc comments if step 3 finds
a gap, this PLAN.
**Exit:** the X3 docs check passes and EH6-01 was caught; `make check-records markdownlint` exits 0; G-ident clean.

## Stop rule

Quoted verbatim into every build brief: "An unexpected state, or the same step failing twice, ends the pass. Report
the state with its evidence: file, line, exact failure, whether pre-existing. No workarounds: no loosened or deleted
assertion, no skipped test, no caught-and-discarded error, no redrawn scope."

The phase-specific stops, each reported to the owner with three resolutions, recommended first, each with its cost:

- any ACP byte or inventory difference (S22);
- a drift found in EH0 that changes a row's premise, or a toolchain premise the source contradicts;
- EH0's baseline spread over 10% on two runs;
- more than 46 E1 iterations in one set (B12), in EH0 or EH5;
- EH5's warm E1 median above `1.10 * M` on `<bench-host>`, its ns/op spread over 10% after the single S43 rerun, or any generation reset inside its E1 set;
- a test that only a wall clock can decide;
- a change the MADR does not cover (amend the MADR and this PLAN first).

## Pass budget

Each phase has two passes. A third pass on one phase is a deviation: stop, report it to the owner as a failure of the
record, with the evidence and the resolutions, and record the ruling as a dated deviation entry here (and in the MADR
when a decision or fact changes) before any further pass. Each pass is a fresh agent with a self-contained brief.

**Pass budget deviations (entries added 2026-12-29; each pass was opened on the owner's word, quoted):**

- EH1 pass 3 (2026-12-28): "Pass 3: fix both (Recommended)"; pass 4: "Pass 4: add the case (Recommended)".
- EH2 pass 3 (2026-12-29): "Pass 3: fix all (Recommended)"; pass 4: "Refuse any .go-named folder (Recommended)".
- EH3 pass 3: "Pass 3: fix all (Recommended)"; pass 4: "Pass 4: cycle refusal wins (Recommended)"; pass 5: "Pass 5: add the tests (Recommended)" (all 2026-12-29).
- EH5 pass 3 (2026-12-30): "Pass 3: scope the cache (Recommended)".
- EH5 pass 4 (2026-12-31): "C2: release + path keys (Recommended)", with the pass 3 review's fixes.
- EH5 pass 5 (2026-12-31): "Pass 5: add the leg + plant (Recommended)".

## Interactions

**Record 0003, FM2 pass 4 (uncommitted at the 2026-12-28 pre-EH1 review; committed as `4490561` the same day).** Its files:
`internal/mutate/*`, `scripts/mutate_*`, the 0003 records, `docs/README.md`, `docs/architecture.md`, and
`testdata/plants.json` (all modified or untracked in `git status` at this review). No 0005 source or test file is in
`internal/mutate` or `scripts/mutate_*`. The overlaps are four shared files: `testdata/plants.json` (every phase EH0
to EH5 adds its plants), `docs/README.md` and `docs/architecture.md` (EH0, the docs steps, EH6), and the 0001 MADR
and PLAN (EH0's pointers; FM4 amends row S48 and the G-mutate gate row). Sequencing: EH0's closure commit (step 10)
runs only after FM2 pass 4 is committed and touches only EH0's listed files, staged by explicit path; no phase EH1
to EH6 runs until that EH0 closure commit exists. After that one agent works in the tree at a time, and FM3 and FM4
interleave with 0005's phases commit by commit, never concurrently. *(Re-grounded 2026-12-28 at `4490561`; order ruled the same day, superseding the interleaving above: EH0 closes first, then EH1 to EH6 proceed. 0003 FM3 may run alongside them, since it shares only `testdata/plants.json`, which both append to. 0003 FM4 runs after 0005, or with a re-ground of 0005's 0001 citations, because it edits the 0001 MADR and PLAN, `docs/README.md` and `docs/architecture.md` and so shifts lines this pair cites; if FM4 inserts lines above a line this pair cites, the next phase re-anchors on the row ID (S11, S21, S43, ...) before editing. The 0001 amendment of 2026-12-28 (row S54, P4 step 7, the "v0.1.0 contents" paragraph) inserts lines only below the cited 0001 PLAN lines 212, 234 and 530 to 546 and the cited 0001 MADR lines up to 597.)*

**Record 0003, FM2's evidence and FM3's tools.** FM2's evidence run uses a scratch snapshot of `d3b21cc`, so
0005's engine edits do not move it. G-mutate runs from P3 on cover the engine as 0005 leaves it; their site count
changes, as expected. `make cross-check` vets `internal/mutate` only and stays in pre-add. FM3's F44 reads
`testdata/goos-gated-tests.txt`; EH2 (and EH4 if its step 7 applies) append entries, and `check_goos_tests.py` keeps
the list complete.

**The stub `go`.** `testdata/stubgo/main.go` is shared with the scripts' tests (`scripts/testsupport.py`). EH2 and
EH4 add modes and change none; `make test-scripts` in pre-add proves it.

**Record 0001.** P3 reuses C1 to C3 and C10 for its journal (C8). P4 keeps the pattern cap (B17), strict decode of a
closed object (F3; *built by P4 step 7, row S54 of the 0001 MADR, ruled 2026-12-28*), the `unevaluatedProperties` applicator (F11) and the generated `Validate` recursion depth 64
(B3, 0001 PLAN line 533); P7 keeps `scripts/bench_gate.py`. EH0's pointers keep P4 and P7 from building this PLAN's
rows twice and state B3's correct P4 home.

## Verification

- New behavior seen failing before its implementation (or on a scratch copy), with the failure recorded; behavior
  this PLAN preserves (`F1`, `F3`, `F4`, `F7`, `X4`) pinned green before the change and proven by its named plant
  (`C8` is a pointer row for P3 and has no test here, by MADR C8).
- Every plant caught: `make plants PHASE=EH0` to `PHASE=EH5` exit 0; EH6-01 caught by hand.
- The four parity checks in every phase; G-parity on three operating systems in the pre-push run.
- The C10 cross-OS leg and the path and cancellation set green on macOS, Linux and native Windows.
- Race50 green for every new goroutine or timer test on the phase host, and on the Linux machine before the push.
- EH0's baseline and EH5's E1 comparison recorded with their spreads and iteration counts.

## Rollout

No release of its own. go-schemagen has no tag; its first, `v0.1.0`, is ~~the exit of the 0001 PLAN's P7~~ after the 0001 PLAN's P4 *(2026-12-29, owner: "Interim v0.1.0 after P4 (Recommended)")* (row S40).
This PLAN lands as commits on `main` ahead of P3. The signature changes are v0 changes S40 allows, and no module
outside this repository requires go-schemagen (MADR, searched 2026-12-28). `CHANGELOG.md` collects the changes
under `Unreleased`.

Pushes happen after the pre-push run passes over the batch, on the owner's word in that turn. No tag is planned by this PLAN. ~~If
the owner wants a tag before P7, the 0001 PLAN is amended for it,~~ *(2026-12-29: the 0001 PLAN is amended for an interim tag after P4.)* It was to be amended for it, and the tag is made on the owner's word in that
turn, only after the pushed commit's macOS CI jobs have run and passed.

## Rollback

- Each phase is one commit, after its gates. Before a push, a phase is reverted with `git revert` of its commit, in
  reverse phase order (EH5 first), with the owner's word; EH4's signature change and its call sites revert as one
  commit.
- After a push and before any tag: revert commits on `main`, with the owner's word. No tag exists, so nothing is
  retracted.
- EH0's pointers into the 0001 records are historical once landed: a rollback adds a dated line saying the work was
  reverted, and never deletes them.
- `scripts/bench_runs.py` is independent of the engine and may stay when engine phases are reverted.

## Completion Criteria

No blocker. EH0's closure commit landed and is recorded. The ~~35~~ 38 *(2026-12-29)* decided rows tested with new behavior seen failing
first and preserved behavior pinned green with its plant (`C8` covered by MADR's P3 forward contract). The ~~47~~ 78 *(2026-12-29)*
declared plants caught and EH6-01 caught by hand. ACP output byte-identical in every phase and on three operating
systems before the push. The pre-push run green, the C10 leg and the path and cancellation set included. EH5's E1
comparison within its bounds on `<bench-host>`. The docs, package comments and `CHANGELOG.md` true to the engine.
The pointers into the 0001 records landed. This PLAN's status is `implemented` only when all of that holds.

## Execution Record

Phase EH0 ran pass 1 but is **not closed** (its exit items are listed in EH0 step 10 and the review entry at the end
of this section). ~~EH1 to EH6 have not run.~~ *(2026-12-28: EH1 pass 1 ran, see its entry at the end of this section; ~~EH2 to EH6 have not run.~~)* *(2026-12-29: EH0 closed (`8e0012f`); EH1 (`78310a4`), EH2 (`6e43454`) and EH3 (`f96e517`) are committed; EH4 to EH6 have not run.)* *(2026-12-30: EH4 closed in two passes; EH5 and EH6 have not run.)* Each pass is recorded here as `### EHn, pass k (date)`: the tree it
built on, the phase host by kind, the commands and their exit codes, the failing-first evidence, the plants output,
the parity evidence, and a dated entry for every deviation.

### EH0, pass 1 (2026-12-28)

**Approval.** The owner, 2026-12-28: "Approve; start after FM2 lands (Recommended)", then "approved to start
go-schemagen 0005 plan whenever possible". The coordinator ran EH0 only, because EH1 to EH6 write files FM2 pass 4
shares.

**Tree and host.** `HEAD` `8b7c6b8`. The work tree held FM2 pass 4's uncommitted edits (`internal/mutate/*`,
`scripts/mutate_*`, `scripts/test_mutate_equiv.py`, `testdata/plants.json`, `docs/README.md`, `docs/architecture.md`,
the 0003 records); this pass edited none of them. `git status` showed no change under `load`, `model`, `emit`,
`output`, `enginetest`, `internal/parity` or `testdata/stubgo`, so every engine line below is read from the tree
as committed. Phase host and benchmark host, the same machine: this macOS machine, darwin/arm64, Apple M1 Pro with 10
logical CPUs (`GOMAXPROCS` suffix `-10`), Go 1.27.5 (`go version` under `GOTOOLCHAIN=local`), every heavy command
through `run-heavy`.

**Step 1, citations re-read at `8b7c6b8`: no drift that changes a row's premise.** Every range in step 1's list was
printed and read; every line the MADR names holds the code it describes. Details that are not drift but are worth
knowing, none of which moves a row:

- `load/load.go`: `Const` 44, `Default` 48, `boolSchema` comment 91 to 94, `DecodeStrict` 126 and 209 to 216, `splitNode`
  152 to 190 (its trigger, line 153, tests for `"x-` and `"default"` only: B9's widening to `const` is still to do),
  `DuplicateKey` 261 to 269 with `errNotJSON` swallowed at 264 to 267, `duplicateIn` 276 to 320 (no depth counter, no
  `enum` count), `ApplyExtensions` 353 to 379, `ParseSchema` 386 to 417 with its own `DuplicateKey` call at 387.
- `model`: `File` 87; `admitsExtra` 824 to 832 and its callers 691 and 817; `keepExtra` 720 to 743; the catch-all
  `not` refusal 1338 to 1343; `checkKeywords` 267 to 341 with the `not` refusal at 286 to 289; `walkRefs` recursion at
  532 and 538 and its non-local `$ref` refusal at 507 to 511; `admitsNull` 601 to 614; `subschemas` 621 to 640;
  `mapValues` 340 to 348 and its use at `fields.go` 331; the nil-default skip at `fields.go` 450 to 456;
  `TestBooleanSchema` starts at `rows_test.go` 184 (182 is its doc comment, as the MADR's range says).
- `emit`: `File.Path` 244 to 248, `RenderFile` 284 to 287, the two format passes 301 to 306, `printedSize` 451 to
  454 and 508, `emitSkipInvalid` 447 to 468, `emitFoldKeys` 576 to 635, map-key sorting `types.go` 1431.
- `output`: every `write.go` join site (56, 73, 77, 85, 94, 115, 131, 146), `stage` 158 to 163, `writeWith` 50 to 53;
  `check.go` `listFor` join at 180, `compileFor` 195 to 246 (backing file 213, overlay keys 217 and 220,
  `exec.Command` 238), the importer 390 to 418, `subDir` 555 to 561, and the two parses into the shared set at 287 and
  343; `check_test.go` `TestCheckConcurrently` starts at 156 (154 is its doc comment); `write_test.go` 151 to 154.
- `enginetest/api.go`: `CopyRuntime` 23 to 31, `shared` importer 36 to 62, `LoadPackage` 66 to 118: as B20 and C11
  describe.
- ACP plug-in: `meta.go` 48, 64, 78, 95 and `manifest.go` 117, 340, 498 and `promote.go` 39 are the physical reads;
  `ParseManifest` 89 to 112 with its `DuplicateKey` call at 90. `paritygen/main.go` line 87 calls `loadSchema`, which
  returns `acpload.Committed` (line 216): the MADR's B8 fact names the callee, and holds. Lines 175 to 194 read the
  unstable manifest, unstable meta and schema, then the stable meta and schema again.
- The engine case `accept-additional-properties.txtar` lines 1 to 3 and 100 to 111 pin F3 as the MADR says.
- `model/cycles.go` (121 lines) and `model/flatten.go` (189 lines) were read whole. `cycles.go` holds only the
  `allOf` and union no-indirection checks (row S49), which B13 leaves as they are, and `findCycle` over name graphs
  (it walks definition names, not `*load.Definition` pointers, so it is no help to B16). `flatten.go` holds the
  referenced-union flattening and compares subschemas with `reflect.DeepEqual` (lines 169 and 173); it builds no
  pointer-walk of its own, so B16's identity walk (EH3 step 7), which runs before everything else in `Build`,
  stays the only place the pointer cycle is handled.
- Null dispatch and default emission in `emit/types.go`: `unionStart` (912 and after) picks the first variant whose
  `IsNull` is set; the fallback loop at 1022 to 1025 skips a null variant; the marshal at 1211 writes `null` for it;
  default code is emitted at 366 to 460 and 570 to 586, where `Default.AllowNull` (set from `includesNull`,
  `model/fields.go` 699) decides whether the raw value is read. F5 maps an exact-null member onto the existing
  `IsNull` variant and F6's supported placement emits no default code, so this reading shows no `emit` change; EH1
  step 4 stays "only if", and EH1 confirms it with the parity checks.
- The 0001 lines the pointers need are exactly as cited: MADR 169, 174, 454, 463, 558 (S11), 568 (S21), 569 (S22), 585
  (S38), 587 (S40), 590 (S43), 594 (S47), 596 (S49), 597 (S50); PLAN 175 (G-bench), 212 (S21), 234 (S43).
- The tests, cases and files the rows name all exist: `TestWriteStagingFailureReplacesNothing`
  (`output/write_test.go` 143), `TestEngineHasNoProtocol` (`engine_test.go` 112), `testdata/protocol-terms.txt` line
  24 (`session`), the eight engine cases the rows keep unchanged, `testdata/goos-gated-tests.txt`, and the CI pin
  `golangci-lint` v2.15.0 at `.github/workflows/ci.yml` line 72.

**Step 2, toolchain premises, read in `$GOROOT/src` of go1.27.5 (`GOTOOLCHAIN=local`): all hold.**

1. `os.Root` (`os/root.go`): the method set is lines 90 to 359 and has no `CreateTemp` and no `ReadDir` method;
   `ReadDir` appears only on the `fs.FS` view (`rootFS.ReadDir`, line 377, which opens the directory and calls
   `File.ReadDir`). `OpenFile` (117) takes any flags; `O_CREATE|O_EXCL` never follows a symbolic link
   (`root_unix.go` 88 to 90). `Rename` takes two names relative to the root (220 to 225, `rootRename` in
   `root_openat.go` 242). Names leaving the root are refused (doc, 18 to 22 and 27 to 45), absolute symbolic links
   are refused (43), and Windows reserved device names are refused (56).
2. Windows `Lstat` (`os/types_windows.go` 206 to 229): only `IO_REPARSE_TAG_SYMLINK` sets `ModeSymlink`; `AF_UNIX`
   sets `ModeSocket`, `DEDUP` is treated as regular, and every other reparse tag, a mount point included, sets
   `ModeIrregular`. The pre-1.23 logic (243 to 245) was the one that set `ModeSymlink` for a mount point. C2's
   junction case rests on the new logic.
3. `exec.CommandContext` (`os/exec/exec.go` 489 to 502) sets `Cancel` to `Process.Kill` and leaves `WaitDelay`
   unset. With `WaitDelay` zero the I/O pipes are read to EOF, so a descendant that holds the pipe open blocks
   `Wait` (doc 289 to 314; `watchCtx` 807 to 840: the timer exists only when `WaitDelay` is nonzero). When the delay
   expires the pipes are closed and `Wait` returns `ErrWaitDelay` (125 to 128, 879 to 883). This is B5's basis.
4. `encoding/json` under the pinned toolchain is the v2-backed one: `go list -f '{{.GoFiles}}' encoding/json` lists
   only `v2_*.go` files, `go env GOEXPERIMENT` is empty, the v1 `decode.go` is `//go:build !goexperiment.jsonv2`
   (line 8), and `Decoder.Token` and `More` are `v2_stream.go` 220 and 270, over a `jsontext.Decoder` (line 48).
   `jsontext`'s nesting limit is `maxNestingDepth = 10000` (`encoding/json/jsontext/state.go` 53, enforced at 308
   and 343).
5. `token.FileSet.Base()` is a read under `RWMutex` (`go/token/position.go` 441 to 446): constant time. The type
   comment (403 to 405) says its methods are synchronized and may be invoked concurrently.
6. `go/internal/srcimporter.Importer` (`srcimporter.go` 29 to 31) holds a plain `packages map[string]*types.Package`
   and no mutex; no comment says it is safe for concurrent use, and its map is read and written unguarded, so
   `Check`'s own lock (`output/check.go` 407 to 418) is needed, and B12 keeps it. `build.Package.Goroot` is the field
   at `go/build/build.go` 448, set at 629, 700 and 742.
7. `filepath.Join`: the unix `join` (`path_unix.go` 32 to 40) cleans the concatenation and never restarts at an
   absolute element; the windows `join` (`path_windows.go` 69 to 113) strips leading separators of later elements
   and keeps a leading slash only after a bare `C:`. `filepath.IsLocal` (`path.go` 59 to 73) is lexical and rejects
   absolute, empty and `..`-escaping paths and, on Windows, reserved names; `filepath.Localize` (85) rejects a
   backslash on Windows. Both can carry a part of C1's lexical check; neither can carry its character set, the
   Unicode and short-name rules, or the dot and trailing-space rules (C1, C10), so `output` keeps its own contract
   (EH2 step 2) and may call `IsLocal` inside it.
8. `go -overlay` (`cmd/go/internal/fsys/fsys.go` 349 to 395): each key is made absolute, a duplicate key is an
   error ("duplicate paths", 369 to 378), and an empty replacement means the file appears deleted (86 to 89, 212 to
   214). This is C4's basis for the stale deletions and for rejecting a key that is not a validated path.
9. A nil `context.Context`: the `context` package says "Do not pass a nil Context" (`context/context.go` 47) and
   `exec.CommandContext` panics on one (`exec.go` 497). A method call on a nil interface value panics, which is B18's
   reason to return an error first.

**Step 3, call sites at `8b7c6b8` (each changes in EH4), counted by file, outside `internal/mutate`.**
`load.ParseSchema`: definition `load/load.go` 386; callers `acpload/meta.go` 68 and 102 and tests in `load`,
`model`, `emit`, `acpload` and `acpmodel`. `model.Build`: `acpmodel/plugin.go` 79; `paritygen/main.go` 92 and 202
(through `acpmodel.Build`); tests in `model` (13 files, 61 call sites of `Build(Input`), `emit` (`plugin_test.go`,
`runtime_test.go`), `acpemit` (five test files calling `Build(`, six calling `Render(`) *(count corrected
2026-12-28, second pre-EH1 grounding pass)*, `acpmodel` and `paritygen` (`main_test.go`, `bench_test.go`,
`fuzz_test.go`, `helpers_test.go`). `emit.Render`: `acpemit/layout.go` 74 (called by `paritygen/main.go` 96); the
definition's own tests in `emit`. `emit.RenderFile`: `emit/file.go` 272 (inside `Render`) and 284;
`acpemit/unstable.go` 93; tests in `emit` and `acpemit`. `output.Check`: `paritygen/main.go` 114,
`paritygen/main_test.go` 348, and 19 call sites in `output/check_test.go`; none in `output/layout_test.go` *(corrected
2026-12-28, second pre-EH1 grounding pass)*.
`output.Write`: `paritygen/main.go` 119, 12 call sites in `output/write_test.go` and `writeWith` at 41 *(count corrected
2026-12-28, second pre-EH1 grounding pass)*. `enginetest`
calls none of the five. Every run of `go` that `output` makes: one, `exec.Command("go", "test", "-c", ...)` at
`output/check.go` 238; `goVersion` (495 to 508) reads `go.mod` and does not run `go`. So the stub `go` needs exactly
the two modes EH2 and EH4 plan (`record`, `helper`), and the existing `env GOVERSION` and `noop` modes stay.

**Step 4, the seams (all unexported, set only by in-package tests, never from a parallel test), by name for the
builders.** In `output`: `rootOps` (the rooted-operation seam replacing `writeWith`, C3 and B6); `generation` with
`importerLimit` and `afterFirstImport` (B12); `waitDelay` (B5). In `load`, `model`, `emit` and `output`, each one
`checkpoint func(name string)` hook (B4). In `load`: `walkCount` (B9's counter). The loader object is `load.Loader`
(the name avoids `testdata/protocol-terms.txt` line 24, as "Grounding Reference" says). Stub `go` modes: `record`
(EH2) and `helper` (EH4). A builder who names one differently records it in that phase's execution record.

**Step 5, the runner.** `scripts/bench_runs.py` and `scripts/test_bench_runs.py`, Python 3 standard library, no shell.
Red first: `python3 -m unittest test_bench_runs` failed with `ModuleNotFoundError: No module named 'bench_runs'`
(exit 1). Green: 13 tests OK. Run mode and method: warm is one `go test -bench -count=11` process; cold compiles the
test binary once and runs it 11 times at `-test.benchtime=1x`, each in the package directory. It discards the first
run, prints the median of the other 10 for every metric the benchmark reports (ns/op, B/op, allocs/op, and
`ns/def` for E2), their spreads (maximum minus minimum over the median), and the iteration total of all 11 runs; it
exits 1 with one `FAIL` line when ns/op's spread is over 10%, and 2 on a failing tool or a wrong number of runs.
Only ns/op gates, because S43's noise rule is about time; the other spreads are for the record. The tests run
through an injected command runner, so none starts a toolchain.
Seen failing on a deliberately broken copy (scratch, never the tree): (a) keeping the first run (`kept = runs`)
failed `test_warm_discards_first_and_takes_median` (`FAIL BenchmarkE1 warm: ns/op spread 857.1% is over 10.0%`) and
`test_cold_compiles_once_and_runs_eleven_processes` (`median=505` for the expected `505.5`); (b) inverting the
spread comparison (`gate < args.max_spread`) failed 4 tests, among them `test_spread_over_limit_fails_with_a_fail_line`.

**Step 6, the baseline.** Command, once per set, under `run-heavy` (a driver run, label `eh0-baseline2`, 42 s, exit 0):
`scripts/bench_runs.py --mode warm|cold --bench <name> --package internal/parity/cmd/paritygen`. Host load averages
(1, 5 and 15 minutes) at the start: 7.73, 16.86, 18.42; at the end: 7.72, 15.62, 17.88. The queue ran nothing else
while it ran, but the machine was not idle: other sessions' unqueued processes kept the load at 8 to 9 on its
ten CPUs, so these are the numbers of a busy host, and the 10% rule held anyway. Every set passed on its first
attempt:

| Set | ns/op median | spread | B/op median | allocs/op median | iterations in the set |
| :--- | :--- | :--- | :--- | :--- | :--- |
| E1 warm (`BenchmarkRegenerateACP`, one process, `-count=11`) | 396.85 ms | 4.4% | 239.17 MB | 3,319,110 | 31 |
| E1 cold (11 processes, 1 iteration each) | 1,035.10 ms | 1.4% | 470.04 MB | 6,282,950 | 11 |
| E2 warm (`BenchmarkGeneratePerDefinition`) | 217.56 ms (763,366 ns/def) | 1.3% | 116.74 MB | 1,523,110 | 55 |
| E2 cold | 218.47 ms (766,560 ns/def) | 1.9% | 116.74 MB | 1,523,720 | 11 |

The spreads of B/op were 0.1% to 0.4% and of allocs/op 0.0% in every set. EH5's E1 comparison is against the warm
median 396.85 ms (bound for the 10% rule: 436.5 ms) and against E1's accepted target (0001 MADR line 454). The
cold figure is a different measurement (every run starts a process and imports the standard library from source) and
is kept apart, as B9 requires. An earlier driver run, made before the parser fix below, is kept in the scratch
log: its E1 warm set failed to parse, E1 cold's first set had a 23.5% spread and E2 warm's a 17.5% spread, each
re-run once and then 4.4% and 2.4%, at host load (1 minute) 9 to 15. Those are noisy sets rerun by the S43 rule; the final
table is the later complete run, in which no set needed a rerun.

**Step 7, B12's sizing probe, on the benchmark host, in a scratch clone of `8b7c6b8` (never the tree).** The clone
added `output.SharedBase()`, an exported read of the shared `FileSet.Base()`, and logged it after every iteration of
`BenchmarkRegenerateACP`, then ran `-count=11` in one process under `run-heavy` (13.7 s, exit 0). Observed: 31
iterations in the set (1, then 3 for each of the 10 later runs), `Base()` 9,263,988 after the first and 2,812,968
more after each later one, ending at 93,653,028. So: 31 iterations, at most 46, and no reset lands inside the set
(93,653,028 is under the 134,217,728 limit). The MADR's own end figure is 93,653,028 as well; its first-iteration
figure, 9,263,987, is one lower than this run's and than its own arithmetic gives (9,263,987 plus 30 times 2,812,968
is 93,653,027), so the difference is in that one digit of the MADR, not in the tree. Not a stop.

**Step 8, the pointers (the earlier text kept, a dated parenthesis added in the cell).** 0001 MADR: row S21's outcome
(line 568, the `false` half superseded by F2), the `additionalProperties` keyword-table entry (line 169, decode
sentence not implemented, F3), and the `unevaluatedProperties` entry (line 174, `false` refused until P4, F11). 0001
PLAN: the S21 row (line 212, the test's `false` half inverted by F2, built in EH1) and the S43 row (line 234, B1,
B7, B8, B13 and B15 built by EH3; B17 and B3 stay with P4 and P7). Five pointers, no line moved.

**Step 9, plant EH0-01.** Run by hand on a scratch copy of `docs`, `scripts` and the root files: the control exits 0;
with the 0005 MADR deleted, `python3 scripts/check_records.py --check-all` exits 1 and prints `number 0005 has a PLAN
but no MADR: docs/decisions/0005-PLAN-public-engine-fidelity-confinement-and-bounds.md`, plus three broken-link
lines naming the deleted MADR. Not done: the `testdata/plants.json` entry for EH0-01 and `make plants PHASE=EH0`
(see the deviation below).

**Deviations, dated 2026-12-28.**

1. EH0 step 9 and the "Files" line name `testdata/plants.json` and `docs/README.md`, which FM2 pass 4 is editing in
   this tree. The coordinator's brief for this pass excluded both. So the EH0-01 entry and its `make plants
   PHASE=EH0` run, and the two `docs/README.md` rows (this pair's PLAN row at its new status, and an "I want
   to…" row for the runner), are not in this pass's commit: they are written to the coordinator's scratch notes for
   whoever stages them after FM2 pass 4 lands. EH0's exit stays open on those two items, and on
   `make pre-add-check`, which was not run because it covers the whole tree including FM2's uncommitted files.
   Resolution: the owner's coordinator closes them in one small commit after FM2 pass 4; EH1 does not start before.
2. The runner's first real run found a parser fault: a benchmark that logs to stderr splits its result line, so the
   warm E1 set parsed 1 run of 11. The fault was in this pass's own new file, so it is a fix inside pass 1, not a
   second pass: a red test for the split line, then the parser fix (13 tests OK), then the full baseline rerun.
3. The recorded baseline host was busy (load 8 to 9 on 10 CPUs over one minute, 16 to 18 over five and fifteen). The
   10% rule held on every set at first attempt, so no ruling is needed; EH5's comparison should be taken on a host
   whose load the record names for the same reason.

**Exit, as of this pass.** Met: every citation re-read and drift named (none that moves a row); every premise
recorded with its source line; the warm and cold baselines recorded, spreads 1.3% to 4.4%; 31 iterations per E1 set,
at most 46; the five pointers landed; EH0-01 seen caught on a scratch copy. Not met, and why: the `plants.json`
entry and `make plants PHASE=EH0`, the `docs/README.md` rows, and `make pre-add-check` (deviation 1).

### EH0, pass 2 (2026-12-28)

**Tree.** `HEAD` `4490561` (FM2 committed). This pass edited `testdata/plants.json`, `docs/README.md` and this
PLAN only.

**Closes pass 1's three deviations.**

1. Deviation 1 (the shared files): the `EH0-01-plan-without-madr` entry (phase `EH0`, row `X4`, action `delete` of
   the 0005 MADR, command `python3 scripts/check_records.py --check-all`) was appended to `testdata/plants.json`
   after FM2's entries, none altered. `make plants PHASE=EH0` exit 0:
   `CAUGHT EH0-01-plan-without-madr (X4): exit 1, output has 'number 0005 has a PLAN but no MADR'`, 1 plant, 1
   caught, 0 failed. The three `docs/README.md` rows landed (the 0005 PLAN row at in-progress, the MADR row's
   "PLAN written 2026-12-28", the runner's "I want to..." row); `git diff --stat docs/README.md` shows 3
   insertions and 1 deletion, nothing else. `make pre-add-check` through `run-heavy` exit 0 (53 s run, after a queue
   wait behind another session's run).
2. Deviation 2 (parser fault): closed in pass 1; no further action.
3. Deviation 3 (busy baseline host): no ruling needed; EH5 names its host load, as recorded.

**Exit.** EH0's exit is met: EH0-01 declared and caught, both README updates landed, `make pre-add-check` exit 0.
The commit-time items of step 10 (the `%.12g` runner precision, the re-recorded `M`, the commit hash) are recorded
with the closure commit; EH1 does not start before it. *(Recorded 2026-12-28, re-ground; see "EH0 commit-time items" below.)*

**EH0 commit-time items (step 10), recorded 2026-12-28 at the re-ground.** The closure commit carries them; nothing below is claimed done before it.

1. `%.12g` runner precision: at this record `scripts/bench_runs.py` line 150 still prints `median=...:g`. The closure commit changes median, min and max to `.12g`, with a unit test in `scripts/test_bench_runs.py` that a value such as `396850123.5` prints all its digits, seen failing under the old `:g` format first, and `python3 -B -m unittest discover -s scripts -p test_bench_runs.py` exit 0.
2. Re-recorded `M`: after item 1, E1 warm is re-run once on `<bench-host>` through `run-heavy` (engine unchanged); `M` must lie within the S43 band, 357.165 ms to 436.535 ms (0.90 and 1.10 of pass 1's 396.85 ms); outside it, one re-measure, then stop for the owner. `M` and the host load averages are recorded in the closure commit's EH0 closure entry.
3. The commit hash is recorded in the commit (the closure entry), not in this paragraph; no placeholder is left in this PLAN.

**Items 1 and 2 done, 2026-12-28 (EH0 closure pass, before the commit).**

1. `%.12g` precision: `scripts/bench_runs.py` line 150 now prints median, min and max with `:.12g`. New test `test_median_min_max_print_full_precision` (median 396850123.5, max 396850125.5) failed first under `:g` (`ns/op median=3.9685e+08 min=3.9685e+08 max=3.9685e+08`, exit 1, 1 failure in 14 tests) and passes after: `python3 -B -m unittest discover -s scripts -p test_bench_runs.py` exit 0, 14 tests OK.
2. Re-recorded `M`: E1 warm (`BenchmarkRegenerateACP`, `scripts/bench_runs.py --mode warm --package internal/parity/cmd/paritygen`) through `run-heavy` on this macOS machine, alone in the queue (waited 0 s, 14 s run, exit 0), engine unchanged, one run, no rerun. **`M` = 401901771 ns/op (401.901771 ms)**, inside the S43 band 357.165 ms to 436.535 ms; min 394465430, max 430093097, spread 8.9% (at most 10%), 31 iterations in the set (at most 46); B/op median 239147613, allocs/op median 3319068.5. Host load averages (1, 5, 15 minutes) before: 7.11, 5.88, 6.76; after: 8.50, 6.27, 6.89. EH5's E1 bound is `1.10 * M` = 442.091948 ms.

**EH0 closed, `8e0012f` (recorded 2026-12-29 from the 0007 report's assessment).** Step 10's closure commit is
`8e0012f` (`docs(decisions): add 0005 PLAN, strict decode row S54, bench_runs`). It carries items 1 and 2 above
(`scripts/bench_runs.py` line 150 prints `:.12g`; the precision test in `scripts/test_bench_runs.py`; `M` in this
PLAN), EH0-01 in `testdata/plants.json` and the `docs/README.md` rows; `make plants PHASE=EH0` and
`make pre-add-check` are pass 2's results above. Deviation from step 10 ("one small commit containing only EH0/0005
record and runner files"): the same commit also added 0001's row S54, P4 step 7 and the `v0.1.0` contents paragraph.
Step 10.4's entry was not written at the time; this is it. EH1 (`78310a4`) followed the closure.

### Pre-EH1 record review and amendments, 2026-12-28

This entry records a document-only review of blockers 1 to 4 found in the PLAN; it is not a phase pass and does not
mark EH0 closed.

**Pair amended.** [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md)
(amendments to C4, F14, B4, B5, B8, B9, B12, B13, B14 and B16, and a dated "Pre-EH1 review evidence" section with
code and stdlib citations) and this PLAN (Prerequisites, Scope, Row-to-test map, Plants, Gates, EH0 step 10,
EH1–EH5 steps, Stop rule, Interactions, Verification and Completion Criteria). Also corrected one phase label in
EH0's own uncommitted pointer in `docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md` row S43: the
generated `Validate` depth B3 stays with P4 (0001 PLAN line 533), not P7. No other 0001 line was changed by this
review.

**Grounded findings and resolutions.**

1. *Loader double walks / public raw-byte entry points.* Dropping `load.DuplicateKey` inside exported
   `acpload.ParseManifest` (`manifest.go` line 90) contradicted `acpload/load_test.go` line 159 and left raw-byte
callers such as `promote.go` lines 39 to 43 without duplicate checking; `parseMeta` (`meta.go` line 33) and repeated
reads in `manifest.go` (`readRawDefs` line 332, `ManifestReproduces` lines 403 to 418) and `paritygen` `renderUnstable`
also caused extra walks or reads on session paths. Resolution: `Loader.Acquire` bounds, charges and walks once and
caches raw bytes in a run-scoped `acpload` input object; walk-free `decodeMeta`/`decodeManifest`/`DecodeSchema`
decode those bytes into fresh values while exported `ParseManifest`, `parseMeta` and `DuplicateKey` stay
self-checking for direct callers. Also kept duplicate-key descent inside `default` objects (suppressing only `enum`
keyword counting) and kept RFC 6901 pointer formatting separate from the unchanged duplicate-key message.
2. *Importer generation.* `output/check.go` hardcoded `sharedImporter()` at lines 115, 287 and 343. A naive
per-`Check` external source importer would also split type identity for stdlib packages such as `context` because
`srcimporter` (`srcimporter.go` lines 81 to 95 and 71) caches and resolves per importer instance with
`&build.Default`. Resolution: pass the held generation (`FileSet` and importer router) explicitly through every
helper, classify with `build.Default.Import(path, absSrcDir, 0)` before delegating so non-GOROOT paths never reach a
shared importer, and run one complete private-generation host-check pass on non-GOROOT (discarding partial pass
state). Replaced test (d)'s impossible shared `Base()` unchanged assertion (`FileSet.AddFile` advances `Base()` on
every parse, `position.go` lines 448 to 454) with a shared-generation importer spy and source-edit staleness check,
plus a `*bytes.Buffer` identity check. Kept `TestCheckConcurrently` `t.Parallel()` safe by using real CAS generation
swaps instead of global seam mutations. Tightened `bench_runs.py` median precision to `%.12g` and set the EH5 gate
to `1.10 * M` on `<bench-host>` with an S43 band guard on re-recording `M`.
3. *`WaitDelay` test and plant.* Plant EH4-06 previously relied on a deadlock ended by `go test -timeout`, violating
the MADR's no-wall-clock driver. Resolution: `newCrossCompileCommand` unit pin with a sentinel `waitDelay` decides
EH4-06 immediately; the behavioral subtest uses a 50 ms `waitDelay` seam, a 4 s safety timer that only writes the
helper's release file, a single main-goroutine `select` (`timedOut` bool), cross-OS `TMPDIR`/`TMP`/`TEMP` scratch
redirection, and idempotent release + `Kill` cleanup of the helper PID. Tightened EH4-05 to assert `checkpoint("entry")`
is the first hook event so a pre-stage check cannot mask the plant.
4. *EH0 exit and tree state.* `git status` at this review showed FM2 pass 4 still uncommitted in shared files and
EH0's artifacts uncommitted. Added EH0 step 10's exact staging list, runner precision step, `plants.json` and
`docs/README.md` merge instructions (including fixing the stale "PLAN not yet written" index text) and made the
standalone EH0 closure commit a hard prerequisite for EH1 to EH6.

**Checks run by this review.** `make check-records` exit 0 (`python3 scripts/check_records.py --check-all`);
`make markdownlint` exit 0 (0 issues in 25 files linted); `python3 -B -m unittest discover -s scripts -p
 test_bench_runs.py` exit 0 (13 tests OK on the unmodified existing runner). Also structural checks over both edited
records: no mismatched table pipe counts, stray placeholder tokens or unbalanced table rows. Not run: any Go
engine test, plant run, benchmark, ACP parity or `make pre-add-check`. No files in `internal/mutate/`, `scripts/mutate_*`,
`testdata/plants.json`, `docs/README.md` or `docs/architecture.md` were touched by this review, and nothing was staged
or committed.
### Pre-EH1 full grounding pass, 2026-12-28

This entry records a full accuracy grounding of this PLAN and the MADR against the tree at `8b7c6b8`; it is a
review, not a phase pass, and marks nothing closed. Method: both records read whole; every checkable claim
re-checked against the source at `8b7c6b8` (file existence, line numbers, counts, make targets, plants.json
structure, 0001 cross-references, ACP corpus re-scanned with an independent script).

**Findings and fixes.**

- EH0 step 5 claimed the runner prints the median with `%.12g` precision as built; `scripts/bench_runs.py` line 150
  uses `:g`. Step 5 now describes the as-built `:g` output and names EH0 closure step 10 (item 1) as the point that
  tightens the format and re-records `M`. EH5 step 4's cross-reference "EH0 closure step 5/10" now reads "step 10,
  item 1". The `%.12g` change itself stays in step 10, where it is sequenced before staging.
- Execution record Step 3 (EH0): `output/layout_test.go` has zero `Check` call sites, not one;
  `output/write_test.go` has 12 `Write(` call sites, not 14; `acpemit` has five test files calling `Build(` (six
  calling `Render(`), not six under `Build`. All three corrected inline with this date. Everything else in Step 3
  re-verified: `model` 13 files / 61 `Build(Input` sites; `output/check_test.go` 19; `paritygen/main.go` 92, 96,
  114, 119, 202; `paritygen/main_test.go` 348; `goVersion` 496; `acpload/meta.go` 68 and 102;
  `acpmodel/plugin.go` 79; `acpemit/layout.go` 74; `acpemit/unstable.go` 93.
- EH1 step 2 misattributed `sameShape` to `manifest.go` and framed the risk as a field-by-field copy dropping
  unexported presence fields. `load.DeepCopyDefinition`'s `copyDef := *d` struct copy carries unexported fields
  automatically; the real risk is `reflect.DeepEqual` refusing equal schemas that differ only in presence. The step
  now names the actual sites: `sameShape` (`merge.go` line 437, comparing `withoutAnnotations` copies at line
  438), the merge-path `reflect.DeepEqual` calls in `merge.go` (lines 211, 329, 356, 369), `sameMerge`'s definition
  compare (`manifest.go` line 471), and `model/flatten.go`'s subschema compares (lines 169 and 173). EH1's Files
  line now names `merge.go` and `model/flatten.go`.
- MADR blocker-3 evidence cited "the MADR's line 78"; the no-wall-clock driver is the Decision Drivers bullet
  added 2026-12-28 (file line 80). The citation now reads "the Decision Drivers' no-wall-clock rule".
- ACP corpus facts re-scanned and confirmed unchanged: five files, 853,727 bytes; `additionalProperties: true`
  423, `false` 0; zero `const: null`, `default: null` and pattern keywords; seven one-entry `enum` lists; maximum
  nesting 11 open containers (counted from the root as 1, the token-walk metric) in `schema.json` and
  `schema.unstable.json`; all 80 literal `false`s sit under capability `default` objects (instance data). The
  earlier 12 in one scan counted scalar leaves, not open containers; the MADR's 11 stands.
- Every other line citation spot-checked and confirmed: `load/load.go` (32 to 95, 91 to 94, 126, 152 to 190, 209 to
  216, 235 to 242, 261 to 267, 276 to 320), `model/schema.go` (267 to 341, 286 to 289, 507 to 511, 532 to 538, 601
  to 614, 621 to 640), `model/model.go` (691, 720 to 743, 816 to 832, 865 to 879, 1058 to 1109, 1338 to 1346),
  `model/fields.go` (331, 340 to 348, 450 to 456, 699), `emit/file.go` (244 to 248, 284 to 287, 301 to 306, 451 to
  454, 508), `emit/decode.go` (447 to 468, 576 to 635), `emit/types.go` (912, 1022 to 1025, 1211, 1431),
  `output/write.go` (50 to 53, 56, 73 to 115, 131, 146, 158 to 163), `output/check.go` (112 to 141, 174 to 182, 213
  to 220, 238, 248 to 262, 287, ~~325~~ 326, 343, 390 to 418, 555 to 561), `output/check_test.go` (154 to 173),
  `output/write_test.go` (143 to 155), `enginetest/api.go` (23 to 31, 36 to 62, 66 to 118),
  `acpload/meta.go` (32 to 44), `acpload/manifest.go` (89 to 112, 139 to 145, 180 to 280, 312, 332, 340, 384 to
  392, 402, 467 to 481, 497), `acpload/promote.go` (39 to 59), `paritygen/main.go` (87, 92, 96, 114, 119, 175 to
  196, 202, 216). `git diff --stat 837a14e 8b7c6b8` confirmed: only `docs/README.md`, the MADR and the report
  changed, so the MADR's line references hold at `8b7c6b8`.
- Cross-checks confirmed: all 35 decided rows appear in the row-to-test map; the plants table holds 48 entries
  (47 declared for `testdata/plants.json` across EH0 to EH5 plus EH6-01 by hand) and 34 decided rows carry plants
  (all but the deliberately plant-free C8); the nine engine cases the rows keep all exist; `testdata/plants.json`
  structure and phases accepted by the PLAN match `scripts/plants.py`'s schema (fields: `id`, `phase`, `row`,
  `file`, `anchor`, `replacement`, `command`, `expect`, plus optional `action` (`replace`, `delete`, `create`), `content`, `executable` and `env`; *corrected 2026-12-28 at `4490561`: EH0-01 is a `delete` plant*); Makefile targets used by the gates all exist
  (`plants`, `parity`, `pre-add-check`, `check-records`, `markdownlint`, `test-scripts`, `cross-check`);
  `testdata/goos-gated-tests.txt` and `testdata/protocol-terms.txt` line 24 hold as cited; the CI pin is
  golangci-lint v2.15.0 at `.github/workflows/ci.yml` line 72; `model/cycles.go` is 121 lines and `model/flatten.go`
  189 lines.

**Not changed.** No owner ruling, cap value, lower-only rule, parity rule or option choice moved. The PLAN's phase
structure, the plants, the gates and the execution sequence are unchanged. FM2 pass 4's files
(`internal/mutate/*`, `scripts/mutate_*`, `testdata/plants.json`, `docs/README.md`, `docs/architecture.md`, the
0003 records) were not touched; nothing was staged or committed. Still not run: any Go engine test, plant run,
benchmark, ACP parity or `make pre-add-check`. EH0 remains **not closed**; FM2 pass 4 remains uncommitted.

### Re-ground at 4490561 (2026-12-28)

A review, not a pass; it marks nothing closed. Asked by the owner ("re-ground the go-schemagen madr and plan"). Baseline: EH0 pass 1 and the pre-EH1 grounding pass, both at `8b7c6b8`. `git diff --quiet 8b7c6b8 4490561` over the engine, ACP plug-in, stub, build files, root `README.md` and both 0001 records exits 0, so every engine citation holds by construction; the cited ranges were re-read at `4490561` for older errors.

Findings and edits:

* **D1** (changed meaning): FM2's commit removed the two `docs/README.md` sentences the MADR's Context cites. MADR Context bullet annotated.
* **D2** (older error): `keepExtra` runs 720 to 743, not 720 to 732; `admitsExtra` ends at 832. MADR line 41 and the grounding review list corrected.
* **D3** (older error): `servingImporter.next` is line 326, not 325. EH5 step 2 and the pre-EH1 grounding list corrected.
* **X3** (premise moved): the `docs/README.md` half of the bug was fixed by FM2's commit; the root `README.md` lines 6 to 7 are still false. The row's sentence struck and annotated; the outcome is unchanged.
* **Stale FM2 text**: status note, Prerequisites, Phase order row 7, the Interactions heading and the Grounding Reference tree line now say FM2 is committed as `4490561`; EH0 step 10 item 2's re-anchoring is struck, because FM2 did not touch the 0001 files.
* **Fields**: the `plants.json` field list gains `action`, `content`, `executable` and `env`.
* **EH0 step 6**: the baseline host wording now says `run-heavy` on `<bench-host>`, as executed.
* **Order**: EH0 closes, then EH1 to EH6; 0003 FM3 may run alongside; FM4 after 0005 or with a re-ground of 0005's 0001 citations (Interactions).
* **Strict decode** (owner ruling the same day, go-mcp-lib 0030): the 0001 pair gains row S54 and P4 step 7; this pair's F3 row and Interactions now say P4 builds it.

Unmoved: every state-table row other than X3 (49 rows: 14 F, 11 C, 20 B, 4 X; 35 decided, 14 out of scope); `go.mod` and the toolchain premises; the Make targets. Follow-ups, not pulled in: `TestCheckCancelReapsGo`'s wall-clock fallbacks under G-mutate load (watch at P3's first run); the 0003 PLAN row in `docs/README.md` still says FM2 is uncommitted (0003's to correct).

### EH1, pass 1 (2026-12-28)

**Approval.** The owner, 2026-12-28: "Approve; start after FM2 lands (Recommended)", then "approved to start
go-schemagen 0005 plan whenever possible". FM2 landed as `4490561`; EH0 and the re-ground are committed as `8e0012f`.

**Tree and hosts.** Built on `8e0012f`, clean at the start. The work tree is uncommitted; nothing is staged. Hosts,
by kind: tests, race and plants on the Linux machine; the pre-add checks, the three-GOOS lint and the parity run
on this macOS machine. Another agent works in scratch copies on the strict-decode assessment (a report only); this
pass touched none of its files, and EH1 does not build strict decode (row S54, P4 step 7).

**Re-ground at `8e0012f`.** `git diff --quiet 8b7c6b8 8e0012f` over `load`, `model`, `emit`, `output`,
`enginetest`, `internal/parity`, `testdata/stubgo`, `testdata/protocol-terms.txt`, `Makefile` and `go.mod` exits 0,
so every engine citation stands as EH0 read it. The EH1 sites were re-read at `8e0012f` and hold the code the rows
describe: `load/load.go` `splitNode` trigger (line 153, `"x-` and `"default"` only), `DecodeStrict` (126),
`default` extraction (176); `model/model.go` `keepExtra` (720 to 743), `admitsExtra` (826 to 832), the catch-all
`not` refusal (1338 to 1343); `model/schema.go` `checkKeywords` (267 to 341), `admitsNull` (601 to 614),
`subschemas` (621 to 640); `model/fields.go` (331, 340 to 348, 450 to 456); `acpload/merge.go` `sameShape` (437,
438) and `withoutAnnotations` (line 450, `d.Default = nil`); `model/flatten.go` (169, 173); `acpload/manifest.go`
`sameMerge` (471). No drift that changes a row's meaning.

**Failing first.** Before any production edit (`go test -count=1`, `GOTOOLCHAIN=local`):

- `model`: `TestFalseSchemaRefused` (every placement built: `Build = <nil>`), `TestUnevaluatedFalseRefused` (the
  catch-all case built), `TestClosedEmptyObjectNotMap` (property, `items` and map-value cases built),
  `TestNullDefaultPlacement` (the non-nullable string, the required field, the const-constrained case and the
  nested, definition and inline-variant placements built), `TestNullConstMember` (the null member was an untyped
  titled variant, `IsNull` false; no overlap was refused), `TestNullPlacementsRefused` (every case built, loaded,
  direct and copied), `TestRefusalOrderDeterministic` (`Build accepted two violations`), and the amended
  `TestBooleanSchema` false half (`{"B":false}: Build = <nil>, want the boolean schema false refused`). 8 failed.
- `load`: `TestDefaultKeepsDigits` (`null's default is reported absent; "default": null is present`) and
  `TestConstPresence` (members 0 and 1, parsed and copied: `HasConst false, Const <nil>; want present true, null true`).
- The engine case: the case's `want.api` was first written from the unchanged code with `-update` and matched, so
  `TestEngineCases` passed; `TestEngineBehaviour/accept-null-const-member` failed on the unchanged code with
  `Validate = Opt must have exactly one variant set`, `NewOptNone marshalled as {}; want null`, and `{}` and
  `{"x":1}` decoding with no error. The case's `want.api` is the same after the change: only behaviour moved.
- Pinned green before the change, as the PLAN says: `TestClosedObjectContract` (F3) and `TestNotFalseRefused` (F4);
  F7's three engine cases and `accept-default-null.txtar` and `accept-additional-properties.txtar` are untouched.

**Built.**

- `load`: `Definition` gains unexported `constSet` and `defaultSet`; `splitNode`'s trigger now includes `"const"` and
  it returns which of the two the object held (`presence`), so `"const": null` and `"default": null` are present
  with the value nil, and S50's number text is as before. New `HasConst`, `HasDefault` and `ClearDefault`. The struct
  copy in `DeepCopyDefinition` carries the marks (comment added); the comment at the old lines 91 to 94 now states
  F2's contract.
- `model` (new `fidelity.go`): `checkFidelity` runs first for each definition in sorted order and then in
  `subschemas` order (F14) and refuses `false` at a value-schema position (F2), the closed empty object as a
  property, `items` schema or map value (F13), `const: null` unless it is a bare direct `anyOf` or `oneOf` member of a
  definition (F5, F12) and `default: null` unless it is on an optional pointer field of a definition's object whose
  schema admits null (F6, F12). `checkKeywords` refuses `unevaluatedProperties: false` anywhere (F11). `buildVariant`
  reads an exact-null const member as the existing null variant, and `checkNullBranches` refuses a union whose other
  members do not all reject null (F5). `refSiblings`, `admitsNull` and `negatesSibling` (now `onlyConst`) read
  presence. `Build`'s doc comment states the refusals. `emit` is unchanged (step 4's "only if" did not apply: the
  null variant already encodes `null` and validates).
- `acpload`: `withoutAnnotations` calls `ClearDefault`, so ignoring defaults ignores a null default too.

**Rows and tests.** F1 `TestBooleanSchema` true half and `TestClosedObjectContract`'s `true` case; F2
`TestFalseSchemaRefused`; F3 `TestClosedObjectContract`; F4 `TestNotFalseRefused`; F5 `TestNullConstMember` and the
engine case `accept-null-const-member.txtar`; F6 `TestNullDefaultPlacement` and the amended
`load.TestDefaultKeepsDigits`; F7 the three engine cases, unchanged; F8 the four parity checks; F11
`TestUnevaluatedFalseRefused`; F12 `TestNullPlacementsRefused` (loaded, direct and copied) with
`load.TestConstPresence` and, for the merge, `acpload.TestChangeKeepsNullPresence` and
`acpload.TestSameShapeSeesNullPresence`; F13 `TestClosedEmptyObjectNotMap`; F14 `TestRefusalOrderDeterministic`.
`load.TestDeepCopyDefinitionCoversEveryField`'s fixture sets both presence fields.

**Gates, after the last edit.**

- `make test` on the Linux machine, exit 0 (all packages ok; `internal/mutate` 269 s, `paritygen` 187 s); an earlier
  run before the lint-driven constant rename also exit 0. `TestEngineHasNoProtocol` is inside it.
- `go test -race -shuffle=on ./load ./model ./internal/parity/acp/acpload` on the Linux machine, exit 0. EH1 adds
  no goroutine or timer test, so no race50.
- `make plants PHASE=EH1` on the Linux machine, exit 0: `plants: 12 plants, 12 caught, 0 failed`. Each line reads
  `CAUGHT EH1-nn-... (Fnn): exit 1, output has '--- FAIL: <test>'`: EH1-01 `TestBooleanSchema`, EH1-02
  `TestFalseSchemaRefused`, EH1-03 `TestClosedObjectContract`, EH1-04 `TestNotFalseRefused`, EH1-05
  `TestNullConstMember`, EH1-06 `TestNullDefaultPlacement`, EH1-07 `TestEngineBehaviour`, EH1-08
  `TestGeneratedFilesUpToDate`, EH1-09 `TestUnevaluatedFalseRefused`, EH1-10 `TestNullPlacementsRefused`, EH1-11
  `TestClosedEmptyObjectNotMap`, EH1-12 `TestRefusalOrderDeterministic`. EH1-05 was also run by hand on a scratch
  copy against the engine case: `TestEngineBehaviour/accept-null-const-member` fails with its `TestNullConstMember`.
- Parity, the four checks of "How ACP output stays byte-identical": `TestGeneratedFilesUpToDate` and
  `TestGoldenDeterministic` pass inside `make test`; `make parity ACP_CLONE=<scratch clone at 10a80569eb84>` on this
  macOS machine, exit 0, `parity acp: 920 files compared, identical; 7 generated files LF`; `git diff --stat HEAD --
  '*_gen.go'` prints nothing and `git status --porcelain` over the engine cases lists only the new case; EH1-08
  changes one ACP output byte and is caught.
- Lint, three GOOS, golangci-lint run on this macOS machine: darwin (inside `make pre-add-check`), linux and windows
  each `0 issues.`.
- `make pre-add-check` through `run-heavy` on this macOS machine, after the last code edit: exit 0 (60 s;
  fmt-check, vet, lint, cross-check, tidy-check, module-check, test-scripts, ci-steps-check, check-records and
  markdownlint, `0 issues in 0 files`). A first run, before the `kwConst` and `kwType` rename, failed `lint` with six
  `goconst` findings; that is deviation 6. After this entry's last edit, `make check-records markdownlint` exit 0
  (`0 issues in 0 files`) and `make parity` exit 0 again (`920 files compared, identical`), both on this macOS machine.

**Deviations and choices, dated 2026-12-28.**

1. Plant anchors follow the built code, not the PLAN's word: the PLAN's EH1-11 mutates `mapValues`, but F13's refusal
   is `closedEmptyObject` in `checkFidelity`, so the plant makes that predicate always false; EH1-10 resets the
   presence marks explicitly after the struct copy, since the copy carries them. Each plant still breaks the row it
   names and is caught by the test the map names (EH1-07 is caught by `TestEngineBehaviour`, the engine cases' behaviour
   test, which its command runs with `TestEngineCases`).
2. New exported API the PLAN does not name: `load.Definition.HasConst`, `HasDefault` and `ClearDefault`. `model` and
   `acpload` are other packages, so the presence marks need accessors, and `withoutAnnotations` needs a way to drop a
   default with its mark. v0 signature additions (row S40).
3. `negatesSibling` compared a sibling's `{"const": value}` to a literal `load.Definition{Const: value}` with
   `reflect.DeepEqual`; a const now carries a presence mark, so the comparison is by field (`onlyConst`). Its row, S14,
   and `TestNotNegatingASiblingDiscriminator` are unchanged.
4. ~~`rejectsNull` treats an object the generator types from its properties as rejecting null even when it has no
   `type`, because `admitsNull`'s "says nothing, admits any" would otherwise refuse every union of untyped objects
   beside a null const.~~ *(Reviewed and reversed in pass 2, 2026-12-28: under JSON Schema 2020-12 `properties` and
   `required` constrain only objects, so a member with them and no `type` accepts null, and row F5 says "Refuse
   overlapping or unproven null branches". The deviation widened F5 and let a null the schema's `oneOf` refuses into
   the null variant. Restored: a member rejects null only when proven. See "EH1, pass 2".)*
5. The scratch ACP clone for `make parity` lives on this macOS machine, so the parity run is here and not on the phase
   host; the pre-push run repeats it on all three operating systems. `GOOS=linux golangci-lint` needed
   `CGO_ENABLED=0` here: without it the first run reported one `typecheck` issue, `could not import net (cgo
   preprocessing failed)` in `internal/mutate/mutate_test.go`, a cross-compilation limit of this machine and not a
   finding.
6. `goconst` flagged the strings `const` and `type`; they became `kwConst` and `kwType` in `model/schema.go`.
7. F14's load half and the `x-` and `default` instance-data rules are EH3's and are not touched.

**Not done, and why.** Row F5's "marshal" and F6's "decoder" behaviours are the existing generated code's and need no
engine change (EH0's reading of `emit/types.go` held). C, B and X rows other than X3's pointer belong to EH2 to EH6.
`docs/README.md` was not edited: the row text is in the coordinator's scratch notes.

**Exit.** Met: no blocker; F1 to F8 and F11 to F13 tested, F14's model half tested; EH1-01 to EH1-12 caught; the
four parity checks pass; the docs step (doc comments, `docs/architecture.md` "Boolean schemas and null", the new
`CHANGELOG.md` `Unreleased` section) landed. *(Reopened 2026-12-28 by the code review of pass 1; see pass 2.)*

### EH1, pass 2 (2026-12-28)

**Tree.** Built on `8e0012f` plus `7210b4e` (records only), with pass 1's work uncommitted; nothing staged, nothing
committed. Rule of the pass, from the owner: "red-first development prevents this shit". Each finding got its test
first, run against the pass-1 code, then the fix. Hosts, by kind: red runs, `make test`, the race run and the
plants on the Linux machine (the pass-1 phase host); pre-add, three-GOOS lint and parity on this macOS machine.

**Findings of the review, with the red run and the fix.**

1. *Critical: `rejectsNull` took a typeless member with `properties` as rejecting null.* Red: `TestNullConstMember`
   gained two cases (an inline typeless member with `properties` and `required`, and a `$ref` to such a definition,
   both beside a `const: null` member of a `oneOf`); on pass 1's code each reported `Build = <nil>`, so the null
   variant would have taken a null the schema's `oneOf` refuses. Fix: `rejectsNull` is `!admitsNull`, with no
   `properties` heuristic. F5 is restored: a member rejects null only when proven (its `type`, or an enum or const,
   excludes it). Pass 1's deviation 4 is struck and its reversal recorded above. `docs/architecture.md` (the
   `const: null` row) and `CHANGELOG.md` say it. Plant EH1-13 restores the heuristic and is caught.
2. *Important: `splitNode` found `const`, `default` and `x-` by a byte search for the plain spelling.* Red:
   `load.TestPresenceEscapedKeys` (plain and escaped spellings of each form; the escaped `const` also in upper-case
   hex). On pass 1's code: `"\u0063onst": null` reported `HasConst false`; `"\u0064efault": null` reported
   `HasDefault false`; `"\u0064efault": 1.50` was **dropped** (`Default <nil>`, because the unconditional
   `a.Default = def` overwrote the decoded value with nil); a registered `"\u0078-lenient"` was refused as
   `unknown field "x-lenient"`. Fix: no byte pre-check; presence, extensions and the default are read from the
   decoded map's keys. Found in review, predating this diff: the `"x-` byte check of the same shape had the same
   hole at `8e0012f` (an escaped registered `x-` key was refused where the plain one is kept).
   Cost, for EH5's measurement: every object node now decodes into a map where a node with none of the three
   plain spellings skipped it; EH5's E1 bound is unchanged and a miss there is that phase's to explain. Plant
   EH1-14 restores the byte pre-check and is caught by the same test.
3. *Important: F6's test was model-only.* `accept-default-null.txtar` gained a `behaviour_test.go`
   (`TestNullDefault`, run by `TestEngineBehaviour` through the emitted decoder): an absent key and an explicit null
   both leave `Note` nil, a supplied value and the empty string are kept, and a value constructed in Go survives
   encode and decode; the zero value encodes `{}`. The case's `Opts` has no `Validate` (its `want.api` lists none, and
   no default is inserted), so "survives validation" is the round trip; the case's bytes and `want.api` are
   unchanged. Plant EH1-17 makes the model treat a present null default as a default and ~~is caught by
   `TestEngineCases` and `TestEngineBehaviour`~~. *(False, corrected in pass 3: only
   `TestEngineCases/accept-default-null` catches EH1-17, because `want.api` gains `(*Opts).UnmarshalJSON`;
   `TestNullDefault` does not fail under it. The loose expect `--- FAIL: TestEngine` hid this. Also, "survives
   validation is the round trip" did not test F6's promise: `accept-default-null.txtar` has no `Validate` only because
   of its shape. See "EH1, pass 3".)*
4. *Important: the new refusals did not name a JSON Pointer.* Red: `TestRefusalPointers` (28 cases across rows F2,
   F4 to F6 and F11 to F13, each with and without `Input.File`) and `TestRefusalPointerDirectFragment`; on pass 1's
   code every message began with a definition path (`S.properties.v: ...`) and none carried a source name. Fix: a
   `site` (source name and JSON Pointer) printed as `file#/$defs/Name/properties/key`, or `#/$defs/...` with no
   source name, keys escaped as `~0` and `~1`; `checkRefs` takes `Input.File`; `subschemas` carries each node's
   pointer segment and property name. `not: false` (F4) and `unevaluatedProperties: false` (F11) are now refused in
   `checkFidelity`, at the position of the keyword's value, replacing the `checkKeywords` and catch-all refusals for
   the false case; the overlap of a null member (F5) moved from `buildUnion` into `checkFidelity` at the definition,
   so it has the pointer and the source name, and names both members (`#/$defs/Opt/oneOf/0: const null overlaps the
   member at /$defs/Opt/oneOf/1`). The existing tests' dotted positions became pointers: that follows the MADR's
   decided format, it loosens none (each asserts the same refusal and a position). Plants EH1-15 (the source name
   dropped) and EH1-16 (no escaping) are caught.
5. *Minor, docs.* `docs/architecture.md` no longer says `not: false` is refused "until P4" (it is a standing F4
   refusal; only F11's `unevaluatedProperties: false` waits for P4). The error-order claim in `docs/architecture.md`
   and `CHANGELOG.md` states the real order: definitions sorted; in each, `checkFidelity` over `subschemas` order, then
   a union's null-member overlap, then that definition's other checks (references, typing, `deprecated`, keywords);
   deterministic, as F14 requires.
6. *Minor: `onlyConst` did not fail when `Definition` gained a field.* `TestDefinitionFieldsCovered` reflects over
   `Definition`'s fields and fails for any that is neither listed as read by `onlyConst` (through `refSiblings` and
   its direct comparisons) nor in the ignored list (empty today). It passes on today's `Definition`, so its failing
   run is the plant: EH1-18 adds a field on a scratch copy and the test fails, naming the field.

**Deviations, dated 2026-12-28.**

1. *The PLAN omitted the MADR's error format (the "Issue #1" paragraph, new refusals "name the position as a JSON
   Pointer ... with the supplied source name when available") from EH1.* Pass 1 built definition paths and never read
   `Input.File`; the review found it. Pass 2 builds it. B1, B13 and B16's refusals, which the same paragraph names,
   are EH3's and take the format there.
2. *Plants.* The PLAN's EH1-04 and EH1-09 mutated the catch-all `Excluded` check and `checkKeywords`; both refusals
   of the false forms now live in `checkFidelity` (finding 4), so their anchors moved to the `case kwNot` and
   `case kwUnevaluated` returns of `checkBoolSchema`; EH1-01 and EH1-02 moved with the same function. Six plants are
   new: EH1-13 to EH1-18, so EH1 has 18 plants and the program 54 (the PLAN's count of 48 and its "12 in EH1" were
   pass 1's; the later phases' counts are unchanged).
3. *Files.* New in the staging list: `model/pointer_test.go` and the engine case's added `behaviour_test.go` section
   (`accept-default-null.txtar`, whose generated output is unchanged); `model/schema_test.go` changes only the
   `checkRefs` call. `internal/parity/acp/acpload` is unchanged since pass 1.
4. A `for` loop over two GOOS values was used for the lint runs: one command, no logic; noted for the rule.

**Gates, after the last code edit.**

- `make test` on the Linux machine, exit 0 (11 `ok` packages). The run began before one lint-only edit to
  `load/load_test.go` (a helper signature); the race run below, after it, covers `load`.
- `go test -race -shuffle=on ./load ./model ./internal/parity/acp/acpload` on the Linux machine, exit 0
  (`load` 1.0 s, `model` 1.4 s, `acpload` 2.7 s). No goroutine or timer test was added, so no race50.
- `make plants PHASE=EH1` on the Linux machine, exit 0: `plants: 18 plants, 18 caught, 0 failed`. A first run found
  three stale anchors (EH1-01, EH1-02 in the moved function, and EH1-14 whose anchor was not unique in `load.go`);
  each was re-anchored and the run repeated, the 15 others caught both times. Failure lines:
  `TestBooleanSchema`, `TestFalseSchemaRefused`, `TestClosedObjectContract`, `TestNotFalseRefused`,
  `TestNullConstMember` (EH1-05 and EH1-13), `TestNullDefaultPlacement`, `TestEngineBehaviour`,
  `TestGeneratedFilesUpToDate`, `TestUnevaluatedFalseRefused`, `TestNullPlacementsRefused`,
  `TestClosedEmptyObjectNotMap`, `TestRefusalOrderDeterministic`, `TestPresenceEscapedKeys` (EH1-14),
  `TestRefusalPointer` and `TestRefusalPointers` (EH1-15, EH1-16), `TestEngine` (EH1-17) and
  `TestDefinitionFieldsCovered` (EH1-18). EH1-08 still changes one ACP output byte and is caught.
- `make parity ACP_CLONE=<scratch clone at 10a80569eb84>` on this macOS machine, exit 0:
  `parity acp: 920 files compared, identical; 7 generated files LF`. `git diff --stat HEAD -- '*_gen.go'` prints
  nothing: ACP bytes are unchanged.
- golangci-lint with `CGO_ENABLED=0` for linux and windows, each `0 issues.`; darwin runs inside `make
  pre-add-check`. A first `make pre-add-check` failed `lint` on five `thelper` findings in the new
  `load.TestPresenceEscapedKeys` closures (they took a `*testing.T`); they now return a problem string.
- `make pre-add-check` through `run-heavy` on this macOS machine, after the last code edit and this entry: exit 0
  (59 s; fmt-check, vet, lint, cross-check, tidy-check, module-check, test-scripts, ci-steps-check, check-records,
  markdownlint `0 issues in 0 files`).

**Exit.** The six findings are fixed with a red run each; F5 is restored; the format of the MADR's error paragraph is
built for EH1's refusals; the plants and the parity checks pass.

### EH1, pass 3 (2026-12-28)

Owner's word, 2026-12-28: "Pass 3: fix both (Recommended)". The delta review of pass 2 found F6's promise untested and
a false claim about EH1-17, and, as a minor, an `onlyConst` comparison no test pinned.

1. *F6's promise was untested.* The MADR says a constructed non-null value survives normal validation and `Validate`
   inserts no default; `accept-default-null.txtar` has no `Validate` only because of its shape (the review showed
   `Validates(Opts)` true once a sibling property has `minLength`). New engine case
   `accept-default-null-validate.txtar` (`accept-default-null.txtar` keeps its bytes): `Opts` has a required `id`
   with `minLength: 1` and the nullable `note` with `default: null` and `minLength: 2`, so `Opts` gets `Validate`
   and its note check must pass a nil note. `TestNullDefaultValidate` asserts that `Validate` accepts and leaves
   unchanged `Note: new("kept")`; accepts a nil note and leaves it nil (no default inserted), also after decoding
   `{"id":"a"}`; refuses a one-character note unchanged (so the note's check runs); and refuses an empty `id`.
   Red: the case with an empty `want.api` failed `TestEngineCases/accept-default-null-validate` (API differs); after
   `-update`, its first behaviour test did not compile (`unknown field ID ... but does have Id`), fixed; then the
   behaviour runs. Plant EH1-20 drops the nil guard of the generated `minLength` check for a pointer field and is
   caught by `--- FAIL: TestNullDefaultValidate` (a nil note dereferenced).
2. *False claim about EH1-17.* Struck through above (pass 2, finding 3): only `TestEngineCases/accept-default-null`
   catches EH1-17, because `want.api` gains `(*Opts).UnmarshalJSON`; `TestNullDefault` does not fail under it, and the
   loose expect `--- FAIL: TestEngine` hid that. EH1-17's expect is now `--- FAIL: TestEngineCases/accept-default-null (`.
   New plant EH1-19 drops `omitempty` from a field whose `default` is present (null) and is caught by the
   `TestNullDefault` failure line, through `TestEngineBehaviour` (the zero value encodes `{"note":null}`, want `{}`).
3. *Minor: a dropped `onlyConst` comparison went unnoticed.* A plant removing `p.Title == ""` from `onlyConst` escaped
   (`go test ./model` passed). `TestOnlyConstReadsEveryField` (model/pointer_test.go) asserts `onlyConst` accepts the bare
   const and refuses a wrong value and each added `description`, `title`, `deprecated`, `x-open-enum`, a decoding
   keyword, `$ref`, `type` and `enum`. Red: the escape above, then caught. Plant EH1-21.

**Plants.** EH1 has 21 (EH1-19, EH1-20, EH1-21 new; EH1-17's expect tightened); the program 57.

**Files.** New: `internal/parity/cmd/paritygen/testdata/engine/accept-default-null-validate.txtar`. Changed:
`model/pointer_test.go`, `testdata/plants.json`, this PLAN. No production file changed.

**Gates, after the last code edit.**

- `make test` on the Linux machine, exit 0 (11 `ok` packages).
- `make plants PHASE=EH1` on the Linux machine, exit 0: `plants: 21 plants, 21 caught, 0 failed`.
- `go test -race -shuffle=on ./load ./model ./internal/parity/acp/acpload` on the Linux machine, exit 0. No goroutine or
  timer test was added.
- `make parity ACP_CLONE=<scratch clone at 10a80569eb84>` on this macOS machine, exit 0: `parity acp: 920 files
  compared, identical; 7 generated files LF`; `git diff --stat HEAD -- '*_gen.go'` prints nothing.
- golangci-lint with `CGO_ENABLED=0` for darwin, windows and linux, each `0 issues.` (a `for` loop over the three GOOS
  values: one command, no logic).
- `make pre-add-check` through `run-heavy` on this macOS machine, after the last edit: exit 0. A first run failed
  `markdownlint` (MD038, a code span of this entry with a trailing space); fixed and rerun.

### EH1, pass 4 (2026-12-28)

Owner's word, 2026-12-28: "Pass 4: add the case (Recommended)". The pass 3 review found that removing the `Decoding`
comparison from `onlyConst` (`p.Decoding == (load.Decoding{})`, model/model.go) was not caught: the "decoding" case of
`TestOnlyConstReadsEveryField` passed for the wrong reason, because the test extension keeps its `x-` key and
`refSiblings` refused the schema first.

1. *New case.* `TestOnlyConstReadsEveryField` gains a plug-in extension that sets `Decoding` and deletes its own key, so only
   the `Decoding` comparison can refuse the schema (a setup check asserts `Decoding` set and no kept key). Red, on a
   scratch copy with the comparison removed: `pointer_test.go:138: decoding set by an extension that drops its key:
   onlyConst = true, want false`. Green on the real code. Plant EH1-22 removes the comparison.
2. *Correction.* The test's comment said that removing any one comparison of `onlyConst` fails there. One is
   unobservable: `!isBool`, because a boolean schema cannot carry a const, so `p.Const == value` already refuses it.
   The comment now names that exception.

**Plants.** EH1 has 22 (EH1-22 new); the program 58.

**Files.** Changed: `model/pointer_test.go`, `testdata/plants.json`, this PLAN. No production file changed.

**Gates.** `go test ./model` on this macOS machine, exit 0. `make plants PHASE=EH1` on the Linux machine, exit 0: `plants: 22
plants, 22 caught, 0 failed`. `make pre-add-check` on this macOS machine: exit 0, 0 lint issues (queued behind another job, then ran 54 s).

### EH2, pass 1 (2026-12-28)

**Approval.** The owner, 2026-12-28: "Approve; start after FM2 lands (Recommended)", then "approved to start
go-schemagen 0005 plan whenever possible". EH1 is committed (`78310a4`). Rules of the pass, from the owner: "red-first
development prevents this shit" and "assess edge cases and stop fucking around doing adhoc disorganized shit". So the
pass lists every input and state before any code, and stops on a case the MADR's table does not decide.

**Result: stopped before code, on two open cases (OPEN-1, OPEN-2 below). No production or test file was written.**

**Re-ground at `78310a4`.** `git diff --quiet 8b7c6b8 78310a4 -- output testdata/stubgo emit/file.go
internal/parity/cmd/paritygen/main.go enginetest` exits 0, so every `output` citation stands as EH0 read it. Read at
`78310a4`: `output/write.go` (`Write` 40 to 42, `writeWith` 52 to 100, `staleFiles` 108 to 141, `stage` 160 to 179),
`output/check.go` (`Check` 70 to 110, `checkHost` 114 to 141, `listFor` 174 to 188, `compileFor` 195 to 246 with the
`%d_%s` backing name at line 213, `moduleImporter` 255 to 308, `checkPackage` 342 to 388, `handWritten` 425 to 465, `subDir`
555 to 562), `emit/file.go` `File.Path` and `Layout`, `testdata/stubgo/main.go` whole. No drift that changes a row's
meaning. Fleet fact: the only module requiring go-schemagen is itself (`grep` of `go.mod` under the local checkouts), so
no adopter writes a `File.Dir` outside `Layout.Dirs` today. ACP fact, probed: the committed SDK tree
(`internal/parity/acp/testdata/sdk`) holds no symlink within two levels and no two entries equal under case folding in
its root or `unstable`; ACP names (`*_gen.go`, `unstable`) fit C10's character set, so F8 is not at risk from C1, C2
or C10.

**Inputs and states EH2's rows can meet, against the MADR's table.** Row = decided by that row. "Derived" = not stated
in a row but forced by it; the basis is given and a test pins it. "Unchanged" = no row touches it; today's behaviour
stays and no test is added.

| # | Input or state | Where decided | Outcome in EH2 | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `File.Name` empty, holding `/`, `\`, a control character, a Windows-invalid character, a volume (`C:`), `.` or `..`, a trailing dot or space | C1, C10 | refused, wraps `ErrInvalidPath`, before any I/O | `TestPathContract` |
| 2 | `File.Name` or a segment outside `[A-Za-z0-9._-]+`, starting `.` or `-`, non-ASCII, holding `~`, `+` or a space | C10 | refused, wraps `ErrInvalidPath` | `TestPathCollisions` (`tÿpes_gen.go`, `a b_gen.go`, `a+b_gen.go`, `a~1_gen.go`, `.x_gen.go`, `-x_gen.go`) |
| 3 | A segment whose text before the first dot is a Windows device name (`con.go`, `NUL`, `com1.txt`, `LPT9`), any case | C1 ("reserved/device names") | refused, wraps `ErrInvalidPath`; the check is lexical, the same on every OS | `TestPathContract`, Windows spellings asserted on every host |
| 4 | `File.Dir` or a `Layout.Dirs` entry: empty, with an empty segment (`a//b`, `inner/`, `/inner`), `.`, `..`, absolute, with a backslash or volume | C1 | `""` alone denotes the root; every other form refused, wraps `ErrInvalidPath`; refused rather than cleaned | `TestPathContract` |
| 5 | A `Layout.Dirs` segment holding `...` (`a...b`), which `go test -c ./a...b` reads as a package wildcard | C1 ("must not become Go package wildcard selectors") | refused, wraps `ErrInvalidPath` | `TestPathContract`, `TestLayoutDirsAllValidated` |
| 6 | A multi-segment `File.Dir` (`a/b`) | C1 ("non-empty parts") | allowed; each segment held to the set | `TestPathContract` |
| 7 | Several lexical refusals at once | F14 (deterministic) | one is reported, the same on every OS: the layout's `Dirs` in listed order, then the files in listed order, lexical before collision; the first violation wins | `TestPathContract` (two violations, 20 runs) |
| 8 | A rejected layout, with a root that does not exist | C1 | reported before the root is opened | `TestPathContract` |
| 9 | Two rendered files with one path; two differing only in ASCII case, in the root or in a directory; two `Layout.Dirs` entries equal or equal under folding; a file path equal to a `Layout.Dirs` entry | C10 | refused before any I/O, wraps `ErrPathCollision`, names both paths in `/` spelling, sorted; the same on Linux, where the file system would keep both | `TestPathCollisions` (every case the MADR lists), cross-OS leg |
| 10 | A rendered path against an existing entry of a layout directory: a case variant that is a stale generated file, or hand-written; a directory case variant | C10 | refused after the rooted listing and before any header read, compare, stage, rename or removal, wraps `ErrPathCollision`; the same spelling is the ordinary replace and stays allowed | `TestPathCollisions` |
| 11 | A rendered directory (any `File.Dir` prefix) against a case variant that is an existing directory entry | C10, derived | refused as in 10; basis: `Sub/a_gen.go` and `sub/b_gen.go` are decided as one directory where the file system folds case, so an existing `sub` is the same hazard. *(2026-12-29, pass 3: the folders above a `Layout.Dirs` entry are listed for this comparison, which pass 2 did not do: `Dirs` `a/b` beside an existing `a/B` was accepted. They are listed for the case comparison only; they are not scanned for stale files and their candidates are not held to the character set.)* | `TestPathCollisions` parent cases; plants EH2-11, EH2-15 |
| 12 | An existing `*_gen.go` or `*_gen_test.go` name in a layout directory outside the set, with or without the header | C10 | refused, wraps `ErrInvalidPath`, before its header is read | `TestPathCollisions` (non-ASCII stale candidate) |
| 13 | An existing hand-written entry with a non-ASCII or odd name that is not such a candidate | C10 | ignored, except that it is compared by ASCII folding | `TestPathCollisions` (no refusal) |
| 14 | Two existing entries of a layout directory that fold-collide with each other, neither rendered (a Linux tree holding `Notes.txt` and `notes.txt`) | C10 note (owner, 2026-12-28: "Only generated vs everything (Recommended)") ~~**OPEN-1**~~ **decided** | accepted: rendered paths and `Layout.Dirs` are compared against everything; existing pairs are the caller's business | `TestPathCollisions` existing-pair cases (one through the seam, every host); plant EH2-09 |
| 15 | A rendered `File.Dir` that `Layout.Dirs` does not list, root included or not | C12 (owner, 2026-12-28: "Refuse undeclared folders (Recommended)") ~~**OPEN-2**~~ **decided** | refused, wraps `ErrInvalidPath`, unless `File.Dir` is `""` or listed exactly; `Check`'s dropping of the directory (`output/check.go` line 359) is fixed with it | `TestUndeclaredFileDir`; plant EH2-10 |
| 16 | Output root missing, a file, or unreadable | C2 | `Write` and `Check` refuse, naming the root; `Check` keeps today's text "output directory <dir>: does not exist" (`TestCheckRefuses`) | `TestRootPreflight` |
| 17 | The root is itself a symlink | C2 | allowed: the opened target is the root | `TestRootPreflight` |
| 18 | A child directory of a layout directory path, a generated target, or a stale or source candidate that is a symlink: in-root, outside, dangling | C2 | refused with the relative path, before any read or replacement of a generated target | `TestRootPreflight` |
| 19 | A candidate that is a Windows junction or other reparse point (`ModeIrregular`) | C2 | refused as a link | `TestRootPreflight` junction case, `_windows_test.go` |
| 20 | A candidate or target that is a directory, a device, a FIFO or another nonregular file; a file where a directory belongs | C2 | refused with the relative path. Derived: a directory named like a generated file (`old_gen.go/`), skipped silently by `staleFiles` today, is now a wrong-kind candidate; basis: C2 "refuse ... nonregular file candidates" | `TestRootPreflight` (existing `TestWriteCompareFailureReplacesNothing` keeps its assertion on `helpers_gen.go`) |
| 21 | A missing generated file, child directory or layout directory | C2 | not a refusal; a missing layout directory lists nothing | `TestRootPreflight`, existing `TestWritePackageDirectories` |
| 22 | A permission error on `Lstat`, a listing, a read, a stage | C2, C3 | fails with the relative path and replaces nothing | `TestRootPreflight` (through the seam), existing read-only-directory case |
| 23 | Staging: a `Name` with a separator or a `Dir` of `..` | C1, C3 | now a boundary refusal before any read; the old `CreateTemp` failure is gone (MADR "Consequences") | amended `TestWriteStagingFailureReplacesNothing` |
| 24 | Staging, rename, header reads, listing, stale removal and temp cleanup | C3 | all through one `*os.Root`; temp by `Root.OpenFile` with `O_CREATE\|O_EXCL`, an engine-made `.<name>.<random>.tmp`; no pathname fallback | `TestWriteRooted` through the seam |
| 25 | `Write` stage failure after earlier stages; a rename failure after earlier renames | C3, B6 (EH4 owns the cancellation half) | as today: nothing replaced on a stage failure, the replaced and left lists on a rename failure | existing `TestWriteStagedFileFailureReplacesNothing`, `TestWriteRenameFailureReports`, moved onto the seam with their assertions unchanged ~~; the staged-file test pins temp cleanup~~ *(2026-12-29, pass 3: it did not. It failed every `OpenFile`, so nothing was staged before the failure and replacing the cleanup with `nil` still passed. It now fails only the third file and asserts the two staged temporaries and the third are removed; plant EH2-14)* |
| 26 | Two concurrent `Write` calls on one directory | C7 | out of scope | none |
| 27 | Hard links, mounts, a hostile in-process plug-in | C3, C6 | out of scope | none |
| 28 | `Check`: overlay keys and backing files | C4 | keys are `filepath.Join(evaluatedAbsDir, relative)` of validated paths; backing files are `<index>.go` in private scratch, never the caller's `Name`; stale entries map to `""` | `TestCheckOverlayKeys` |
| 29 | `Check`: any preflight failure | C4 | refused before the toolchain starts; the recording stub logs no call, on a fixture whose `only_linux.go` would otherwise force `compileFor` | `TestCheckPreflightNoToolLaunch` |
| 30 | `Check`: hand-written discovery and parsing | C4 | through the root: `go/build` is given rooted `ReadDir`, `OpenFile` and `IsDir` hooks and the parser is given bytes the root read | `TestRootPreflight` (a hand-written link refused), `TestCheckOverlayKeys` |
| 31 | `Check`: a module package of the checked module that the root imports (`moduleImporter`) | C4 ("source candidates in packages Check inspects"), derived | its directory and `.go` candidates are held to C2 when imported; an import path whose relative part holds `..` fails at the root boundary; both happen before `compileFor` | `TestRootPreflight` |
| 32 | `Check`: the enclosing `go.mod` or workspace files above the root, trusted imports, compiler temp and cache | C4 | outside the generated-path boundary; unchanged | none |
| 33 | `Check`: several `Layout.Dirs`, one selected, others invalid or linked | C5 | all validated, even the unselected; only the first non-root package is type-checked, as today | `TestLayoutDirsAllValidated` |
| 34 | `Check` and `Write` on one input | C10 | one shared check, so both refuse the same input with the same error | `TestPathCollisions` through both |
| 35 | Windows: reserved names, backslash spellings, case-insensitive NTFS | C1, C10 | refused lexically on every host; `Root` refuses device names itself | `TestPathContract` and `TestPathCollisions` on the Windows laptop |
| 36 | An existing target whose bytes equal the render | `Write` today | left alone, not restaged; modification time kept | existing `TestWriteLeavesUnchangedFiles` |
| 37 | ACP's own run (`Layout.Dirs` `""` and `unstable`, names fitting the set) | F8, S11, S38 | output and inventory unchanged; the ACP run writes through the rooted `Write` | the four parity checks |
| 38 | A `File.Name` that is not a `.go` name, or a name longer than the file system allows | none | unchanged: an over-long name fails at stage with the OS error, wrapped with its path; no new contract | none |
| 39 | *(Added 2026-12-29, pass 3.)* A stale-candidate name outside the character set in the root when `Layout.Dirs` does not list `""` | C10: "in a layout directory" | accepted and ignored: the character check applies only in a directory `Layout.Dirs` lists (the root only if it lists `""`) | `TestPathCollisions` root-not-in-`Dirs` case; plant EH2-12 |
| 40 | *(Added 2026-12-29, pass 3.)* A `Layout.Dirs` entry, or a segment of one, named like a generated file (`x_gen.go`, `x_gen_test.go`) | C13 (owner, 2026-12-29: "Refuse such names up front (Recommended)") | refused before any I/O, wraps `ErrInvalidPath`: `Layout.Dirs entry "<dir>": is named like a generated file` | `TestPathContract`; plant EH2-13 |
| 41 | *(Added 2026-12-29, pass 4.)* A `Layout.Dirs` entry or `File.Dir` with a segment ending in `.go`, ASCII case-folded (`gen.go`, `x_Gen.go`, `x.GO`, `a/b.go/c`): `Write` succeeded, then `Check` refused the folder as "a directory, not a regular file" | C13 widened (owner, 2026-12-29: "Refuse any .go-named folder (Recommended)") | refused before any I/O, wraps `ErrInvalidPath`: `Layout.Dirs entry "<dir>": is named like a Go source file` (a generated-file name keeps row 40's message) | `TestPathContract` five dir cases and the repro; plant EH2-16 |

Cases 14 and 15 are the open ones. Every other row above is decided or derived. The derived cases (11, 20, 31) follow
from rows the owner accepted and are recorded here so a reviewer can object; none changes ACP.

**OPEN-1: two existing entries that collide with each other (case 14).** C10 says "The set compared is the rendered
files, `Layout.Dirs`, and the existing entries of each layout directory", which read literally compares every pair in
the set, existing pairs included. Its tests list only a rendered name against an existing case variant. The hazard the
MADR names (a write replaces a file the caller owns, a removal deletes the file just written) needs a rendered or
removed path on one side. Three options:

1. *Compare the rendered paths and `Layout.Dirs` against everything, and the existing entries against nothing but
   them (Recommended).* A tree holding `Notes.txt` and `notes.txt` that the generator never writes or removes is
   accepted. Cost: the refusal depends on what is rendered, so a hand-written pair in a layout directory is the caller's
   to keep apart; reading the MADR's sentence as "against the rendered side" narrows its literal wording, so the MADR
   gets a dated note.
2. *Compare every pair, as the sentence reads.* Cost: `Write` and `Check` fail on any Linux tree with two hand-written
   names that differ only in case anywhere in a layout directory, with no generated file involved; the failure is on
   files the generator does not touch; one more test case (two existing entries, nothing rendered).
3. *Compare existing `*_gen.go` and `*_gen_test.go` candidates among themselves too, and the rest of the
   hand-written entries only against the rendered side.* Cost: a third rule; the case where it matters (a stale
   candidate beside a hand-written variant) already cannot hurt, because a removal names the exact spelling.

**OPEN-2: a rendered `File.Dir` that `Layout.Dirs` does not list (case 15).** `emit.Layout`'s doc comment says `Dirs`
is "the package directories under the output directory the files go into, "" for the root", but nothing enforces it. A
file in an unlisted directory escapes every layout-directory rule: no stale scan, no existing-entry comparison (C10),
no listing, and `Check` types it as a root file with the directory dropped (`filepath.Join(dir, gf.Name)`,
`output/check.go` line 359; pre-existing). C1, C5 and C10 do not say which outcome applies. Three options:

1. *Refuse it (Recommended).* `""` is always allowed, so a layout with no `Dirs` still writes the root; any other
   `File.Dir` must equal an entry of `Layout.Dirs` (exact spelling), else `ErrInvalidPath` naming it. Cost: a new refusal the table does not
   state (so the MADR gets a dated row note: C1); no current module is affected (ACP lists `unstable`; no other module
   requires this one); a plug-in that wrote an unlisted directory must list it.
2. *Allow it, and treat each `File.Dir` as a layout directory for C2, C5 and C10 in `Write` and `Check`.* Cost: stale
   cleanup would then also scan it, widening what `Write` can delete beyond what `Layout.Dirs` declares; `Check`'s
   package selection (`subDir`, first non-root only) still ignores it; more tests.
3. *Leave it unchanged: allowed, written, and outside every layout-directory rule.* Cost: the contract has a hole the
   owner's own C10 ruling ("the same inventory on every OS") does not cover, and `Check` keeps mistyping such a file.

**Consequence of doing nothing.** EH2 cannot be built without choosing both; a guess is a change the MADR does not
cover, the PLAN's own stop rule. Nothing else blocks the pass: the plan for the build is below, so the next pass starts
at the red tests.

**Build order once ruled (no code written).** (1) Red: `TestPathContract`, `TestRootPreflight` (junction case in
`output/root_windows_test.go`, listed in `testdata/goos-gated-tests.txt`), `TestWriteRooted`,
`TestCheckPreflightNoToolLaunch`, `TestCheckOverlayKeys`, `TestLayoutDirsAllValidated`, `TestPathCollisions`, the
amended `TestWriteStagingFailureReplacesNothing`, and the two seam moves of case 25; each run and seen failing on the
unchanged code (a missing symbol does not count: the stubs compile and fail on behaviour). (2) The path contract in a
new `output/paths.go` with `ErrInvalidPath` and `ErrPathCollision`, no `filepath` call (so it is the same on every OS).
(3) A rooted file-system seam (`rootFS`: `Lstat`, `Open`, `ReadFile`, `OpenFile`, `MkdirAll`, `Rename`, `Remove`) with
a recording and error-injecting fake in tests, replacing `writeWith`; `Write` and `staleFiles` through it. (4) `Check`:
rooted `build.Context` hooks and rooted reads, index-only backing names, preflight before `compileFor`. (5) The stub
`go` `record` mode, through new `.cfg` lines 3 and 4 only. (6) Plants EH2-01 to EH2-08 in `testdata/plants.json`;
`make plants PHASE=EH2`. (7) Gates as the PLAN says, the Windows leg of `./output` on the Windows laptop, race50 not
needed unless a goroutine or timer test is added. (8) Docs: doc comments, `docs/architecture.md`, `CHANGELOG.md`.

**Files.** Changed: this PLAN only. Nothing staged.

**Gates.** None run: no code changed. `make check-records markdownlint` is run on this entry (see the handoff).

### EH2, pass 2 (2026-12-28)

**Approval and rulings.** Pass 1 stopped before code on two open cases. The owner ruled them on 2026-12-28:
OPEN-1 (C10): "Only generated vs everything (Recommended)"; OPEN-2: "Refuse undeclared folders (Recommended)". Both
are recorded in the MADR (a dated note on C10, a new row C12, one Consequences bullet) and in the EH2 table above
(rows 14 and 15 struck as open, now decided). The owner's rules for the pass: "red-first development prevents this
shit"; "assess edge cases and stop fucking around doing adhoc disorganized shit". The three derived cases of pass 1
(rows 11, 20 and 31) are decided as pass 1 read them: a rendered directory against an existing case-variant
directory is refused as row 10 is; a directory named like a generated file (`old_gen.go/`) is a wrong-kind
candidate, refused; the module packages `Check` imports have their directory and `.go` candidates held to C2 when
imported, and an import path whose relative part climbs out of the root fails at the root boundary. Each has a test
(below).

**Result: built; every row tested; plants EH2-01 to EH2-10 caught; gates below.**

**Order (red first).** (1) Rulings and rows recorded. (2) The plumbing that is not behaviour: `output/rootfs.go`
(the `rootFS` seam over one `*os.Root`), the two sentinels, the stub `go` `record` mode. (3) Tests written, with
two compile-only stubs (`writeRoot`, `checkWith`) that ignored the new contract: `go test ./output` failed on
behaviour, 87 FAIL lines in 11 top-level tests (log kept as `eh2p2-red.txt` in the pass scratch directory): the
unrooted-seam tests, the missing sentinels' refusals, the second-directory file typed as a root file ("package b;
expected package widgets"), the overlay run against a stub that had no `go.mod`. (4) The stubs removed and the
contract built; the full package green (`ok`, 1.5 s). (5) Plants added to `testdata/plants.json` after the code, so
each anchor is the code that exists.

**What was built.**

* `output/paths.go`: `ErrInvalidPath`, `ErrPathCollision`; `validatePaths` (the layout's `Dirs` in listed order,
  then each file's directory, name and listing, then collisions; no `path/filepath` call, so every host decides the
  same); the folded comparison and its member kinds (a file, a `Layout.Dirs` entry, a directory above an entry).
* `output/rootfs.go`: the `rootFS` seam and `osRoot` over `os.Root`; `openOutputRoot` keeps Check's text "output
  directory <dir>: does not exist".
* `output/tree.go`: `inspect`, the preflight both operations run (chain of directories, rooted listing, candidate
  character set, collisions with existing entries, regular-file checks of targets and stale candidates, header
  reads last); `tree` with the `go/build` `ReadDir`, `OpenFile`, `IsDir` and `HasSubdir` hooks.
* `output/write.go`: `Write` validates, opens the root, and calls `writeRoot` over the seam; staging is
  `Root.OpenFile` with `O_WRONLY|O_CREATE|O_EXCL` under `.<name>.<random>.tmp` (`crypto/rand.Text`, lower-cased).
  `writeWith` is gone.
* `output/check.go`: `Check` is `checkWith("go", ...)`; the preflight runs before the toolchain; discovery and
  parsing go through the root (a `tree`); `compileFor` names backing files `<index>.go` and keys by the validated
  path; `Check`'s file name for a parsed generated file carries its directory (the line 359 fix); the file of a
  layout directory other than the root and the first non-root one is neither typed as a root file nor refused.
* `testdata/stubgo/main.go`: the `record` mode (cfg line 3 log, line 4 overlay evidence); `env GOVERSION` and `noop`
  unchanged (`make test-scripts`, 174 tests, OK).

**Tests, by row.** `TestPathContract` (C1; 30 subtests, a missing root, exact messages, the first violation over 20
runs), `TestUndeclaredFileDir` (C12), `TestPathCollisions` (C10: 21 refusals, 7 accepted, the OPEN-1 pair through
the seam on every host, and on disk where the file system keeps both names), `TestLayoutDirsAllValidated` (C5), `TestRootPreflight` (C2: root missing, file, link; links
in the root, out of it, dangling, as layout directory, parent, target, stale candidate; wrong kinds),
`TestRootPreflightSeam` (named pipe, device, reparse point, `Lstat`, `ReadDir`, header-read and compare permission
errors), `TestRootPreflightModulePackage` (row 31), `TestRootPreflightJunction` (Windows only), `TestWriteRooted`
(C3: relative slash names, exclusive creation, an engine-made temporary name, renames and removals through the
seam, a decoy `Name()`, a sentinel sibling unchanged), `TestCheckPreflightNoToolLaunch` (C4: seven refusals, none
launches the recording stub; a control that does), `TestCheckOverlayKeys` (C4), and the amended
`TestWriteStagingFailureReplacesNothing`, `TestWriteStagedFileFailureReplacesNothing` and
`TestWriteRenameFailureReports`, the last two moved onto the seam with their assertions unchanged.
`TestRootPreflight` was split in three top-level tests only to stay under the repository's cognitive-complexity
lint limit (50); the MADR's name `TestRootPreflight` still names the root and entry cases.

**Deviations and readings (for the owner to object to).**

1. *The stub `go` is passed by name, not put on `PATH`* (step 5 said "the `output` tests build the stub once and put
   it first on `PATH`"). `checkWith(goBin, ...)` takes the command; `Check` passes `"go"`. A `PATH` change is
   process-wide and the package's tests run in parallel and also need the real `go` (`TestCheckOtherPlatforms`), so
   one test could not set it. Same behaviour pinned; nothing else changes.
2. *EH2-04's mutation* is "a preflight failure is ignored, so the toolchain launches" (annotated in the plant
   table). The order of calls inside `checkWith` cannot be planted by one small replacement.
3. *The root is listed for the C10 comparisons whether or not `Layout.Dirs` names it* (noted on C10 in the MADR):
   `""` is always allowed, so a rendered root file meets the same case-variant hazard. Only `Layout.Dirs` entries
   are scanned for stale files, as before.
4. *Files of a layout directory other than the root and the first non-root one are no longer type-checked as root
   files.* Before, `Check` put them in the root's file list, so a second listed directory with a differently named
   package failed the root check ("package b; expected package widgets"). C5 says only the first non-root package
   is checked; this follows it. It is the line 359 defect seen from the other side. Output of a layout with two
   non-root directories can differ from before only by no longer failing that way; ACP has one.
5. *`go/build` also gets a `HasSubdir` hook returning "not found"*, so the import-path lookup does not touch the
   file system outside the root. Import paths are not derived from the tree.
6. *Staging a root file with `Layout.Dirs` not listing `""`*: unchanged and allowed (C12).

**Gates (this macOS machine unless named).**

| Gate | Result |
| :--- | :--- |
| red | `go test -count=1 ./output`: exit 1, 87 FAIL lines (`eh2p2-red.txt`) |
| green | `go test -count=1 ./output`: ok |
| `make test` on the Linux machine | status 0 through `run-on-host` on the Linux machine: 11 packages `ok`, no FAIL (`eh2p2-maketest.txt`); the on-disk existing-pair case runs there, on a case-sensitive file system |
| plants, `make plants PHASE=EH2` | local preview: 10 of 10 CAUGHT (one anchor first failed to compile, EH2-05, and was corrected before it counted); Linux machine: 10 of 10 CAUGHT, exit 0 (`eh2p2-plants.txt`) |
| `./output` on the Windows laptop | `ok`, 36 top-level tests pass, the junction test passes; two subtests skip by their own guards (the read-only-directory case, and the on-disk existing pair, which a case-folding file system cannot hold) |
| `make pre-add-check` (through `run-heavy`) | exit 0: fmt-check, vet, lint, cross-check, tidy-check, module-check, test-scripts (174), ci-steps-check, check-records, markdownlint (0 issues) |
| golangci-lint v2.15.0, `CGO_ENABLED=0` | darwin, linux, windows: 0 issues each (first run: 15; fixed: unused `nolint` directives, shadowed `path`, a tagged switch, `maps.Copy`, `strings.CutLast`, a trailing blank line, the complexity split) |
| `python3 scripts/check_goos_tests.py` | 4 gated tests, 4 listed, 0 FAIL |
| `make parity` against a scratch clone of the ACP repository at `10a80569eb84` | 920 files compared, identical; 7 generated files LF; the clone is clean |

**Plant evidence (each seen failing on a deliberately broken scratch copy).**

| Plant | Failure observed |
| :--- | :--- |
| EH2-01 | `--- FAIL: TestPathContract` (`..` reported as "ends with a dot", not "is a dot segment") |
| EH2-02 | `--- FAIL: TestRootPreflight` (a linked layout directory reported "is not a directory") |
| EH2-03 | `--- FAIL: TestWriteRooted` (the unrooted rename fails on the decoy root name) |
| EH2-04 | `--- FAIL: TestCheckPreflightNoToolLaunch` (the stub logged a call after a refusal) |
| EH2-05 | `--- FAIL: TestCheckOverlayKeys` (backing name `0_types_gen.go`) |
| EH2-06 | `--- FAIL: TestLayoutDirsAllValidated` (the linked second directory is accepted) |
| EH2-07 | `--- FAIL: TestPathCollisions` (case-only pair accepted) |
| EH2-08 | `--- FAIL: TestPathCollisions` (`a~1_gen.go` accepted) |
| EH2-09 | `--- FAIL: TestPathCollisions` (the seam's existing pair refused) |
| EH2-10 | `--- FAIL: TestUndeclaredFileDir` (the unlisted directory accepted) |

**Not done, and why.** The EH2 pre-push cross-OS run (macOS, Linux and Windows by name) is the pre-push run's, not
this pass's. Race50 was not run: no goroutine or timer test was added (the new tests use `t.Parallel` only).
`docs/README.md` has no row for this pass; its uncommitted change and `docs/reports/0007-REPORT-ecosystem-and-standards-assessment.md`
were in the tree before this pass and are not in its staging list. Nothing staged, nothing committed.

**Files.** `output/paths.go`, `output/rootfs.go`, `output/tree.go`, `output/write.go`, `output/check.go`,
`output/paths_test.go`, `output/root_test.go`, `output/root_windows_test.go`, `output/seam_test.go`,
`output/write_test.go`; `testdata/stubgo/main.go`, `testdata/goos-gated-tests.txt`, `testdata/plants.json`;
`docs/architecture.md`, `CHANGELOG.md`; the 0005 MADR and this PLAN. The list is `staging-eh2.txt` in the pass
scratch directory.

### EH2, pass 3 (2026-12-29)

**Approval and rulings.** The owner ruled on the code review of pass 2: "Pass 3: fix all (Recommended)"; and, on a
folder named like a generated file: "Refuse such names up front (Recommended)". The ruling is row C13 in the MADR
and row 40 of the EH2 table. The owner's rules: "red-first development prevents this shit"; "assess edge cases and
stop fucking around doing adhoc disorganized shit".

**Result: five findings fixed, each red first; plants EH2-01 to EH2-15 caught.**

| # | Finding | Fix | Red first | Plant |
| :--- | :--- | :--- | :--- | :--- |
| 1 | the folders above a `Layout.Dirs` entry were never listed, so `Dirs` `a/b` beside an existing `a/B` was accepted (on disk and in a seam listing) | `inspect` lists the root, then each entry preceded by its parents (`listing`), for the case comparison only; the stale scan and the character check keep to the `Layout.Dirs` directories | `TestPathCollisions` parent cases: 2 FAIL (`eh2p3-red.txt`) | EH2-11, EH2-15 |
| 2 | the stale-candidate character check ran in the root when `Layout.Dirs` did not list `""` (C10 says "in a layout directory") | the check is gated on the directory being an entry of `Layout.Dirs` | `TestPathCollisions` root-not-in-`Dirs` case: FAIL (`tÿpes_gen.go` refused) | EH2-12 |
| 3 | a `Layout.Dirs` segment named like a generated file (`x_gen.go`): the first run makes it, the next run refuses it as a wrong-kind stale candidate (owner ruling, C13) | `validDir` refuses a segment with `genName`, before any I/O, wrapping `ErrInvalidPath` | `TestPathContract`: 4 dir cases and the first-run case in an existing root FAIL | EH2-13 |
| 4 | replacing `remove(r, temps)` with `nil` at the stage-failure path passed the whole package: the test failed every `OpenFile`, so nothing was staged first | `closeOnOpen` fails only the third file; asserts three `OpenFile`, three `Remove` (two staged, the failed third), nothing replaced, no temporary left. PLAN row 25's claim is struck through with a note | the `nil` plant is the red: EH2-14 CAUGHT | EH2-14 |
| 5 | plant EH2-10 named row C1, and `paths_test.go` said "the C1 note" | EH2-10 row C12; the test comment says C12 | n/a | n/a |

Plant EH2-06 was re-anchored, because finding 1 replaced the line it broke (`slices.Concat` became `listing`); it breaks
the same thing (only the first two directories listed) and is caught.

**Gates.** (Scratch files in the pass directory.)

| Gate | Result |
| :--- | :--- |
| red | `go test -count=1 ./output` before the code: exit 1, `TestPathCollisions` (3 subtests) and `TestPathContract` (5 subtests) FAIL (`eh2p3-red.txt`) |
| green | `go test -count=1 ./output`: ok |
| plants, `make plants PHASE=EH2` on the Linux machine | 15 of 15 CAUGHT, exit 0 (`eh2p3-plants2.txt`); the first run caught 14 and failed EH2-06 as stale (anchor, above), fixed once |
| `./output` on the Windows laptop | `ok` (11 s) (`eh2p3-win.txt`) |
| `make pre-add-check` (through `run-heavy`) | exit 0 (`eh2p3-preadd.txt`): 174 script tests, check-records, markdownlint 0 issues |
| golangci-lint, `CGO_ENABLED=0` | darwin, linux, windows: 0 issues each |
| `make parity` against a scratch clone at `10a80569eb84` | 920 files compared, identical; 7 generated files LF; ACP output unchanged |

**Not done, and why.** The pre-push cross-OS run is the pre-push run's. No goroutine or timer test was added, so no
race50. `docs/README.md` and `docs/reports/0007-*` were dirty before the pass and are not in the staging list.
Nothing staged, nothing committed.

**Files.** The pass-2 list plus nothing new: `output/paths.go`, `output/tree.go`, `output/write.go`,
`output/paths_test.go`, `output/write_test.go`, `testdata/plants.json`, `docs/architecture.md`, `CHANGELOG.md`, the
0005 MADR and this PLAN. `staging-eh2.txt` is unchanged in content.

### EH2, pass 4 (2026-12-29)

**Approval and ruling.** The owner ruled on the pass-3 review follow-on: "Refuse any .go-named folder (Recommended)".
Row C13 is widened (MADR amendment of the same date) and row 41 of the EH2 table records it. The owner rules: "red-first
development prevents this shit"; "assess edge cases and stop fucking around doing adhoc disorganized shit".

**Result: one finding fixed, red first; plants EH2-01 to EH2-16 caught.**

Finding: `Check`'s `sources` (`output/tree.go`) requires every `*.go` entry of a package directory to be a regular file,
so a `Layout.Dirs` folder such as `gen.go` let `Write` succeed and `Check` then fail with "is a directory, not a
regular file". Fix: `validDir` also refuses a segment whose ASCII-folded form ends in `.go`, before any I/O, wrapping
`ErrInvalidPath`: `Layout.Dirs entry "<dir>": is named like a Go source file`. A generated-file name keeps its own
message (that check runs first). Records: PLAN step 7 and the EH2 Exit line corrected to name C13 and EH2-01 to EH2-16
(they still said EH2-10 and "C10 and C12"); the plant count is 56.

| Gate | Result |
| :--- | :--- |
| red | `go test -count=1 ./output` before the code: exit 1, six subtests FAIL: five `.go`-named dir cases (`gen.go`, `x_Gen.go`, `gen.go/sub`, `a/b.go/c`, `x.GO`) and the Write-then-Check repro (`eh2p4-red.txt`) |
| green | `go test -count=1 ./output`: ok (`eh2p4-green.txt`) |
| plant EH2-16 and `make plants PHASE=EH2` on the Linux machine | 16 of 16 CAUGHT, exit 0; EH2-16 fails `TestPathContract` (`eh2p4-plants.txt`) |
| `./output` on the Windows laptop | ok, 11 s (`eh2p4-win.txt`) |
| `make parity` against a scratch clone at `10a80569eb84` | 920 files compared, identical; 7 generated files LF (`eh2p4-parity.txt`) |
| `make pre-add-check` (through `run-heavy`) | exit 0, markdownlint 0 issues (`eh2p4-preadd.txt`) |

**Follow-ups, not fixed (2026-12-29).**

* Cleanup after a failed `MkdirAll` (`output/write.go`, line 103) is untested. Pre-existing; not in any EH2 row.
* For the coordinator: `internal/mutate` fails on the Windows laptop at `git init -b main` (exit 128), probably that
  host's git version; unconfirmed, not investigated here. *(2026-12-29: fixed in record 0003, `c35d7a8`: git 2.56.0 on Windows refuses the null device as `GIT_CONFIG_GLOBAL`.)*

**Not done, and why.** The pre-push cross-OS run is the pre-push run's. No goroutine or timer test was added, so no
race50. Nothing staged, nothing committed.

**Files.** The pass-3 list: `output/paths.go`, `output/paths_test.go`, `testdata/plants.json`, the 0005 MADR and this
PLAN. `staging-eh2.txt` is unchanged in content.

### EH3, pass 1 (2026-12-29)

**Approval.** The owner, 2026-12-28: "approved to start go-schemagen 0005 plan whenever possible". EH1 is committed
(`78310a4`); EH2 and the report 0007 edits are committed (`6e43454`, `e246692`). Rules of the pass, from the owner:
"red-first development prevents this shit" and "assess edge cases and stop fucking around doing adhoc disorganized
shit". So the pass lists every input and state before any code, and stops on a case the MADR's table does not decide.

**Result: stopped before code, on two open cases (OPEN-1, OPEN-2 below). No production or test file was written.**

**Re-ground at `e246692`.** Read: `load/load.go` (`DuplicateKey` 291 to 303, `duplicateIn` 308 to 354, `splitNode` 176
to 224, `ParseSchema` 420 to 452), `internal/parity/acp/acpload/meta.go` whole, `manifest.go` (`ParseManifest` 89 to
112, `buildManifest` 312 to 396, `ManifestReproduces` 402 to 428, `readRawDefs` 497 to 509), `promote.go` 37 to 66,
`internal/parity/cmd/paritygen/main.go` whole, `model/model.go` (`Build` 343, `resolve` 352 to 460), `model/cycles.go`
whole. B9's citation moved: the walk is `load/load.go` lines 295 to 354 (the MADR says 261 to 320, from before EH1
added `splitNode`'s presence logic; the 0007 assessment already notes it). `meta.go` lines 32 to 44 and `manifest.go`
lines 89 to 112 stand as cited. `walkCount`, `refWalkVisits`, `Limits`, `Loader` and `inputs` do not exist yet, as
the PLAN says. No drift that changes a row's meaning. Probed ACP fact: the committed schema has properties named
`default`, `enum` and `const` (`internal/parity/acp/testdata/sdk/schema/schema.json` lines 1779, 1842 and 1847), each
holding a schema, which bears on OPEN-1.

**Inputs and states EH3's rows can meet, against the MADR's table.** Row = decided by that row. "Derived" = not
stated in a row but forced by it; the basis is given and a test pins it. "Unchanged" = no row touches it.

| # | Input or state | Where decided | Outcome in EH3 | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `Limits` with a zero field | B1 | the S43 default (16 MiB, 64 MiB, 128, 10,000, 64) | `load.TestCaps` |
| 2 | `Limits` with a positive value below the default | B1 | allowed and enforced | `load.TestCaps` (override of 5 loads 5, refuses 6) |
| 3 | `Limits` negative, or above the default | B1 | `NewLoader` returns an error naming the limit and its cap, before any read; plant EH3-01 | `load.TestCaps` |
| 4 | Input of exactly `FileBytes`, whitespace included; one byte more | B1, B7 | exact loads; one more refused naming the file cap and the source label, no pointer (the token was never decoded) | `load.TestCaps`, `load.TestBoundedAcquisition` |
| 5 | A reader longer than the cap | B7 | at most `min(FileBytes, remaining)+1` bytes are read; a recording reader sees no read past the probe byte; the stat size is never consulted; plant EH3-02 | `load.TestBoundedAcquisition` |
| 6 | Input over `FileBytes` and over the remaining run budget | B1, B7, B8 | derived: the probe is `min(FileBytes, rem)+1`, so with `rem` below `FileBytes` only the run budget can be seen exceeded and it is named; otherwise the file cap; one message each, the same on every run | `load.TestRunBudget` |
| 7 | A reader that fails mid-read | B7 | `Acquire` returns the error wrapped with the label; the loader is failed; no bytes returned | `load.TestBoundedAcquisition` |
| 8 | Malformed JSON | B7, B9 | the walk leaves it to the decoder (`errNotJSON` is not a cap refusal); the decode step fails and fails the session; no usable schema | `load.TestBoundedAcquisition`, existing `load/load_test.go` cases |
| 9 | Depth 128 passes, 129 fails, root container is depth 1, the check precedes descent; also under an `x-` value, a `default`, a `const`, an `examples`; refusal names the JSON Pointer; plant EH3-03 | B7, B9 | refused with the pointer of the offending container, S43's cap named | `load.TestNestingCap` |
| 10 | A depth violation in an ignored top-level key (`definitions`, `$comment`) | B7 "even under ignored metadata" | refused (depth and duplicate keys apply to every byte of an input) | `load.TestNestingCap` |
| 11 | One `enum` array of exactly 10,000; of 10,001; the cap is a refusal at the 10,001st element, pointer naming the array | B1, B15 | 10,000 loads; 10,001 refused naming the cap and the array's pointer. The count is made at the element, so the refusal is the first in document order (F14) | `load.TestCaps` |
| 12 | Two `enum` arrays of 6,000 in one document | B15 | loads (per keyword, never summed); plant EH3-08 | `load.TestCaps` |
| 13 | An `enum` key holding 10,001 entries under `default`, `const`, `enum`, `examples` or an `x-` key | B1, B15 | not counted; the walk still descends for duplicate keys and depth | `load.TestCaps`, `load.TestOneWalkPerInput` (duplicate key inside a `default` object still refused) |
| 14 | **A property, `$defs` name or other schema-map key spelled `default`, `const`, `enum`, `examples` or `x-...`, holding a schema that has an `enum` array** | B9 says the walk skips counting under those keys; B15 says the instance data of those keywords is exempt | ~~**OPEN-1**~~ decided (owner, 2026-12-29, "Position-aware walk (Recommended)"): the values of `properties`, `$defs`, `patternProperties` and `dependentSchemas` are name maps, every key a name; the schema under a name `default` is counted | `load.TestCaps` name-map cases; plant EH3-13 |
| 15 | Lower `MaxEnum` override (5): 5 loads, 6 refused | B1, B15 | as stated | `load.TestCaps` |
| 16 | A manifest fragment through the loader with 10,001 enum entries; with a deep fragment | B8, B15 | the same rules, since the manifest is walked whole, root depth 1 | `load.TestCaps` manifest case, `load.TestNestingCap` |
| 17 | Two violations in one input (a depth violation and an enum violation; two enum violations) | F14 | the first in document order is the one returned, the same across 20 runs; plant EH3-11 | `load.TestLimitErrorOrder` |
| 18 | A cap violation and a later duplicate key, and a duplicate key and a later cap violation | F14, B9 | document order decides: whichever token the walk reaches first | `load.TestLimitErrorOrder` |
| 19 | A cap violation after an unknown keyword in an earlier `$defs` member | B9 | caps run before decode: a member holding an unknown keyword, then a member 129 levels deep, fails with the nesting cap; plant EH3-05 | `load.TestCapsBeforeDecode` |
| 20 | A cap refusal inside input that later turns out malformed | B9 | the cap refusal is returned, never swallowed as `errNotJSON` | `load.TestNestingCap` |
| 21 | One input through a session: schema, meta, manifest | B9, B14 | the walk runs once each (counter 1); `ParseSchema` keeping its own `DuplicateKey` reads 2; plants EH3-06, EH3-12 | `load.TestOneWalkPerInput` |
| 22 | Exported `DuplicateKey(b)` | B9, B14 | same signature, same duplicate message; now also refuses a cap violation with the default limits (no byte cap: the caller owns the bytes) | `load.TestOneWalkPerInput`, existing `acpload/load_test.go` lines 131 to 161 |
| 23 | `ParseSchema(b, ext)` | B8, B9 | single-input convenience on a private loader: size checked against both caps, charged, walked once in place, decoded through the same decoder; same errors as today for today's inputs | existing `load/load_test.go`, `load.TestOneWalkPerInput` |
| 24 | Existing duplicate-key, wrong-case, null-`deprecated`, extension, S50 number-text cases | B9 | unchanged messages | existing tests and `refuse-duplicate-key`, `refuse-keyword-case`, `refuse-deprecated-null` engine cases, unchanged |
| 25 | Four 16 MiB inputs fill 64 MiB; a nonempty fifth | B8 | the fifth fails the run budget; the same with a lower shared cap; run through the real loader at scaled caps so no test writes 64 MiB | `load.TestRunBudget` |
| 26 | Reading the same input again | B8 | charged again; reparsing owned bytes is not | `load.TestRunBudget` |
| 27 | A missing optional input | B8 | `found=false`, nothing charged | `load.TestRunBudget`, `acpload` inputs test |
| 28 | After any failure (read, cap, budget, walk, decode, cancel) | B8 | sticky: every later `Acquire` and `DecodeSchema` returns the first error at once, with no read and no charge; no reset | `load.TestRunBudget` |
| 29 | Two `Loader`s | B8 | share nothing: exhausting one leaves the other's budget whole; no goroutine test (not safe for concurrent use by design) | `load.TestRunBudget` |
| 30 | `Acquire` or `DecodeSchema` with a nil context; a context already canceled | B8, B18 (EH4) | born with `ctx` first; nil returns an error naming the operation, a canceled one fails the session. EH4 owns the tests (`TestNilContext`, `TestParseCancel`); EH3 adds only the check | EH4 |
| 31 | `DecodeSchema` | B8 | no walk, no charge; two calls give two trees that share no `*Definition` | `load.TestOneWalkPerInput`, `acpload` inputs test |
| 32 | ACP run input object: first read, repeat read, absent optional file | B8, B14 | one `os.Open` and `Acquire` per physical file per run; later readers decode fresh values from the owned bytes with no read, charge or walk; the plain-text `version` file stays outside the budget | `acpload` inputs test (counts opens through a seam, walk counter 1 per file) |
| 33 | `paritygen` run with a manifest | B8, B14 | one `inputs` for the whole run, passed to the committed load and to `renderUnstable`; a manifest or metadata file crossing the shared or file cap fails the run; plant EH3-04 (a fresh session for the manifest lets a combined run succeed) | `paritygen.TestSharedSession` with scaled `Limits` through a package-level seam |
| 34 | `buildManifest`, `ManifestReproduces`, `PromoteStable` | B8, B14 | each reads through one `inputs` per run; `PromoteStable` decodes its own encoder output walk-free and uncharged; `acpload.WriteUnstableManifest` and `PromoteStable` each own their session | `acpload` manifest and promote tests, unchanged assertions |
| 35 | Exported `ParseManifest(b)`, unexported `parseMeta(b)` on raw bytes | B9, B14 | keep their `DuplicateKey` call and signatures | `acpload/load_test.go` lines 153 to 161, unchanged |
| 36 | A file that fails in the run, then the run continues in the same `inputs` | B8 "no reset or retry" | derived: `inputs` is sticky like `Loader` (a decode error of one file makes a later read return the first error without I/O) | `acpload` inputs test |
| 37 | `Build` with a same-instance `$ref` chain of 64 hops, of 65 | B1, B13 | 64 builds, 65 refused naming the cap, the first definition (sorted) whose chain exceeds it and its pointer; plant EH3-07 on the flatten reset | `model.TestRefHopCap` |
| 38 | What is one hop, and the edges of a same-instance path | B13 | derived from S45 and S49: a `$ref` to `#/$defs/X` is one hop; the edges are a definition's own `$ref`, an `allOf`, `anyOf` or `oneOf` entry (inline entries are searched for the same edges), and a flattened member. A property, `items` or `additionalProperties` value starts a new path, and its own `$ref` is hop 1 of it. The maximum across branches is taken, not the sum | `model.TestRefHopCap` |
| 39 | A branch, a cross-file merge, productive recursion (pointer, array, map), the S49 no-indirection cycles | B13 | branch: maximum, not sum; merged schema checked as one graph; recursion through a property builds; a plain cycle is refused by S45 and S49 with their existing messages and is not consumed by the hop count (an active-name guard breaks it) | `model.TestRefHopCap` |
| 40 | A 20-level binary fan-out `$ref` DAG | B13 | memoized per target; the visit counter `refWalkVisits` stays under 1,000 (a path-enumerating walk is over 2,000,000); no wall clock | `model.TestRefHopCap` |
| 41 | An external `$ref` | B13, C9 | unchanged: refused | existing |
| 42 | **How a caller's lower `MaxRefHops` (a field of `Limits`, B1) reaches `Build`, which takes no `Loader`** | B1 names the override; B13 says "direct `Build`"; no row says how the limit gets there | ~~**OPEN-2**~~ decided (owner, 2026-12-29, "Field on model.Input (Recommended)"): `model.Input.MaxRefHops int`, zero is 64, negative or above 64 refused by `Build` before any work | `model.TestRefHopCap` override cases; plant EH3-14 |
| 43 | `Build` input with an `Items`, `If`, `Then`, `Not`, `AdditionalProperties`, `UnevaluatedProperties`, or an `anyOf`/`oneOf`/`allOf` member that points back at an ancestor | B16 | refused with the exact cycle message naming the path, even past 128 iterations; the cycle check precedes the depth check on each node; plant EH3-09 | `model.TestBuildInputBounds` |
| 44 | A chain of 128 subschema levels, of 129 (the definition itself is level 1) | B16 | 128 builds, 129 refused with the depth message and the path; plant EH3-10 | `model.TestBuildInputBounds` |
| 45 | One `*Definition` shared by two sibling properties; a shared subtree reached at a shallow level and again at a deep one | B16 | the first is a DAG and builds (completed set). Derived for the second: a completed node stores its subtree height, so a node reached again deeper is still checked against 128 on the current path ("on the current path") | `model.TestBuildInputBounds` |
| 46 | `Build` input with nil children, a nil `Schema.Defs` entry, a boolean schema | B16 | nil-safe; boolean schemas are leaves | `model.TestBuildInputBounds` |
| 47 | B16 and B13 against each other and against EH1's refusals | B16 "before other work" | B16 runs first in `Build`, then B13, then `checkRefs` and the rest, so a cycle reports its cycle and not a stack overflow | `model.TestBuildInputBounds`, `model.TestRefHopCap` |
| 48 | Loaded documents against B16 | B16 | a loaded document can reach at most 126 subschema levels (each costs at least one JSON level and the root and `$defs` cost two), so B16 never refuses a loaded input | `model.TestBuildInputBounds` (a 126-deep loaded chain builds) |
| 49 | ACP's own run | F8, S11, S38 | output and inventory unchanged; the parity run reads through one loader | the four parity checks |
| 50 | The S43 benchmark bound | B9 | E1 warm stays within EH0's recorded bound (396.85 ms baseline, 436.5 ms bound) | `scripts/bench_runs.py` through `run-heavy` on this Mac, alone in the queue, at the end of the build |
| 51 | Data race on the walk counter and the visit counter | B9, B13 | both are atomics (tests may run in parallel packages); no goroutine test is added | `go test -race ./load ./model` |

Cases 14 and 42 are the open ones. Every other row above is decided or derived. The derived cases (6, 36, 38, 45, 47,
48) follow from rows the owner accepted and are recorded here so a reviewer can object; none changes ACP.

**OPEN-1: which keys end enum counting in the walk (case 14).** B9 and the plan step 4 say the walk does not count
`enum` arrays "under `default`, `const`, `enum`, `examples` or an `x-` key". The walk reads keys with no schema
position, so read literally it also stops at a property, a `$defs` name or any map key spelled that way. ACP has such
properties (`default`, `enum`, `const`), each holding a schema. A subschema under `properties.default` with an
`enum` of 10,001 entries would load uncounted, which is the bypass B1's cap exists to close; B15 itself says only the
keywords' own instance data is exempt, which a property name is not. Three options:

1. *Make the walk position-aware (Recommended).* The values of `properties`, `$defs`, `patternProperties` and
   `dependentSchemas` are name maps: their keys are names, never keywords, so a key spelled `default` there neither
   hides nor suppresses anything, and the schema it holds is counted. Everywhere else the five key forms end counting.
   Cost: the walk tracks one flag per object (is this a name map) and a short fixed list of map keywords; one more
   test case family (a property named `default` holding a 10,001-entry `enum` is refused); the MADR gets a dated note
   on B9 (the key rule is applied by position) and B15 needs none.
2. *Keep the literal key rule.* A schema map key spelled like an instance-data keyword hides its subtree from the
   enum count. Cost: a known bypass of B1 and B15 (still bounded by the 16 MiB file cap and the 64 MiB run cap, so no
   unbounded growth); the MADR gets a dated note recording the hole; fewest changes.
3. *Count every `enum` array wherever it sits, instance data included.* Cost: refuses a `default` or `const` holding
   a large array that has an `enum` key, which B1 and B15 say loads; it contradicts two rows.

**OPEN-2: how `MaxRefHops` reaches `Build` (case 42).** `Limits` has the field (plan step 2, B1: "a positive lower
override is allowed"), and B13's check runs in `model.Build`, which takes `model.Input{Schema, Provenance, File,
Plugin}` and no loader. Nothing in B8, B13 or the PLAN carries the number across. Three options:

1. *A `MaxRefHops int` field on `model.Input` (Recommended).* Zero is 64; a negative or above-64 value is refused by
   `Build` before any work, the same rule as `NewLoader`. The field is a public addition to `Input` (additive; EH4
   and EH5 change `Build`'s signature anyway). Cost: a caller that sets `Limits` on its loader must set it twice; the
   MADR gets a dated note on B13.
2. *Carry it on `load.Schema`.* A `Loader`-built schema holds its limit and `Build` reads it. Cost: a hidden coupling;
   `MergeManifest` and any plug-in that builds a `load.Schema` by hand drop it silently, so the override works for
   some inputs and not others.
3. *Drop `MaxRefHops` from `Limits`.* The hop cap is fixed at 64 and has no override, since B1's "lower override"
   sentence then applies to the other four limits. Cost: `Limits` loses a field the PLAN names; B1 and plan step 2 get
   a dated note; a test cannot use a smaller number, so `TestRefHopCap` builds 64- and 65-hop chains.

**Consequence of doing nothing.** EH3 cannot be built without choosing both: OPEN-1 changes the walk's one pass, and
OPEN-2 changes `Limits`' and `Input`'s shape. A guess is a change the MADR does not cover, the PLAN's own stop rule.
Nothing else blocks the pass.

**Build order once ruled (no code written).** (1) Red, each seen failing on the unchanged code on behaviour, not a
missing symbol (stubs first): `load.TestCaps`, `TestBoundedAcquisition`, `TestNestingCap`, `TestRunBudget`,
`TestCapsBeforeDecode`, `TestOneWalkPerInput`, `TestLimitErrorOrder`, `paritygen.TestSharedSession`,
`model.TestRefHopCap`, `model.TestBuildInputBounds`, an `acpload` inputs test. (2) `load`: new `limits.go` with
`Limits`, `Loader`, `NewLoader`, `Acquire`, `DecodeSchema`; the walk gains the pointer slice, the depth and enum
counts and the atomic `walkCount`; `ParseSchema` and `DuplicateKey` on the shared walk. (3) `acpload`: `inputs` (the
PLAN says unexported, which `paritygen`, another package, cannot share, so an exported name or constructor is a
derived choice recorded in the pass that builds it), `decodeMeta`, `decodeManifest`, the `...From` helpers,
`PromoteStable`. (4) `paritygen` shares one `inputs`; a package-level `runLimits` seam for the scaled test. (5)
`model`: B16's walk, then B13's, with the atomic `refWalkVisits`. (6) Plants EH3-01 to EH3-12;
`make plants PHASE=EH3`. (7) Gates: `make pre-add-check`, golangci-lint for darwin, windows and linux with
`CGO_ENABLED=0`, `make parity` against a scratch clone at `10a80569eb84`, the four parity checks, `-race -count=50`
with `GOMAXPROCS=2` only if a goroutine or timer test is added (none planned), the benchmark bound of case 50 through
`run-heavy`, and `./load ./model ./internal/...` on the Windows laptop with `internal/mutate` excluded (its
`git init -b main` failure on that host is the coordinator's open follow-up). (8) Docs as the PLAN says.

**Files.** Changed: this PLAN only. Nothing staged.

**Gates.** `make check-records markdownlint` on this entry: see the handoff.

### EH3, pass 2 (2026-12-29)

**Rulings recorded first.** The owner, 2026-12-29: OPEN-1 (case 14) "Position-aware walk (Recommended)"; OPEN-2 (case 42)
"Field on model.Input (Recommended)". Both are marked decided in pass 1's table and carried as dated notes on B9 and B13
and an "EH3 rulings, 2026-12-29" section of the 0005 MADR. Derived cases 6, 36, 38, 45, 47 and 48 were built as pass 1
read them; each has a test that passes and none was found wrong. Two plants were added for the rulings: EH3-13 (a name
in a name map read as a keyword) and EH3-14 (`Input.MaxRefHops` ignored); the plant count is 58.

**Built.** `load/walk.go` (the position-aware walk: depth, per-keyword enum count, duplicate keys, JSON Pointer from
its own segments, built only for a refusal), `load/limits.go` (`Limits`, `NewLoader`, `Loader.Acquire`,
`Loader.DecodeSchema`, `LimitError`, `ParseSchema` and `DuplicateKey` on the shared walk), `load/load.go` (the old walk
removed; `decodeSchema` is the old `ParseSchema` body). `acpload.Inputs` (`NewInputs`, `Meta`, `Schema`,
`UnstableMeta`, `UnstableSchema`, `Manifest`, `CommittedFrom`) with `decodeMeta` and `decodeManifest` factored out;
`ReadMeta` and its siblings, `Committed`, `buildManifest`, `ManifestReproduces` and `PromoteStable` run on it, and
`paritygen` shares one `Inputs` between the committed load and the unstable render. `model/bounds.go` (B16's walk with
an on-path set and a completed set holding subtree heights, and B13's memoized hop walk with `refWalkVisits`) and
`model.Input.MaxRefHops`. Docs: `docs/architecture.md` "Load bounds", `CHANGELOG.md`, doc comments.

**Tests, one per decided row.** `load.TestCaps` (rows 1 to 3, 11 to 13, 15, 16, and 14's name-map cases),
`TestBoundedAcquisition` (4, 5, 7, 8), `TestNestingCap` (9, 10, 20), `TestRunBudget` (6, 25 to 31, by scaled caps),
`TestCapsBeforeDecode` (19), `TestOneWalkPerInput` (21 to 24), `TestDuplicateKeyRefusesCaps` (22),
`TestLimitErrorOrder` (17, 18); `acpload.TestInputsReadEachFileOnce`, `TestBuildManifestReadsEachFileOnce`,
`TestInputsAbsentOptionalFile`, `TestInputsFailureIsFinal`, `TestInputsCapsAreTheLoaders` (27, 32, 34, 36);
`paritygen.TestSharedSession` (33); `model.TestRefHopCap`, `TestRefHopCycles`, `TestRefHopFanOut` (37 to 42, 51),
`TestBuildInputBounds` (43 to 48).

**Deviations of the pass (none changes ACP output).**

1. *Red first.* The code was written before its tests in this pass, which the owner's rule forbids. Red was shown
   afterwards, on behaviour, by the 14 plants: each breaks one decision and the named test fails on its own
   assertion, not on a missing symbol. A test that no plant covers (the `acpload.Inputs` absent-file and
   sticky-failure tests, `TestRefHopCycles`, the nil-member case) was checked by reading, not by a break.
2. *`paritygen`'s scaled limits.* Pass 1 said "a package-level `runLimits` seam". Package state would race the
   package's parallel tests, so `runLimited(args, p, limits)` takes the limits and `runWith` passes the zero value.
3. *`inputs` is exported.* `paritygen` is another package, so the type is `acpload.Inputs` with `NewInputs`, as pass 1
   anticipated ("an exported name or constructor is a derived choice recorded in the pass that builds it").
4. *Walk counter.* `load.WalkCount()` is exported so `acpload`'s tests can count walks (rows 32 and 34, plant EH3-12).
   The tests that read it are not parallel.
5. *Context.* `Loader` methods check a nil context and `ctx.Err()` on entry only; the per-token and mid-read checkpoints
   are EH4's (B4), which owns `TestParseCancel` and `TestNilContext`. A nil context is an error and does not fail the
   `Loader`; a canceled one does.
6. *Hop shapes.* The existing rule refuses `allOf` on a definition, so the 64 and 65 hop chains that build use `anyOf`
   with a null member; the `allOf`, inline and cross-file chains are checked through `checkRefHops` directly.
7. *Loaded depth.* B16's "126 levels" is an upper bound. A named array definition has no Go type, so the loaded-depth
   test builds a property holding 123 nested arrays (125 subschema levels), the deepest that parses and builds.
8. *Plant shapes.* EH3-03 stops counting depth in all instance data, not `x-` alone. EH3-08 compares the document's
   running size (decoder offset) for the array's own count, since a single-anchor plant cannot add a field. EH3-11
   checks the duplicate key after the key's value, so a later violation wins. EH3-12 re-walks the manifest with
   `ParseManifest`.
9. *New refusals on old entry points.* `ParseSchema` and `DuplicateKey` now refuse a depth or enum violation and, for
   `ParseSchema`, an input over 16 MiB, which they did not before. That is B1, B7 and B9 as decided; ACP's inputs are
   far under every cap.
10. *Lint and the engine's protocol-term test.* The first `make pre-add-check` reported errorlint, goconst, gocognit
    and modernize findings, fixed in the pass (`resolve` got `checkInput`; the hop test was split in three). The first
    Windows run failed `TestEngineHasNoProtocol` on words such as "session" and "unstable" in engine files, which the
    Mac run had not reached; fixed and rerun clean.

**Verification.** The logs are in the pass's scratch directory.

* `make plants PHASE=EH3` on the Linux host: 14 plants, 14 caught, 0 failed. The first run of the final tree reported
  EH3-14 stale, because `checkInput` moved its anchor to `model/bounds.go`; the plant was repointed and the rerun
  caught all 14.
* `make test` on the Linux host: every package ok, `internal/mutate` and `paritygen` included.
* Windows laptop, `go test -count=1 . ./emit ./enginetest ./internal/parity/... ./internal/util ./load ./model ./output`:
  10 ok, no FAIL, `internal/mutate` excluded as briefed.
* `make pre-add-check` on this Mac: exit 0 (gofmt, vet, golangci-lint, cross-check, tidy, module gate, 174 script
  tests, check-records, markdownlint 0 issues). `CGO_ENABLED=0 golangci-lint run ./...` for darwin, windows and linux:
  0 issues each.
* `make parity ACP_CLONE=<scratch clone at 10a80569eb84>`: `920 files compared, identical`.
* E1 warm against EH0's bound (436.5 ms): NOT RUN. The run was queued through `run-heavy` on this Mac and waited over twelve minutes as fourth in a queue behind another stream's 30-minute gate, so it was cancelled rather than left to run beside other work. It is owed: `run-heavy -- python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package internal/parity/cmd/paritygen`, alone in the queue, median at most 436.5 ms and spread at most 10%. EH3 is not closed until it is recorded here.
* No goroutine or timer test was added, so no `-race -count=50` run was due.

**Files.** The staging list: `CHANGELOG.md`, `docs/architecture.md`, the 0005 MADR and PLAN, `acpload/inputs.go`,
`inputs_test.go`, `manifest.go`, `meta.go`, `promote.go`, `paritygen/main.go`, `session_test.go`, `load/limits.go`,
`limits_test.go`, `load.go`, `walk.go`, `model/bounds.go`, `bounds_test.go`, `model.go`, `testdata/plants.json`.
`internal/mutate/mutate_test.go` is another agent's and is not in the list. Nothing staged, nothing committed.

### EH3, pass 3 (2026-12-29)

The owner, 2026-12-29: "Pass 3: fix all (Recommended)", on a review of EH3.

**Red first.** Each behavioural test was run against the pass 2 code before its fix.

* `load.TestLimitErrorSource`: depth and enum refusals had `Source ""` and started `#/...`, not `schema/my.json#/...`.
  `TestNestingCap`'s six message cases, changed to expect the label, failed the same way.
* `model.TestRefHopCycles` name case: with the long tail under `A`, a cap of 66 returned `<nil>`; the same graph with
  the two names swapped was refused at 67 hops.
* `paritygen.TestSharedSession`: under `MaxRefHops` 5 a 6-hop chain was not refused. The first form put the
  unstable leg's chain in `schema.unstable.json`, which the merge never reaches, and it stayed red with the fix. It
  was replaced by a direct `renderUnstableFrom` case. The run case then passed with only the committed build
  unwired, because the unstable build refused the same chain; it now rejects an `unstable:` error. Both final cases
  were seen failing on a scratch copy with their wiring removed.
* `load.TestOneWalkPerInput` and `acpload`'s walk counts: failed to build until `internal/walkcount` existed.

**Built.** `LimitError.Source` set for walk refusals and printed before the pointer (`ParseSchema` and
`DuplicateKey` give none). `model/bounds.go`: the hop walk counts over strongly connected components (MADR, "EH3
review notes"). `acpload.Inputs.MaxRefHops` and `acpmodel.Input.MaxRefHops`, used by both of `paritygen`'s builds.
`load.WalkCount` removed; `internal/walkcount`. `load.LimitError` and the `Default*` constants recorded as derived
exports. The depth test's message says 125 levels. Plants EH3-15 to EH3-18 added; EH3-08 re-aimed and pinned to
"enums are counted one by one".

**Found while gating.** `make pre-add-check` first failed on a modernize finding (`errors.As`) and the engine's
protocol-term test on the new package's comment; both fixed. The first Linux plant run caught 17 of 18: the
modernize fix had made EH3-15's planted copy fail to compile. The replacement was corrected and the rerun caught 18.

**Verification.** The logs are in the pass's scratch directory.

* `make plants PHASE=EH3` on the Linux machine: 18 plants, 18 caught, 0 failed.
* `make test` on the Linux machine: every package ok, `internal/mutate` and `paritygen` included.
* Windows laptop, `go test -count=1 . ./emit ./enginetest ./internal/parity/... ./internal/util
  ./internal/walkcount ./load ./model ./output`: every package with tests ok, no FAIL; `internal/mutate` excluded as
  briefed.
* `make pre-add-check` on this Mac: exit 0. `CGO_ENABLED=0 golangci-lint run ./...` for darwin, windows and linux:
  0 issues each.
* `make parity` against a scratch clone at `10a80569eb84`: `920 files compared, identical`.
* E1 warm, `BenchmarkRegenerateACP` through `run-heavy` on this Mac, against EH0's bound of 436.535 ms. First run:
  median 492.790 ms, spread 55.8%, so the script failed it as a measurement (limit 10%); it started while this
  pass's two remote copies were still transferring from this Mac. One re-measure: **median 430.792 ms**, min
  415.692, max 437.848, spread 5.1%, 31 iterations; B/op 339,813,953, allocs/op 3,490,512; load averages before 6.08,
  26.67, 32.16, after 7.02, 25.55, 31.63. Inside the bound, by 1.3%.
* B/op and allocs/op against EH0's baseline (239,147,613 and 3,319,068.5) are higher; EH3 has no allocation bound.
* No goroutine or timer test was added, so no `-race -count=50` run was due.

**Files.** Pass 2's list and `internal/parity/acp/acpmodel/plugin.go`, `internal/walkcount/walkcount.go`.
`internal/mutate/mutate_test.go` is another agent's and is not in the list. Nothing staged, nothing committed.

### EH3, pass 4 (2026-12-29)

The owner, 2026-12-29: "Pass 4: cycle refusal wins (Recommended)" and "Fix it now in Phase 3" (MADR, "EH3 delta
review rulings").

**Red first.**

* `model.TestRefHopCycles`, against pass 3's code: 65 spokes gave "a chain of 65 local $ref hops starts here" and
  200 spokes a chain of 200, not the union cycle; a ring of 71 `allOf` definitions gave a chain of 70 hops, not the
  `allOf` cycle. 64 spokes already gave the union cycle.
* `model.TestEscapePointerAllocations`, before the fix: 6 allocations for a plain key.
* `acpload.TestInputsCapsAreTheLoaders` gained byte and depth cases requiring the refusal to start with its file.
  The code was already right, so it was seen failing through plant EH3-20.

**Profiles** (`-benchtime=10x -memprofile`, this macOS machine; `alloc_space` over the 10 runs).

| Tree | B/op | `strings.(*Replacer).build` | load walk, cumulative |
| :--- | :--- | :--- | :--- |
| EH0's base, `8e0012f` | 262,397,514 | not in the profile's top 20 | 45.5 MB (`duplicateIn`) |
| pass 3 | 362,941,268 | 836.7 MB (24.4%) | 11.5 MB (`load.(*walker).value`) |

`escapePointer`'s callers in the pass 3 profile: `subschemas` 523.2 MB, `children` 236.9 MB, `definitionSite`
46.3 MB, `checkBuildInput` 41.8 MB. These 10-run figures are higher than the 11-count warm medians below and are
compared only with each other.

**Built.** `model.hopError` marks a chain refusal of a schema with a group; `Build` then runs `link` (through the
union cycle check) and returns a `cycleError` if there is one. `checkRefHops` walks every definition before it
returns. `escapePointer` returns a key without `~` or `/` unchanged. Plants EH3-19 to EH3-21.

**Before and after**, E1 warm (`scripts/bench_runs.py --mode warm`, `run-heavy`, this macOS machine):

| | EH0 baseline | pass 3 | pass 4 | bound |
| :--- | :--- | :--- | :--- | :--- |
| ns/op median | 401,901,771 | 430,792,000 | 418,728,896 (spread 4.6%) | 436,535,000 |
| B/op median | 239,147,613 | 339,813,953 | 251,190,265 | 263,062,374 |
| allocs/op median | 3,319,068.5 | 3,490,512 | 3,411,118.5 | none |

**Benchmark check (B21).** Each later run of E1 warm in EH3's and EH5's gates reads the `B/op median=` line of
`bench_runs.py` and requires at most 263,062,374. ~~The script gates on time only, so this is read by hand.~~ *(Superseded 2026-12-29, pass 5: the script checks both bounds.)*

**Found while gating.** The first `make test` failed `TestEngineHasNoProtocol`: the new test's plain key held a
protocol term. It was renamed and the rerun passed.

**Verification.** The logs are in the pass's scratch directory.

* `make plants PHASE=EH3` on the Linux machine: 21 plants, 21 caught, 0 failed.
* `make test` on the Linux machine: every package ok, `internal/mutate` included.
* Windows laptop, `go test -count=1 ./...`: every package with tests ok, `internal/mutate` included.
* `make pre-add-check` on this Mac: exit 0. `CGO_ENABLED=0 golangci-lint run ./...` for darwin, windows and linux:
  0 issues each.
* `make parity` against a scratch clone at `10a80569eb84`: `920 files compared, identical`.
* No goroutine or timer test was added, so no `-race -count=50` run was due.

**Files.** Pass 3's list and `model/cycles.go`, `model/schema.go`. Nothing staged, nothing committed.

### EH3, pass 5 (2026-12-29)

The owner, 2026-12-29, on the pass 4 delta review: "Pass 5: add the tests (Recommended)" for four mutations of the
"which refusal wins" logic that survived every test, and "bench_runs.py checks both limits (Recommended)" for B21's
allocation bound and E1's time bound, which nothing enforced.

**Refusal order, one test and plant each (B13).** New `model.TestRefHopGroups`:

* a two-definition group whose build fails on a missing reference keeps the chain refusal (plant EH3-22);
* a hub of 3 spokes gives the union cycle whether the long chain sorts before or after it (EH3-23);
* a schema with no group is refused before the plug-in's `Built` hook runs, with a grouped schema as the control
  that the hook is observed (EH3-24). This replaces pass 4's "no group and keeps the hop refusal" case, which could
  not tell the orders apart;
* a definition that refers only to itself is no group, so a long chain elsewhere keeps the chain refusal (EH3-25).

Red first: each of the four mutants on a scratch copy failed its case (`Build` returned the missing reference; the
chain refusal for the chain named `C`; `Built ran 1 times`; the union cycle `U -> U`), and the real tree passed. The
first form of the self-reference case, with a `string` member, did not catch its mutant: the build refused that shape
before the cycle check, which gives the same answer either way. A `null` member reaches the cycle check.

**Benchmark bounds.** The bounds are a committed file, `scripts/bench_bounds.json`, keyed by benchmark and mode, not
arguments, so that each gate runs the same short command and a bound changes in one reviewed place. `--config` names
another file. `bench_runs.py` prints the bounds in force (or `none`), and fails with its own FAIL line for a median
over a bound (exit 1) and for a bounded unit missing from any kept run (exit 2). A config that cannot be read, or is
misshapen, fails before any run (exit 2). A median equal to its bound passes. Only warm E1 has bounds:
436,535,000 ns/op and 263,062,374 B/op.

Red first: with `--config` accepted and ignored, `test_bench_runs.py` ran 20 tests with 20 subtest failures and one
error (over time, over bytes and over both exited 0; a missing B/op exited 0; every bad config exited 0). With the
checks, 20 tests OK.

~~**Open for the owner.** EH5 step 4's time bound, `1.10 * M` (442.09 ms), is looser than the committed 436.535 ms,
which the script now enforces.~~ *(Decided 2026-12-29, owner: "Keep 436.5 ms (Recommended)". EH5 step 4 uses the
committed 436,535,000 ns/op bound from `scripts/bench_bounds.json`, not `1.10 * M`; see the note on that step.)*

**Verification.** The logs are in the pass's scratch directory.

* `make plants PHASE=EH3` on the Linux machine: 25 plants, 25 caught, 0 failed.
* `make test` on the Linux machine: every package ok, `internal/mutate` included.
* `CGO_ENABLED=0 golangci-lint run ./...` for darwin, windows and linux: 0 issues each.
* `make pre-add-check` on this macOS machine: exit 0.
* `make parity` against a scratch clone at `10a80569eb84`: `920 files compared, identical`.
* Benchmark bounds gate, `run-heavy`, this macOS machine. First set: spread 13.4%, so it failed as noisy (medians
  426,014,966 ns/op and 251,169,621 B/op, both under their bounds). S43's one rerun: exit 0, **median 420,096,695
  ns/op** (bound 436,535,000), min 409,795,167, max 432,118,403, spread 5.3%, **B/op 251,194,066** (bound
  263,062,374), allocs/op 3,411,089.5, 31 iterations; load averages (1, 5, 15 minutes) before 37.36, 29.99, 25.84,
  after 35.88, 30.04, 25.93. The host was loaded by work outside the queue.
* No goroutine or timer test was added, so no `-race -count=50` run was due. The Windows run is left to the pre-push
  run (fleet ruling of 2026-12-20).

**Files.** Pass 4's list, `scripts/bench_runs.py`, `scripts/test_bench_runs.py` and `scripts/bench_bounds.json`.
Nothing staged, nothing committed.

### EH4, pass 1 (2026-12-30)

**Approval.** The PLAN, approved 2026-12-28 ("approved to start go-schemagen 0005 plan whenever possible"), and the
owner's order of 2026-12-30: "Recorded order: EH4–EH6, then P4 (Recommended)". Built in a scratch clone at `5b89101`;
the phase host for every heavy run was this macOS machine (`run-heavy`), besides the three-OS leg below.

**Result.** Every EH4 row is built and tested but one case: B5's behavioral subtest `helper-pipe-closed-on-cancel`,
which a wall clock decides as written. It is not built; OPEN-1 below asks for a ruling, so EH4 is not closed.

**Re-ground at `5b89101`.** No decided row is contradicted. Moved facts, read at `5b89101`: `load.ParseSchema` is
defined at `load/limits.go` 247 (EH0's list: `load/load.go` 386), with `context.Background()` at 252 and in
`DuplicateKey` at 237; `acpload/meta.go` no longer calls `ParseSchema` (it decodes through `Inputs`, EH3) and holds
EH3's temporary `context.Background()` wrappers at 54, 59, 65, 71 and 81, as do `manifest.go` 126, 302 and 404,
`promote.go` 40 and `paritygen/main.go` 98 and 195; `model.Build` is called at `acpmodel/plugin.go` 81 (was 79) and
`acpmodel.Build` at `paritygen/main.go` 108 and 228 (were 92 and 202); `output.Check` and `output.Write` at
`paritygen/main.go` 130 and 135 (were 114 and 119); the go command at `output/check.go` 274 (was 238); `writeWith`
is EH2's `writeRoot`; the importer cited by B19 is at `output/check.go` 448 to 470 (was 396 to 418). Step 9's
`MkdirAll` is at `output/write.go` 102, as cited, and `emit/file.go` 256, 272 and 284, `acpemit/layout.go` 74 and
`acpemit/unstable.go` 93 stand. B5's `os/exec` lines 944 to 968 stand in go1.27.5. Call sites in tests: 19 in
`output/check_test.go`, as EH0 counted.

**OPEN-1: B5's behavioral subtest is decided by a wall clock.** Step 4 passes it iff `!timedOut` against a real 4 s
timer, and fails it by `t.Fatal` after a 10 s poll for the started file. Neither is only a safety net: the timer's
expiry is the failing verdict, so a correct `Check` that takes over 4 s from `cancel()` to return (kill, reap, the
50 ms drain, removing scratch, under `-race -count=50` with `GOMAXPROCS=2` on a loaded host, or on a Windows laptop)
fails; and the host type check that precedes the compile (the first `Check` of a process imports the standard
library from source, about 1 s unloaded, EH0) can exceed the 10 s poll. That is the stop rule's "a test that only a
wall clock can decide". Options:

1. *Event order, no timer (Recommended).* A poller goroutine reports the started file; the test selects between it and
   `Check`'s return (returning first is a named failure); after `cancel()` it receives `Check`'s result with no timer
   and passes when `Check` returned while the release file was still unwritten and the helper still alive (its own
   exit marker absent), with `context.Canceled` and scratch removed. The subtest runs only after
   `wait-delay-configured` passed (the parent fails by name otherwise), so EH4-06 is still caught at once, and a seam
   shows `compileFor` builds its command through `newCrossCompileCommand`. Cost: the `helper` stub mode and about 150
   lines; a regression outside those two pins that defeats `WaitDelay` would hang until `go test -timeout`; B5's test
   column and step 4 amended.
2. *No grandchild.* The stub blocks until it is killed; the same event-ordered verdict. Cost: simpler, no hang path,
   but a child that holds the output pipe, B5's own case, is covered only by the configuration pin; B5 amended.
3. *As written.* Keep the 4 s timer and the 10 s poll with an owner exception to the no-wall-clock rule. Cost: a
   correct build can fail under load, the race50 run and the Windows laptops above all.

Doing nothing leaves cancellation during a compile (the kill, `compileFor`'s wrapping of the context's error, scratch
removal) with no executing test, and EH4's exit unmet ("B5 tested").

**Cases the PLAN leaves implicit, decided before code.** "Derived" cases follow from the row named; a reviewer may
object.

| # | Input or state | Where decided | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| 1 | A nil context to `ParseSchema`, `Build`, `Render`, `RenderFile`, `Check`, `Write` (`Acquire`, `DecodeSchema` since EH3) | B18 | `<package>: <Operation>: nil context`, before any checkpoint, read, walk, callback, build, toolchain call or file change; no panic | `TestNilContext` in the four packages; EH4-09 |
| 2 | A context canceled before the call, or past its deadline | B4 | only the entry checkpoint runs; `errors.Is` `context.Canceled` or `context.DeadlineExceeded` | each B4 test's entry cases |
| 3 | Where each operation checks | B4, derived | `load`: entry, before each read, at each token, before the decode; `model`: entry, after the bounds checks and between passes (`pass`), before each definition, before and after `Built`, `Resolve` and `Finish` (`callback`); `emit`: entry, before each file, before and after each build function; `Check`: entry, `host`, before each type-checked package, before each compile; `Write`: entry, before each stage, rename and stale removal | ~~the control cases, which list them~~ *(Corrected 2026-12-30, pass 3: the control cases list the points but did not pin them: with the `decode` check, any of `Check`'s four `package` checks or `emit`'s check before a build callback made to ignore its error, the suite passed. Each now has its own cancel case and plant, EH4-13 to EH4-18.)* |
| 4 | `DuplicateKey`, whose signature B14 keeps | B14, derived | walks with no context (an internal nil, never canceled); no `context.Background()` | existing duplicate-key tests |
| 5 | A cancellation seen inside a `Loader` | B8 (EH3 case 30) | fails the `Loader` for good | `TestParseCancel` `Acquire entry` |
| 6 | A callback that cancels and returns success | B4 | the check after it returns the context's error; no later callback | `TestBuildCancel` `after a callback`; `TestRenderCancel` `after a build callback` |
| 7 | A callback that fails while the context is done | B4, derived | the callback's error, the earlier event | reading |
| 8 | A cancellation during `link` while a grouped hop refusal is pending (EH3 delta ruling) | B4 over B13, derived | the cancellation is returned | reading |
| 9 | Cancellation after the last file of `Render` | B4, derived | no check after the last file; the result stands | `TestRenderCancel` control |
| 10 | `Write` canceled before or between stages | B6 | staged temporary files removed, nothing replaced; made directories may remain | `TestWriteCancel` `before stage 1` and `3` |
| 11 | `Write` canceled before the first rename; after a rename; after a stale removal; after the last step | B6 | as the row says; the error is `<context error>; replaced: …; pending: …; not yet removed: …`, the removed list beside it | `TestWriteCancelPublication`; EH4-07 |
| 12 | `Write`'s entry checkpoint and "before any `rootOps` call" | B4, step 3 | the check is `Write`'s first act, before path validation and the root's opening; the hook records only `entry` | `TestWriteCancel` entry cases; EH4-05 |
| 13 | A go command killed by cancellation (its `Wait` returns an `*exec.ExitError`, not the context's error) | B5 | `compileFor` wraps the context's error and the exit error with `%w`, beside the output | reading; its executing test is OPEN-1 |
| 14 | `exec.ErrWaitDelay` with no cancellation | B5 | the existing "does not compile" check error | reading |
| 15 | `newCrossCompileCommand`'s signature | step 4, derived | it takes `goBin` too, the stub seam `checkWith` already has | `TestCheckCancelReapsGo` |
| 16 | `acpload`'s exported wrappers (`ReadMeta` to `PromoteStable`) | B4 "no Background wrapper", step 2 | each takes a context first; their tests pass `context.Background()` (the Scope line's "keep their signatures" was EH3's) | the step 2 grep |
| 17 | The ACP command's `main` | step 2, derived | the one root context, `context.Background()` in `main`, passed to `run`; no signal handling (no row decides it) | the step 2 grep |
| 18 | Concurrent `Build` calls | B19 | allowed; no package state written | `TestBuildConcurrent` under `-race`; EH4-10 |
| 19 | The checkpoint seams and parallel tests | EH0 step 4 | set only by tests that are not parallel, restored on cleanup | the race50 run |
| 20 | A failed `MkdirAll` after another file was staged | step 9 (C3) | its temporary file removed, nothing replaced | `TestWriteMkdirAllFailureRemovesTemps`; EH4-11 |

**Red first.** Signatures and call sites changed first with no check behind them (stubs), then each new test was run
and failed on behaviour: `TestParseCancel` (no checkpoints; mid-walk and mid-read returned the schema and the bytes),
`load.TestNilContext` (`ParseSchema` panicked; `Acquire` and `DecodeSchema` already refused, EH3), `TestBuildCancel`
and `model.TestNilContext` (a model returned), `TestRenderCancel`, `TestRenderFileCancel`, `emit.TestNilContext`
(files returned), `TestCheckCancel` (nil error), `TestCheckCancelReapsGo` (`cmd.WaitDelay is 0s, want 1.234s`),
`TestWriteCancel`, `TestWriteCancelPublication` (both stale files removed, nil error) and `output.TestNilContext`.
Already green and pinned by their plants: `TestBuildConcurrent` (EH4-10), the "after the last step" case (EH4-07's
neighbours) and `TestWriteMkdirAllFailureRemovesTemps` (EH4-11). Each was then green with the implementation.

**Plants** (`make plants PHASE=EH4`, this macOS machine): 11 plants, 11 caught, 0 failed. EH4-01 to EH4-10 as listed
under "Plants" and EH4-11 (row C3, step 9: the temporary files are not removed when `MkdirAll` fails); each `expect`
is the failure seen: `--- FAIL: TestParseCancel/ParseSchema_mid-walk`, `--- FAIL: TestBuildCancel/between_definitions`,
`--- FAIL: TestRenderCancel/between_files`, `--- FAIL: TestCheckCancel/before_the_compile_phase`,
`--- FAIL: TestWriteCancel/entry_canceled`, `cmd.WaitDelay is 0s, want 1.234s`,
`--- FAIL: TestWriteCancelPublication/after_the_first_rename`, `--- FAIL: TestRenderFileCancel/canceled`,
`Build panicked on a nil context`, `race detected during execution of test`,
`--- FAIL: TestWriteMkdirAllFailureRemovesTemps`.

**Step 2's grep.** Non-test `.go` files of `load`, `model`, `emit`, `output` and `internal/parity` (outside
`testdata`): one `context.Background()`, the root in `paritygen`'s `main` (case 17). None in an engine package or a
wrapper.

**Verification.** The logs are in the pass's scratch directory.

* `make test` on this macOS machine: exit 0, 11 packages ok.
* Race50, `GOMAXPROCS=2 go test -race -count=50 -run '^(TestCheckCancel|TestCheckCancelReapsGo|TestWriteCancelPublication|TestBuildConcurrent)$' ./output ./model`: exit 0. No B4 hook runs on another goroutine.
* The four parity checks: `make test` holds `TestGeneratedFilesUpToDate` and `TestGoldenDeterministic`; `make parity`
  against a scratch clone at `10a80569eb84`: `920 files compared, identical`; no `*_gen.go` or engine case changed;
  EH1-08 stands.
* `CGO_ENABLED=0 golangci-lint run ./...` for darwin, linux and windows: 0 issues each.
* `python3 scripts/check_goos_tests.py`: 4 gated, 4 listed, 0 FAIL; EH4 adds no OS-conditional test.
* Step 7, `go test -count=1 -run '^(TestCheckCancelReapsGo|TestCheckPreflightNoToolLaunch)$' ./output` on both
  Windows laptops and the Linux machine: ok on each, every subtest passed.
* Benchmark bounds, `run-heavy`, this macOS machine: exit 0, E1 warm median 408,410,958.5 ns/op (bound 436,535,000),
  spread 4.0%, B/op 251,149,880 (bound 263,062,374), 31 iterations.

**Deviations of the pass.**

1. B5's behavioral subtest is not built (OPEN-1); the `helper` stub mode with it.
2. The call-site rewrite used a scratch Python tool, `addctx.py`, outside the tree; its offline tests were written
   after its first draft and shown red against a stub that rewrites nothing (7 of 12 failing), then a raw-string
   import case was added red first. No tool is committed.
3. The 0001 MADR's rows SM01, SM07, SM11, SM12 and SM16 still state the signatures without a context. They are
   0001's records, outside EH4's files; EH6 step 3 or FM4 carries a dated pointer.

### EH4, pass 2 (2026-12-30)

**Ruling on OPEN-1** (owner, 2026-12-30): "Event order, no timer (Recommended)". The option read: the test observes
`Check`'s return before writing the release file; it runs only after the `WaitDelay` config subtest passes, plus a
seam proving `compileFor` uses the builder; about 150 lines of helper stub; cost: a regression outside those two
checks hangs until `go test`'s own `-timeout`, not an assertion. MADR row B5's test cell and step 4 amended.

**Built.** `testdata/stubgo`'s `helper` mode; the seam `commandBuilt` in `output/check.go`; `newStubGo` in
`output/seam_test.go`; in `TestCheckCancelReapsGo` the subtests `compileFor-uses-builder`, `canceled-before-start` and
`helper-pipe-closed-on-cancel`; plant EH4-12. The started event is the helper's loopback TCP connection to the test
(an event on every OS with no poll), in place of pass 1's started file.

**Cases of the behavioral subtest.**

| # | Input or state | Outcome |
| :--- | :--- | :--- |
| 1 | The helper never starts and the stub or `Check` returns | `Check returned before the helper started`, with `Check`'s error |
| 2 | The stub or the helper blocks before the connection, or `Check` never returns after `cancel()` | no timer: `go test`'s own `-timeout` ends the run (the accepted cost); the helper leaves with its connection |
| 3 | Windows: killing the stub ends that process only | the helper keeps the inherited pipe handles, as on Unix; cleanup waits for it to end before the temporary directories are removed |
| 4 | The connection is made but the process ID cannot be read or parsed | a named failure; cleanup's release file and the closed connection end the helper |
| 5 | The context is canceled before the command starts | `os/exec` starts nothing; `Check` returns `context.Canceled` (row B4; `canceled-before-start`) |
| 6 | The helper is gone when `Check` returns | `the helper was gone when Check returned`: it did not hold the pipe |

**Red first.** With the seam declared and not called: `newCrossCompileCommand built 0 commands for 1 runs of go`, and
`canceled-before-start` returned nil; the behavioral subtest was refused by name. With the seam called and no `helper`
mode: `Check returned before the helper started` (case 1). Then green. `canceled-before-start` pins existing `os/exec`
behavior behind the new seam.

**Broken on a scratch copy**, each failing by its own message, no helper left after any: the builder's command
discarded (`was never run`); the context's error not wrapped; the scratch directory kept (`left its scratch directory
behind`); `Check` returning without waiting (`was not waited for`); the helper leaving early (`the helper was gone`);
an unreadable process ID. `cmd.WaitDelay = 0` set after the builder, which neither pin sees: `test timed out after
30s`, the accepted cost, and the proof that the helper holds the pipe.

**Verification**, this macOS machine through `run-heavy` unless said:

* `make test`: exit 0.
* `GOMAXPROCS=2 go test -race -count=50 -run '^TestCheckCancelReapsGo$' ./output`: exit 0.
* `make plants PHASE=EH4`: 12 plants, 12 caught, 0 failed; EH4-06 on `cmd.WaitDelay is 0s, want 1.234s`, EH4-12 on
  its assertion.
* `go test -run 'TestCheckCancelReapsGo|TestCheckPreflightNoToolLaunch' ./output` on both Windows laptops and the
  Linux machine: ok on each, every subtest passed. No OS-conditional subtest.
* `make pre-add-check`: exit 0.

**Exit.** No blocker; B4, B5, B6, B14's `RenderFile` half, B18 and B19's model half are tested; EH4-01 to EH4-12
caught; race50 green; the parity checks of pass 1 stand (no engine output changed since). **EH4 is closed.**

### EH4, pass 3 (2026-12-30)

**Rulings** (owner, 2026-12-30), on the review of passes 1 and 2: "Pass 3: add the stop tests (Recommended)" and
"Add a one-time token (Recommended)". The pass is test-only; no engine or `output` non-test file changes.

**Gap closed.** Six checkpoints were reached by the control cases and pinned by none: made to ignore its error, each
left the suite green. Pass 1's case 3 is corrected above.

| Point | Case | The next unit, which must not run |
| :--- | :--- | :--- |
| `ParseSchema`, `decode` | `TestParseCancel/ParseSchema before the decode` | the decode, counted by a registered extension (control: 1) |
| `Check`, `package` 1 to 4 | `TestCheckCancel/before package 1` to `4` | the type-check, told by the probe package each unit imports, recorded by an importer in place of the shared one (control: all four) |
| `Render`, `callback` before a build | `TestRenderCancel/before a build callback` | the build function |

Each also requires no checkpoint after the canceled one.

**The helper's token.** The B5 test listens on loopback, where any local process could connect first and name a
process for cleanup to kill. The test now makes a random token, gives it to the stub `go` in its `.cfg`, and the
helper presents it with its process ID. `acceptHelper` takes only that connection; every other is closed and ignored,
each read on its own, so a silent one holds up nothing. No timer decides. `TestAcceptHelperIgnoresStrangers` covers a
silent connection, a bare process ID and another token.

**Red first.** Before any unplanted run, each of EH4-13 to EH4-19 was applied to a scratch copy and its test run, and
each failed on the new assertion: `the input was decoded 1 times after the cancellation before the decode`;
`type-checked after the cancellation at package 1:` to `4:`; `1 builds ran after the cancellation before the first
build callback`; `a connection without the token was accepted`.

**Verification**, this macOS machine through `run-heavy` unless said:

* `make test`: exit 0.
* `make pre-add-check`: exit 0. Its first run failed lint (`TestParseCancel` over the complexity bound, an unused
  `nolint`); the decode case moved to its own function and the directive was removed.
* `make plants PHASE=EH4`: 19 plants, 19 caught, 0 failed.
* `GOMAXPROCS=2 go test -race -count=50 -run '^(TestCheckCancel|TestCheckCancelReapsGo|TestAcceptHelperIgnoresStrangers|TestRenderCancel|TestParseCancel)$' ./output ./emit ./load`:
  exit 0.
* `go test -run 'TestCheckCancelReapsGo|TestCheckPreflightNoToolLaunch' ./output` on both Windows laptops and the
  Linux machine: exit 0 on each, every subtest passed.

**Exit.** No blocker; the six points and the token check are each tested and their plants caught. **EH4 stays
closed.**

### Deviation: five plants left stale by EH4 pass 1, re-anchored (2026-12-30)

**What was stale.** `make plants` reported `anchor occurs 0 times` for EH3-02, EH3-05 and EH3-06 (`load/limits.go`) and
for P2-12 and P2-15 (`model/model.go`, rows SM02 and SM04 of
`0001-PLAN-shared-go-stdlib-schema-generator.md`), so none of the five was applied.

**Why.** `3a5c67c` (EH4 pass 1, a `context.Context` in every public operation) rewrote both files and did not
re-anchor them. EH4's own verification ran `make plants PHASE=EH4` only.

**Ruling** (owner, 2026-12-30): "Fix on main first (Recommended)".

**New anchors.** Rows, tests and `expect` strings are unchanged, and each plant breaks the same property as before.

| Plant | Old anchor | New anchor | Break |
| :--- | :--- | :--- | :--- |
| P2-12 | `p.Resolve != nil`, then `p.Resolve(m, n)` | the same guard, then `callback(ctx, ...p.Resolve(m, n))` | `Finish` runs in `Resolve`'s place |
| P2-15 | the `p.Finish(m, n)` call and its closing braces | the `callback(ctx, ...p.Finish(m, n))` call and its closing braces | `m.Ext` is cleared after `Finish` |
| EH3-02 | `io.ReadAll(io.LimitReader(r, ...))` | `io.ReadAll(io.LimitReader(checkedReader{...}, ...))` | the limit is dropped; the context check stays |
| EH3-05 | `admit(context.Background(), ...)`, then `decodeSchema` | `admit(ctx, ...)`, the `decode` check, then `decodeSchema` | the decode runs before the caps |
| EH3-06 | `NewLoader`, then `l.admit(` | `l.enter(ctx, "ParseSchema")`, then `l.admit(` | `ParseSchema` adds its own `DuplicateKey` walk |

**Evidence**, this macOS machine through `run-heavy`:

* Each of the five run alone: caught. The failing lines: `hooks ran [finish finish], want resolve then finish`;
  `Ext = <nil>`; `read 100000 bytes, want at most 101`; `json: unknown field "bogusKeyword" is no *LimitError`;
  `ParseSchema walked 2 times, want 1`.
* `make plants`: 249 plants, 249 caught, 0 failed.

### EH5, pass 1 (2026-12-30)

**Approval.** The PLAN, approved 2026-12-28, and the owner's order of 2026-12-30: "Recorded order: EH4–EH6, then P4
(Recommended)". Built in a scratch clone at `9673e5f`; every heavy run on this macOS machine through `run-heavy`. By
the owner's rule of 2026-12-30 ("a full host run per phase before a push, not at every pass"), no three-OS or other
host step ran in this pass; it runs once, when EH5 has cleared review, before the push.

**Result. Stopped at step 4.** Every B12 and B19 case is built and tested, and every plant is caught, but the E1 warm
median is over its bound (OPEN-1). Nothing is committed.

**Re-ground at `9673e5f`.** No decided row is contradicted. Moved facts: `checkHost` is at `output/check.go` 169 to
208 (step 2's 114 to 141), `sharedImporter` at 534 to 537 (396 to 399), `checkPackage`'s file set at 476 (343),
`moduleImporter`'s at 411 (287), `moduleImporter.next` at 381 (258), `servingImporter.next` at 458 (326), the
`lockedImporter` at 539 to 556 (401 to 418), and `TestCheckConcurrently` at `output/check_test.go` 157 to 174 (156 to
173). EH4 threaded `ctx` and the `tree` through `checkHost`, so the pass function is
`checkHostGeneration(ctx, gen, allowExternal, t, sub, root, version, rootFiles, underFiles, l)`, and `checkPackage`
takes the file set last, which keeps plants EH4-14, EH4-16 and EH4-17's anchors. EH4 pass 3's `recordImports`
(`output/cancel_test.go`) replaced the `sharedImporter` this phase removes. `srcimporter.go` lines 68 to 71 stand in
go1.27.5. New fact: `build.Default` has an empty `Dir`, so in module mode a path outside the standard library is
resolved by `go list` in the process's working directory (`go/build/build.go` lines 1233 to 1238); step 3's GOPATH
fixture for (d) cannot resolve, and (d) is built as MADR row B12 words it (step 3's dated correction).

**Clock check.** No EH5 test is decided by a wall clock: (c) is ordered by channels; when the pause never comes,
`Check` A's return is the named failure. The race50 run's `-timeout 3600s` is a harness cap, not a verdict.

**Cases the PLAN leaves implicit, decided before code.**

| # | Input or state | Where decided | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `Base()` one under the limit; exactly at it; past it | B12 "at least the limit" | kept; replaced; replaced | (b); EH5-02, EH5-05 |
| 2 | No shared generation yet | step 2 | the first acquisition makes one; the next returns it | (f) |
| 3 | Two acquisitions race to replace one generation | B12 | one compare-and-swap wins; the loser retries and returns the winner | `TestCheckConcurrently` under `-race`; reading |
| 4 | An import path that does not resolve on a shared pass | B12, derived | not standard library: the private pass runs and the source importer's error names the path; the shared generation is never asked | (e) |
| 5 | A path outside the standard library imported by a module package under the root | B12 | the nested check's import fails, the flag is set, and the pass restarts | reading |
| 6 | The router's flag after a `checkPackage` call | step 2 | read before the call's error, so a restart wins over the partial pass's error | (d), (e) |
| 7 | The private generation | B12 | never stored in `sharedGeneration`; dropped when `Check` returns | (d), (e): the shared pointer unchanged |
| 8 | `afterFirstImport` | step 3 | once per pass, after the first import returns, outside the generation's lock | (c) |
| 9 | `unsafe` | B12, derived | `build.Default.Import` marks it `Goroot`: the shared generation, which answers `types.Unsafe` | reading |
| 10 | `recordImports`' probes (EH4 pass 3) | moved fact | now standard-library paths (`bufio`, `bytes`, `hash/crc32`, `text/tabwriter`), so the router sends them to the fake generation it installs | `TestCheckCancel`; EH4-14 to EH4-17 caught |
| 11 | The cross-platform compile | step 2 | runs once after the host check, on the host lists, whichever pass completed | existing `TestCheckOtherPlatforms` |

**Red first.** The generation, the router and the threading were first built with today's behaviour (never reset, no
classification, no pause hook), and the new tests were run: (b) `a check past the limit kept its generation`; (c)
`Check A returned before its first import paused it: <nil>`; (d) `first check: the shared generation was asked for
nonroot.example/lib 1 times` and `Check after the import changed = <nil>` (the stale cached package); (e) `the shared
generation was asked for nonroot.example/missing 1 times`. (a), (f), `TestCheckConcurrently` and `TestCheckCancel`
passed, as they pin kept behaviour. With the implementation, all passed.

**Plants.** EH5-05 is added (a generation replaced only past the limit). EH4-15's anchor follows the reshaped
`tested, err = checkPackage(` line. `make plants PHASE=EH5`: 5 plants, 5 caught, 0 failed, on `Check A made no import
on its own generation after the reset` (EH5-01), `a check past the limit kept its generation` (EH5-02), `first check:
the shared generation was asked for nonroot.example/lib 1 times` (EH5-03), `race detected during execution of test`
(EH5-04) and `a check at the limit kept its generation` (EH5-05). `make plants PHASE=EH4`: 19 plants, 19 caught.

**Verification**, this macOS machine through `run-heavy`:

* `make test`: exit 0, every package ok.
* Race50, `GOMAXPROCS=2 go test -race -count=50 -timeout 3600s -run '^(TestCheckImporterLifetime|TestCheckConcurrently)$' ./output`:
  exit 0, 897 s.
* `make pre-add-check`: exit 0. `CGO_ENABLED=0 golangci-lint run ./...` for darwin, linux and windows: 0 issues each.
* `make parity` against a scratch clone at `10a80569eb84`: `920 files compared, identical`; no `*_gen.go` or engine
  case changed.
* Benchmark bounds: **exit 1.** E1 warm median **441,551,611 ns/op** (bound 436,535,000), min 430,030,833, max
  452,852,764, spread 5.2%; B/op 258,623,226.5 (bound 263,062,374; EH4 pass 1: 251,149,880); allocs/op 3,472,324.5;
  31 iterations. Load averages (1, 5, 15 minutes) before 7.26, 8.09, 13.57; after 18.85, 11.19, 10.69.
* Not run, after the stop: the zero-reset generation probe of step 4 (prepared in a scratch clone, not run).

**OPEN-1: E1 is over its time bound.** 441.6 ms against 436.5 ms, 8% above EH4 pass 1's 408.4 ms. Spread is in bounds,
so S43's rerun does not apply. B/op rose 7.5 MB (3%), which load does not explain. The likely cause, not measured:
the shared pass's router calls `build.Default.Import` for each import, on top of the same call `srcimporter` makes,
and keeps the answer only for one pass, so each `Check` reads every imported standard-library directory twice.
Options:

1. *Keep a standard-library answer on the generation (Recommended).* A path the router found in GOROOT stays found
   for the generation's life (the standard library cannot change under one toolchain, B12 "Staleness"); other answers
   stay per pass. Cost: a pass 2 with one test and one plant, a profile before and after, and the bench again.
2. *Rerun the bench once as noise.* The host's load rose during the set. Cost: none if it passes, but the 3% B/op rise
   stays, and a loaded host decides the gate.
3. *Raise the bound.* Amend `scripts/bench_bounds.json`, this PLAN and MADR row B12. Cost: a looser E1 budget for P4
   and after.

Doing nothing leaves EH5 uncommitted and EH6 and P4 waiting.

*(Closed 2026-12-30, owner: "Cache stdlib answers (Recommended)". Option 1 is taken; see "EH5, pass 2 (2026-12-30)".)*

**Files.** `output/check.go`, `output/importer.go` (new), `output/check_test.go`, `output/importer_test.go` (new),
`output/cancel_test.go`, `testdata/plants.json`, `docs/architecture.md`, `CHANGELOG.md`, this PLAN. Uncommitted in the
scratch clone.

### EH5, pass 2 (2026-12-30)

**Deviation (2026-12-30), closing OPEN-1.** Found: pass 1's E1 warm median was over its bound, and B/op rose 3% over
EH4 pass 1. Ruling, owner, verbatim: "Cache stdlib answers (Recommended)". Decision: a generation keeps the router's
standard-library answers for its life, so a shared pass asks `build.Default.Import` once per import key per generation,
not once per pass; every other answer stays per pass. Step 2's per-pass memo (`importerSet.class`) is kept as is; the
generation's store sits under it. MADR row B12 is amended the same day (its "Staleness" and "Memory" facts named only
`*types.Package` objects as what a generation keeps). Scope added to the phase: test case (g), plant EH5-06, a profile
before the change, and the bench again. Files: none beyond pass 1's.

**Decided rows for the cache (2026-12-30).**

| # | Condition | Outcome | Pinned by |
| :--- | :--- | :--- | :--- |
| 12 | A shared pass classifies an import key (path, absolute importing directory, as row B12 normalizes it) that the generation has already found in GOROOT | answered from the generation; `build.Default.Import` is not called | `output.TestCheckImporterLifetime` (g): two checks on one generation ask once per key; EH5-06 |
| 13 | A fresh generation, after a reset, meets a key its predecessor found in GOROOT | asked again, once: no answer crosses generations | (g): a check past the limit asks each key once more, and the next check under the limit asks nothing |
| 14 | A key that is not in GOROOT, or does not resolve | kept for the pass only, never on the generation; every shared pass asks again | (g): `nonroot.example/missing` asked once on each of two checks |
| 15 | A private pass | never classifies, so it neither reads nor fills the store | reading; (d) |
| 16 | Two checks on one generation classify the same new key at once | both may ask; the answers are equal, and the store keeps one; the store is safe for concurrent use | `TestCheckConcurrently` under `-race`; reading |
| 17 | A key found in GOROOT that later stops resolving there within the generation's life (a vendored copy under a GOPATH `src` tree created mid-process) | ~~still answered as GOROOT until the next generation, as the ruling's "stays found for the generation's life" states~~ *(Amended 2026-12-30, EH5 pass 3, owner: "Pass 3: scope the cache (Recommended)". The worst case was a wrong result, not a stale answer: the kept answer sent the path to the shared generation, whose source importer loaded the vendored copy into it, and a check that should fail passed. Such a key is never kept: an import from below a GOPATH root's `src` keeps its answer for its pass only, row 18.)* | ~~reading; not tested~~ (i); EH5-07 |

The key stays (path, directory) and not the path alone: `go/build/build.go` (go1.27.5) lines 687 to 723 search a
GOPATH `vendor` directory above the importing directory before GOROOT, so the answer can depend on the directory.
The ruling's "once per import path" is met per directory; the E1 loop imports each path from one directory per package.
*(2026-12-30, EH5 pass 3: nothing pinned the directory part until (g)'s two-directory leg and plant EH5-08.)*

**Profile before and after the change** (this macOS machine, not through `run-heavy`: a single-package benchmark, whose shares and
byte counts, not its wall time, were read). `go test -run '^$' -bench '^BenchmarkRegenerateACP$' -benchmem -benchtime
10x -cpuprofile -memprofile`, 11 iterations each, on pass 1's tree and on a scratch clone of `9673e5f` (EH4).
`go tool pprof -peek 'go/build.\(\*Context\).Import$'`:

| | EH4 | EH5 pass 1 | EH5 pass 2 |
| :--- | ---: | ---: | ---: |
| Bytes under `build.Default.Import` from the router | none | 76.72 MB | 9.03 MB |
| CPU under it from the router | none | 0.21 s | 0.03 s |
| Bytes under it from `srcimporter` | 253.16 MB | 230.58 MB | 236.08 MB |
| Bytes under `output.Check` | 859.23 MB | 933.69 MB | not read |
| B/op printed by that run | 274,320,752 | 281,824,607 | 275,106,082 |

Pass 1's 74.5 MB rise under `Check` over EH4 is the router's 76.7 MB, about 7 MB a regeneration, which is the 7.5 MB
B/op rise of OPEN-1: the cause the ruling names. After the change the router's share is the first regeneration's only.

**Built.** `output/importer.go`: `importGeneration.inGoroot` (a `sync.Map` of `importKey`), `(*importGeneration).goroot`,
and the `classifyImport` seam (the `build.Default.Import` call, a package variable that only a test that is not
parallel replaces, restoring it in `t.Cleanup`). `importerSet.goroot` keeps its per-pass memo and asks the generation
under it. `output/importer_test.go`: case (g) and `countClassifications`. `testdata/plants.json`: EH5-06.
`docs/architecture.md`: the importer section names the kept answers. No other file changed in this pass.

**Red first.** With the seam in and the store not yet built, (g) failed: `two checks on one generation: strings from
<tmp>/001 was classified 2 times, want 1` and `two checks on a fresh generation: ... classified 4 times, want 2`; its
unresolved-path assertion passed, as it pins kept per-pass behaviour. With the store, (g) and every other case passed.

**Clock check.** (g) is decided by call counts and generation pointers; no wall clock decides it.

**Result.** Passed every gate of the pass; nothing is committed. This macOS machine, every heavy run through
`run-heavy`:

* E1, `python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package
  internal/parity/cmd/paritygen`: **exit 0.** Warm median **422,283,312.5 ns/op** (bound 436,535,000; EH4 pass 1
  408.4 ms; EH5 pass 1 441,551,611), min 410,183,931, max 435,826,764, spread 6.1%; B/op **253,624,069** (bound
  263,062,374; EH4 pass 1 251,149,880, so +1.0%; EH5 pass 1 258,623,226.5); allocs/op 3,431,536.5; 31 iterations.
  Load averages (1, 5, 15 minutes) at its start 35.27, 38.96, 31.79; at its end 29.54, 37.51, 31.40. One set; S43's
  rerun did not apply.
* The zero-reset generation probe of step 4, on the scratch probe clone with this pass's `output/importer.go`, one
  `-count=11` set: 31 iterations, one generation, last `Base()` 93,653,028 (under 134,217,728).
* `make plants PHASE=EH5`: 6 plants, 6 caught (EH5-06 on `two checks on one generation: strings from`).
  `make plants PHASE=EH4`: 19 plants, 19 caught.
* Race50, `GOMAXPROCS=2 go test -race -count=50 -timeout 3600s -run '^(TestCheckImporterLifetime|TestCheckConcurrently)$'
  ./output`: exit 0, 956 s. The whole package, `GOMAXPROCS=2 go test -race -count=50 -timeout 7000s ./output`: exit 0,
  1,116 s.
* `make test`: exit 0, 11 packages ok. `make pre-add-check`: exit 0. `CGO_ENABLED=0 make lint` for darwin, linux and
  windows: 0 issues each. `make parity` against the scratch clone at `10a80569eb84`: `920 files compared, identical`.
  `check_records.py --check-all` and `make markdownlint` after this entry: exit 0.

**Files.** Pass 1's list, and the MADR (row B12's amendment). Uncommitted in the scratch clone.

### EH5, pass 3 (2026-12-30)

**Deviation (2026-12-30): a third pass, after review.** A review of passes 1 and 2 returned FIX REQUIRED:

1. *Row 17 was wrong in kind.* For a path present in GOROOT/src, `importGo` hands the lookup back
   (`go/build/build.go` lines 1189 to 1192 in go1.27.5), and the lookup then searches a `vendor` directory above
   the importing directory under each GOPATH root's `src` before GOROOT (lines 686 to 723), in module mode too. A
   kept GOROOT answer therefore let the shared generation's source importer, which repeats that lookup, load a
   vendored copy into the shared generation. The reviewer's probe: GOPATH at a temporary directory, the checked
   directory `$GOPATH/src/x`; check 1 on standard-library `strings`; then `vendor/strings` with `V() int` and check 2;
   then `V() string` and check 3. The spy showed `"strings"` imported into the shared generation as package path
   `x/vendor/strings`, and check 3 returned `<nil>` for `var _ int = strings.V()`. With EH5-06 planted, check 3 failed
   as it should. This broke B12 "Scope" (standard-library packages only).
2. *The key's directory part was unpinned.* Row 12 and the paragraph under the pass 2 table decide the key is (path,
   absolute directory); with path-only keys planted, `TestCheckImporterLifetime` passed.
3. *Minor.* After a pass's first import outside the standard library, the router still classified every later
   import of the same `checkPackage`, each a `build.Default.Import` that in module mode can start `go list`, against
   B12 "Cost" (the pass "stops ... at the first non-GOROOT import").
4. *Minor.* In (c), the cleanups released Check A and then restored the seams while A could still be running: a
   race on the failure path only.

Open question: does a workload of many small checks, each in a new directory, need a heap measurement? B12's 0.26
bytes per `Base()` byte was measured before the cache.

Ruling, owner, verbatim: "Pass 3: scope the cache (Recommended)". Decision: keep a standard-library answer on the
shared generation only when the importing directory is outside every GOPATH `src` root; elsewhere keep it for the
pass. Add the reviewer's probe as a test, a two-directory key test, and the early exit once a package is known
external. Rerun the bench. MADR row B12 is amended the same day (Scope, Staleness, Cost, and pass 2's sentence that
row 17 followed). Row 17 above is amended. Files: pass 2's list; no new file.

**Decided rows added (2026-12-30).**

| # | Condition | Outcome | Pinned by |
| :--- | :--- | :--- | :--- |
| 18 | A shared pass classifies a key whose directory is below the `src` directory of a `build.Default.GOPATH` root, compared as `go/build` compares them (as given, then with symbolic links evaluated) | the answer is kept for the pass only, never on the generation, and never read from it; the next pass asks again, so a `vendor` copy that appears sends the next check to a private generation *(Extended 2026-12-31, EH5 pass 4, owner: "C2: release + path keys (Recommended)". A directory inside GOROOT likewise: from there the vendor search of GOROOT/src and `gorootFirst` read it.)* | (i), the reviewer's probe as a test; EH5-07; *(2026-12-31)* (l), EH5-10 |
| 19 | One path imported from two directories on one generation, both outside every GOPATH `src` | ~~each (path, directory) key is asked once~~ *(Reversed 2026-12-31, EH5 pass 4, owner: "C2: release + path keys (Recommended)". From a directory outside GOROOT and every GOPATH `src`, a path that is not local is keyed by the path alone: it is asked once in all, and the second directory asks nothing. See "EH5, pass 4 (2026-12-31)".)* | (g), two-directory leg, inverted; EH5-08, re-anchored |
| 20 | A shared pass that has met an import outside the standard library | every later import of that pass gets the sentinel at once, with no classification and no import | (h); EH5-09 |
| 21 | `build.Default.GOPATH` empty, or naming no root above the directory | outside every GOPATH `src`: a GOROOT answer is kept, as in pass 2 *(Extended 2026-12-31, EH5 pass 4, owner: "C2: release + path keys (Recommended)". Kept only when the directory is also outside GOROOT, and then by path, rows 19, 25 and 26.)* | (g): its directories are temporary ones outside GOPATH and GOROOT |
| 22 | `build.Default.GOPATH` assigned within a process (only code that sets the field can) | whether a directory is inside is read per directory once per pass, on lookup as on store, so no kept answer is served for a directory now inside *(Extended 2026-12-31, EH5 pass 4, owner: "C2: release + path keys (Recommended)". `build.Default.GOROOT` is read the same way, with GOPATH.)* | reading; (i) sets it before its first check |
| 23 | A directory exactly a GOPATH root's `src`, or below it under `testdata` | inside when below `src` as `go/build`'s vendor search counts it; `src` itself is outside, as there; a `testdata` directory counts as inside, which only costs a question per pass *(Extended 2026-12-31, EH5 pass 4, owner: "C2: release + path keys (Recommended)". Any directory below GOROOT counts as inside, not only one below its `src`, which also only costs a question per pass.)* | reading; *(2026-12-31)* (o), EH5-17 for the `src/` test |

**Built.** `output/importer.go`: `importerSet.keep`, a per-pass memo by directory of `outsideGopathSrc`, which
compares each `build.Default.GOPATH` root with the directory as `go/build`'s `Context.hasSubdir` does (`hasSubdir`,
`lexicalSubdir`) and wants a path from the root that starts `src/`, as its vendor search does;
`(*importGeneration).goroot` takes `keep` and reads and fills the store only when it is true; `ImportFrom` answers
`errExternalImport` at once once `external` is set. `output/check.go`: the router is made with its `keep` map. The
comments on `importGeneration` and `sharedGeneration` say which answers are kept. `output/importer_test.go`: (g)'s
two-directory leg, (h) `lifetimeStopsAtExternal`, (i) `lifetimeVendorInGopath` (the probe, with `build.Default.GOPATH`
set on the field and restored in `t.Cleanup`, since `build.Default` reads the environment once; the fixture is checked
first by asserting `build.Default.Import("strings", dir, 0)` gives `x/vendor/strings`, not GOROOT), and (c)'s cleanup:
one cleanup, registered after `installSpiedGeneration`'s so it runs first, releases Check A and waits for its goroutine
to exit before the seams are restored. `testdata/plants.json`: EH5-07 to EH5-09; EH5-03's and EH5-06's anchors follow
the reshaped lines (EH5-06 now passes `false` to the generation, so it never keeps). `docs/architecture.md` (the
importer section, the line the review cited and the kept-answers paragraph) and `CHANGELOG.md`.

**Red first**, on pass 2's code with the new tests in: (h) `a shared pass classified imports after
its first one outside the standard library: map[{nonroot.example/first <tmp>}:1 {nonroot.example/second <tmp>}:1
{strings <tmp>}:1]`; (i) `check after the vendored strings changed = <nil>, want the type error it causes` and, twice,
`the shared generation imported "strings" as package path "x/vendor/strings"`. (g)'s two-directory leg passed, as it
pins kept behaviour; it is seen failing through EH5-08. With the fix, all nine cases passed.

**Clock check.** (h) and (i) are decided by call counts, package paths and `Check`'s results; (c)'s new cleanup waits
on an event (the goroutine's exit). No wall clock decides any case.

**Open question: heap over many small checks, each in a new directory.** Measured, not a gate: a scratch copy of this
pass's tree with a throwaway test in package `output`, never in the tree, on this macOS
machine. A fresh generation, one warm check, then 3,000 checks of a stub package whose generated file imports five
standard-library packages, sampling heap after two `runtime.GC()` calls every 1,000 checks; once all from one
directory (the store stays at 5 keys) and once from a new directory each time (the store gains 5 keys a check):

| | One directory | A new directory each check |
| :--- | ---: | ---: |
| `Base()` growth a check | 259 | 259 |
| Heap growth a check, after GC | 832 B | 1,595 B (1,587 to 1,605) |
| Heap per `Base()` byte | 3.21 | 6.13 to 6.20 |
| Store after 3,000 checks | 5 keys | 15,005 keys |

The store costs about 152 bytes a key (763 bytes a check over five keys) and is bounded only through `Base()`: a
generation of such checks resets after about 499,000 of them, by which time the heap has grown by about 796 MB, against
about 415 MB from one directory. Tiny files cost 3.2 heap bytes per `Base()` byte before any store, against the 0.26 B12
measured for ACP's large files, so B12's "Memory" figure does not carry to this workload with or without the cache.
No E1 or ACP-loop number moves: the ACP loop checks from fixed directories. This pass changes nothing for it; it is a
finding put to the owner, not a decided row.

**Plants.** `make plants PHASE=EH5`: 9 plants, 9 caught, 0 failed. The new ones: EH5-07 (answers kept below a GOPATH
`src` too) on `check after the vendored strings changed = <nil>, want the type error it causes`; EH5-08 (the store keyed
by path alone) on `two directories on one generation: strings from`; EH5-09 (no early exit) on `a shared pass
classified imports after its first one outside the standard library`. EH5-03 and EH5-06 are still caught on their
pass 1 and 2 messages. `make plants PHASE=EH4`: 19 plants, 19 caught.

**Result.** Passed every gate of the pass; nothing is committed. This macOS machine, every heavy run through
`run-heavy`:

* E1, `python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package
  internal/parity/cmd/paritygen`: **exit 0.** Warm median **417,787,951.5 ns/op** (bound 436,535,000; pass 2
  422,283,312.5), min 411,680,486, max 429,951,819, spread 4.4%; B/op **253,657,982.5** (bound 263,062,374; pass 2
  253,624,069); allocs/op 3,431,720.5; 31 iterations. Load averages (1, 5, 15 minutes) at its start 8.85, 6.37, 8.45;
  at its end 7.52, 6.20, 8.35. One set; S43's rerun did not apply.
* The zero-reset generation probe of step 4, on the scratch probe clone with this pass's `output/importer.go` and
  `output/check.go`, one `-count=11` set: 31 iterations, one generation, last `Base()` 93,653,028 (under 134,217,728).
* Race50, `GOMAXPROCS=2 go test -race -count=50 -timeout 7000s ./output` (the whole package, so (a) to (i) and
  `TestCheckConcurrently`): exit 0, 1,216 s.
* `make test`: exit 0, 11 packages ok. `CGO_ENABLED=0 make lint` for darwin, linux and windows: 0 issues each. `make
  parity` against the scratch clone at `10a80569eb84`: `920 files compared, identical`. `make pre-add-check` after
  this entry: see the hand-back.

**Files.** Pass 2's list: `output/importer.go`, `output/check.go`, `output/importer_test.go`, `testdata/plants.json`,
`docs/architecture.md`, `CHANGELOG.md`, the MADR (row B12) and this PLAN. Uncommitted in the scratch clone.


### EH5, pass 4 (2026-12-31)

**Deviation (2026-12-31): a fourth pass, after review and a memory finding.** Two things opened it.

1. *Pass 3's open question.* Heap over many small checks grows with no bound but `Base()`: 832 B a check from one
   directory and 1,595 B from a new directory each check, against B12's 0.26 B per `Base()` byte. Research (scratch,
   never in the tree) traced it: every check's own files stay in the generation's `token.FileSet` (816 B a check,
   already so at `9673e5f`, where nothing bounded it), and pass 2's store adds about 152 B a key from new
   directories. Three designs were prototyped and measured: A, charge what `Base()` cannot see into the reset
   trigger; B, release each pass's files with `token.FileSet.RemoveFile` and cap the store at 4,096 keys; C2, release
   the files and key a kept answer by path when the importing directory is outside GOROOT and every GOPATH `src`,
   keeping only answers GOROOT/src holds as a directory, not under `vendor/`.
2. *The pass 3 delta review, FIX REQUIRED.* Important: `outsideGopathSrc` was tested with one GOPATH root and a
   resolved path only, so its symbolic-link legs (`hasSubdir`, `output/importer.go` lines 198 to 209 at pass 3) and
   its loop over every root (line 182) were unpinned: plants "plain-path result only" and "`break` after the first
   root" both passed `TestCheckImporterLifetime`. Follow-up: the router decides where a path resolves without the
   generation's lock, and the source importer resolves it again later (`srcimporter.go` line 71) and caches the
   package under `bp.ImportPath` (line 82), so a `vendor` copy appearing between the two puts a vendored package
   into the shared generation. Minor: the `src/` prefix test (line 186 at pass 3) had no plant.

Rulings, owner, verbatim (2026-12-31). On the memory finding: "Option 2, but research this thoroughly. We want the
most efficient, performant, idiomatic, and robust solution possible. Find 3 solutions, include recommendations." Then,
choosing among them: "C2: release + path keys (Recommended)". On the per-generation package memo the research also
found: "Later row, after EH5 (Recommended)". The pass 3 review's fixes ride in this pass.

Decision. Each pass releases its own files with `token.FileSet.RemoveFile` when it ends. A kept answer is keyed by
path alone when the importing directory is outside GOROOT and every GOPATH `src` and the path is not local; only a
path GOROOT/src holds as a directory, not starting `vendor/`, is kept. On a shared pass, an import whose package path
differs from the path asked for ends the pass as an import outside the standard library. This reverses row 19 and
extends rows 18 and 21 to 23 to GOROOT. MADR row B12 is amended the same day (Scope, Staleness, Memory). Scope added
to the phase: the tests and plants below, a test that pins the key rule's reading of `go/build` against the installed
toolchain, and the bench and heap measurements again. Files: pass 3's list; no new file.

**The key rule's proof** (`go/build/build.go`, go1.27.5; kept as comments on `answeredByToolchain` and
`outsideGopathSrc`). For an import path that is not local, `Context.Import` reads the importing directory `srcDir` in
four places only: `importGo` returns at once when `srcDir` is below GOROOT/src (lines 1184 to 1186), and before any
`go list` when GOROOT/src holds the path as a directory (lines 1189 to 1192); the vendor search runs only for a
`srcDir` below GOROOT/src or below a GOPATH root's `src/` (lines 686 to 723, the `src/` test at line 690); and
`gorootFirst` reads it only for a path starting `vendor/` (lines 731 to 733). From a directory outside GOROOT and every
GOPATH `src`, a path that GOROOT/src holds as a directory and that does not start `vendor/` therefore takes the same
legs from every directory: no `go list`, no vendor search, GOROOT first (lines 735 to 745). Nothing after `Found`
reads `srcDir` (every use is at lines 614 to 733 and 1137 to 1187). A local path is resolved against `srcDir`
(lines 612 to 665) and is never keyed by path. Any other GOROOT answer may come from `go list` in the process's
working directory (lines 1233 to 1238), and is kept for its pass only.

**Rows amended (2026-12-31).** Row 19 is reversed (struck in its table). Rows 18 and 21 to 23 are extended to GOROOT
in their cells.

**Decided rows added (2026-12-31).**

| # | Condition | Outcome | Pinned by |
| :--- | :--- | :--- | :--- |
| 24 | A host-check pass ends: it passed, failed to type-check, failed to parse, or restarted | it removes every file it parsed into the generation's file set (`token.FileSet.RemoveFile`); every error is formatted before, so its text is unchanged; `Base()` is not lowered, so the reset points and the 128 MiB position bound stay as they were | (k); EH5-13; the zero-reset probe of step 4 |
| 25 | A local import path (`./x`, `../x`) on a shared pass | never kept on the generation, by path or by directory: it names a different package from each directory | (l); EH5-11 |
| 26 | A GOROOT answer for a path GOROOT/src does not hold as a directory, or one starting `vendor/` | kept for its pass only: `go/build` may have answered it with `go list` in the process's working directory, or from GOPATH's contents | (m), the working-directory probe as a test; EH5-12; `TestNeutralImportAnswers` pins the proof against the toolchain |
| 27 | On a shared pass, the source importer returns a package whose path differs from the path asked for (a `vendor` copy appeared after the router asked) | the pass ends as at an import outside the standard library: the sentinel, then the private pass; the shared pass never type-checks against it | (n); EH5-14 |
| 28 | `build.Default.GOPATH` names several roots, the first a decoy, and a root that is a symbolic link to the checked directory's parent tree | every root is compared, each as given and with symbolic links evaluated, as `go/build` compares them | (j); EH5-15 (plain-path comparison only), EH5-16 (`break` after the first root) |
| 29 | A directory below a GOPATH root but not below its `src`, or exactly its `src` | outside, as `go/build`'s vendor search counts it (line 690): its GOROOT answers are kept by path | (o); EH5-17 |
| 30 | Follow-up, not built: a per-generation package memo that answers a key kept by path without calling the source importer (about 0.5 ms against 3.5 ms a tiny check; E1 B/op about 6% lower) | a later row, after EH5, by the owner's ruling; it needs row 26 first and changes what the spies of (a) and `TestCheckCancel` count, by design | none in this PLAN |

Row 19, reversed: one path from two neutral directories on one generation is asked once in all, and the second
directory asks nothing. Pinned by (g)'s two-directory leg, inverted, and EH5-08, re-anchored: key every answer by
(path, directory), and the leg fails.

Row 18, extended: a directory inside GOROOT keeps its answers for the pass only, as one below a GOPATH `src` does,
since from there the vendor search of GOROOT/src (line 715) and `gorootFirst` (line 733) read it. Pinned by (l) and
EH5-10. Rows 21 to 23: `build.Default.GOROOT` is read with GOPATH, once per directory per pass, on lookup as on
store; a directory anywhere below GOROOT, not only below its `src`, counts as inside, which only costs a question per
pass.

**Plants re-anchored.** EH5-06 (`s.gen.goroot(gk, keep, dir)` with `false`), EH5-07 (`keep =
outsideGopathSrc(dir) && outsideGoroot(dir)` without the GOPATH term) and EH5-08 (the path key dropped, so every
answer is keyed by path and directory) follow the reshaped lines.

**Built.** `output/importer.go`: C2 from the research prototype: `passFiles` (`parse`, `release`, with
`token.FileSet.RemoveFile`), `outsideGoroot`, `answeredByToolchain`, and `importerSet.goroot` keying a kept answer by
path from a neutral directory; the proof as comments citing `go/build/build.go` go1.27.5 lines; and the package-path
check after the source importer returns (row 27). `output/check.go`: every parse of a pass goes through its
`passFiles` (`checkPackage` and `moduleImporter` take it in place of the file set), released by a `defer` in
`checkHostGeneration`; `Check`'s doc comment names the release. `output/importer_test.go`: (g)'s two-directory leg
inverted; (i) through a labelled helper shared with (j); new cases (j) to (o); `TestNeutralImportAnswers`.
`testdata/plants.json`: EH5-06 to EH5-08 re-anchored (EH5-07's `expect` is now (i)'s spy message: with row 27 a vendored
copy that reaches the shared generation no longer changes `Check`'s result, so (i)'s and (j)'s spy assertion is what
catches a wrong keep), EH5-10 to EH5-17 added. `docs/architecture.md`, `CHANGELOG.md`, the MADR (row B12).

**Red first**, on pass 3's code with the new tests in (`go test -count=1 -run '^TestCheckImporterLifetime$' ./output`,
exit 1): (g) `two directories on one generation: strings from <tmp>/003 was classified 1 times, want 0`; (k) `a passing
check: the generation's file set still holds 6 of the check's files`, then 8, 10 and 12 after the failing, unparsable
and second failing checks; (l), in its first form, `strings from a neutral directory was not kept by path`, `an answer
from inside GOROOT was kept by path` and `a local import ... was kept`; (m) `the generation kept {golang.org/x/net/dns/dnsmessage <tmp>/001}, an answer
that depends on the working directory`; (n) `check after the vendored strings changed behind the router = <nil>, want
the type error it causes`; (o) `strings from a GOPATH root outside its src was classified 2 times over four checks, want
1`. (i) and (j) passed, as pass 3's code is right for them; (j) was seen failing on pass 3's code under the review's two
plants (scratch copies): plain-path comparison only, and `break` after the first root, each with `check after the
vendored strings changed = <nil>` and twice `the shared generation imported "strings" as package path
"x/vendor/strings"`. With C2 and row 27 every case passed. `TestNeutralImportAnswers` passes on the installed toolchain
(724 of 834 GOROOT directories answered from GOROOT, alike from both directories) and was seen failing on two broken
inputs on scratch copies: the busy directory moved below a GOPATH `src` (`strings`, `net/http` and `encoding/json`
answered from its vendor copies), and `answeredByToolchain` accepting `vendor/` paths
(`answeredByToolchain("vendor/golang.org/x/net/dns/dnsmessage") = true, want false`). (l)'s first form used the
installed GOROOT for its GOROOT and local legs, and on C2's code, by reading (not run), the GOROOT leg could not fail
with its rule dropped, since the toolchain rule (row 26) refuses the vendored path's key first, and the local leg's
verdict depended on whether the host's temporary directory is as deep as GOROOT/src. Both legs now use a GOROOT the test lays out (`go/src/p`, a copy in `go/src/x/vendor/p`, a neutral `n/a`),
where each rule alone decides; they are seen failing through EH5-10 and EH5-11.

**Clock check.** (j) to (o) and `TestNeutralImportAnswers` are decided by package paths, store keys, call counts, file
names and `Check`'s results; (n) orders the vendored copy's arrival through the `classifyImport` seam, not by time. No
wall clock decides any case.

**Plants.** `make plants PHASE=EH5`: 17 plants, 17 caught, 0 failed. The first run caught 16: EH5-17's replacement as
first written did not compile (`declared and not used: sub`); its replacement was corrected and the phase run again.
New: EH5-10 on `an answer from inside GOROOT was kept by path`; EH5-11 on `from a deeper directory was answered as
GOROOT`; EH5-12 on `an answer that depends on the working directory`; EH5-13 on `a passing check: the generation's file
set still holds`; EH5-14 on `check after the vendored strings changed behind the router = <nil>`; EH5-15 and EH5-16 on
`below a GOPATH root reached through a link after a decoy root: the shared generation imported`; EH5-17 on `strings from
a GOPATH root outside its src was classified`. Re-anchored: EH5-06 on `two checks on one generation: strings from`,
EH5-07 on `below a GOPATH src: the shared generation imported "strings" as package path "x/vendor/strings"`, EH5-08 on
`two directories on one generation: strings from`. `make plants PHASE=EH4`: 19 plants, 19 caught.

**Measurements**, this macOS machine, each through `run-heavy`, research probes on a scratch copy of this pass's tree:

| | One directory | A new directory each check |
| :--- | ---: | ---: |
| Heap growth a check after GC, 3,000 tiny checks (pass 3: 832 B; 1,595 B) | 0.2 B | 0.1 B |
| Store keys after 3,000 checks (pass 3: 5; 15,005) | 5 | 5 |
| Time a check, under load (pass 3, research: 3.5 ms; 6.6 ms) | 4.7 ms | 3.8 ms |
| Allocation a check | 912 KB | 913 KB |

ACP loop, 31 regenerations: heap after GC 13.14 MB after the first and 13.14 MB after the 31st, 185 B a later
iteration (pass 3: 721 KB, 35.5 MB after 31); one generation; `Base()` 93,653,028 at the end (under 134,217,728); 25
store keys. This is also step 4's zero-reset probe for this pass.

**Gates**, this macOS machine; logs under the scratch directory `sg-eh5/pass4/`:

* E1, `python3 scripts/bench_runs.py --mode warm --bench BenchmarkRegenerateACP --package
  internal/parity/cmd/paritygen` through `run-heavy`, load averages from the research's `with_load.py`. First set
  (`e1.log`): **exit 1**, ns/op median 440,870,729 (bound 436,535,000), spread **33.0%** (max 574,965,500, one run),
  B/op 251,320,333, 29 iterations; load (1, 5, 15 minutes) 24.86, 23.91, 19.76 before and 24.72, 23.97, 19.88 after,
  from other sessions' work. The spread was over 10%, so S43's single rerun applied (`e1-rerun.log`): **exit 0**,
  ns/op median **429,378,951.5** (min 425,984,208, max 433,697,542, spread 1.8%), B/op **251,423,758.5** (bound
  263,062,374; pass 3 253,657,982.5, so -0.9%), allocs/op 3,411,724, 31 iterations; load 59.67, 59.16, 39.70 before
  and 60.49, 59.35, 40.11 after.
* `make test` through `run-heavy` (`make-test.log`): exit 0, 11 packages ok.
* Race50, `GOMAXPROCS=2 go test -race -count=50 -timeout 7000s ./output` through `run-heavy` (`race50.log`): exit 0,
  1,600 s.
* `CGO_ENABLED=0 make lint` for darwin, linux and windows (`lint-*.log`): 0 issues each (the first darwin run found one
  `nilerr` in `TestNeutralImportAnswers`'s walk; the comparison moved into `compareNeutral`).
* `make check-records` and `make markdownlint` after this entry (`records.log`, `mdlint.log`): exit 0 each.

**Stopped (2026-12-31), owner: pause all work gracefully as tasks complete.** The race50 run in progress was finished;
no further heavy run was started. Not run in this pass: `make parity` (920 files against the scratch ACP clone at
`10a80569eb84`; queued, withdrawn from the queue before it started), `make pre-add-check`. Nothing is committed. To
resume: run `make parity ACP_CLONE=<the scratch ACP clone>` through `run-heavy`, then `make pre-add-check`; then the
delta review of this pass. Before EH5's commit, the branch is rebased onto live `main` at `a0508ba`: a three-way merge
probe of the working files (`git merge-file`, scratch copies) found `testdata/plants.json` and the 0001 PLAN clean, and
this PLAN conflicting only where both sides append at its end (pass 4's entries and `main`'s new entry); keep both.

*(2026-12-31, resumed)* `make parity` exit 0 (920 files compared, identical; `parity-resume.log`) and `make pre-add-check`
exit 0 (`pre-add-resume.log`), each through `run-heavy`. The delta review of this pass is next.

**Files.** Pass 3's list: `output/importer.go`, `output/check.go`, `output/importer_test.go`, `testdata/plants.json`,
`docs/architecture.md`, `CHANGELOG.md`, the MADR (row B12) and this PLAN. Uncommitted in the scratch clone.

### EH5, pass 5 (2026-12-31)

Owner: "Pass 5: add the leg + plant (Recommended)". The pass 4 review found the code correct and one test gap: no
case saw whether an abandoned shared pass releases its files (row 24, "or restarted"). With `checkHostGeneration`
releasing only when the pass did not restart, `go test -count=1 ./output` passed.

**Built.** `output/importer_test.go`: (d)'s `replace` fixture is now `replacedModule`, and (k) ends with a check of
it, which requires that a shared pass imported `bytes` and ended at `nonroot.example/lib`, and that the shared
generation's file set holds none of the checked module's files. `testdata/plants.json`: EH5-18. The MADR (row B12)
gives pass 4's own memory figures beside the research ones. No non-test code changes, and no concurrency is touched.

**Red first.** On a scratch copy with that release change, `go test -count=1 ./output` exit 1: (k) `a check whose
shared pass was abandoned: the generation's file set still holds 2 of the check's files` (`hand.go` and
`types_gen.go`). On the real tree it exits 0.

**Gates**, this macOS machine, each through `run-heavy`: `go test -count=1 ./output` exit 0; `make plants PHASE=EH5`
18 plants, 18 caught; `make plants PHASE=EH4` 19 plants, 19 caught; `make pre-add-check`, `make check-records` and
`make markdownlint` exit 0 each. No race repeat: the new leg is sequential. Nothing is committed.

### EH5, commit, rebase and pre-push host run (2026-12-31)

**Commit.** Passes 1 to 5, each reviewed, pass 5 approved, are one commit on the scratch branch, then rebased onto
`main` at `2710710` (the five re-anchored plants, the suspended-process sweep and its host-run record). The rebased
commit is `0a3f637`.

**Rebase.** One conflict, in this PLAN: both sides appended at its end (the deviation entry for the five stale
plants on `main`, the EH5 pass entries here). Kept both, `main`'s entry first. `testdata/plants.json` merged without a
conflict: it parses, 277 rows, 277 unique ids (FM1 87, EH4 19, EH5 18). No Go file conflicted.

**Quick gates after the rebase**, this macOS machine, each through `run-heavy`: `go vet ./...` exit 0;
`make pre-add-check` exit 0; `make plants` 277 plants, 277 caught, 0 failed; `make parity` against the ACP clone,
920 files compared, identical, exit 0.

**Full host run**, once for the phase (owner, 2026-12-30: "a full host run per phase before a push, not at every
pass"):

| Host | Command | Through | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine | `make test` | `run-heavy` | exit 0, every package ok |
| the Linux machine, native, no WSL | `make test` | `run-on-host --need linux --no-wsl --race` | exit 0, every package ok |
| the Linux machine, native, no WSL | `GOMAXPROCS=2 go test -race -count=50 -timeout 3h ./output` | `run-on-host --need linux --no-wsl --race --timeout 10800` | exit 0, `output` ok in 3,477 s |
| the Windows laptop | `make test` | `run-on-host --need windows` | exit 0, every package ok |

The race repeat takes `-timeout 3h`: fifty runs of `output` under `-race` outlast `go test`'s default 10 minutes
(3,477 s here). No exit 75, no dropped connection, no host substituted. Nothing is pushed.
