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
(accepted).

**Nothing is built yet.** There is no `go.mod` and no Go code; they arrive once that MADR's PLAN is approved.

## Tree

```text
README.md                                        repository entry; links to docs/README.md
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
scripts/check_records.py                         record and documentation checks; see Gates
docs/
  README.md                                      ToC and the "I want to…" matrix
  architecture.md                                this file
  decisions/                                     MADR/PLAN pairs
  reports/                                       numbered observations (created with the first report)
  guides/                                        unnumbered how-to documents
    skill-authoring.md                           fleet conventions for writing a new agent skill
```

Where the repository has a `Makefile`, it also carries the `check-records` and `markdownlint` targets
that run the gates below.

## Gates

Run before every commit. A file that fails is not committed.

| Command | Checks |
| :--- | :--- |
| `python3 scripts/check_records.py --next` | Prints the next record number: one more than the highest anywhere in the repository, so a gap stays a gap. |
| `python3 scripts/check_records.py --check-all` | Record filenames and placement; MADR, PLAN and GATES pairing; MADR and PLAN frontmatter `status` and `date`, and each status against its kind's vocabulary; every relative link and `#anchor` in every record. Links in the root `README.md`, `docs/README.md`, `docs/architecture.md` and `docs/guides/`. No unfilled `{{…}}` slot in those files or in `CLAUDE.md`. |
| `npx --yes markdownlint-cli2@0.23.2` | Every Markdown file. Documents get the human style rules. MADRs and PLANs get the record profile: required sections in order, sequential steps, tagged fences, well-formed tables. |

`make check-records` and `make markdownlint` run the last two where the `Makefile` targets exist.

Git-ignored paths, and any directory whose name starts with `_` (a tree kept as a fallback after it was deprecated or moved), are outside every gate, including `--next`.

No gate checks links in `CLAUDE.md`, or in any `README.md` or `architecture.md` below the root tree.

## What is not here

- CI. The gates run by hand before each commit.
- Secrets of any kind.
- The host layer, which each clone gets from the operator's machine, not from this repository:
  - the global `prepare-commit-msg` hook that writes commit messages;
  - the pre-push disclosure guard, where installed;
  - the user skills the pointers load (`madr-and-plan-writing`, `documentation-writing`);
  - each agent's permission settings.

- The generator code, its schema inputs and its tests: none exist yet.
- An approved PLAN for 0001: [0001-PLAN-shared-go-stdlib-schema-generator.md](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md)
  is drafted (`proposed`) and needs the owner's rulings on its three questions and the owner's approval before any code.
