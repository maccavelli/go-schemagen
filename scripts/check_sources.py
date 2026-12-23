#!/usr/bin/env python3
"""G-sources: every source clone is clean and at the commit P0 recorded (row S23).

Usage: check_sources.py --root DIR [--manifest FILE]

DIR holds one clone per source repository, named as in the manifest. The manifest, by default
testdata/sources.json, lists each repository and the commit the PLAN's P0 execution record names. Each
clone that is missing, at another commit, or dirty (any `git status --porcelain` output, untracked files
included) is one FAIL line; every clone is checked.

Exit 0 when every clone matches, 1 when any does not, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
from pathlib import Path

DEFAULT_MANIFEST = Path(__file__).resolve().parent.parent / "testdata" / "sources.json"


def git(clone: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", "-c", f"core.hooksPath={os.devnull}", "-C", str(clone), *args],
                          capture_output=True, text=True, check=False)


def check_clone(clone: Path, name: str, commit: str) -> list[str]:
    """The problems with one clone, as FAIL reasons; empty when it matches."""
    if not (clone / ".git").exists():
        return [f"{name}: clone missing at {clone}"]
    head = git(clone, "rev-parse", "HEAD")
    if head.returncode != 0:
        return [f"{name}: git rev-parse HEAD failed: {head.stderr.strip()}"]
    problems = []
    actual = head.stdout.strip()
    if actual != commit:
        problems.append(f"{name}: HEAD is {actual[:12]}, the recorded commit is {commit[:12]}")
    status = git(clone, "status", "--porcelain", "--untracked-files=all")
    if status.returncode != 0:
        problems.append(f"{name}: git status failed: {status.stderr.strip()}")
    elif status.stdout.strip():
        count = len(status.stdout.splitlines())
        problems.append(f"{name}: dirty, {count} path(s) in git status --porcelain")
    return problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n", 1)[0])
    parser.add_argument("--root", type=Path, required=True, help="directory holding the source clones")
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    args = parser.parse_args(argv)
    try:
        sources = json.loads(args.manifest.read_text(encoding="utf-8"))["sources"]
    except (OSError, ValueError, KeyError) as exc:
        print(f"check_sources: cannot read {args.manifest}: {exc}", file=sys.stderr)
        return 2
    failures = 0
    for index, source in enumerate(sources):
        name = source.get("name") if isinstance(source, dict) else None
        commit = source.get("commit") if isinstance(source, dict) else None
        if not isinstance(name, str) or not name or not isinstance(commit, str) or not commit:
            problems = [f"manifest entry {index}: needs a name and a commit, has {source!r}"]
        else:
            problems = check_clone(args.root / name, name, commit)
        for reason in problems:
            print(f"FAIL {reason}")
        failures += bool(problems)
        if not problems:
            print(f"ok   {name} {commit[:12]} clean")
    if failures:
        print(f"check_sources: {failures} of {len(sources)} clones failed")
        return 1
    print(f"check_sources: {len(sources)} clones clean at their recorded commits")
    return 0


if __name__ == "__main__":
    sys.exit(main())
