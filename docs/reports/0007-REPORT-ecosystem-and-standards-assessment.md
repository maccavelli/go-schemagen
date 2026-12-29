# Ecosystem and standards assessment: Go stdlib JSON Schema engines

Date: 2026-12-28
HEAD: `3b7fdb3` on `main` (6 commits ahead of `origin/main`). Working tree also holds an uncommitted
`0005-PLAN` edit (+125 lines: EH2 pass 1, OPEN-1 and OPEN-2) and this report.
Scope: this repository, plus read-only re-verification of five sibling checkouts under `~/gitrepos/`
(`codex`, `goose`, `opencode`, `kilocode`, `pi`) and published sources on JSON Schema tooling.
Question: what is actually true of this engine and its records, what the sibling codebases prove (not
infer), and which architecturally significant choices remain open for a later MADR.
Method: this revision re-grounds every go-schemagen claim against HEAD by reading the named files. It
does not re-run `go test ./...`, parity, mutation, or benchmarks. Sibling claims that a first-pass
scan asserted are held to a second pass that must quote path:line or be marked UNPROVEN. Web numbers
are quoted only from pages the first pass fetched; snippet-only sources are labelled `[snippet]`.

This report records observations. It decides nothing and approves no implementation. A later MADR
must take one choice per record; the candidate questions are in "Candidate decisions".

## How to read this

- **Fact.** Observed at HEAD or quoted from a named record, with path:line or a command.
- **Quoted.** Repeated from another report or a sibling file; not re-measured here.
- **Inference.** Drawn from facts; labelled.
- **Unproven.** Asserted by a first-pass scan or the web pass, not confirmed at path:line this
  revision.
- **Correction.** A claim in the first draft of this report (same filename, earlier text) that this
  revision retracts.

## Corrections to the first draft of this report

The first draft synthesised eight delegated scans and treated several of their inferences as facts.
This revision retracts these:

| # | First-draft claim | Fact at HEAD |
| :--- | :--- | :--- |
| C1 | B12 (shared importer) is deferred | **Decided.** Owner 2026-12-28: "Shared cache, size-reset". Built in EH5. See 0005-MADR B12 |
| C2 | Recommend `printedSize` / one-format as next engine work | **Out of scope**, 0005-MADR B10, until an S43 baseline |
| C3 | Recommend a single-pass loader as if undecided | **Decided**, 0005-MADR B9 (EH3). Code at HEAD is still multi-pass |
| C4 | F42's one-way equivalence check is unrecorded | **Recorded**, 0003-MADR F42 (2026-12-27). 0001 S48 text still lags |
| C5 | S43 baselines live on `<bench-host>` Windows | **Overloaded alias.** S48 = Windows 32-CPU; 0005-PLAN EH0 = macOS M1 Pro; 0004 = Linux |
| C6 | `docs/README.md` still says there is no engine | **False of HEAD.** Only root `README.md:6-7` says that. 0004's `docs/README.md:9-10` claim is stale |
| C7 | "Every serious sibling implementation emits then normalizes as a post-pass" | **Overclaim.** Retracted until the re-verification tables prove it per repo |
| C8 | "Nobody recomputes schemas per call" | **Overclaim.** Retracted |
| C9 | B12 should be "decided explicitly rather than by default" | **Already decided.** See C1 |
| C10 | Recommend fused decode+validate as unprototyped in every sibling | **Unproven.** Not searched this revision |

## 1. Repository facts at `3b7fdb3`

### 1.1 Module and packages

| Fact | Evidence |
| :--- | :--- |
| Module path `github.com/maccavelli/go-schemagen`, `go 1.27.5`, no `require` / `replace` / `toolchain` | `go.mod` lines 1–3 |
| 12 packages | `go list ./...` this revision: root, `emit`, `enginetest`, `internal/mutate`, `internal/parity/acp/{acpemit,acpload,acpmodel}`, `internal/parity/cmd/paritygen`, `internal/util`, `load`, `model`, `output` |
| 192 `.go` files; 364 files under `internal/parity/` | `find` this revision. 0004's "169 Go files" was at `cf0ed33`/`6d7a4e9`, not HEAD |
| Root package has no engine code; `doc.go` still lists packages that do not exist | `doc.go:9-11` names `codec`, `reflector`, `toolschema`, `cli`. None of those directories exist. `load`, `model`, `emit`, `output` do |
| No adopter-facing `cmd/`. The only command is test-only `internal/parity/cmd/paritygen` | `ls cmd` empty; `ls internal/parity/cmd` → `paritygen` |
| Stdlib `reflect` in engine code is load-time only (`exactKeys`, `declaredKeys`), not a Go→schema reflector | `load/load.go:14,164,244,255,430`. Other `reflect.` hits are `internal/parity/acp/testdata/sdk/deepcopy.go` (pinned adopter copy) |
| `internal/util` has five funcs and no test file | `internal/util/util.go`: `FormatDocComment`, `TitleWord`, `SplitCamel`, `ToExportedField`, `ToEnumConst`. `ls internal/util` → `util.go` only |
| 292 `func Test` declarations | `grep -r '^func Test' --include='*_test.go'` this revision |
| Fuzz target exists | `internal/parity/cmd/paritygen/fuzz_test.go` and `testdata/fuzz/FuzzBuild/` |
| `testdata/bench/` does not exist | `ls testdata/bench` this revision. 0001-MADR S43 and 0001-PLAN P2 say the E1–E8 corpus lives there |

### 1.2 Engine pipeline as code, not as README

| Package | What it is at HEAD | Entry evidence |
| :--- | :--- | :--- |
| `load` | Draft-2020-12 `Definition` / `ParseSchema`. Boolean schemas. Presence of `const`/`default` including null. Duplicate-key walk. Case-exact keys. Extension registry | `load/load.go:129-159` `UnmarshalJSON`; `:416-449` `ParseSchema` |
| `model` | IR, `Plugin` seam, fidelity refusals (EH1) | `docs/architecture.md` "Boolean schemas and null"; EH1 committed as `3b7fdb3` |
| `emit` | `go/ast` print then `format.Source` | `emit/file.go:291-310` |
| `output` | `go/types` check then staged write. Process-global source importer | `output/check.go:390-418` `sharedImporter` |
| `enginetest` | txtar / in-process type-check support | architecture.md engine table |
| `internal/parity/acp/*` | Test-only ACP plug-in | architecture.md; S47 |
| `internal/mutate` | G-mutate overlay runner | architecture.md |

README vs tree:

```text
README.md:6-7  "Today it holds the module itself, its gates and CI, and no engine code yet"
doc.go:9-11    "This package holds no code. The engine packages (load, model, codec, emit, output,
               reflector, toolschema and cli) arrive in later phases"
```

0005-MADR X3 decided to correct the README.md sentence in EH6 (the docs/README.md one was corrected in cc661a0). X3 did not name doc.go
(a ruling of 2026-12-29 added it to X3 and EH6 step 1). They are still false at HEAD.
That is documentation drift, not an open design choice.

### 1.3 Load path (still multi-pass)

`ParseSchema` (`load/load.go:416-452`):

1. `DuplicateKey(b)` token-walks the whole document (`:421`).
2. `json.Unmarshal` into `{Defs map[string]json.RawMessage}` (`:424-428`).
3. `exactKeys(b, reflect.TypeOf(top))` unmarshals the object again (`:430`).
4. Each definition `json.Unmarshal` → `Definition.UnmarshalJSON` (`:442-444`).

`Definition.UnmarshalJSON` (`:132-158`) then:

1. `splitNode` unmarshals to `map[string]json.RawMessage`, may `json.Marshal` the remainder (`:181-223`).
2. `DecodeStrict` → `exactKeys` (another unmarshal) then `json.Decoder.Decode` (`:243-249`).
3. `refuseNull` unmarshals yet again (`:229-237`).

0004 described this sequence; the line numbers it cited (`:106-243`, `:386-417`) have moved. The
sequence at HEAD is the list above. 0005-MADR B9 decides to fold caps into the existing token walk
and to run that walk once per acquired input. That code is EH3, not present at HEAD.

### 1.4 Emit and check hot paths (code, not profiles)

| Path | What the code does | 0005 status |
| :--- | :--- | :--- |
| `emit.(*GoFile).render` | `format.Node` then `format.Source` (`emit/file.go:301-306`) | B10 out of scope |
| `printedSize` | `format.Node` solely to estimate body size (`emit/file.go:451-454`, call at `:508`) | B10 out of scope |
| `output.Check` importer | `importer.ForCompiler(fset, "source", nil)` behind `sync.OnceValue`, mutex, growing `FileSet` (`output/check.go:390-418`) | B11 out of scope (gc importer); B12 decided (generation + size-reset), EH5 |

### 1.5 Parity oracle

| Fact | Evidence |
| :--- | :--- |
| `scripts/parity.py` implements one profile: `acp` | `scripts/parity.py:45-59`. Generated set is 7 files |
| `testdata/sources.json` pins six clones | acp-go-sdk2 `10a8056…`, go-mcp-lib, go-llmprovider-sdk, gobble-cli, mcp-server-magictools, mcp-server-duckduckgo |
| Five of those six have no parity profile | Only `"acp"` in `PROFILES` |
| S40 tags `v1.0.0` only after adoptions 1 and 2 pass S38 on three OSes | 0001-MADR S40 |
| This revision did not run `make parity` | Stated |

Inference: a shared misreading of draft 2020-12 in the lift and the split would pass G-parity. That
is the single-oracle risk. It is not a measurement.

### 1.6 Gates

| Target | Fact |
| :--- | :--- |
| `make bench-gate` | Echoes "not built yet (0001-PLAN phase P7)" and `exit 2` (`Makefile:89-90`) |
| `scripts/bench_runs.py` | Exists (EH0). S43 method: 11 runs, discard first, median of 10 |
| `plants` and `parity` | Not in CI (`docs/architecture.md` Gates table) |
| JSON-Schema-Test-Suite | No path under the tree matches `json-schema-test-suite` / `JSON-Schema-Test-Suite` |

### 1.7 Phases vs code

0001-PLAN phase headings at lines 497 (P3), 528 (P4), 559 (P5), 592 (P6), 619 (P7). None of those
directories or scripts exist (`codec`, `reflector`, `toolschema`, `cli`, `bench/`, `scripts/bench_gate.py`,
`testdata/bench/`).

0005-PLAN phase map (committed text): EH0 baseline, EH1 fidelity (done, `3b7fdb3`), EH2 paths, EH3
load bounds (B9), EH4 context, EH5 importer (B12), EH6 docs (X3). EH2–EH6 wait.

## 2. Recorded numbers (quoted, arithmetic checked)

### 2.1 Report 0004 (Linux, engine at `cf0ed33` / `6d7a4e9`)

Quoted from 0004 "Measured baseline":

| Benchmark | Time | Memory | Allocs |
| :--- | ---: | ---: | ---: |
| E1 `BenchmarkRegenerateACP` | 1.16 to 1.55 s/op | 239 to 318 MB/op | 3.32 to 4.33 M/op |
| E2 `BenchmarkGeneratePerDefinition` | 0.59 to 0.89 s/op | about 116 MB/op | about 1.52 M/op |

0004 then says "E2 covers 203 definitions, or roughly 2.1 to 3.1 microseconds per definition."

Arithmetic: 0.59 s / 203 = 0.00291 s = **2.91 ms** = 2910 µs. 0.89 / 203 = **4.38 ms**.
The unit "microseconds" is wrong by 1000×. The per-definition figures, if kept, are 2.9 to 4.4 ms.

0004's own profile percentages (quoted, not re-run; 0004 says they overlap and must not be summed):

| Path | Quoted share |
| :--- | :--- |
| `output.Check` | about 29% of E1 CPU |
| Source importer | about 25% cumulative E1 CPU |
| `go/printer` | about 41% of E2 allocated bytes |
| `load.(*Definition).UnmarshalJSON` | about 22% of E2 allocated bytes |
| `model.subschemas` | about 3.5% of E2 allocated bytes |
| `load.exactKeys` | about 3% of E2 allocated bytes |
| Duplicate detection | about 1.8% of E2 allocated bytes |

### 2.2 EH0 E1 median `M` (macOS arm64, 0005-PLAN execution record)

Quoted from 0005-PLAN EH0 closure (line 1179), not re-run:

`M` = 401901771 ns/op (**401.901771 ms**), spread 8.9%, 31 iterations, B/op median 239147613,
allocs/op median 3319068.5. Band used: 357.165 ms to 436.535 ms. EH5 bound `1.10 * M` = 442.091948 ms.
Host: "this macOS machine", load averages recorded there.

0004's Linux E1 (1.16–1.55 s) and EH0's macOS E1 (0.402 s) are not comparable as a regression.

### 2.3 0006 probe (scratch, never committed)

0006 "Evidence" (lines 241-248) lists the walk script, the 18-edit probe, parity logs, behaviour logs
and the micro-benchmark as "in the session's scratch directory, never committed".

S54's condition ("ACP generated-code diff is empty") is recorded as holding, citing
"920 files compared, identical". That log is not in this repository. A later MADR that rests on S54
must either accept 0006 as historical testimony or require a committed reproduction.

## 3. Documentation and record drift (facts)

| ID | Drift | Evidence |
| :--- | :--- | :--- |
| D1 | Root README denies the engine | `README.md:6-7`. X3 decided the fix; EH6 has not landed |
| D2 | `doc.go` names four packages that do not exist and omits that `load`/`model`/`emit`/`output` already do | `doc.go:9-11` |
| D3 | `docs/README.md` 0003 PLAN row: "FM2 pass 4 … built, uncommitted" | That commit is `cc661a0` (`feat(mutate): add stage-0 build…`). The status column is stale |
| D4 | `docs/README.md` 0005 PLAN row: "EH0 closed (closure commit 0b61a3d …)" | `0b61a3d` carries EH0's closure items (bench_runs.py `:.12g` at line 150 and its test, `M`, EH0-01, the README rows). The PLAN has no closure entry with the hash (step 10.4), lines 13 and 15 to 16 still say not closed, and the commit also carried 0001 S54, against step 10's "only EH0/0005" scope. *(Corrected 2026-12-29; the closure entry is now in the 0005 PLAN.)* |
| D5 | 0001-MADR and 0001-PLAN cite each other by line number | 0005-PLAN Grounding Reference cites "S11 (line 558)" etc. `grep -c 'line [0-9]'` this revision: 0005-PLAN 66, 0005-MADR 29, 0001-MADR 18, 0001-PLAN 16. Those numbers move on every amendment |
| D6 | 0001-MADR 786 lines; 0001-PLAN 2389; 0005-MADR 336; 0005-PLAN 1733 (includes the uncommitted +125) | `wc -l` this revision |
| D7 | 0004 "Documentation drift" claims `docs/architecture.md` still says `docs/reports/` is not created | architecture.md tree now: "numbered observations (created with the first report)". 0004 is stale on that bullet |
| D8 | `<bench-host>` names two machines | 0001-MADR S48 Windows 32-CPU laptop; 0005-PLAN Prerequisites macOS M1 Pro |

## 4. Already decided (constraints on any new MADR)

A later record that reopens these without superseding them is a process defect.

| Row | Decision | Implication for a new MADR |
| :--- | :--- | :--- |
| 0005 B9 | Single-pass token walk for caps; one walk per acquired input | Do not propose a different loader architecture until EH3 is built or B9 is superseded |
| 0005 B10 | One-format / `printedSize` out of scope until an S43 baseline | Do not make render-allocation cuts a gate here |
| 0005 B11 | `"gc"` importer out of scope (unmeasured vs source importer) | Same |
| 0005 B12 | Shared importer generation, size-reset | EH5 implements it; do not invent a third importer policy |
| 0005 X1 | Generated-code decode hot spots out of scope (S38) | Changes generated bytes; needs S22 |
| 0005 X2 | Sealing `*Model` after hooks out of scope | Needs its own record if wanted |
| 0005 X3 | README.md false sentence is corrected in EH6; doc.go is not named *(until the ruling of 2026-12-29)* | Do not open a second record just to fix two sentences |
| 0005 X4 | Speed work that is out of scope does not get a 0004-numbered plan | 0004 is the report; this file is 0007 |
| 0001 S19 | Both directions (schema→Go and Go→schema), one keyword policy | Reflector is P5, not an accident |
| 0001 S40 | v0 until two adopters pass S38 on three OSes | Second adopter is already a release criterion |
| 0001 S43 | 11 runs, discard first, median of 10, 10% noise, same host as the baseline | Any new benchmark gate inherits this |
| 0001 S54 | Strict decode on everywhere, follows schema; exact case for closed objects; built by P4 | Do not re-litigate the default; the open work is implementation plus the scratch-evidence gap |
| 0003 F42 | One-way check vs `d3b21cc`; extra candidate kills listed | Do not "add a row" for a decision that exists; if S48 should match, amend S48 |

## 5. Open cases that already block code (not a new MADR)

Ruled 2026-12-28 after this report: OPEN-1 "Only generated vs everything (Recommended)", OPEN-2 "Refuse undeclared folders (Recommended)".

EH2 pass 1 (uncommitted 0005-PLAN, lines 1610-1714) **stopped before any production file**, on two
cases C10/C1 do not decide. Quoted options, recommended first, as the PLAN wrote them.

### OPEN-1 — two existing entries that fold-collide, neither rendered

Hazard named by C10: a write replacing a file the caller owns. The MADR's tests only cover a
rendered name against an existing case variant.

1. *Compare rendered paths and `Layout.Dirs` against everything, and existing entries against
   nothing but them (Recommended).* A `Notes.txt`/`notes.txt` pair the generator never writes is
   accepted. Cost: a dated note narrowing C10's sentence.
2. *Compare every pair, as the sentence reads.* Cost: `Write`/`Check` fail on any Linux tree with
   two hand-written case variants in a layout directory, nothing generated involved.
3. *Compare existing `*_gen.go` / `*_gen_test.go` candidates among themselves, other hand-written
   names only against the rendered side.* Cost: a third rule.

### OPEN-2 — a rendered `File.Dir` that `Layout.Dirs` does not list

`output/check.go:359` types such a file as a root file (directory dropped). Pre-existing.

1. *Refuse it (Recommended).* `""` always allowed; any other `File.Dir` must equal a `Layout.Dirs`
   entry. Cost: a new refusal; ACP lists `unstable` so is unaffected; the PLAN claims no other
   module requires this one (local `go.mod` grep, not a worldwide proof).
2. *Allow it, and treat each `File.Dir` as a layout directory for C2, C5, C10.* Cost: stale cleanup
   scans more than `Layout.Dirs` declares.
3. *Leave unchanged.* Cost: C10's "same inventory on every OS" does not cover it; `Check` mistypes.

**Consequence of doing nothing** (PLAN line 1713): EH2 cannot be built without choosing both.

These two are 0005 amendments (dated row notes), not a new identifier.

## 6. Sibling repositories (second pass)

Five trees were re-checked with path:line. First-pass "lessons" that this pass marked FALSE or
PARTIAL are not findings. Paths are in those checkouts, not in go-schemagen.

### 6.1 Proven (a MADR may cite these as foreign practice, not as this module's contract)

| Repo | Proven fact | Path |
| :--- | :--- | :--- |
| codex | Workspace `schemars = "0.8.22"` | `codex-rs/Cargo.toml:508` |
| codex | Non-test `app-server-protocol` maps `JsonSchema` derive to empty proc-macros | `app-server-protocol/src/lib.rs:59-64`; `app-server-protocol-noop-macros/src/lib.rs:1-13` |
| codex | Precomputed exports are zstd blobs via `include_bytes!` | `app-server-protocol/src/precomputed_exports.rs:15-18` |
| codex | Tool-schema compact budget is 5,000 bytes | `tools/src/json_schema/compaction.rs:17` |
| codex | Sanitize → prune unused `$defs`/`definitions` → compact | `tools/src/json_schema.rs:67-75,109-113,283-293` |
| codex | Config and hooks JSON Schema documents declare draft-07 | `core/config.schema.json:2`; `hooks/schema/generated/pre-tool-use.command.input.schema.json:2` |
| codex | No `jsonschema` crate in that repo (sanitizer exists; no validator crate) | grep of `*.{toml,rs}` this pass |
| goose | Workspace `schemars` 1.0.2 | `Cargo.toml:56` |
| goose | `acp-schema.json` `$schema` is 2020-12; generate bin `generate-acp-schema`; CI job `schema-check` | `crates/goose/acp-schema.json:2`; `crates/goose/Cargo.toml:320-321`; `.github/workflows/ci.yml:370-394` |
| goose | Per-session `Arc<ToolSnapshot>`; normalized `input_schema` stored as `Arc` | `crates/goose/src/agents/tool_snapshot.rs:57-75,613-615` |
| goose | `jsonschema` 0.62: recipes `validator_for` then discard; `FinalOutputTool` keeps a `Validator` | `crates/goose/src/recipe/validate_recipe.rs:490-492`; `crates/oi-kit-agent/src/final_output.rs:38-56` |
| goose | `deny_unknown_fields`: two Rust sites found | `oi-kit-provider-types/.../catalog.rs:181`; `oi-kit-providers/src/openai.rs:122` |
| opencode | Catalog `effect` 4.1.0, `zod` 4.6.7; no `zod-to-json-schema` in any `package.json` | root `package.json:78,91` |
| opencode | `Schema.toJsonSchemaDocument` is the Effect emitter | `packages/ai/src/tool.ts:383` |
| opencode | `WeakMap` caches `compiledTools`, `inputJsonSchemas`, `outputJsonSchemas` | `packages/ai/src/tool.ts:279`; `packages/core/src/tool/runtime.ts:294-295` |
| opencode | Config decode `onExcessProperty: "ignore"`; tool emit and MCP decode `"error"` | `packages/core/src/config.ts:32`; `packages/ai/src/tool.ts:383`; `packages/core/src/mcp/client.ts:1487` |
| opencode | Empty-struct rewrite: Effect `{not:{type:"null"}}` → `{type:"object", properties:{}, additionalProperties:false}` | `packages/ai/src/tool.ts:358-367`; `packages/core/src/tool/runtime.ts:329-334` |
| kilocode | Catalog `effect` 4.0.0-beta.83, `zod` 4.6.6 | root `package.json:64,79` |
| kilocode | `WeakMap` caches Effect→zod walk and `Schema.toJsonSchemaDocument` | `packages/core/src/effect-zod.ts:16,63-68`; `packages/opencode/src/tool/json-schema.ts:6-21` |
| kilocode | `MAX_RENDER_DEPTH = 8` | `packages/codemode/src/tool-schema.ts:35,113` |
| kilocode | Config decode `onExcessProperty: "ignore"`; storage `"preserve"` | `packages/opencode/src/config/parse.ts:40-43`; `packages/opencode/src/storage/storage.ts:147` |
| pi | `@earendil-works/pi-schema` 1.12.0; no runtime `dependencies` key | `packages/schema/package.json:2-3` |
| pi | Drafts 2020-12 and 7; default 2020-12 | `packages/schema/src/types.ts:14-15`; `src/resolver.ts:38` |
| pi | `compile()` builds check closures once per call; intra-compile `Map<object, Check>` | `src/compiler.ts:1,83,100`; `src/validator.ts:14-27` |
| pi | Lazy diagnostics: built on first failure and kept | `src/validator.ts:46-52` |
| pi | zod 4.6.7 and TypeBox 1.3.27 are `devDependencies` only | `packages/schema/package.json:50-58` |
| pi | Closed-object builder emits `additionalProperties: false`; error text `unknown field` | `src/builders.ts:216-237`; `src/explain.ts:202` |
| pi | `unresolvedRefs?: "throw" \| "reject"` (default throw) | `src/types.ts:25-30` |
| pi | README (not re-run): 2,222/2,223 core tests; nested 410 ns valid | `packages/schema/README.md:7-8,230-234` |
| pi | `makeStrictJsonSchema` clones with `structuredClone` in `packages/ai`, not in pi-schema | `packages/ai/src/api/constrained-sampling.ts:131-136` |

### 6.2 First-pass claims this pass retracted

| Repo | Retracted claim | Verdict |
| :--- | :--- | :--- |
| codex | Most tool-parameter schemas are hand-written `json!({...})` | **FALSE.** Parameters are mostly `JsonSchema::object` / `::string` builders (`shell_spec.rs`, `view_image_spec.rs`). `json!` there is often the *output* schema |
| goose | Schemas are derived-from-types except trivial literals | **FALSE as a blanket.** Non-trivial hand-written tools: `platform_tools.rs:25-39`, `summon.rs:452-509` |
| goose | Normalizer ~9× shrink is measured | **UNPROVEN.** Comment only, `crates/oi-kit-agent/src/mcp/tool_schema_normalize.rs:19-20` |
| goose | Tool-call arguments validated with JSON Schema | **FALSE.** Platform tools `serde_json::from_value`. jsonschema is recipes + final-output only |
| opencode | `config.json` / theme generators have `--check` | **FALSE** for those scripts (`config-schema.ts:82-85` and `theme/script/schema.ts:29-42` always write). `--check` is on `packages/cli/script/schema.ts` |
| opencode | Moonshot sanitizer is its own file | **FALSE.** Function in `packages/ai/src/protocols/utils/tool-schema.ts` |
| opencode | A named test pins byte-stable tool-definition serialization | **UNPROVEN** this pass |
| kilocode | One committed schema artifact and CI `schema:check` | **FALSE as "one".** Several artifacts; no searched workflow runs `schema:check` |
| kilocode | `ModelToolSchemaCompatibility` includes openai | **FALSE.** Union is `gemini` \| `moonshot` (`packages/llm/src/schema/options.ts:166-170`). `openAI` is a separate projector |
| kilocode | Never-throw rendering and `{additionalProperties:true}` fallback are one mechanism | **PARTIAL.** Depth/try-catch returns `"unknown"` (`codemode/.../tool-schema.ts:30-33,198-208`); object fallback is another site |
| pi | WeakMap-cached validators *inside* `packages/schema` | **FALSE.** Repeat `compile(same)` is not memoized there. WeakMap caches live in callers (`packages/ai/src/utils/validation.ts:5-6`) |
| pi | TypeBox is the authoring surface | **FALSE.** Runtime authoring is local builders (`src/builders.ts`); TypeBox is accepted because it *is* JSON Schema |

### 6.3 What this does *not* decide for go-schemagen

Foreign practice that survived: identity-keyed caches, a sanitize/prune/budget pipeline (codex),
per-boundary unknown-key policy (opencode/kilocode), an empty-struct special case (opencode),
and a checked-in ACP schema artifact (goose, draft 2020-12). None of those overrides 0001 or 0005.
A MADR that "adds a normalizer because goose does" still needs a row in *this* module's table.

pi-schema is the closest analogue to a stdlib-only Go validator (no runtime deps, compile to
closures, draft 2020-12). That still does not put an interpreter in go-schemagen; see Q3.

## 7. Web research (quoted, fetched vs snippet)

The first pass fetched: Google OSS blog on google/jsonschema-go (2026-01), json-schema.org 2020-12
release notes, vearutop's Oct 2020 Go validator benchmark, easyjson README,
pkg.go.dev/encoding/json/v2. Snippet-only: invopop/jsonschema, santhosh-tekuri/jsonschema, draft
guides. One 404 (a reflection article). This revision did not re-fetch.

Usable as background, not as gates:

- Draft 2020-12 is the current published draft (`prefixItems`, `$defs`, `unevaluatedProperties`,
  `$dynamicRef`). This module already targets 2020-12 (`doc.go:4-5`, `load` comments).
- google/jsonschema-go's public story is build → `Resolve` → opaque `Resolved`, validate decoded
  `any` [fetched blog]. Compatible in shape with "compile once"; this engine emits Go `Validate`
  instead of interpreting schemas at run time (by design: 0001 S19 schema→Go).
- vearutop 2020: santhosh-tekuri ~15.3 µs vs xeipuuv ~27.5 µs geomean on an AJV suite [fetched,
  dated]. Absolute µs are historical.
- easyjson README claims 4–5× vs `encoding/json` on marshal [fetched]. That is an encode-path
  codegen claim, not a schema-validator claim.
- No 2024–2026 head-to-head of Go schema *validators* was found. A gate here would generate its
  own numbers under S43.

0005-MADR already refuses `unevaluatedProperties: false` until P4 (row F11). A MADR that "adopts
2020-12" as if that were open would ignore an accepted keyword table.

## 8. Candidate decisions

Each item is one architecturally significant choice. Do not fold them into a single MADR.
Recommended option first. None of these is ruled.

### Q1. What is the next record after 0005's open EH2 cases?

1. *Amend 0005 in place for OPEN-1 and OPEN-2, then finish EH2–EH6 (Recommended).* Cost: two dated
   row notes and a PLAN pass; no new identifier; matches X3/X4's "this record owns the engine
   hardening". Unblocks path confinement, load caps, importer generation, and the README fix.
2. *Open a new MADR for output-path collisions only, leave 0005 otherwise.* Cost: another pair;
   EH2 still blocked until it lands; splits C10 across two records.
3. *Leave OPEN-1/OPEN-2 and start unrelated work (P3, P5, JSTS, docs-only).* Cost: 0005 PLAN's
   stop rule is ignored; later path work will guess.

### Q2. Should the official JSON Schema Test Suite be a gate in this module?

1. *Vendor the suite as JSON fixtures under `testdata/`, report-only in CI until a subset is
   green, then fail on regressions of that subset (Recommended).* Cost: a new MADR (keyword
   coverage vs the policy table), a PLAN that maps suite cases onto KP rows and explicit skips
   (`$dynamicRef`, vocabularies, formats-as-assertion). Vendoring JSON is not a `require`.
2. *Keep fuzz + engine txtar + ACP parity as the only correctness oracles.* Cost: zero now; the
   single-oracle risk in §1.5 stays.
3. *Run the suite out of tree in a scratch clone, never vendor.* Cost: CI cannot see it; the gate
   is honour-system, like `parity` today.

### Q3. Is a schema-interpreting validator in scope, or is emitted `Validate` the only validator?

1. *Emitted `Validate` only, through v1 (Recommended, already decided by 0001 S33: "this record does not add a run-time validator to go-schemagen"; generate
   methods, do not interpret).* Cost: ad-hoc MCP/tool schemas still need the P5 reflector or a
   foreign library (S17/S33/S34 already allow that for schemas not known at build time).
2. *Add a stdlib-only interpreter (compile JSON Schema → closure/table, cache by identity) as a
   public API before v1.* Cost: a large MADR; overlaps P5/P6; correctness then almost requires Q2
   option 1.
3. *Interpreter as an internal helper for tests only.* Cost: still write it; no adopter API.

### Q4. Who is the canonical S43 host, and what is `<bench-host>`?

1. *One alias per role, written once: mutation host (Windows, S48) ≠ E1 host (macOS M1 Pro, EH0
   `M`) ≠ 0004 Linux profiles. Amend 0001 and 0005 so the placeholder is not reused (Recommended).*
   Cost: documentation-only MADR or a 0001/0005 amendment; EH5's `1.10 * M` stays on the EH0
   machine.
2. *Re-take every baseline on one named host and delete the others.* Cost: hours of S43 runs;
   0004's directional profiles become incomparable anyway.
3. *Leave the alias. Compare medians across hosts in prose.* Cost: the 0004 vs EH0 E1 confusion
   repeats.

### Q5. Must 0006's strict-decode probe be made reproducible in-tree?

1. *Commit a minimal probe (script + txtar + a recorded empty ACP diff hash) under `testdata/`
   (Recommended).* Cost: small PLAN on 0001/S54; makes the ruling auditable after scratch is wiped.
2. *Treat 0006 as historical testimony; P4 step 7 re-proves the empty ACP diff on the real
   implementation.* Cost: zero now; if P4's emit differs from the throwaway probe, S54's condition
   has to be re-judged.
3. *Re-run the probe in this session and attach logs to 0006 as a dated addendum, still not
   generating production code.* Cost: a scratch clone and a parity run; still not in git unless
   option 1 follows.

### Q6. Records presentation (0001/0005 length, line citations, index status)

1. *Do not open a MADR. Extend `check_records.py` under a 0002-sized record: ban `line N`
   citations without an HTML anchor; fail if `docs/README.md` status disagrees with PLAN
   frontmatter; X3 already covers README truth (Recommended if Q1 option 1 is chosen, so EH6
   lands the sentences).* Cost: one small MADR (process), a PLAN that changes the gate.
2. *Split 0001 into decision + `0001-history.md` now.* Cost: a large docs migration; high chance
   of breaking citations; no behaviour change.
3. *Leave the records as they are.* Cost: zero; D3–D6 continue.

## 9. What a MADR drafted from this report must cite

Minimum evidence set, so the PLAN's EH0-style re-ground has somewhere to point:

- `go.mod`, `README.md:6-7`, `doc.go:9-11`
- `load/load.go` `ParseSchema` and `UnmarshalJSON` (this revision's line numbers)
- `emit/file.go:291-310` and `:451-454`
- `output/check.go:390-418`
- `scripts/parity.py:45-59`, `testdata/sources.json`
- 0005-MADR B9, B10, B11, B12, X3, X4
- 0005-PLAN EH2 pass 1 OPEN-1 / OPEN-2 (commit that file first, or the MADR cites a dirty tree)
- 0001-MADR S19, S40, S43, S54
- 0003-MADR F42 amendment
- 0004 measured-baseline table, with the unit error named
- 0006 Evidence section (scratch)

## 10. What this revision did not do

- Did not re-run `go test ./...`, `-race`, plants, parity, mutate, or any benchmark.
- Did not treat the first-pass sibling "lessons" as facts (see §6).
- Did not re-fetch the web sources.
- Did not modify `0005-PLAN` beyond reading the uncommitted EH2 entry.
- Did not implement X3 (README/doc.go). That remains EH6 under an accepted record.

## Appendix: first-draft source quality

The first draft's delegated notes lived in session scratch (`/tmp/schemagen-assessment/*.md`) and
are not part of this repository. They remain useful as search maps. They are not evidence.
