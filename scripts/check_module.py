#!/usr/bin/env python3
"""G-mod: the module's go.mod, the toolchain version gate, and the licence files.

Usage: check_module.py [--root DIR] [--go GO]

Checks, each reported as one FAIL line, every check run:

* go.mod names the module github.com/maccavelli/go-schemagen (row S15) and says `go 1.27.5` (row S10);
* go.mod has no `toolchain` line, since `go mod tidy` deletes one equal to the go line (row S38 as amended);
* the running Go, `go env GOVERSION` under GOTOOLCHAIN=local, is go1.27.5: the version gate (row S38);
* the root go.mod has no `require` and no `replace` (row S18);
* bench/go.mod, once it exists, requires only github.com/google/jsonschema-go v0.4.3 and this module, which it
  replaces with `..`, and nothing else (row S18 and the 2026-12-22 benchmark-module amendment);
* LICENSE is the Apache License 2.0, and NOTICE has an entry for each source repository (row S42).

Exit 0 when every check passes, 1 when any fails, 2 on a usage error.
Decision: docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md; phase P1 of its PLAN.
"""
from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

MODULE = "github.com/maccavelli/go-schemagen"
GO_VERSION = "1.27.5"
BENCH_REQUIRES = {"github.com/google/jsonschema-go": "v0.4.3", MODULE: None}  # None: any version
BENCH_REPLACE_TARGET = ".."
NOTICE_SOURCES = ("acp-go-sdk2", "go-mcp-lib", "go-llmprovider-sdk")
LICENSE_MARKERS = ("Apache License", "Version 2.0, January 2004")


@dataclass
class GoMod:
    """The directives of a go.mod file that the gate reads."""

    module: str | None = None
    go: str | None = None
    toolchain: list[str] = field(default_factory=list)
    requires: list[tuple[str, str]] = field(default_factory=list)
    replaces: list[tuple[str, str]] = field(default_factory=list)


TOKEN = re.compile(r'//[^\n]*|"(?:[^"\\\n]|\\.)*"|`[^`]*`|[()]|(?:(?!//)[^ \t\r\n()])+')


def tokenize(line: str) -> list[str]:
    """Split a go.mod line as Go's own reader does: on a space, tab or carriage return only (not on other
    Unicode white space), with `(` and `)` as tokens of their own, and `//` starting a comment even in the
    middle of a word. A `toolchain<TAB>go1.28.0` or `require(` line splits the same way."""
    tokens: list[str] = []
    for token in TOKEN.findall(line):
        if token.startswith("//"):
            break
        tokens.append(token)
    return tokens


def unquote(token: str) -> str:
    if len(token) >= 2 and token[0] == token[-1] and token[0] in '"`':
        return token[1:-1]
    return token


def parse_go_mod(text: str) -> GoMod:
    """Read module, go, toolchain, require and replace directives, single-line or in blocks."""
    mod = GoMod()
    block: str | None = None
    for raw in text.split("\n"):  # only \n ends a line, as in Go; splitlines() also splits on U+2028 and others
        tokens = tokenize(raw)
        if not tokens:
            continue
        if block:
            if tokens[0] == ")":
                block = None
            else:
                add_directive(mod, block, tokens)
            continue
        verb, rest = tokens[0], tokens[1:]
        if rest and rest[0] == "(":
            block = verb
            rest = rest[1:]
            if rest and rest[-1] == ")":
                block, rest = None, rest[:-1]
            if rest:
                add_directive(mod, verb, rest)
        else:
            add_directive(mod, verb, rest)
    return mod


def add_directive(mod: GoMod, verb: str, rest: list[str]) -> None:
    args = [unquote(t) for t in rest]
    if verb == "module":
        mod.module = args[0] if args else ""
    elif verb == "go":
        mod.go = args[0] if args else ""
    elif verb == "toolchain":
        mod.toolchain.append(args[0] if args else "")
    elif verb == "require":
        mod.requires.append((args[0] if args else "", args[1] if len(args) > 1 else ""))
    elif verb == "replace":
        arrow = args.index("=>") if "=>" in args else len(args)
        mod.replaces.append((args[0] if arrow else "", " ".join(args[arrow + 1:])))


class Gate:
    def __init__(self) -> None:
        self.failures = 0
        self.passed = 0

    def check(self, ok: bool, what: str, why: str) -> None:
        if ok:
            self.passed += 1
        else:
            self.failures += 1
            print(f"FAIL {what}: {why}")


def read_go_mod(gate: Gate, path: Path, label: str) -> GoMod | None:
    if not path.is_file():
        gate.check(False, label, f"{label} is missing")
        return None
    return parse_go_mod(path.read_text(encoding="utf-8"))


def check_root(gate: Gate, root: Path) -> None:
    mod = read_go_mod(gate, root / "go.mod", "go.mod")
    if mod is None:
        return
    gate.check(mod.module == MODULE, "go.mod module path (S15)", f"want {MODULE}, have {mod.module}")
    gate.check(mod.go == GO_VERSION, "go.mod go line (S10)", f"want go {GO_VERSION}, have go {mod.go}")
    gate.check(not mod.toolchain, "go.mod toolchain line (S38)",
               f"go.mod must have no toolchain line, has {', '.join(mod.toolchain)}")
    gate.check(not mod.requires, "go.mod require (S18)",
               "the root module requires nothing, it requires " + ", ".join(f"{p} {v}" for p, v in mod.requires))
    gate.check(not mod.replaces, "go.mod replace (S18)",
               "the root module replaces nothing, it replaces " + ", ".join(p for p, _ in mod.replaces))


def check_bench(gate: Gate, root: Path) -> None:
    path = root / "bench" / "go.mod"
    if not path.exists():
        return
    mod = read_go_mod(gate, path, "bench/go.mod")
    if mod is None:
        return
    gate.check(not mod.toolchain, "bench/go.mod toolchain line (S38)",
               f"bench/go.mod must have no toolchain line, has {', '.join(mod.toolchain)}")
    seen = {p for p, _ in mod.requires}
    for p, v in mod.requires:
        if p not in BENCH_REQUIRES:
            gate.check(False, "bench/go.mod require (S18)", f"{p} {v} is not one of the ruled requirements")
            continue
        want = BENCH_REQUIRES[p]
        gate.check(want is None or v == want, "bench/go.mod require (S18)", f"{p} must be {want}, is {v}")
    for p in BENCH_REQUIRES:
        gate.check(p in seen, "bench/go.mod require (S18)", f"bench/go.mod does not require {p}")
    for old, new in mod.replaces:
        gate.check(old == MODULE and new == BENCH_REPLACE_TARGET, "bench/go.mod replace (S18)",
                   f"only `{MODULE} => {BENCH_REPLACE_TARGET}` is allowed, found `{old} => {new}`")
    gate.check(any(old == MODULE for old, _ in mod.replaces), "bench/go.mod replace (S18)",
               f"bench/go.mod must replace {MODULE} with {BENCH_REPLACE_TARGET}")


def running_go(go: str) -> tuple[str | None, str]:
    """`go env GOVERSION` under GOTOOLCHAIN=local, or None and the reason."""
    env = {**os.environ, "GOTOOLCHAIN": "local"}
    try:
        proc = subprocess.run([go, "env", "GOVERSION"], capture_output=True, text=True, env=env, check=False,
                              timeout=120)
    except OSError as exc:
        return None, f"cannot run {go}: {exc.strerror or exc}"
    except subprocess.TimeoutExpired:
        return None, f"{go} env GOVERSION timed out"
    if proc.returncode != 0:
        return None, f"{go} env GOVERSION exited {proc.returncode}: {proc.stderr.strip()}"
    return proc.stdout.strip(), ""


def check_toolchain(gate: Gate, go: str) -> None:
    version, why = running_go(go)
    if version is None:
        gate.check(False, "running Go (S38 version gate)", why)
        return
    gate.check(version == f"go{GO_VERSION}", "running Go (S38 version gate)",
               f"want go{GO_VERSION} under GOTOOLCHAIN=local, the running Go is {version}")


def check_licence(gate: Gate, root: Path) -> None:
    licence = root / "LICENSE"
    if not licence.is_file():
        gate.check(False, "LICENSE (S42)", "LICENSE is missing")
    else:
        text = licence.read_text(encoding="utf-8", errors="replace")
        gate.check(all(m in text for m in LICENSE_MARKERS), "LICENSE (S42)",
                   "LICENSE is not the Apache License, Version 2.0")
    notice = root / "NOTICE"
    if not notice.is_file():
        gate.check(False, "NOTICE (S42)", "NOTICE is missing")
        return
    text = notice.read_text(encoding="utf-8", errors="replace")
    for name in NOTICE_SOURCES:
        entry = re.compile(rf"^- {re.escape(name)} \(", re.MULTILINE)
        gate.check(bool(entry.search(text)), "NOTICE entry (S42)",
                   f"NOTICE has no entry line starting `- {name} (`")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n", 1)[0])
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent,
                        help="module root (default: this repository)")
    parser.add_argument("--go", default=os.environ.get("GO", "go"), help="the go command to ask (default: $GO or go)")
    args = parser.parse_args(argv)
    if not args.root.is_dir():
        print(f"check_module: {args.root} is not a directory", file=sys.stderr)
        return 2
    gate = Gate()
    check_root(gate, args.root)
    check_bench(gate, args.root)
    check_toolchain(gate, args.go)
    check_licence(gate, args.root)
    if gate.failures:
        print(f"check_module: {gate.failures} failed, {gate.passed} passed")
        return 1
    print(f"check_module: {gate.passed} checks passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
