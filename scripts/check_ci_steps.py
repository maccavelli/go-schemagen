#!/usr/bin/env python3
"""G-ci: `make ci-local` runs every make target the CI workflow runs, in the workflow's order, and the reverse.

Usage: check_ci_steps.py [--root DIR]

The CI targets are the targets of every `make` command line in .github/workflows/ci.yml, in order of first
appearance; leading VAR=value assignments, VAR=value arguments and options are not targets, and comment lines
are skipped. The local targets are the prerequisites of `ci-local:` in the Makefile, with `\\` continuations.
Each target in one list and not the other, each CI target the Makefile does not define, and an order
difference over the common targets, is one FAIL line.

Exit 0 when the lists match, 1 when they do not, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import re
import shlex
import sys
from pathlib import Path

TARGET = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")
ASSIGNMENT = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*=")
SEPARATORS = {"&&", "||", ";", "|"}


def command_text(line: str) -> str:
    """The shell text of a workflow line: the value of `run:` or a block-scalar line."""
    text = line.strip()
    if text.startswith("- "):
        text = text[2:].strip()
    if text.startswith("run:"):
        text = text[4:].strip()
    return text


def make_targets(command: str) -> list[str]:
    """Targets of a `make` command line, or [] when the line is not one."""
    try:
        words = shlex.split(command, comments=True)
    except ValueError:
        return []
    while words and ASSIGNMENT.match(words[0]):
        words = words[1:]
    if not words or words[0] != "make":
        return []
    targets = []
    for word in words[1:]:
        if word in SEPARATORS:
            break
        if word.startswith("-") or "=" in word:
            continue
        if TARGET.match(word):
            targets.append(word)
    return targets


def ci_targets(workflow: str) -> list[str]:
    seen: list[str] = []
    for line in workflow.splitlines():
        if line.strip().startswith("#"):
            continue
        for target in make_targets(command_text(line)):
            if target not in seen:
                seen.append(target)
    return seen


def logical_lines(makefile: str) -> list[str]:
    """Makefile lines with backslash continuations joined."""
    joined: list[str] = []
    pending = ""
    for line in makefile.splitlines():
        if line.endswith("\\"):
            pending += line[:-1] + " "
            continue
        joined.append(pending + line)
        pending = ""
    if pending:
        joined.append(pending)
    return joined


def defined_targets(lines: list[str]) -> set[str]:
    found: set[str] = set()
    for line in lines:
        if not line or line.startswith(("\t", "#", " ")):
            continue
        head, sep, rest = line.partition(":")
        if not sep or "=" in head or rest.startswith("="):
            continue  # not a rule: a variable assignment or a directive
        for name in head.split():
            if TARGET.match(name):
                found.add(name)
    return found


def local_targets(lines: list[str]) -> list[str] | None:
    for line in lines:
        if line.startswith("ci-local:"):
            return [w for w in line[len("ci-local:"):].split() if TARGET.match(w)]
    return None


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n", 1)[0])
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    args = parser.parse_args(argv)
    workflow_path = args.root / ".github" / "workflows" / "ci.yml"
    makefile_path = args.root / "Makefile"
    failures: list[str] = []
    if not workflow_path.is_file():
        failures.append(f".github/workflows/ci.yml is missing under {args.root}")
    if not makefile_path.is_file():
        failures.append(f"Makefile is missing under {args.root}")
    if failures:
        for reason in failures:
            print(f"FAIL {reason}")
        return 1
    ci = ci_targets(workflow_path.read_text(encoding="utf-8"))
    lines = logical_lines(makefile_path.read_text(encoding="utf-8"))
    local = local_targets(lines)
    defined = defined_targets(lines)
    if local is None:
        failures.append("the Makefile has no ci-local target")
        local = []
    failures += [f"ci.yml runs `make {t}`, which ci-local does not run" for t in ci if t not in local]
    failures += [f"ci-local runs {t}, which ci.yml does not run" for t in local if t not in ci]
    failures += [f"ci.yml runs `make {t}`, which the Makefile has not defined" for t in ci if t not in defined]
    common_ci = [t for t in ci if t in local]
    common_local = [t for t in local if t in ci]
    if common_ci != common_local:
        failures.append(f"order differs: ci.yml runs {' '.join(common_ci)}; ci-local runs {' '.join(common_local)}")
    for reason in failures:
        print(f"FAIL {reason}")
    if failures:
        return 1
    print(f"check_ci_steps: ci.yml and ci-local run the same {len(ci)} targets: {' '.join(ci)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
