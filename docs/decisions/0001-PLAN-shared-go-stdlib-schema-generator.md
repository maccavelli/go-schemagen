---
status: "in-progress"
date: 2026-12-23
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
| G-bench | `python3 scripts/bench_gate.py` over a `-count=11` set from `--host <bench-host>`, the first run discarded as a warm-up; median and spread (at most 10%) of the remaining 10 | row S43 (amendment of 2026-12-22) |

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
6. Baseline: in the acp-go-sdk2 clone, build the generator and run `generate -schema schema -out .` ~~10 times~~ 11 times
   (the first discarded as a warm-up) on `--host <bench-host>` through `run-on-host`. Record the median wall time and
   the spread of the remaining 10, peak memory and
   `git status --porcelain` after each run. Do the same for `mcpgen generate` in the go-mcp-lib clone.
7. Run acp-go-sdk2's mutation tester over the packages P2 lifts, through `run-on-host --host <mutation-host>` in the
   clone's `cmd/generate`, and record the surviving-mutant count per package. G-mutate compares with it. The command is
   `go run ./internal/mutate -seed 1 -j 8 -dir . -skip "^TestGeneratedFilesUpToDate$" -files
   "internal/load/*.go,internal/model/*.go,internal/emit/*.go,internal/output/*.go"` (the Makefile's `mutation-engine`
   target with `-j 8`).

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
   baselines on `--host <bench-host>` (11 runs, the first discarded; median and spread of the remaining 10) before any engine change.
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

0. E6 is gated through the nested `bench/` module: `bench_gate.py` reads its `-count=11` set (the first run discarded) from
   `go test -bench` run inside `bench/`, and G-tidy and G-mod have passed there first.
1. Write `bench_gate.py`. It first checks the manifest digests, then reads a `-count=11` set, discards the first
   run of each benchmark as a warm-up, and takes the median of the remaining 10. When their spread, (maximum minus
   minimum) over the median, is above 10%, it reruns once; a second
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
| 3 | mcp-server-duckduckgo | widen `0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md` to every search tool's embedded schema | adoption 2 complete | S17, S24 to S30 for its tools, S40 pin, E5 |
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

Each pass is entered as `P<n> pass <k>`, with date, commits, the gate commands with their exit
codes and output paths, the plants run and caught, and what was not done and why.

**Approval (2026-12-22).** The owner approved this PLAN and started P0 to P2, quoted: "Approve; run P0-P2". This
file's status moved from `proposed` to `in-progress` at the first P0 edit. P0, P1 and P2 are separate passes, each
by its own fresh agent.

### Deviations

* **2026-12-22, owner rulings before approval (not an execution deviation).** Q1 "Version gate (Recommended)": S38
  amended; P1 and P2 use the version gate, no `toolchain` line. Q2 "Refuse outside ^[A-Za-z0-9_-]{1,64}$
  (Recommended)": row S44 added and mapped in P6. Q3 "Nested benchmark-only module (Recommended)": MADR amended; the
  module is `bench/` (replacing the earlier working name `internal/benchcmp/`), and E6 is mapped to it in P5 and P7.
  Where the rulings changed an earlier step, the step is rewritten in place because no phase has run.

* **2026-12-22, P0 pass 1: citation drift, mcp-server-duckduckgo 0020.** Found: the MADR and this PLAN cite
  `0020-MADR-replace-google-news-with-gdelt-and-drive-news-input-from-a-schema.md`; at mcp-server-duckduckgo `e994bdf` the file is
  `0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`. No decided row changes. Decision: pending
  the owner. Proposed resolution: amend the MADR's two citations (lines 64 and 659) and this PLAN's adoption-3 row to the new
  filename, as a dated amendment, before P3.
* **2026-12-22, P0 pass 1: benchmark host not named.** The PLAN says the `<bench-host>` alias is kept in the coordinator's
  ledger. No such entry exists in the coordinator's `ledger/` or `fleet/`. P0 used one idle Linux host and recorded the
  numbers as that host's. Decision: pending the owner. P2's step 2 and P7 need the alias named.
* **2026-12-22, P0 pass 1: step 7 blocked.** The full mutation run is about 2,879 mutants at 34 s to 98 s each, 7 to 10
  hours at `-j 4`. Decision: pending the owner, see the hand-back options. Until then G-mutate has no baseline.
  The three "pending" entries above are decided by the three entries below (dated 2026-12-22, P0 pass 2).
* **2026-12-22, owner ruling, decided: mutation baseline.** Answer "Full run once, dedicated host (Recommended)".
  All 2,879 acp-go-sdk2 mutants run once, with `-j 8` and no timeout (about 5 hours), on one host nothing else needs
  and after the pre-push runs finish. The host is `<mutation-host>`. The run records per-file survivors. P1 may
  proceed meanwhile. P2's G-mutate gate waits for this baseline (P2 must not have more surviving mutants than it).
  P0 stays open until the baseline lands.
* **2026-12-22, owner ruling, decided: benchmark host.** The owner chose the 32-core Windows laptop over the
  recommended Linux host. `<bench-host>` is that Windows host (OS: Windows, amd64, 32 CPUs). Pass 1's generation
  baselines (2.81 s acp-go-sdk2, 72.4 s mcpgen, on a Linux host) are superseded for gating and kept as recorded
  history. P0 pass 2 re-takes both on `<bench-host>`. The gating consequence of S43's noise rule for mcpgen is open,
  see "Phase P0, pass 2".
* **2026-12-22, P0 pass 2: citation drift corrected (mechanical).** The owner ruled the correction. The MADR's two
  citations (Context, and More Information) and this PLAN's adoption-3 row now name
  `0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`. The old name remains, struck
  through, in the MADR's amendment note, and in the pass-1 entries above as history. No row changes.
* **2026-12-22, owner ruling, decided: S43 warm-up run (P0 pass 3).** Answer "Amend S43: drop one warm-up run
  (Recommended)". Every benchmark set runs 11 times, discards the first as a warm-up, and gates on the median and spread
  (at most 10%) of the remaining 10. The MADR's row S43 carries the dated amendment. In this PLAN, G-bench, P0 step 6,
  P2 step 2 and P7 steps 0 and 1 now read `-count=11` with the first run discarded; `bench_gate.py` is written to that
  rule. The E-rows state no run count and are unchanged. Pass 2's 10-run figures stay as history.
* **2026-12-22, owner ruling, decided: mutation host (P0 pass 3).** Answer "`<mutation-host>` (Recommended)" *(alias redacted 2026-12-23, owner: "Replace it going forward
  (Recommended)"; the quote is not verbatim, and commit `3d2cc46` keeps the original)*. The host is
  `<mutation-host>`, the second Windows host, kept off `<bench-host>` so the benchmarks are not loaded. Its real alias is
  kept in scratch only. The command was re-checked against acp-go-sdk2's `Makefile` `mutation-engine` target (`MUTATE :=
  go run ./internal/mutate -seed $(SEED) -j $(JOBS)`, `SEED ?= 1`, `JOBS ?= 1`, then `-dir . -skip
  "^TestGeneratedFilesUpToDate$" -files '<four globs>'`, run in `cmd/generate`) and matches except `-j`, which is 8
  here. P0 stays open until its result lands.
* **2026-12-23, P1 pass 1: five build choices the steps did not fix; ratified 2026-12-23, owner: "Ratify all five
  (Recommended)".** None changes
  a MADR row or decision. (1) Step 3 says `plants.py` "clones HEAD". A pass does not commit, so a plant of HEAD alone
  cannot reach the pass's own files. `plants.py` clones HEAD and lays the work tree's uncommitted changes over the
  clone by default; `--head-only` plants HEAD alone. After the commit the two are the same. (2) Step 5's "toolchain
  check" is `make module-check`, because `check_module.py` holds the S38 version gate; it runs on all three
  operating systems. On Windows a step installs `make` when the runner has none, as gobble-cli's CI does. (3) CI and
  `ci-local` run two targets step 5 does not list: `ci-steps-check` (G-ci) and `test-scripts` (the scripts' own
  tests). G-ci requires the two lists to be equal, so G-race50, G-v1, G-fuzz and G-mutate, which are not CI steps,
  are not in `ci-local`. (4) The `parity` and `bench-gate` targets exist and exit 2 until their scripts arrive in P2
  and P7. Their phases replace them. (5) The source-commit table lives in `testdata/sources.json`, which step 4 did
  not name. Its test checks it against the P0 table below.
* **2026-12-23, P1 pass 2: two clarifications; no decision changes.** (a) *Citation of row S23.* The review asked
  which MADR row decides the source-commit table. Row S23 ("An adopter's outputs before its own adoption": "Unchanged:
  nothing in any repository moves under this record") is the row the table serves: "unchanged" is measured against
  the six HEADs the table records, so G-sources checks that the clones read are clean and at those commits. No MADR
  row says where the table lives or that a script checks it; that is build choice (5) above, ratified by the owner on
  2026-12-23. The citation of S23 stands and is not a mis-mapping; the MADR's own test column for S23 says "None
  needed", and G-sources is this PLAN's addition under that row. Nothing in the MADR changes. (b) *`make` pin on
  Windows (tightens build choice (2)).* The CI step `choco install make` now reads `choco install make --version
  4.4.1 --no-progress`, so a new Chocolatey release cannot change the runner's `make` unseen. Choice (2) as ratified
  left the version open; this pin narrows it and changes no row. 4.4.1 is the newest version the Chocolatey
  community feed lists for `make`.
* **2026-12-23, P1 pass 3 opened (a third build pass on one phase is a deviation); owner ruling, decided.** Found:
  on Windows `make test-scripts` fails 3 of 65 tests (`test_valid_module_passes`,
  `test_s18_bench_module_as_ruled_passes`, `test_s38_version_gate_sets_gotoolchain_local`) because each builds a `#!`
  script as its fake `go`, which Windows cannot run (`%1 is not a valid Win32 application`; recorded in "Phase P1,
  pass 2"). Pass 1 ran only `make module-check` on Windows, so it was not seen; ~~CI runs the script tests on
  `windows-2025`~~ *(corrected 2026-12-23, pass 4: that was untrue as written; the `test-scripts` step ran only on
  Linux, `if: runner.os == 'Linux'`; from pass 4 it runs on all three operating systems)*. Owner answer, "Pass 3:
  Go-built stub (Recommended)": the tests compile the fake `go` once as a tiny Go program, so one stub runs on every
  OS. Scope added to P1: `testdata/stubgo/main.go` (test tooling under `testdata/`, in no package of the module),
  `build_stub_go` and `make_stub_go` in `scripts/testsupport.py`, the two stub sites of
  `scripts/test_check_module.py`, and plants P1-16 and P1-17. No MADR row changes: S38's version gate is unchanged.
* **2026-12-23, P1 pass 4 opened (a fourth build pass on one phase is a deviation); owner ruling, decided.** Found by
  the confirmation review of pass 3: (1) `test_s38_version_gate_sets_gotoolchain_local` passed with the gate's own
  `GOTOOLCHAIN=local` override deleted, because the test inherits `GOTOOLCHAIN=local` from the Makefile
  (`export GOTOOLCHAIN := local`) and from `ci.yml`; (2) the CI `test-scripts` step ran only on Linux, so the text
  above that said CI runs the script tests on `windows-2025` was untrue; (3) `check_module.py`'s tokenizer read two
  forms differently from Go (`v1.0.0//x`, and U+2028 in a comment, where only `\n` ends a line comment), which can
  only cause a wrong FAIL, never a miss; (4) `plants.py` crashed with `AttributeError` on a plant entry that is not
  an object. Owner answer, "Pass 4: fix all, run script tests on Windows CI (Recommended)". Scope added to P1: the
  test's explicit `GOTOOLCHAIN=auto` env (`scripts/test_check_module.py`), plant P1-18, the tokenizer and three
  oracle forms, the `plants.py` entry check and its test, and the `ci.yml` step split (the `if` guard on
  `test-scripts` dropped; `check-records markdownlint ci-steps-check` stay Linux-only). No MADR row changes.

### Phase P0, pass 1 (2026-12-22)

Read-only. Nothing in this repository changed except this record, the PLAN's status and the `docs/README.md` row.
Sources: scratch clones under `<scratch>/src/` of the six repositories, each cloned from its local HEAD and clean
(`git status --porcelain` empty) after every run. Scripts and raw outputs are in `<scratch>` and are not committed
(P1's `scripts/check_sources.py` reads the commit table below).

**Source commits (row S23).**

| Repository | HEAD | Matches the MADR or PLAN |
| :--- | :--- | :--- |
| acp-go-sdk2 | `10a80569eb84ead53cb28224408709919131dde5` | yes, the Grounding Reference's commit |
| go-mcp-lib | `df4858a3ebb93255f9662ea3768df6f03934c011` | yes; an uncommitted 0028 record in the working tree belongs to another stream and is not in the clone |
| go-llmprovider-sdk | `1798f870a69d445947cd997b50af6cb5ea0edad8` | yes, the MADR's `1798f87` |
| gobble-cli | `2851de84e6eca7cdd328d24b063a1ee5a8804875` | no commit is cited; recorded |
| mcp-server-magictools | `fb8a3a2b3e84e51ff7878275a818ffc4e91349c4` | no commit is cited; recorded |
| mcp-server-duckduckgo | `e994bdf8cae8c8d76e095e2bda342898d7b50f32` | no commit is cited; recorded |

**Step 2, re-ground.** Every line the Grounding Reference lists, and every other path, line and count the MADR
cites, was re-read at those commits. Result: holds, with one citation drift (below) that changes no decided row.

* acp-go-sdk2 `cmd/generate`: 17,152 non-test and 11,362 test Go lines, `testdata/` excluded. The twelve per-file
  counts are exact: `protocol.go` 1,208, `acp.go` 421, `methods.go` 283, `model/gates.go` 738, `emit/gates.go` 341,
  `dispatch.go` 998, `dispatch_helpers.go` 132, `load/unstable.go` 175, `manifest.go` 504, `promote.go` 275,
  `emit/unstable.go` 205, `output/check.go` 550.
* `main.go:39` is `func runWith(args []string, p *model.Protocol) error {`. `cmd/generate/go.mod` is
  `module github.com/maccavelli/acp-go-sdk2/cmd/generate`, `go 1.27.5`, no `require`, no `toolchain`. `output.Check`
  is at `check.go:70`, `output.Write` at `write.go:40`. The tests sit at `model/keywords_test.go:18`
  (`TestKeywordRegistryMatchesLoader`), `fuzz_test.go:24` (`FuzzBuild`), `model/model_test.go:189`
  (`FuzzExportedName`) and `main_test.go:46` (`TestGeneratedFilesUpToDate`). `model/keywords.go:93` and `:97` are
  `integerFormats` and `numberFormats`. `model/acp.go:111`, `:133` and `:140` are `PatchFields`, `NullRetained` and
  `KeyLessFallbacks`. `load/load.go:48` is `type Definition struct` and `:123` is `UnmarshalJSON`.
  `emit/types.go:1464` calls `utf8.RuneCountInString`. No `func Benchmark` in the generator. Root `LICENSE` is
  Apache 2.0, `.gitattributes` is `* text=auto eol=lf`, and `ci.yml` asserts both modules carry no `toolchain` line
  (`GOTOOLCHAIN: local`); `0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md` is present.
* mcpgen: 6,623 non-test and 6,652 test Go lines. `internal/publish/engine.go` 551 lines, `journal.go` 321, `io.go`
  beside them. `internal/model/model.go` lines 35 to 57 are the 17 pinned keywords, 165 to 180 the assertion-shaped
  list, 216 to 222 the unknown-kept-as-annotation branch. `check.go:34` to `:39` refuses after an interrupted
  publication. `cli.go:134` onward lists the commands, `recovery.go:18` and `:25` name the `inspect`, `complete` and
  `restore` actions, and `publish/engine.go:417` checks the action. No `func Benchmark`.
* go-mcp-lib: `mcp/schema.go:50` calls `jsonschema.ForType`; `internal/validation/validation.go:13` imports
  santhosh-tekuri/jsonschema/v6; `go.mod` has google/jsonschema-go v0.4.3, go-sdk v1.8.0 and santhosh-tekuri v6.0.3, `go 1.27.5`.
  There is no root `LICENSE`; `.gitattributes` is `* text=auto eol=lf`.
* go-llmprovider-sdk: root `LICENSE` Apache 2.0. `wire/tools.go` lines 23 to 28 (`ToolSchema`), 54, 58 to 60, 116 and
  119 to 121 match; `responses/responses.go:337`, `chatcompletions/chatcompletions.go:396`, `providers/gemini/gemini.go:384`
  and `providers/opencode/opencode.go:941` call `wire.ToolSchema`. `messages/structured.go` has `closedSchema` at
  26 to 37 and `closeObjects` at 48 to 73; `messages/toolchoice.go:80` uses `closedSchema`. `authcontract/internal/schemagen`
  is 425 non-test and 472 test lines. `0084-MADR-typed-error-for-a-refused-tool-schema.md` is present.
* gobble-cli: `internal/config/genschema/main.go` 29 lines and `internal/config/schema.go` 104. `tool/tool.go:561`
  (`jsonschema.For[In]`), `:577` (`Resolve`), `:512` (`Validate`); `subagent/tool.go:75` to `:82` carry the
  `jsonschema:` tags; `mcpclient/schema_test.go:418` is the test helper.
* mcp-server-magictools `fleet/hfsc/wire`: `schema_test.go` is 548 lines; `:159` is `MaxProperties`, `:263` and
  `:264` are the `MinProperties` rule. The `schema/` directory has 23 files. `"not"` occurs in 7 files
  (`StatResult.json:26`), `"propertyNames"` in 6 (`StatusResult.json:136`), `"contentEncoding"` in 2
  (`WriteParams.json:29`, `ReadResult.json`), `"if"` in 1 (`ReadResult.json`), `"$id"` in all 23.
* mcp-server-duckduckgo: `internal/util/schema.go` patches `minLength`, `minimum`, `maximum`, `default` and `enum`
  after `jsonschema.For`; `internal/handler/search/tools.go:48` to `:51` are the `jsonschema:` description tags.
* **Drift (citation only).** The MADR (lines 64 and 659) and this PLAN (Follow-on records, adoption 3) cite
  `0020-MADR-replace-google-news-with-gdelt-and-drive-news-input-from-a-schema.md`. At `e994bdf` the record is
  `0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`. No row, test or phase depends on its
  name or on GDELT; the adoption-3 content (every search tool's schema generated and embedded) is what the MADR says.
  See the deviation entry below.

**Step 3, keyword inventory.** Every key at a schema position in acp-go-sdk2's five `schema/*.json` files and in
go-mcp-lib's `protocol/schema.json` was counted against the KP table. Output for both: every schema keyword is listed
in the policy; none is unlisted. acp-go-sdk2 uses `$defs`, `$ref`, `$schema`, `additionalProperties`, `allOf`,
`anyOf`, `const`, `default`, `description`, `discriminator`, `enum`, `format`, `if` (1), `items`, `maximum`, `minItems`,
`minLength`, `minimum`, `not` (16), `oneOf`, `properties`, `required`, `then` (1), `title`, `type`,
`unevaluatedProperties` (2), and six `x-*` keys: `x-deserialize-default-on-error`, `x-deserialize-default-on-null`,
`x-deserialize-skip-invalid-items`, `x-docs-ignore`, `x-method`, `x-side`. go-mcp-lib's `protocol/schema.json` uses
`$defs`, `$ref`, `$schema`, `additionalProperties`, `allOf`, `anyOf`, `const`, `description`, `enum`, `format`, `items`,
`maxItems`, `maximum`, `minimum`, `properties`, `required`, `type`. No refused keyword occurs. (The extra keys the
script printed, `definitions`, `version`, `schema`, `agentMethods` and the method names, come from `meta.json` and
`unstable-v1.json`, which are manifests, not schemas; `unstable-v1.json:26` `definitions` is read by `load/manifest.go`,
which is ACP-subject and stays in the plug-in.) No deviation for P3.

**Step 4, files each parity run must reproduce.**

* acp-go-sdk2, six files, all `i/lf w/lf attr/text=auto eol=lf` in `git ls-files --eol`: `agent_gen.go`, `client_gen.go`,
  `constants_gen.go`, `helpers_gen.go`, `types_gen.go`, `unstable/unstable_gen.go`.
* go-mcp-lib `protocol/`, ten files, all `i/lf w/lf attr/text=auto eol=lf`: `aliases.go` 3,081 bytes, `api.json`
  372,607, `bindings.json` 24,637, `codecs.go` 7,631, `constants.go` 824, `coverage.json` 203,739, `doc.go` 161,
  `generated-manifest.json` 922, `owned.go` 240,137, `schema.json` 181,976. P3 decides, from mcpgen's
  `generated-manifest.json`, which of these are generated and which are hand-written inputs.
* Both repositories' `.gitattributes` keep text LF (`* text=auto eol=lf`), as row S38 needs.

**Step 5, corpus digests (row S43).** SHA-256 of each corpus candidate at the commits above. All have zero carriage
returns. They become `testdata/bench/manifest.json` in P2. Aggregate over the 31 corpus files, as SHA-256 of
`<digest>  <repo>/<path>` lines in the order below: `066c9f6e3c4d9df7acc9112383fe71c91c2ace0119eb2c69ca995451b1de8ff4`.

| Repository | File | Bytes | SHA-256 |
| :--- | :--- | :--- | :--- |
| acp-go-sdk2 | `schema/meta.json` | 1159 | `061edb6efa8fb2aa2792459a86ec7268de5fe665bba48b2ffe7939df01481f88` |
| acp-go-sdk2 | `schema/meta.unstable.json` | 1795 | `99f1b10aca5c1cf516bc1eb330e980e2fafd4029249bbe4c8557119ae1800ffc` |
| acp-go-sdk2 | `schema/schema.json` | 301771 | `d3ddaefbee593abf74beeda91bdf57b58ef99bf90219dc1cb4ae90be3ba18518` |
| acp-go-sdk2 | `schema/schema.unstable.json` | 428329 | `81846e35ea03368ab78d7f5eebaa2f6638329ac98fa10b216de2e881ee5429ed` |
| acp-go-sdk2 | `schema/unstable-v1.json` | 120673 | `bdfd9a52165272d11849653f6670519c3f5ece23dbe40cf2dfe73329298edffb` |
| go-mcp-lib | `protocol/schema.json` | 181976 | `907dcebce6aaeb16c21421ffef8c207093d88b9442fee340658a99cacb06b551` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/AbortParams.json` | 664 | `1e227d48213f4785974579946dec02ba7b833dbb8fcce9c83426846a81598c91` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/AbortResult.json` | 4970 | `68bd41819a7c128b358f3016fac92b730d2e4bdf001aa7c3946620b7b552a34c` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/AuthParams.json` | 364 | `215152ee4c866051c5fbac28de082901d7d96a38fad0ffabacaf6119a0b7ea5b` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/AuthResult.json` | 1746 | `56201c759ddf7d43d91a62ca7cba3200933d9b5d81c67ba494bd03394b4ce58b` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/BeginParams.json` | 1402 | `c813aacc5edcc2f754a578d3a7d239f2630ab9f18b74d2a9a8470b06f2387476` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/BeginResult.json` | 1013 | `827323940bbb62ff681f59691c424130da54e209dcefea84583f56961fa3ca51` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/CommitParams.json` | 667 | `31e8a8a1d933c9ad52a37055d77184a537cdc9c002d136e26f529ed317149c37` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/CommitResult.json` | 4766 | `e5da418165aca3ba91684bc2de0a65b0135fbcfc8f0a7583cdc4d5846169025c` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/HelloParams.json` | 1100 | `ec1320e6c5f421e68bb2508b7c8efaa2b739aef2ccc24f818efbf726bc6d92f1` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/HelloResult.json` | 1010 | `4ae4279f37548ed9667a028395770a2eebfd2a3a3cb7a58f6d408b78e631b3e6` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/Limits.json` | 1282 | `08ef27ac9660d09903ad211b108b9261cc56c50274ea6eaddefbd8c54ff6d4b2` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/ReadParams.json` | 596 | `46398387fcfb7148c932a7dec2c72250ab1fe798c09b07e74637ec45b444d7d1` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/ReadResult.json` | 932 | `e0bd417ae1cac443c856c5cb3f8eba1294de1d4995e375a3329eb6f1c4a4bbe6` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/ReleaseParams.json` | 367 | `52daa6f3b0b7c358350503a91e71658342afeed5feaad38a5c024b9fbefbbc27` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/ReleaseResult.json` | 220 | `859f11bd49beb85e33bf076d07f2b299ab00dc42d56416f98e2d8538dcc40179` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/StatParams.json` | 364 | `e4a11bcbb1fd6ef116feabec0ccde5da8232db0a544080b3aba582affb473842` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/StatResult.json` | 3119 | `df3882cc41bbc04fb46a830b6252a5d086671edf19fb54f0a2a0f939cd762103` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/StatusParams.json` | 368 | `a79c0e42c462b1abcabf522610a0151da8cdcda24bdaf6edbf10f086a3bda537` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/StatusResult.json` | 5331 | `366b9df4ff3ffa089bea9f71170d01461e79a02949ad3abc0824796bd90c48c0` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/WireDescriptor.json` | 2524 | `0181260812df4c8f9cec60e1a792e17cfbed07f997f2dcbdd20e912ce50194e6` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/WireReceipt.json` | 3964 | `35da9c553198724d9c822066c59d67f1f34e22c347a0ef9194dde237beb928a2` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/WriteParams.json` | 921 | `0aa9f0f1d28db41fb61e30b9422595a14980d11246d3d71ddcf6115a5231dea0` |
| mcp-server-magictools | `fleet/hfsc/wire/schema/WriteResult.json` | 384 | `9f82456990bc099034b405ec074596e867d9bc65d070fdaefa1ff1564918a467` |
| gobble-cli | `internal/config/testdata/settings.schema.json` | 16491 | `5be6baa8089a68c679178d7feece98f0bb066f9e21df4a72d1b3d994e1aafddb` |
| go-llmprovider-sdk | `authcontract/authcontract.schema.json` | 8492 | `32884c57e3a18e9be5a9419a3f9b3a965aa0f63f6786c073db8e52a0f84dccd4` |

E3 value sets: no adopter's inputs exist yet (the first adopter's are the follow-on record's), so the candidates are
acp-go-sdk2's tracked `testdata/` files, 56 files, 122,643 bytes, no carriage return: 41 under `json_golden/`, 9 under
`elicitation/check/`, 2 each under `compaction/` and `fuzz/FuzzRoundTrip/`, and 1 each at `encodings.golden` and
`toolcalls/lifecycle.jsonl`. Aggregate SHA-256 of `<digest>  <path>` lines in path order:
`ac27a925fc9ec1699510d107e340f565162b47b0273ac10a74c8b81677cdd357`. Per file:

| File | Bytes | SHA-256 |
| :--- | :--- | :--- |
| `testdata/compaction/clear-and-unknown.jsonl` | 699 | `7a8bba676147a5bed098595b57b5feeac8c1164059127772b1156c9edc12838d` |
| `testdata/compaction/lifecycle.jsonl` | 907 | `f7e6b7cddccf818f21dd68843b954f7cc555a9f130f3a3dfffca8db6aaa3f8d3` |
| `testdata/elicitation/check/bounds.json` | 1556 | `bad77853490bc3a17079458ef3e941105b03f91b00fd9149f978825e458ac200` |
| `testdata/elicitation/check/catchall.json` | 562 | `26e13b89d58ef01a2437599f3124b9225beb29c772454d75367e35442eab36a2` |
| `testdata/elicitation/check/choices.json` | 1327 | `c9abdefbdd3e2d1215bf82e65baa373e9128e450410ab55111d96224fe355b93` |
| `testdata/elicitation/check/formats.json` | 1633 | `cf9994517b6ad4e5a5f329d19e19a49d014734ebb5cc3e13d82377328c0ef30b` |
| `testdata/elicitation/check/lengths.json` | 909 | `595a5f3044dad877a472c727b660b7f67d4f62b94789bd08f1009b5a3c639467` |
| `testdata/elicitation/check/patterns.json` | 952 | `ae50630b1821d36476a5494914136550a671159b3c230ce81fc35beb7c886724` |
| `testdata/elicitation/check/presence.json` | 1108 | `be5fd7afe0e4add6881628562f0f261f008d458cf9c6d2271190beb9c8ba78a1` |
| `testdata/elicitation/check/types.json` | 1400 | `5e1cc0eecb6ccff7808456fc9e47e7a90dea690f803cea1d14d6f669c8e4e6f1` |
| `testdata/elicitation/check/undeclared.json` | 504 | `598b43636f0ca99caa08cfd92bb1fdeef607ece98d2870e359fd8a6b6da26ce3` |
| `testdata/encodings.golden` | 102973 | `ced56246942e3cbbc9f66d9f7575adfdaaadabea4bd0f4faf6887314fca46216` |
| `testdata/fuzz/FuzzRoundTrip/0b27a31d61b773cb` | 42 | `0b27a31d61b773cb108b3b626acbaaf90bf4a106b066e20e27c1d63469defe76` |
| `testdata/fuzz/FuzzRoundTrip/6abafd94758f7256` | 67 | `6abafd94758f72567603173313f59285fa410d5ea03cf2214994a75316889d6d` |
| `testdata/json_golden/cancel_notification.json` | 39 | `5514421c0f6225b34db45f954bad5d732634809df8c9f51fdffbe4bde8b17abe` |
| `testdata/json_golden/content_audio.json` | 105 | `2bc7f72011841608c3813763ea1b0e822dca09cae842340a7b89a20862158516` |
| `testdata/json_golden/content_image.json` | 98 | `8146412a048728e790611093d60bee64fb42b31e88d11c8b42c310c71ed9b6a4` |
| `testdata/json_golden/content_resource_blob.json` | 146 | `ebc3d5b9568383967ab8df5214de8309192ab24f7aa7ef5b8454a3cd7715b215` |
| `testdata/json_golden/content_resource_link.json` | 151 | `83ef94a87c27bafa0a9338702ddcdd428fd99c7e713e08000fe63378bf14ae5a` |
| `testdata/json_golden/content_resource_text.json` | 176 | `e233706405c5f287bdf4909a8c2ad26c40958f24c54291c9cba3051e1859c4ec` |
| `testdata/json_golden/content_text.json` | 65 | `c02143fab838dfaf5cb28a6cb1c43eb95439d70283e1f05f96cccb8607dce849` |
| `testdata/json_golden/fs_read_text_file_request.json` | 112 | `1b1dd39577443c087e163b7edc52eb859d1fe94f9fbba8b80533f7df97a4ddda` |
| `testdata/json_golden/fs_read_text_file_response.json` | 68 | `5864ef7e6afa5952a68c0d7de99b545f8bbbbad7883b8c037cd63720479f1e2c` |
| `testdata/json_golden/fs_write_text_file_request.json` | 150 | `1d8aa3d6004a39084cd32c93d5e1543c26ae502a7e62b1395997fd36cacb78a4` |
| `testdata/json_golden/initialize_request.json` | 148 | `e40990ddb228cbbf2f2b2585dab9e7a3bef7b9d95fd5882b9828b80e514f690f` |
| `testdata/json_golden/initialize_response.json` | 283 | `c3446a6a0a1731ad5a1988bd0cab7302728b0aafb40f69f88bc7e5c452a51bbe` |
| `testdata/json_golden/new_session_request.json` | 180 | `25f144d9a676036db6a88447f9dce76653639db57e91d9182d2bcf52e2a5e0c0` |
| `testdata/json_golden/new_session_response.json` | 39 | `5514421c0f6225b34db45f954bad5d732634809df8c9f51fdffbe4bde8b17abe` |
| `testdata/json_golden/permission_outcome_cancelled.json` | 29 | `c1648f6d0652c7194b0bb6588991d484c613c578b6484f4f0c557ab922c65024` |
| `testdata/json_golden/permission_outcome_selected.json` | 56 | `1b1d2405d124c7c03a9f466e85fcc913f3c3f35e56dc4883de9e1d51f0ac928c` |
| `testdata/json_golden/prompt_request.json` | 400 | `e5a14f378faa910b6e29b890e015b64293b49f5520332a136a2927aebda73f3d` |
| `testdata/json_golden/request_permission_request.json` | 306 | `2f9f3eab3fac481eae4d6713ce0945e157b2d7d8874d70e59612ae35bccd2761` |
| `testdata/json_golden/request_permission_response_selected.json` | 79 | `ebfe1c26f99775a2ce2aeeaffe83b9bafe810e3a552dfd8ce2a81137ebd05021` |
| `testdata/json_golden/session_update_agent_message_chunk.json` | 131 | `a921fae49a8593b7032d9142285b4ca8134e82e3f306ea80575202e267e3ea1e` |
| `testdata/json_golden/session_update_agent_thought_chunk.json` | 131 | `234e68e111df17139c3628bfddc34228e243864f34a294629977afeff8e751fc` |
| `testdata/json_golden/session_update_available_commands_update.json` | 232 | `13ad8c007ef832cc5eb150906e942c73a8b7d0c27f9a28d851ec7532a589763c` |
| `testdata/json_golden/session_update_compaction_summary_chunk.json` | 205 | `5f1f1c5e555762e93af48a760616f9840086f47bec7fa7136c8517383cec03f9` |
| `testdata/json_golden/session_update_compaction_update.json` | 103 | `9e281a8d0caa7875d9121384a13a8fb3570715c22a3392f55ca49cd60f947667` |
| `testdata/json_golden/session_update_config_option_update.json` | 384 | `727d15af37d3238f197b1c7da5a280d89a5b294d728595069cea4b1f0f33caa0` |
| `testdata/json_golden/session_update_current_mode_update.json` | 72 | `98a0a13225689289b32bde46ec7d914daa8cb1a00da1af9711c680330dc60e1f` |
| `testdata/json_golden/session_update_notice.json` | 108 | `72eca2cc4fa80d07157ac1d8c45aa04b6d701880df3ffad94c389a1d4dc90066` |
| `testdata/json_golden/session_update_plan.json` | 276 | `5af56d26cc1bd86d1405b8c35f526c1ec282739d6851a3b0c448b36c7550c283` |
| `testdata/json_golden/session_update_session_info_update.json` | 89 | `6bfcc09faaf6f1f7ac1a275780b5edfb55d823f0c9255259c06d8ea217ca6c97` |
| `testdata/json_golden/session_update_tool_call.json` | 145 | `eed6295ed7111877715091dbb8ac8b127ae6f795977f93578cea9199202fdbc5` |
| `testdata/json_golden/session_update_tool_call_edit.json` | 317 | `a78bd4e1262a5f71ebc25740ea7cf371afef3426ddea3ea14c739f6ca40fe84a` |
| `testdata/json_golden/session_update_tool_call_locations_rawinput.json` | 245 | `f3929d7fb70d867d04271afe55ba2386c4926dd8cd528c56d1cf300d44f66b25` |
| `testdata/json_golden/session_update_tool_call_read.json` | 300 | `f7eb90e96887108df1af538864fa5e683dd59cafb1a2af97f8e92a3dfb2ec751` |
| `testdata/json_golden/session_update_tool_call_update_content.json` | 254 | `aa65051294fa634bdfb25d9aca708c5312d31515869629458c1851a811b1e797` |
| `testdata/json_golden/session_update_tool_call_update_more_fields.json` | 484 | `2011e55f416be451799c1a6eb0399b9bd195a9b950c0ae47cc791a48de420b28` |
| `testdata/json_golden/session_update_usage_update.json` | 73 | `b5360798c7cbe0ea4ac638eaa034855980ab0c46d6016bc94b4e45304ba1f405` |
| `testdata/json_golden/session_update_user_message_chunk.json` | 128 | `26d44644361f2956dcf3eca96ae6fc14be655fbb5dc9f115a56fa5c79846660c` |
| `testdata/json_golden/tool_content_content_text.json` | 113 | `4470f79d00cde5798dcdc41cad142d58926de0161903eab8fefcc855e54aaf4b` |
| `testdata/json_golden/tool_content_diff.json` | 150 | `8d1b4bee46170b797c2f7da6b7d82abb228525511088518c82521943af77de0a` |
| `testdata/json_golden/tool_content_diff_no_old.json` | 109 | `a477d3defc53016b63881e4009a67e6fbf9b0827a13c423833c365d95bc56805` |
| `testdata/json_golden/tool_content_terminal.json` | 53 | `d62ef4ed0c710d721347a3658afa4d70c18eac3d06155de93a4842aea93889c1` |
| `testdata/toolcalls/lifecycle.jsonl` | 1272 | `8e7cc657d8341a98a5a1c061cdcc20778c84e3e7020f22f675d6419792fd144a` |

**Step 6, generation baseline.** The pinned benchmark host is not recorded in the coordinator's ledger (see the
deviation entry), so P0 ran on one idle Linux host chosen by `pick-host --probe-only` (4 CPUs, load 0.16 at probe),
through `run-on-host --host <linux-host> --no-wsl`, one run at a time. Go `go1.27.5 linux/amd64` with
`GOTOOLCHAIN=local`. The driver builds the generator into a temporary directory, runs it 10 times, and records
wall time, peak resident set (`wait4` rusage) and `git status --porcelain` after each run.

| Measure | acp-go-sdk2 `generate -schema schema -out .` | go-mcp-lib `mcpgen generate --repo ../.. --format json` (run in `cmd/mcpgen`) |
| :--- | :--- | :--- |
| Wall seconds, 10 runs | 2.75, 2.77, 2.93, 2.87, 2.71, 2.81, 2.77, 2.83, 2.88, 2.81 | 76.00, 70.14, 69.43, 69.58, 73.00, 71.82, 77.13, 75.99, 76.41, 70.33 |
| Median | 2.81 s | 72.41 s |
| Minimum, maximum | 2.71 s, 2.93 s | 69.43 s, 77.13 s |
| Spread, (max - min) / median | 7.6% | 10.6% |
| Peak resident set, maximum of 10 | 113,414,144 bytes | 336,044,032 bytes |
| Build time | 3.87 s | 1.56 s |
| Exit status, 10 runs | all 0 | all 0 |
| `git status --porcelain` after each run | empty, 10 of 10 | empty, 10 of 10 |

The acp run also proves row S11's determinism on Linux (byte-identical to the committed files, 10 of 10) in addition to
the MADR's macOS result. The acp generator prints one line to stderr on every run:
`generate: unstable: SessionConfigOptionCategory: value "speed" skipped (an open enum's unstable value; 0059-MADR Q3)`.
These numbers differ from the MADR's macOS table (2.05 s median, 104,808,448 bytes on the first run) because they are a
different host and CPU. They are the P0 reference for the same host and are not a gate. The mcpgen figure includes its
candidate qualification, and its 10.6% spread is above row S43's 10% noise limit, so under the S43 rule that set would
be rerun once when it is used as a gate. P2 re-records E1 and E2 on the pinned host before any engine change.

**Step 7, mutation baseline: not obtained.** The mutation tester, run as the Makefile's `mutation-engine` target does
(`go run ./internal/mutate -seed 1 -j 4 -dir . -skip "^TestGeneratedFilesUpToDate$" -files
"internal/load/*.go,internal/model/*.go,internal/emit/*.go,internal/output/*.go"` in `cmd/generate`), reported 2,879
sites. The first ten mutants took 34.0 s to 98.5 s each at `-j 4` on the macOS host (for example
`internal/emit/ast.go:180:10 eq-neq != -> ==: killed (34.0s)`), which projects to roughly 7 to 10 hours for the full set
and exceeds the 4-hour timeout set for the run. The run was stopped by task id after about 7 minutes with no report
written, and no surviving-mutant count was recorded. A sample (`-n`) is not a baseline for G-mutate, because P2's
file set differs and a seeded sample would pick different sites. See the deviation entry; P2's G-mutate has no P0
count to compare with until the owner rules.

**Gates.** `make check-records` exit 0; `make markdownlint` exit 0 (`Summary: 0 issues in 0 files`, 18 files);
`scan_identifiers.py` over the repository exit 0 (`2 files scanned for 4 identifier strings: clean`). `git status
--porcelain` is empty in every clone (after each generation run, and for all six clones at the end of the pass).

**Not done, and why.** The mutation baseline (above). The host-pinned benchmark alias was not available, so no
`--host <bench-host>` run was made. No code, no test and no plant exists in P0, as the PLAN states.

### Phase P0, pass 2 (2026-12-22)

Records and generation baselines only. No code, no test, no plant. Pass 2 did not run the mutation baseline.

**Rulings recorded.** Three dated entries in Deviations: the mutation baseline (full run once on `<mutation-host>`), the
benchmark host (`<bench-host>`, Windows), and the citation-drift correction (MADR and adoption-3 row amended).

**Generation baselines on `<bench-host>`** (Windows 11, amd64, 32 CPUs, `go1.27.5 windows/amd64`, `GOTOOLCHAIN=local`),
through `run-on-host --host <bench-host>`, one run at a time, 10 runs each, the same commands as pass 1. Pass 1's driver
reads peak memory with `wait4`, which Windows lacks, so pass 2 used the same driver with a Windows branch (the top
process's `PeakWorkingSetSize`, polled while it runs and read once after exit). The driver stays in scratch, like pass 1's.

| Measure | acp-go-sdk2 `generate -schema schema -out .` | go-mcp-lib `mcpgen generate --repo ../.. --format json` (run in `cmd/mcpgen`) |
| :--- | :--- | :--- |
| Wall seconds, 10 runs | 7.63, 6.98, 7.02, 7.01, 7.00, 7.09, 6.98, 7.03, 7.03, 7.04 | 64.65, 52.45, 52.61, 53.05, 52.43, 52.03, 52.56, 52.48, 52.71, 52.40 |
| Median | 7.02 s | 52.52 s |
| Minimum, maximum | 6.98 s, 7.63 s | 52.03 s, 64.65 s |
| Spread, (max - min) / median | 9.3% (within S43's 10%) | 24.0% (over S43's 10%) |
| Peak memory, maximum of 10 (top process only) | 119,431,168 bytes | 35,860,480 bytes |
| Build time | 4.30 s | 2.62 s |
| Exit status, 10 runs | all 0 | all 0 |

* **mcpgen is over the noise rule.** Run 1 (64.65 s) is 12 s slower than every other run; runs 2 to 10 span 52.03 s to
  53.05 s. For information only, not a gate figure: runs 2 to 10 give a median of 52.48 s and a 1.9% spread. S43 does
  not drop a warm-up run, so the 10-run figure is the one recorded, and the set is not accepted as a gate baseline.
  Per the stop rule, pass 2 stopped here and the rerun is awaiting the owner (options in the hand-back).
* **Peak memory is not comparable with pass 1.** The Windows figure is the top process only. mcpgen runs the Go
  toolchain as child processes, whose memory the Linux `wait4` figure (336 MB) included. Re-take with job-object
  accounting if a memory gate is needed.
* **Working-tree state.** `git status --porcelain` after each run showed the same modified entries in all 10 runs of
  each set (file-mode flags on 3 unrelated scripts in the acp-go-sdk2 copy, 2 in the go-mcp-lib copy), present before
  the first run and left by the archive unpack on Windows; no generated file differed. Pass 1's "clean after every
  run" was on Linux and is unaffected.
* **Superseded for gating:** pass 1's Linux figures (2.81 s and 72.41 s). Both stay above as history.

**Gates.** `make check-records` exit 0; `make markdownlint` exit 0 (`Summary: 0 issues in 0 files`, 18 files);
`scan_identifiers.py` over the repository exit 0 (`3 files scanned for 4 identifier strings: clean`).
`git status --porcelain` shows only this PLAN, the MADR amendment and the `docs/README.md` row.

**Not done, and why.** (1) The mutation baseline: owner ruled a separate dedicated run on `<mutation-host>`; P0 stays
**open** until it lands and per-file survivors are recorded. (2) An accepted mcpgen gate baseline: S43's 10% rule is not
met (24.0%); awaiting the owner's choice of rerun or rule change. (3) The bench-host alias is recorded in scratch only.

### Phase P0, pass 3 (2026-12-22)

Records and generation baselines only. No code, no test, no plant. Pass 3 did not run the mutation baseline.

**Rulings recorded.** Two dated entries in Deviations: the S43 warm-up amendment (MADR row S43 amended, PLAN G-bench, P0
step 6, P2 step 2 and P7 steps 0 and 1 updated) and the mutation host (`<mutation-host>`, command re-checked).

**Generation baselines on `<bench-host>` under the amended rule** (Windows 11, amd64, 32 CPUs, `go1.27.5 windows/amd64`,
`GOTOOLCHAIN=local`), through `run-on-host --host <bench-host>`, one run at a time, 11 runs each with run 1 discarded as a
warm-up. The driver is pass 2's with `--runs 11` and the first run dropped from the statistics; it stays in scratch.

| Measure | acp-go-sdk2 `generate -schema schema -out .` | go-mcp-lib `mcpgen generate --repo ../.. --format json` (run in `cmd/mcpgen`) |
| :--- | :--- | :--- |
| Discarded run 1 | 7.76 s | 54.85 s |
| Wall seconds, runs 2 to 11 | 7.10, 6.97, 7.04, 7.13, 7.03, 6.98, 7.00, 6.93, 6.90, 6.79 | 52.34, 52.38, 52.78, 53.02, 52.99, 52.57, 52.33, 52.31, 52.31, 52.33 |
| Median | 6.99 s | 52.36 s |
| Minimum, maximum | 6.79 s, 7.13 s | 52.31 s, 53.02 s |
| Spread, (max - min) / median | 4.9% (within 10%) | 1.4% (within 10%) |
| Peak memory, maximum of the 10 (top process only) | 121,925,632 bytes | 34,865,152 bytes |
| Build time | 4.28 s | 2.67 s |
| Exit status, 11 runs | all 0 | all 0 |

Both sets meet the amended S43 rule, so both are accepted as the generation baselines for `<bench-host>`. Pass 2's 10-run
figures (7.02 s, 9.3%; 52.52 s, 24.0%) and pass 1's Linux figures stay above as history. The peak-memory caveat of pass 2
stands (top process only; not comparable with Linux). The pass 3 driver does not record `git status --porcelain`; pass 2
showed the tree unchanged by generation.

**Mutation command, for the separate run** (re-checked against the Makefile's `mutation-engine` target; only `-j`
differs): in `cmd/generate` of the acp-go-sdk2 clone, `go run ./internal/mutate -seed 1 -j 8 -dir . -skip
"^TestGeneratedFilesUpToDate$" -files "internal/load/*.go,internal/model/*.go,internal/emit/*.go,internal/output/*.go"`,
through `run-on-host --host <mutation-host>`.

**Not done, and why.** The mutation baseline, by instruction: a separate long run on `<mutation-host>` does it. P0 stays
**open** until it lands and per-file survivors are recorded.

### Phase P0, mutation baseline (2026-12-23)

Records only. No code, no test, no plant. This is P0 step 7, run on `<mutation-host>` (the second Windows laptop, 8 CPUs)
through `run-on-host`, in `cmd/generate` of the acp-go-sdk2 clone at `10a80569eb84ead53cb28224408709919131dde5`:
`go run ./internal/mutate -seed 1 -j 8 -dir . -skip "^TestGeneratedFilesUpToDate$" -files
"internal/load/*.go,internal/model/*.go,internal/emit/*.go,internal/output/*.go"`. The run began 2026-12-23 02:10 UTC and
finished 05:37:48 UTC (wall time 12,472 s, 3 h 28 min). Exit status 0, all 2,879 of 2,879 sites run.

**Baseline for G-mutate (row S43's mutation companion; P2 must not exceed it).**

| Package | Killed | Survived | Invalid | Timeout | Sites |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `internal/emit` | 468 | 0 | 3 | 0 | 471 |
| `internal/load` | 378 | 0 | 1 | 0 | 379 |
| `internal/model` | 1,882 | 0 | 27 | 0 | 1,909 |
| `internal/output` | 120 | 0 | 0 | 0 | 120 |
| Total | 2,848 | 0 | 31 | 0 | 2,879 |

The PLAN asks for the surviving-mutant count per package, and G-mutate compares against it ("surviving mutants no more than
P0's count for the same packages"). The baseline is therefore **0 survivors in every package**: the lifted packages at P2
must also leave 0 survivors, and any survivor fails G-mutate. No per-file survivor list exists because nothing survived.
The 31 invalid mutants (they do not compile) are recorded as the reference; invalid is not a survivor and does not count
against G-mutate.

**Verification of the totals.** The run log was re-counted by a Python script over its per-mutant lines, independent of the
runner's summary: 2,848 killed, 0 survived, 31 invalid, 0 timeout, 2,879 distinct indices, and the per-package counts
above, all matching the runner's report. The raw JSON report (`mutate-1516715706.json`, 889,420 bytes, keys `dir`, `pkgs`,
`skip`, `sites`, `seed`, `mutants`, `counts`) was fetched from the host and its mutant statuses count to the same 2,848 and
31. Neither the log nor the JSON is committed, because the PLAN names no committed baseline file; both stay in scratch.

**P0 exit criterion.** Every cited line re-grounded (pass 1), both inventories and digests recorded (pass 1), generation
baselines recorded on `<bench-host>` under the amended S43 rule (pass 3), the mutation baseline recorded (this entry), and
no deviation open: the three pass-1 "pending" deviations were decided in pass 2 and pass 3, and none has been added since.
**Phase P0 is complete.** P2's G-mutate gate is unblocked.

**Not done, and why.** The `<mutation-host>` and `<bench-host>` aliases stay in scratch only, by the PLAN's identifier
rule.

### Phase P1, pass 1 (2026-12-23)

Module bootstrap, built on HEAD `3337d8d` with a clean tree. Nothing is staged or committed by this pass; the
coordinator commits. Evidence (scripts, logs) stays in the session scratch, by the identifier rule.

**Re-ground (first step).** 30 read-only checks, 30 passed. All six source clones are clean at the commits of the P0
table. In acp-go-sdk2 at `10a80569eb84`: `LICENSE` is the Apache License 2.0 text, 201 lines; `.golangci.yml` line 1 is
`version: "2"`; `ci.yml` has the matrix `[ubuntu-24.04, macos-15, windows-2025]` with Go `1.27.5`,
`GOTOOLCHAIN: local`, `actions/checkout` and `actions/setup-go` pinned by commit, golangci-lint `v2.15.0`,
govulncheck `v1.9.0` and `go mod tidy -diff`. go-mcp-lib has no root `LICENSE` at `df4858a3ebb9`.
go-llmprovider-sdk's `LICENSE` is Apache 2.0. In this repository, P1's heading and rows line and MADR rows S10, S15,
S18, S23, S38 and S42 sit where they are cited. There was no `go.mod` yet, and `.gitignore` already carried the
Python ignore rules (`__pycache__/`, `*.py[cod]`). No drift.

**Files.** `go.mod` (`module github.com/maccavelli/go-schemagen`, `go 1.27.5`, nothing else); `doc.go` (package
`schemagen`, the module overview, no code); `LICENSE` (acp-go-sdk2's, byte-identical, `cmp` exit 0, including its
appendix notice "Copyright 2025 Coder Technologies, Inc."); `NOTICE` (go-schemagen, then one entry each for
acp-go-sdk2, go-mcp-lib and go-llmprovider-sdk, recording acp-go-sdk2's Coder notice); `.golangci.yml`
(acp-go-sdk2's, verbatim under a two-line provenance header); `.github/workflows/ci.yml`; the `Makefile` targets
the phase's **Files** list names, plus `test-scripts` and `ci-steps-check` (deviation entry of 2026-12-23); `scripts/check_module.py`,
`scripts/plants.py`, `scripts/check_sources.py`, `scripts/check_ci_steps.py`, a `scripts/test_*.py` for each, and
`scripts/testsupport.py` (their shared fixtures); `testdata/plants.json`; `testdata/sources.json`. No upstream Go
file is copied in P1, and the P0 commits' Go files carry no copyright headers to keep.

**Rows built red to green.** The tests were written first and run against stub scripts that exit 0 and print
nothing, on a scratch copy of the work tree (`FAILED (failures=49, errors=2)`). Of 57 tests, 49 went red: 47 failed,
one of them in 3 subtests, which unittest counts as 3 of its 49 failures, and 2 errored because `testdata/` did
not exist yet. The 8 that passed are positive controls: the valid tree passes,
the repository passes (two), the ruled bench module passes, the probe that `GOTOOLCHAIN=local` is set, clean clones
pass, the phase filter, and an untouched work tree. With the real scripts the full set passed, exit 0, 57 tests,
16.3 s under Python 3.14 and 13.6 s under Python 3.12, the floor.

| Row | Tests (`scripts/`) | Red against the stub | Green |
| :--- | :--- | :--- | :--- |
| S15 | `test_check_module.py`: module path altered, `go.mod` missing | 2 of 2 failed | pass |
| S10 (go line) | `test_check_module.py`: `go 1.27.4` | failed | pass |
| S18 | `test_check_module.py`: root `require` line and block, root `replace`; `bench/go.mod` as ruled passes; a second requirement, another jsonschema-go version, `replace` elsewhere, no `replace` fail | 7 of 7 negative cases failed | pass |
| S38 (version gate) | `test_check_module.py`: `toolchain` line in the root and in `bench/`; a stub `go` reporting `go1.27.4`; a missing `go`; `GOTOOLCHAIN=local` is set for the probe | 4 of 4 negative cases failed | pass |
| S42 | `test_check_module.py`: `LICENSE` missing, `LICENSE` not Apache; `NOTICE` missing; each of the three `NOTICE` entries removed | 4 failed, the last in 3 subtests | pass |
| S23 | `test_check_sources.py`: clean clones pass; a modified tracked file, an untracked file, another commit and a missing clone each fail; every failure reported; `--root` required; `testdata/sources.json` equals the P0 table | 6 failed, 1 error | pass |
| G-ci | `test_check_ci_steps.py`: a CI target missing from `ci-local`, a `ci-local` target CI does not run, an order difference, an undefined target, no `ci-local`, no `ci.yml`; matching lists pass and print the targets | 7 failed | pass |
| G-plants | `test_plants.py`: caught; a plant nothing catches and one caught with other output are FAIL; an anchor absent or twice, a create over a file and a failing baseline are FAIL; delete and create with `env`; uncommitted changes planted, `--head-only` leaves them out; the work tree untouched; every plant reported; phase filter; no plants for a phase, a malformed plant and a duplicate id are FAIL; the committed `plants.json` is well formed | 15 failed, 1 error | pass |

`test_check_module.py` also checks that every failure is reported (one run with four breaks prints four FAIL lines)
and that the repository itself passes under the real toolchain.

**Plants: 10 of 10 caught.** `python3 scripts/plants.py --phase P1`, exit 0, on scratch copies (HEAD plus the work
tree's changes). Each distinct command first passed on an unplanted copy. `git status --porcelain` was unchanged
after the run.

| Plant | Row | Break | Caught by |
| :--- | :--- | :--- | :--- |
| P1-01 | S18 | `require example.com/plant v1.0.0` in the root `go.mod` | G-mod: `FAIL go.mod require (S18)` |
| P1-02 | S18 | `replace example.com/plant => ../plant` in the root `go.mod` | G-mod: `FAIL go.mod replace (S18)` |
| P1-03 | S15 | module path `github.com/example/go-schemagen` | G-mod: `FAIL go.mod module path (S15)` |
| P1-04 | S42 | the go-llmprovider-sdk `NOTICE` entry line deleted | G-mod: `FAIL NOTICE entry (S42)` naming it |
| P1-05 | S42 | `LICENSE` deleted | G-mod: `FAIL LICENSE (S42): LICENSE is missing` |
| P1-06 | S38 | a stub `go` first on `PATH` reporting `go1.27.4` | G-mod: `the running Go is go1.27.4` |
| P1-07 | S38 | `toolchain go1.27.5` added | G-mod: `FAIL go.mod toolchain line (S38)` |
| P1-08 | S18 | `bench/go.mod` with a third requirement | G-mod: `example.com/plant v1.0.0 is not one of the ruled requirements` |
| P1-09 | G-ci | `test` dropped from `ci-local` | G-ci: ``FAIL ci.yml runs `make test`, which ci-local does not run`` |
| P1-10 | S23 | `check_sources.py`'s dirty check disabled | `test_check_sources.py`: `FAIL: test_modified_tracked_file_fails` |

Seven of these are the phase's **Plants** list; P1-02, P1-08 (the row map's second S18 plant) and P1-10 (S23) are added.
`test_plants.py` holds the plant no test catches, and expects its FAIL line.

**Other checks seen failing, on a scratch copy.** `make fmt-check` passed unplanted and, with an unformatted
`bad.go` added, exited 2, listing `bad.go`. `make parity` and `make bench-gate` exit 2.

**Gates.** Each CI step, through its make target, with the host it ran on. Every run used `GOTOOLCHAIN=local` and
Go 1.27.5.

| Gate | Command | Host | Exit |
| :--- | :--- | :--- | :--- |
| G-mod | `make module-check` | this macOS machine; `<mutation-host>` (Windows, `PYTHON=python`) | 0 (`check_module: 10 checks passed`); 0 |
| G-test | `make test` | `<mutation-host>` (Windows, `run-on-host`); this macOS machine (`run-heavy`) | 0 (`[no test files]`); 0 (`[no test files]`) |
| G-race | `make race` | `<mutation-host>` (Windows, `run-on-host --race`); this macOS machine (`run-heavy`) | 0; 0 |
| G-vuln | `make vuln` | this macOS machine | 0 (`No vulnerabilities found.`) |
| G-fmt | `make fmt-check` | this macOS machine | 0 |
| G-vet | `make vet` | this macOS machine | 0 |
| G-tidy | `make tidy-check` (`go mod tidy -diff`; no `bench/` yet) | this macOS machine | 0 |
| G-lint | `make lint` (golangci-lint v2.15.0) | this macOS machine | 0 (`0 issues.`) |
| G-records | `make check-records` | this macOS machine | 0 |
| markdownlint | `make markdownlint` | this macOS machine | 0 (`Linting: 18 files`, `0 issues`) |
| G-ci | `make ci-steps-check` | this macOS machine | 0 (12 targets, the same order) |
| test-scripts | `make test-scripts` | this macOS machine | 0 (57 tests) |
| G-plants | `python3 scripts/plants.py --phase P1` | this macOS machine | 0 (10 of 10) |
| G-sources | `python3 scripts/check_sources.py --root <scratch>/src` | this macOS machine | 0 (6 clones clean) |
| actionlint | `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12` (a check of `ci.yml`, not a gate) | this macOS machine | 0 |
| G-ident | `scan_identifiers.py`, and a scan for host aliases, home and scratch paths | this macOS machine | 0 (22 files clean); first 1, one hit in an existing line (below), then 0 after the redaction |

**Not done, and why.** (1) The Linux run (`make module-check test race test-scripts` through `run-on-host --no-wsl
--race` on the Linux host) did not run. `run-heavy` refused it with exit 75: the volume holding that host's Go
build cache had 9.8 GiB free against its 10 GiB floor, and the cache trim freed 0 bytes. It was not retried. By the
2026-12-20 host ruling a phase gates on one host, and the Linux leg belongs to the pre-push run. (2) G-race50: P1
adds no goroutine or timer test. (3) G-v1, G-fuzz, G-mutate and G-parity: their code arrives in P2 and P3. (4) CI
itself: it runs only when the owner pushes. (5) The identifier finding: the second scan, for the fleet's host
aliases, finds one in an existing line of this PLAN, the owner's quoted answer in the mutation-host deviation
entry of 2026-12-22. It came in with commit `3d2cc46`, which is already pushed. This pass did not write that line. On the
owner's ruling the quote is redacted in place, marked as not verbatim, and history is left alone. The scanner was first shown failing on planted lines of each kind.

**Exit.** No blocker. S15, S18, S38's version gate and S42 are tested, as are S10's go line and S23. Every P1 plant is
caught. The owner ratified the five build choices in the deviation entry of 2026-12-23 ("Ratify all five
(Recommended)"). The host alias in the 2026-12-22 mutation-host entry is redacted going forward ("Replace it going
forward (Recommended)"); a re-scan shows 0 hits.

### Phase P1, pass 2 (2026-12-23)

Fixes for the review of pass 1, built on the uncommitted pass-1 tree (HEAD `3337d8d`). Nothing staged or committed.

**1. go.mod parser (Important).** `check_module.py` split lines with `partition(" ")`, so `toolchain<TAB>go1.28.0`,
`replace<TAB>...` and `require(` were skipped. It now tokenizes each line on any white space with `(` and `)` as
tokens of their own and `//` starting a comment, for the root `go.mod` and `bench/go.mod`. Chosen over calling
`go mod edit -json` because the gate must still print every FAIL line when the `go` it checks is the wrong version,
missing or a test stub (the version-gate tests inject stubs), and must not depend on the tool it is gating. The
toolchain's reading is kept as the oracle instead: `test_parser_agrees_with_go_mod_edit` compares the parser with
`go mod edit -json` (`GOTOOLCHAIN=local`) on seven forms (tab toolchain, `require(`, `require<TAB>(`, tab replace,
replace block with versions, quoted module path, single-line require), and skips only when no `go` is on `PATH`.
Red to green, against the pass-1 parser on a scratch copy: 8 tests failed (four oracle subtests, tab toolchain,
`require(`, tab replace, the bench tab forms), 28 pass now. Plants P1-11 (`toolchain<TAB>go1.28.0`), P1-12
(`require(` block) and P1-13 (`replace<TAB>`) are added: against the pass-1 parser all three print `not caught: the
command passed`, against the new one all three are caught.

**2. Silent stops (Minor).** `plants.py`: a failed scratch copy (clone failure, or a copy-over error) is now a FAIL
line naming the plant, and the run goes on; before, a `RuntimeError` ended the run. `check_sources.py`: a manifest
entry that is not an object with a non-empty `name` and `commit` is a FAIL line `manifest entry <n>`, and the
other clones are still checked; before, a `KeyError`. Tests: `test_unclonable_repo_is_a_fail_line_per_plant`,
`test_scratch_copy_failure_does_not_stop_the_run` (ids `x/1` and `x_1` name one scratch directory), and
`test_manifest_entry_missing_name_or_commit_is_a_fail_line`. All three failed against the pass-1 scripts. Plants
P1-14 and P1-15 revert each fix and are caught by those tests.

**3. `make` pin (Minor).** `ci.yml`'s Windows step reads `choco install make --version 4.4.1 --no-progress`;
recorded in the deviation entry of 2026-12-23 (pass 2) as a tightening of build choice (2).

**4. Row S23.** The citation stands; see the same deviation entry. No MADR row is changed.

**Plants: 15 of 15 caught** (`python3 scripts/plants.py --phase P1`, exit 0, this macOS machine); 12 of 15 against the
pass-1 parser and scripts (P1-11 to P1-13 not caught, as intended).

**Gates.**

| Gate | Command | Host | Exit |
| :--- | :--- | :--- | :--- |
| G-mod, G-fmt, G-vet, G-lint, G-tidy, G-vuln, G-ci, G-records, markdownlint, G-sources, actionlint | as in pass 1 | this macOS machine | 0 each |
| test-scripts | `make test-scripts` | this macOS machine, Python 3.14 and 3.12 | 0 (65 tests) |
| G-mod, G-test, G-race, test-scripts, G-ci | `make module-check test race test-scripts ci-steps-check` | Linux machine (`run-on-host --host`, cold build cache) | 0 (65 tests) |
| G-mod | `make PYTHON=python module-check` | Windows laptop | 0 (10 checks) |
| test-scripts | `make PYTHON=python test-scripts` | Windows laptop | 2: 3 failures, see below |
| G-ident | identifier scan | this macOS machine | 0 (22 files, 0 hits; the scanner's self-test also 0) |

**Open, not fixed (stop rule).** On Windows, `make test-scripts` fails 3 of 65 tests, all of pass 1:
`test_valid_module_passes`, `test_s18_bench_module_as_ruled_passes` and `test_s38_version_gate_sets_gotoolchain_local`.
Each builds a stub `go` as a `#!` script, which Windows cannot execute (`%1 is not a valid Win32 application`).
Pass 1 ran only `make module-check` on Windows, so the defect was not seen. Every pass-2 test passes there. The
fix (a stub that Windows can run) is outside this pass's brief, so it is left for the owner to rule.
*Closed by pass 3 below.*

### Phase P1, pass 3 (2026-12-23)

Opened by the deviation entry of 2026-12-23 (P1 pass 3), owner: "Pass 3: Go-built stub (Recommended)". Built on the
uncommitted pass-1 and pass-2 tree (HEAD `3337d8d`), which is kept. Nothing staged or committed.

**Stub design.** `testdata/stubgo/main.go` is a stdlib-only Go program. It is test tooling: `testdata/` is ignored by
the go tool, so it is in no package of the module (`go vet ./...` and `gofmt -l .` stay clean). It answers only
`go env GOVERSION`; any other arguments exit 2. Its behaviour comes from a file the test writes beside the copy
(`<binary>.cfg`): line 1 is the version to report, an optional line 2 `need-gotoolchain-local` makes it report
`go0.0.0` unless `GOTOOLCHAIN` is `local`. The one environment variable it reads is `GOTOOLCHAIN`, and only on that
request. `scripts/testsupport.py` gains `build_stub_go()` (one real `go build` per test run into a temporary
directory, `.exe` on Windows, removed at exit) and `make_stub_go(version, need_gotoolchain_local=False)` (a copy of
the binary plus its `.cfg`). `scripts/test_check_module.py` uses it at both stub sites (`stub_go` and
`test_s38_version_gate_sets_gotoolchain_local`) and no longer writes a `#!` script; a search of `scripts/` finds no
other `#!` stub, so no OS-specific stub remains.

**Red then green.** Red: Windows, pass 2's run of `make PYTHON=python test-scripts`, exit 2, 3 of 65 failing
(the three tests above, `%1 is not a valid Win32 application`). Green: the same command with the new stub, exit 0,
65 tests, on the Windows laptop. macOS and Linux were green before (65) and are green after (65).

**Plants: 17 of 17 caught** (`python3 scripts/plants.py --phase P1`, exit 0, this macOS machine): the 15 of pass 2
plus P1-16 (the stub always reports `go0.0.0`; caught by `test_valid_module_passes`) and P1-17 (the stub's
GOTOOLCHAIN condition inverted; caught by `test_s38_version_gate_sets_gotoolchain_local`).

**Gates.**

| Gate | Command | Host | Exit |
| :--- | :--- | :--- | :--- |
| test-scripts | `make PYTHON=python test-scripts` | Windows laptop | 0 (65 tests) |
| ci-local (all 12 CI targets) | `make PYTHON=python ci-local` | the other Windows laptop | 0 (65 tests) |
| ci-local | `make ci-local` (`run-on-host --no-wsl --race`) | Linux machine | 0 (65 tests) |
| ci-local | `make ci-local` (`run-heavy`) | this macOS machine | 0 (65 tests) |
| plants | `python3 scripts/plants.py --phase P1` | this macOS machine | 0 (17 of 17) |
| G-fmt, G-vet | `gofmt -l .`, `go vet ./...` | this macOS machine | 0, no output |
| G-records, markdownlint, G-ident | see the closing run below | this macOS machine | 0 each |

### Phase P1, pass 4 (2026-12-23)

Opened by the deviation entry of 2026-12-23 (P1 pass 4), owner: "Pass 4: fix all, run script tests on Windows CI
(Recommended)". Built on the uncommitted pass-1 to pass-3 tree (HEAD `3337d8d`), which is kept. Nothing staged or
committed.

**1. A test that passed without the code it tests (Important).** `test_s38_version_gate_sets_gotoolchain_local` now
runs the gate with `GOTOOLCHAIN=auto` in its environment (`CheckModuleTest.gate` takes an `env`), so only the gate's
own override (`running_go`'s `GOTOOLCHAIN=local`) lets the stub report the right version. Red then green, on a scratch
copy with the override deleted and `GOTOOLCHAIN=local` exported as the Makefile does: the pass-3 test exit 0 (vacuous),
the pass-4 test exit 1; with the override in place the pass-4 test passes. Plant P1-18 deletes the override and runs
`make test-scripts`, where the Makefile exports `GOTOOLCHAIN=local`: caught (`FAIL:
test_s38_version_gate_sets_gotoolchain_local`, exit 2). Other tests built on `testsupport.py` were checked for the same
trap: the other stub-`go` tests do not read `GOTOOLCHAIN` (the stub reads it only when its config asks);
`test_repository_passes` runs the real `go`, which no environment value changes for a `go 1.27.5` module on a
go1.27.5 toolchain; the oracle test sets its own `GOTOOLCHAIN`; the sources, CI-steps and plants tests read no
environment variable the Makefile sets. No other test needed a change.

**2. Script tests on every OS (Minor).** `ci.yml`'s last step is split: `check-records markdownlint ci-steps-check`
stays Linux-only, and a new `script tests` step, `shell: bash`, runs `make test-scripts PYTHON="$PYTHON"` with no `if`
on all three operating systems, using the same `PYTHON` the module-check step uses (`python` on `windows-2025`).
`check_ci_steps.py` still reports the same 12 targets in the same order. The PLAN's earlier sentence that CI runs the
script tests on `windows-2025` is struck through and corrected in the deviation entry of pass 3. **Not proved on a
Windows host:** see "Open" below.

**3. Tokenizer comment rules (Minor).** `check_module.py` now splits only on space, tab and carriage return (not other
Unicode white space), starts a `//` comment even in the middle of a word, and splits the file on `\n` alone
(`str.splitlines()` also splits on U+2028). Three forms are added to `test_parser_agrees_with_go_mod_edit`, each
compared with `go mod edit -json`: `require a.example/p v1.0.0//x`, a comment line holding U+2028 before `toolchain
go1.28.0`, and the same inside a trailing comment. Red then green: against the pass-3 parser all three subtests fail
(`'v1.0.0//x' != 'v1.0.0'`; `['go1.28.0'] != []` twice); against the new one they pass.

**4. Malformed plant entry (Minor).** `plants.py` prints `FAIL plant entry <index> (?): malformed: not an object, it is
<type>` for an entry that is not an object, under `--all` and `--phase`, and goes on to the next; a `"plants"` value
that is not a list exits 2 with a message. Tests: `test_non_object_plant_entry_is_a_fail_line_naming_its_index` (four
entry types, both modes) and `test_plants_value_that_is_not_a_list_is_fail`. Red: five failures with `AttributeError:
'str' object has no attribute 'get'` on the pass-3 script; green after.

**Plants: 18 of 18 caught** (`python3 scripts/plants.py --phase P1`, exit 0, this macOS machine): the 17 of pass 3 plus
P1-18.

**Gates.**

| Gate | Command | Host | Exit |
| :--- | :--- | :--- | :--- |
| plants | `python3 scripts/plants.py --phase P1` (`run-heavy`) | this macOS machine | 0 (18 of 18) |
| ci-local (12 CI targets) | `make ci-local` (`run-heavy`) | this macOS machine | 0 (67 tests) |
| ci-local | `make ci-local` (`run-on-host --host <linux> --no-wsl --race`) | Linux machine | 0 (67 tests) |
| test-scripts | `make PYTHON=python test-scripts` (`run-on-host --host <windows>`) | Windows laptop | 0 (67 tests) |
| ci-local (12 CI targets) | `make PYTHON=python ci-local` (`run-on-host --host <windows>`) | Windows laptop | 0 (67 tests) |
| G-records, markdownlint, G-ident | `check_records.py --check-all`, `markdownlint-cli2`, the identifier scan (its self-test also 0) | this macOS machine | 0 each (23 files, 0 hits) |

**Open: none.** The Windows legs first could not run (both laptops timed out on ssh, exit 75, nothing run). Once a
laptop answered they ran and passed: `make test-scripts` and `make ci-local` each exit 0 with 67 tests. This proves
the script tests run on Windows with the same `make` invocation the new `ci.yml` step uses; the step itself runs on
CI.
