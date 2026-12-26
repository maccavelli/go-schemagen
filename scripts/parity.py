#!/usr/bin/env python3
"""G-parity: regenerate an adopter's scratch clone through go-schemagen and require byte-identical output.

Usage: parity.py acp --clone DIR [--go GO] [--sources FILE] [--generator EXE]

For `acp`, the clone is acp-go-sdk2 at the commit testdata/sources.json records. The script:

* runs the S38 version gate: `go env GOVERSION` under GOTOOLCHAIN=local must be go1.27.5;
* requires the clone to be a git work tree whose HEAD is the commit the sources file (default
  testdata/sources.json; `--sources` names another, for the script's own tests) records for the profile's
  source repository;
* builds internal/parity/cmd/paritygen (the ACP plug-in over the split engine) into a temporary directory,
  or runs the prebuilt `--generator`;
* records every file of the clone (bytes, by relative `/` path, `.git` left out), removes the profile's
  generated files, runs `paritygen -schema schema -out .` in the clone, and records them again, so a
  generator that writes nothing leaves them removed and fails;
* compares the two inventories and the bytes of every file, so an added, removed or changed file fails
  whatever git's line-ending rules would report; when the clone is a git work tree it also requires
  `git status --porcelain --untracked-files=all` to be empty;
* fails on any carriage return in a generated file of the profile.

Every difference is one FAIL line naming the file (row S22: a difference stops the phase), and the run goes on.
Exit 0 when the output is identical, 1 on any FAIL, 2 on a usage error.
Decision: docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, rows S22 and S38; phase P2 of its PLAN
(the commit and written-output checks: its review fix pass of 2026-12-26, ruling 4).
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from check_module import GO_VERSION, running_go  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
SOURCES = REPO / "testdata" / "sources.json"

# The files each profile's generator writes, relative to the clone, with `/` separators.
PROFILES = {
    "acp": {
        "source": "acp-go-sdk2",
        "command": "./internal/parity/cmd/paritygen",
        "args": ["-schema", "schema", "-out", "."],
        "generated": [
            "agent_gen.go",
            "client_gen.go",
            "constants_gen.go",
            "helpers_gen.go",
            "schema_gen_test.go",
            "types_gen.go",
            "unstable/unstable_gen.go",
        ],
    },
}


class Gate:
    """Collects FAIL lines; every check runs."""

    def __init__(self) -> None:
        self.failures = 0

    def fail(self, name: str, why: str) -> None:
        self.failures += 1
        print(f"FAIL {name}: {why}", flush=True)


def snapshot(root: Path) -> dict[str, str]:
    """SHA-256 of every file under root, keyed by its relative `/` path; `.git` is left out."""
    out: dict[str, str] = {}
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = sorted(d for d in dirnames if d != ".git")
        for name in sorted(filenames):
            path = Path(dirpath) / name
            rel = path.relative_to(root).as_posix()
            out[rel] = hashlib.sha256(path.read_bytes()).hexdigest()
    return out


def compare(gate: Gate, before: dict[str, str], after: dict[str, str]) -> int:
    """One FAIL line per added, removed or changed file; return the number of files compared."""
    for rel in sorted(before.keys() - after.keys()):
        gate.fail(f"inventory {rel}", "removed by the run")
    for rel in sorted(after.keys() - before.keys()):
        gate.fail(f"inventory {rel}", "added by the run")
    for rel in sorted(before.keys() & after.keys()):
        if before[rel] != after[rel]:
            gate.fail(f"bytes {rel}", "changed by the run")
    return len(before.keys() & after.keys())


def check_carriage_returns(gate: Gate, clone: Path, generated: list[str]) -> None:
    for rel in generated:
        path = clone / rel
        if not path.is_file():
            gate.fail(f"generated {rel}", "missing after the run")
            continue
        if b"\r" in path.read_bytes():
            gate.fail(f"line endings {rel}", "holds a carriage return; generated files are LF (S38)")


def git_status(gate: Gate, clone: Path) -> None:
    if not (clone / ".git").exists():
        return
    proc = subprocess.run(["git", "-C", str(clone), "status", "--porcelain", "--untracked-files=all"],
                          capture_output=True, text=True, check=False)
    if proc.returncode != 0:
        gate.fail("git status", proc.stderr.strip() or f"exit {proc.returncode}")
        return
    for line in proc.stdout.splitlines():
        gate.fail("git status", line)


def check_commit(gate: Gate, clone: Path, sources: Path, name: str) -> None:
    """FAIL unless clone is a git work tree whose HEAD is the commit sources records for name."""
    try:
        record = json.loads(sources.read_text(encoding="utf-8"))
    except (OSError, ValueError) as err:
        gate.fail("source commit", f"{sources}: {err}")
        return
    want = next((s.get("commit") for s in record.get("sources", []) if s.get("name") == name), None)
    if not want:
        gate.fail("source commit", f"{sources} records no commit for {name}")
        return
    if not (clone / ".git").exists():
        gate.fail("source commit", f"the clone is not a git work tree, so its commit cannot be checked against {want}")
        return
    proc = subprocess.run(["git", "-C", str(clone), "rev-parse", "HEAD"], capture_output=True, text=True, check=False)
    if proc.returncode != 0:
        gate.fail("source commit", proc.stderr.strip() or f"git rev-parse exited {proc.returncode}")
        return
    got = proc.stdout.strip()
    if got != want:
        gate.fail("source commit", f"the clone is at {got}; {sources.name} records {want} for {name}")


def remove_generated(clone: Path, generated: list[str]) -> None:
    """Remove the profile's generated files from clone, so the run must write each one again."""
    for rel in generated:
        path = clone / rel
        if path.is_file():
            path.unlink()


def build(gate: Gate, go: str, command: str, out_dir: Path) -> Path | None:
    exe = out_dir / ("paritygen.exe" if os.name == "nt" else "paritygen")
    env = {**os.environ, "GOTOOLCHAIN": "local"}
    proc = subprocess.run([go, "build", "-o", str(exe), command], cwd=REPO, capture_output=True, text=True,
                          env=env, check=False)
    if proc.returncode != 0:
        gate.fail("build", proc.stderr.strip() or f"go build exited {proc.returncode}")
        return None
    return exe


def run(profile: str, clone: Path, go: str, sources: Path = SOURCES, generator: Path | None = None) -> int:
    spec = PROFILES[profile]
    gate = Gate()
    version, why = running_go(go)
    if version != f"go{GO_VERSION}":
        gate.fail("running Go (S38 version gate)", why or f"want go{GO_VERSION} under GOTOOLCHAIN=local, the running Go is {version}")
        return 1
    if not clone.is_dir():
        print(f"parity: --clone {clone} is not a directory", file=sys.stderr)
        return 2
    check_commit(gate, clone, sources, spec["source"])
    with tempfile.TemporaryDirectory(prefix="parity-") as tmp:
        exe = generator if generator is not None else build(gate, go, spec["command"], Path(tmp))
        if exe is None:
            return 1
        before = snapshot(clone)
        remove_generated(clone, spec["generated"])
        proc = subprocess.run([str(exe), *spec["args"]], cwd=clone, capture_output=True, text=True,
                              env={**os.environ, "GOTOOLCHAIN": "local"}, check=False)
        sys.stderr.write(proc.stderr)
        if proc.returncode != 0:
            gate.fail("generate", f"exited {proc.returncode}")
        after = snapshot(clone)
    compared = compare(gate, before, after)
    check_carriage_returns(gate, clone, spec["generated"])
    git_status(gate, clone)
    if gate.failures:
        print(f"parity {profile}: {gate.failures} difference(s)")
        return 1
    print(f"parity {profile}: {compared} files compared, identical; {len(spec['generated'])} generated files LF")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("profile", choices=sorted(PROFILES))
    parser.add_argument("--clone", required=True, type=Path, help="the adopter's scratch clone")
    parser.add_argument("--go", default="go", help="the go command (default: go on PATH)")
    parser.add_argument("--sources", type=Path, default=SOURCES,
                        help="the record of source commits (default: testdata/sources.json)")
    parser.add_argument("--generator", type=Path, help="a prebuilt generator to run instead of building paritygen")
    args = parser.parse_args(argv)
    generator = args.generator.resolve() if args.generator else None
    return run(args.profile, args.clone.resolve(), args.go, args.sources.resolve(), generator)


if __name__ == "__main__":
    sys.exit(main())
