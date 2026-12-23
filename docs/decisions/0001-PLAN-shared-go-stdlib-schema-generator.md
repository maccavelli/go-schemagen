---
status: "proposed"
date: 2026-12-22
associated-madr: "0001-MADR-shared-go-stdlib-schema-generator.md"
---
# Implement the shared Go-stdlib schema generator

Associated MADR: [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md)
(accepted 2026-12-22; 44 state-table rows, none open; amended 2026-12-22 for the Q1 to Q3 rulings).

## Goal

Build go-schemagen as the MADR decides: lift acp-go-sdk2's generator engine into public, stdlib-only packages,
with protocol tables as plug-ins. Add mcpgen's journaled publish, check and recover, and the `encoding/json/v2`
codec profile. Then add the one keyword policy, the reflector (build time and run time), the tool-schema output
profile and the benchmark gate. Every decided row is pinned by a named test that has been seen to fail on a plant.
The engine must also regenerate acp-go-sdk2's and go-mcp-lib's committed generated files byte-identically before
the owner tags `v0.1.0`.

## Scope

In scope, all inside this repository:

* the module, its gates, CI workflow, `LICENSE` and `NOTICE`;
* the packages of "Package layout" below, their tests, fuzz targets and the lifted mutation tester;
* test-only copies of the ACP and MCP plug-ins under `internal/parity/`, used to prove parity while the real
  plug-ins still live in their repositories;
* the committed benchmark corpus, baselines and the Python gate scripts under `scripts/`;
* records: this PLAN's execution record, and the parity REPORTs that row S40's tag check reads.

Out of scope:

* any change in another repository. Each adopter's change is its own MADR and PLAN in that repository
  (row S23; "Follow-on records in other repositories" below lists them). This PLAN reads other repositories only
  through scratch clones at pinned commits;
* magic-cli-remote's wiregen (row S16);
* schemas not known at build time (row S33);
* the `v1.0.0` tag. It comes after adoptions 1 and 2 (row S40), through a later amendment of this PLAN;
* E5, measured in mcp-server-duckduckgo's adoption record.

## Grounding Reference

Re-grounded read-only on 2026-12-22 at acp-go-sdk2 `10a80569eb84ead53cb28224408709919131dde5` and go-mcp-lib
`df4858a3ebb93255f9662ea3768df6f03934c011`. Both trees were clean. Every check below matched the MADR. Step P0.1
repeats it at the HEADs current when execution starts.

| MADR claim | Re-grounded |
| :--- | :--- |
| acp `cmd/generate` 17,152 / 11,362 Go lines, `testdata/` excluded | 17,152 / 11,362 |
| `main.go` line 39 `runWith(args []string, p *model.Protocol)` | line 39 |
| `cmd/generate/go.mod` has no `require` | none; `go 1.27.5`, no `toolchain` line |
| ACP-subject files: `protocol.go` 1,208, `acp.go` 421, `methods.go` 283, `model/gates.go` 738, `emit/gates.go` 341, `dispatch.go` 998, `dispatch_helpers.go` 132, `load/unstable.go` 175, `manifest.go` 504, `promote.go` 275, `emit/unstable.go` 205 | each exact |
| `internal/output/check.go` 550 lines; `output.Write` stages then renames | 550; `Check` line 70, `Write` line 40 |
| `TestKeywordRegistryMatchesLoader`, `FuzzBuild`, `FuzzExportedName`, `TestGeneratedFilesUpToDate` | `model/keywords_test.go:18`, `fuzz_test.go:24`, `model/model_test.go:189`, `main_test.go:46` |
| `integerFormats`, `numberFormats` in `model/keywords.go` | lines 93 and 97 |
| `PatchFields`, `NullRetained`, `KeyLessFallbacks` plug-in rules | `model/acp.go` lines 111, 133, 140 |
| `load.Definition` refuses other keywords in `UnmarshalJSON` | `load/load.go` lines 48 and 123 |
| `minLength` counted with `utf8.RuneCountInString` | emitted by `emit/types.go` line 1464 |
| No `func Benchmark` in either generator | none in either |
| acp-go-sdk2 is Apache-2.0 and its tree is LF | root `LICENSE` Apache 2.0; `.gitattributes` `* text=auto eol=lf` |
| mcpgen 6,623 / 6,652 Go lines | 6,623 / 6,652 |
| mcpgen 17 pinned keywords, lines 35–57; assertion-shaped refusals 165–180; unknown kept as annotation 216–222 | each exact |
| `internal/publish/engine.go` 551, `journal.go` 321 | each exact; `io.go` beside them |
| `check` refuses after an interrupted publication | `check.go` lines 34–39 |
| `recover --action inspect`, `complete` or `restore` | `cli.go` line 134 onward; `publish/engine.go` line 417 |
| go-mcp-lib `mcp/schema.go` line 50 `jsonschema.ForType` | line 50 |
| `internal/validation/validation.go` line 13, santhosh-tekuri v6.0.3 | line 13; `go.mod` v6.0.3; google/jsonschema-go v0.4.3; go-sdk v1.8.0 |
| go-mcp-lib has no root `LICENSE` | none; `.gitattributes` `* text=auto eol=lf` |
| go-llmprovider-sdk carries a licence for `NOTICE` | root `LICENSE` Apache 2.0, HEAD `1798f87` |

A probe made while planning, in a scratch module with Go 1.27.5: `go mod tidy` deletes a `toolchain go1.27.5` line
that equals the `go 1.27.5` line. Row S38's original wording asked for both lines, and every phase gates on
`go mod tidy -diff`. The owner ruled Q1 below (version gate), and the MADR's S38 is amended. acp-go-sdk2's own CI already
asserts that its two modules carry no `toolchain` line (`.github/workflows/ci.yml`, citing acp-go-sdk2's
`0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md` G6).

## Prerequisites

* The MADR is accepted (done), this PLAN is approved, and the owner says `proceed` or `do phase N`.
* Questions Q1 to Q3 are ruled (2026-12-22) and recorded as MADR amendments and row S44. No question is open.
* Before P3: go-mcp-lib's own record adds its Apache-2.0 `LICENSE` and is pushed (row S42). The P3 lift
  is pinned to that commit or a later one.
* Tools on every test host: Go 1.27.5 with `GOTOOLCHAIN=local`; golangci-lint v2.15.0 (the version acp-go-sdk2's
  CI pins); Python 3.12 or later, standard library only; Node for `npx --yes markdownlint-cli2@0.23.2`.
  Tools are run as commands (`go run golang.org/x/vuln/cmd/govulncheck@v1.9.0`, `go install` for golangci-lint),
  and never enter `go.mod`.
* Hosts: suite runs go through `~/.agents/skills/available-dev-hosts/scripts/run-on-host`, with `--no-wsl`
  (WSL is out of test rotation). The three-OS runs use `--need darwin`, `--need linux --no-wsl` and
  `--need windows --no-wsl`. Benchmark sets use one host, pinned as `--host <bench-host>`. The host alias is kept in
  the coordinator's ledger, never in this repository.
* Source clones: scratch clones under `<scratch>` of acp-go-sdk2, go-mcp-lib, go-llmprovider-sdk, gobble-cli,
  mcp-server-magictools and mcp-server-duckduckgo, each at the commit P0 records. They are read, never committed to.

## Owner questions, ruled 2026-12-22

Each question had three options, the recommended one first. All three are ruled; the chosen option is marked.

* **Q1, the toolchain pin (rows S10 and S38). Ruled: "Version gate (Recommended)".** `go mod tidy` removes
  `toolchain go1.27.5` when the go line is `go 1.27.5` (probe above), so S38's two lines and the tidy gate cannot both hold.
  1. *Pin through a gate rather than a `toolchain` line (chosen).* `go.mod` keeps `go 1.27.5`, every run
     sets `GOTOOLCHAIN=local`, and `scripts/check_module.py` fails when `go env GOVERSION` is not `go1.27.5`.
     acp-go-sdk2's CI does the same (its 0063-MADR G6). Cost: one MADR amendment to S38's wording, and a
     plant that runs the gate under another version.
  2. *`go 1.27.0` with `toolchain go1.27.5`.* Tidy keeps both lines. Cost: amends S10's floor, and the go line no
     longer states the version the bytes depend on.
  3. *Keep both lines and drop the tidy gate for `go.mod`.* Cost: a workaround. Any `go mod tidy` strips the
     line, and nothing then checks that `go.mod` is tidy.
* **Q2, tool names (found while mapping the limits table). Ruled: "Refuse outside ^[A-Za-z0-9_-]{1,64}$
  (Recommended)".** The MADR listed each provider's tool-name rule (O3, A3, G4, M1) but had no row that decided one.
  1. *Refuse at generation any name outside `^[A-Za-z0-9_-]{1,64}$`, the intersection of the default targets
     (chosen).* Cost: a new row S44 by amendment, and one boundary case.
  2. *Leave names to the adopter's MCP library.* Cost: a name with `.` or over 64 characters fails on OpenAI at
     request time.
  3. *Apply MCP's SHOULD only (1–128 characters, `.` allowed).* Cost: OpenAI and Anthropic reject `.`, and
     OpenAI rejects names over 64.
* **Q3, where E6 compares with google/jsonschema-go. Ruled: "Nested benchmark-only module (Recommended)".** The
  shared module may not require it (row S18). This repository's rules also forbid adding any dependency a MADR does not name.
  1. *A nested benchmark-only module in `bench/`, with its own `go.mod` requiring google/jsonschema-go v0.4.3 (the
     version go-mcp-lib pins), with its own tidy gate, outside the root module's graph (chosen).* Cost: a MADR
     amendment naming it as a benchmark-only dependency (done), and a second `go.mod` to gate.
  2. *Measure only go-schemagen's cold number here, and run the comparison in go-mcp-lib's adoption record,
     where jsonschema-go is already in the module graph.* Cost: S34's 10% target is first checked at adoption 2,
     after `v0.1.0` is tagged.
  3. *Generate the comparison module in `<scratch>` at run time from a committed template.* Cost: the dependency
     is fetched at run time and its version is pinned only in the template, which is a dependency in all but name.

## Package layout

These names fix the MADR's working names. Module path: `github.com/maccavelli/go-schemagen` (row S15).

| Package | Holds | Source |
| :--- | :--- | :--- |
| `load` | draft 2020-12 reading, `$ref` resolution and confinement, caps, keyword refusal with pointer and file | acp `internal/load`, less `unstable.go`, `manifest.go`, `promote.go` |
| `model` | the intermediate model, the keyword policy table, the `Plugin` value (today's `model.Protocol`, generalised) | acp `internal/model`, less `protocol.go`, `acp.go`, `methods.go`, `gates.go` |
| `codec` | the one definition of the `json-v1` and `json-v2` profiles, read by `emit` and `reflector` (row S36) | new |
| `emit` | Go emission through `go/ast`, both codec profiles, generated `Validate` | acp `internal/emit`, less `dispatch.go`, `dispatch_helpers.go`, `gates.go`, `unstable.go` |
| `output` | the `go/types` check before write, check mode (bytes and inventory), schema output profiles (row S37) | acp `internal/output/check.go`; mcpgen `check.go` |
| `output/publish` | journaled publish, `recover` | mcpgen `internal/publish` |
| `reflector` | Go type to schema at build time and run time, rule table, cache (the MADR's `reflect`, renamed so it does not shadow the standard library) | go-llmprovider-sdk `authcontract/internal/schemagen` as reference only |
| `toolschema` | the provider matrix, tool profiles, limits | new |
| `cli` | `generate`, `check`, `recover`, `inspect` subcommands an adopter's `main` calls with its plug-in | mcpgen `cli.go`, `commands.go`, `recovery.go`, `publication.go` |
| `enginetest` | engine test support, public so adopters' generator tests can use it | acp `internal/enginetest` |
| `internal/mutate`, `internal/util` | the mutation tester; helpers | acp, same names |
| `internal/parity/acp`, `internal/parity/mcp` | test-only plug-in copies at pinned commits, and the `paritygen` command `scripts/parity.py` builds | the ACP-subject files above; mcpgen's MCP profile packages |

The `internal/parity/` copies leave this module once adoptions 1 and 2 own their parity. That removal is an
amendment to this PLAN.

## Gates

Each phase runs the gates its section names. A heavy run goes through `run-on-host` and never shares a host with
another heavy run. A gate script reports every failure as a FAIL line naming its case.

| Gate | Command | Checks |
| :--- | :--- | :--- |
| G-fmt | `gofmt -l .` | prints nothing |
| G-vet | `go vet ./...` | exit 0 |
| G-lint | `golangci-lint run ./...` | exit 0 under the repository's `.golangci.yml` |
| G-tidy | `go mod tidy -diff`, and the same in `bench/` | exit 0, in the root module and in the nested `bench/` module |
| G-mod | `python3 scripts/check_module.py` | module path; `go 1.27.5` line with no `toolchain` line; the running Go (`go env GOVERSION` under `GOTOOLCHAIN=local`) is `go1.27.5` (the version gate, S38 as amended); no `require` and no `replace` in the root `go.mod`, so it fails if the root requires anything; `bench/go.mod` requires only `github.com/google/jsonschema-go` v0.4.3 and this module itself (through a local `replace` to `..`); `LICENSE` and `NOTICE` present, `NOTICE` naming each lifted source |
| G-test | `run-on-host --no-wsl -- go test -shuffle=on ./...` | exit 0 |
| G-race | `run-on-host --race --no-wsl -- go test -race -shuffle=on ./...` | exit 0; P3, P5 and any phase that adds goroutines |
| G-race50 | `run-on-host --race --need linux --no-wsl -- env GOMAXPROCS=2 go test -race -count=50 -run <new tests> ./<pkg>`, and again with `--need darwin` | each new goroutine or timer test, before its commit |
| G-v1 | `run-on-host --no-wsl -- env GOEXPERIMENT=nojsonv2 go test ./...` | from P3: the v1 profile does not lean on v2 |
| G-fuzz | `run-on-host --no-wsl -- go test -run '^$' -fuzz <target> -fuzztime 60s ./<pkg>` | each fuzz target the phase lifts or adds |
| G-mutate | `run-on-host --no-wsl -- go run ./internal/mutate <pkgs>` | surviving mutants no more than P0's count for the same packages |
| G-vuln | `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` | exit 0 |
| G-parity | `run-on-host --no-wsl -- python3 scripts/parity.py <acp or mcp> --clone <scratch>/<repo>` | row S38: bytes, inventory, no carriage return, toolchain |
| G-plants | `python3 scripts/plants.py --phase <Pn>` | every plant of the phase is caught in a scratch clone; an uncaught or stale plant is a FAIL line |
| G-sources | `python3 scripts/check_sources.py` | every source clone is clean and at its recorded commit (row S23) |
| G-ci | `python3 scripts/check_ci_steps.py` | every `make` target `ci.yml` runs is in `make ci-local`, and the reverse |
| G-records | `make check-records`, `make markdownlint` | exit 0 |
| G-ident | `python3 ~/.claude/skills/workspace-scaffolding/scripts/scan_identifiers.py .` | clean |
| G-3os | G-test and G-parity with `--need darwin`, `--need linux --no-wsl`, `--need windows --no-wsl`, one at a time | before any push and before the tag |
| G-bench | `python3 scripts/bench_gate.py` over a `-count=10` set from `--host <bench-host>` | row S43 |

From P1, `make ci-local` runs G-fmt to G-vuln, G-mod, G-ci and G-records in the order `ci.yml` runs them. That
gives "every CI step" one name.

## Row-to-test map

Every decided row maps to one named test and one plant. Plants run in a scratch clone through
`scripts/plants.py`, never in the working tree. Each plant is declared in `testdata/plants.json` (row, file, an
anchor that must occur once, the replacement, the command, the expected failure). Rows S16 and S33 are out of
scope, so they have no test. Rows S17 and S41 are pinned in adopter repositories, as the MADR's "Pinned by" column
says. They are carried by the follow-on records.

### State-table rows

| Row | Phase | Test | Plant (expected failure) |
| :--- | :--- | :--- | :--- |
| S1 | P4 | `load.TestUnknownKeywordRefused`, one case per refused keyword: error carries keyword, pointer, file | loader skips the unknown-keyword branch: every case fails |
| S2 | P2, P5 | `model.TestRefCycleIndirection`, `model.TestRefCycleNoIndirectionFails`, `reflector.TestRecursiveTypeRef` | cycle check returns nil: the no-indirection case fails |
| S3 | P2 | `model.TestUnionSignatures`: distinguishable, indistinguishable, plug-in rule | indistinguishable variants accepted: that case fails |
| S4 | P3, P5 | `emit.TestNullableV1Pointer`, `emit.TestNullableV2Field`, `reflector.TestPointerNullability`, `output.TestSchemagenProfileXNullable` | a pointer without `omitempty` reflected as optional: the reflector case fails |
| S5 | P2 | `model.TestEnumClosedByDefault`, `model.TestOpenEnumMarked` | enums open by default: the closed case fails |
| S6 | P4 | `load.TestExtensionRegistry`: unregistered `x-*` fails, registered passes, plug-in registration | registry accepts any `x-` prefix: the unregistered case fails |
| S7 | P5 | `reflector.TestUnmappedTagFails`, one case per unmapped form | unknown options ignored: every case fails |
| S8 | P3 | `output.TestCheckDetectsDrift`: one generated byte edited, one file added, one removed | compare reports equal on a size match: the byte case fails |
| S9 | P3 | `publish` journal tests lifted, `output/publish.TestCrashInjectionPerStep`, `cli.TestGenerateRefusesIncompleteJournal` | `generate` skips the journal read: the refusal case fails |
| S10 | P2 | `output.TestCheckAtTargetGoLine`: target `go.mod` older than an API the output uses | check ignores the target go line: the case fails |
| S11 | P2 | `TestGoldenDeterministic` (G-3os before each push and tag) | emit writes a map in iteration order: the golden fails |
| S12 | P4 | `load.TestPatternCompiledRE2`: package-level compiled expression; gobble's and HFSC's patterns match | `Validate` skips the pattern: the mismatch case fails |
| S13 | P4 | `emit.TestLengthCodePoints`: multi-byte input at each bound of both keywords | `len` in place of `utf8.RuneCountInString`: the multi-byte case fails |
| S14 | P4 | `model.TestIfThenOneShape`: HFSC's `length` 0 requires `eof`; one refusal per other shape and for `else` | `else` accepted: its refusal case fails |
| S15 | P1 | `scripts/test_check_module.py` module-path case | module path altered in the copy: G-mod fails |
| S16 | none | out of scope (wiregen) | none |
| S17 | follow-on | each adoption record | none here |
| S18 | P1 | `scripts/test_check_module.py` no-`require` case for the root `go.mod`, and `bench/go.mod` allowed only its one named requirement | a `require` line added to the root `go.mod`: G-mod fails; a second requirement in `bench/go.mod`: G-mod fails |
| S19 | P5 | `model.TestPolicyBothDirections`: loader, reflector and table agree | reflector emits a refused keyword: the test fails |
| S20 | P5 | `reflector.TestInexpressibleKinds`: channel, function, complex, interface without a rule | channels allowed: that case fails |
| S21 | P2 | `model.TestBooleanSchema`, acp's cases lifted | `false` read as permissive: the case fails |
| S22 | P2, P3 | `scripts/test_parity.py`: any difference exits non-zero and lists every differing file | one golden byte changed: exit 1 naming the file |
| S23 | every phase | `scripts/test_check_sources.py` | a scratch source clone dirtied: G-sources fails |
| S24 | P6 | `toolschema.TestProfileByTargetSet`: default intersection and a declared OA-S plus xAI profile | default profile hand-coded with one extra keyword: the intersection case fails |
| S25 | P6 | `toolschema.TestOutsideProfileRefused`: `minimum`, `maximum`, `pattern`, `default`, `maxItems`, `x-*`, each with the four named parts; each again marked handler-only | the keyword dropped silently: the refusal case fails |
| S26 | P6 | `toolschema.TestProviderLimits`: each O1 number at and one past; per-server 20/21 tools, 24/25 optional, 16/17 union | one limit constant raised by one: its over-limit case passes and the test fails |
| S27 | P6 | `toolschema.TestCorpusClosedObjects` | one nested object left open: the corpus test fails |
| S28 | P6 | `toolschema.TestNullableForms`: scalar, object, `enum`, `const`; `nullable` in a rule refused | `nullable: true` emitted: the test fails |
| S29 | P6 | `toolschema.TestDescriptionRule` (empty, whitespace, 100,000 code points), `cli.TestCheckReportsSizes` | whitespace accepted: that case fails |
| S30 | P6 | `toolschema.TestCorpusPerTarget` | a corpus schema given `oneOf`; and a refused matrix cell flipped: each fails |
| S31 | P6 | `toolschema.TestGMGNotATarget` | GM-G added to the target list: the test fails |
| S32 | P4 | `model.TestRestrictedNot`, `model.TestRestrictedPropertyNames`, `emit.TestValidateNotAndKeys` over HFSC's 7 and 6 files | the `not` check weakened: the `".."` case fails |
| S33 | none | out of scope; gated in adoption records | none |
| S34 | P5 | `reflector.TestCacheOneReflection` (100 goroutines, G-race50), `reflector.TestWarmZeroAlloc` | cache removed: the one-reflection test fails |
| S35 | P5 | `reflector.TestFormsRoundTrip`, rows RF01–RF15 below | `[]byte` emitted as a plain string: its round trip fails |
| S36 | P5 | `reflector.TestTagOptionsPerProfile` (rows RT01–RT06), `codec.TestOneProfileDefinition` | v1 accepts `inline`: its refusal case fails |
| S37 | P5 | `output.TestSchemaProfilesRegenerate`: HFSC's 23 files, gobble's `settings.schema.json`, go-llmprovider-sdk's `authcontract.schema.json` | HTML escaping flipped: the HFSC compare fails on `&` |
| S38 | P1, P2, P3 | `scripts/test_check_module.py` version-gate case (P1); `scripts/parity.py` with `scripts/test_parity.py` | the version gate run under another Go version (fake `go` reporting another `GOVERSION`); a generated file made CRLF; one byte changed: each fails |
| S39 | P4 | `load.TestPatternAllowList`: one accept case per entry, one refusal per construct, with offset | `\s` moved to the list, and `\d` moved off it: each fails |
| S40 | P7 | `scripts/test_check_tag.py`, `scripts/test_check_pin.py` | `v1.0.0` without both parity REPORTs; a `replace` added: each refused |
| S41 | follow-on | acp-go-sdk2 adoption record | none here |
| S42 | P1 | `scripts/test_check_module.py` licence cases | one `NOTICE` entry deleted: G-mod fails |
| S43 | P4, P7 | `load.TestCaps` (each cap, at and one past, lower-only overrides), `load.TestRefConfinement` (`../x.json`, absolute, symlink out, symlink in), `emit.TestValidateRecursionCap` (65 deep), `scripts/test_bench_gate.py` | symlink check dropped; a corpus digest changed; a baseline entry deleted; two noisy sets: each fails |
| S44 | P6 | `toolschema.TestToolNameRule`: 64 characters passes; 65, `.`, `:`, a space, empty and a non-ASCII name each fail naming the tool; a declared profile does not widen it | pattern widened to `{1,128}`: the 65-character case fails |

### Keyword-policy rows

Pinned by `model.TestKeywordPolicy/<row>` (P4). For its policy, each subtest checks the loader's treatment (generated
type and `Validate`, annotation carried and never checked, or refusal with pointer and file) and the reflector's
emission. Each row's plant moves that row's entry in `model/keywords.go` to another policy, and its subtest fails.

| Row | Keyword | Policy |
| :--- | :--- | :--- |
| KP01 | `$schema` | supported; non-2020-12 refused |
| KP02 | `$id` | annotated |
| KP03 | `$defs` | supported |
| KP04 | `$ref` | supported; remote refused |
| KP05 | `$vocabulary` | supported; unknown required vocabulary refused |
| KP06 | `$comment` | annotated |
| KP07 | `$anchor`, `$dynamicRef`, `$dynamicAnchor` | refused |
| KP08 | `allOf` | supported |
| KP09 | `anyOf`, `oneOf` | supported |
| KP10 | `not` | restricted (S32) |
| KP11 | `if`, `then` | restricted (S14) |
| KP12 | `else` | refused |
| KP13 | `properties`, `required` | supported |
| KP14 | `additionalProperties` | supported |
| KP15 | `items` | supported |
| KP16 | `prefixItems`, `contains`, `minContains`, `maxContains`, `uniqueItems` | refused |
| KP17 | `propertyNames` | restricted (S32) |
| KP18 | `patternProperties`, `dependentSchemas`, `dependentRequired` | refused |
| KP19 | `unevaluatedProperties` | restricted to union variants |
| KP20 | `unevaluatedItems` | refused |
| KP21 | `type` | supported |
| KP22 | `enum`, `const` | supported |
| KP23 | `minimum`, `maximum` | supported; number token kept |
| KP24 | `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` | refused |
| KP25 | `minLength`, `maxLength` | supported (S13) |
| KP26 | `pattern` | restricted (S12, S39) |
| KP27 | `minItems`, `maxItems` | supported, any bound |
| KP28 | `minProperties`, `maxProperties` | supported |
| KP29 | `title` | annotated |
| KP30 | `description` | annotated |
| KP31 | `default` | supported |
| KP32 | `deprecated` | annotated |
| KP33 | `readOnly`, `writeOnly`, `examples` | annotated |
| KP34 | `format` | supported on integer and number, annotated on string |
| KP35 | `contentEncoding`, `contentMediaType` | annotated |
| KP36 | `contentSchema` | refused |
| KP37 | `discriminator` | supported |
| KP38 | `x-*` | refused unless registered (S6) |

### Reflector form and tag-option rows

Pinned by `reflector.TestFormsRoundTrip/<row>/<profile>` and `reflector.TestTagOptionsPerProfile/<row>/<profile>`
(P5). Each case encodes a sample with the profile's codec and checks it with the generated `Validate`. Each row's plant
changes that row's outcome in the copy, and its case fails.

| Row | Form or option |
| :--- | :--- |
| RF01 | embedded struct, v2 `inline`, embedded pointer, tagged embedded struct |
| RF02 | `map[string]T` and named string keys |
| RF03 | integer-kind keys, signed and unsigned patterns |
| RF04 | `TextMarshaler` keys |
| RF05 | any other key kind: fails with `Type.Field` and kind |
| RF06 | `map[string]any`, and any other `any` failing |
| RF07 | `[]byte`, and other byte arrays failing without a rule |
| RF08 | `TextMarshaler` value |
| RF09 | custom JSON marshaler: fails without a rule; the rule's schema with one |
| RF10 | `json.Number` |
| RF11 | `time.Time` |
| RF12 | `time.Duration`, per profile and with `format:nano` |
| RF13 | unsigned integer kinds |
| RF14 | signed integer kinds and floats |
| RF15 | instantiated generics, `$defs` name mangling, collision failing, v2 `Field[T]` |
| RT01 | name, `omitempty`, `omitzero`, `-` |
| RT02 | `string` on integer kinds and `bool`; other kinds failing |
| RT03 | `inline`: v1 fails, v2 supported |
| RT04 | `case:ignore`, `case:strict`: v1 fails, v2 schema unchanged |
| RT05 | `format:` values: v1 fails, v2 per value, others failing |
| RT06 | `unknown` and every other option fail |

### Tool-profile rows

Pinned by `toolschema.TestMatrixRow/<row>` (P6). Each case checks the row's cell for every target column against a
synthetic schema, and the default profile's outcome. Each row's plant flips that row's Profile cell in
`toolschema/matrix.go`, and its case fails.

| Row | Keyword | Default profile |
| :--- | :--- | :--- |
| TP01 | root `type: "object"` | required |
| TP02 | root `anyOf`, `oneOf`, `allOf` | refused |
| TP03 | `properties`, `required` | supported |
| TP04 | `additionalProperties: false` | on every object (S27) |
| TP05 | `additionalProperties` true or a schema | refused |
| TP06 | `anyOf` below the root | supported, no sibling `type` or `properties` |
| TP07 | `oneOf` | refused |
| TP08 | `allOf` | refused |
| TP09 | `not` | refused |
| TP10 | `if`, `then`, `else` | refused |
| TP11 | `$defs`, local `$ref` | supported, local only |
| TP12 | recursive `$ref` | refused |
| TP13 | `enum` | string, number or boolean values |
| TP14 | `const` | written as a one-value `enum` |
| TP15 | `type` list with `"null"` | row S28 |
| TP16 | OpenAPI `nullable` | refused |
| TP17 | `pattern` | refused (S25) |
| TP18 | `format` | `date-time`, `date`, `time` only |
| TP19 | `minimum`, `maximum` | refused (S25) |
| TP20 | `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` | refused |
| TP21 | `minLength`, `maxLength` | supported; `Validate` enforces |
| TP22 | `minItems`, `maxItems` | `minItems` 0 or 1; `maxItems` refused |
| TP23 | `default` | refused (S25) |
| TP24 | `description` | supported |
| TP25 | `title` | not emitted |
| TP26 | `x-*` | refused; `x-mcp-header` only in a declared profile |
| TP27 | `$schema` | not emitted |
| TL1 | nesting depth | S26 test |
| TL2 | size of one schema | S26 test |
| TL3 | per-request totals | S26 test |
| TL4 | tool name | S44 test |
| TL5 | tool description | S29 test |

### Benchmarks

| ID | Phase | Benchmark | Gate |
| :--- | :--- | :--- | :--- |
| E1 | P2 baseline, P7 gate | `BenchmarkRegenerateACP`, `BenchmarkRegenerateMCP` (P3) | median at most 10% over the lifted baseline; byte-identical |
| E2 | P2 baseline, P7 gate | `BenchmarkGeneratePerDefinition` | recorded; regression over 10% fails |
| E3 | P4 baseline, P7 gate | `BenchmarkValidate` over valid and invalid corpus values | zero allocations on a valid value, or a recorded gap the owner rules on |
| E4 | P3 baseline, P7 gate | `BenchmarkDecodeVsEncodingJSON` | recorded |
| E5 | follow-on | mcp-server-duckduckgo `tools/list` | adoption 3 |
| E6 | P5 baseline, P7 gate | `BenchmarkReflectCold`, in the nested `bench/` module (Q3), against google/jsonschema-go v0.4.3 `ForType` on the same types | at most 10% slower than jsonschema-go, no more allocations |
| E7 | P5 baseline, P7 gate | `BenchmarkReflectWarm` | zero allocations, or a recorded gap the owner rules on |
| E8 | P5 baseline, P7 gate | `BenchmarkReflectContended` at 1, 2 and `GOMAXPROCS` | recorded; one reflection per type |

## Phase P0: re-ground and read-only baseline

Read-only. Nothing is committed except this PLAN's execution record.

**Rows:** S23 (the source commits that "unchanged" is measured against), S43 (corpus digests).

1. Clone acp-go-sdk2, go-mcp-lib, go-llmprovider-sdk, gobble-cli, mcp-server-magictools and
   mcp-server-duckduckgo into `<scratch>`, and record each HEAD.
2. Re-ground every line the MADR cites against those HEADs, as the "Grounding Reference" table does. Record each
   row as matching or as the new value. A changed fact is a deviation for the owner before P1.
3. Inventory the keywords used by acp-go-sdk2's `schema/` and go-mcp-lib's `protocol/schema.json` against the
   keyword-policy rows. A keyword the policy refuses or does not list is a deviation for the owner before P3
   (row S1: it is added by amendment).
4. List the files each parity run must reproduce: acp-go-sdk2's six generated files and go-mcp-lib's `protocol/`
   inventory. Confirm both repositories' `.gitattributes` keep them LF (row S38).
5. Compute SHA-256 digests of the corpus candidates: acp-go-sdk2's five schema files, go-mcp-lib's
   `protocol/schema.json`, HFSC's 23 `schema/*.json`, gobble's `settings.schema.json`, go-llmprovider-sdk's
   `authcontract.schema.json`, and the E3 value sets. They become `testdata/bench/manifest.json` in P2.
6. Baseline: in the acp-go-sdk2 clone, build the generator and run `generate -schema schema -out .` 10 times on
   `--host <bench-host>` through `run-on-host`. Record the median wall time, the spread, peak memory and
   `git status --porcelain` after each run. Do the same for `mcpgen generate` in the go-mcp-lib clone.
7. Run acp-go-sdk2's mutation tester over the packages P2 lifts, through `run-on-host` in the clone, and record the
   surviving-mutant count per package. G-mutate compares with it.

**Tests and plants:** none; P0 writes no code.
**Gates:** G-records and G-ident on the execution-record edit; `git status --porcelain` empty in every clone.
**Exit:** every cited line re-grounded, both inventories and digests recorded, baselines recorded, no deviation
open.
**Docs:** the execution record only.

## Phase P1: module bootstrap

**Files:** `go.mod` (`module github.com/maccavelli/go-schemagen`, `go 1.27.5`, no `toolchain` line, no
`require`); `LICENSE` (Apache-2.0, the text of acp-go-sdk2's `LICENSE`); `NOTICE` (go-schemagen, then
acp-go-sdk2, go-mcp-lib and go-llmprovider-sdk); `doc.go` (module overview); `.golangci.yml` (acp-go-sdk2's at the
P0 commit, `version: "2"`); `.github/workflows/ci.yml`; `Makefile` targets `test`, `race`, `lint`, `vet`,
`fmt-check`, `tidy-check`, `module-check`, `vuln`, `plants`, `parity`, `bench-gate`, `ci-local`, `pre-add-check`;
`scripts/check_module.py`, `scripts/plants.py`, `scripts/check_sources.py`, `scripts/check_ci_steps.py` with a
`scripts/test_*.py` beside each; `testdata/plants.json`.

**Rows:** S15, S18, S38 (the version gate), S42, S23 (`check_sources.py`), and S10's go line.

1. Write `go.mod` and `doc.go`, then run G-tidy.
2. Write `LICENSE`, `NOTICE` and `scripts/check_module.py`. The script is the S38 version gate: it fails unless
   `go env GOVERSION` under `GOTOOLCHAIN=local` is `go1.27.5`, and fails on any `toolchain` line (`go mod tidy`
   would delete one that equals the go line). It also fails when the root `go.mod` has any `require` or `replace`,
   and, once `bench/` exists (P5), when `bench/go.mod` requires anything but `github.com/google/jsonschema-go` v0.4.3 and this module (local `replace` to `..`).
3. Write `scripts/plants.py`. It clones HEAD into `<scratch>`, applies each plant of a phase to a fresh copy,
   asserts its anchor occurs once, runs the command, and prints `CAUGHT` or a FAIL line. Its own test includes a
   plant that no test catches, and expects the FAIL line.
4. Write `scripts/check_sources.py`. It reads the clone list and commits recorded in P0.
5. Write `ci.yml` on `ubuntu-24.04`, `macos-15` and `windows-2025`, with Go 1.27.5 and `GOTOOLCHAIN=local`. Steps:
   the toolchain check, `make module-check`, `make test`, `make race` (Linux and Windows), `make vuln`,
   `make fmt-check vet tidy-check lint`, `make check-records markdownlint`. Pin actions by commit, as acp-go-sdk2
   does. CI runs only when the owner pushes; the gates run locally first.
6. Write `scripts/check_ci_steps.py` and the `ci-local` target.

**Tests:** `scripts/test_check_module.py`, `scripts/test_plants.py`, `scripts/test_check_sources.py`,
`scripts/test_check_ci_steps.py`.
**Plants:** a `require` line in the root `go.mod`; an altered module path; a deleted `NOTICE` entry; a missing
`LICENSE`; the version gate run under another Go version (a stub `go` reporting `go1.27.4`); a `toolchain` line
added; a `ci.yml` target missing from `ci-local`. Each must fail its gate.
**Gates:** G-fmt, G-vet, G-lint, G-tidy, G-mod, G-test, G-ci, G-plants, G-records, G-ident, G-sources.
**Exit:** no blocker; S15, S18, S38's version gate and S42 tested; every P1 plant caught.
**Docs:** `README.md` (what the module is, licence); `docs/architecture.md` (tree, gates, CI now present);
`docs/README.md` "I want to…" rows for the gates.

## Phase P2: lift acp-go-sdk2's engine, ACP as a plug-in, byte-identical parity

**Files:** the packages `load`, `model`, `emit`, `output`, `enginetest`, `internal/mutate`, `internal/util`,
`internal/parity/acp`, `internal/parity/cmd/paritygen`; `scripts/parity.py` and its test; `testdata/bench/`
(acp-go-sdk2's schema files, `manifest.json`); the acp-go-sdk2 golden files under `internal/parity/acp/testdata/`.

**Rows:** S2 (schema side), S3, S5, S10, S11, S21, S22, S38 (acp side); E1 and E2 baselines.

1. Copy `cmd/generate` at the P0 commit into `internal/parity/acpgen/`, verbatim except import paths. Keep every
   upstream copyright header. Commit it, and show that it regenerates acp-go-sdk2 byte-identically (G-parity).
2. Add `BenchmarkRegenerateACP` and `BenchmarkGeneratePerDefinition` against that verbatim copy. Record their
   baselines on `--host <bench-host>` (10 runs, median, spread) before any engine change.
3. Split: engine files move to the public packages, and the ACP-subject files (Grounding Reference) move to
   `internal/parity/acp`. `model.Protocol` becomes `model.Plugin`: the rule tables (`PatchFields`,
   `NullRetained`, `KeyLessFallbacks`, open-enum rules, registered `x-*`), plus hooks for extra load passes
   (the unstable lifecycle) and extra emitted declarations or files (dispatch, gates). Record the final interface
   in the execution record. It may change before `v1.0.0` (row S40).
4. Lift the tests with their packages, the fuzz targets `FuzzBuild` and `FuzzExportedName`, and `internal/mutate`.
5. Write `scripts/parity.py`. It builds `paritygen`, regenerates into the scratch clone, and compares bytes and
   inventory on `/` paths. It fails on any carriage return and on a toolchain other than the pin. It lists every
   differing file and exits non-zero. A difference stops the phase under row S22. The toolchain check there is
   the same version gate as `check_module.py` (running Go is `go1.27.5`).
6. Delete `internal/parity/acpgen/` once parity holds through the public packages, and E1 is within 10% of step
   2's baseline.

**Tests:** the S-row tests for this phase in the map; the lifted acp tests, `TestGoldenDeterministic`,
`scripts/test_parity.py`.
**Plants:** those mapped to S2, S3, S5, S10, S11, S21, S22 and S38.
**Gates:** G-fmt, G-vet, G-lint, G-tidy, G-mod, G-test, G-fuzz (both targets), G-mutate, G-vuln, G-parity (acp),
G-plants, G-sources, G-records, G-ident.
**Exit:** no blocker; parity holds through the public packages; every phase row tested; every plant caught;
surviving mutants at most P0's count; E1 within 10%.
**Docs:** package `doc.go` for each public package; `docs/architecture.md` (packages, plug-in seam, parity
harness); `NOTICE` checked against the files lifted.

## Phase P3: journaled publish, check, recover, and the json/v2 codec profile

**Entry:** go-mcp-lib's `LICENSE` record is pushed. The go-mcp-lib clone moves to that commit or a later one, and
mcpgen's cited lines are re-grounded there.

**Files:** `output/publish` (from mcpgen `internal/publish`: `engine.go`, `journal.go`, `io.go` and their tests);
`output` check mode; `cli`; `codec`; the `json-v2` profile in `emit`; `internal/parity/mcp`; go-mcp-lib goldens.

**Rows:** S4 (emit side), S8, S9, S22 and S38 (mcp side); E1 for go-mcp-lib, E4 baseline.

1. Lift `internal/publish` into `output/publish`, with upstream headers. Replace acp's stage-then-rename
   `output.Write` with the journaled publish (row S9). acp parity must still hold.
2. Lift `check.go`, `recovery.go`, `publication.go` and the `recover` and `inspect` commands into `cli`.
   `generate` refuses while a journal is incomplete.
3. Write `codec` with the `json-v1` and `json-v2` profiles. Add `json-v2` emission to `emit` through `go/ast`:
   `encoding/json/v2`, `jsontext`, `Field[T]`. mcpgen's `emit` is a reference only and is not copied (MADR
   "Module layout").
4. Inventory which mcpgen packages `generate` needs to produce `protocol/`. Copy them into `internal/parity/mcp`
   as the test-only MCP plug-in: `profile`, `sdkmap`, `ownership`, `emit/artifacts.go`, and any others the
   inventory names. Nothing from that list enters an engine package.
5. Run G-parity for go-mcp-lib's `protocol/` inventory, and `check` against the clone.
6. Add `BenchmarkRegenerateMCP` and `BenchmarkDecodeVsEncodingJSON`, and record their baselines.

**Tests:** S4, S8, S9 tests in the map; mcpgen's lifted journal tests; crash injection at each step (`staged`,
`after-replace`, `cleanup`).
**Plants:** those mapped to S4 (emit), S8, S9, S22 and S38.
**Gates:** P2's gates, plus G-race (the publish engine), G-v1, and G-parity for both acp and mcp.
**Exit:** no blocker; both parity runs hold; every phase row tested; every plant caught.
**Docs:** `docs/architecture.md` (publish, journal, recover, codec profiles); a guide `docs/guides/adopter-main.md`
showing an adopter's `main` calling `cli` with its plug-in.

## Phase P4: one keyword policy, restricted forms, RE2 allow-list, lengths, if/then, caps

**Files:** `model/keywords.go` (the KP01–KP38 table); `load` (refusals, `$vocabulary`, `$ref` confinement,
caps with lower-only overrides, the pattern allow-list scanner); `emit` (`Validate` for `pattern`, code-point
lengths, `not` sets, `propertyNames`, `if`/`then`, `minItems`/`maxItems` any bound, `minProperties`/
`maxProperties`, the recursion cap of 64); HFSC fixture schemas under `load/testdata/hfsc/` at the P0 commit.

**Rows:** S1, S6, S12, S13, S14, S32, S39, S43 (caps and confinement), KP01–KP38; E3 baseline.

1. Write the policy table, and make the loader read only it. Replace `TestKeywordRegistryMatchesLoader` with
   `model.TestKeywordPolicy`.
2. Write the allow-list scanner. It parses the pattern text with the ECMA-262 `u` reading, reports the construct
   and its offset, and then requires `regexp.Compile` to succeed.
3. Write the restricted `not`, `propertyNames`, `unevaluatedProperties` and `if`/`then` forms, and their
   `Validate` code.
4. Write the caps (16 MiB per file, 64 MiB per run, nesting 128, 10,000 `enum` values, 4,096 bytes per pattern,
   `$ref` chain 64) and the confinement checks (absolute path, `..` past the root after cleaning, symlink target
   outside the root).
5. Re-run both parity runs. A changed byte is a deviation (row S22).
6. Add `BenchmarkValidate`, and record its baseline. If a valid value allocates, record the gap as a deviation
   for the owner (E3).

**Tests:** the S-row and KP-row tests mapped to P4.
**Plants:** those mapped to S1, S6, S12, S13, S14, S32, S39, S43 (caps and confinement) and KP01–KP38.
**Gates:** P3's gates, with G-fuzz over `FuzzBuild` and a new `FuzzPatternAllowList`, and G-mutate over `load`,
`model` and `emit`.
**Exit:** no blocker; parity holds; every phase row tested; every plant caught.
**Docs:** `docs/architecture.md` (the keyword policy, caps); `docs/guides/keyword-policy.md`, pointing at the
MADR table rather than restating it.

## Phase P5: the reflector at build time and at run time

**Files:** `reflector` (`For[T]`, `ForType`, the build-time package reader over `go/ast`, the rule table, the
cache); `output` schema profiles (HFSC, gobble, schemagen); transcribed adopter types and their committed schema
files under `reflector/testdata/adopters/`, with digests in the manifest; the E6 to E8 corpus; the nested benchmark-only module
`bench/` (`bench/go.mod`, requiring `github.com/google/jsonschema-go` v0.4.3, holding the E6 comparison only).

**Rows:** S2 (reflector side), S4 (reflector side), S7, S19, S20, S34, S35, S36, S37, RF01–RF15, RT01–RT06; E6 to E8
baselines.

1. Write the rule table, keyed by type and field. It holds constraints, a handler-only mark (used in P6) and
   schemas for custom codecs.
2. Write the forms and tag options per profile, reading `codec`. Each case round-trips through the generated
   `Validate`.
3. Write the run-time cache: keyed by `reflect.Type` and options, immutable values, no exclusive lock on a hit,
   never evicted.
4. Write the build-time reader: enum constants and doc comments through `go/ast`.
5. Write the three output profiles. Regenerate the transcribed HFSC, gobble and authcontract types, and compare
   with the copied files byte for byte. The adopters' own parity runs remain the authority (adoptions 4 to 6).
6. Add E6 to E8 and record their baselines. E6's `BenchmarkReflectCold` lives in `bench/`, which reaches the root
   module through a local `replace` to `..` in `bench/go.mod` only (the root `go.mod` never changes). If a warm call
   allocates, record the gap as a deviation for the owner (E7).

**Tests:** the S-row, RF-row and RT-row tests mapped to P5; `model.TestPolicyBothDirections`.
**Plants:** those mapped to S2 (reflector), S4 (reflector), S7, S19, S20, S34, S35, S36, S37, RF01–RF15 and
RT01–RT06.
**Gates:** P4's gates, plus G-race50 for `TestCacheOneReflection` and every other new concurrent test, on Linux
and macOS. G-tidy and G-mod now also cover `bench/`; G-mod's root-requires-nothing check fails if the root `go.mod`
gains a `require` from the benchmark work.
**Exit:** no blocker; every phase row tested; every plant caught; the cache test clean under `-race -count=50`.
**Docs:** `docs/architecture.md` (reflector, cache, output profiles); `docs/guides/reflector.md` (rule table, codec
profiles, run-time use).

## Phase P6: the tool-schema output profile

P6a, the matrix and the checker, can start once P4 lands. P6b, the corpus through the reflector, waits for P5.

**Files:** `toolschema` (`matrix.go` with TP01–TP27 by target; the default profile computed as the intersection;
declared profiles; limits; nullable forms; closing objects; description rule); the `check` size report in `cli`;
the golden corpus under `toolschema/testdata/corpus/` (mcp-server-duckduckgo's search tools and gobble's subagent
tool, transcribed at the P0 commits, plus synthetic cases).

**Rows:** S24 to S31, S44, TP01–TP27, TL1–TL5.

1. Write the matrix from the MADR's table. Mark unknown cells as not accepted. Compute the default profile;
   never write it by hand.
2. Write the refusal error: tool, pointer, keyword, and the targets that reject or omit it. Write the handler-only
   path: `Validate` enforces the constraint, and the published schema omits it.
3. Write the limits and the per-server totals for tools marked strict, for Claude 5.5 and earlier or for later
   models.
4. Write the closing pass, the nullable forms, the description rule, the tool-name rule (row S44:
   `^[A-Za-z0-9_-]{1,64}$`, refused at generation naming the tool) and the size report.
5. Build the golden corpus, and validate it against each target column.

**Tests:** the S-row, TP-row and TL-row tests mapped to P6.
**Plants:** those mapped to S24 to S31, S44 and TP01–TP27.
**Gates:** P5's gates, less G-race50 unless P6 adds concurrency.
**Exit:** no blocker; every phase row tested (S44 included); every plant caught.
**Docs:** `docs/guides/tool-profiles.md` (declaring targets, handler-only marks); `docs/architecture.md`.

## Phase P7: benchmark gate, three-OS proof, release tooling, then the owner's tag

**Files:** `scripts/bench_gate.py` and its test; `testdata/bench/baseline.json` (keyed by an opaque host label
and `GOOS`/`GOARCH`, never a host name); `scripts/check_tag.py`, `scripts/check_pin.py` and their tests;
`CHANGELOG.md`.

**Rows:** S40, S43 (benchmark rule), S11 and S38 on three operating systems; E1–E4 and E6–E8 gated.

0. E6 is gated through the nested `bench/` module: `bench_gate.py` reads its `-count=10` set from
   `go test -bench` run inside `bench/`, and G-tidy and G-mod have passed there first.
1. Write `bench_gate.py`. It first checks the manifest digests, then reads a `-count=10` set and takes the median
   per benchmark. When the spread, (maximum minus minimum) over the median, is above 10%, it reruns once; a second
   noisy set fails as unmeasurable. It fails on a median more than 10% over the baseline, and on a missing
   baseline entry for any target, including *recorded* targets.
2. Commit the baselines measured on `--host <bench-host>`. Run the gate once with nothing else queued on that host.
3. Write `check_tag.py` (refuses `v1.0.0` unless both adoption parity REPORTs exist) and `check_pin.py` (exact
   `v0.x.y` line, no `replace`, for adoption records to call).
4. Run G-3os: tests, golden and both parity runs on macOS, Linux and native Windows, one host at a time.
5. Hand the owner the push and the `v0.1.0` tag. Each needs the owner's word in that turn. Run the pre-push
   disclosure guard over the outgoing commits first.

**Tests:** `scripts/test_bench_gate.py`, `scripts/test_check_tag.py`, `scripts/test_check_pin.py`.
**Plants:** those mapped to S40 and S43 (benchmark rule).
**Gates:** every gate in the table, G-3os and G-bench included.
**Exit:** no blocker; every row tested; every plant across P1–P7 caught in one final `scripts/plants.py --all`
run; G-bench passes; the owner has the tag hand-off.
**Docs:** `CHANGELOG.md` for `v0.1.0`; `README.md` (install, pin, adopter guide links); `docs/architecture.md`;
`docs/README.md`.

## Delegation

* Each phase, and each pass within one, is a fresh subagent with a self-contained brief. P0, P1 and P7 go to
  the mainstream tier (sonnet, medium effort). P2 to P6 go to the strongest tier (opus, high effort), because the
  plug-in seam, parity and policy need judgment. Each pass then gets a fresh `code-reviewer` before its commit,
  and a `docs-auditor` for its docs step.
* In parallel: P0's six clones and re-grounds; P3 and P4 after P2, in separate worktrees, with P3 merging first
  and P4 rebasing onto it; P5 and P6a once P4 lands. P3's entry waits on go-mcp-lib's `LICENSE` record, so P4 may
  start first.
* Critical path: P0, P1, P2, P3 (with P4 alongside), P5, P6b, P7.
* Heavy runs: every one goes through `run-on-host`, which queues per host. The coordinator never briefs two
  parallel streams' heavy runs onto one host. Benchmark sets (P0 step 6, P2 step 2, P3 to P5 baselines, P7) run on
  `--host <bench-host>`, with nothing else briefed onto that host for their duration.
* A third build pass on one phase is a deviation: stop and prompt the owner.

## Follow-on records in other repositories

None of these is executed by this PLAN. Each is a MADR and PLAN in its own repository, under its own gates, with
its number taken from that repository's tooling when it is written.

| Order | Repository | Record | Entry criteria | Rows it carries |
| :--- | :--- | :--- | :--- | :--- |
| seam, before P3 | go-mcp-lib | add an Apache-2.0 root `LICENSE` | none; can be written now | S42 |
| seam, any time | go-llmprovider-sdk | Gemini generateContent lowering, amending its `0084-MADR-typed-error-for-a-refused-tool-schema.md` D5 | none | S31 |
| none | acp-go-sdk2 | no seam record: the lift copies code at a pinned commit and needs no change there | none | none |
| 1 | acp-go-sdk2 | adopt go-schemagen: ACP plug-in moves from `internal/parity/acp`, engine packages and `internal/mutate` deleted, `require` added | `v0.1.0` tagged; this PLAN's P7 exit | S22, S38, S40 pin, S41; no toolchain line, per the S38 amendment (its 0063-MADR G6 forbids one) |
| 2 | go-mcp-lib | adopt go-schemagen in mcpgen; `AddTool[In, Out]` on the run-time reflector | adoption 1's parity holds; the `LICENSE` seam landed | S22, S33 (validator kept), S34 corpus differences, S38, S40 pin |
| 3 | mcp-server-duckduckgo | widen `0020-MADR-replace-google-news-with-gdelt-and-drive-news-input-from-a-schema.md` to every search tool's embedded schema | adoption 2 complete | S17, S24 to S30 for its tools, S40 pin, E5 |
| 4 | gobble-cli | `genschema`, then `tool/tool.go` and `tool/builtin`, then `subagent` and `acpserver` | adoption 3 complete | S17, S33 (`mcpclient`, report schemas), S34 per tool, S37 gobble profile, S40 pin |
| 5 | go-llmprovider-sdk | `authcontract/internal/schemagen` to the reflector | adoption 4 complete | S4 `x-nullable`, S16 (wiregen's input byte-identical), S37 schemagen profile, S40 pin |
| 6 | mcp-server-magictools | HFSC `schema_test.go` to the reflector | adoption 5 complete | S12–S14, S32, S37 HFSC profile, S39, S40 pin |
| 7 | coordinator, then mcplib | register mcplib and its servers in the fleet registry, then mcplib's own adoption | adoption 6 complete | S10 toolchain switch, S17, S40 pin |
| after 1 and 2 | go-schemagen | amend this PLAN: `v1.0.0` tag phase, remove `internal/parity/` | parity REPORTs of adoptions 1 and 2 on three operating systems | S40 |

## Verification

* Every row in "Row-to-test map" names a test, and `scripts/plants.py --all` prints `CAUGHT` for every plant, with
  no FAIL line.
* `scripts/parity.py acp` and `scripts/parity.py mcp` exit 0 on macOS, Linux and native Windows, and
  `git status --porcelain` is empty in each scratch clone.
* `python3 scripts/check_module.py` exits 0: no `require`, no `replace`, licence files present.
* `python3 scripts/bench_gate.py` exits 0, with a baseline entry for every target.
* `make ci-local` exits 0, and `make check-records` and `make markdownlint` exit 0.
* The identifier scan is clean, and the pre-push disclosure guard passes over the outgoing commits.

## Rollout

The owner pushes after P7's exit, then tags `v0.1.0`; each needs the owner's word in that turn. Nothing reaches an
adopter until that adopter's own record pins the tag. Adoptions follow the order above.

## Rollback

* Before a push: a phase's commits are reverted in this repository only. No other repository changes under this
  PLAN (row S23), so no adopter is affected.
* After a push and before a tag: revert commits on `main`, with the owner's word.
* After `v0.1.0`: a tag is never moved or deleted. A bad version is retracted with a `retract` directive in a
  `v0.1.1` (`go.mod` allows `retract` without any `require`). Adopters stay on their pinned version until their
  own record moves them.
* A parity failure at any phase stops that phase (row S22). The fix is an engine defect fixed here, or an intended
  change the owner rules on in the adopter's record.

## Completion Criteria

* Every phase's exit criterion is met and recorded in the execution record, with its gate output.
* Every decided row has a passing test, and every plant is caught (S16 and S33 out of scope; S17 and S41 carried by
  their follow-on records).
* Byte-identical parity for acp-go-sdk2 and go-mcp-lib on three operating systems.
* Committed benchmark baselines for E1–E4 and E6–E8, and a passing benchmark gate. Any zero-allocation gap is ruled
  by the owner and recorded.
* Q1 to Q3 ruled and recorded in the MADR (done 2026-12-22).
* The `v0.1.0` hand-off is made. This PLAN's status moves to `implemented` when the owner has tagged.

## Execution Record

No phase has run. Each pass is entered as `P<n> pass <k>`, with date, commits, the gate commands with their exit
codes and output paths, the plants run and caught, and what was not done and why.

### Deviations

* **2026-12-22, owner rulings before approval (not an execution deviation).** Q1 "Version gate (Recommended)": S38
  amended; P1 and P2 use the version gate, no `toolchain` line. Q2 "Refuse outside ^[A-Za-z0-9_-]{1,64}$
  (Recommended)": row S44 added and mapped in P6. Q3 "Nested benchmark-only module (Recommended)": MADR amended; the
  module is `bench/` (replacing the earlier working name `internal/benchcmp/`), and E6 is mapped to it in P5 and P7.
  Where the rulings changed an earlier step, the step is rewritten in place because no phase has run.
