# Strict decode of closed objects: should it be on by default, everywhere?

Date: 2026-12-28
Scope: go-schemagen `main` at `8e0012f`; acp-go-sdk2 at `v1.40.0` (`477832c`) and at the parity commit `10a8056`; go-mcp-lib at
`707a8fc`; gobble-cli at `6b85604`; the schemas of go-llmprovider-sdk and mcp-server-magictools as checked out on this macOS machine.
Question: row S54 of [0001-MADR-shared-go-stdlib-schema-generator.md](../decisions/0001-MADR-shared-go-stdlib-schema-generator.md).
Should a generated decoder refuse an unknown member of an object whose schema says `additionalProperties: false`, by default and for
every consumer, the ACP types for acp-go-sdk2 included?
Method: schema walks with a script, a throwaway strict-decode emit in a scratch copy of the engine, an ACP regeneration diff, engine
behaviour cases, a micro-benchmark, and the published protocol and JSON Schema texts.

This report records observations. It decides nothing and approves no implementation. The owner's ruling on S54, given while this
assessment ran, is quoted in "The ruling and its condition".

## The ruling and its condition

Owner, 2026-12-28, verbatim: "On everywhere, follows schema (Recommended)". As relayed, this means there is no flag. Every object
whose schema says `additionalProperties: false` refuses unknown members in every consumer, and open objects keep ignoring them. The
ruling holds only if the ACP generated-code diff is empty.

**The condition holds.** The probe below turned strict decode on for every closed object and regenerated acp-go-sdk2. All 920 files
came out byte-identical, and the 7 generated files have LF line endings. The probe is not vacuous: on a schema that does hold closed
objects it changes the generated code and its behaviour (see "The probe changes what it should").

## Findings

| # | Finding | Evidence |
| :--- | :--- | :--- |
| 1 | acp-go-sdk2's schemas hold **zero** `additionalProperties: false` | Walk of `schema/schema.json`, `schema.unstable.json`, `unstable-v1.json`, `meta.json` and `meta.unstable.json`, below |
| 2 | With strict decode on for every closed object, **regenerating ACP changes no byte** | `scripts/parity.py acp` through the probe engine: exit 0, "920 files compared, identical" |
| 3 | The probe refuses unknown members exactly where the schema closes the object | The probe engine case passes its 11 checks; the unmodified engine fails its 4 refusal checks |
| 4 | ACP v2 says receivers MUST ignore unrecognised properties. ACP v1 says nothing explicit. MCP has no explicit rule and closes no object | Quotes under "What the specifications say" |
| 5 | In JSON Schema 2020-12, `additionalProperties: false` makes validation fail on any member that `properties` or `patternProperties` does not match | Core §4.3.2 and §10.3.2.3 |
| 6 | No current fleet consumer of generated decoders would start refusing a newer peer's messages | Consumer table |
| 7 | Cost: about +68 ns per decode (+5.9 %) and no extra allocation, paid only by closed objects. JSON v2's `RejectUnknownMembers` costs nothing measurable | Benchmark table |

## ACP facts

### Count of closed objects

The walk script (scratch only) lists every `additionalProperties` and `unevaluatedProperties` with its JSON pointer:

| File | `additionalProperties: false` | `additionalProperties: true` | `additionalProperties` holding a schema | `unevaluatedProperties: true` |
| :--- | ---: | ---: | ---: | ---: |
| `schema/schema.json` | 0 | 145 | 3 | 1 |
| `schema/schema.unstable.json` | 0 | 201 | 4 | 1 |
| `schema/unstable-v1.json` | 0 | 77 | 1 | 0 |
| `schema/meta.json`, `schema/meta.unstable.json` | 0 | 0 | 0 | 0 |
| **Total** | **0** | **423** | **8** | **2** |

- In `schema.json`, 140 of the 145 `true` values sit on `_meta` properties. The other 5 are union catch-all variants
  (`ElicitationPropertySchema/anyOf/5`, `MultiSelectItems/anyOf/1`, `StateUpdate/anyOf/4`, `IdleStateUpdate/anyOf/6`,
  `CreateElicitationResponse/anyOf/3`). `CreateElicitationRequest/anyOf/2` carries the `unevaluatedProperties: true`.
- `schema.json` has 203 definitions. 153 of them declare `properties`, and none of those 153 carries `additionalProperties`, so each
  is open under JSON Schema's default.
- The schema did not change between the parity commit and `v1.40.0`. `git diff 10a8056 477832c` over `schema/`, `cmd/generate` and the
  7 generated files is empty. A parity run at `10a8056` therefore covers `v1.40.0`'s bytes.
- acp-go-sdk2's own `0012-MADR-schema-fidelity-framework.md` (line 39) recorded the same fact earlier: "the schemas carry
  `additionalProperties: true` about 125 times and `false` never".
- 0005 row F13 says "ACP holds none" for the closed empty object. The walk confirms it: there is no closed object of any shape.

### The probe

The probe is a throwaway strict-decode emit, built in a scratch clone of go-schemagen at `8e0012f` by an edit script with an exact
anchor for each edit. No live repository was changed.

- **Model.** A `Closed` flag goes on a definition's `Type`, a nested inline object's `Struct` and an inline variant's `Inline`. It is
  set when `additionalProperties` is the boolean schema `false`. A closed object with flattened members is refused at generation,
  because the probe does not handle that case.
- **Emit.** A closed struct always gets `UnmarshalJSON`/`decodeKeys`. Its declared keys are folded as `KeepExtra` folds them. Then
  this loop runs over the decoded key map:

  ```go
  for k := range m {
      switch k {
      case "code", "note":
      default:
          return fmt.Errorf("ClosedDef: unknown member %q", k)
      }
  }
  ```

  Nothing is emitted for an object that is not closed, and no helper is added to the file.

Results:

| Run | Engine | Command | Exit | Result |
| :--- | :--- | :--- | ---: | :--- |
| Baseline parity | unmodified scratch clone | `python3 scripts/parity.py acp --clone <acp clone at 10a8056>` | 0 | 920 files compared, identical; 7 generated files LF |
| **Probe parity** | **strict decode on for every closed object** | same | **0** | **920 files compared, identical; 7 generated files LF** |

**Row S22 is met: with strict decode on by default, no ACP byte changes.** This follows from the count: the emit adds code only for
a closed object, and ACP has none. The probe demonstrates the claim directly rather than inferring it.

### The probe changes what it should

An empty diff proves nothing unless the probe can change output. Two checks show that it can.

1. **A new engine case** (scratch only), `accept-strict-decode-probe.txtar`. It covers a closed definition, a closed definition with
   no required key, a closed inline object property, a closed union variant, an open definition and an open variant. Through the
   probe, all 11 behaviour checks pass. Through the **unmodified** engine, the case fails:

   ```text
   FAIL closed def refuses: got <nil>, want "ClosedDef: unknown member \"vendor\""
   FAIL closed no required refuses: got <nil>, want "ClosedNoRequired: unknown member \"vendor\""
   FAIL closed inline property refuses: got <nil>, want "unknown member \"vendor\""
   FAIL closed variant refuses: got <nil>, want "unknown member \"vendor\""
   ```

   Its `want.api` also differs. The probe gives `ClosedNoRequired`, `HolderInner` and the closed variant `UA` an `UnmarshalJSON` they
   do not have today. That is a public-API addition, and it applies to closed objects only.
2. **The committed engine cases.** `go test ./model ./emit ./internal/parity/...` through the probe has exactly one failure:
   `TestEngineBehaviour/accept-additional-properties`, at `TestClosedAndPlainDropExtra`, with the error
   `Closed: unknown member "vendor"`. That case pins 0005 row F3's drop-on-decode contract, which the ruling replaces. It is the one
   committed test that S54 must invert. Every other case passes, including the ACP golden files and every ACP plug-in package.

## What the specifications say

### ACP

- **v1, Extensibility** (<https://agentclientprotocol.com/protocol/extensibility>, section "The `_meta` field"): "Implementations
  **MUST NOT** add any custom fields at the root of a type that's part of the specification." and "All possible names are reserved
  for future protocol versions." The v1 page has no sentence saying that a receiver must ignore an unknown field. It also has no
  sentence saying a receiver must reject one.
- **v2, Extensibility** (<https://agentclientprotocol.com/protocol/v2/extensibility>):
  - Section "Unknown object fields": "Receivers MUST ignore unrecognized properties of protocol-defined objects", and "An otherwise
    valid message MUST NOT be rejected solely because it contains unrecognized properties."
  - Section "Validation": "Receivers MUST accept unknown fields and genuinely unknown discriminator values **where their schema
    permits them**", and "Forward compatibility does not make operational request parameters permissive."
- ACP's schema expresses openness in the schema itself. It writes `true` 423 times and `false` never. Every ACP object is open, either
  explicitly or by omission.

### MCP

- **2026-07-28, Overview** (<https://modelcontextprotocol.io/specification/2026-07-28/basic/index>): requests and notifications carry
  `params?: { [key: string]: unknown; }`, and a result is `{ resultType: string; [key: string]: unknown; }`. It also says: "The
  `result` **MAY** follow any JSON object structure." On `_meta`, implementations "**MUST NOT** make assumptions about values at these
  keys".
- **2026-07-28, Versioning and Compatibility** (<https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning>): no
  sentence on unknown fields. Compatibility is handled by version negotiation, plus extension fallback when one party lacks an
  extension ("the supporting party **MUST** either revert to core protocol behavior or reject the request").
- *Unproven:* no explicit MCP "ignore unknown fields" rule was found on these two pages. The claim rests on the schema and index
  signatures. go-mcp-lib's pinned `schema/inputs/2026-07-28/schema.json` has 0 `additionalProperties: false`, 0 `true`, and 20 that
  hold a schema. One of the 20 is `Result`, with `additionalProperties: {}`, which is open on purpose.

### JSON Schema 2020-12

- Core §4.3.2, Boolean JSON Schemas: `false` "Always fails validation, as if the schema { "not": {} }".
- Core §10.3.2.3, `additionalProperties`: it "applies only to the child values of instance names that do not appear in the annotation
  results" of `properties` or `patternProperties`, and validation succeeds if each such child validates against its value. With
  `false`, any such member fails, and so does the whole object. Leaving the keyword out behaves like the empty schema, which is open.
- Core §1: JSON Schema "is intended to define validation, documentation, hyperlink navigation, and interaction control of JSON data".
  *Unproven either way:* the core text says nothing about deserialisation or code generation.

### Reading of the texts

- **"The schema says closed, so decoding refuses" is the faithful reading.** An instance with an extra member fails validation (§4.3.2
  with §10.3.2.3). A decoder that accepts such an instance silently is more lenient than its own schema. 0001's keyword table
  (line 169) already states that reading: "`false` makes strict decode refuse unknown members".
- **When a schema closes an object but the protocol says to ignore unknown fields, ACP's own text says the schema decides.** "where
  their schema permits them" makes acceptance conditional on the schema. Today the question does not arise, because ACP closes
  nothing. MCP has no rule to conflict with, and closes nothing.
- **Strict decode never touches an open object.** A forward-compatibility rule applies to open objects, and those keep dropping unknown
  members, exactly as now.

## Consumer risk

The generated decoders that matter are those go-schemagen emits from a schema. Producing a schema from Go types (the reflector, or
`jsonschema.For`) does not involve go-schemagen's decoders.

| Consumer (adoption order, 0001 PLAN) | Schema decoded by generated code | `additionalProperties: false` | Messages from a newer peer | Risk under default-on |
| :--- | :--- | ---: | :--- | :--- |
| acp-go-sdk2 (adoption 1) | ACP v1 schemas (3 files) | 0 | yes: agents and clients of other versions | **none today**. A future upstream schema that closes an object would show up as a byte diff under S22 and S38, and the owner would rule on it before release |
| gobble-cli via acp-go-sdk2 | the same ACP types | 0 | yes | none: the same bytes as acp-go-sdk2 |
| go-mcp-lib `mcpgen` (adoption 2) | MCP 2026-07-28 | 0 | yes | **none today**. The same S22 guard covers the MCP parity |
| go-mcp-lib identity (`0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md`) | the identity schema: "Every object has `additionalProperties: false`" (0030 line 312) | all objects | no: the file is the server's own, compiled in with `//go:embed` | **intended**: S14 wants exactly this ("strict on purpose", "a misspelt member (`requird`) must fail") |
| mcp-server-magictools HFSC (adoption 6) | 23 schema files; adoption 6 moves only `schema_test.go` (Go to schema) to the reflector | 32 | fleet peers | none: no generated decoder. HFSC already decodes with `encoding/json/v2` and `RejectUnknownMembers(true)` (`fleet/hfsc/wire/decode.go:55`), so its schemas and its decoder already agree |
| gobble-cli settings (adoption 4) | `settings.schema.json` (Go to schema, `jsonschema.For`) | 13 | config files of other gobble versions | none today: gobble reads YAML with its own walker, which ignores and keeps an unknown key with a diagnostic (`internal/config/merge.go:54-57`) and fails only under `config validate --strict` (`diag.go:36-38`). **It is the fleet's one example of a schema closed for editors while the runtime stays tolerant.** If those types were ever generated from the schema, default-on would make them strict |
| go-llmprovider-sdk `authcontract` (adoption 5) | `authcontract.schema.json` (Go to schema; feeds magic-cli-remote's Python wiregen, out of scope under S16) | 0 (7 `true`) | n/a | none |
| mcp-server-duckduckgo tool schemas (adoption 3) | Go to schema; S27 closes every published tool schema | all, by S27 | n/a: the decoders are hand-written Go types | none: no generated decoder |

**What default-on changes for later adopters.** S27 closes every object in every tool schema the reflector publishes. Any schema that
goes reflector, then generator, therefore decodes strictly. No adoption in the 0001 PLAN round-trips that way today.

## Cost

This is a micro-benchmark run in scratch on this macOS machine (Go 1.27.5, `-count=6`, medians). The struct is ACP-like: 3 required
strings and an optional `_meta`. Each strict path was first seen refusing `{"vendor":1}`.

| Benchmark | Median ns/op | B/op | allocs/op |
| :--- | ---: | ---: | ---: |
| Generated shape today: `objectKeys` map, then `json.Unmarshal` into an alias (v1) | 1,170.5 | 616 | 9 |
| The same, plus the probe's unknown-member loop | 1,239.0 | 616 | 9 |
| v1 `json.Unmarshal` | 397.5 | 64 | 1 |
| v1 `Decoder` with `DisallowUnknownFields` (includes building the decoder) | 744.8 | 793 | 8 |
| v2 `json.Unmarshal` | 291.95 | 64 | 1 |
| v2 `json.Unmarshal` with `RejectUnknownMembers(true)` | 291.2 | 64 | 1 |

- The engine's strict check costs about +68 ns (+5.9 %) per decode of a closed object, with no extra allocation. The key map it walks
  already exists. An open object pays nothing, since no code is emitted for it.
- `RejectUnknownMembers` costs nothing measurable, but the engine emits `encoding/json` v1 (`emit/shared.go:47`). Moving the generated
  code to v2 would change every ACP byte and is not part of S54.
- **Case sensitivity differs.** v1 folds case: `DisallowUnknownFields` accepted `{"Path":...}` for field `path`. v2 matches names
  exactly, and `RejectUnknownMembers` refused it with `unknown object member name "Path"`. The probe folds, consistent with
  `KeepExtra` (`accept-additional-properties.txtar`, `TestOpenKeepsExtra`). JSON Schema has no folding, so `Path` is an additional
  property. S14's own example of a misspelling that must fail is `requird`. Folding would accept `Required`.

## Design options

| Option | Pros (proven) | Cons (proven) |
| :--- | :--- | :--- |
| (a) default on everywhere | Matches the keyword table (0001 line 169) and JSON Schema §10.3.2.3; ACP and MCP bytes unchanged (probe); no API surface | Adopters whose schema is closed only for editors (gobble settings) would become strict if they ever generated decoders from it |
| (b) default on, per-schema opt-out | The same as (a), plus an escape for the gobble-settings shape | A flag that no current consumer needs, with no consumer to test it; one more generation option to pin under S38 |
| (c) per-schema opt-in (the original option 1) | No behaviour change anywhere unless asked | The generated decoder disagrees with its own schema by default; 0030 must remember to opt in; the flag exists only to protect ACP, which the probe shows needs no protection |
| (d) default follows the schema's `additionalProperties` exactly | The same as (a): "on everywhere" can only mean "refuse where `false`", because open and omitted objects have no unknown members to refuse | The same as (a) |

(a) and (d) are the same rule, and that rule is what the owner ruled. For default-on to stay safe, these must hold:

1. **ACP and MCP stay open.** Today, 0 closed objects each (proven). A schema bump that closes an object must stop for a ruling. S22
   and S38 already make that bump a byte diff in the adopter's regeneration check.
2. **Strict decode covers every closed shape, or refuses it at generation.** The probe does not cover closed objects with flattened
   members, flat variants, or the closed empty definition (`KindEmptyObject`, which 0005 F3 says drops every key). P4 step 7 must
   either refuse each at generation or decode it strictly, each with a case. 0005 F13 already refuses the closed empty object as a
   property, an `items` schema and a map value.
3. **The case rule is decided.** The choice is between folding, as `KeepExtra` does and the probe did, and exact matching, as JSON
   Schema and JSON v2 do. Exact matching serves S14 better.
4. **F3's engine case is inverted.** `TestClosedAndPlainDropExtra` in `accept-additional-properties.txtar` is the one committed test
   that pins the old contract (proven: the only failure through the probe).
5. **A closed type gains an `UnmarshalJSON`** where it had none (proven: `want.api`). This is a public-API addition for closed objects
   only, and it does not reach ACP.

### Seen outside the question

- 0030's `Identity.peers` is described as "an object whose keys are … declared peer names and whose values are `Endpoint` objects"
  (0030 lines 308 to 310), next to "Every object has `additionalProperties: false`" (line 312). Taken literally, the name-keyed map
  would itself be closed and would refuse every peer. That map needs `additionalProperties: {"$ref": ".../Endpoint"}`. This is a
  go-mcp-lib follow-up. Under the ruling, the literal reading would fail at decode, so it would not go unnoticed.

## Evidence

All of the following are in the session's scratch directory, never committed:

- the walk script and its output for ACP, MCP, HFSC, gobble and authcontract;
- the probe edit script, with 18 anchored edits over `model/model.go`, `model/fields.go` and `emit/types.go`, and the probe engine case;
- the parity logs: baseline and probe, each exit 0;
- the behaviour logs: the probe run, with the one F3 failure; the unmodified engine on the probe case, with the 4 refusal FAILs and the
  `want.api` difference;
- the benchmark source and its log.
