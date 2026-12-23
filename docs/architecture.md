# Architecture

How this repository is put together, as it is now. This file carries no
history and no rationale — when you want to know *why* something is this
way, the decision records under [decisions/](decisions/) hold the argument,
and [README.md](README.md) points at the ones people ask for most.

## What it is

`go-schemagen` is the fleet's shared schema generator: Go standard library only, covering JSON
Schema to Go types, `Validate` and decode code, and Go struct to JSON Schema at build time. It is to
be built by splitting out the `cmd/generate` engine of `acp-go-sdk2` (load, model, emit, output),
with protocol tables as plug-ins, and it replaces runtime schema reflection (`google/jsonschema-go`,
`invopop/jsonschema`) repository by repository. The decision record is
[0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md)
(accepted), and [0001-PLAN-shared-go-stdlib-schema-generator.md](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md)
builds it in phases.

**The module exists; the engine does not yet.** `go.mod` names `github.com/maccavelli/go-schemagen` at
`go 1.27.5`, with no `toolchain`, `require` or `replace` line. The root package `schemagen` (`doc.go`)
holds only the module overview. The engine packages arrive from phase P2 on.

## Tree

```text
README.md                                        repository entry; what the module is, its licence
LICENSE                                          Apache License, Version 2.0 (acp-go-sdk2's LICENSE text)
NOTICE                                           the repositories code is lifted from, one entry each
go.mod                                           module path and go line; requires nothing
doc.go                                           package schemagen: the module overview, no code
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
  plants.py                                      G-plants: each plant, applied to a scratch copy, is caught
  test_*.py                                      the scripts' tests, one file per script (unittest)
  testsupport.py                                 the tests' shared fixtures: temporary git repositories, script runs
testdata/
  plants.json                                    every phase's plants: row, file, anchor, replacement, command, expected failure
  sources.json                                   the source repositories and the commits the PLAN's P0 recorded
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
| `check-records` | `python3 scripts/check_records.py --check-all` | Record filenames and placement; MADR, PLAN and GATES pairing; frontmatter `status` and `date`; every relative link and `#anchor` in the records, the root `README.md`, `docs/README.md`, `docs/architecture.md` and `docs/guides/`; no unfilled `{{…}}` slot. `--next` prints the next record number. |
| `markdownlint` | `npx --yes markdownlint-cli2@0.23.2` | Every Markdown file: the human style rules, and the record profile for MADRs and PLANs. |
| `ci-steps-check` | `python3 scripts/check_ci_steps.py` | Every make target `ci.yml` runs is in `ci-local`, in the same order, and the reverse. |
| `test-scripts` | `python3 -m unittest discover -s scripts -p "test_*.py"` | The scripts' tests. |
| `plants` | `python3 scripts/plants.py --phase PN` (`PHASE=PN`), or `--all` | Every plant of the phase, applied to a scratch copy of HEAD plus the work tree's changes, makes its command fail with its expected text. Not in CI. |
| none | `python3 scripts/check_sources.py --root <dir>` | The scratch source clones under `<dir>` are clean and at the commits in `testdata/sources.json`. Not in CI. |

`parity` and `bench-gate` exist as targets and refuse until their scripts arrive (phases P2 and P7).

Git-ignored paths, and any directory whose name starts with `_` (a tree kept as a fallback after it was deprecated or moved), are outside every gate, including `--next`.

No gate checks links in `CLAUDE.md`, or in any `README.md` or `architecture.md` below the root tree.

## CI

`.github/workflows/ci.yml` runs on a push to `main`, a `v*` tag, a pull request and weekly, on
`ubuntu-24.04`, `macos-15` and `windows-2025` with Go 1.27.5 and `GOTOOLCHAIN=local`. Every job runs
`module-check` and `test`; Linux and Windows run `race`; Linux runs the rest. Actions are pinned by commit.
CI runs only when the owner pushes, and the same targets run locally first through `make ci-local`.

## What is not here

- Secrets of any kind.
- The host layer, which each clone gets from the operator's machine, not from this repository:
  - the global `prepare-commit-msg` hook that writes commit messages;
  - the pre-push disclosure guard, where installed;
  - the user skills the pointers load (`madr-and-plan-writing`, `documentation-writing`);
  - each agent's permission settings.

- The generator engine, its schema inputs and its Go tests: none exist yet. They arrive from phase P2 of
  [0001-PLAN-shared-go-stdlib-schema-generator.md](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md).
- The parity and benchmark gates (phases P2 and P7).
