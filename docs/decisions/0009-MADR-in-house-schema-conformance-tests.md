---
status: "accepted"
date: 2026-12-29
decision-makers: the owner
consulted: 0007-REPORT-ecosystem-and-standards-assessment.md (question Q2); 0004-REPORT-engine-performance-and-hardening-assessment.md (H1); the repository assessment of 2026-12-29 (finding C-1); the withdrawn first draft of this record (see "History of this record")
---
# Test the engine against an in-house conformance corpus, hand-written and traced to the keyword table and the decided rows, built alongside P4

This record was accepted on 2026-12-29: the owner ruled its four open rows that day (CT3, CT14, CT20 and CT23), and
no row is `open`. It approves no implementation: its PLAN is proposed. *(Note, 2026-12-29: the PLAN was approved later that day.)* Rows CT1, CT3, CT14, CT20, CT23 and CT24 are
decided by the owner's words; the other rows were the recommendation and are `decided` as written by that acceptance.

## History of this record

* **2026-12-29, first draft (withdrawn, never committed).** On the owner's word on finding C-1 of the repository
  assessment, "New record, built alongside P4 (Recommended)", whose option read "A separate MADR/PLAN drafted before
  P4, not a v0.1.0 gate; a heavy harness compiling a package per suite schema, plus a licence check", this record was
  first drafted as a gate on a pinned, vendored copy of the JSON Schema organization's JSON-Schema-Test-Suite (rows
  JT1 to JT25, phases TS0 to TS3, files `0009-MADR-json-schema-test-suite-gate.md` and its PLAN).
* **2026-12-29, the owner rejected the suite.** Verbatim: "We need to write our own tests. I do not want this
  additional dependency. It creates a 3rd party dependency a gate will depend on." And: "I do not want to use this
  suite". The first draft's files are deleted, and this record replaces them under the same number with a new slug.
* *(Superseded in part, 2026-12-29.)* The owner's earlier C-1 ruling, "New record, built alongside P4 (Recommended)",
  is superseded by the two rulings above **for the source of the tests**: no external suite, no vendored copy, no
  licence check. Its other parts stand as decided: a separate record, built alongside 0001's P4 (row CT24), and not a
  `v0.1.0` gate. Row CT23 asks the owner what "not a `v0.1.0` gate" means once the corpus runs inside a test gate,
  because the redraft found that the question arises (see CT23).

* **2026-12-29, four rulings and acceptance.** The owner ruled, verbatim: case format (CT3), "Go table tests
  (Recommended)"; where the heavy run runs (CT20), "Inside go test ./... (Recommended)"; other local `$ref` forms
  (CT14), "Pin today's refusal (Recommended)"; tag gating (CT23), "Regressions block, gaps don't (Recommended)". The
  draft had recommended txtar archives for CT3; the owner chose Go tables from the coordinator's comparison, recorded
  under "The owner's rulings and the options".

### Carried over from the withdrawn draft

* The mapping of a schema test onto a generator: a case's schema is generated into one Go package through the public
  engine with no plug-in, compiled, and its instances run against the generated root type.
* The pass rule (rows CT7, CT8, CT9): a supported keyword passes by a decode, `Validate` and re-encode round trip;
  a refused keyword passes by a refusal that names the keyword.
* The engine findings, re-read at `HEAD` on 2026-12-29 (below), including the `$defs` form of the loader's input and
  the one local `$ref` form the engine resolves.
* The keyword classification by the 0001 keyword table's policy (supported, restricted, annotated, refused).
* Not carried over: vendoring, a manifest of upstream digests, the suite's licence and `NOTICE` entry, the suite's
  compatibility filter, the layout and pin question, the network rule for remote references, the suite-update rule,
  and the root-schema adapter (cases here are written in the loader's own form, so nothing adapts them).

## Context and Problem Statement

go-schemagen's correctness checks today are its engine cases (txtar archives under
`internal/parity/cmd/paritygen/testdata/engine/`, run through the ACP plug-in by `TestEngineCases` and, for those with
a `behaviour_test.go`, compiled by `TestEngineBehaviour`), unit tests per package, the `FuzzBuild` target, ACP byte
parity (rows S22 and S38 of [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md))
and G-mutate (row S48). The 0001 PLAN's "Row-to-test map" names a test per row, but nothing checks that each keyword of
the 0001 keyword table, or each decided row, has a case that exercises it through generated code; and every engine
case runs through the ACP plug-in, never through the plug-in-free path an adopter's own `main` uses.

[0007-REPORT-ecosystem-and-standards-assessment.md](../reports/0007-REPORT-ecosystem-and-standards-assessment.md) Q2
asked for a standards oracle. The owner has ruled out a third-party one. The question this record answers: what
in-house, hand-written corpus checks the generated code against the keyword table and the decided rows, how is each
case traced to a row, and how does a missing case become a failure rather than an unnoticed gap?

### The engine at drafting time (read 2026-12-29, with 0005 EH3's work uncommitted in the tree)

* `load.ParseSchema` (`load/limits.go`, line 247, a file of the uncommitted EH3 work) decodes a file of definitions:
  `load.Schema` is `{"$defs": {...}}` (`load/load.go`, lines 20 to 22). Corpus cases are written in that form.
* `model.RefPrefix` is `"#/$defs/"` (`model/schema.go`, line 14): the only local `$ref` form the engine resolves is
  `#/$defs/<name>`. The keyword table's `$ref` row says "Local and same-module references" (row CT14).
* `load.Definition` (`load/load.go`, lines 31 to 101) reads `description`, `type`, `properties`, `required`, `enum`,
  `items`, `$ref`, `anyOf`, `oneOf`, `allOf`, `title`, `const`, `default`, `discriminator`, `format`, `minimum`,
  `maximum`, `minLength`, `minItems`, `if`, `then`, `additionalProperties`, `not`, `unevaluatedProperties`,
  `deprecated` and `x-open-enum`. It has no field for `$schema`, `$id`, `$vocabulary`, `$comment`, `maxLength`,
  `pattern`, `maxItems`, `minProperties`, `maxProperties`, `propertyNames`, `readOnly`, `writeOnly`, `examples`,
  `contentEncoding` or `contentMediaType`, all of which the keyword table lists as supported, restricted or annotated.
  Until 0001's P4 step 1 ("make the loader read only" the policy table) they are refused as unknown keywords (S1).
  A case that uses one is an expected failure backed by its KP row (row CT10), which is why the corpus is built
  alongside P4.
* A plug-in-free path from schema to compiled Go exists: `model.Input.Plugin` may be nil, `emit.TypesFile`
  (`emit/types.go`, line 58) builds the types file and `emit.RuntimeFileBuild` (`emit/runtime.go`, line 32) the runtime
  file (row S51).
* `TestEngineBehaviour` (`internal/parity/cmd/paritygen/behaviour_test.go`, lines 26 to 97) already compiles generated
  code in bulk: one temporary module, one package per case, one `go test -json -count=1 ./...` under `GOWORK=off`,
  `GOFLAGS=-mod=mod`, `GOTOOLCHAIN=local` and `GOPROXY=off`, skipped under `-short`. `make test` runs it without
  `-short` (`Makefile`, line 36), so it runs in CI and in every G-test.
* Engine cases match `want.err` line by line as substrings (`internal/parity/cmd/paritygen/engine_test.go`, lines 89
  to 93). Refusal text today is mixed: a definition path (`O.properties.p: ...`), or a parse prefix and a dotted path
  (`parse schema.json` / `$defs.O.properties.p.type: key "type" appears twice`).
* [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md),
  "More Information", "Issue #1" (line 251): new refusals name the position as a JSON Pointer where one exists, with the
  supplied source name when available; whole-file failures name the source without a pointer; existing errors keep
  their definition-path text until S1's migration (P4).
* `TestEngineHasNoProtocol` (row S47) sweeps every Go file of the module outside `internal/parity/` for protocol
  terms (`request`, `response`, `client`, `session`, `notification` and others in `testdata/protocol-terms.txt`).
* `.gitattributes` line 12 is `* text=auto eol=lf`.

## Decision Drivers

* **No third-party dependency of any kind** (owner, 2026-12-29, verbatim in "History of this record"): no module
  requirement, no download, no submodule, no vendored or transcribed third-party data. A gate depends only on files
  this repository authors.
* **Traceability.** Every case names the rows it checks, and every keyword-table entry and in-scope decided row has a
  case. A row with no case is a failure the gate reports, not a gap a reader has to notice.
* **Generated code is what is tested.** The generator is not a validator (row S33): a pass is defined on the decode,
  `Validate` and encode of generated code.
* **No silent skip.** A case that does not pass is either an expected failure backed by a decided row whose phase is
  not built, or a FAIL.
* **Red first.** A case's expected outcome is written from the keyword table, the row and the draft 2020-12 text
  before the engine's outcome is seen; a disagreement is investigated, never resolved by copying the engine's answer.
* **Determinism.** No wall clock and no network decides an outcome; the same outcome on every OS.
* **Standard library only**, Go for the harness and the coverage check (rows S18, S42 unchanged).
* **Built alongside P4** (owner, 2026-12-29, row CT24), so P4 starts from a measured baseline and moves it keyword by
  keyword.
* **Cost.** Compiling generated packages is a heavy run under the fleet's queue rules.

## Considered Options

* **I1.** An in-house corpus of hand-written cases, each traced to rows, with a coverage check over the records and an
  expected-failure list backed by rows.
* **I2.** Extend the existing engine cases (ACP plug-in, `internal/parity/`) with one case per keyword.
* **I3.** No corpus: rely on the 0001 PLAN's row-to-test map and per-package unit tests, with a check that each named
  test exists.

## Decision Outcome

Chosen option: "I1, an in-house corpus traced to rows", because it is the only option that tests the plug-in-free path
adopters use, makes a missing case a failure by reading the records themselves, and needs nothing from outside this
repository.

### What a case is

A case is one Go value in a table in `internal/conformance` (row CT3): one schema in the loader's form
(`{"$defs": {...}}`), the name of its root definition, the rows, keywords and interactions it checks, a `spec`
reference, and either a set of instances or an expected refusal. Its identifier is the `<group>/<name>` string it
declares; an instance's identifier is `<case>/<valid or invalid>/<instance name>`.

| Outcome | Meaning | Passes when |
| :--- | :--- | :--- |
| `generated` | the schema loaded, built, rendered and compiled; its instances ran | each valid instance passes CT7 and each invalid one CT8 |
| `refused` | load or build refused the schema | the error text equals the case's expected text exactly (CT9) |
| `xfail:<row>` | the outcome differs from the case's expectation, and `testdata/xfail.txt` lists the case or instance with a decided row whose phase is not built | the listed difference is the observed one (CT10) |

Anything else is a FAIL: an instance that disagrees with its expectation; a refusal whose text differs; a schema
expected to be refused that generates; generated code that does not compile; a panic; an expected failure that now
passes (a stale entry); a case of a malformed shape, or whose schema is not JSON without saying so (CT2, CT18).

### Coverage: which rows need a case

The coverage check reads its row sources from the records (CT5): the state table of
[0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md) (S1 to S55), the
keyword-policy rows KP01 to KP38 of [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md),
and the state table of [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md)
(F, C, B and X rows). A row whose ruling is `out of scope` needs no case. Every other row is in the corpus or listed in
`internal/conformance/testdata/outside.txt` with one class from this closed list:

| Class | Meaning | Rows at drafting |
| :--- | :--- | :--- |
| in the corpus | at least one case cites it | S1 to S6, S12 to S14, S21, S32, S39, S43 (the generated `Validate` recursion cap of 64), S45, S46, S49 to S51, S53 to S55; KP01 to KP38; F1 to F7, F11 to F14, B13 |
| `reflector` | Go to schema, not schema to Go | S7, S19, S20, S34 to S36 |
| `tool-profile` | the published tool schema | S24 to S31, S44 |
| `output` | check, publish, paths and output files | S8 to S11, S37, C1 to C5, C8, C10, C12, C13 |
| `process` | module, release, parity, licence, mutation, records | S15, S17, S18, S22, S23, S38, S40 to S42, S47, S48, F8, X3, X4 |
| `api-only` | an input or effect no schema file and instance can express: nil inputs, cancellation, concurrency, loader structure, `Build` input no loader makes | S52, B4 to B6, B9, B12, B14, B16, B18, B19 |
| `pinned-elsewhere:<test>` | needs an input over 1 MiB or filesystem state; the named test pins it | B1, B7, B8, B15 (`load.TestCaps`) |
| exempt, `out of scope` by its ruling | read from the ruling column, not listed | S16, S33, F9, F10, C6, C7, C9, C11, B2, B3, B10, B11, B17, B20, X1, X2 |

S43's caps and `$ref` confinement are pinned by `load.TestCaps` and `load.TestRefConfinement`; the corpus pins S43's
recursion cap, so S43 is in the corpus.

### Required cases per keyword (row CT6)

| Class | Keywords (KP row) | Required |
| :--- | :--- | :--- |
| bounded assertion | `minimum`, `maximum` (KP23); `minLength`, `maxLength` (KP25); `minItems`, `maxItems` (KP27); `minProperties`, `maxProperties` (KP28) | a valid and an invalid instance; an instance at the bound and one one past it; for lengths a multi-byte string at the bound (S13); for numbers a fractional bound and an exact-token bound; each interaction of CT12 |
| assertion | `type` (KP21); `enum`, `const` (KP22); `required` (KP13); `pattern` (KP26); `additionalProperties` (KP14); `items` (KP15) | a valid and an invalid instance; each interaction of CT12 |
| restricted | `not` (KP10); `if`, `then` (KP11); `propertyNames` (KP17); `unevaluatedProperties` (KP19); `$schema` (KP01); `$ref` remote (KP04); `$vocabulary` (KP05) | each allowed form accepted with a valid and an invalid instance where it asserts; one refusal per disallowed form the row names |
| structural | `$defs` (KP03); `$ref` local (KP04); `allOf` (KP08); `anyOf`, `oneOf` (KP09); `properties` (KP13); `discriminator` (KP37); `default` (KP31); `format` on integer and number (KP34) | an accept case whose instances show the decided behaviour: a merged type, a union decoded by signature or discriminator, a default applied on decode, a Go type chosen by format |
| annotated | `$id` (KP02); `$comment` (KP06); `title` (KP29); `description` (KP30); `deprecated` (KP32); `readOnly`, `writeOnly`, `examples` (KP33); `format` on string (KP34); `contentEncoding`, `contentMediaType` (KP35) | an accept case with an instance a checking reading would refuse, accepted (for example `format: email` with `"x"`) |
| refused | `$anchor`, `$dynamicRef`, `$dynamicAnchor` (KP07); `else` (KP12); `prefixItems`, `contains`, `minContains`, `maxContains`, `uniqueItems` (KP16); `patternProperties`, `dependentSchemas`, `dependentRequired` (KP18); `unevaluatedItems` (KP20); `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` (KP24); `contentSchema` (KP36); an unregistered `x-*` (KP38, S6); an unknown keyword (S1) | one refusal case per keyword, whose expected text names the keyword |

### State table

| ID | Input or state | Ruling | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| CT1 | Where the tests come from | decided (owner, 2026-12-29: "We need to write our own tests. I do not want this additional dependency. It creates a 3rd party dependency a gate will depend on."; "I do not want to use this suite") | Every case is written in this repository, as this repository's Apache-2.0 work. No module requirement, no download, no submodule, no fetch at test or build time, and no vendored, copied or transcribed third-party test data (the JSON-Schema-Test-Suite included). A case may cite the draft 2020-12 documents by name and section (CT27), never copy their text beyond a keyword name. `NOTICE` gains no entry. A gate that needs any file from outside the repository is a FAIL of this row | G-mod unchanged (the root `go.mod` requires nothing); `conformance.TestNoExternalInputs`: the package imports no `net` package, and every file the harness reads is under its own `testdata/`, through `os.DirFS`, or is one of CT5's record files in this repository. Plant: add a `net/http` import to the harness; the test fails |
| CT2 | The unit of the corpus | decided (accepted 2026-12-29) | A case is one Go struct value: its identifier, one schema in the loader's `{"$defs": {...}}` form, a root definition name, the rows it cites (CT4), the keywords and interactions it exercises (CT6, CT12), a draft 2020-12 reference (CT27), and either instances (valid and invalid, each with a name, its bytes and, where a row decides it, the refusal stage, CT8) or an expected refusal. Schemas are written in the loader's form, so no adapter rewrites one (the withdrawn draft's root wrapping is not built). One schema per case: a cross-file `$ref` is CT15. Every schema must parse as JSON, checked before any run; a case that deliberately carries bytes that are not JSON says so in a field, is allowed only when it expects a refusal, and fails the check if its schema does parse | `conformance.TestCaseShape`: a well-formed case; a case with no rows; with both instances and a refusal; with neither; with a repeated instance name; with a keyword or tag outside the closed lists; with a schema that is not JSON and no mark; with the mark on a schema that parses or on a case with instances. Each malformed one fails naming the case and the fault |
| CT3 | The format of a case | decided (owner, 2026-12-29: "Go table tests (Recommended)") | Cases are Go table tests: typed metadata (rows, keywords, interaction tags, `spec`, the expected stage) as struct fields; small schemas, one keyword each where the keyword allows; boundary families (n-1, n, n+1) and interaction families (`allOf`, `anyOf`, `oneOf`, `$ref`, nullable, closed) generated by loops or helpers, each generated case with a fixed identifier; byte-level inputs (invalid UTF-8, a byte-order mark, a missing final newline, CRLF) as `[]byte` literals. Group files are `cases_<group>_test.go`; all cases are in one aggregate that the coverage check and the run both iterate, so a case counted as covering is a case that runs. The existing 255 txtar engine cases stay as they are (CT26) | The compiler (an unknown field or a wrong type does not build); `conformance.TestCaseShape` (CT2) |
| CT4 | A case's row citations | decided (accepted 2026-12-29) | Each case cites at least one row ID. Each cited ID must exist in a row source (CT5) and be `decided`. A case citing an unknown ID, an `open` or `proposed` row, or an `out of scope` row fails the coverage check, naming the case and the ID | `conformance.TestConformanceCoverage`. Plants: a case citing `S99`; a case citing `F10` (out of scope); each fails naming the ID |
| CT5 | Rows and keywords with no case | decided (accepted 2026-12-29) | The coverage check (`conformance.TestConformanceCoverage`, a light Go test, not skipped under `-short`) iterates the case table of its own package at run time (it reads no Go source) and parses the row sources: the 0001 MADR's state table, the 0001 PLAN's keyword-policy table and the 0005 MADR's state table. It fails, naming each, on: an in-scope row no case cites; a row both cited and listed in `outside.txt`; a row in `outside.txt` with a class outside the closed list, or that does not exist; a keyword of CT6 missing a required kind. A row whose ruling is `out of scope` is exempt without a listing. While the corpus is built, `testdata/pending.txt` lists rows not yet given a case; the check also fails on a row in `pending.txt` that a case now cites (a stale entry), and the PLAN's last corpus phase deletes the file, after which the check fails if it exists, so the finished gate has no pending list | `conformance.TestConformanceCoverage`; `conformance.TestRowSources` (counts S1 to S55, KP01 to KP38 and the 0005 rows from fixture copies of the tables). Plants: remove the only case citing S13; list S13 in `outside.txt` as well as citing it; leave a cited row in `pending.txt`; remove the only refusal case of `else`. Each fails naming the row or keyword |
| CT6 | Required cases per keyword | decided (accepted 2026-12-29) | As the table "Required cases per keyword" states, by the keyword's class. A combination the table or a decided row refuses (for example a bound inside an `allOf` member while KP08 is unbuilt) is met by a refusal case or an expected failure citing that row | `conformance.TestConformanceCoverage`'s kind checks. Plant: drop the one-past-the-bound instance of `maxLength`; the check fails naming `maxLength` and the kind |
| CT7 | A valid instance of a generated case | decided (accepted 2026-12-29; carried from the withdrawn draft) | Passes when: decoding the instance into the root type succeeds; `Validate`, when the type has one, returns nil; encoding the value succeeds; decoding those bytes again gives a value `reflect.DeepEqual` to the first, whose `Validate` also returns nil. Byte equality with the instance is not required, because an open object drops undeclared members (0005 F3) and `default` is applied on decode. Where a row decides the bytes (S50's digits, a default written on encode, an open object's dropped member), the case adds an expected re-encoding, compared byte for byte | The generated `case_test.go` of each package; `conformance.TestVerdictValid` over hand-made outcomes. Plant: drop the second decode; engine plant CN2-03 (an encoder that drops a member) is no longer caught and the verdict test fails |
| CT8 | An invalid instance of a generated case | decided (accepted 2026-12-29; carried) | Passes when decoding returns an error or `Validate` returns one. Where a row decides the stage (S54 and S55: the decoder refuses; S13, S32 and the bounds: `Validate` refuses), the case names the stage, and a refusal at the other stage is a FAIL. A panic in either is a FAIL, never a refusal | `conformance.TestVerdictInvalid`. Plants: count a panic as a refusal; ignore the named stage; each fails |
| CT9 | A schema expected to be refused | decided (accepted 2026-12-29) | The case holds the whole expected error text, compared exactly, not line by line as engine cases do, so a refusal that names another keyword, another position or no source fails. The text follows the format its row decides: since 0005, new refusals name the JSON Pointer position and the source name when available (0005 MADR, "Issue #1", line 251); older refusals keep their definition-path text until S1's migration in P4, whose commit updates the cases' texts in the same change. Where an entry point takes a source name, the harness passes the constant `schema.json`, so the text is the same on every OS and checkout. A refusal case for a keyword (CT6, refused class) whose expected text does not contain the keyword fails the coverage check before any run | `conformance.TestRefusalCases`; the coverage check's keyword-in-text rule. Plants: compare by substring; a refusal case for `else` whose text lacks `else`; each fails |
| CT10 | A case or instance whose expected outcome needs a phase not yet built | decided (accepted 2026-12-29) | Listed in `internal/conformance/testdata/xfail.txt`, one line per case or instance: the identifier, the backing row, and the record and phase that builds it (for example `0001 P4 step 1`). The backing row must be `decided`. The gate fails on a difference not listed, on a listed entry whose case now passes (stale), and on an entry with an unknown, undecided or phase-less row. At drafting the baseline entries are the keywords `load.Definition` does not read (backed by KP01, KP02, KP05, KP06, KP17, KP25 to KP28, KP33, KP35), `allOf` on a definition (KP08, S45's note), `minItems` other than 1 (KP27, S53), the restricted `not`, `if`/`then` and `propertyNames` forms (S32, S14), strict decode and repeated names (S54, S55, P4 step 7) and the recursion cap (S43); the CN phases record the observed list | `conformance.TestExpectedFailures` over hand-made outcomes. Plants: accept a stale entry; accept an entry whose row is `open`; each fails |
| CT11 | A case and the engine disagree, and no decided row backs the difference | decided (accepted 2026-12-29) | Never resolved by editing the expectation to the engine's answer. Either the case is wrong (it misreads the row, the table or the draft 2020-12 text): fixed in the same commit, with the reason in the PLAN's execution record; or the engine is wrong: a deviation of the phase that found it, stopped and put to the owner, and the fix or a new row comes by amendment. An expected failure is never added to make a run green without a decided row behind it | The PLAN's deviation entries; CT10's row check |
| CT12 | Interactions | decided (accepted 2026-12-29) | Each assertion keyword of CT6 is exercised in each of: inside an `allOf` member merged into a type; inside an `anyOf` and a `oneOf` variant; behind a `$ref`; on a nullable type (S4; F5, F7 and F12 for null members); on a property of a closed object (S54, with the open object of F3 as its contrast). Rows S54 and S55 each have cases at the placements their rows name: a definition, an inline object property, a union variant, and for S55 a map property of a closed object; plus a repeated name in an open object and in a map of an open one (last value wins), and `a` against `A` in a closed object (exact case, S54). A repeated key in the schema file itself is refused at load | `conformance.TestConformanceCoverage`'s interaction tags; the cases. Plant: drop the `closed` tag from every `minLength` case, generated ones included; the check fails naming the pair |
| CT13 | Annotated keywords | decided (accepted 2026-12-29) | An annotated keyword is carried and never checked: its case holds an instance a checking reading would refuse, and that instance passes CT7. Where the table decides generated text (`description` as a doc comment, `deprecated` as a `Deprecated:` comment, `format` on an integer or number choosing the Go type), the case adds the expected exported API, in the listing `enginetest.API` produces, compared exactly | The cases. Plant: make `format: email` refuse `"x"` in a scratch copy of the emitter; the annotation case fails |
| CT14 | A local `$ref` other than `#/$defs/<name>` (`#`, `#/$defs/A/properties/b`, `#/properties/x`) | decided (owner, 2026-12-29: "Pin today's refusal (Recommended)") | "Local" in the 0001 keyword table's `$ref` row means `#/$defs/<name>` only. The corpus expects each of the other forms to be refused, with exact texts. The refusal cases cite KP04, the `$ref` row of a row source (CT4), since this record is not a row source (CT5). A dated pointer on the 0001 keyword table's `$ref` row records the reading (added 2026-12-29). A recursive root is written as a named definition | The `$ref` refusal cases; `conformance.TestConformance` |
| CT15 | A `$ref` to another file, and the load caps | decided (accepted 2026-12-29) | Outside the corpus: a case is one schema file (CT2). Same-module `$ref` and its confinement are pinned by `load.TestRefConfinement`, and the caps by `load.TestCaps` (S43; 0005 B1, B7, B8, B15), whose inputs exceed what a committed case should hold | `outside.txt` entries; the named tests |
| CT16 | Plug-ins and extensions | decided (accepted 2026-12-29) | No plug-in: `model.Input.Plugin` is nil, and only the engine-registered extensions (`x-open-enum`, `x-nullable`, `x-enum-labels`, row S6) are available. Any other `x-*` is a refusal case (KP38). The corpus tests the engine's own reading, not a protocol's | The refused cases; the harness's `Build` call |
| CT17 | Plants | decided (accepted 2026-12-29) | Every new test and gate of this record is seen failing on a deliberately broken input in a scratch clone (`scripts/plants.py`, phases `CN1` to `CN4`). Engine plants show the corpus catches the engine: code-point lengths counted with `len` (S13); enums generated open (S5); an encoder that drops a declared member (CT7); the `required` presence check removed; S1's unknown-keyword refusal skipped; a bound compared with `<` for `<=`. Each must fail at least one corpus case; a plant no case catches is a deviation, not a dropped plant | `testdata/plants.json` entries with phases `CN1` to `CN4`; G-plants |
| CT18 | Generated code that does not compile, a panic, a malformed case | decided (accepted 2026-12-29; carried) | FAIL every time, never an expected failure without a row and never a skip. Compile failures are reported per package from `go test -json`, so one broken package does not hide the others | `conformance.TestOutcomeOfBuildFailure` over a recorded `go test -json` stream. Plant: map a build failure to a pass; the test fails |
| CT19 | Placement and runtime | decided (accepted 2026-12-29) | A test-only package `internal/conformance` in the root module; cases in its `_test.go` files (CT3), `xfail.txt`, `outside.txt` and (while building) `pending.txt` under its `testdata/`. Not under `internal/parity/`, so its Go files, case tables included, fall under `TestEngineHasNoProtocol`'s sweep and keep clear of the protocol terms; generated code is written to a temporary module, never committed. The heavy test `TestConformance` follows `TestEngineBehaviour`: one temporary module, one package per generated case, one `go test -json -count=1 ./...` under `GOWORK=off`, `GOFLAGS=-mod=mod`, `GOTOOLCHAIN=local` and `GOPROXY=off`, generation in parallel subtests, a failed module kept in the test's artifact directory. No timeout or measured time decides an outcome; the PLAN records the wall time and host class. A run past a host queue's cap is an infrastructure stop, not a result | `go list ./internal/conformance`; `TestEngineHasNoProtocol` over the package |
| CT20 | Where the heavy run runs | decided (owner, 2026-12-29: "Inside go test ./... (Recommended)") | `TestConformance` runs inside `go test ./...` and is skipped under `-short`, as `TestEngineBehaviour` is: so in G-test, G-race, CI on three OS and each phase gate that runs the package. No build tag, `make` target or separate CI job. The coverage check (CT5) is light and runs under `-short` too. Every full test run pays the compile of the corpus packages, measured at CN2 | G-conformance; `go test -short ./internal/conformance` skips `TestConformance` and runs the coverage check |
| CT21 | Windows path handling and line endings | decided (accepted 2026-12-29) | Case and instance identifiers are strings the table declares, with `/` as the only separator, never built with `filepath`. Case and group names match `^[a-z0-9]+(-[a-z0-9]+)*$` and identifiers are unique ignoring case (as 0005 C10 asks of output names). Generated package directories derive from the identifier with `/` and `-` replaced by `_`, checked for collisions; `filepath` is used only to write the temporary module. `.gitattributes` (`* text=auto eol=lf`) keeps the Go sources LF, so an instance holds a carriage return only where its literal writes `\r`, and bytes and expected texts are the same on every OS. Expected refusal texts carry no OS path (CT9) | `conformance.TestCaseIDs` (a `\`-separated ID refused, a case-folded collision and a directory collision refused); the pre-push run on the Windows laptop. Plant: build an ID with `filepath.Join`; the test fed a `\`-separated path fails |
| CT22 | Order and determinism | decided (accepted 2026-12-29) | Cases run and report in sorted identifier order, whatever order the table holds them in; `xfail.txt`, `outside.txt` and `pending.txt` are sorted, one line per entry, so a change is a one-line diff; the coverage check fails on an unsorted file | `conformance.TestListsSorted`. Plant: run cases in map order; the order test fails |
| CT23 | Relation to `v0.1.0` | decided (owner, 2026-12-29: "Regressions block, gaps don't (Recommended)") | `v0.1.0` does not wait for the corpus to be complete: expected failures may remain, rows may still be in `pending.txt`, and records outside the row sources may be uncovered at the tag. A regression or a stale expected-failure entry fails the tag's test run like any failing test, and is fixed or ruled before the tag. No exclusion flag is added to the tag's run. The C-1 ruling's "not a `v0.1.0` gate" means this | CT10's tests; the 0001 PLAN's P7 pointer (PLAN, "Docs") |
| CT24 | Relation to 0001 P4 | decided (owner, 2026-12-29: "New record, built alongside P4 (Recommended)", not superseded by the later rulings, which concern the source of the tests; the mechanics by acceptance, 2026-12-29) | The coverage check and the first keyword groups (CN1 and CN2) land before P4 step 1, so P4 starts from a measured baseline in which every keyword P4 has not built is an expected failure backed by its row. Each P4 commit that changes a corpus outcome updates `xfail.txt` (and, at S1's migration, the refusal texts) in the same commit. A new FAIL that P4 introduces is a P4 deviation, not a new expected failure. P4's exit does not require `xfail.txt` to be empty: entries P4 does not clear stay, each naming its row and phase | The P4 commits' `xfail.txt` diffs; the 0001 PLAN's P4 note pointing here |
| CT25 | Relation to 0005 F10 | decided (accepted 2026-12-29) | F10 ("A differential run of the JSON Schema Test Suite", out of scope) stays as written and needs no pointer: this record runs no suite of any kind | None |
| CT26 | Relation to the existing engine cases and unit tests | decided (accepted 2026-12-29) | Unchanged and additive. Engine cases keep running through the ACP plug-in under `internal/parity/`; unit tests keep pinning their rows as the 0001 PLAN's row-to-test map says. The corpus adds the plug-in-free, keyword-indexed view and the coverage check; it moves and deletes no existing test | None; the PLAN's scope |
| CT27 | The reading a case's expectation comes from | decided (accepted 2026-12-29) | Each accept case for a supported or restricted keyword names, in its `spec` field, the draft 2020-12 document (Core or Validation) and the keyword's section title it reads the expectation from, alongside its rows. It is a reference for a reviewer, not copied text (CT1). Where the 0001 table departs from the draft (a refused or restricted form), the row decides and the case says so | The coverage check's `spec` rule: an accept case with an empty `spec` fails |
| CT28 | A later record that decides schema-to-Go behaviour | decided (accepted 2026-12-29) | The row sources are a closed list held by the coverage check and named in CT5. A later record whose rows change generated code amends this record to add its state table, in the same change as its first case | The amendment; `conformance.TestRowSources` |

### The owner's rulings and the options

**CT3, the format of a case.** The draft offered three: txtar archives read by `enginetest.ParseArchive` (then
recommended), Go table tests, and one JSON fixture file per case. The owner chose from the coordinator's comparison:
"Go table tests (Recommended)", 2026-12-29. In brief:

* Go tables: typed metadata (rows, keywords, expected stage) as struct fields; boundary (n-1, n, n+1) and interaction
  (`allOf`, `anyOf`, `oneOf`, `$ref`, nullable, closed) families generated by loops or helpers; the coverage check in
  the same package iterates the case slice at run time (the draft said it would have to read Go source; that was
  wrong); small one-keyword schemas, with a "schema parses as JSON" pre-check; `[]byte` literals for byte-level inputs
  (invalid UTF-8, a byte-order mark, a missing final newline, CRLF). Cost: JSON inside Go literals is harder to
  review, and the files fall under lint and the protocol-term sweep.
* txtar: the engine cases' format, but it cannot express those byte-level inputs as written:
  `enginetest.ParseArchive` forces a trailing newline on every file (`enginetest/archive.go`, `fixNewline`) and
  `.gitattributes` forces LF. Metadata is free text behind a header parser.
* JSON fixtures: a repeated member name or a malformed instance must be stored as a string; a reader of its own.

The existing 255 txtar engine cases stay as they are.

**CT20, where the heavy run runs.** "Inside go test ./... (Recommended)". Not chosen: a `make conformance` target
before a push only (a P4 commit would not be checked by it); a separate CI job (CI minutes, repeating the local run).

**CT14, other local `$ref` forms.** "Pin today's refusal (Recommended)". Not chosen: expected failures with JSON
Pointer resolution added to P4 (P4 grows by a loader and model change); leaving the forms out of the corpus (the
table's "local" stays unpinned).

**CT23, tag gating.** "Regressions block, gaps don't (Recommended)". Not chosen: excluding `TestConformance` from the
tag's run (a known regression could ship); a full gate waiting for an empty `xfail.txt` (later phases would block the
tag).

### Confirmation

* `python3 scripts/check_records.py --check-all` and markdownlint exit 0 on this record and its PLAN.
* Every decided row has its test or plant in the PLAN, and each plant is seen failing in a scratch clone.
* The coverage check fails, naming the row, when the only case citing an in-scope row is removed.
* A planted engine bug fails at least one corpus case (CT17), so the corpus is shown to catch the engine, not only its
  own harness.

## Consequences

* Good, because nothing outside the repository takes part: no download, no vendored data, no licence entry, no gate
  that depends on another organization's commits.
* Good, because the coverage check reads the records, so a new decided row, or a keyword-table entry, without a case
  fails the gate instead of waiting for a reader to notice.
* Good, because the plug-in-free path adopters use is tested through generated code, keyword by keyword, with the
  interactions the decided rows care about (S54, S55, nullability, unions, `$ref`).
* Good, because `xfail.txt` makes P4's progress a one-line diff per keyword, and each entry names the row and phase
  that clears it.
* Neutral, because the cases are written from this repository's reading of draft 2020-12 and the 0001 table: they do
  not give the independent reading an external suite would. CT11 and CT27 (expectations written from the table and the
  draft before the engine's answer is seen; a disagreement is never copied over) are the mitigation, not a substitute.
* Neutral, because the existing engine cases and unit tests stay as they are (CT26); some keywords are pinned twice.
* Good, because boundary and interaction families are generated by helpers, and byte-level inputs are exact literals.
* Bad, because schemas and instances are JSON inside Go literals, harder to review than files, and the case tables
  fall under lint and the protocol-term sweep.
* Bad, because the corpus is written by hand: tens of cases and a few hundred instances before P4 ends, each reviewed.
* Bad, because the heavy run compiles a package per generated case and competes for the host queue.
* Bad, because exact refusal texts (CT9) change when P4 migrates S1's error format, so that P4 commit carries a wide
  expectations diff.

## Pros and Cons of the Options

### I1. An in-house corpus traced to rows

* Good, because it meets the owner's rulings and the traceability driver.
* Good, because it reuses `TestEngineBehaviour`'s compile pattern.
* Bad, because it is new hand-written test data and a heavy run.

### I2. Extend the engine cases

* Good, because the harness exists.
* Bad, because every engine case runs through the ACP plug-in (`meta.json`, `x-side`), so the plug-in-free path stays
  untested.
* Bad, because the engine cases live under `internal/parity/`, which is ACP's, and mix protocol behaviour with keyword
  behaviour; a coverage check over them would have to tell the two apart.

### I3. No corpus; check the row-to-test map

* Good, because it costs least.
* Bad, because a named test existing does not show that generated code behaves; and the map names a test per row, not
  a case per keyword and interaction.

## More Information

* Owner rulings, 2026-12-29, verbatim: on finding C-1, "New record, built alongside P4 (Recommended)"; later the same
  day, on the first draft's questions, "We need to write our own tests. I do not want this additional dependency. It
  creates a 3rd party dependency a gate will depend on." and "I do not want to use this suite". Then, on this record's
  four open rows: "Go table tests (Recommended)", "Inside go test ./... (Recommended)", "Pin today's refusal
  (Recommended)" and "Regressions block, gaps don't (Recommended)".
* Related records: [0001-MADR-shared-go-stdlib-schema-generator.md](0001-MADR-shared-go-stdlib-schema-generator.md)
  (keyword table; rows S1 to S55);
  [0001-PLAN-shared-go-stdlib-schema-generator.md](0001-PLAN-shared-go-stdlib-schema-generator.md) (KP01 to KP38; P4
  and its note pointing here);
  [0005-MADR-public-engine-fidelity-confinement-and-bounds.md](0005-MADR-public-engine-fidelity-confinement-and-bounds.md)
  (F, C, B and X rows; the refusal format in "Issue #1");
  [0007-REPORT-ecosystem-and-standards-assessment.md](../reports/0007-REPORT-ecosystem-and-standards-assessment.md)
  (§1.5, Q2, Q3). The PLAN is [0009-PLAN-in-house-schema-conformance-tests.md](0009-PLAN-in-house-schema-conformance-tests.md).
