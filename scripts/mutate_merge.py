#!/usr/bin/env python3
"""G-mutate: merge the shards of one sharded mutation run into one complete log and one report.

Usage: mutate_merge.py --manifest FILE --list FILE --out-log FILE --out-report FILE
                       [--carried LOG]... [--carried-host HOST] [--rerun LOG]... [--rerun-host HOST]
                       [--accept-host HOST]... [--max-heartbeat-age SECONDS]

The manifest is mutate_shard.py's (the newest one, after any re-deal); --list is the run's `-list` output. Every
chunk the manifest does not retire must have status `done` and a complete log (its `mutate: method` line, every
progress line and the closing line), holding exactly the sites of its `-only-file`. A chunk with no log, or a status
other than `done`, is a FAIL naming it (row F40 of docs/decisions/0003-MADR-fast-mutation-runs.md). A chunk still
`running` is a FAIL too: named as failed when its host's heartbeat is older than --max-heartbeat-age (the driver is
gone), as incomplete otherwise (row F45).

The shards' method lines must agree in every field but `j` and `goos` (rows F25, F26): a different tree hash, a
different Go version (named with both values, row F43) or any other field is a FAIL. Every input, shard, carried or
re-run, must carry a tree hash (64 lowercase hex digits, the runner's sha256 over git's blob ids of the tracked files):
a missing field or any other value, such as the `tree=none` an earlier runner wrote outside a git work tree, is a FAIL
(row F17, owner ruling 2026-12-27). Across the shards every site of the list must appear exactly once.

A host with at least 5 results, at least 3 of them invalid, and an invalid share strictly over 3 times the larger of
the other hosts' pooled invalid share and 1 % is flagged (row F41): a FAIL with the host and its rate, and its results
are not merged, unless --accept-host names it after the owner or the execution record has ruled on it.

Nothing else enters a merge except through a flag (row F47). `--carried LOG` takes results carried from the previous
tree: their tree may differ, their method may not. `--rerun LOG` takes re-runs (the confirmation re-runs of row F24,
F32 and F44): their method may differ, their tree may not. A carried result fills a site no shard ran; a shard's
result replaces a carried one; a re-run replaces both, and a later --rerun replaces an earlier one: the newest result
decides. Every result in the report records its origin (the input, its kind, host, tree, method and goos), and the
report lists the carried and re-run sites.

The merged log is a method line (the shards' fields, `j` and `goos` as the sorted values seen), one progress line per
site in list order, renumbered `[i/N]`, and the closing `mutate: N of M sites run` line; it parses as one run's log
for mutate_parity.py. Output is written only when there is no FAIL. Exit 0 when merged, 1 on any FAIL, 2 on a usage
error.
"""
from __future__ import annotations

import argparse
import json
import re
import shlex
import sys
import time
from dataclasses import dataclass, field
from fractions import Fraction
from pathlib import Path

from mutate_parity import LINE_RE, SUMMARY_RE, Gate, parse_method
from mutate_run_shard import read_replaced

EXEMPT = frozenset({"j", "goos"})
FIELD_ORDER = ("select", "last", "j", "timeout", "floor", "skip", "tree", "goos", "go")
TREE_RE = re.compile(r"[0-9a-f]{64}")
MIN_RESULTS = 5
MIN_INVALID = 3
RATE_FACTOR = 3
RATE_FLOOR = Fraction(1, 100)
DEFAULT_HEARTBEAT_AGE_S = 300.0


class UsageError(Exception):
    """A malformed argument or input file: exit 2."""


@dataclass
class Result:
    """One mutant's result, with where it came from."""

    site: str
    op: str
    orig: str
    repl: str
    outcome: str
    secs: str
    failed: list[str] = field(default_factory=list)
    goos: str = ""
    origin: dict = field(default_factory=dict)


@dataclass
class Input:
    """One log entering the merge: a manifest chunk, a carried log or a re-run log."""

    kind: str
    name: str
    host: str
    method: dict[str, str]
    results: list[Result]


def read_run_log(path: Path, name: str, gate: Gate) -> tuple[dict[str, str] | None, list[Result]] | None:
    """The method fields and results of one complete run log, or None after a FAIL."""
    method: dict[str, str] | None = None
    results: list[Result] = []
    total = ran = None
    seen: set[int] = set()
    for raw in path.read_text(encoding="utf-8", errors="replace").splitlines():
        line = raw.rstrip("\r")
        try:
            fields = parse_method(line)
        except ValueError as err:
            gate.fail(f"{name}: malformed method line: {err}")
            return None
        if fields is not None:
            method = method if method is not None else fields
            continue
        m = LINE_RE.match(line)
        if m:
            total = int(m["n"])
            seen.add(int(m["i"]))
            results.append(Result(f"{m['file']}:{m['line']}:{m['col']}", m["op"], m["orig"], m["repl"],
                                  m["outcome"], m["secs"]))
            continue
        s = SUMMARY_RE.match(line)
        if s:
            ran = int(s["run"])
    if ran is None:
        gate.fail(f"{name}: no closing 'mutate: N of M sites run' line; the run did not finish")
        return None
    if (total is not None and ran != total) or len(seen) != ran or len(results) != ran:
        gate.fail(f"{name}: {len(results)} progress lines for {ran} mutants run")
        return None
    return method, results


def attach_report(results: list[Result], path: Path, goos: str) -> None:
    """Take each result's failed tests and goos from the run's JSON report, when there is one."""
    by_site: dict[str, dict] = {}
    if path.is_file():
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
            for mu in data.get("mutants", []):
                by_site[f"{mu['file']}:{mu['line']}:{mu['column']}"] = mu
        except (ValueError, KeyError, TypeError, AttributeError):
            by_site = {}
    for r in results:
        mu = by_site.get(r.site, {})
        r.failed = list(mu.get("failed") or [])
        r.goos = mu.get("goos") or goos


def read_json(path: Path) -> dict | None:
    """A status or heartbeat file, which a live driver may be replacing; None when it cannot be read."""
    try:
        data = json.loads(read_replaced(path))
    except (OSError, ValueError):
        return None
    return data if isinstance(data, dict) else None


def chunk_state(root: Path, chunk: dict, now: float, max_age: float, gate: Gate) -> bool:
    """FAIL unless the chunk is done with a log; True when it may be read."""
    status = read_json(root / chunk["status"])
    state = status.get("state", "not started") if status else "not started"
    if state == "running":
        beat = read_json(root / chunk["host"] / "heartbeat.json") or {}
        when = beat.get("time")
        age = now - when if isinstance(when, (int, float)) else float("inf")
        if age > max_age:
            gate.fail(f"chunk {chunk['id']}: status running, but the heartbeat is {age:.0f} s old (over "
                      f"{max_age:.0f} s): the driver is gone, the chunk failed (F45)")
        else:
            gate.fail(f"chunk {chunk['id']}: still running (heartbeat {age:.0f} s old): incomplete, not merged (F45)")
        return False
    if not (root / chunk["log"]).is_file():
        gate.fail(f"chunk {chunk['id']}: no log {chunk['log']} (status {state}) (F40)")
        return False
    if state != "done":
        gate.fail(f"chunk {chunk['id']}: status {state}, not done (F40)")
        return False
    return True


def read_shards(manifest: dict, root: Path, now: float, max_age: float, gate: Gate) -> list[Input]:
    """Every chunk the manifest does not retire, read and checked against its sites file."""
    retired = set(manifest.get("retired", []))
    shards: list[Input] = []
    for chunk in manifest["chunks"]:
        if chunk["id"] in retired:
            continue
        if not chunk_state(root, chunk, now, max_age, gate):
            continue
        read = read_run_log(root / chunk["log"], f"chunk {chunk['id']}", gate)
        if read is None:
            continue
        method, results = read
        if method is None:
            gate.fail(f"chunk {chunk['id']}: no 'mutate: method' line (F16)")
            continue
        want = [s.strip() for s in (root / chunk["sites"]).read_text(encoding="utf-8").splitlines() if s.strip()]
        got = [r.site for r in results]
        if sorted(got) != sorted(want):
            missing = sorted(set(want) - set(got))
            extra = sorted(set(got) - set(want))
            gate.fail(f"chunk {chunk['id']}: its log does not hold its sites (missing {missing[:5]}, extra "
                      f"{extra[:5]})")
            continue
        attach_report(results, root / chunk["report"], method.get("goos", ""))
        shards.append(Input("shard", chunk["id"], chunk["host"], method, results))
    return shards


def compare_methods(ref: Input, other: Input, gate: Gate, *, tree: bool = True, rest: bool = True) -> bool:
    """FAIL for each method field of other that differs from ref's; True when none does."""
    ok = True
    if tree and other.method.get("tree") != ref.method.get("tree"):
        gate.fail(f"{other.kind} {other.name}: tree hash {other.method.get('tree')} differs from "
                  f"{ref.method.get('tree')} in {ref.kind} {ref.name} (F25)")
        ok = False
    if not rest:
        return ok
    for key in sorted(set(ref.method) | set(other.method)):
        if key in EXEMPT or key == "tree":
            continue
        a, b = ref.method.get(key), other.method.get(key)
        if a == b:
            continue
        if key == "go":
            gate.fail(f"{other.kind} {other.name}: Go version {b} differs from {a} in {ref.kind} {ref.name} (F43)")
        else:
            gate.fail(f"{other.kind} {other.name}: method field {key}={b} differs from {key}={a} in "
                      f"{ref.kind} {ref.name} (F26)")
        ok = False
    return ok


def flagged_hosts(shards: list[Input]) -> dict[str, tuple[int, int]]:
    """Row F41: the hosts whose invalid rate is anomalous, with their (invalid, results) counts."""
    counts: dict[str, list[int]] = {}
    for s in shards:
        c = counts.setdefault(s.host, [0, 0])
        c[0] += sum(r.outcome == "invalid" for r in s.results)
        c[1] += len(s.results)
    out: dict[str, tuple[int, int]] = {}
    for host, (inv, n) in counts.items():
        inv_o = sum(c[0] for h, c in counts.items() if h != host)
        n_o = sum(c[1] for h, c in counts.items() if h != host)
        pooled = Fraction(inv_o, n_o) if n_o else Fraction(0)
        if n >= MIN_RESULTS and inv >= MIN_INVALID and Fraction(inv, n) > RATE_FACTOR * max(pooled, RATE_FLOOR):
            out[host] = (inv, n)
    return out


def origin(inp: Input, r: Result) -> dict:
    return {"kind": inp.kind, "input": inp.name, "host": inp.host, "tree": inp.method.get("tree", ""),
            "goos": r.goos or inp.method.get("goos", ""), "method": dict(inp.method)}


def read_flagged(paths: list[Path], kind: str, host: str, gate: Gate) -> list[Input]:
    """The logs of one flag, each with the JSON report beside it (same name, .json) when there is one."""
    out = []
    for path in paths:
        if not path.is_file():
            raise UsageError(f"--{kind} {path}: no such file")
        read = read_run_log(path, f"{kind} input {path}", gate)
        if read is None:
            continue
        method, results = read
        if method is None:
            gate.fail(f"{kind} input {path}: no 'mutate: method' line (F16)")
            continue
        attach_report(results, path.with_suffix(".json"), method.get("goos", ""))
        out.append(Input(kind, str(path), host, method, results))
    return out


def method_line(shards: list[Input]) -> str:
    fields = dict(shards[0].method)
    for key in EXEMPT:
        fields[key] = ",".join(sorted({s.method.get(key, "") for s in shards}))
    keys = [k for k in FIELD_ORDER if k in fields] + sorted(k for k in fields if k not in FIELD_ORDER)
    return "mutate: method " + " ".join(f"{k}={shlex.quote(fields[k]) if fields[k] else ''}" for k in keys)


def merge(args: argparse.Namespace, gate: Gate) -> int:
    manifest = read_json(args.manifest)
    if manifest is None or not isinstance(manifest.get("chunks"), list):
        raise UsageError(f"manifest {args.manifest}: not a mutate_shard.py manifest")
    sites = [line.split()[0] for line in args.list.read_text(encoding="utf-8").splitlines() if line.strip()]
    root = args.manifest.resolve().parent
    shards = read_shards(manifest, root, args.now if args.now is not None else time.time(), args.max_heartbeat_age,
                         gate)
    carried = read_flagged(args.carried, "carried", args.carried_host, gate)
    reruns = read_flagged(args.rerun, "rerun", args.rerun_host, gate)
    if not shards:
        gate.fail(f"manifest {args.manifest}: no chunk could be read")
        return 1
    ref = shards[0]
    for inp in [*shards, *carried, *reruns]:
        tree = inp.method.get("tree")
        if tree is None or not TREE_RE.fullmatch(tree):
            gate.fail(f"{inp.kind} {inp.name}: tree={tree if tree is not None else '(missing)'} is not a tree hash; "
                      "a run hashes git's blob ids of its tracked files, or refuses to run (F17)")
    for s in shards[1:]:
        compare_methods(ref, s, gate)
    for c in carried:
        compare_methods(ref, c, gate, tree=False)
    for r in reruns:
        compare_methods(ref, r, gate, rest=False)
    accepted = set(args.accept_host)
    for host, (inv, n) in sorted(flagged_hosts(shards).items()):
        if host in accepted:
            print(f"host {host}: invalid rate {inv} of {n} flagged and accepted (--accept-host)")
            continue
        gate.fail(f"host {host}: {inv} invalid of {n} results ({100 * inv / n:.1f} %) is anomalous; its results are "
                  f"not merged until the owner or the execution record rules on it (F41)")
    final: dict[str, Result] = {}
    for inp in carried:
        for r in inp.results:
            r.origin = origin(inp, r)
            final[r.site] = r
    shard_seen: dict[str, str] = {}
    for inp in shards:
        for r in inp.results:
            if r.site in shard_seen:
                gate.fail(f"site {r.site}: in {shard_seen[r.site]} and in {inp.name} (F25)")
                continue
            shard_seen[r.site] = inp.name
            r.origin = origin(inp, r)
            final[r.site] = r
    for inp in reruns:
        for r in inp.results:
            r.origin = origin(inp, r)
            final[r.site] = r  # the newest result decides (F24)
    listed = set(sites)
    for site in sites:
        if site not in final:
            gate.fail(f"site {site}: no result in any shard or flagged input (F25)")
    for site in sorted(set(final) - listed):
        gate.fail(f"site {site}: not in the site list {args.list} (F25)")
    if gate.fails:
        return 1
    ordered = [final[s] for s in sites]
    lines = [method_line(shards)]
    lines += [f"[{i}/{len(ordered)}] {r.site} {r.op} {r.orig} -> {r.repl}: {r.outcome} ({r.secs}s)"
              for i, r in enumerate(ordered, 1)]
    inputs = shards + carried + reruns
    lines.append(f"mutate: {len(ordered)} of {len(sites)} sites run; merged from {len(inputs)} inputs")
    args.out_log.write_text("\n".join(lines) + "\n", encoding="utf-8", newline="\n")
    report = {
        "manifest": manifest.get("id"), "supersedes": manifest.get("supersedes"),
        "accepted_hosts": sorted(accepted & set(flagged_hosts(shards))),
        "inputs": [{"kind": i.kind, "input": i.name, "host": i.host, "method": i.method} for i in inputs],
        "carried": sorted(r.site for r in ordered if r.origin["kind"] == "carried"),
        "rerun": sorted(r.site for r in ordered if r.origin["kind"] == "rerun"),
        "mutants": [{"site": r.site, "operator": r.op, "original": r.orig, "mutant": r.repl, "outcome": r.outcome,
                     "failed": r.failed, "seconds": float(r.secs), "goos": r.goos, "origin": r.origin}
                    for r in ordered],
    }
    args.out_report.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(f"merged {len(ordered)} sites from {len(shards)} chunks, {len(carried)} carried and {len(reruns)} re-run "
          f"inputs; {len(report['carried'])} carried, {len(report['rerun'])} re-run")
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--manifest", type=Path, required=True)
    ap.add_argument("--list", type=Path, required=True)
    ap.add_argument("--out-log", type=Path, required=True)
    ap.add_argument("--out-report", type=Path, required=True)
    ap.add_argument("--carried", type=Path, action="append", default=[])
    ap.add_argument("--rerun", type=Path, action="append", default=[])
    ap.add_argument("--carried-host", default="", help="the host the --carried results were run on, for the origin")
    ap.add_argument("--rerun-host", default="", help="the host the --rerun results were run on, for the origin")
    ap.add_argument("--accept-host", action="append", default=[])
    ap.add_argument("--max-heartbeat-age", type=float, default=DEFAULT_HEARTBEAT_AGE_S)
    ap.add_argument("--now", type=float, help=argparse.SUPPRESS)
    args = ap.parse_args(argv)
    gate = Gate()
    try:
        if not args.list.is_file():
            raise UsageError(f"--list {args.list}: no such file")
        return merge(args, gate)
    except (UsageError, OSError) as err:
        print(f"mutate_merge: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
