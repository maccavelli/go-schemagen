#!/usr/bin/env python3
"""G-mutate: plan, re-deal and launch the shards of one sharded mutation run.

Usage:
  mutate_shard.py plan --list FILE --host NAME:WEIGHT:GOOS [--host ...] --out DIR [--chunk-size N] [--src DIR]
  mutate_shard.py redeal --manifest FILE --pull HOST --out FILE [--chunk-size N]
  mutate_shard.py launch --manifest FILE --probe ARGV_JSON --launch ARGV_JSON

`plan` reads a site list (the output of `go run ./internal/mutate -list`, one `file:line:col op orig -> repl` per
line) and deals every site to exactly one host, in proportion to the hosts' weights and interleaved in list order,
so each host's share is within one site of its weight's (row F23 of docs/decisions/0003-MADR-fast-mutation-runs.md).
Each host's sites are split into chunks of at most --chunk-size, each written as an `-only-file`
(`<host>/chunk-NNN.sites`). The manifest (`<out>/manifest.json`) names every chunk with its sites file, its log,
report and status files, the hosts with their weights and operating systems, and the list's sha256. A site in a
file with a build constraint (a `//go:build` or `// +build` line, or a GOOS or GOARCH file-name suffix) is a FAIL
when the hosts' operating systems differ (row F27); nothing is written then.

`redeal` pulls one host (row F41) and writes a new manifest beside the old one that supersedes it, naming it
(row F47): the pulled host's chunks are retired, so a merge no longer requires them, and every site they held,
decided or not, is dealt again over the remaining hosts by weight, each exactly once, in new chunks. The sites the
pulled host had already decided are listed under `returned`.

`launch` asks every active host for its Go version first, by running the --probe argument list with `{host}`
replaced, and refuses before launching anything unless every host reports the same version (row F43). It then runs
the --launch argument list once per host, with `{host}` and `{manifest}` replaced. Both are JSON argument lists,
for example ["run-on-host", "--host", "{host}", "--", "go", "env", "GOVERSION"].

Output: FAIL lines naming the case; every check runs. Exit 0 on success, 1 on any FAIL, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import subprocess
import sys
from fractions import Fraction
from pathlib import Path

from mutate_parity import LINE_RE

MANIFEST_VERSION = 1
DEFAULT_CHUNK = 100
HOST_RE = re.compile(r"^[A-Za-z0-9_.-]+$")
SITE_RE = re.compile(r"^\S+:\d+:\d+$")
VERSION_RE = re.compile(r"\bgo\d+\.\d+(?:\.\d+)?\S*")
PROBE_TIMEOUT_S = 600
GOOS = ("aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux", "nacl",
        "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos")
GOARCH = ("386", "amd64", "arm", "arm64", "loong64", "mips", "mipsle", "mips64", "mips64le", "ppc64", "ppc64le",
          "riscv64", "s390x", "wasm")
SUFFIX_RE = re.compile(r"_(?:(?:%s)(?:_(?:%s))?|(?:%s))(?:_test)?\.go$" % (
    "|".join(GOOS), "|".join(GOARCH), "|".join(GOARCH)))
BUILD_LINE_RE = re.compile(r"^\s*//\s*(?:go:build|\+build)\s")


class Gate:
    """Collects FAIL lines; never stops at the first."""

    def __init__(self) -> None:
        self.fails: list[str] = []

    def fail(self, msg: str) -> None:
        self.fails.append(msg)
        print(f"FAIL {msg}")


class UsageError(Exception):
    """A malformed argument or input file: exit 2."""


def read_list(path: Path) -> list[str]:
    """The site keys (file:line:col) of a -list output, in order."""
    sites: list[str] = []
    for n, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.strip()
        if not line:
            continue
        key = line.split()[0]
        if not SITE_RE.match(key):
            raise UsageError(f"{path}:{n}: {line!r} is not a site line")
        sites.append(key)
    if len(set(sites)) != len(sites):
        raise UsageError(f"{path}: a site is listed twice")
    return sites


def parse_host(text: str) -> tuple[str, int, str]:
    """NAME:WEIGHT:GOOS."""
    parts = text.split(":")
    if len(parts) != 3 or not HOST_RE.match(parts[0]) or not parts[1].isdigit() or int(parts[1]) < 1 \
            or parts[2] not in GOOS:
        raise UsageError(f"--host {text!r}: want NAME:WEIGHT:GOOS, a positive weight and a known GOOS")
    return parts[0], int(parts[1]), parts[2]


def quotas(n: int, weights: list[int]) -> list[int]:
    """Each host's share of n sites by weight: the floor of its exact share, and one more for the hosts with the
    largest remainders until the shares add up to n."""
    total = sum(weights)
    exact = [Fraction(n * w, total) for w in weights]
    out = [int(e) for e in exact]
    by_remainder = sorted(range(len(weights)), key=lambda i: (-(exact[i] - out[i]), i))
    for i in by_remainder[:n - sum(out)]:
        out[i] += 1
    return out


def deal(sites: list[str], hosts: list[str], weights: list[int]) -> dict[str, list[str]]:
    """Deal sites over hosts by weight, interleaved in site order: each site goes to the host furthest behind its
    share so far, among the hosts with room left."""
    quota = quotas(len(sites), weights)
    dealt: dict[str, list[str]] = {h: [] for h in hosts}
    n = len(sites)
    for k, site in enumerate(sites):
        room = [i for i in range(len(hosts)) if len(dealt[hosts[i]]) < quota[i]]
        best = max(room, key=lambda i: (Fraction(quota[i] * (k + 1), n) - len(dealt[hosts[i]]), -i), default=None)
        if best is not None:
            dealt[hosts[best]].append(site)
    return dealt


def constrained(src: Path, file: str) -> str:
    """Why a file may carry a build constraint, as a predicate of the file, or the empty string."""
    if SUFFIX_RE.search(file):
        return "has a GOOS or GOARCH file-name suffix"
    path = src / file
    if not path.is_file():
        return f"is not in --src {src}, so its constraints cannot be read"
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        if line.startswith("package "):
            break
        if BUILD_LINE_RE.match(line):
            return "has a build constraint line"
    return ""


def check_constraints(sites: list[str], goos: set[str], src: Path, gate: Gate) -> None:
    """Row F27: shards on different operating systems cannot mutate a file only some of them build."""
    if len(goos) < 2:
        return
    for file in sorted({s.rsplit(":", 2)[0] for s in sites}):
        why = constrained(src, file)
        if why:
            gate.fail(f"site file {file} {why}, and the shards run on {', '.join(sorted(goos))} (F27)")


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write_chunks(root: Path, host: str, sites: list[str], size: int, prefix: str) -> list[dict]:
    """Write a host's sites as -only-file chunks under root/host; return their manifest entries."""
    (root / host).mkdir(parents=True, exist_ok=True)
    chunks = []
    for i in range(0, len(sites), size):
        stem = f"{host}/{prefix}chunk-{i // size:03d}"
        sites_file = root / f"{stem}.sites"
        if sites_file.exists():
            raise UsageError(f"{sites_file} exists; a plan never overwrites a chunk")
        sites_file.write_text("".join(f"{s}\n" for s in sites[i:i + size]), encoding="utf-8", newline="\n")
        chunks.append({"id": stem, "host": host, "sites": f"{stem}.sites", "log": f"{stem}.log",
                       "report": f"{stem}.json", "status": f"{stem}.status", "count": len(sites[i:i + size]),
                       "sha256": sha256_file(sites_file)})
    return chunks


def manifest_id(manifest: dict) -> str:
    body = {k: v for k, v in manifest.items() if k != "id"}
    return hashlib.sha256(json.dumps(body, sort_keys=True).encode()).hexdigest()


def write_manifest(path: Path, manifest: dict) -> None:
    manifest["id"] = manifest_id(manifest)
    path.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8", newline="\n")


def load_manifest(path: Path) -> dict:
    try:
        manifest = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as err:
        raise UsageError(f"manifest {path}: {err}") from err
    if not isinstance(manifest, dict) or manifest.get("version") != MANIFEST_VERSION \
            or not isinstance(manifest.get("chunks"), list) or not isinstance(manifest.get("hosts"), dict):
        raise UsageError(f"manifest {path}: not a version {MANIFEST_VERSION} manifest")
    return manifest


def chunk_sites(root: Path, chunk: dict) -> list[str]:
    return [s.strip() for s in (root / chunk["sites"]).read_text(encoding="utf-8").splitlines() if s.strip()]


def decided_sites(root: Path, chunks: list[dict]) -> set[str]:
    """The sites whose progress lines the chunks' logs hold: the ones a host has decided."""
    out: set[str] = set()
    for chunk in chunks:
        log = root / chunk["log"]
        if not log.is_file():
            continue
        for raw in log.read_text(encoding="utf-8", errors="replace").splitlines():
            m = LINE_RE.match(raw.rstrip("\r"))
            if m:
                out.add(f"{m['file']}:{m['line']}:{m['col']}")
    return out


def cmd_plan(args: argparse.Namespace, gate: Gate) -> int:
    sites = read_list(args.list)
    hosts = [parse_host(h) for h in args.host]
    names = [h[0] for h in hosts]
    if len(set(names)) != len(names):
        raise UsageError("a --host is named twice")
    if args.chunk_size < 1:
        raise UsageError("--chunk-size must be positive")
    out: Path = args.out
    if (out / "manifest.json").exists():
        raise UsageError(f"{out / 'manifest.json'} exists; plan into a new directory")
    check_constraints(sites, {h[2] for h in hosts}, args.src, gate)
    if gate.fails:
        return 1
    dealt = deal(sites, names, [h[1] for h in hosts])
    out.mkdir(parents=True, exist_ok=True)
    chunks = []
    for name in names:
        chunks += write_chunks(out, name, dealt[name], args.chunk_size, "")
    manifest = {"version": MANIFEST_VERSION, "supersedes": None, "pulled": [], "retired": [], "returned": [],
                "list": {"file": args.list.name, "sha256": sha256_file(args.list), "sites": len(sites)},
                "hosts": {n: {"weight": w, "goos": g} for n, w, g in hosts}, "chunks": chunks,
                "generation": 0}
    write_manifest(out / "manifest.json", manifest)
    for name in names:
        print(f"{name}: {len(dealt[name])} sites in {sum(c['host'] == name for c in chunks)} chunks")
    return 0


def cmd_redeal(args: argparse.Namespace, gate: Gate) -> int:
    old = load_manifest(args.manifest)
    root = args.manifest.resolve().parent
    if args.out.resolve().parent != root:
        raise UsageError(f"--out {args.out} must sit beside {args.manifest}: chunk paths are relative to it")
    if args.out.exists():
        raise UsageError(f"{args.out} exists; a re-deal never overwrites a manifest")
    retired = set(old.get("retired", []))
    pulled_chunks = [c for c in old["chunks"] if c["host"] == args.pull and c["id"] not in retired]
    if args.pull not in old["hosts"] or args.pull in old.get("pulled", []):
        raise UsageError(f"--pull {args.pull}: not an active host of {args.manifest}")
    remaining = [h for h in old["hosts"] if h != args.pull and h not in old.get("pulled", [])]
    if not remaining:
        raise UsageError(f"--pull {args.pull}: no host would remain")
    pool: list[str] = []
    for chunk in pulled_chunks:
        pool += chunk_sites(root, chunk)
    decided = decided_sites(root, pulled_chunks)
    dealt = deal(pool, remaining, [old["hosts"][h]["weight"] for h in remaining])
    generation = int(old.get("generation", 0)) + 1
    # Every old chunk stays named; the pulled host's are retired, which is what frees a merge of them.
    chunks = list(old["chunks"])
    for host in remaining:
        chunks += write_chunks(root, host, dealt[host], args.chunk_size, f"redeal-{generation}-")
    manifest = {**{k: v for k, v in old.items() if k != "id"}, "supersedes": old["id"],
                "pulled": [*old.get("pulled", []), args.pull],
                "retired": sorted(retired | {c["id"] for c in pulled_chunks}),
                "returned": sorted(set(old.get("returned", [])) | (decided & set(pool))),
                "chunks": chunks, "generation": generation}
    write_manifest(args.out, manifest)
    print(f"pulled {args.pull}: {len(pool)} sites re-dealt ({len(decided & set(pool))} it had decided), "
          f"{len(pulled_chunks)} chunks retired; supersedes {old['id']}")
    return 0


def substitute(argv: list[str], **values: str) -> list[str]:
    out = []
    for word in argv:
        for key, value in values.items():
            word = word.replace("{" + key + "}", value)
        out.append(word)
    return out


def argv_json(text: str, name: str) -> list[str]:
    try:
        argv = json.loads(text)
    except ValueError as err:
        raise UsageError(f"{name}: not JSON: {err}") from err
    if not isinstance(argv, list) or not argv or not all(isinstance(w, str) for w in argv):
        raise UsageError(f"{name}: want a non-empty JSON list of strings")
    return argv


def run_argv(argv: list[str]) -> subprocess.CompletedProcess[str]:
    try:
        return subprocess.run(argv, capture_output=True, text=True, check=False, timeout=PROBE_TIMEOUT_S)
    except (OSError, subprocess.TimeoutExpired) as err:
        return subprocess.CompletedProcess(argv, 127, "", f"could not run: {err}")


def cmd_launch(args: argparse.Namespace, gate: Gate) -> int:
    manifest = load_manifest(args.manifest)
    probe = argv_json(args.probe, "--probe")
    launch = argv_json(args.launch, "--launch")
    retired = set(manifest.get("retired", []))
    hosts = [h for h in manifest["hosts"] if any(c["host"] == h and c["id"] not in retired
                                                   for c in manifest["chunks"])]
    versions: dict[str, str] = {}
    for host in hosts:
        proc = run_argv(substitute(probe, host=host))
        found = VERSION_RE.search(proc.stdout) if proc.returncode == 0 else None
        if found is None:
            gate.fail(f"host {host}: the Go version probe gave no version (exit {proc.returncode}: "
                      f"{(proc.stdout + proc.stderr).strip()[-200:]})")
            continue
        versions[host] = found.group(0)
    if len(set(versions.values())) > 1:
        gate.fail("the hosts' Go versions differ, so nothing is launched (F43): "
                  + ", ".join(f"{h} {v}" for h, v in sorted(versions.items())))
    if gate.fails:
        return 1
    for host in hosts:
        proc = run_argv(substitute(launch, host=host, manifest=str(args.manifest)))
        if proc.returncode != 0:
            gate.fail(f"host {host}: the launch exited {proc.returncode}: {(proc.stdout + proc.stderr).strip()[-200:]}")
            continue
        print(f"LAUNCHED {host} ({versions[host]})")
    return 1 if gate.fails else 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("plan", help="deal a site list into weighted shards and chunks")
    p.add_argument("--list", type=Path, required=True)
    p.add_argument("--host", action="append", required=True, help="NAME:WEIGHT:GOOS, once per host")
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--chunk-size", type=int, default=DEFAULT_CHUNK)
    p.add_argument("--src", type=Path, default=Path("."), help="the tree the sites are in (default .)")
    r = sub.add_parser("redeal", help="pull a host and deal its sites over the others")
    r.add_argument("--manifest", type=Path, required=True)
    r.add_argument("--pull", required=True)
    r.add_argument("--out", type=Path, required=True)
    r.add_argument("--chunk-size", type=int, default=DEFAULT_CHUNK)
    la = sub.add_parser("launch", help="check every host's Go version, then launch each host's shard")
    la.add_argument("--manifest", type=Path, required=True)
    la.add_argument("--probe", required=True)
    la.add_argument("--launch", required=True)
    args = ap.parse_args(argv)
    gate = Gate()
    try:
        return {"plan": cmd_plan, "redeal": cmd_redeal, "launch": cmd_launch}[args.cmd](args, gate)
    except (UsageError, OSError) as err:
        print(f"mutate_shard: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
