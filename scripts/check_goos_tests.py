#!/usr/bin/env python3
"""G-mutate: every test that asserts differently by operating system is listed in testdata/goos-gated-tests.txt.

Usage: check_goos_tests.py [--root DIR] [--list FILE]

A sharded G-mutate run kills mutants on macOS, Linux and Windows hosts, and the reference host runs Windows. A test
that skips or relaxes an assertion on one operating system can kill a mutant on one host that the reference host
cannot, so mutate_parity.py re-checks the kills such tests make (row F44 of
docs/decisions/0003-MADR-fast-mutation-runs.md). That needs the list of those tests to be complete, and this gate
keeps it so.

The scan reads every `_test.go` file under --root (directories named `testdata`, `vendor` or starting with `.` are
skipped). A line holds a condition on the operating system when it names `runtime.GOOS`, reads the `GOOS`
environment variable, or names an alias of either, and compares (`==`, `!=`) or branches (`if`, `switch`, `case`).
An alias is a name assigned from such a reference (`goos := runtime.GOOS`, `var hostOS = runtime.GOOS`), followed
through further assignments: inside its function, or across the package's test files when it is declared at package
level. A reference also reaches code through a result and through a parameter (amended 2026-12-27, pass 3): a
function with no parameters whose body returns a reference is a getter, and a call `hostOS()` is a reference; a call
that passes a reference as an argument makes the callee's parameter at that position an alias inside the callee.
Both are followed to a fixed point across the package. Comments are cut off by a scan that respects string, raw
string and rune literals, so a `//` inside a URL string keeps the rest of its line. A call may span lines; a
signature must open its parameter list on the line of `func`.

A test is a top-level `func TestX(` with no receiver; it is gated when its body holds a condition. Every test
function of a file with a build constraint (a `//go:build` or `// +build` line, or a GOOS file-name suffix) is gated
too. The list holds one `<package directory> <TestName>` per line, `/` separators, `#` comments.

FAIL for each gated test the list lacks, for each listed test that is no longer gated or no longer exists, and for
each condition outside a test: in a helper function, in a method (`func (s *S) TestX(` included, which go test does
not run as a test of its own) or at package level. The list names tests, so a condition hidden in a helper would gate
tests the list cannot name; move it into the tests it gates. Exit 0 when the list matches the tree, 1 on any FAIL, 2
on a usage error.
"""
from __future__ import annotations

import argparse
import re
import sys
from collections import defaultdict
from dataclasses import dataclass, field
from pathlib import Path

GOOS_REF = r"\bruntime\.GOOS\b|Getenv\(\s*\"GOOS\"\s*\)"
GOOS_REF_RE = re.compile(GOOS_REF)
CONDITION_RE = re.compile(r"==|!=|^\s*(?:if|switch|case|\}\s*else\s+if)\b")
FUNC_RE = re.compile(r"^func\s+(?:\((?P<recv>[^)]*)\)\s*)?(?P<name>\w+)\s*[\[(]")
# A line at column 0 that ends the function before it: its closing brace, or another top-level declaration.
TOP_LEVEL_RE = re.compile(r"^(?:\}|var\b|const\b|type\b|import\b)")
ASSIGN_RE = re.compile(r"^\s*(?:(?:var|const)\s+)?(?P<lhs>[A-Za-z_]\w*(?:\s*,\s*[A-Za-z_]\w*)*)"
                       r"(?:\s+[\w.\[\]*]+)?\s*(?::=|=)(?!=)\s*(?P<rhs>.+)$")
TEST_RE = re.compile(r"^Test[A-Z_0-9]|^Test$")
BUILD_LINE_RE = re.compile(r"^\s*//\s*(?:go:build|\+build)\s")
SUFFIX_RE = re.compile(r"_(?:aix|android|darwin|dragonfly|freebsd|illumos|ios|js|linux|netbsd|openbsd|plan9|"
                       r"solaris|wasip1|windows)(?:_[a-z0-9]+)?_test\.go$")
RETURN_RE = re.compile(r"\breturn\s+(?P<rhs>.+)")
CALL_RE = re.compile(r"\b(?P<name>[A-Za-z_]\w*)\s*\(")
SKIP_DIRS = {"testdata", "vendor"}


@dataclass
class Scan:
    """One file's test functions, the gated ones, and the conditions found outside any test."""

    tests: set[str] = field(default_factory=set)
    gated: set[str] = field(default_factory=set)
    outside: list[tuple[int, str]] = field(default_factory=list)


@dataclass
class Facts:
    """What a package's test files make a reference to the operating system, beyond runtime.GOOS itself."""

    aliases: set[str] = field(default_factory=set)  # names declared at package level
    getters: set[str] = field(default_factory=set)  # functions without parameters that return a reference
    tainted: dict[str, set[str]] = field(default_factory=dict)  # function name -> parameters a call passes one to

    def snapshot(self) -> tuple:
        return (frozenset(self.aliases), frozenset(self.getters),
                frozenset((k, frozenset(v)) for k, v in self.tainted.items()))


def test_files(root: Path) -> list[Path]:
    out = []
    for path in sorted(root.rglob("*_test.go")):
        rel = path.relative_to(root).parts[:-1]
        if any(part in SKIP_DIRS or part.startswith(".") for part in rel):
            continue
        out.append(path)
    return out


def strip_comments(text: str) -> str:
    """The source with `//` and `/* */` comments removed and the line structure kept.

    String, raw string and rune literals are copied whole, so a `//` inside one (a URL) is not a comment.
    """
    out: list[str] = []
    i, n = 0, len(text)
    while i < n:
        c = text[i]
        if c in "\"'":
            j = i + 1
            while j < n and text[j] != c and text[j] != "\n":
                j += 2 if text[j] == "\\" else 1
            out.append(text[i:j + 1])
            i = j + 1
        elif c == "`":
            j = text.find("`", i + 1)
            j = n - 1 if j < 0 else j
            out.append(text[i:j + 1])
            i = j + 1
        elif text.startswith("//", i):
            j = text.find("\n", i)
            i = n if j < 0 else j
        elif text.startswith("/*", i):
            j = text.find("*/", i + 2)
            j = n - 2 if j < 0 else j
            out.append("\n" * text.count("\n", i, j + 2))
            i = j + 2
        else:
            out.append(c)
            i += 1
    return "".join(out)


def code_lines(path: Path) -> list[str]:
    """The file's lines with comments removed."""
    return strip_comments(path.read_text(encoding="utf-8", errors="replace")).splitlines()


def balanced(lines: list[str], i: int, col: int) -> str:
    """The text between the bracket at lines[i][col] and its match, across lines (or to the end of the file)."""
    depth = 0
    quote = ""
    out: list[str] = []
    for k in range(i, len(lines)):
        line = lines[k]
        j = col if k == i else 0
        while j < len(line):
            c = line[j]
            if quote:
                if c == "\\" and quote != "`":
                    out.append(line[j:j + 2])
                    j += 2
                    continue
                if c == quote:
                    quote = ""
            elif c in "\"'`":
                quote = c
            elif c in "([{":
                depth += 1
                if depth == 1:
                    j += 1
                    continue
            elif c in ")]}":
                depth -= 1
                if depth == 0:
                    return "".join(out)
            out.append(c)
            j += 1
        out.append(" ")
        if quote != "`":
            quote = ""
    return "".join(out)


def split_args(text: str) -> list[str]:
    """The top-level comma-separated parts of an argument or parameter list, stripped; none for an empty list."""
    parts: list[str] = []
    depth = 0
    quote = ""
    cur: list[str] = []
    j = 0
    while j < len(text):
        c = text[j]
        if quote:
            if c == "\\" and quote != "`":
                cur.append(text[j:j + 2])
                j += 2
                continue
            if c == quote:
                quote = ""
        elif c in "\"'`":
            quote = c
        elif c in "([{":
            depth += 1
        elif c in ")]}":
            depth -= 1
        elif c == "," and depth == 0:
            parts.append("".join(cur).strip())
            cur = []
            j += 1
            continue
        cur.append(c)
        j += 1
    parts.append("".join(cur).strip())
    return [p for p in parts if p]


def param_names(params: str) -> list[str]:
    """The parameter names of a signature's list by position; "" for an unnamed one."""
    pieces = split_args(params)
    if not any(re.match(r"[A-Za-z_]\w*\s+\S", p) for p in pieces):
        return [""] * len(pieces)
    return [p.split()[0] for p in pieces]


def ref_re(names: set[str], getters: set[str] | frozenset[str] = frozenset()) -> re.Pattern[str]:
    """A reference to the operating system: runtime.GOOS, the GOOS variable, an alias, or a call of a getter."""
    if not names and not getters:
        return GOOS_REF_RE
    pattern = GOOS_REF
    if names:
        pattern += r"|\b(?:" + "|".join(re.escape(a) for a in sorted(names)) + r")\b"
    if getters:
        pattern += r"|\b(?:" + "|".join(re.escape(g) for g in sorted(getters)) + r")\(\s*\)"
    return re.compile(pattern)


def new_aliases(code: str, ref: re.Pattern[str]) -> set[str]:
    """The names an assignment line binds to a reference to the operating system."""
    m = ASSIGN_RE.match(code)
    if not m or not ref.search(m["rhs"]):
        return set()
    return {name.strip() for name in m["lhs"].split(",")} - {"_"}


def top_level_lines(lines: list[str]) -> list[str]:
    """The lines outside every function body."""
    out: list[str] = []
    inside = False
    for code in lines:
        if FUNC_RE.match(code):
            inside = True
            continue
        if inside:
            if not TOP_LEVEL_RE.match(code):
                continue
            inside = False
            if code.startswith("}"):
                continue
        out.append(code)
    return out


def walk(lines: list[str], facts: Facts):
    """Yield (index, code, function, is_test, ref) per line, `function` being "" at package level.

    `ref` matches a reference with the function's own aliases (assigned before the line, and its tainted
    parameters) and the package's facts. A line's own assignment enters the aliases after it is yielded.
    """
    current = ""
    plain = ""
    is_test = False
    local: set[str] = set()
    for i, code in enumerate(lines):
        f = FUNC_RE.match(code)
        if f:
            plain = f["name"]
            current = plain if not f["recv"] else f"({f['recv'].split()[-1]}).{plain}"
            is_test = not f["recv"] and bool(TEST_RE.match(plain))
            local = set()
            # The rest of the line is scanned: a one-line function's body sits on it.
        elif current and TOP_LEVEL_RE.match(code):
            current, plain, is_test, local = "", "", False, set()
            if code.startswith("}"):
                continue
        params = facts.tainted.get(plain, set()) if current else set()
        ref = ref_re(facts.aliases | local | params, facts.getters)
        yield i, code, current, is_test, ref
        if current:
            local |= new_aliases(code, ref)


def signatures(all_lines: list[list[str]]) -> dict[str, list[tuple[bool, list[str]]]]:
    """Each declared function's name -> (has a receiver, parameter names) per declaration."""
    sigs: dict[str, list[tuple[bool, list[str]]]] = defaultdict(list)
    for lines in all_lines:
        for i, code in enumerate(lines):
            f = FUNC_RE.match(code)
            if not f:
                continue
            col = f.end() - 1
            if code[col] == "[":  # generic: skip the type parameter list
                depth = 0
                for col in range(col, len(code)):
                    depth += code[col] == "["
                    depth -= code[col] == "]"
                    if depth == 0:
                        break
                col = code.find("(", col)
            if col < 0:
                continue
            sigs[f["name"]].append((bool(f["recv"]), param_names(balanced(lines, i, col))))
    return sigs


def package_facts(files: list[Path]) -> Facts:
    """The aliases, getters and tainted parameters of the package's test files, followed to a fixed point."""
    all_lines = [code_lines(path) for path in files]
    sigs = signatures(all_lines)
    facts = Facts()
    while True:
        before = facts.snapshot()
        ref = ref_re(facts.aliases, facts.getters)
        for lines in all_lines:
            for code in top_level_lines(lines):
                facts.aliases |= new_aliases(code, ref)
        for lines in all_lines:
            for i, code, func, _, line_ref in walk(lines, facts):
                ret = RETURN_RE.search(code)
                if ret and line_ref.search(ret["rhs"]) and any(
                        not has_recv and not names for has_recv, names in sigs.get(func, ())):
                    facts.getters.add(func)
                for call in CALL_RE.finditer(code):
                    for _, names in sigs.get(call["name"], ()):
                        args = split_args(balanced(lines, i, call.end() - 1))
                        for pos, arg in enumerate(args):
                            if pos < len(names) and names[pos] and line_ref.search(arg):
                                facts.tainted.setdefault(call["name"], set()).add(names[pos])
        if facts.snapshot() == before:
            return facts


def scan_file(path: Path, facts: Facts | None = None) -> Scan:
    """The file's test functions, the ones gated on the operating system, and each condition outside a test."""
    facts = facts or Facts()
    scan = Scan()
    whole = bool(SUFFIX_RE.search(path.name))
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        if line.startswith("package "):
            break
        if BUILD_LINE_RE.match(line):
            whole = True
    for i, code, current, is_test, ref in walk(code_lines(path), facts):
        if is_test and FUNC_RE.match(code):
            scan.tests.add(current)
        if not (ref.search(code) and CONDITION_RE.search(code)):
            continue
        if is_test:
            scan.gated.add(current)
        else:
            scan.outside.append((i + 1, current))
    if whole:
        scan.gated |= scan.tests
    return scan


def read_list(path: Path) -> dict[tuple[str, str], int]:
    entries: dict[tuple[str, str], int] = {}
    for n, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        if len(parts) != 2:
            raise ValueError(f"{path}:{n}: want '<package directory> <TestName>', got {raw!r}")
        entries[(parts[0], parts[1])] = n
    return entries


def main(argv: list[str] | None = None) -> int:
    here = Path(__file__).resolve().parent.parent
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--root", type=Path, default=here)
    ap.add_argument("--list", type=Path)
    args = ap.parse_args(argv)
    list_path = args.list or args.root / "testdata" / "goos-gated-tests.txt"
    try:
        listed = read_list(list_path)
    except (OSError, ValueError) as err:
        print(f"check_goos_tests: {err}", file=sys.stderr)
        return 2
    fails = 0
    found: set[tuple[str, str]] = set()
    existing: set[tuple[str, str]] = set()
    by_pkg: dict[str, list[Path]] = defaultdict(list)
    for path in test_files(args.root):
        by_pkg[path.parent.relative_to(args.root).as_posix() or "."].append(path)
    for pkg, files in sorted(by_pkg.items()):
        facts = package_facts(files)
        for path in files:
            rel = path.relative_to(args.root).as_posix()
            scan = scan_file(path, facts)
            existing |= {(pkg, t) for t in scan.tests}
            for n, where in scan.outside:
                what = f"function {where}" if where else "a package-level declaration"
                print(f"FAIL {rel}:{n}: {what} has an operating-system condition outside a test; the list names "
                      f"tests, so move the condition into the tests it gates (F44)")
                fails += 1
            for name in sorted(scan.gated):
                found.add((pkg, name))
                if (pkg, name) not in listed:
                    print(f"FAIL {rel}: {name} has an operating-system condition and is not in {list_path.name} "
                          f"(F44)")
                    fails += 1
    for (pkg, name), n in sorted(listed.items(), key=lambda entry: entry[1]):
        if (pkg, name) not in found:
            why = "has no operating-system condition" if (pkg, name) in existing else "is not a test in the tree"
            print(f"FAIL {list_path.name}:{n}: {pkg} {name} {why}; remove the entry (F44)")
            fails += 1
    print(f"check_goos_tests: {len(found)} gated tests, {len(listed)} listed, {fails} FAIL")
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
