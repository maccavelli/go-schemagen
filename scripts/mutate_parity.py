#!/usr/bin/env python3
"""G-mutate: the split engine must kill every mutant the verbatim lift kills, site by site.

Usage: mutate_parity.py --lift-log FILE --lift-src DIR --split-log FILE --split-src DIR
                        [--allow FILE] [--report FILE] [--fail-sites FILE]

Each log is the output of one run of `go run ./internal/mutate` (its `[i/N] file:line:col op orig -> repl:
outcome (Ns)` progress lines and its closing `mutate: N of M sites run` line). Each source directory is the
tree that run mutated, at the same bytes.

A mutant is mapped from the lift to the split by its mutated source line, because files moved and identifiers
were exported in the split:

* first, the allow file's `map` entries pair a named lift site with a named split site, for a line the split
  rewrote; both must be the same operator change;
* the key is the operator, the original and the replacement text, the line's text (whitespace collapsed,
  lower-cased, and the package qualifiers of the engine and plug-in packages removed) and the enclosing
  top-level function with its receiver type, lower-cased;
* mutants with one key are paired in source order (file, line, column) on each side;
* the mutants left over are then paired on the key without the function, in source order, when that key names
  as many unpaired mutants on each side (a function renamed or moved).

Every lift mutant the lift kills must map to a split mutant the split kills. Each one that does not is a FAIL
line naming the lift site, and the split site and its outcome when there is one. A lift kill with no split
counterpart fails unless the allow file's `allow` names its lift site (`file:line:col`) with a reason; an allow
entry that names no unmapped lift mutant is a FAIL too, so the file cannot go stale. Split mutants with no lift
counterpart are new code and are reported, not gated. An incomplete log (no closing line, or fewer progress
lines than it ran) is a FAIL.

Allow file: {"map": [{"lift": "model/x.go:12:5", "split": "model/y.go:40:5", "reason": "..."}],
             "allow": [{"site": "model/x.go:30:9", "reason": "..."}]}.
Its sites are those of the two trees the logs name, so it belongs with the split tree it was written against.

The lift is the reference side: its log's `mutate: method ...` line, when it has one, must say `select=module`;
any other selection is a FAIL, and a log with no method line (the P2 lift) counts as `module`. `--fail-sites FILE`
writes the split site of every FAIL that has one (a lift kill the split survived, timed out on or did not build),
one per line, as an `-only-file` for the confirmation re-run with the reference method.

Exit 0 when the split keeps every lift kill, 1 on any FAIL, 2 on a usage error.
Decision: docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, row S48; phase P2 of its PLAN; and
docs/decisions/0003-MADR-fast-mutation-runs.md, rows F20 and F24.
"""
from __future__ import annotations

import argparse
import json
import re
import shlex
import sys
from collections import defaultdict
from dataclasses import dataclass, field
from pathlib import Path

KILLED = "killed"
OUTCOMES = ("killed", "survived", "invalid", "timeout")

LINE_RE = re.compile(
    r"^\[(?P<i>\d+)/(?P<n>\d+)\] (?P<file>\S+):(?P<line>\d+):(?P<col>\d+) (?P<op>\S+) "
    r"(?P<orig>.+?) -> (?P<repl>.+): (?P<outcome>" + "|".join(OUTCOMES) + r") \((?P<secs>[\d.]+)s\)$")
SUMMARY_RE = re.compile(r"^mutate: (?P<run>\d+) of (?P<sites>\d+) sites run")
METHOD_PREFIX = "mutate: method "
REFERENCE_SELECT = "module"
FUNC_RE = re.compile(r"^func (?:\(\s*(?:\w+\s+)?\*?(?P<recv>\w+)[^)]*\)\s*)?(?P<name>\w+)")
# The packages whose qualifiers the split added or moved: the engine's and the ACP plug-in's.
QUALIFIER_RE = re.compile(r"\b(?:load|model|emit|output|enginetest|acpload|acpmodel|acpemit|util)\.")
SPACE_RE = re.compile(r"\s+")


@dataclass
class Mutant:
    """One mutant of a run, with the key it is mapped by."""

    file: str
    line: int
    col: int
    op: str
    orig: str
    repl: str
    outcome: str
    func: str = ""
    text: str = ""
    pair: Mutant | None = field(default=None, repr=False)

    @property
    def site(self) -> str:
        return f"{self.file}:{self.line}:{self.col}"

    def describe(self) -> str:
        return f"{self.site} {self.op} {self.orig} -> {self.repl}"

    def key(self, with_func: bool = True) -> tuple[str, ...]:
        base = (self.op, self.orig, self.repl, self.text)
        return (self.func, *base) if with_func else base

    def order(self) -> tuple[str, int, int]:
        return (self.file, self.line, self.col)


class Gate:
    """Collects FAIL lines; never stops at the first."""

    def __init__(self) -> None:
        self.fails: list[str] = []

    def fail(self, msg: str) -> None:
        self.fails.append(msg)
        print(f"FAIL {msg}")


def normalise(text: str) -> str:
    """A source line as the key compares it."""
    text = SPACE_RE.sub(" ", text.strip()).lower()
    return QUALIFIER_RE.sub("", text)


def parse_method(line: str) -> dict[str, str] | None:
    """The key=value fields of a `mutate: method` line, or None when the line is not one.

    Raises ValueError on a malformed line (an unbalanced quote, or a field with no '=').
    """
    if not line.startswith(METHOD_PREFIX):
        return None
    fields: dict[str, str] = {}
    for word in shlex.split(line[len(METHOD_PREFIX):]):
        key, sep, value = word.partition("=")
        if not sep:
            raise ValueError(f"method field {word!r} has no '='")
        fields[key] = value
    return fields


def read_method(path: Path) -> dict[str, str] | None:
    """The fields of a log's first method line, or None for a log with none (written before row F16)."""
    for raw in path.read_text(encoding="utf-8", errors="replace").splitlines():
        fields = parse_method(raw.rstrip("\r"))
        if fields is not None:
            return fields
    return None


def check_reference_method(path: Path, gate: Gate) -> None:
    """FAIL unless the lift log's method line, if any, names the reference selection (row F20)."""
    try:
        fields = read_method(path)
    except ValueError as err:
        gate.fail(f"lift log {path}: malformed method line: {err}")
        return
    if fields is not None and fields.get("select", REFERENCE_SELECT) != REFERENCE_SELECT:
        gate.fail(f"lift log {path}: method select={fields.get('select')}; a reference run uses "
                  f"select={REFERENCE_SELECT} (F20)")


def read_log(path: Path, name: str, gate: Gate) -> list[Mutant]:
    """The mutants of one run's log, in log order; FAIL when the log is incomplete."""
    mutants: list[Mutant] = []
    seen: set[int] = set()
    total = None
    ran = None
    for raw in path.read_text(encoding="utf-8", errors="replace").splitlines():
        line = raw.rstrip("\r")
        m = LINE_RE.match(line)
        if m:
            total = int(m["n"])
            seen.add(int(m["i"]))
            mutants.append(Mutant(m["file"], int(m["line"]), int(m["col"]), m["op"], m["orig"], m["repl"],
                                  m["outcome"]))
            continue
        s = SUMMARY_RE.match(line)
        if s:
            ran = int(s["run"])
    if ran is None:
        gate.fail(f"{name} log {path}: no closing 'mutate: N of M sites run' line; the run did not finish")
    elif total is not None and ran != total:
        gate.fail(f"{name} log {path}: ran {ran} of {total} mutants")
    if ran is not None and len(seen) != ran:
        gate.fail(f"{name} log {path}: {len(seen)} progress lines for {ran} mutants run")
    return mutants


def attach_source(mutants: list[Mutant], root: Path, name: str, gate: Gate) -> None:
    """Set each mutant's normalised line text and enclosing function from the tree it ran in."""
    cache: dict[str, list[str]] = {}
    for mu in mutants:
        if mu.file not in cache:
            path = root / mu.file
            if not path.is_file():
                gate.fail(f"{name} source {mu.file}: not in {root}")
                cache[mu.file] = []
            else:
                cache[mu.file] = path.read_text(encoding="utf-8").splitlines()
        lines = cache[mu.file]
        if not lines:
            continue
        if not 1 <= mu.line <= len(lines):
            gate.fail(f"{name} source {mu.site}: line {mu.line} past the end of the file")
            continue
        mu.text = normalise(lines[mu.line - 1])
        for i in range(mu.line - 1, -1, -1):
            f = FUNC_RE.match(lines[i])
            if f:
                mu.func = (f"{f['recv']}." if f["recv"] else "") + f["name"]
                mu.func = mu.func.lower()
                break


def pair_explicit(lift: list[Mutant], split: list[Mutant], pairs: list[tuple[str, str]], gate: Gate) -> None:
    """Pair the allow file's named lift and split sites, which must be the same operator change."""
    by_lift = {m.site: m for m in lift}
    by_split = {m.site: m for m in split}
    for ls, ss in pairs:
        a, b = by_lift.get(ls), by_split.get(ss)
        if a is None or b is None:
            gate.fail(f"map entry {ls} -> {ss}: {'lift' if a is None else 'split'} log has no mutant there")
            continue
        if (a.op, a.orig, a.repl) != (b.op, b.orig, b.repl):
            gate.fail(f"map entry {ls} -> {ss}: {a.op} {a.orig} -> {a.repl} is not {b.op} {b.orig} -> {b.repl}")
            continue
        if a.pair is not None or b.pair is not None:
            gate.fail(f"map entry {ls} -> {ss}: a site is named twice")
            continue
        a.pair, b.pair = b, a


def pair_up(lift: list[Mutant], split: list[Mutant]) -> None:
    """Pair lift and split mutants by key, in source order, then on the key without the function.

    Without the function, a key pairs only when it names as many unpaired mutants on each side.
    """
    for with_func in (True, False):
        by_key: dict[tuple[str, ...], list[Mutant]] = defaultdict(list)
        for mu in sorted((m for m in split if m.pair is None), key=Mutant.order):
            by_key[mu.key(with_func)].append(mu)
        lift_left: dict[tuple[str, ...], list[Mutant]] = defaultdict(list)
        for mu in sorted((m for m in lift if m.pair is None), key=Mutant.order):
            lift_left[mu.key(with_func)].append(mu)
        for key, lifts in lift_left.items():
            splits = by_key.get(key, [])
            if not with_func and len(lifts) != len(splits):
                continue
            for a, b in zip(lifts, splits):
                a.pair, b.pair = b, a


def read_allow(path: Path | None, gate: Gate) -> tuple[list[tuple[str, str]], dict[str, str]]:
    """The allow file's explicit pairs, and its lift sites allowed with no counterpart, with reasons."""
    if path is None:
        return [], {}
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as err:
        gate.fail(f"allow file {path}: {err}")
        return [], {}
    pairs: list[tuple[str, str]] = []
    allow: dict[str, str] = {}
    for e in data.get("map", []) if isinstance(data, dict) else []:
        if not isinstance(e, dict) or not e.get("lift") or not e.get("split") or not str(e.get("reason", "")).strip():
            gate.fail(f"allow file {path}: map entry {e!r} needs a lift site, a split site and a reason")
            continue
        pairs.append((e["lift"], e["split"]))
    for e in data.get("allow", []) if isinstance(data, dict) else []:
        if not isinstance(e, dict) or not e.get("site") or not str(e.get("reason", "")).strip():
            gate.fail(f"allow file {path}: allow entry {e!r} needs a site and a reason")
            continue
        allow[e["site"]] = e["reason"]
    if not isinstance(data, dict):
        gate.fail(f"allow file {path}: not a JSON object")
    return pairs, allow


def compare(lift: list[Mutant], split: list[Mutant], allow: dict[str, str], gate: Gate) -> dict[str, object]:
    """FAIL on every lift kill the split does not keep; return the counts."""
    kept = 0
    allowed = 0
    fail_sites: list[str] = []
    used = {m.site for m in lift if m.pair is None and m.site in allow}
    for mu in sorted(lift, key=Mutant.order):
        if mu.outcome != KILLED:
            continue
        if mu.pair is None:
            if mu.site in allow:
                allowed += 1
                continue
            gate.fail(f"unmapped lift kill {mu.describe()}: no split mutant on that line")
            continue
        if mu.pair.outcome == KILLED:
            kept += 1
            continue
        gate.fail(f"lift kills {mu.describe()}; split {mu.pair.outcome} at {mu.pair.describe()}")
        fail_sites.append(mu.pair.site)
    for site in sorted(set(allow) - used):
        gate.fail(f"allow entry {site}: names no unmapped lift mutant")
    new = [m for m in split if m.pair is None]
    return {
        "lift": len(lift),
        "lift_killed": sum(m.outcome == KILLED for m in lift),
        "split": len(split),
        "split_killed": sum(m.outcome == KILLED for m in split),
        "mapped": sum(m.pair is not None for m in lift),
        "kills_kept": kept,
        "allowed": allowed,
        "split_only": len(new),
        "split_only_survived": sorted(m.describe() for m in new if m.outcome != KILLED),
        "lift_only_not_killed": sorted(m.describe() for m in lift if m.pair is None and m.outcome != KILLED),
        "fail_sites": sorted(set(fail_sites)),
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--lift-log", type=Path, required=True)
    ap.add_argument("--lift-src", type=Path, required=True)
    ap.add_argument("--split-log", type=Path, required=True)
    ap.add_argument("--split-src", type=Path, required=True)
    ap.add_argument("--allow", type=Path)
    ap.add_argument("--report", type=Path, help="write the counts and lists as JSON")
    ap.add_argument("--fail-sites", type=Path,
                    help="write the split site of every FAIL, one per line, as an -only-file (row F24)")
    args = ap.parse_args(argv)
    for p in (args.lift_log, args.split_log):
        if not p.is_file():
            print(f"mutate_parity: no log {p}", file=sys.stderr)
            return 2
    for p in (args.lift_src, args.split_src):
        if not p.is_dir():
            print(f"mutate_parity: no source tree {p}", file=sys.stderr)
            return 2
    gate = Gate()
    check_reference_method(args.lift_log, gate)
    lift = read_log(args.lift_log, "lift", gate)
    split = read_log(args.split_log, "split", gate)
    attach_source(lift, args.lift_src, "lift", gate)
    attach_source(split, args.split_src, "split", gate)
    pairs, allow = read_allow(args.allow, gate)
    pair_explicit(lift, split, pairs, gate)
    pair_up(lift, split)
    counts = compare(lift, split, allow, gate)
    counts["fails"] = len(gate.fails)
    if args.report:
        args.report.write_text(json.dumps(counts, indent=2) + "\n", encoding="utf-8")
    if args.fail_sites:
        sites = counts["fail_sites"]
        args.fail_sites.write_text("".join(f"{s}\n" for s in sites), encoding="utf-8", newline="\n")
    print(f"lift {counts['lift']} mutants, {counts['lift_killed']} killed; split {counts['split']} mutants, "
          f"{counts['split_killed']} killed; {counts['mapped']} lift mutants mapped; {counts['kills_kept']} lift "
          f"kills kept, {counts['allowed']} allowed; {counts['split_only']} split mutants of new code; "
          f"{len(gate.fails)} FAIL")
    return 1 if gate.fails else 0


if __name__ == "__main__":
    sys.exit(main())
