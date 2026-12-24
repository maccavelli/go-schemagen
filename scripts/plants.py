#!/usr/bin/env python3
"""G-plants: apply each plant to a fresh scratch copy of the repository and check that its gate or test fails.

Usage: plants.py (--phase PN | --all) [--repo DIR] [--plants FILE] [--head-only] [--keep]

A plant is a deliberate break that a named gate or test must catch. Plants are declared in
testdata/plants.json as {"plants": [...]}, each with:

  id, phase, row   names; `row` is the decided row the plant pins
  file             path relative to the repository root, `/` separators
  action           "replace" (default), "delete", or "create"
  anchor           replace: text that must occur exactly once in `file`
  replacement      replace: the text put in its place
  content          create: the new file's text; `file` must not exist
  executable       create: true marks the new file executable
  command          argument list run in the copy's root; {python} is this interpreter, {root} the copy
  env              optional variables for the command; {root}, {pathsep} and {env:NAME} are substituted
  expect           text the command's output must contain when it fails

Each copy is a `git clone` of HEAD in a temporary directory, with the work tree's uncommitted changes
(staged, unstaged and untracked, not ignored) laid over it, so a pass can plant before its commit;
--head-only leaves them out. The work tree itself is never written. Before planting, each distinct
command runs once on an unplanted copy and must pass, so a plant proves its own break.

Output: `CAUGHT <id> (<row>)` for a plant whose command exits non-zero with `expect` in its output, and
a FAIL line naming the plant for one that is not caught, is stale (anchor not exactly once, a file to
create that exists, a file to delete that is missing), or malformed, and for a failing baseline.
Every plant is run. Exit 0 when every selected plant is caught, 1 otherwise, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from dataclasses import dataclass
from pathlib import Path

REQUIRED = ("id", "phase", "row", "file", "command", "expect")
ACTIONS = ("replace", "delete", "create")
TIMEOUT_S = 1800


@dataclass
class Outcome:
    caught: bool
    reason: str


def git(repo: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", "-c", f"core.hooksPath={os.devnull}", "-C", str(repo), *args],
                          capture_output=True, text=True, check=False)


def changed_paths(repo: Path) -> tuple[list[str], list[str]]:
    """Paths that differ from HEAD in the work tree (copied), and paths deleted there (removed)."""
    diff = git(repo, "diff", "--name-only", "-z", "--no-renames", "HEAD")
    untracked = git(repo, "ls-files", "-z", "--others", "--exclude-standard")
    if diff.returncode != 0 or untracked.returncode != 0:
        raise RuntimeError(f"git could not list changes: {diff.stderr.strip()} {untracked.stderr.strip()}")
    copy, remove = [], []
    for rel in filter(None, diff.stdout.split("\0") + untracked.stdout.split("\0")):
        (copy if (repo / rel).is_file() else remove).append(rel)
    return copy, remove


def make_copy(repo: Path, dest: Path, head_only: bool) -> None:
    clone = subprocess.run(["git", "-c", f"core.hooksPath={os.devnull}", "clone", "--quiet", "--no-hardlinks",
                            str(repo), str(dest)], capture_output=True, text=True, check=False)
    if clone.returncode != 0:
        raise RuntimeError(f"git clone failed: {clone.stderr.strip()}")
    if head_only:
        return
    copy, remove = changed_paths(repo)
    for rel in copy:
        target = dest / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(repo / rel, target)
    for rel in remove:
        (dest / rel).unlink(missing_ok=True)


def substitute(text: str, root: Path) -> str:
    text = text.replace("{python}", sys.executable).replace("{root}", root.as_posix())
    text = text.replace("{pathsep}", os.pathsep)
    return re.sub(r"\{env:([A-Za-z_][A-Za-z0-9_]*)\}", lambda m: os.environ.get(m.group(1), ""), text)


def run_command(plant: dict, root: Path) -> subprocess.CompletedProcess[str]:
    argv = [substitute(word, root) for word in plant["command"]]
    env = dict(os.environ)
    for key, value in plant.get("env", {}).items():
        env[key] = substitute(value, root)
    try:
        return subprocess.run(argv, cwd=root, capture_output=True, text=True, env=env, check=False,
                              timeout=TIMEOUT_S)
    except (OSError, subprocess.TimeoutExpired) as exc:
        return subprocess.CompletedProcess(argv, 127, "", f"could not run: {exc}")


def malformed(plant: dict) -> str:
    """Why a plant is malformed, or the empty string."""
    missing = [key for key in REQUIRED if key not in plant]
    if missing:
        return "missing " + ", ".join(missing)
    action = plant.get("action", "replace")
    if action not in ACTIONS:
        return f"unknown action {action!r}"
    if action == "replace" and ("anchor" not in plant or "replacement" not in plant):
        return "a replace plant needs anchor and replacement"
    if action == "create" and "content" not in plant:
        return "a create plant needs content"
    if not isinstance(plant["command"], list) or not plant["command"]:
        return "command must be a non-empty argument list"
    if Path(plant["file"]).is_absolute() or ".." in Path(plant["file"]).parts:
        return "file must be relative, inside the repository"
    return ""


def apply(plant: dict, root: Path) -> str:
    """Apply the plant in the copy; return why it is stale, or the empty string."""
    target = root / plant["file"]
    action = plant.get("action", "replace")
    if action == "delete":
        if not target.is_file():
            return f"{plant['file']} is missing, nothing to delete"
        target.unlink()
        return ""
    if action == "create":
        if target.exists():
            return f"{plant['file']} exists, a create plant needs a new file"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(plant["content"], encoding="utf-8", newline="\n")
        if plant.get("executable"):
            target.chmod(target.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
        return ""
    if not target.is_file():
        return f"{plant['file']} is missing, anchor cannot occur"
    text = target.read_text(encoding="utf-8")
    count = text.count(plant["anchor"])
    if count != 1:
        return f"anchor occurs {count} times in {plant['file']}, not once"
    target.write_text(text.replace(plant["anchor"], plant["replacement"]), encoding="utf-8", newline="")
    return ""


def last_line(proc: subprocess.CompletedProcess[str]) -> str:
    lines = [ln for ln in (proc.stdout + proc.stderr).splitlines() if ln.strip()]
    return lines[-1][:200] if lines else "no output"


def run_plant(plant: dict, repo: Path, scratch: Path, head_only: bool) -> Outcome:
    root = scratch / f"plant-{re.sub(r'[^A-Za-z0-9_.-]', '_', plant['id'])}"
    try:
        make_copy(repo, root, head_only)
    except (RuntimeError, OSError) as exc:
        return Outcome(False, f"cannot make a scratch copy: {exc}")
    stale = apply(plant, root)
    if stale:
        return Outcome(False, f"stale: {stale}")
    proc = run_command(plant, root)
    output = proc.stdout + proc.stderr
    if proc.returncode != 0 and plant["expect"] in output:
        return Outcome(True, f"exit {proc.returncode}, output has {plant['expect']!r}")
    if proc.returncode == 0:
        return Outcome(False, f"not caught: the command passed ({last_line(proc)})")
    return Outcome(False, f"not caught: exit {proc.returncode} without {plant['expect']!r} ({last_line(proc)})")


def baseline(plant: dict, repo: Path, scratch: Path, head_only: bool, cache: dict[str, str]) -> str:
    """Run the plant's command on an unplanted copy once per distinct command; return why it failed."""
    key = json.dumps([plant["command"], plant.get("env", {})], sort_keys=True)
    if key not in cache:
        root = scratch / f"baseline-{len(cache)}"
        try:
            make_copy(repo, root, head_only)
        except (RuntimeError, OSError) as exc:
            cache[key] = f"cannot make a scratch copy: {exc}"
            return cache[key]
        proc = run_command(plant, root)
        cache[key] = "" if proc.returncode == 0 else f"exit {proc.returncode}: {last_line(proc)}"
    return cache[key]


def select(plants: list, phase: str | None) -> list[tuple[int, object]]:
    """The (file position, entry) pairs of a phase; an entry that is not an object has no phase, so it is kept
    to be reported. The position is the entry's index in the plants file, whatever the filter."""
    return [(i, p) for i, p in enumerate(plants)
            if phase is None or not isinstance(p, dict) or p.get("phase") == phase]


def main(argv: list[str] | None = None) -> int:
    here = Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n", 1)[0])
    which = parser.add_mutually_exclusive_group(required=True)
    which.add_argument("--phase", help="run the plants of one phase, for example P1")
    which.add_argument("--all", action="store_true", help="run every plant")
    parser.add_argument("--repo", type=Path, default=here)
    parser.add_argument("--plants", type=Path, help="plants file (default: <repo>/testdata/plants.json)")
    parser.add_argument("--head-only", action="store_true", help="plant HEAD alone, without uncommitted changes")
    parser.add_argument("--keep", action="store_true", help="keep the scratch copies and print where")
    args = parser.parse_args(argv)
    plants_file = args.plants or args.repo / "testdata" / "plants.json"
    try:
        plants = json.loads(plants_file.read_text(encoding="utf-8"))["plants"]
    except (OSError, ValueError, KeyError, TypeError) as exc:
        print(f"plants: cannot read {plants_file}: {exc}", file=sys.stderr)
        return 2
    if not isinstance(plants, list):
        print(f"plants: cannot read {plants_file}: \"plants\" is not a list", file=sys.stderr)
        return 2
    chosen = select(plants, None if args.all else args.phase)
    if not chosen:
        print(f"FAIL no plants declared for {'any phase' if args.all else args.phase}")
        return 1
    scratch = Path(tempfile.mkdtemp(prefix="schemagen-plants-"))
    caught = failed = 0
    seen: set[str] = set()
    cache: dict[str, str] = {}
    try:
        for index, plant in chosen:
            if not isinstance(plant, dict):
                print(f"FAIL plant entry {index} (?): malformed: not an object, it is {type(plant).__name__}")
                failed += 1
                continue
            pid, row = plant.get("id", "?"), plant.get("row", "?")
            why = malformed(plant)
            if why:
                why = f"malformed (entry {index}): {why}"
            elif pid in seen:
                why = "duplicate id"
            seen.add(pid)
            if not why:
                broken = baseline(plant, args.repo, scratch, args.head_only, cache)
                if broken:
                    why = f"baseline fails before planting, {broken}"
            if why:
                print(f"FAIL {pid} ({row}): {why}")
                failed += 1
                continue
            outcome = run_plant(plant, args.repo, scratch, args.head_only)
            if outcome.caught:
                caught += 1
                print(f"CAUGHT {pid} ({row}): {outcome.reason}")
            else:
                failed += 1
                print(f"FAIL {pid} ({row}): {outcome.reason}")
    finally:
        if args.keep:
            print(f"plants: scratch copies kept in {scratch}")
        else:
            shutil.rmtree(scratch, ignore_errors=True)
    print(f"plants: {len(chosen)} plants, {caught} caught, {failed} failed")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
