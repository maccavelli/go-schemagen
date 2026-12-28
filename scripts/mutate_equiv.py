#!/usr/bin/env python3
"""G-mutate: a candidate run of a tree must kill every mutant a reference run of the same tree kills.

Usage: mutate_equiv.py --reference LOG --candidate LOG --reference-commit COMMIT [--repo DIR] [--report FILE]

The reference log is a run with the reference method (`-select=module`; the P2 re-run's results carry no method
line and no tree hash); the candidate log is a run of the same tree with another method, such as the staged
`-select=closure` (row F21 of docs/decisions/0003-MADR-fast-mutation-runs.md). Both are runner logs, or
mutate_merge.py's merged log: `[i/N] file:line:col op orig -> repl: outcome (Ns)` progress lines and the closing
`mutate: N of M sites run` line. An incomplete log is a FAIL.

The two trees must be proven the same before anything is compared (row F42): the reference results name no tree, so
--reference-commit names the commit the reference run ran at. The tree hash is recomputed there from
`git ls-tree -r` in --repo (default: this repository), as the runner computes it from `git ls-files -s`: the sha256
over each tracked path and its object id, each NUL-terminated, in byte order of path. With the runner's -dir at the
repository's root, as G-mutate runs it, the two hashes agree. A missing --reference-commit, a commit git cannot read,
a candidate log whose method line has no tree hash, or a hash that differs is a FAIL, and nothing is compared.

Then each site the reference kills must be killed by the candidate: a site the candidate did not run, or ran to
another outcome, is a FAIL line naming the site and both outcomes. A site whose operator change differs between the
logs is a FAIL. The summary lists (row F10) every site the candidate kills where the reference timed out or did not
build, and the sites the candidate kills that the reference did not (the load-failure corrections row F22 triages);
neither is a FAIL. --report writes the counts and lists as JSON, with the reference commit and the tree hash.

Exit 0 when the candidate keeps every reference kill, 1 on any FAIL, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

from mutate_parity import KILLED, Gate, Mutant, read_log, read_method

TREE_RE = re.compile(r"[0-9a-f]{64}")
REPO = Path(__file__).resolve().parent.parent


def tree_hash_at(repo: Path, commit: str) -> tuple[str | None, str]:
    """The tree hash of commit in repo, and git's error when it cannot be read."""
    proc = subprocess.run(["git", "-c", f"core.hooksPath={os.devnull}", "-C", str(repo), "ls-tree", "-r", "-z",
                           commit], capture_output=True, check=False, env={**os.environ, "GIT_OPTIONAL_LOCKS": "0"})
    if proc.returncode != 0:
        return None, proc.stderr.decode("utf-8", "replace").strip()
    entries: list[tuple[bytes, bytes]] = []
    for rec in proc.stdout.split(b"\0"):
        if not rec:
            continue
        meta, _, path = rec.partition(b"\t")
        fields = meta.split()
        if len(fields) != 3 or not path:
            return None, f"git ls-tree: malformed entry {rec!r}"
        entries.append((path, fields[2]))
    h = hashlib.sha256()
    for path, obj in sorted(entries):
        h.update(path + b"\0" + obj + b"\0")
    return h.hexdigest(), ""


def prove_same_tree(args: argparse.Namespace, gate: Gate) -> str | None:
    """The candidate's tree hash once proven equal to the reference commit's; None after a FAIL."""
    if not args.reference_commit:
        gate.fail("refused: --reference-commit is required; the reference results carry no tree hash, so the "
                  "commit they ran at proves the two trees the same (F42)")
        return None
    try:
        method = read_method(args.candidate)
    except ValueError as err:
        gate.fail(f"refused: candidate log {args.candidate}: malformed method line: {err} (F42)")
        return None
    tree = (method or {}).get("tree")
    if tree is None or not TREE_RE.fullmatch(tree):
        gate.fail(f"refused: candidate log {args.candidate}: tree={tree if tree is not None else '(missing)'} is not a "
                  "tree hash (F17, F42)")
        return None
    want, err = tree_hash_at(args.repo, args.reference_commit)
    if want is None:
        gate.fail(f"refused: the tree of --reference-commit {args.reference_commit} cannot be read: {err} (F42)")
        return None
    if want != tree:
        gate.fail(f"refused: the candidate ran on tree {tree}, but the reference commit {args.reference_commit} is "
                  f"tree {want}; the runs are of different trees and are not compared (F42)")
        return None
    return tree


def compare(reference: list[Mutant], candidate: list[Mutant], gate: Gate) -> dict[str, object]:
    """FAIL on every reference kill the candidate does not keep; return the counts and lists."""
    by_site = {m.site: m for m in candidate}
    kept = 0
    listed: list[str] = []
    for ref in sorted(reference, key=Mutant.order):
        cand = by_site.get(ref.site)
        if cand is not None and (cand.op, cand.orig, cand.repl) != (ref.op, ref.orig, ref.repl):
            gate.fail(f"site {ref.site}: the reference ran {ref.op} {ref.orig} -> {ref.repl}, the candidate "
                      f"{cand.op} {cand.orig} -> {cand.repl}")
            continue
        if ref.outcome == KILLED:
            if cand is None or cand.outcome != KILLED:
                got = cand.outcome if cand is not None else "no result"
                gate.fail(f"reference kills {ref.describe()}; candidate {got}")
            else:
                kept += 1
        elif cand is not None and cand.outcome == KILLED and ref.outcome in ("timeout", "invalid"):
            listed.append(f"{ref.site} candidate killed, reference {ref.outcome}")
    ref_sites = {m.site: m for m in reference}
    new_kills = sorted(m.site for m in candidate
                       if m.outcome == KILLED and m.site in ref_sites and ref_sites[m.site].outcome == "survived")
    return {
        "reference": len(reference),
        "reference_killed": sum(m.outcome == KILLED for m in reference),
        "candidate": len(candidate),
        "candidate_killed": sum(m.outcome == KILLED for m in candidate),
        "kills_kept": kept,
        "killed_where_reference_timeout_or_invalid": listed,
        "killed_where_reference_survived": new_kills,
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--reference", type=Path, required=True)
    ap.add_argument("--candidate", type=Path, required=True)
    ap.add_argument("--reference-commit", default="")
    ap.add_argument("--repo", type=Path, default=REPO)
    ap.add_argument("--report", type=Path, help="write the counts and lists as JSON")
    args = ap.parse_args(argv)
    for p in (args.reference, args.candidate):
        if not p.is_file():
            print(f"mutate_equiv: no log {p}", file=sys.stderr)
            return 2
    gate = Gate()
    tree = prove_same_tree(args, gate)
    if tree is None:
        return 1
    reference = read_log(args.reference, "reference", gate)
    candidate = read_log(args.candidate, "candidate", gate)
    counts = compare(reference, candidate, gate)
    counts.update({"reference_commit": args.reference_commit, "tree": tree, "fails": len(gate.fails)})
    if args.report:
        args.report.write_text(json.dumps(counts, indent=2) + "\n", encoding="utf-8", newline="\n")
    for line in counts["killed_where_reference_timeout_or_invalid"]:
        print(f"listed (F10): {line}")
    for site in counts["killed_where_reference_survived"]:
        print(f"extra kill (F22): {site} candidate killed, reference survived")
    print(f"reference commit {args.reference_commit}, tree {tree}: reference {counts['reference']} mutants, "
          f"{counts['reference_killed']} killed; candidate {counts['candidate']} mutants, {counts['candidate_killed']} "
          f"killed; {counts['kills_kept']} reference kills kept; "
          f"{len(counts['killed_where_reference_timeout_or_invalid'])} candidate kills where the reference timed out "
          f"or did not build (F10); {len(counts['killed_where_reference_survived'])} candidate kills where the "
          f"reference survived; {len(gate.fails)} FAIL")
    return 1 if gate.fails else 0


if __name__ == "__main__":
    sys.exit(main())
