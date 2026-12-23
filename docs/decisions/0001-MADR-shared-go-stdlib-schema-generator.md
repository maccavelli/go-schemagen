---
status: "accepted"
date: 2026-12-22
decision-makers: repository owner
---
# Share one Go-stdlib schema generator across the fleet, split out of acp-go-sdk2's generator

*Re-homed 2026-12-22: drafted and accepted as the coordinator repository's 0005 the same day, never pushed there, and moved here as this repository's first record at the owner's word ("Move to go-schemagen as 0001 (Recommended)"). Content unchanged except two links that only resolved in the coordinator.*

## Context and Problem Statement

The fleet has five schema generators and several runtime schema reflectors, written independently. None
cites another, none is importable by another repository, and none has a benchmark. The owner asked for one
shared generator, on 2026-12-22:

> "make the go-acp-sdk2 schema generator the canonical base for any schema generator if at all possible. reuse code. it's a good thing."

> "yeah if we can have a shared, go stdlib, highly effecient and optimized schema generator to share across codebases that would be amazing."

The question: what shape does that shared generator take, how is it cut out of what exists, and in what
order do repositories move onto it without changing the outputs they commit today?

### What exists (survey of 2026-12-22, re-verified at the cited paths)

The survey covered the ten repositories in the fleet registry (`fleet/repos.toml` in the coordinator repository). go-selfupdate-lib,
go-tui-lib and go-shared have no generator. Line counts are non-test and test Go lines, measured with
`testdata/` excluded.

| Repository and path | Direction | Dependencies | Lines (non-test / test) | Keywords | Drift and publish | Importable |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| acp-go-sdk2 `cmd/generate` | schema to Go: structs, unions, enums, `Validate()`, strict decode, defaults, deprecation, method dispatch | stdlib only; own module, `go.mod` has no `require` | 17,152 / 11,362 | about 30, each with one treatment in `internal/model/keywords.go`; any other keyword fails `load.Definition` (`internal/load/load.go`, `UnmarshalJSON`) | output type-checked with `go/types` before any write (`internal/output/check.go`, 550 lines); stage-every-file-then-rename write (`internal/output/write.go`); `TestGeneratedFilesUpToDate`; fuzz (`FuzzBuild`, `FuzzExportedName`) and an in-tree mutation tester (`internal/mutate`) | no: every package is `internal/` |
| go-mcp-lib `cmd/mcpgen` | schema to Go: the MCP protocol package, `encoding/json/v2` with a `Field[T]` presence wrapper | stdlib only; own module | 6,623 / 6,652 | 17 pinned (`internal/model/model.go`, lines 35–57); assertion keywords outside them fail with a pointer (lines 165–180); any other keyword is kept as an annotation (lines 216–222) | `mcpgen check` renders into a scratch directory and compares bytes and inventory, and refuses after an interrupted publication (`check.go`); journaled, recoverable publish (`internal/publish/engine.go` 551 lines, `journal.go` 321 lines); candidate qualification | no: `internal/` |
| go-llmprovider-sdk `authcontract/internal/schemagen` | Go to schema: `reflect` for structs, `go/parser` for enum constants | stdlib only | 425 / 472 | emits `$defs`, `required`, `enum`, `x-nullable`, `x-open-enum`, `x-enum-labels` | `make generate-check` byte-compares a rerun (Python, `scripts/check_generated.py`); writes with `os.WriteFile`; the struct list is hand-kept | no: `internal/` |
| gobble-cli `internal/config/genschema` and `internal/config/schema.go` | Go to schema | google/jsonschema-go | 29 + 104 | `jsonschema.For[Settings]`, then annotated from the `Keys` table: `description`, `default`, `enum`, `minimum`, `maximum`, `minLength`, `pattern`, `minProperties`, `maxProperties`, a type list, `x-gobble-global-only` | compared with `internal/config/testdata/settings.schema.json` by a test; writes with `os.WriteFile` | no |
| mcp-server-magictools `fleet/hfsc/wire/schema_test.go` | Go to schema, inside a test | google/jsonschema-go (test only) | 548 (a test file) | `jsonschema.For[T]`, then post-rules: `pattern`, `minimum`, `maximum`, `enum`, item `enum`, `const`, `minItems`, `maxItems`, `minLength`, `maxLength`, `minProperties` and `maxProperties` (`schema_test.go` lines 159 and 263–264), `not` holding an `enum` outside any union (7 files, for example `schema/StatResult.json` line 26), `propertyNames` (6 files, for example `schema/StatusResult.json` line 136), `contentEncoding` (`schema/WriteParams.json` line 29 and `ReadResult.json`), an inline `$id` in all 23 files, object-level `if`/`then` (`ReadResult.json` only), `null` dropped | `go test -run TestSchemasMatchAppendixA -update` rewrites `schema/*.json`; without `-update` it compares to the committed files and to an independent transcription | no |
| magic-cli-remote `scripts/wiregen.py` | schema to Go and Dart | Python 3.12 stdlib | 2,858 / 1,710 (Python) | restricted subset plus `x-mcr-*` | `--check`, `--check-rev` | out of scope (ruling S16) |

Runtime reflection, schema derived from Go types at start-up, also exists:

| Repository and path | Library |
| :--- | :--- |
| go-mcp-lib `mcp/schema.go` (line 50, `jsonschema.ForType`) | google/jsonschema-go v0.4.3 |
| go-mcp-lib `internal/validation/validation.go` (line 13; `go.mod` v6.0.3): the runtime validator that checks tool arguments against a schema known only at run time | santhosh-tekuri/jsonschema v6 |
| mcp-server-duckduckgo `internal/util/schema.go` (`jsonschema.For[In]`, then patched with `minLength`, `minimum`, `maximum`, `default`, `enum`) | google/jsonschema-go v0.4.3 |
| gobble-cli `tool/tool.go` (`jsonschema.For[In]` and `Resolve` at lines 561–577, `Resolved.Validate` at line 512), and the built-in tools in `tool/builtin/*.go`: gobble's main runtime use | google/jsonschema-go |
| gobble-cli `subagent/tool.go` (`jsonschema:` tags), `acpserver/grants.go`; `mcpclient` appears only in `mcpclient/schema_test.go` (line 418, a test verdict helper) | google/jsonschema-go |
| mcplib `schema/schema.go` (`mcpschema.Derive[In]`), used by mcp-server-recall, -filesystem, -evolve-plan and -go-modernizer; none of these is in the registry | invopop/jsonschema v0.14.0 |

Three facts follow from the table:

* Go struct to schema is written three times, and the hand post-processing in gobble and HFSC repeats the
  same needs: bounds, `pattern`, `enum`, `const`, non-empty, `default`, dropping `null`, and `x-*` marks.
* The `jsonschema:` struct tag the fleet uses carries a description only (gobble-cli `subagent/tool.go`
  lines 75–82; mcp-server-duckduckgo `internal/handler/search/tools.go` lines 48–51).
* google/jsonschema-go stays in go-mcp-lib's module graph whatever go-mcp-lib's own code does:
  `modelcontextprotocol/go-sdk@v1.8.0` requires it (`go mod graph` in go-mcp-lib, 2026-12-22).

### Why acp-go-sdk2's generator is the base

* **Widest keyword set, governed.** Every keyword `load.Definition` reads has one treatment in
  `internal/model/keywords.go`, and `TestKeywordRegistryMatchesLoader` keeps the two in step. The policy is
  acp-go-sdk2's `docs/decisions/0012-MADR-schema-fidelity-framework.md`.
* **It emits what adopters need.** Structs, unions, `Validate()`, strict decode and defaults: the same
  outputs mcp-server-duckduckgo's draft `docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`
  asks a schema to produce.
* **Its output is checked before it is written.** `internal/output/check.go` type-checks the generated
  files with the hand-written package, at the language version of the target `go.mod`, before any file
  is written.
* **Its tests are the strongest.** 11,362 test lines, fuzz targets, and a mutation tester.
* **The plug-in seam already exists.** `cmd/generate/main.go` line 39 is `runWith(args []string, p *model.Protocol)`:
  the protocol table is already a parameter of the engine run.
* **It is stdlib only and deterministic on this host.** Its `go.mod` has no `require` line. A scratch
  clone at `10a8056` regenerated byte-identical output (`git status --porcelain` empty), three runs out of three.

### Why it must be split

* Every package is under `cmd/generate/internal/`, so no other module can import it.
* ACP's protocol is mixed into the engine. About 5,300 of its 17,152 non-test lines sit in files whose
  subject is ACP rather than JSON Schema: the protocol table (`internal/model/protocol.go` 1,208 lines,
  `acp.go` 421, `methods.go` 283), capability gates (`internal/model/gates.go` 738, `internal/emit/gates.go` 341),
  method dispatch (`internal/emit/dispatch.go` 998, `dispatch_helpers.go` 132), and the unstable-schema
  lifecycle (`internal/load/unstable.go` 175, `manifest.go` 504, `promote.go` 275, `internal/emit/unstable.go` 205).
* acp-go-sdk2 emits `encoding/json` v1 (`types_gen.go` imports). go-mcp-lib's generated `protocol/owned.go`
  uses `encoding/json/v2`, `jsontext` and `Field[T]`. One engine has to emit both to keep both outputs
  unchanged.
* acp-go-sdk2's `output.Write` stages every file, then renames each one. A rename failure part-way leaves
  some files replaced and reports which; nothing recovers it. mcpgen's journal does recover it.

## Decision Drivers

* **Go standard library only.** The shared module's `go.mod` has no `require` line. Owner direction, and
  the existing property of both acp-go-sdk2's generator and mcpgen.
* **Reuse.** Lift tested code and its tests; do not rewrite what already passes fuzz and mutation testing.
* **One keyword policy.** One table decides, for every draft 2020-12 keyword, whether it is supported,
  annotated or refused, in both directions (schema to Go and Go to schema).
* **Efficiency measured, not asserted.** No fleet generator has a benchmark today (no `func Benchmark` in any
  of the 103 test files of acp-go-sdk2's generator or mcpgen). Targets are set against a recorded baseline.
* **Drift checks.** A `check` mode that regenerates into scratch and compares bytes, as `mcpgen check` does,
  plus acp-go-sdk2's `go/types` check of the output before any write.
* **Crash-safe publish.** mcpgen's journal: an interrupted write is detected and recovered, never left half done.
* **Adoption without breaking today's outputs.** Byte-identical regeneration of acp-go-sdk2's and
  go-mcp-lib's committed generated files is the parity gate for the engine.

## Considered Options

* Lift and split acp-go-sdk2's generator, and take mcpgen's check and journaled publish as the output layer
* Merge acp-go-sdk2's and mcpgen's engines into one
* Write a fresh engine with both as references

## Decision Outcome

Chosen option: "Lift and split acp-go-sdk2's generator, and take mcpgen's check and journaled publish as
the output layer", because it follows the owner's direction to make acp-go-sdk2's generator the base and
reuse its code. It keeps the widest keyword coverage and the strongest tests. It reuses mcpgen's
crash-safe publish and check layers, which do not depend on mcpgen's model. And it can prove itself by
byte-identical regeneration before anything moves.

### Owner rulings (2026-12-22)

| Question | Ruling, verbatim | What it means here |
| :--- | :--- | :--- |
| Where should the shared generator live? | "New dedicated module (Recommended)" | A new stdlib-only module. The engine is split out of acp-go-sdk2 into load, model, emit and output packages; protocol tables are plug-ins |
| Should it also do Go struct to JSON Schema? | "Both directions (Recommended)" | Schema to Go (types, `Validate`, decode) and Go struct to schema at build time (stdlib `reflect` plus `go/ast`), in one engine with one keyword policy |
| Should generated schemas replace runtime reflection? | "Replace, repo by repo (Recommended)" | Generated, embedded schemas replace google/jsonschema-go and invopop/jsonschema reflection as each repository adopts. mcp-server-duckduckgo is first: its 0020 MADR is being widened to a schema-driven refactor of every search tool. Two later rulings bound it: schemas not known at build time keep their library (row S33), and go-mcp-lib's `AddTool[In, Out]` uses go-schemagen's runtime reflector, not an embedded schema (row S34) |
| What happens to wiregen? | "Leave wiregen alone" | magic-cli-remote's `scripts/wiregen.py` is out of scope |

### Module layout

The new module is importable, so its packages sit outside `internal/`. The names below are working names;
the PLAN fixes them.

| Package | Comes from | Holds |
| :--- | :--- | :--- |
| `load` | acp-go-sdk2 `internal/load`, less the unstable lifecycle | Reading draft 2020-12 documents, `$ref` resolution, refusal of keywords outside the policy, with the JSON pointer and source file |
| `model` | acp-go-sdk2 `internal/model`, less the ACP table | The intermediate model, the one keyword policy table, and the `Protocol` plug-in interface (today's `model.Protocol`, generalised) |
| `emit` | acp-go-sdk2 `internal/emit`, less dispatch | Go emission through `go/ast` (acp-go-sdk2 `docs/decisions/0006-MADR-emit-go-with-go-ast.md`), with two codec profiles: `encoding/json` v1 (acp-go-sdk2) and `encoding/json/v2` with `Field[T]` (go-mcp-lib) |
| `output` | acp-go-sdk2 `internal/output/check.go`; go-mcp-lib `cmd/mcpgen/internal/publish` and `check.go` | The `go/types` check before write, the journaled publish with `recover`, and `check` mode |
| `reflect` (working name) | go-llmprovider-sdk `authcontract/internal/schemagen` as reference | Go struct to schema, at build time and at run time (row S34): `reflect` for shapes, `go/ast` for enum constants and doc comments (build time only), a rule table for constraints, a per-type cache for the run-time entry point, and a codec profile (rows S35 and S36). The output layer takes a per-adopter output profile (row S37) |
| test support | acp-go-sdk2 `internal/enginetest`, `internal/mutate`, the fuzz targets | Moved with the engine, so the module keeps today's test strength |

A plug-in is a Go value, not a runtime-loaded `plugin`. Each adopter keeps a small generator `main` in its
own repository, which imports the engine and passes its table: the ACP table and its unstable lifecycle stay
in acp-go-sdk2, and the MCP generation profile stays in go-mcp-lib. mcpgen's own `load` and `model` packages
retire once go-mcp-lib's parity holds. They are references only, never merged into the engine.

### Keyword policy

The floor is the union of what fleet generators and post-processors use today. No keyword in that set is
refused. Policy: **supported** means the engine generates a Go type, decoding or `Validate` code from it and
the reflector can emit it. **Annotated** means it is carried into emitted schemas and Go doc comments, and
never checked. **Refused** means loading fails with the JSON pointer and source file, and the reflector
never emits it. Adding a refused keyword is an amendment to this record.

| Keyword | Policy | Treatment | Fleet use today |
| :--- | :--- | :--- | :--- |
| `$schema` | supported | Must name draft 2020-12; any other dialect is refused | all |
| `$id` | annotated | Identity for `$ref` resolution; carried into emitted schemas | mcpgen, schemagen, HFSC (inline in all 23 files) |
| `$defs` | supported | One named Go type per definition | all |
| `$ref` | supported | Local and same-module references; remote fetch refused; cycles per row S2 | all |
| `$vocabulary` | supported | A required vocabulary outside 2020-12's core, applicator, validation, meta-data, format-annotation and content is refused (mcpgen's rule) | mcpgen |
| `$comment` | annotated | Dropped from Go | none |
| `$anchor`, `$dynamicRef`, `$dynamicAnchor` | refused | No fleet use | none (mcpgen refuses the dynamic pair) |
| `allOf` | supported | Merged into one type | acp-go-sdk2, mcpgen |
| `anyOf`, `oneOf` | supported | Unions; rows S3 and S5 | acp-go-sdk2, mcpgen |
| `not` | supported, restricted | Two forms only (row S32): a union-variant exclusion, as acp-go-sdk2 uses it; or `not` holding only an `enum` or `const` on a property schema, as HFSC uses it (`not: {enum: [".", ".."]}`), checked by `Validate`. Anywhere else refused | acp-go-sdk2, HFSC (7 files) |
| `if`, `then` | supported, restricted | One shape only (row S14): `if` holds a `const` or `enum` on properties and `then` holds `required`; `Validate` checks it. Any other shape is refused | HFSC; acp-go-sdk2 parses and refuses on built types |
| `else` | refused | No fleet use | none |
| `properties`, `required` | supported | Struct fields; `required` decides presence decoding | all |
| `additionalProperties` | supported | Schema or boolean; `false` makes strict decode refuse unknown members | all |
| `items` | supported | Single schema | all |
| `prefixItems`, `contains`, `minContains`, `maxContains`, `uniqueItems` | refused | No fleet use | none |
| `propertyNames` | supported, restricted | Only string assertions (`minLength`, `maxLength`, `pattern`, `enum`, `const`) on the keys of a map; `Validate` checks every key (row S32). Any other content is refused | HFSC (6 files) |
| `patternProperties`, `dependentSchemas`, `dependentRequired` | refused | No fleet use | none |
| `unevaluatedProperties` | supported, restricted | Union variants only, as acp-go-sdk2; elsewhere refused | acp-go-sdk2 |
| `unevaluatedItems` | refused | No fleet use | none |
| `type` | supported | Single type or a list; a list with `"null"` per row S4 | all |
| `enum`, `const` | supported | Named type with constants; closed unless row S5 opens it | all |
| `minimum`, `maximum` | supported | Enforced by the Go type where it matches the range, else by `Validate` (acp-go-sdk2's treatment); the exact number token is kept (mcpgen's) | acp-go-sdk2, mcpgen, gobble, HFSC, duckduckgo |
| `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` | refused | No fleet use | none |
| `minLength`, `maxLength` | supported | Checked by `Validate` in Unicode code points with `utf8.RuneCountInString`, as acp-go-sdk2 counts `minLength` today (row S13) | acp-go-sdk2 (`minLength`), gobble, HFSC, duckduckgo |
| `pattern` | supported, restricted | Compiled with Go's `regexp` (RE2) at generation time and checked by `Validate`; a pattern RE2 rejects, or that uses any construct outside the tested allow-list, is refused (rows S12 and S39) | gobble, HFSC |
| `minItems`, `maxItems` | supported | Any bound, checked by `Validate`; widens acp-go-sdk2's `minItems: 1` only rule | acp-go-sdk2, mcpgen, HFSC |
| `minProperties`, `maxProperties` | supported | Checked by `Validate` | gobble, HFSC (6 files; `schema_test.go` lines 159 and 263–264) |
| `title` | annotated | Names a type where acp-go-sdk2 does today | acp-go-sdk2, gobble |
| `description` | annotated | Go doc comment | all |
| `default` | supported | Applied on decode and encode (acp-go-sdk2's treatment); the reflector emits it from the rule table | acp-go-sdk2, gobble, duckduckgo |
| `deprecated` | annotated | Go `Deprecated:` comment | acp-go-sdk2 |
| `readOnly`, `writeOnly`, `examples` | annotated | Carried only | none |
| `format` | supported on integer and number, annotated on string | Integer and number formats choose the Go type (acp-go-sdk2's `integerFormats`, `numberFormats`) | acp-go-sdk2 |
| `contentEncoding`, `contentMediaType` | annotated | Carried only; the reflector emits `contentEncoding: base64` for `[]byte` (row S35) | HFSC (`contentEncoding` in `WriteParams.json` line 29 and `ReadResult.json`); wiregen (out of scope) |
| `contentSchema` | refused | No fleet use | none |
| `discriminator` | supported | Union tag property (OpenAPI form) | acp-go-sdk2 |
| `x-*` | refused unless registered | Row S6 | acp-go-sdk2, schemagen, gobble |

### Reflector: Go type forms and codec profile

The reflector takes a codec profile, `json-v1` (`encoding/json`) or `json-v2` (`encoding/json/v2`), the same two
profiles `emit` has (row S36). The profile's codec decides what a Go value looks like on the wire, and the schema
describes that. One form has one outcome per profile (row S35). Every outcome below is pinned by a round-trip case:
encode a sample value with the profile's codec and check it against the reflected schema through the generated
`Validate`. If the codec's output fails its own schema, the outcome in this table is wrong and this record is amended.

| Go form | Outcome (both profiles unless a profile is named) |
| :--- | :--- |
| Embedded struct, no name in its tag; v2 `inline` | Fields flattened into the parent as the profile's codec does, with the codec's rule for a name clash. An embedded pointer is flattened and its fields are optional. An embedded struct with a name in its tag is a nested property |
| `map[string]T`, or a named string kind as key | Object, `additionalProperties` the schema of `T` |
| `map[K]T`, `K` an integer kind | Object, `additionalProperties` the schema of `T`, `propertyNames` `{"pattern": "^-?[0-9]+$"}` (unsigned kinds `^[0-9]+$`), the codec writing such keys as decimal strings |
| `map[K]T`, `K` implements `encoding.TextMarshaler` | Object, `additionalProperties` the schema of `T`, no key assertion |
| `map[K]T`, any other `K` | Fails with `Type.Field` and the kind (row S20) |
| `map[string]any` | `{"type": "object"}`, open. The one `any` form allowed: any other `any` or interface with no rule-table schema fails (row S20) |
| `[]byte` | `type: string`, `contentEncoding: base64`. Any other byte array fails unless the rule table names its schema |
| Implements `encoding.TextMarshaler` and no JSON marshaler, not a map key | `type: string` |
| Implements a JSON marshaler (v1 `MarshalJSON`, v2 `MarshalJSONTo`) | Custom codec: fails unless the rule table names the type's schema, as go-mcp-lib's `TypeSchemas` entry does today |
| `json.Number` | `type: number`, a built-in rule, as go-mcp-lib's `mcp/schema.go` line 50 maps it |
| `time.Time` | `type: string`, `format: date-time` |
| `time.Duration` | v1: `type: integer`. v2: `type: string`, and `type: integer` with the `format:nano` option |
| Unsigned integer kinds | `type: integer`, `minimum: 0`. A width bound comes only from the rule table |
| Signed integer kinds, floats | `type: integer`, `type: number` |
| Instantiated generic type | Reflected as its concrete type. Its `$defs` name is `reflect.Type.Name()` with every rune outside `A-Za-z0-9_` replaced by `_`; a name collision fails naming both types. v2 `Field[T]` is an optional property of `T`, nullable by row S4 |

Tag options (row S36), by profile:

| Option | `json-v1` | `json-v2` |
| :--- | :--- | :--- |
| name, `omitempty`, `omitzero`, `-` | supported: name, optional property, optional property, absent | supported, the same |
| `string` | integer kinds: `type: string` with `pattern: ^-?[0-9]+$` (unsigned `^[0-9]+$`); `bool`: `type: string`, `enum: ["true", "false"]`; any other kind fails | the same |
| `inline` | not a v1 option: fails | supported, as an embedded struct |
| `case:ignore`, `case:strict` | not a v1 option: fails | supported; decode only, so the schema does not change |
| `format:` | not a v1 option: fails | `time.Time` `RFC3339`; `time.Duration` `nano`; `[]byte` `base64` or `base64url` (`contentEncoding` with that value). Any other value fails |
| `unknown`, and every other option | fails with `Type.Field` and the tag (row S7) | the same |

### Tool-schema output profile

The engine also emits MCP `Tool.inputSchema`s. An MCP client hands that schema to an LLM provider, so a tool
schema must hold only what the providers' tool calling accepts. The keyword policy above governs what the
engine can read and generate. The tool profile is a narrower set: what may appear in a published
`inputSchema`. The owner's direction for adding it, 2026-12-22: "Sure I want to build a solid generator".

#### Sources, read 2026-12-22

Every provider cell comes from that provider's own documentation, read on 2026-12-22, or from
go-llmprovider-sdk's recorded live responses. A cell marked *inferred* was not read as stated.

| Key | Source |
| :--- | :--- |
| O1 | OpenAI, Structured Outputs, "Supported schemas": <https://developers.openai.com/api/docs/guides/structured-outputs> |
| O2 | OpenAI, Function calling (strict mode, Responses normalisation): <https://developers.openai.com/api/docs/guides/function-calling> |
| O3 | OpenAI API reference, Chat Completions `tools` (function `name`, `description`, `parameters`, `strict`): <https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create> |
| A1 | Anthropic, Structured outputs schema rules (shared by JSON outputs and strict tool use): <https://platform.claude.com/docs/en/build-with-claude/structured-outputs/schema-rules> |
| A2 | Anthropic, Structured outputs on later models, "Schema keywords": <https://platform.claude.com/docs/en/build-with-claude/structured-outputs/later-models> |
| A3 | Anthropic, Define tools (`name`, `description`, `input_schema`): <https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools> |
| G1 | Gemini Interactions API reference, function tool `parameters` ("a subset of JSON Schema"; the ignored keywords): <https://aistudio.google.com/api-reference/interactions> |
| G2 | Gemini, Function calling (Interactions): <https://aistudio.google.com/docs/function-calling> |
| G3 | Gemini, Structured output (the JSON Schema subset): <https://aistudio.google.com/docs/structured-output> |
| G4 | Gemini API reference, `FunctionDeclaration` and `Schema` (generateContent): <https://aistudio.google.com/api-reference/caching> |
| X1 | xAI, Function calling: <https://docs.grok.com/docs/guides/function-calling> |
| X2 | xAI, Structured outputs ("Tool schemas follow the same JSON Schema support rules"): <https://docs.grok.com/docs/guides/structured-outputs> |
| M1 | MCP specification 2026-07-28, Tools: <https://modelcontextprotocol.io/specification/2026-07-28/server/tools> |
| M2 | MCP specification 2026-07-28, JSON Schema usage and `$ref` resolution: <https://modelcontextprotocol.io/specification/2026-07-28/basic/index> |
| L | go-llmprovider-sdk `docs/decisions/0084-MADR-typed-error-for-a-refused-tool-schema.md`, provider table and seventh amendment (live fixtures under `llmprovider/internal/wire/testdata/toolschema-0084/`, recorded 2026-11-21) |

Not in the matrix: the Chat Completions gateways go-llmprovider-sdk drives (Hugging Face, Together, Ollama,
Kilo, OpenCode Zen chat, `chatcompat`). The three pages read list no JSON Schema keywords; Kilo's and Zen's were not read
(<https://huggingface.co/docs/inference-providers/guides/function-calling>, <https://docs.together.ai/docs/function-calling>,
<https://docs.ollama.com/capabilities/tool-calling>); Hugging Face says strict mode "is not supported by all
providers". Each accepted a non-object root live (L, fixtures F8 and F11 to F14). Every cell for them is unknown.
OpenAI without `strict` is not a column either. Chat Completions stays non-strict by default. Responses
"will attempt to normalize your schema into strict mode when possible" and otherwise falls back (O2).
OpenAI documents no keyword list for non-strict use.

#### What go-llmprovider-sdk does to a tool schema today (HEAD `1798f87`)

* `wire.ToolSchema` (`llmprovider/internal/wire/tools.go` lines 23–28) sends the schema unchanged, except
  that a nil or `null` schema becomes `{"type":"object","properties":{}}`.
* Every route passes it through `ToolSchema` unchanged. Responses: `tools.go` line 54 and `responses/responses.go`
  line 337. Messages: `tools.go` line 116. Chat Completions: `chatcompletions/chatcompletions.go` line 396.
  Gemini Interactions: `providers/gemini/gemini.go` line 384. OpenCode's generateContent route:
  `providers/opencode/opencode.go` line 941.
* `strict` is sent only when the caller sets it (`tools.go` lines 58–60 and 119–121).
* `closedSchema` (`messages/structured.go` lines 26–37, `closeObjects` lines 48–73) adds `additionalProperties: false`
  to every object that sets none. It runs only when a forced tool choice is sent as structured outputs on the
  Messages wire (`messages/toolchoice.go` line 80; go-llmprovider-sdk 0034-MADR D8). Ordinary tool definitions
  are not closed. This corrects the premise that the SDK already closes tool schemas.
* The SDK rewrites, drops and resends nothing on a refused schema (go-llmprovider-sdk 0084-MADR D5). It
  classifies the refusal instead.

#### Keyword by provider

Columns: **OA-S** OpenAI with `strict: true`. **AN-S** Anthropic strict tool use (A1 covers Claude 5.5
and earlier; A2 adds refusals on later models). **AN-N** Anthropic `input_schema` without `strict`.
**GM-I** Gemini Interactions `parameters`, which go-llmprovider-sdk's Gemini provider sends. **GM-G** Gemini
generateContent `parameters` (an OpenAPI Schema object), which OpenCode's Google route sends. **xAI** Grok;
tool calls are strict (X2). **MCP** the 2026-07-28 specification. **Profile** is the default tool profile.

| Keyword | OA-S | AN-S | AN-N | GM-I | GM-G | xAI | MCP | Profile |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| Root `type: "object"` | supported, required (O1) | supported; a non-object root rejected (L, F4) | supported; a non-object root rejected (L, F4) | supported, required (G2) | supported; a root string rejected (L, F7) | supported, required (X1) | "a valid JSON Schema object"; every documented form is `type: "object"` (M1) | required |
| Root `anyOf`, `oneOf`, `allOf` | rejected (O1) | rejected (*inferred* from AN-N) | rejected: "does not support oneOf, allOf, or anyOf at the top level" (L) | rejected (G2) | unknown (L) | supported when every branch is an object (X1) | supported (M2) | refused |
| `properties`, `required` | supported; every property must be required (O1, O2) | supported; optional ones count toward a limit (A1) | supported (A3) | supported (G2) | supported (G4) | supported (X2) | supported | supported |
| `additionalProperties: false` | required on every object (O1, O2) | required on every object (A1) | unknown | supported (G3; G1 does not list it as ignored, *inferred*) | rejected: no such `Schema` field (G4); `Unknown name "additionalProperties"` (L) | supported; the default when `properties` is set (X2) | supported; recommended for a tool with no parameters (M1) | emitted on every object (row S27) |
| `additionalProperties` true or a schema | rejected (O1) | rejected (A1) | unknown | supported (G3) | rejected (G4) | supported (X2) | supported | refused |
| `anyOf` below the root | supported; each branch in the subset (O1) | supported, not in the same object as `type` or `properties` (A1) | supported (L) | supported without a sibling `type` (G2, G3) | supported (G4) | supported (X2) | supported | supported, without a sibling `type` or `properties` |
| `oneOf` | unknown: in neither the supported nor the unsupported list (O1) | rejected: "use `anyOf` instead" (A1) | unknown | treated as `anyOf` (G3) | unknown: no `Schema` field (G4) | supported; exclusivity not enforced (X2) | supported | refused; written as `anyOf` |
| `allOf` | rejected (O1) | supported, with conflict limits (A1) | unknown | ignored (G3) | unknown: no `Schema` field (G4) | supported (X2) | supported | refused |
| `not` | rejected (O1) | rejected (A1) | unknown | unknown | unknown | ignored (X2) | supported | refused |
| `if`, `then`, `else` | rejected (O1) | unknown: not listed (A1) | unknown | unknown | unknown: no `Schema` field (G4) | ignored: "accepted but not enforced" (X2) | supported; validators SHOULD bound its cost (M2) | refused |
| `$defs`, local `$ref` | supported (O1) | supported; an external `$ref` rejected (A1) | unknown | supported (G2, G3) | unknown: no `Schema` field (G4) | supported (X2) | supported; a network `$ref` MUST NOT be fetched by default (M2) | supported, local only |
| Recursive `$ref` | supported (O1) | rejected through `$defs`; `"$ref": "#"` accepted but yields an empty or invalid value on Claude 5.5 and earlier (A1) | unknown | supported when the recursive reference is optional or nullable (G2, G3) | unknown | supported (X2) | supported | refused |
| `enum` | supported, 1,000 values at most (O1) | supported; strings, numbers, booleans or nulls only (A1) | supported (A3) | supported (G2, G3) | strings only (G4) | supported (X2) | supported | supported; string, number or boolean values |
| `const` | supported (*inferred*: O1 counts `const` values in its size limit) | supported (A1) | unknown | unknown | unknown: no `Schema` field (G4) | supported (X2) | supported | written as a one-value `enum` |
| `type` list with `"null"` | supported; the documented form of an optional field (O1) | supported; counts as a union parameter (A1, A2) | unknown | supported (G3) | rejected (*inferred*: `type` takes one value; `nullable` is the field, G4) | unknown | supported | row S28 |
| OpenAPI `nullable` | unknown | rejected on later models (A2) | unknown | unknown | supported (G4) | unknown | not a 2020-12 keyword | refused |
| `pattern` | supported (O1) | supported, without back-references, look-around or `\b` (A1) | unknown | unknown: not in G3, not among G1's ignored keywords | supported (G4) | supported; back-references, `\p{...}` and `\b` rejected (X2) | supported | refused (row S25) |
| `format` | `date-time`, `time`, `date`, `duration`, `email`, `hostname`, `ipv4`, `ipv6`, `uuid` (O1) | O1's list plus `uri` (A1) | unknown | `date-time`, `date`, `time` (G3) | ignored: "most do not trigger any special functionality" (G4) | listed values enforced, others ignored (X2) | annotation | `date-time`, `date`, `time` only |
| `minimum`, `maximum` | supported (O1) | rejected (A1) | unknown | supported (G3) | supported (G4) | supported (X2) | supported | refused (row S25) |
| `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` | supported (O1) | rejected (A1) | unknown | unknown | unknown: no `Schema` field (G4) | exclusive bounds supported; `multipleOf` ignored (X2) | supported | refused (already refused by the keyword policy) |
| `minLength`, `maxLength` | supported (O1) | ignored: "accepts ... but doesn't enforce" (A1) | unknown | ignored (G1) | supported (G4) | supported (X2) | supported | supported; generated `Validate` enforces them |
| `minItems`, `maxItems` | supported (O1) | `minItems` 0 or 1 only; any other array bound rejected (A1) | unknown | supported (G3) | supported (G4) | supported (X2) | supported | `minItems` 0 or 1 only; `maxItems` refused (row S25) |
| `default` | unknown: not discussed (O1) | supported (A1) | unknown | unknown | ignored: kept so senders "don't get unknown-field errors" (G4) | supported (*inferred*: used in X1's examples) | annotation | refused until the unknown cells are settled (row S25) |
| `description` | supported (O3) | supported (A1) | supported (A3) | supported (G1) | supported (G4) | supported (X1) | supported (M1) | supported |
| `title` | unknown | supported as an annotation (A1) | unknown | supported (G3) | supported (G4) | unknown | supported | refused (not emitted) |
| `x-*` | unknown | rejected on later models, naming the keyword, including an MCP server's schema sent as a strict tool (A2) | unknown | unknown | rejected (*inferred* from L's unknown-name refusal) | unknown | `x-mcp-header` defined (M1) | refused; `x-mcp-header` only in a declared profile |
| `$schema` | unknown | unknown | unknown | unknown | unknown | unknown | absent means 2020-12 (M2) | not emitted |

Limits, as documented:

| Limit | OpenAI | Anthropic | Gemini | xAI | MCP |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Nesting depth | 10 levels (O1) | no number; a grammar too large returns 400 "Schema is too complex for compilation." and compilation stops at 180 s (A1) | no number; "very large or deeply nested schemas may be rejected", 400 `INVALID_ARGUMENT` (G2, G3) | not stated (X1, X2) | implementations SHOULD bound depth and subschema count (M2) |
| Size of one schema | 5,000 object properties per root and per definition; 120,000 code points of property names, definition names and `enum`/`const` strings; 1,000 `enum` values; 15,000 code points when an `enum` has over 250 values (O1) | as above (A1) | not stated | not stated | not stated |
| Per request | no tool maximum; "fewer than 20 functions" as a soft suggestion (O2) | Claude 5.5 and earlier: 20 strict tools, 24 optional parameters and 16 union-typed parameters across all strict schemas; later models: 256 strict tools (A1) | "10-20 tools maximum" as a best practice (G2) | 1,000 tools, over it a 400 (X1; L recorded 350 on 2026-11-17) | none |
| Tool name | `a-z`, `A-Z`, `0-9`, `_`, `-`, 64 at most (O3) | `^[a-zA-Z0-9_-]{1,128}$` (A3) | adds `.` and `:`, 128 at most (G4) | not stated | SHOULD be 1 to 128 of `A-Z`, `a-z`, `0-9`, `_`, `-`, `.` (M1) |
| Tool description | optional, no limit stated (O3) | no limit stated; "at least 3–4 sentences" advised (A3) | required on generateContent, no limit stated (G4) | optional, no limit stated (X1) | optional (M1) |

#### The default profile

The default profile is the intersection of what every default target accepts. The default targets are OA-S,
AN-S, AN-N, GM-I, xAI and MCP; GM-G is row S31. An unknown cell counts as not accepted. An accepted but
ignored keyword (`minLength` on AN-S, `minLength` on GM-I) stays in, because the generated `Validate`
enforces it. The result:

* The root is `type: "object"`, not nullable, with no root `anyOf`, `oneOf` or `allOf`.
* Allowed: `type` (one type, or the nullable form of row S28), `properties`, `required`,
  `additionalProperties: false` on every object, `items` as one schema, `anyOf` below the root without a sibling
  `type` or `properties`, local non-recursive `$defs` and `$ref`, `enum` of strings, numbers or booleans, `const` written
  as a one-value `enum`, `format` of `date-time`, `date` or `time`, `minLength`, `maxLength`, `minItems` of 0 or 1,
  and `description`.
* Size: at most 10 levels of nesting, 5,000 properties per root or definition, 1,000 `enum` values, and O1's
  string totals (row S26).
* Everything else, including every engine-registered `x-*`, is outside the profile (row S25).

**A wider profile.** An adopter's plug-in declares its targets by name. The profile is then the intersection of
those targets' columns. A server whose hosts reach only OpenAI and xAI may, for example, declare those two and
publish `pattern`, `minimum` and `maximum`. A declared profile never exceeds the keyword policy above.
`x-mcp-header` is allowed only in a declared profile that names it. The adopter's own MADR records which
targets it declares and why.

#### Conditional inputs (`if` / `then` / `else`)

Refused in every tool profile. OpenAI's strict subset rejects `if`, `then` and `else` (O1). xAI accepts them
but does not enforce them (X2). Anthropic and Gemini do not document them (A1, A2, G1 to G4). One provider
rejecting them is enough to keep them out of the default intersection. An ignored keyword is a published
constraint that no model is held to.

The expected substitute, `oneOf` with a discriminator, needs one correction. Anthropic's strict tool use
rejects `oneOf` ("use `anyOf` instead", A1), and OpenAI's supported list names `anyOf`, not `oneOf` (O1).
OpenAI, Anthropic and Gemini also reject a union at the root (O1, L, G2). A tool with conditional inputs
therefore takes one of two forms:

* A property, not the root, whose value is an `anyOf` of closed object branches. Each branch carries the same
  discriminator property with a one-value `enum`.
* One flat object, with the dependency between fields checked by the handler's generated `Validate`, and stated
  in the tool's `description`.

Row S14's one-shape `if`/`then` rule stays as decided, for non-tool protocol schemas only (HFSC's wire
schemas). It never applies to an `inputSchema`.

#### Questions ruled by the owner, 2026-12-22

Each question below was ruled on 2026-12-22, and the option marked *chosen* is the ruling. The state table records
each as a decided row.

* **S25, a keyword outside the profile.** Ruled: "Refuse; move it to a check (Recommended)".
  1. *Refuse at generation time (chosen).* The error names the tool, the JSON pointer, the keyword, and the
     targets that reject it or leave it undocumented. The adopter's fix is to mark the constraint handler-only: `Validate`
     enforces it, and the published schema leaves it out. Cost: adopters re-mark constraints by hand
     (mcp-server-duckduckgo's `minimum`, `maximum` and `default`; gobble's `pattern`) and state them in descriptions.
  2. *Lower automatically.* Drop the keyword from the published schema, keep it in `Validate`, and append a
     sentence to the property's description, as Anthropic's SDK helpers do (A1, "Most SDK helpers can transform
     a schema"). Cost: the generator writes prose, and a schema silently differs from its source.
  3. *Emit as written.* Rely on the providers, and on go-llmprovider-sdk's typed refusal (0084-MADR). Cost:
     a strict tool fails on Anthropic at request time, every turn, and an ignored keyword is never enforced.
* **S26, provider limits on depth and size.** Ruled: "OpenAI per tool + Anthropic totals (Recommended)".
  1. *Check every tool against O1's numbers at generation time, and check a server's whole tool list against
     Anthropic's per-request strict limits (20 tools, 24 optional and 16 union parameters) when the adopter marks
     its tools strict (chosen).* Cost: a counting pass per tool and per server.
  2. *Check each tool against O1's numbers only.* Cost: a server whose host sends its tools as strict meets
     Anthropic's 400 at request time.
  3. *No checks.* Cost: an oversized schema is found by a provider's 400 during a conversation.
* **S27, strict-mode closing of objects.** Ruled: "Close all, keep optional fields (Recommended)".
  1. *Emit `additionalProperties: false` on every object and keep optional properties optional (chosen).*
     OA-S, AN-S and xAI accept it, and MCP recommends it for a tool with no parameters. Cost: OpenAI strict also
     needs every property required, so a tool with an optional property runs non-strict on OpenAI. Responses
     falls back on its own (O2). Gemini generateContent refuses the keyword (row S31).
  2. *Fully strict-ready: close every object and make every property required, with optional ones nullable.*
     Cost: a handler can no longer tell absent from null, and each nullable property counts toward
     Anthropic's 16 union parameters (A1).
  3. *Leave objects open and let each client close them.* Cost: go-llmprovider-sdk does not close tool
     definitions (its `closedSchema` covers only the structured-outputs fallback), so strict calls fail.
* **S28, nullable as a type array or as `anyOf` with null.** Ruled: "[T,\"null\"], anyOf for enum/const (Recommended)".
  1. *`"type": [T, "null"]` for a plain scalar or object, and `anyOf` with a `{"type": "null"}` branch when the
     schema has `enum` or `const`, as A2 directs; never OpenAPI `nullable` (chosen).* This matches row S4's
     reflector rule. Cost: two forms to emit and test; GM-G needs the SDK's lowering.
  2. *Always `anyOf` with a null branch.* Cost: larger schemas, and an `anyOf` wrapper wherever a type list
     would do.
  3. *OpenAPI `nullable: true`.* Cost: Anthropic's later models reject it (A2), and it is not 2020-12.
* **S29, description length.** No provider documents a limit (O3, A3, G4, X1, M1). Ruled: "No cap; refuse empty; report sizes (Recommended)".
  1. *No length cap. Refuse an empty tool description, since Gemini's generateContent requires one (G4).
     Report each tool's description and schema size in `check` output (chosen).* Cost: small.
  2. *A house cap on description length.* Cost: the number has no source and would be invented.
  3. *Nothing.* Cost: an empty description reaches a route that requires one.
* **S31, Gemini's generateContent route (an OpenAPI Schema, not JSON Schema).** Ruled: "Outside defaults; SDK lowers it (Recommended)".
  1. *Leave it out of the default targets. Its lowering (no `additionalProperties`, a type list made `nullable`)
     belongs to go-llmprovider-sdk, under a new SDK record that amends its 0084-MADR D5 (chosen).* Cost:
     one SDK record. Until it lands, OpenCode Zen's Google route refuses closed schemas, as recorded on 2026-11-21 (L).
  2. *Include it in the intersection.* Cost: no `additionalProperties: false` and no type lists, so OpenAI
     and Anthropic strict use become impossible, and MCP's recommended no-parameter form is lost.
  3. *Publish a second schema per tool for that route.* Cost: MCP carries one `inputSchema` per tool, so
     the second copy has nothing on the wire to carry it.

### Efficiency

Baseline, measured 2026-12-22 on this macOS arm64 host, Go 1.27.5. The source was a scratch clone of
acp-go-sdk2 at `10a80569eb84ead53cb28224408709919131dde5`, with the generator built first and then run as
`generate -schema schema -out .`:

| Measure | Value |
| :--- | :--- |
| Wall time, three runs | 2.30 s, 2.05 s, 1.73 s (user 1.56–1.61 s, sys 0.95–0.99 s) |
| Peak resident memory (first run) | 104,808,448 bytes |
| Input | 203 stable `$defs`; five schema files, 853,727 bytes |
| Output | six files, 32,609 lines, 1,117,284 bytes (`types_gen.go` 26,375 lines, 878,729 bytes) |
| End-to-end time per stable definition | about 8.5–11.3 ms, including the unstable pass and the `go/types` check, which this run cannot separate |
| Determinism | byte-identical to the committed files after each run |

Not measured: go-mcp-lib's mcpgen, any generated validator, and any adopter's `tools/list`. No fleet
generator has a benchmark.

Benchmarks the shared module carries, each with a baseline recorded before engine changes. Runs go through
`run-on-host`, one at a time per host.

| ID | Benchmark | Reports | Target |
| :--- | :--- | :--- | :--- |
| E1 | End-to-end regeneration of acp-go-sdk2 and of go-mcp-lib's protocol package | ns/op, B/op, allocs/op | No more than 10% slower than the lifted code's baseline on the same host; byte-identical output |
| E2 | Generation per schema: load, model and emit of each definition of a fixed corpus, without the `go/types` check | ns per definition | Recorded; a regression of more than 10% fails the benchmark gate |
| E3 | Generated `Validate` on a fixed corpus of valid and invalid values from acp-go-sdk2's test data and the first adopter's inputs | ns/op, allocs/op | Zero allocations for a valid value is the target. If the baseline shows otherwise, the gap is recorded and decided in the PLAN, not assumed |
| E4 | Generated decode against plain `encoding/json` on the same corpus | ns/op, allocs/op, ratio | Recorded |
| E5 | `tools/list` in mcp-server-duckduckgo, before (reflection at registration) and after (embedded bytes) | p50 and p99 latency over a fixed number of calls | No schema reflection left on the start-up or `tools/list` path; latency recorded |
| E6 | Run-time reflector, cold: reflect each type of a fixed corpus (go-mcp-lib's `AddTool` types, gobble's built-in tool input types, duckduckgo's search inputs) with an empty cache, against `jsonschema.ForType` from google/jsonschema-go v0.4.3 on the same types, in the nested `bench/` module (see Amendments) | ns/op, B/op, allocs/op per type, and the ratio | No more than 10% slower than google/jsonschema-go on ns/op, and no more allocations (row S34) |
| E7 | Run-time reflector, warm: the same corpus, every type already cached | ns/op, allocs/op | Zero allocations per call is the target. If the baseline shows otherwise, the gap is recorded and decided in the PLAN, not assumed |
| E8 | Run-time reflector under contention: the warm corpus from `GOMAXPROCS` goroutines on a shared cache | ns/op at 1, 2 and `GOMAXPROCS` goroutines | Recorded; the cache-hit path takes no exclusive lock (a test counts reflector invocations, which must be one per type) |

**Corpus, runs and noise (row S43).** The corpus for E1 to E8 is committed in the shared module under
`testdata/bench/`, with a manifest of file names and SHA-256 digests that the benchmark gate checks first. Each
benchmark ~~runs 10 times with `-count=10`~~ runs 11 times with `-count=11` and the first run is discarded as a
warm-up (amendment of 2026-12-22 below), on one host, one run at a time (`run-on-host`). The result is the median
of the remaining 10.
A gate compares medians with the committed baseline recorded on the same host: a median more than 10% above the
baseline fails. If the spread of the remaining 10, (maximum minus minimum) over the median, exceeds 10%, the set is
rerun once; a second noisy set fails the gate as unmeasurable, never as a pass. A target marked *recorded* still has a committed
baseline entry, and the gate fails when the entry is missing.

The comparison tooling stays inside the standard-library rule. The PLAN names it.

### Adoption order

Each adoption is its own MADR and PLAN in the adopting repository, under that repository's gates. This
record decides only the order and the parity rule.

1. **acp-go-sdk2**: the lifted engine with the ACP table as a plug-in regenerates every committed generated
   file byte-identically, and acp-go-sdk2's own generator tests pass against it.
2. **go-mcp-lib mcpgen**: the engine with the MCP profile regenerates `protocol/` byte-identically,
   `mcpgen check` passes, and mcpgen's model and emit packages retire. In the same adoption, `AddTool[In, Out]`
   infers its tool schemas through go-schemagen's run-time reflector, and `mcp/schema.go` no longer imports
   google/jsonschema-go (row S34). go-mcp-lib keeps modelcontextprotocol/go-sdk and its run-time validator,
   santhosh-tekuri/jsonschema v6 (row S33). The adoption record lists every `AddTool` schema that differs from
   today's jsonschema-go output, and the owner rules on each difference (row S22).
3. **mcp-server-duckduckgo**: the first replacement of runtime reflection. Every search tool's input schema
   is generated and embedded, under its widened 0020 MADR. google/jsonschema-go leaves its own code.
4. **gobble-cli**: `internal/config/genschema`, then gobble's main runtime use, `tool/tool.go` (`For`, `Resolve`,
   `Resolved.Validate`) with `tool/builtin/*.go`, then `subagent/tool.go` input schemas and `acpserver/grants.go`.
   The adoption record decides, per tool, between an embedded schema and the run-time reflector (row S34).
   Remote MCP tool schemas in `mcpclient` and subagent report schemas are not known at build time and stay
   as they are (row S33).
5. **go-llmprovider-sdk**: `authcontract/internal/schemagen` moves to the reflector. The committed
   `authcontract.schema.json` stays byte-identical, because wiregen imports it.
6. **mcp-server-magictools HFSC**: `fleet/hfsc/wire/schema_test.go` gives way to the reflector, under rows S12–S14, S32, S37 and S39. Its 23 committed files regenerate byte-identically through the HFSC output profile.
7. **mcplib servers**: `mcplib` and the servers that use `mcpschema.Derive`. They are not in the registry
   and are registered first.

## Consequences

* Good, because one engine, one keyword policy and one test suite replace five generators and two runtime libraries.
* Good, because the lifted code keeps acp-go-sdk2's fuzz and mutation tests and gains mcpgen's crash-safe publish.
* Good, because byte-identical parity makes the move provable, and reversible, before any adopter's output changes.
* Good, because embedded schemas remove reflection from MCP servers' start-up and `tools/list` paths, and
  E5 measures the effect.
* Neutral, because go-mcp-lib keeps modelcontextprotocol/go-sdk (standing ruling), which requires
  google/jsonschema-go. Replacing go-mcp-lib's own reflection removes a direct import, not the module.
* Neutral, because the new repository, which the owner created (row S15), stays empty until its scaffold commit, and no code moves before that.
* Bad, because acp-go-sdk2's generator becomes an importer of an external module: an engine fix is a
  release of the shared module, then a bump in each adopter.
* Bad, because two codec profiles (`encoding/json` v1 and v2) must be kept in the engine for as long as
  both adopters use them.
* Bad, because until adoptions 4 and 6, gobble and HFSC keep their hand post-processing.
* Bad, because the run-time reflector (row S34, not the recommended option) makes go-schemagen a run-time
  dependency of MCP servers and a public run-time API. That API, its cache and its speed against jsonschema-go are
  obligations of the module (benchmarks E6 to E8), and the cache is process memory that is never evicted, one
  entry per distinct type.
* Good, because go-mcp-lib's `AddTool` stops importing google/jsonschema-go and shares one reflector, one keyword
  policy and one set of form outcomes (rows S35 and S36) with the build-time path.
* Neutral, because schemas not known at build time (remote MCP tools, subagent report schemas, go-mcp-lib's
  santhosh-tekuri validator) keep their libraries (row S33), so google/jsonschema-go and santhosh-tekuri/jsonschema
  stay in the fleet's module graphs.
* Neutral, because go-schemagen stays at v0 until parity holds (row S40), so adopters pin an exact version and
  expect breaking changes between minors until then.
* Bad, because the per-adopter output profiles (row S37) keep each adopter's present bytes, HTML escaping and
  key order included, and the engine carries those options for as long as the adopter does.

## Confirmation

* The new module's root `go.mod` has no `require` line; a gate fails the build on any. The nested `bench/` module is the one exception: its `go.mod` requires only `github.com/google/jsonschema-go` v0.4.3 and this module itself through a local `replace`, and the root gate fails if the root `go.mod` requires anything.
* Parity: regenerating acp-go-sdk2 and go-mcp-lib through the shared engine leaves `git status --porcelain`
  empty in a scratch clone of each, on macOS, Linux and native Windows.
* The keyword policy table above is the engine's table: a test, like acp-go-sdk2's
  `TestKeywordRegistryMatchesLoader`, fails when the loader, the reflector and the table disagree. It is
  shown to fail on a planted keyword.
* Every decided row of the state table has a test, and each test is shown to fail on a planted input.
* E1–E8 have recorded baselines and results in the adopting records, under the corpus, run-count and noise rule of row S43.
* The module carries `LICENSE` (Apache-2.0) and `NOTICE`, and a gate fails when either is missing (row S42).
* `python3 scripts/check_records.py --check-all` and markdownlint exit 0 on this record.

## State table

| ID | Input or state | Ruling | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S1 | Unknown keyword in a schema | decided | Load fails with the keyword, the JSON pointer and the source file; nothing is written. acp-go-sdk2's rule, and wider than mcpgen's, which keeps unknown keywords as annotations. A keyword go-mcp-lib's schema needs is added to the policy table by amendment | Engine case per refused keyword, plus the policy-table test |
| S2 | `$ref` cycle | decided | A recursive reference through a pointer, slice or map is a recursive Go type. A cycle with no indirection, such as an `allOf` that reaches itself, fails with the cycle's path. The reflector emits a recursive Go type as a `$ref` to its `$defs` entry | Engine cases for both kinds of cycle |
| S3 | `anyOf` or `oneOf` without `discriminator` | decided | Variants that differ by JSON type, by a `const`, or by their required keys decode by that signature. Variants the engine cannot tell apart fail at load with the pointer, unless a plug-in names a rule (as acp-go-sdk2's `KeyLessFallbacks` does) | Engine cases: distinguishable, indistinguishable, plug-in rule |
| S4 | Nullable types (`type` list with `"null"`) | decided | Schema to Go: a pointer under the v1 codec profile, `Field[T]` under the v2 profile. Telling an explicit null from an absent member needs a plug-in rule, as acp-go-sdk2's `PatchFields` and `NullRetained` do. Go to schema: a pointer with `omitempty` or `omitzero` is optional, not nullable; a pointer without either is `[T, "null"]`. `x-nullable` is read, and emitted only under the schemagen output profile (row S37), which go-llmprovider-sdk's plug-in keeps for wiregen; the default and tool profiles emit `[T, "null"]` (row S28) | Engine and reflector cases; adoption 5's byte-identical schema |
| S5 | Open enums | decided | An enum is closed by default: `Validate` refuses other values. It is open when marked `x-open-enum: true`, or in a form an existing generator already treats as open (acp-go-sdk2's open-enum handling, mcpgen's semantics map), each kept by its plug-in. An open enum keeps unknown values on decode and accepts them in `Validate` | Engine cases; parity of adoptions 1 and 2 |
| S6 | `x-*` extension keyword | decided | Refused unless registered. The engine registers `x-open-enum`, `x-nullable` (read) and `x-enum-labels` (annotated). Plug-ins register their own: acp-go-sdk2's `x-side`, `x-method`, `x-docs-ignore` and `x-deserialize-*`; gobble's `x-gobble-global-only` | Engine case: an unregistered `x-*` fails; a registered one passes |
| S7 | Struct tag the reflector cannot map | decided | The reflector reads the `json` tag (name, `omitempty`, `omitzero`, `-`) and the `jsonschema` tag as a description only, which is what the fleet's tags hold today. Constraints come from a typed rule table keyed by type and field, as gobble's `Keys` and HFSC's post-rules do. Any other tag option, or a rule naming no field, fails with `Type.Field` and the tag. Row S36 widens the accepted options per codec profile | Reflector cases per unmapped form |
| S8 | Generated output drifts from its source | decided | `check` renders into scratch and compares bytes and file inventory, with a non-zero exit on any difference. The `go/types` check runs before any write. Each adopter wires `check` into its own gate | Plant: edit one generated byte; `check` fails |
| S9 | Interrupted publish | decided | mcpgen's journal: files are staged, then published under a journal. `check` refuses while a journal is incomplete, as mcpgen's `check.go` does today, and the shared engine's `generate` refuses too. `recover --action inspect`, `complete` or `restore` (mcpgen's `commands.go`) settles it. This replaces acp-go-sdk2's stage-then-rename write | mcpgen's journal tests, lifted, plus a crash-injection case per publish step |
| S10 | Go version floor | decided (owner ruling, 2026-12-22: "Go 1.27.5, output checked per adopter (Recommended)") | The module's `go.mod` says `go 1.27.5`. Generated output is type-checked at each adopter's own `go` line, which `output.Check` already reads from the target `go.mod` (acp-go-sdk2's 0049 MADR, G28). The unregistered mcplib (`go 1.26.11`) runs the generator through a toolchain switch | A case whose target `go.mod` names an older line while the output uses a newer API: the check fails |
| S11 | Determinism: the same input gives the same bytes on every OS | decided | Sorted iteration everywhere, LF line endings, `go/format` output, no absolute paths, host names or times in output. Baseline: byte-identical regeneration on macOS on 2026-12-22 | A golden test run on macOS, Linux and native Windows before each tag of the module |
| S12 | `pattern` | decided (owner ruling, 2026-12-22: "Support via RE2 (Recommended)") | Compiled with Go's `regexp` at generation time; `Validate` uses a package-level compiled expression. A pattern RE2 rejects, or whose ECMA-262 meaning differs (look-around, back-references, and the other entries of the refusal list), fails at load with the pointer. Row S39 later settled how the list is built: an allow-list | One refusal case per list entry, each shown to fail when its entry is removed; match cases for gobble's and HFSC's patterns |
| S13 | `minLength`, `maxLength` | decided (owner ruling, 2026-12-22: "Code points (Recommended)") | Counted in Unicode code points with `utf8.RuneCountInString`: acp-go-sdk2's current `minLength` check, extended to `maxLength` | Cases with multi-byte input at each bound |
| S14 | `if` / `then` | decided (owner ruling, 2026-12-22: "One shape only (Recommended)") | `if` holds only a `const` or `enum` on properties, and `then` holds only `required`: HFSC's case (`length` equal to 0 requires `eof`). `Validate` code is generated for it; every other shape, and `else`, is refused at load | HFSC's case passes; one refusal case per other shape |
| S15 | Module name and GitHub home | decided (owner act, 2026-12-22: the owner created the repository) | `github.com/maccavelli/go-schemagen`, cloned at `~/gitrepos/go/go-schemagen`; empty until its scaffold commit | The module path in its `go.mod` |
| S16 | magic-cli-remote wiregen | out of scope (owner ruling, 2026-12-22: "Leave wiregen alone") | Untouched; it is Python and emits Dart. Adoption 5 keeps the schema wiregen imports byte-identical | Adoption 5's parity |
| S17 | Runtime reflection libraries | decided (owner ruling, 2026-12-22: "Replace, repo by repo (Recommended)") | Generated, embedded schemas replace google/jsonschema-go and invopop/jsonschema as each repository adopts, never fleet-wide in one change. Rows S33 and S34 bound it: schemas not known at build time keep their library, and go-mcp-lib's `AddTool` uses the run-time reflector | Each adoption record |
| S18 | Where the engine lives | decided (owner ruling, 2026-12-22: "New dedicated module (Recommended)") | A new stdlib-only module; protocol tables stay in their repositories as plug-ins | The module's `go.mod` gate |
| S19 | Directions | decided (owner ruling, 2026-12-22: "Both directions (Recommended)") | Schema to Go and Go to schema, one engine, one keyword policy | The policy-table test covers loader and reflector |
| S20 | A Go type the reflector cannot express (channel, function, complex number, an interface with no rule) | decided | Fails with `Type.Field` and the kind. Row S35 lists the forms that are expressible, and the one `any` form allowed | Reflector case per kind |
| S21 | Boolean schema (`true` or `false`) | decided | Read as acp-go-sdk2 reads it today: a permissive or unknown shape | acp-go-sdk2's existing cases, lifted |
| S22 | Parity fails at adoption 1 or 2 | decided | The adoption stops. Each difference is either an engine defect, fixed in the module, or an intended change the owner rules on in the adopter's record. Never accepted silently | The adoption record's parity step |
| S23 | An adopter's outputs before its own adoption | decided | Unchanged: nothing in any repository moves under this record | None needed; this record changes no repository |
| S24 | A tool's `inputSchema` | decided (owner, 2026-12-22: "Sure I want to build a solid generator", for adding a profile) | Emitted under the tool profile ("Tool-schema output profile"): by default the intersection of the default targets' columns, unknown counted as not accepted; an adopter widens it only by declaring fewer targets, recorded in its own MADR | Engine case per target set: the default profile and one declared profile |
| S25 | A keyword outside the tool profile | decided (owner ruling, 2026-12-22: "Refuse; move it to a check (Recommended)") | Generation fails. The error names the tool, the JSON pointer, the keyword, and the targets that reject it or leave it undocumented. The adopter's fix is to mark the constraint handler-only in the rule table: the generated `Validate` enforces it and the published `inputSchema` omits it. Nothing is lowered or dropped automatically, and nothing is emitted as written | Engine case per refused keyword (`minimum`, `maximum`, `pattern`, `default`, `maxItems`, `x-*`): generation fails with the four named parts; the same case marked handler-only generates, the schema lacks the keyword, and `Validate` rejects a value that breaks it |
| S26 | Provider limits on depth and size | decided (owner ruling, 2026-12-22: "OpenAI per tool + Anthropic totals (Recommended)") | At generation, each tool is checked against O1's numbers: depth 10; 5,000 properties per root and per definition; 120,000 code points of property names, definition names and `enum`/`const` strings; 1,000 `enum` values; 15,000 code points when an `enum` has over 250 values. When the adopter marks tools strict, the server's whole tool list is also checked against Anthropic's totals (A1): 20 strict tools, 24 optional parameters and 16 union-typed parameters for Claude 5.5 and earlier, or 256 strict tools when the adopter declares later models. A breach fails generation and names the limit, the tool and the count | Boundary cases at each limit and one over it (each number above), and the per-server totals at 20/21 tools, 24/25 optional and 16/17 union parameters. Plant: raise one limit constant by one; the over-limit case then passes and the test fails |
| S27 | Strict-mode closing of objects | decided (owner ruling, 2026-12-22: "Close all, keep optional fields (Recommended)") | Every object in a published tool schema carries `additionalProperties: false`; optional properties stay optional. A tool with no parameters is `{"type": "object", "properties": {}, "additionalProperties": false}`. OpenAI strict needs every property required, so a tool with an optional property runs non-strict there (O2). Fact recorded: go-llmprovider-sdk does not close tool schemas today. `closedSchema` runs only when a forced tool choice is sent as structured outputs on the Messages wire (`messages/toolchoice.go` line 80; `messages/structured.go` lines 26–73), so this engine closes them itself | Corpus case: every object of every golden tool schema, nested and `$defs` included, has `additionalProperties: false`. Plant: one object left open fails the corpus test |
| S28 | Nullable in a tool schema | decided (owner ruling, 2026-12-22: "[T,\"null\"], anyOf for enum/const (Recommended)") | A nullable plain scalar or object is `"type": [T, "null"]`. A nullable schema that has `enum` or `const` is an `anyOf` of that schema and `{"type": "null"}`. OpenAPI `nullable` is never emitted | Cases for scalar, object, `enum` and `const`; a case with `nullable` in a rule-table schema is refused |
| S29 | Tool description length | decided (owner ruling, 2026-12-22: "No cap; refuse empty; report sizes (Recommended)") | No length cap. A tool with an empty or whitespace-only description fails generation, naming the tool (Gemini's generateContent requires one, G4). `check` reports, per tool, the description length and the published schema size in bytes | Cases: empty and whitespace-only descriptions fail; a 100,000-code-point description passes; `check` output carries both sizes for a corpus tool |
| S30 | Tool profile conformance | decided (owner, 2026-12-22: "Sure I want to build a solid generator", for adding a profile) | A golden corpus of tool schemas (mcp-server-duckduckgo's search tools, gobble's subagent tool, and synthetic cases for every profile row) is validated against each target's column of the matrix, held as a table in the engine. `if`/`then`/`else`, `oneOf`, a root `anyOf`, `minimum` and a recursive `$ref` are each refused under the default profile, naming tool and keyword. A declared OA-S and xAI profile accepts `minimum` | Corpus test per target. Plants, on a scratch copy: a corpus schema given one refused keyword fails generation; a refused cell of the engine's matrix table flipped to supported makes the corpus test fail on that keyword |
| S31 | Gemini generateContent route (OpenAPI Schema) | decided (owner ruling, 2026-12-22: "Outside defaults; SDK lowers it (Recommended)") | GM-G is not a default target, and the engine's target list does not offer it. Lowering a tool schema for it (no `additionalProperties`, a type list made `nullable`) belongs to go-llmprovider-sdk, under a future go-llmprovider-sdk record that amends its 0084-MADR D5; that record is not written. Until it lands, OpenCode Zen's Google route refuses closed schemas, as recorded on 2026-11-21 (L) | Engine case: naming GM-G as a declared target fails with "not a supported target". The default-profile corpus has no GM-G column |
| S32 | HFSC `not` and `propertyNames` (owner ruling, 2026-12-22: "Restricted forms (Recommended)") | decided | `not` is read only as `not: {enum: [...]}` or `not: {const: ...}` on a property schema (HFSC's `{"not": {"enum": [".", ".."]}}`, 7 files, `StatResult.json` line 26), besides the union-variant form of the keyword table. `propertyNames` is read only with string assertions (`minLength`, `maxLength`, `pattern`, `enum`, `const`) on the keys of a map (HFSC's `annotations`, 6 files, `StatusResult.json` line 136). The generated `Validate` checks both: a value in the `not` set fails; each key is checked in code points. Any other content of either keyword fails at load with the pointer. The reflector emits both forms from rule-table entries | HFSC's 7 `not` files and 6 `propertyNames` files load and regenerate; `Validate` cases: `"."` and `".."` refused, `"a"` passed, a key over `maxLength` and a key off `pattern` refused; one refusal case per other shape (`not` holding `type`, `propertyNames` holding `required`). Plant: weaken the `not` check; the `".."` case fails |
| S33 | Schemas not known at build time (owner ruling, 2026-12-22: "Library stays; out of scope (Recommended)") | out of scope | Remote MCP tool schemas in gobble's `mcpclient`, subagent report schemas, and go-mcp-lib's run-time validator (santhosh-tekuri/jsonschema v6, `internal/validation/validation.go` line 13) keep their libraries. A build-time generator cannot produce code for a schema that arrives at run time, and this record does not add a run-time validator to go-schemagen | Each adoption record's state table carries a row naming each of these uses as kept, with its file and line. Its PLAN's final gate re-reads those files at the adoption commit: each named call site still exists and still calls its library (for example `santhosh-tekuri/jsonschema` at go-mcp-lib `internal/validation/validation.go` line 13). A removed or redirected site fails the gate. That pins "kept" to the code, not to the record's wording *(wording tightened 2026-12-22 at acceptance, owner: "Accept, fix S33, commit (Recommended)")* |
| S34 | `AddTool[In, Out]` in go-mcp-lib: schemas inferred at run time from the caller's Go types (owner ruling, 2026-12-22: "Runtime-capable reflector"; not the recommended option) | decided | go-schemagen's reflector also runs at run time, with stdlib `reflect` only: `For[T](opts)` and `ForType(reflect.Type, opts)` return the schema, under the same rule table, keyword policy, form outcomes (S35) and tag options (S36) as build time. A per-type cache keyed by `reflect.Type` and options: the first call reflects, every later call returns the cached immutable value, safe for concurrent use, never evicted. go-mcp-lib's `AddTool` calls it and drops jsonschema-go inference (`mcp/schema.go` line 50). Targets: benchmarks E6 to E8 (Efficiency) | Cache test: 100 goroutines asking for one type cause one reflection, under `-race -count=50`; a warm call allocates nothing (E7); go-mcp-lib's `AddTool` corpus: each schema is compared with today's jsonschema-go output and every difference is listed for the owner (S22). Plant: remove the cache; the one-reflection test fails |
| S35 | Go types the reflector meets (owner ruling, 2026-12-22: "One outcome per form (Recommended)") | decided | Each form in "Reflector: Go type forms and codec profile" has exactly one outcome per codec profile, or fails with `Type.Field` and the kind: embedded and inlined structs, string, integer and `TextMarshaler` map keys, `map[string]any`, `[]byte`, `TextMarshaler`, custom codecs, `json.Number`, `time.Time`, `time.Duration`, unsigned integers and instantiated generics | One reflector case per table row and per profile; each also passes the round-trip check (encode with the codec, then `Validate`). Plant: change one outcome (`[]byte` to a plain string); its round-trip case fails |
| S36 | JSON codec profile in the reflector (owner ruling, 2026-12-22: "Same v1/v2 profile as emit (Recommended)") | decided | The reflector takes `json-v1` or `json-v2`, the profiles `emit` has. Tag options are accepted per the option table in "Reflector: Go type forms and codec profile": v1 reads name, `omitempty`, `omitzero`, `-` and `string`; v2 adds `inline`, `case:` and `format:`; everything else, including `unknown`, fails with `Type.Field` and the tag. The reflector and `emit` read one profile definition, so they cannot disagree | One case per option per profile, including an option accepted in v2 and refused in v1. Plant: let v1 accept `inline`; its refusal case fails |
| S37 | Output format of reflected schemas (owner ruling, 2026-12-22: "Per-adopter profile, full parity (Recommended)") | decided | An output profile is a Go value an adopter passes to the output layer. Its fields: file layout (one file per type, or one file), key order (`jsonschema-go` order, sorted, or declared), JSON encoder (v1 `MarshalIndent`, or v2 deterministic), HTML escaping on or off, indent, final newline, `$id` placement, and the nullable form (`[T, "null"]`, or `x-nullable` for required pointers). Three profiles ship: HFSC (one file per type, inline `$id`, `jsonschema-go` key order, HTML-escaped `&`), gobble (v2 deterministic, indented, final newline), and schemagen (v1 `MarshalIndent`, required pointers as `x-nullable`). Each adopter's committed files regenerate byte-identically under its profile. The tool profile ignores the nullable field and uses row S28 | Per adopter: HFSC's 23 files, gobble's `settings.schema.json`, go-llmprovider-sdk's `authcontract.schema.json` regenerate with `git status --porcelain` empty. Plant: flip HTML escaping; the HFSC compare fails on the `&` bytes |
| S38 | What byte-identical parity compares (owner ruling, 2026-12-22: "Pinned byte compare, LF (Recommended)") | decided | A byte-for-byte compare of every generated file and of the file inventory, on relative paths with `/` separators. ~~The toolchain is pinned in the module's `go.mod` (`go 1.27.5` and a `toolchain` line), and the gate fails when the running toolchain differs~~ *(amended 2026-12-22, owner: "Version gate (Recommended)"; see Amendments)*: the toolchain is pinned by a gate. `go.mod` says `go 1.27.5` with no `toolchain` line, every run sets `GOTOOLCHAIN=local`, and the gate fails unless the running Go is `go1.27.5`, because `go/format` output is part of the bytes. Generated files are LF: each parity repository carries a `.gitattributes` rule `eol=lf` for them, and the gate fails on any carriage return. An intended output change (acp's, during the lift) lands as its own commit in the adopter, never inside the parity run, and is ruled under S22 | Parity run on macOS, Linux and native Windows. Plants, on a scratch copy: convert one generated file to CRLF; change one byte; run the gate under another Go version. Each fails the gate |
| S39 | `pattern`: which differences are refused (owner ruling, 2026-12-22: "Allow-list (Recommended)") | decided | A pattern is accepted only when RE2 compiles it and every construct is on the allow-list, whose meaning is the same in RE2 and in ECMA-262 read as code points (the `u` flag). On the list: literals, including non-ASCII; `^` and `$`; groups `(...)` and `(?:...)`; alternation; the quantifiers `*`, `+`, `?`, `{n}`, `{n,}`, `{n,m}` and their lazy forms; character classes of literals and ranges, negated or not; the escapes `\xHH`, `\d`, `\w`, `\b`, and a backslash before a metacharacter. Everything else is refused with the pointer, the construct and its offset, so refused are `\s`, `.` (it differs on `\r`, U+2028 and U+2029), `\uXXXX`, `\x{...}`, `\p{...}`, `\cX`, flags such as `(?i)`, named groups, POSIX classes, look-around and back-references. HFSC's and gobble's patterns are on the list | One accept case per list entry and one refusal case per refused construct, each shown to fail when its entry is moved to the other side; both fleet pattern sets pass |
| S40 | Releases and the plug-in API (owner ruling, 2026-12-22: "v0 until parity, then v1 (Recommended)") | decided | go-schemagen is tagged `v0.x.y` while the plug-in interface and the run-time API may change between minors. The owner tags, each tag on the owner's word in that turn. Adopters pin an exact version in `go.mod`, with no `replace` in a committed `go.mod`. `v1.0.0` is tagged only after adoptions 1 and 2 pass the parity gate (S38) on three operating systems; from then on the plug-in interface and the run-time API are frozen, and a breaking change is a `v2` module path | Each adoption gate: its `go.mod` has the exact `github.com/maccavelli/go-schemagen v0.x.y` line and no `replace`. A tag check: `v1.0.0` is refused unless the parity records of adoptions 1 and 2 exist. Plant: add a `replace`; the adoption gate fails |
| S41 | acp-go-sdk2 after the lift (owner ruling, 2026-12-22: "Delete on adoption (Recommended)") | decided | In acp-go-sdk2's adoption commit, the engine packages of `cmd/generate/internal` (`load`, `emit`, `output`, the engine part of `model`) and the `internal/mutate` mutation tester are deleted, since go-schemagen owns them. The generator module gains a `require` on go-schemagen, which ends its "no require" property; that property stays true of go-schemagen itself. Its adoption MADR records the change | After adoption in acp-go-sdk2: the deleted directories are absent (a test lists `cmd/generate/internal`), parity passes (S38), and its remaining tests pass. Plant: restore one deleted directory in a scratch copy; the test fails |
| S42 | Licensing (owner ruling, 2026-12-22: "Apache-2.0 + NOTICE (Recommended)") | decided | go-schemagen is Apache-2.0 with a `LICENSE` and a `NOTICE` at its root, in the scaffold commit. `NOTICE` names every source repository code is lifted from: acp-go-sdk2 (Apache-2.0), go-mcp-lib and go-llmprovider-sdk. go-mcp-lib has no root `LICENSE` today, so go-mcp-lib's own record adds an Apache-2.0 `LICENSE` before any of its code is lifted. Lifted files keep an upstream copyright header where they have one | A gate: `LICENSE` and `NOTICE` exist, and `NOTICE` names each lifted source repository. Plant: delete a `NOTICE` entry; the gate fails |
| S43 | Benchmarks, untrusted input and caps (owner ruling, 2026-12-22: "Gate + confine + cap (Recommended)") | decided | Benchmarks: the corpus, run count and noise rule under Efficiency, including a committed baseline for every *recorded* target. Local `$ref` is confined to the schema root directory: an absolute path, a `..` that leaves the root after cleaning, and a symlink whose resolved target leaves the root are each refused with the pointer. Defaults, lower-only per adopter: 16 MiB per schema file, 64 MiB per run, JSON nesting 128, 10,000 `enum` values per schema, 4,096 bytes per `pattern`, a `$ref` chain of 64. Generated `Validate` refuses past a recursion depth of 64 with the JSON pointer and an error, never a stack overflow. Past any cap, load fails naming the cap | Cases at each cap and one past it; `$ref` cases: `../x.json`, an absolute path, a symlink to outside the root, a symlink inside the root. A recursive-schema case with a value nested 65 deep fails cleanly. Plants: drop the symlink check; the outside-symlink case fails |
| S44 | Tool names in generated tool schemas (owner ruling, 2026-12-22: "Refuse outside ^[A-Za-z0-9_-]{1,64}$ (Recommended)") | decided | A tool name must match `^[A-Za-z0-9_-]{1,64}$`, the intersection of the default targets' rules (O3, A3, G4, M1). Any other name, including one with `.` or `:` or one over 64 characters, fails generation naming the tool. A declared profile never widens it | Boundary cases: 64 characters passes, 65 fails; `.`, `:`, a space, an empty name and a non-ASCII name each fail naming the tool. Plant: widen the pattern to `{1,128}`; the 65-character case fails |

### Amendments

* **2026-12-22, row S38 (toolchain pin).** `go mod tidy` deletes a `toolchain go1.27.5` line that equals the `go 1.27.5` line (probe in a scratch module, Go 1.27.5), so S38's original wording and the tidy gate cannot both hold. Owner ruling: "Version gate (Recommended)". The pin is a gate that fails unless the running Go is `go1.27.5`, as acp-go-sdk2's `docs/decisions/0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md` G6 does; `go.mod` keeps `go 1.27.5` with no `toolchain` line.
* **2026-12-22, row S44 (tool names).** The limits table lists each provider's tool-name rule but no row decided one. Owner ruling: "Refuse outside ^[A-Za-z0-9_-]{1,64}$ (Recommended)". Row S44 is added.
* **2026-12-22, row S18 and benchmark E6 (benchmark-only module).** E6 compares the run-time reflector with google/jsonschema-go, which the stdlib-only root module cannot require. Owner ruling: "Nested benchmark-only module (Recommended)". A nested module in `bench/` has its own `go.mod`, which requires `github.com/google/jsonschema-go` v0.4.3 (the version go-mcp-lib's `go.mod` pins) for benchmark E6 only, and reaches this module through a local `replace` in that nested `go.mod`. The root module stays standard-library only: its `go.mod` has no `require`, and the nested module is outside its package graph. The `bench/` module has its own tidy gate. This amendment names no other dependency.
* **2026-12-22, row S43 (warm-up run).** On `<bench-host>`, go-mcp-lib's `mcpgen generate` showed run 1 at 64.65 s and
  runs 2 to 10 within 1.9%, a cold-cache first run that put the 10-run spread at 24.0%, over the 10% noise rule.
  Owner ruling: "Amend S43: drop one warm-up run (Recommended)". Every benchmark set runs 11 times, discards the first
  as a warm-up, and gates on the median and the spread (at most 10%) of the remaining 10. The 10-run figures recorded
  before this amendment stay in the PLAN as history. Where the PLAN says `-count=10`, it now reads `-count=11` with the
  first run discarded.

### Options put to the owner on 2026-12-22

Each question below was ruled on 2026-12-22. The option marked *chosen* is the ruling, and the state table records it.

* **K1, `pattern`.**
  1. *Supported, RE2 with refusal (chosen).* Compiled with Go's `regexp` at generation time. A
     pattern RE2 rejects, or whose ECMA-262 meaning differs (look-around, back-references), fails at load.
     `Validate` uses a package-level compiled expression. Cost: a dialect-difference refusal list with its
     own tests.
  2. *Annotated only.* Kept in emitted schemas for clients, never checked by `Validate`. Cost: generated
     validation is weaker than the published schema, and gobble and HFSC keep their hand checks.
  3. *Refused, as mcpgen does.* Cost: gobble and HFSC cannot adopt while they use `pattern`.
* **K2, `minLength` and `maxLength`.**
  1. *Supported, in Unicode code points (chosen).* This is acp-go-sdk2's current `utf8.RuneCountInString`
     check, extended to `maxLength`; it is the JSON Schema definition. Cost: small.
  2. *Supported, in bytes.* Cost: it disagrees with standard validators on non-ASCII input.
  3. *Refused, as mcpgen does.* Cost: duckduckgo, gobble and HFSC all use it, so the first runtime adopter is blocked.
* **K3, `if` / `then`.**
  1. *Supported in one shape (chosen).* `if` tests only `const` or `enum` on properties, and `then`
     only adds `required`: HFSC's form (`length` equal to 0 requires `eof`). `Validate` code is generated;
     every other shape is refused. Cost: one small rule set and its cases.
  2. *Refused everywhere,* as acp-go-sdk2 does on built types. Cost: HFSC keeps a hand-written check, and
     its published schema cannot come from the engine.
  3. *Full `if` / `then` / `else`.* Cost: a general sub-schema evaluator in generated code, larger output,
     and more mutation surface.
* **M1, module name and home.** The owner decided this by creating the repository
  `github.com/maccavelli/go-schemagen` (row S15).
* **G1, Go version floor.**
  1. *The module at `go 1.27.5`, with output checked at each adopter's own `go` line (chosen).*
     `output.Check` already reads the target `go.mod` (acp-go-sdk2's G28). Every registered adopter is on 1.27.5.
     Cost: the unregistered mcplib (`go 1.26.11`) needs a toolchain switch to run the generator.
  2. *The module at `go 1.26.11`.* Cost: the engine cannot use Go 1.27 APIs, and it is tested on a version no registered repository uses.
  3. *The module follows the fleet's Go pin on each release.* Cost: every pin bump becomes a release of the shared module.

## Pros and Cons of the Options

### Lift and split acp-go-sdk2's generator, and take mcpgen's check and journaled publish as the output layer

* Good, because it is the owner's stated base, and it reuses the most tested code in the fleet.
* Good, because the plug-in seam (`runWith`) and the `go/types` check already exist.
* Good, because mcpgen's publish and check layers sit behind its model, so they lift without its engine.
* Neutral, because mcpgen's model and emit retire, but only after go-mcp-lib's parity holds.
* Bad, because about 5,300 ACP-specific lines must be separated, and the v2 codec profile must be added to emit.

### Merge acp-go-sdk2's and mcpgen's engines into one

* Good, because both pipelines (load, model, emit) survive, and each adopter's quirks are already handled.
* Bad, because two intermediate models with different keyword rules (refuse unknown, against annotate
  unknown) must be reconciled into one. That is a third model in all but name.
* Bad, because it roughly doubles the code to test and mutate, against the efficiency driver.

### Write a fresh engine with both as references

* Good, because it gives a clean, importable API from day one, and no ACP history.
* Bad, because it discards 28,514 lines of tested code and its fuzz and mutation suites, against the owner's "reuse code".
* Bad, because parity with acp-go-sdk2's 32,609 generated lines has to be re-earned from nothing.

## More Information

* Survey: the read-only fleet generator survey of 2026-12-22 (session scratch). Each claim relied on here
  was re-read at the cited path on that date.
* acp-go-sdk2 records cited by repository and filename: `docs/decisions/0006-MADR-emit-go-with-go-ast.md`,
  `docs/decisions/0012-MADR-schema-fidelity-framework.md`, `docs/decisions/0049-MADR-remediate-the-2026-11-01-debugging-pass.md`.
* mcp-server-duckduckgo record: `docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`,
  status proposed, being widened to every search tool.
* **Amendment 2026-12-22 (citation only).** The two citations of that record (Context, and this section) named
  ~~`0020-MADR-replace-google-news-with-gdelt-and-drive-news-input-from-a-schema.md`~~; at mcp-server-duckduckgo
  `e994bdf` the file is `0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`. No row,
  test or phase depends on the name. See the PLAN's Deviations entry "P0 pass 2: citation drift corrected".
* go-mcp-lib keeps modelcontextprotocol/go-sdk by standing ruling (the fleet's standing rulings, `fleet/rulings.md` in the coordinator repository).
* The owner ruled the twelve missing-case questions (rows S32 to S43) and the open tool-profile rows (S25 to S29
  and S31) on 2026-12-22. A future go-llmprovider-sdk record, not yet written, carries the Gemini generateContent lowering (row S31).
* The PLAN is `0001-PLAN-shared-go-stdlib-schema-generator.md`. No row is open: every row is decided, or out of scope with its reason (S16, S33). The PLAN re-grounds the cited lines at HEAD as its first step, and maps one test to each decided row.
