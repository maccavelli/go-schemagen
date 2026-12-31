# Architecture

How this repository is put together, as it is now. This file carries no
history and no rationale — when you want to know *why* something is this
way, the decision records under [decisions/](decisions/) hold the argument,
and [README.md](README.md) points at the ones people ask for most.

## What it is

`go-schemagen` is the fleet's shared schema generator: Go standard library only, covering JSON
Schema to Go types, `Validate` and decode code. Go struct to JSON Schema at build time is planned
(phase P5 of the 0001 PLAN). It is
built by splitting out the `cmd/generate` engine of `acp-go-sdk2` (load, model, emit, output),
with protocol tables as plug-ins, and it replaces runtime schema reflection (`google/jsonschema-go`,
`invopop/jsonschema`) repository by repository. The decision record is
[0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md)
(accepted), and [0001-PLAN-shared-go-stdlib-schema-generator.md](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md)
builds it in phases.

`go.mod` names `github.com/maccavelli/go-schemagen` at `go 1.27.5`, with no `toolchain`, `require` or
`replace` line. The root package `schemagen` (`doc.go`) holds only the module overview and
`TestEngineHasNoProtocol`, which sweeps every Go file outside `internal/parity/` for the protocol terms
`testdata/protocol-terms.txt` lists.

## Engine and plug-ins

The engine is acp-go-sdk2's generator engine at the P0 commit, split so that no engine file names a
protocol, reads a protocol's keyword or carries a protocol's text into generated code (row S47 of the MADR,
as amended 2026-12-26):

| Package | Holds |
| :--- | :--- |
| `load` | draft 2020-12 definitions (`Definition`, `Schema`, `ParseSchema`), a plug-in's registered x- keywords (`Extensions`, `Extension`, `ApplyExtensions`) and the decoding they set (`Decoding`), the merge's origins (`Provenance`), `DeepCopyDefinition`; `const` and `default` presence (`HasConst`, `HasDefault`, `ClearDefault`), boolean schemas (`BoolSchema`), the load bounds (`Limits`, `Loader`, `NewLoader`, `LimitError`, the `Default*` caps), `DecodeStrict`, `DuplicateKey` |
| `model` | the model the emitters render, the type rules (`Rules`), and the plug-in seam: `Plugin` (rules, reserved names, the `Built`, `Resolve` and `Finish` hooks, `ValidateAlways`, `AcceptIndistinguishableVariants`, `NameSuffixes`, `SkipConstructors`), `Namer`, `Model.Ext`; the validation runtime's reserved names (`RuntimeNames`) |
| `emit` | Go emission through `go/ast`: `Layout`, `FileBuild`, `Render`, `RenderFile`, `GoFile` (with a plug-in's `Text` and its own helpers, `UseHelper`), the blocks `TypeDecls`, `DecodeHelpers`, `TypesFile`, `HelpersFile`, `HelperDecls`, the generated validation runtime (`validation_gen.go`, unless the layout's adopter writes it by hand), and the exported `go/ast` builders |
| `output` | the `go/types` check of generated files before any write, and the write, both over an `emit.Layout`; `FindGoMod`; the refusal sentinels `ErrInvalidPath` and `ErrPathCollision` |
| `internal/util` | name and doc-comment formatting shared by `model` and the ACP model |
| `internal/walkcount` | the loader's walk counter, a test seam |
| `enginetest` | test support: txtar cases, in-process type-checking, API listings, copying an adopter's runtime files |
| `internal/mutate` | the mutation tester (G-mutate): per mutant one `go test` through an overlay; before any mutant the tree hash over the tracked files' blob ids (a dirty tree, a directory with no tracked file and any git error refused), an unmutated pre-flight run, and a build cache of the run's own; a free-space check before each mutant; `-list`, `-only-file`, `-select` (`module`, the default, or `closure`: only the test packages whose binary holds the mutant's package, in stages, the first that decides ending the mutant, each stage's timeout scaled from the pre-flight's clean times), `-last`, `-timeout`, `-timeout-floor`, `-min-free`; the first output line `mutate: method ...` (0003 MADR, phases FM1 and FM2) |

A plug-in adds behaviour to the model by declaring its own type that embeds `*model.Model`, with its
methods on that type, and keeps the value in `Model.Ext`, where its file builders find it. ACP is the
first plug-in, a test-only copy kept until acp-go-sdk2 adopts the module:

| Package | Holds |
| :--- | :--- |
| `internal/parity/acp/acpload` | ACP's meta files, stable and unstable schema files, merge, unstable manifest and promotion; its keywords (`x-side`, `x-method`, `x-docs-ignore`, `x-deserialize-*`) and its `Provenance` |
| `internal/parity/acp/acpmodel` | the protocol table `ACP`, methods, interfaces and capability gates, the unstable marks and notices; `Plugin`, `Build`, `Model` |
| `internal/parity/acp/acpemit` | ACP's `Layout` (with its hand-written runtime), text and `Files`, interfaces, dispatch, gates, the `quotedIDs` helper and package `unstable` |
| `internal/parity/cmd/paritygen` | acp-go-sdk2's `cmd/generate` `main` over the split engine; the engine cases, benchmarks E1 and E2 |
| `internal/parity/acp/testdata/sdk/` | acp-go-sdk2's test inputs at the P0 commit: `go.mod`, the root and `unstable` packages, `internal/tailbuf`, `schema/` |

`scripts/parity.py acp --clone <dir>` (`make parity ACP_CLONE=<dir>`) requires the clone at the commit
`testdata/sources.json` records, builds `paritygen`, removes the generated files, regenerates the clone and
requires every file unchanged.

## Boolean schemas and null

`model.Build` refuses a value schema it would otherwise widen or drop, before any emit. The rules are rows F1 to
F8 and F11 to F14 of `docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md`, built by phase
EH1:

| Form | Contract |
| :--- | :--- |
| `true` as a definition, property, `items` or member | permissive: no Go type of its own, raw JSON in a field; `additionalProperties: true` keeps the other keys |
| `false` at a value-schema position, under `not` included | refused, naming the position; never lowered to a permissive type. `load` still reads it (`Definition.BoolSchema`) |
| `additionalProperties: false` on an object with properties | unknown keys are dropped on decode, as with no `additionalProperties`; nothing is kept and nothing is refused. Strict decode is P4's (row S54 of the 0001 MADR) |
| `additionalProperties: false` on an object with no properties, as a property, `items` schema or map value | refused: it would type as `map[string]any`. As a definition it is the empty struct |
| `not: false` | refused, at a catch-all too: it is not a closed-object form and nothing generated implements "not nothing" (row F4) |
| `unevaluatedProperties: false` | refused, at a catch-all too, until P4 implements the applicator (row F11) |
| `const: null` | the null variant of a union, as a bare direct `anyOf` or `oneOf` member of a definition whose other members are each proven to reject null (their `type` excludes it, or an enum or const does); a member with no `type` admits null, whatever `properties` and `required` it has, and is refused as unproven; refused anywhere else, and beside another assertion |
| `default: null` | supported on an optional pointer field of a definition's object whose schema admits null, where the decoder's nil for an absent key is the default (no code, no "Defaults to" line); refused anywhere else |

`load` records that `const` and `default` were present, so `"const": null` is told from no const
(`Definition.HasConst`, `HasDefault`); `DeepCopyDefinition` and the ACP merge keep the mark. When one input
breaks several of these rules the refusal reported is deterministic, the same on every run and every OS (row F14):
definitions are checked in sorted order, and for each one `checkFidelity` walks its subschemas in the order of
`model.subschemas` (`items`, `additionalProperties`, `not`, `unevaluatedProperties`, the properties by name, then
the `anyOf`, `oneOf` and `allOf` members), then refuses a union whose null member overlaps another, before the same
definition's other checks (references, typing, `deprecated`, keywords) run. Every one of these refusals names its
position as a JSON Pointer from the top of the schema, such as `#/$defs/Opt/oneOf/1`, with the source name
(`model.Input.File`) in front when there is one, such as `api/schema.json#/$defs/Opt/oneOf/1`; a key with a `/` or
`~` is escaped as `~1` and `~0`. Older refusals keep their definition-path text until row S1's migration.

## Output paths

`output.Write` and `output.Check` hold every path to one contract (rows C1 to C5 and C10 of the 0005 MADR, built by
phase EH2). It is a path contract for a trusted workspace and a trusted plug-in, not a sandbox.

| What | Contract |
| :--- | :--- |
| A `File.Name`, `File.Dir` segment or `Layout.Dirs` segment | one or more of `A-Z a-z 0-9 . - _`, not starting with `.` or `-`, no Windows device name, no trailing dot, no `...` in a directory, no directory segment ending in `.go` in any letter case, generated-file names included (row C13); refused, never cleaned, wrapping `output.ErrInvalidPath`, the same on every host and before the root is opened |
| A `File.Dir` | `""` (the root, always allowed) or exactly an entry of `Layout.Dirs`; any other directory is refused |
| Two paths | equal, or equal under ASCII case folding, among the rendered files and `Layout.Dirs`, or a case variant of an entry a layout directory, or a folder above one, already holds (stale or hand-written, files and directories): refused wrapping `output.ErrPathCollision`, on Linux too. Two existing entries that collide with each other and are not rendered are not compared |
| The output root | an existing directory; its own path may follow links, and the opened target is the root |
| Entries below the root | a layout directory, its parents, a generated target and a stale candidate that is a symbolic link, a Windows reparse point, or the wrong kind (a directory where a file belongs, a file where a directory belongs, a device, a pipe) is refused with its relative path before anything is read or replaced |
| `Write` | every operation (listing, header reads, compare, exclusive staging as `.<name>.<random>.tmp`, rename, removal) goes through one `os.Root` |
| `Check` | the same preflight before the toolchain starts, which also holds the Go sources of the packages it inspects, and of an imported package of the module, to the no-link rule; package discovery and parsing go through the root; the overlay holds only validated output-relative keys and index-named backing files in private scratch |

Only the first directory other than the root in `Layout.Dirs` is type-checked, as before; every entry is validated.
The tree is assumed stable while a run is in flight; `os.Root` confines each operation at use time, but neither it
nor `go -overlay` guards against a workspace replaced mid-run, a hard link, a mount or a hostile plug-in.

## Load bounds

`load.Loader` bounds what a run reads (rows B1, B7 to B9, B13, B15 and B16 of the 0005 MADR, built by phase EH3).
`load.NewLoader(load.Limits{})` returns one per run; a zero field is its default, which is also its cap, so a caller
may lower a limit and never raise it, and a negative or higher value is refused before anything is read.

| Limit | Default and cap | What it bounds, and the refusal |
| :--- | :--- | :--- |
| `FileBytes` | 16 MiB | one input, whitespace included; at most one byte past the lesser of this and the run's budget left is read, whatever the reader says its size is; `*load.LimitError` naming the source |
| `RunBytes` | 64 MiB | every input of the run together; each read is charged, reading a file again charges again, decoding bytes already read does not; an absent optional file costs nothing |
| `MaxDepth` | 128 | nesting of arrays and objects, the root container being 1, in every value, instance data and ignored keys included; `LimitError` naming the source and the JSON Pointer of the container |
| `MaxEnum` | 10,000 | entries of one `enum` array, per keyword, not summed; `LimitError` naming the source and the array's JSON Pointer |
| `MaxRefHops` | 64 | a chain of local `$ref` hops; `model.Build` enforces it, and `model.Input.MaxRefHops` carries a lower value to it |

`Loader.Acquire` reads an input, charges the budget and walks its tokens once, for a repeated key, the depth and the
enum cap, before anything is decoded; `DecodeSchema` then decodes bytes it returned and walks and charges nothing.
The first failure of any kind, a read, a limit, a canceled context or a decode, fails the `Loader` for good. A
`Loader` is for one run and one goroutine, and two share nothing. `ParseSchema` is the single-input form on a private
`Loader`, and `DuplicateKey` runs the same walk with the defaults, for bytes the caller owns.

The walk is position-aware. In the value of `properties`, `$defs`, `patternProperties` or `dependentSchemas` every
key is a name and its value a schema, so a property called `default`, `enum` or `const`, as ACP has, holds a schema
whose `enum` arrays count. In a schema, the value of `default`, `const`, `enum`, `examples` or an `x-` key is
instance data: its `enum` keys are not counted, but its depth and repeated keys still are. When one input breaks
several limits the refusal reported is the first in document order, the same on every run (row F14).

`model.Build` bounds a schema no loader produced before anything else. A pointer cycle among `Definition` values
is refused with the cycle message and its position, subschema nesting past 128 levels with the depth message and
its position; one `Definition` shared by two parents is no cycle. Then a chain of local `$ref` hops longer than
`MaxRefHops` is refused, naming the definition it starts at. A hop is a `$ref` to a definition on one path through
the same instance: the `$ref` of a definition or of an `allOf`, `anyOf` or `oneOf` member, and on from the
definition it names. A property, an item or a map value starts a new path. A branch counts its longest arm.
Definitions that refer back to one another are counted as one group, in which a path takes each referenced
definition once, so a cycle uses up no more hops than that (the no-indirection cycle refusals own it) and the
count does not depend on definition names. For a group holding more than one cycle the count is an upper bound.
So when a schema has a group of more than one referenced definition and a chain is past the cap, the cycle refusals
are tried first and theirs is the one returned; without one, the chain refusal stands.

In the ACP plug-in, `acpload.Inputs` is the run's input object: each JSON file of the schema directory is read once
through one `Loader` and kept, and every reader decodes a fresh `Meta`, `Schema` or `Manifest` from those bytes.

## Cancellation

Every public operation takes a `context.Context` first (rows B4 to B6, B14, B18 and B19 of the 0005 MADR, built by
phase EH4): `load.ParseSchema`, `Loader.Acquire` and `Loader.DecodeSchema`, `model.Build`, `emit.Render` and
`emit.RenderFile`, `output.Check` and `output.Write`. A nil context is refused with an error naming the operation,
before any work; it never panics. An operation checks its context at fixed points and, once it sees it done, stops
there and returns an error that wraps the context's (`errors.Is` with `context.Canceled` or
`context.DeadlineExceeded`) and no partial result.

| Operation | Where it checks |
| :--- | :--- |
| `ParseSchema`, `Acquire`, `DecodeSchema` | on entry, before each read of the input, at each token of the walk, before the decode; a cancellation fails the `Loader` for good |
| `Build` | on entry, after the bounds checks, before each definition, between passes, before and after each plug-in callback |
| `Render`, `RenderFile` | on entry, before each file, before and after each file build |
| `Check` | on entry, before the host check and each package it type-checks, before each compile for another platform; the go command runs under the context |
| `Write` | on entry, before anything is read; before each file is staged, each rename and each stale removal |

Nothing in progress is preempted or abandoned: a read, a decode, a pass, a plug-in callback, the type checker, the
printer and formatter, and a file system call each finish, and the check after them stops the work. `Check` runs the
go command with `exec.CommandContext`, which kills it when the context is done; it then waits for that process and
drains its output for at most two seconds (`Cmd.WaitDelay`), so a child of the go command that holds the output open
cannot keep `Check` waiting, removes its scratch directory, and returns the context's error beside what the command
said. The go command's own children are not waited for.

`Write` stops where it is (row B6). Before the first rename it removes its temporary files and replaces and deletes
nothing; directories it made may remain, empty. After a rename or a stale removal, that one stands, no further one is
made, the temporary files left are removed, and the error names the files replaced, those pending and the stale files
not yet removed, beside the list of the files it did remove. Once the last step is done, the publication stands
whatever the context says. Nothing is rolled back: an atomic multi-file publish is the 0001 PLAN's P3.

Calls on distinct inputs may run at once (row B19); a `Loader` and a `*model.Model` are used by one goroutine at a
time. Only the ACP command's `main` makes a root context; the engine and the plug-in take the caller's.

## The importer of `Check`

`Check` type-checks in process with a source importer (row B12 of the 0005 MADR, built by phase EH5). Standard-library
packages come from a shared *generation*: one `token.FileSet` and one source importer over it, used by every `Check`
in the process, so the standard library is imported from source once. The generation holds standard-library packages
only, as `build.Default.Import` places them from the importing directory on that call; the module's own packages under
the root are read from disk on every call, as before.

| Case | What happens |
| :--- | :--- |
| A call starts | it takes the current generation once and uses it, and its file set, for every parse and import of its host check, until it returns |
| A call's host check ends: it passed, failed, did not parse, or restarted | it removes every file it parsed from the generation's file set (`token.FileSet.RemoveFile`), after every error has been formatted, so a generation keeps the standard library's files only. `Base()` is not lowered, so the reset below fires where it did |
| The generation's file set has reached 128 MiB (`Base()`, the bytes parsed plus one per file) | the next call replaces the whole generation with a fresh one by compare-and-swap; one replacement wins a race. A call in progress keeps its own; the old one is freed when its last call returns. A reset is not an error and changes no result |
| The host check imports a package outside the standard library and the root's module | that pass stops at the import, which never reaches the shared generation, and the whole host check runs once more on a private generation that serves every import of that call, the standard library included, and is dropped when the call returns. Such a call imports the standard library from source each time |
| Calls run at once | allowed; imports on one generation take turns under its lock |

Whether a path is in the standard library is decided by the call the source importer itself makes to find it,
`build.Default.Import` from the importing file's directory, made absolute. A generation keeps an answer that places a
path in the standard library, by the path alone and for as long as it lives, when the directory is *neutral* (outside
GOROOT and outside the `src` directory of every `build.Default.GOPATH` root), the path is not local (`./x`, `../x`),
GOROOT/src holds it as a directory, and it does not start `vendor/`. From a neutral directory `go/build` then answers
from GOROOT alone and reads the directory nowhere, so one answer serves every such directory and a generation asks once
for each path (`go/build/build.go` in go1.27.5, cited in `output/importer.go`; `output.TestNeutralImportAnswers` holds
that reading to the installed toolchain). Every other answer is asked again on the next call: from inside GOROOT or
below a GOPATH root's `src`, `go/build` looks in each `vendor` directory above the importing one first, so a vendored
copy can appear and take the path's place; a local path names a different package from each directory; and a path
GOROOT/src does not hold may have been answered by `go list` in the process's working directory. Such a call, if the
answer is not the standard library, runs on a private generation. The router asks without the generation's lock and
the source importer looks again under it, so on a shared pass a package that comes back under a different path (a
vendored copy that appeared in between) ends the pass too. Once a pass meets an import outside the standard library,
it answers every later import at once without asking, since that pass is abandoned. The cross-platform compile with
the go command is not affected. The `enginetest` package keeps its own importer (row B20).

## Tree

```text
README.md                                        repository entry; what the module is, its licence
LICENSE                                          Apache License, Version 2.0 (acp-go-sdk2's LICENSE text)
NOTICE                                           the repositories code is lifted from, one entry each
go.mod                                           module path and go line; requires nothing
doc.go                                           package schemagen: the module overview, no code
engine_test.go                                   TestEngineHasNoProtocol and TestTermRules
CHANGELOG.md                                     the changes since the last tag, under Unreleased until v0.1.0
Makefile                                         the gates as targets; see Gates
.golangci.yml                                    golangci-lint v2 configuration, acp-go-sdk2's verbatim
.github/workflows/ci.yml                         CI: the same make targets as `make ci-local`, on Linux, macOS and Windows
CLAUDE.md                                        the one project instruction file, read by every agent
AGENTS.md                                        symlink to CLAUDE.md, for harnesses that read AGENTS.md
.claude/rules/madr-and-plan-skill.md             Claude pointer: load madr-and-plan-writing, and the mutate gate
.claude/rules/coordinator-agents.md              Claude pointer: load coordinator-agents when running or acting as a coordinator
.claude/.gitignore                               keeps Claude's settings.local.json out of git
.grok/rules/madr-plan-before-mutating-work.md    Grok pointer
.grok/rules/coordinator-agents.md                Grok coordinator-agents pointer
.codex/rules/madr-plan-before-mutating-work.md   Codex pointer
.codex/rules/coordinator-agents.md               Codex coordinator-agents pointer
.kilo/agent/madr-and-plan-skill.md               Kilo pointer
.kilo/agent/coordinator-agents.md                Kilo coordinator-agents pointer
.kilo/.gitignore                                 keeps Kilo's node_modules, lockfiles and agent-manager.json out of git
.opencode/rules.md                               OpenCode pointer
.opencode/rules-coordinator.md                   OpenCode coordinator-agents pointer
opencode.json                                    tells OpenCode to read .opencode/rules.md and .opencode/rules-coordinator.md
.markdownlint-cli2.jsonc                         fleet Markdown lint: human style, plus the record profile
.gitattributes                                   LF line endings on every platform; common binary types marked binary
.gitignore                                       Python caches and scratch output, merged with this repository's own entries
scripts/
  check_records.py                               record and documentation checks
  check_module.py                                G-mod: go.mod, the Go version gate, LICENSE and NOTICE
  check_ci_steps.py                              G-ci: ci.yml and `make ci-local` run the same targets in the same order
  check_sources.py                               G-sources: the scratch source clones are clean and at their recorded commits
  bench_runs.py                                  a benchmark set by row S43's method, held to the bounds in bench_bounds.json
  bench_bounds.json                              the committed time and allocation bounds, per benchmark and mode
  plants.py                                      G-plants: each plant, applied to a scratch copy, is caught
  parity.py                                      G-parity: regenerate an adopter's scratch clone through the engine, byte for byte
  mutate_parity.py                               G-mutate: the split kills every mutant the verbatim lift kills, site by site; --fail-sites lists the FAILs to confirm
  mutate_shard.py                                G-mutate: deal a -list site list into weighted shards and chunks; re-deal a pulled host; launch after a Go version check
  mutate_run_shard.py                            G-mutate: one host's chunks in one detached driver under a detached run-heavy ticket (the host lock)
  mutate_merge.py                                G-mutate: merge a sharded run's chunks, carried and re-run logs into one log and report
  mutate_equiv.py                                G-mutate: a candidate run keeps every kill a reference run of the same tree makes, the tree proven by commit
  check_goos_tests.py                            G-mutate: every test with an operating-system condition is in testdata/goos-gated-tests.txt
  no_breakaway_job.py                            run a command in a Windows job object that refuses breakaway, as GitHub's Windows runner does, or in a nested pair
  test_*.py                                      the scripts' tests, one file per script (unittest)
  testsupport.py                                 the tests' shared fixtures: temporary git repositories, script runs
testdata/
  plants.json                                    every phase's plants: row, file, anchor, replacement, command, expected failure
  sources.json                                   the source repositories and the commits the PLAN's P0 recorded
  stubgo/main.go                                 a stand-in `go` command for the scripts' and `output`'s tests
  term-rules.txt                                 the cases TestTermRules checks the word rules against
  protocol-terms.txt                             the terms TestEngineHasNoProtocol refuses in any engine file (row S47)
  mutate/p2-lift-to-split.json                   G-mutate's allow file: lift lines the split rewrote, paired or allowed with a reason
  goos-gated-tests.txt                           the tests that assert differently by operating system (row F44 of the 0003 MADR)
docs/
  README.md                                      ToC and the "I want to…" matrix
  architecture.md                                this file
  decisions/                                     MADR/PLAN pairs
  reports/                                       numbered observations (created with the first report)
  guides/                                        unnumbered how-to documents
    skill-authoring.md                           fleet conventions for writing a new agent skill
```

The scripts are Python 3.12 or later, standard library only.

## Gates

Run before every commit. A file that fails is not committed. `make pre-add-check` runs the checks to run
before staging; `make ci-local` runs every target CI runs, in CI's order. Every run sets `GOTOOLCHAIN=local`.

| Make target | Command | Checks |
| :--- | :--- | :--- |
| `module-check` | `python3 scripts/check_module.py` | Module path `github.com/maccavelli/go-schemagen`; `go 1.27.5`; no `toolchain` line; the running Go is `go1.27.5` (the version gate); no `require` or `replace` in the root `go.mod`; `bench/go.mod`, once it exists, requires only `github.com/google/jsonschema-go` v0.4.3 and this module through `replace ... => ..`; `LICENSE` is Apache-2.0; `NOTICE` has an entry per source repository. |
| `test` | `go test -shuffle=on ./...` | The Go tests. |
| `race` | `go test -race -shuffle=on ./...` | The Go tests under the race detector. |
| `vuln` | `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` | Known vulnerabilities. |
| `fmt-check` | `gofmt -l .` | Prints nothing. |
| `vet` | `go vet ./...` | Exit 0. |
| `tidy-check` | `go mod tidy -diff`, and in `bench/` once it exists | Exit 0. |
| `lint` | `golangci-lint run ./...` | golangci-lint v2.15.0 under `.golangci.yml`. |
| `cross-check` | `go vet ./internal/mutate` with `CGO_ENABLED=0` for `linux/386`, `linux/arm` and `windows/386` | `internal/mutate` and its tests vet clean for the 32-bit targets `lint` does not cover (the per-OS files `freespace_unix.go` and `freespace_windows.go` use syscall types that differ by architecture). In `pre-add-check`, not in `ci-local`. |
| `check-records` | `python3 scripts/check_records.py --check-all` | Record filenames and placement; MADR, PLAN and GATES pairing; frontmatter `status` and `date`; every relative link and `#anchor` in the records, the root `README.md`, `docs/README.md`, `docs/architecture.md` and `docs/guides/`; no unfilled `{{…}}` slot. `--next` prints the next record number. |
| `markdownlint` | `npx --yes markdownlint-cli2@0.23.2` | Every Markdown file: the human style rules, and the record profile for MADRs and PLANs. |
| `ci-steps-check` | `python3 scripts/check_ci_steps.py` | Every make target `ci.yml` runs is in `ci-local`, in the same order, and the reverse. |
| `test-scripts` | `python3 -m unittest discover -s scripts -p "test_*.py"` | The scripts' tests, including the GOOS scan gate over this tree (`scripts/check_goos_tests.py`, row F44 of the 0003 MADR). |
| `plants` | `python3 scripts/plants.py --phase PN` (`PHASE=PN`), or `--all` | Every plant of the phase, applied to a scratch copy of HEAD plus the work tree's changes, makes its command fail with its expected text. Not in CI. |
| none | `python3 scripts/check_sources.py --root <dir>` | The scratch source clones under `<dir>` are clean and at the commits in `testdata/sources.json`. Not in CI. |
| `parity` | `python3 scripts/parity.py acp --clone $(ACP_CLONE)` | acp-go-sdk2's scratch clone regenerates byte-identically through the split engine, with no carriage return and under the version gate. Not in CI. |
| none | `python3 scripts/mutate_parity.py --lift-log <f> --lift-src <dir> --split-log <f> --split-src <dir> --allow testdata/mutate/p2-lift-to-split.json` | Over one `internal/mutate` run of the verbatim lift and one of the split, mapped by mutated source line: every mutant the lift kills, the split kills (row S48). A lift log whose method line names any selection but `module` is a FAIL; `--fail-sites <f>` writes the split site of every FAIL for the confirmation re-run (rows F20 and F24 of the 0003 MADR). Not in CI: each run takes hours on one host. |
| none | `python3 scripts/mutate_equiv.py --reference <f> --candidate <f> --reference-commit <commit>` | A candidate run (such as `-select=closure`) kills every mutant a reference run of the same tree kills; the candidate's tree hash must equal the one recomputed at the reference commit, or nothing is compared. Lists candidate kills where the reference timed out or did not build (rows F10, F21 and F42 of the 0003 MADR). Not in CI. |

`bench-gate` exists as a target and refuses until its script arrives (phase P7).

Git-ignored paths, and any directory whose name starts with `_` (a tree kept as a fallback after it was deprecated or moved), are outside every gate, including `--next`.

No gate checks links in `CLAUDE.md`, or in any `README.md` or `architecture.md` below the root tree.

## CI

`.github/workflows/ci.yml` runs on a push to `main`, a `v*` tag, a pull request and weekly, on
`ubuntu-24.04`, `macos-15` and `windows-2025` with Go 1.27.5 and `GOTOOLCHAIN=local`. Every job runs
`module-check`, `test` and `test-scripts`; Linux and Windows run `race`; Linux runs the rest. Actions are pinned by commit.
CI runs only when the owner pushes, and the same targets run locally first through `make ci-local`.

## What is not here

- Secrets of any kind.
- The host layer, which each clone gets from the operator's machine, not from this repository:
  - the global `prepare-commit-msg` hook that writes commit messages;
  - the pre-push disclosure guard, where installed;
  - the user skills the pointers load (`madr-and-plan-writing`, `documentation-writing`);
  - each agent's permission settings.

- go-mcp-lib's plug-in, the `json-v2` codec profile, the journaled publish, the reflector and the tool
  profile: phases P3 to P6 of
  [0001-PLAN-shared-go-stdlib-schema-generator.md](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md).
- The benchmark gate (phase P7).
