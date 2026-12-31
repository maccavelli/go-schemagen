# Changelog

All notable changes to this module. It has no tag yet; its first, `v0.1.0`, follows the 0001 PLAN's P4,
which titles the section below `v0.1.0`.

## Unreleased

### Changed

- Every public operation takes a `context.Context` first, a v0 signature change row S40 of
  `docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md` allows: `load.ParseSchema(ctx, b, ext)`,
  `model.Build(ctx, in)`, `emit.Render(ctx, m, l, builds)`, `emit.RenderFile(ctx, f, l)`,
  `output.Check(ctx, dir, root, files, layout)` and `output.Write(ctx, dir, files, layout)`; `load.Loader`'s methods
  already did. A nil context is refused with an error naming the operation, never a panic. Each operation stops at
  its next check once the context is done and returns an error wrapping the context's, with no partial result;
  `Check` runs the go command under the context and drains its output for at most two seconds after it exits or is
  killed; `Write` stops between publication steps and names the files replaced, pending and not yet removed (rows
  B4 to B6, B14, B18 and B19 of `docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md`; see
  `docs/architecture.md`, "Cancellation"). `load.DuplicateKey` keeps its signature and takes no context.
- `output.Check`'s shared source importer holds standard-library packages only, and is replaced whole once 128 MiB of
  source has been parsed into it; a call in progress keeps the one it started with. Each call removes the files it
  parsed from the importer's file set when it ends, so a long-lived process keeps only the standard library: before,
  every call's files stayed for the life of the process. A call whose host check imports a package outside the
  standard library and the root's module runs that check on a private importer, the standard library included, so the
  other package is read afresh on every call instead of being cached for the life of the process; so does a call where
  a `vendor` copy under a GOPATH `src` tree or in GOROOT takes a standard-library path's place, including one that
  appears while the call runs, and a call whose standard-library answer came from `go list` in the process's working
  directory is not remembered for later calls (rows B12 and B19 of
  `docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md`; see `docs/architecture.md`, "The
  importer of `Check`").
- `model.Build` refuses the boolean schema `false` at a value-schema position (a definition, property, `items`, or
  `anyOf`, `oneOf` or `allOf` member, at any depth and under `not`), naming the position. It was read as a permissive
  shape, which generated code that accepted values the schema excludes (row F2 of
  `docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md`).
- `model.Build` refuses `unevaluatedProperties: false` at a catch-all and elsewhere, and an object with no
  properties and `additionalProperties: false` as a property, `items` schema or map value, which was typed
  `map[string]any` (rows F11 and F13).
- `const: null` is the null variant of a union when it is a bare direct `anyOf` or `oneOf` member whose siblings
  are each proven to reject null (a `type` that excludes it; a member with no `type` admits null, `properties` and
  `required` constrain only objects); a null that two members would match, and a `const: null` or `default: null`
  anywhere else, are refused (rows F5, F6 and F12). `default: null` on an optional nullable pointer field is unchanged: no default code, no
  documentation line.
- `load.Definition` records whether `const` and `default` were present, a null included: `HasConst`, `HasDefault`
  and `ClearDefault`. `DeepCopyDefinition` keeps the marks.
- `load` reads `const`, `default` and registered `x-` keywords from a node's decoded keys, so a key written with a
  JSON escape (`"\u0064efault"`) is the same keyword. Such a `default` was dropped without notice and an escaped
  `x-` key was refused as unknown.
- When an input breaks several of these rules, the refusal reported is deterministic on every OS (row F14):
  definitions in sorted order, and within one the subschema order, with a union's null-member overlap after its
  members' checks and before the definition's other checks.
- The new refusals of rows F2, F4 to F6 and F11 to F13 name the position as a JSON Pointer, prefixed with
  `model.Input.File` when it is set (`api/schema.json#/$defs/S/properties/v`; `#/$defs/S/properties/v` without a
  source name).

- `output.Write` and `output.Check` hold every path to one contract and report it with the new sentinels
  `output.ErrInvalidPath` and `output.ErrPathCollision` (rows C1 to C5 and C10). A name, directory or `Layout.Dirs`
  segment outside `A-Z a-z 0-9 . - _`, starting with `.` or `-`, a device name, a trailing dot, or a `...` directory
  is refused rather than cleaned; so are two paths equal under ASCII case folding, including a case variant of an
  entry the layout directories already hold, on every OS. A `File.Dir` that is not `""` and not listed exactly in
  `Layout.Dirs` is refused (it used to be written outside every layout rule, and `Check` typed it as a root file).
  The output root is opened once as an `os.Root` and every `Write` operation goes through it; a symbolic link, a
  Windows reparse point or a wrong-kind entry at a layout directory, a generated target or a stale candidate is
  refused with its relative path before anything is replaced. `Check` runs the same preflight before it starts
  the `go` command, reads and parses the output tree through the root, names overlay backing files by index
  only, and no longer type-checks a file of a second layout directory as a root file. A `File.Name` with a
  separator is now this refusal, not a staging failure. A `Layout.Dirs` entry with a segment that ends in
  `_gen.go` or `_gen_test.go` is refused too (row C13): the next run would have read the folder as a stale
  generated file. So is any segment that ends in `.go`, in any letter case, such as `gen.go`: `Write` would succeed
  and `Check` then fail on a directory where it expects a Go source file.

- `load.Loader` bounds a run's reading (rows B1, B7 to B9 and B15 of the 0005 MADR): `load.Limits` and
  `load.NewLoader`, with the defaults of S43 as caps that a caller may lower and not raise; `Acquire` reads at most one
  byte past the file cap or the run budget left and walks each input once for a repeated key, nesting past 128 and
  an `enum` array of more than 10,000 entries, refusing with `*load.LimitError` and a JSON Pointer; `DecodeSchema`
  decodes what `Acquire` returned. `load.ParseSchema` and `load.DuplicateKey` keep their signatures and now apply the
  same caps with the defaults. A property, `$defs` member, pattern property or dependent schema named `default`,
  `const`, `enum`, `examples` or `x-...` holds a schema: its `enum` arrays are counted. A depth or enum refusal from `Acquire` names the input by its label, before the
  pointer. The package also exports the defaults as `DefaultFileBytes`, `DefaultRunBytes`, `DefaultMaxDepth`,
  `DefaultMaxEnum` and `DefaultMaxRefHops`.
- `model.Build` bounds its input (rows B13 and B16): a pointer cycle among `Definition` values or subschema nesting
  past 128 levels is refused with its position, and a chain of local `$ref` hops past 64 is refused naming the
  definition. `model.Input.MaxRefHops` lowers the cap; zero is 64, and a negative or higher value is refused. A
  cycle with no indirection is reported as that cycle, not as a long chain.
- The ACP plug-in reads each of its JSON inputs once per run, through one `Loader` (`acpload.Inputs`,
  `acpload.NewInputs`, `acpload.CommittedFrom`), which `paritygen` shares between the committed load and the unstable
  render; `WriteUnstableManifest` and `PromoteStable` are runs of their own. A cap refusal in an ACP input names the
  file. Generated output is unchanged.

### Documented

- `additionalProperties: false` on an object with properties drops unknown keys on decode, as with no
  `additionalProperties`; it does not refuse them. Strict decode is the 0001 MADR's row S54 (row F3).
