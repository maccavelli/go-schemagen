# CLAUDE.md

> **Authority.** `~/.claude/CLAUDE.md` governs every repository and is not
> relaxed or tightened by anything here. This file is the authoritative project
> instruction file for this repository, and `AGENTS.md` is a symlink to this file:
> one source, discovered under both names. Do not replace the symlink with a
> separate file.

Instructions for AI coding agents working in this repository. All agents read
this file, under either name. A harness pointer in `.claude/rules/` /
`.grok/rules/` / `.opencode/rules.md` / `.codex/rules/` / `.kilo/agent/` wins
only where it is more specific than this file.

This repository is `go-schemagen`, the fleet's shared schema generator, written in Go standard
library only. It works in both directions: JSON Schema to Go types, `Validate` and decode code; and
Go struct to JSON Schema at build time. It is built by splitting out the generator engine of
`acp-go-sdk2` (`cmd/generate`: load, model, emit, output), with protocol tables as plug-ins, and it
replaces runtime schema reflection (`google/jsonschema-go`, `invopop/jsonschema`) repository by
repository. The decision is
[docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md](docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md)
(accepted). What exists today is in [docs/architecture.md](docs/architecture.md); the records and the "I
want to…" matrix are in [docs/README.md](docs/README.md). Nothing is built yet: no `go.mod` and no
Go code until that MADR is accepted and its PLAN approved.

## Dependencies

No dependency may be added without a MADR in this repository that names it. Lockfiles change in the
same commit as the first import, and are cleaned in the commit that removes the last. The generator
itself is Go standard library only; the first stack record owns the exact commands.

## MADR and PLAN before mutating work

**Whenever the user asks for an MADR and a plan, load the
`madr-and-plan-writing` skill first** and follow it for authoring, naming and
review. This applies both to writing a fresh pair and to amending an existing
one.

The name is exact — it is the `name:` field of the skill. A mistyped call
returns `Unknown skill`, and an agent that proceeds without the skill writes
something shaped like a MADR while missing the required headings and the
directory rule below. Verify against the filesystem rather than memory: read the `name:` line of
the skill's `SKILL.md` (under `~/.claude/skills/`, `~/.agents/skills/`, or
the repository's vendored `.agents/skills/`) with your file-reading tool.

**Read-only investigation is allowed with no pair.** Reading, searching,
`git log` / `git show` / `git diff`, and existing tests or diagnostics that
do not write the tree do not need a MADR.

**Reports need no pair.** A `docs/reports/NNNN-REPORT-*` records what was
observed and decides nothing, so writing, amending, staging or committing one,
with its row in `docs/README.md`, is not gated. Acting on what a report
recommends is.

**Mutating work is not.** Before the first write, name the
`docs/decisions/NNNN-MADR-*` / `docs/decisions/NNNN-PLAN-*` pair being
executed, or stop and write one.

Mutating means: creating, editing, or deleting files other than a report;
staging or committing (except a report, or the bootstrap exception below);
dependency or lockfile changes;
CI / config / hook changes; builds or installers that write the tree,
`$HOME`, or a live service; generating committed artifacts.

Order:

1. Investigate (read-only).
2. Write or amend the MADR (`status: proposed` unless the owner already
   decided). Present it. Do not implement.
3. Write or amend the PLAN. Present it.
4. Mutate **only after** the owner explicitly approves execution
   (`proceed`, `execute the plan`, `do phase N`). Stay inside that PLAN.
5. Anything discovered mid-execution that is out of scope waits: amend the
   pair, re-approve, then continue. Completing a phase is not permission to
   invent the next unwritten one.

Follow-up vs greenfield:

- **Same topic** (debug, leftover phase, bug found in that plan's live
  run): amend that number. Add a PLAN phase or an amendment in the MADR. Do
  not silently rewrite historical rationale.
- **Greenfield**: next unused `NNNN`, new MADR, new PLAN, same slug. No
  mutation until that PLAN is approved.

Bootstrap exception: authoring `docs/decisions/NNNN-MADR-*`,
`docs/decisions/NNNN-PLAN-*`, this file, and the per-agent pointers
(`.claude/rules/`, `.grok/rules/`, `.opencode/rules.md`, `.codex/rules/`,
`.kilo/agent/`) does not require a *prior* pair. Putting source, tests, CI,
or product config in that same commit is a violation.

Commits and pushes on a protected branch follow `sysadmin-git-branch-gates`:
per-turn authorization, or a session grant from the owner's own message in
this conversation, within its words. Each tag needs the owner's word in that
turn. Each push that triggers a release or deployment needs the owner's word
in that turn; no session grant covers either. A push to an unprotected branch
still needs the owner's word in that turn.

When the user asks where a document belongs, load `documentation-writing`.

## Records

```text
docs/decisions/NNNN-MADR-short-slug.md
docs/decisions/NNNN-PLAN-short-slug.md
docs/reports/NNNN-REPORT-short-slug.md
docs/reports/NNNN-GATES-short-slug.md
```

- `NNNN` is a zero-padded 4-digit number, one sequence across
  `docs/decisions/` and `docs/reports/`. A MADR and its PLAN share the same
  number and the same slug.
- **Next number** comes from `python3 scripts/check_records.py --next`.
  Never reuse a number, never renumber an existing record, never leave a gap
  deliberately.
- `make check-records` validates naming, pairing, placement, and every
  relative link in the records and the unnumbered docs. If Make is absent,
  run `python3 scripts/check_records.py --check-all`.
- Cite records by full filename, never by number alone. Cite another
  repository's record by repository and filename; a relative link cannot reach
  it.
- `docs/README.md` indexes every record by hand. Update it in the same change.

## Pre-add checks

- Before staging, run the repository's pre-add command if one exists.
- Before every commit, run `make check-records` and `make markdownlint` when those targets exist; otherwise `python3 scripts/check_records.py --check-all` and `npx --yes markdownlint-cli2@0.23.2`.
- A file that fails is not committed.

## Shell and scripting

**No shell scripting.** Shell runs one command at a time, at most with one pipe. Searching and editing use the agent's native tools, not bash `grep` / `sed` / `awk` / `cut`.

**Python for all scripts and tooling in this repository.** Logic — loops, conditionals, string surgery,
structured data, or an edit that must land exactly — is idiomatic, modular Python 3, standard library only,
floor 3.12: `#!/usr/bin/env python3`, no `pip`, no virtual environment. A re-usable script is committed under
`scripts/` (or `tools/`) in the same change, never left in a scratch directory. `subprocess` runs commands
from argument lists, never `shell=True`; no `eval`. A test harness reports every failure as a FAIL line naming
its case and goes on to the next; it never stops silently. When such a script lands in this non-Python
repository, the Python ignore rules are added in the same change. A `.sh` that only `exec`s the Python script
under an external contract holds no logic.

## Identifiers

Nothing committed carries a hostname, account name, org-internal path, or a
real-machine absolute path. Use placeholders (`<user>`, `/home/<user>/...`).

- When recording an identifier scan in a record or a commit, describe what was
  scanned for ("the local account name", "the hostname domain"); never quote
  it.
- Where a global pre-push disclosure guard is installed
  (`~/.global-git-hooks/github-disclosure.py`), run it over the outgoing
  commits before asking the owner to push. Feed it the ref line it expects on
  stdin from a Python file, not a shell pipeline.

- Never bypass it with `--no-verify`.

## Commits

`git commit --no-edit`. Never pass `-m` / `--message` / `-F`. The global
`prepare-commit-msg` hook writes the message from the staged diff.
