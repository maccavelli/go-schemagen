# Engine performance and hardening assessment

Date: 2026-12-27  
Follow-up issue: [#1](https://github.com/maccavelli/go-schemagen/issues/1)  
Scope: committed engine at `cf0ed33`, with the then-uncommitted FM1 tree; current `HEAD` `6d7a4e9` adds FM1 mutation tooling only.  
Method: source review, existing benchmarks, CPU and allocation profiles, Go 1.27.5 tooling checks, and comparison with open-source Go schema tooling.

This report records observations and recommendations. It decides nothing and approves no implementation.

## Executive assessment

The committed repository is real and green, but it is not yet "absolute fastest" or release-hardened.

- `main` was level with `origin/main` at `cf0ed33` when the assessment began. FM1 was subsequently committed as `6d7a4e9`.
- P2 is complete: ACP regeneration is byte-identical and mutation parity finished with `0 FAIL`.
- P3 to P7 are not built: there is no journaled publish, reflector, tool-schema profile, or benchmark gate.
- The assessment baseline contained 484 tracked files, 169 Go files, and 12 module packages; the module remains standard-library-only.
- FM1 makes mutation testing faster. It does not make the generator faster.
- The public engine already has measurable allocation-heavy paths and silent schema-fidelity bugs that should be fixed before adopter work begins.

## Current state

### What is implemented

- `load`: draft 2020-12 definition reading, strict keyword handling, duplicate-key detection, extension registry, provenance, and deep copy.
- `model`: schema resolution, naming, union and object construction, plug-in hooks, defaults, validation planning, and rule application.
- `emit`: AST-based Go emission, generated validation runtime, decoding helpers, layouts, and plug-in text.
- `output`: generated-code type checking and staged writes.
- `enginetest`: txtar cases, in-process type checking, API listings, and runtime copying.
- `internal/parity/acp`: the test-only ACP plug-in and pinned SDK inputs.
- `internal/parity/cmd/paritygen`: the parity command, engine cases, fuzz targets, and E1/E2 benchmarks.
- `internal/mutate` and the Python gate scripts: mutation testing, parity comparison, sharding, merging, and GOOS scan gates.

### What is not implemented

- P3 journaled publish, `check`, `recover`, and the `encoding/json/v2` codec profile.
- P4 consolidated keyword policy, restricted forms, RE2 allow-list, code-point lengths, `if`/`then`, and resource caps.
- P5 reflector, runtime cache, output profiles, and nested benchmark module.
- P6 tool-schema matrix, provider limits, and golden corpus.
- P7 benchmark gate, release checks, changelog, and three-OS release proof.

### Documentation drift

- `README.md:6-7` still says the repository contains no engine code.
- `docs/README.md:9-10` says the same. *(No longer true from `cc661a0`: FM2's commit corrected it; 0005 MADR X3.)*
- `docs/architecture.md` is current, but its tree still describes `docs/reports/` as not yet created. *(No longer true: the tree now says reports/ is "created with the first report"; 0007 D7.)*

## Measured baseline

The existing benchmarks were run on Linux against the current tree:

| Benchmark | Time | Memory | Allocations |
| --- | ---: | ---: | ---: |
| E1 `BenchmarkRegenerateACP` | 1.16 to 1.55 s/op | 239 to 318 MB/op | 3.32 to 4.33 M/op |
| E2 `BenchmarkGeneratePerDefinition` | 0.59 to 0.89 s/op | about 116 MB/op | about 1.52 M/op |

E2 covers 203 definitions, or roughly ~~2.1 to 3.1 microseconds~~ 2.9 to 4.4 milliseconds per definition *(corrected 2026-12-29 by
0007-REPORT-ecosystem-and-standards-assessment.md: 0.59 s and 0.89 s over 203)*.

The profiles are directional because the runs were short, but the allocation evidence is clear:

| Path | Observed share | Meaning |
| --- | ---: | --- |
| `output.Check` | about 29% of E1 CPU | Type checking is a first-class generator cost. |
| Source importer | about 25% cumulative E1 CPU | Imported source is repeatedly opened, read, and parsed. |
| `go/printer` | about 41% of E2 allocated bytes | Rendering is the largest E2 allocation consumer. |
| `load.(*Definition).UnmarshalJSON` | about 22% of E2 allocated bytes | Schema nodes are decoded and re-encoded through multiple intermediate forms. |
| `model.subschemas` | about 3.5% of E2 allocated bytes | Recursive validation repeatedly allocates child lists and paths. |
| `load.exactKeys` | about 3% of E2 allocated bytes | Every node is unmarshaled into another map for case checks. |
| Duplicate detection | about 1.8% of E2 allocated bytes | The document is token-walked before normal decoding. |

These percentages overlap and must not be added together.

## Codebase assessment

### Load

`load.ParseSchema` currently performs several full or partial passes over the same JSON:

1. `DuplicateKey` token-walks the document.
2. `json.Unmarshal` extracts `$defs`.
3. Each definition enters `Definition.UnmarshalJSON`.
4. `splitNode` unmarshals into `map[string]json.RawMessage`, removes fields, and marshals the map again.
5. `DecodeStrict` calls `exactKeys`, which unmarshals the object into another map.
6. `refuseNull` unmarshals it again.

See `load/load.go:106-243` and `load/load.go:386-417`.

This is correct but allocation-heavy. It also makes presence-sensitive keywords harder to represent correctly.

### Model

The model performs repeated recursive walks for references, typability, deprecation, keywords, unions, defaults,
and validations. Helpers such as `subschemas` allocate child slices and path strings during each walk.

The model is also mutable after `Build`. Plug-in hooks receive `*Model` and `*Namer`, and exported slices and maps remain mutable. There is no post-hook invariant validation or sealed representation.

### Emit

`emit.(*GoFile).render` currently:

1. calls `format.Node` into a buffer;
2. calls `format.Source` on that buffer, parsing it again.

In addition, `layout.decl` calls `printedSize(d.Body)` for every function body, which invokes `format.Node` again merely to estimate layout space.

See `emit/file.go:291-310` and `emit/file.go:503-518`.

The output is deterministic and byte-identical, but the pipeline prints and parses more than necessary.

### Output

`output.Check` uses `importer.ForCompiler(fset, "source", nil)`. See `output/check.go:390-418`.

The E1 profile shows substantial time in `go/build.Context.Import`, file reads, parsing, and `go/types` import
processing. The process-global shared importer also serializes imports and grows its `token.FileSet` for the
life of the process.

`output.Write` joins caller-controlled paths without validation. See `output/write.go:40-99`. The same applies to `FileBuild.Name`, `File.Dir`, `File.Name`, `Layout.Dirs`, and stale-file deletion.

### Generated code

The generated decoders contain additional hot spots that are outside the three generator-throughput items below but worth a follow-up:

- `foldKeys` scans the decoded object map once per field name, making common exact-key decoding O(fields x keys).
- Map validation sorts keys on every call to preserve deterministic error order, which allocates even for valid values.
- `skipInvalid` decodes an array into `[]json.RawMessage` and then decodes each item again.

## Top three performance improvements

### P1. Replace the multi-pass JSON loader with one `jsontext` pass

Use Go 1.27's `encoding/json/jsontext` decoder to:

- read each object member once;
- reject duplicate keys immediately;
- enforce exact keyword case;
- dispatch known keywords directly into `Definition`;
- retain raw values for extensions;
- preserve number text as `json.Number`;
- track presence separately for `const` and `default`.

This is the largest generator-side allocation opportunity. A reasonable first target is 30% fewer E2 allocations, but the target must be measured rather than assumed.

Go 1.27's v1 `encoding/json` is already backed by v2. Merely changing the import path will not solve this problem; the win comes from removing custom `UnmarshalJSON` and map round-trips.

**Acceptance criteria**

- Duplicate-key, unknown-key, wrong-case, null, and malformed-JSON errors remain stable.
- Extension values remain compacted raw JSON.
- Defaults keep exact number text.
- E2 allocation count falls by at least 30%.
- ACP parity remains byte-identical.

### P2. Reduce rendering to one canonical formatting pass

Choose one of these designs:

- emit deterministic source directly and run `format.Source` once; or
- keep the AST path but construct canonical doc comments and positions so the second parse is unnecessary.

Also remove the per-body `format.Node` sizing pass.

**Acceptance criteria**

- ACP output remains byte-identical on macOS, Linux, and Windows.
- E2 allocated bytes fall by at least 20%.
- No function body is formatted solely to estimate its printed size.
- Golden and determinism tests remain green.

### P3. Replace source importing in `output.Check` with export-data importing

Use a module-aware export-data importer:

1. Run `go list -export -deps -json` once per check or toolchain context.
2. Feed the resulting export files to `importer.ForCompiler(fset, "gc", lookup)`.
3. Keep source importing only for module-local packages that must be checked against the generated root.
4. Make caches per-run or bounded, not an unbounded process-global `token.FileSet`.

**Acceptance criteria**

- Cold E1 time falls by at least 20%.
- Standard-library imports do not use the source importer.
- Module-local generated-root dependencies still type-check correctly.
- Linux, macOS, and Windows results agree.
- No cache grows without bound in a long-lived process.

## Top three hardening improvements

### H1. Fix silent schema-fidelity bugs around `false` and `null`

`load.Definition` explicitly treats both boolean schemas as permissive:

> "We ignore the semantic difference in codegen and treat both as permissive/unknown shapes."

See `load/load.go:91-94`.

`model.TestBooleanSchema` then requires `false` to become `KindAny` or `json.RawMessage`, which accepts every JSON value. That is the opposite of JSON Schema's meaning.

There is a related presence bug:

- `Const any` cannot distinguish absent from `"const": null`.
- `Default any` cannot distinguish absent from `"default": null`.

As a result, `{"const": null}` can silently behave like no constraint.

**Required change**

- Add explicit presence bits or wrapper types for `const` and `default`.
- Refuse `false` schemas with file and JSON pointer until an uninhabited Go type is implemented.
- Add differential cases against the JSON Schema Test Suite for boolean schemas and null constants/defaults.
- Amend MADR 0001 row S21. Preserving ACP bytes is not sufficient justification for emitting semantically wrong code.

**Acceptance criteria**

- `false` never generates a permissive `json.RawMessage` type.
- `const: null` is either enforced or refused with a precise diagnostic.
- `default: null` is either applied intentionally or refused with a precise diagnostic.
- Every case names the file and JSON pointer.

### H2. Confine every output filesystem operation

`output.Write` joins caller-controlled paths without validation:

```go
filepath.Join(dir, f.Path())
```

See `output/write.go:40-99`.

A plug-in can supply `../../outside.go` or an absolute path and escape the output directory. Ordinary `filepath.Join` also does not provide symlink confinement.

**Required change**

- Reject empty, absolute, escaping, backslash, NUL, and non-canonical paths at the public API boundary.
- Use Go 1.27's `os.OpenRoot` and `os.Root` methods for reads, staging, renames, and removals.
- Add tests for `..`, absolute paths, Windows drive and UNC paths, and symlink escapes.

**Acceptance criteria**

- No generated file can be read, written, renamed, or removed outside the output root.
- Stale-file discovery is confined to the output root.
- Symlinks that resolve outside the root are refused.
- Error messages name the rejected path and the boundary violation.

### H3. Make public operations bounded and cancelable

The public pipeline has no `context.Context`:

- `load.ParseSchema`
- `model.Build`
- `emit.Render`
- `output.Check`
- `output.Write`

`output.Check` also uses `exec.Command`, not `exec.CommandContext`, for cross-platform compilation. The model
performs repeated recursive walks without explicit depth, node, or input limits. Those limits are planned for
P4, but the public engine already exists.

**Required change**

- Add context-aware variants while retaining non-context wrappers if needed.
- Add configurable limits for input bytes, depth, nodes, definitions, enum size, and pattern length.
- Put cross-compilation under a context and timeout.
- Return typed limit errors with the schema path.

**Acceptance criteria**

- A canceled context stops parsing, building, rendering, checking, and writing at safe boundaries.
- Cross-compilation cannot outlive its context.
- Over-limit schemas fail with a typed error and a precise path.
- Limits are configurable and have safe defaults.

## MADR and PLAN evaluation

### What is strong

- Standard-library-only constraint.
- Byte-identical ACP parity as a hard gate.
- Mutation parity instead of the original, misleading zero-survivor target.
- Explicit state tables and plants.
- Separation of protocol code into plug-ins.
- Phased adoption rather than a fleet-wide rewrite.

### What needs amendment

1. **S21 codifies incorrect behavior.** `false` schemas must not generate permissive `json.RawMessage` types.
2. **Performance arrives too late.** E1 and E2 exist, but the benchmark gate is P7. There are no allocation budgets, cold-check benchmark, or generated decode and validation benchmarks yet.
3. **Hardening arrives after public exposure.** Journaled publish is P3 and resource caps are P4. Path confinement,
   null/false fidelity, and basic execution bounds should land before an adopter uses the module.
4. **The public model is mutable and unsealed.** Plug-in hooks receive mutable models, and there is no post-hook
   invariant validation. A sealed, validated artifact would make the public boundary safer and easier to optimize.

5. **FM1 is orthogonal to generator throughput.** It improves the mutation gate, not load, model, emit, or check performance.
6. **Documentation drift is already present.** The root README and docs index still claim that no engine exists.

## Go 1.27.5 idiom check

`go fix -diff ./...` is clean. The code already uses current idioms well:

- `slices` and `maps` iterators;
- `reflect.TypeFor`;
- `errors.AsType`;
- `strings.Lines`;
- generic helpers;
- `testing.B.Loop`.

The missing Go 1.27 opportunities are specific:

- `encoding/json/jsontext` for the loader and streaming generated decoders;
- `os.Root` for confined filesystem access;
- `testing/synctest` for future staged-timeout tests;
- `runtime/pprof` goroutine-leak profiles for long-running tests.

Generic methods and experimental SIMD should not be forced into this codebase. Neither solves a measured bottleneck.

## Open-source references

- [google/jsonschema-go](https://github.com/google/jsonschema-go) uses immutable `Resolved` artifacts, precomputed required-property sets, compiled patterns, and cached reflection metadata.
- [santhosh-tekuri/jsonschema](https://github.com/santhosh-tekuri/jsonschema) uses queued compilation, resource and depth limits, cycle detection, and compiled validators.
- [invopop/jsonschema](https://github.com/invopop/jsonschema) has useful reflection coverage, but also warns against copying mutable defaults and panic-based public boundaries.
- The [Go 1.27 release notes](https://go.dev/doc/go1.27) document `jsontext`, `os.Root`, faster v1 JSON unmarshalling, new modernizers, and synctest additions.

## Recommended order

1. Close FM1's pending gates and commit it.
2. Amend 0001 for the `false` and null fidelity bug and output-path confinement.
3. Add a measured optimization plan, likely a new `0004`, with P1 to P3 above, allocation targets, cold and warm benchmarks, and byte-parity gates.
4. Pull minimal P3 and P4 hardening forward before starting the reflector or adopter migrations.

## Follow-up acceptance checklist

- [ ] `false` schemas never generate permissive types.
- [ ] `const: null` and `default: null` have explicit, tested semantics.
- [ ] Output paths cannot escape the configured root.
- [ ] Public operations accept cancellation and enforce resource limits.
- [ ] Schema loading performs one canonical pass per document.
- [ ] Rendering performs one canonical formatting pass.
- [ ] `output.Check` uses export data for non-local imports.
- [ ] E1 and E2 have cold and warm allocation budgets.
- [ ] ACP parity remains byte-identical on three operating systems.
- [ ] MADR 0001 and the relevant PLAN are amended before implementation.
