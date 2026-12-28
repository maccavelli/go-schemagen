#!/usr/bin/env python3
"""Run one Go benchmark by row S43's method and print its median, spread and iteration total.

Usage: bench_runs.py --mode warm|cold --bench NAME --package DIR [--repo DIR] [--runs 11] [--max-spread 10] [--go go]

Row S43 of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md fixes the method: a set is 11 runs, the
first is discarded as a warm-up, and the result is the median of the other 10. The spread of those 10, (maximum
minus minimum) over the median, must be at most 10%; a set over it is noisy, and the caller reruns it once. A
second noisy set is unmeasurable, never a pass. Row B9 of
docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md needs a same-host, same-method E1 and E2
baseline before any loader or importer change, with the cold-process and warm in-process numbers kept apart, and
phase EH5 of its PLAN compares against it. This runner takes both sets.

Modes:
  warm   one `go test -bench -count=11` process: the benchmark's 11 runs share one process, one heap and one
         warmed cache, as the in-process E1 and E2 numbers do.
  cold   the test binary compiled once with `go test -c`, then run as 11 separate processes at
         -test.benchtime=1x, each started in the package directory: every run pays the cold start.

--bench is the benchmark's name, matched exactly (`^Name$`). --package is the package directory under --repo
(default the current directory). Nothing runs through a shell: every command is an argument list.

Output is one `key=value` line per fact, for the set and then each metric the benchmark reports (ns/op, B/op,
allocs/op and any custom metric): `<unit> median=<v> min=<v> max=<v> spread=<p>%`. `iterations` is the sum of the
iterations of all 11 runs, the first included, the figure row B12 counts (a set of E1 on the probe host ran 31).
Only ns/op's spread gates, because S43's noise rule is about time; the other spreads are printed for the record.

Exit 0 when the set is measured within the spread limit, 1 when ns/op's spread is over it (one FAIL line), 2 on a
usage error, a failing `go test`, or a number of runs other than expected (one FAIL line).
"""
from __future__ import annotations

import argparse
import os
import re
import statistics
import subprocess
import sys
import tempfile
from dataclasses import dataclass
from typing import Callable

GATE_UNIT = "ns/op"
LINE_RE = re.compile(r"^(?P<name>Benchmark\S*?)(?:-\d+)?\s+(?P<n>\d+)\s+(?P<rest>.+)$")
NAME_RE = re.compile(r"^(?P<name>Benchmark\S*?)(?:-\d+)?(?:\s|$)")
TAIL_RE = re.compile(r"^(?P<n>\d+)\s+(?P<rest>.*\bns/op\b.*)$")
PAIR_RE =re.compile(r"(?P<value>[-+0-9.eE]+)\s+(?P<unit>\S+)")

Runner = Callable[[list[str], "str | None"], "tuple[int, str]"]


@dataclass
class Run:
    """One benchmark result line: its iteration count and each metric it reports."""

    iterations: int
    metrics: dict[str, float]


def subprocess_runner(args: list[str], cwd: str | None) -> tuple[int, str]:
    """Run args with no shell, in cwd, and return its exit status and its stdout and stderr together."""
    proc = subprocess.run(args, cwd=cwd, capture_output=True, text=True, check=False)
    return proc.returncode, proc.stdout + proc.stderr


def _run_of(iterations: str, rest: str) -> Run:
    return Run(int(iterations), {pm.group("unit"): float(pm.group("value")) for pm in PAIR_RE.finditer(rest)})


def parse_runs(text: str, bench: str) -> list[Run]:
    """Return the results of the benchmark named bench (a `-N` GOMAXPROCS suffix is ignored).

    A benchmark that logs to stderr while it runs has its result line split: `go test` prints the name, then the
    log lines, then the numbers on a line of their own. A name line without numbers is held until the numbers
    arrive, and dropped if another result, a `---` line or the verdict comes first.
    """
    runs: list[Run] = []
    pending = False
    for raw in text.splitlines():
        line = raw.strip()
        m = LINE_RE.match(line)
        if m and m.group("name") == bench and GATE_UNIT in m.group("rest"):
            runs.append(_run_of(m.group("n"), m.group("rest")))
            pending = False
        elif (nm := NAME_RE.match(line)) and nm.group("name") == bench:
            pending = True
        elif line.startswith(("Benchmark", "---", "PASS", "FAIL", "ok")):
            pending = False
        elif pending:
            tail = TAIL_RE.match(line)
            if tail:
                runs.append(_run_of(tail.group("n"), tail.group("rest")))
                pending = False
    return runs


def median(values: list[float]) -> float:
    """Return the median of values; the mean of the two middle ones when their number is even."""
    return statistics.median(values)


def spread_percent(values: list[float]) -> float:
    """Return (maximum minus minimum) over the median of values, in percent; 0 when the median is 0."""
    mid = median(values)
    if mid == 0:
        return 0.0
    return (max(values) - min(values)) / mid * 100.0


def go_test_args(go: str, bench: str, package: str, runs: int) -> list[str]:
    return [go, "test", "-run=^$", f"-bench=^{bench}$", "-benchmem", f"-count={runs}", "./" + package]


def cold_run_args(binary: str, bench: str) -> list[str]:
    return [binary, "-test.run=^$", f"-test.bench=^{bench}$", "-test.benchmem", "-test.benchtime=1x", "-test.count=1"]


def collect_warm(args: argparse.Namespace, runner: Runner) -> tuple[list[Run] | None, str]:
    code, out = runner(go_test_args(args.go, args.bench, args.package, args.runs), args.repo)
    if code != 0:
        return None, f"go test exited {code}"
    return parse_runs(out, args.bench), ""


def collect_cold(args: argparse.Namespace, runner: Runner) -> tuple[list[Run] | None, str]:
    pkg_dir = os.path.normpath(os.path.join(args.repo, args.package))
    with tempfile.TemporaryDirectory(prefix="bench-runs-") as tmp:
        binary = os.path.join(tmp, "bench.test" + (".exe" if os.name == "nt" else ""))
        code, _ = runner([args.go, "test", "-c", "-o", binary, "./" + args.package], args.repo)
        if code != 0:
            return None, f"go test -c exited {code}"
        runs: list[Run] = []
        for i in range(args.runs):
            code, out = runner(cold_run_args(binary, args.bench), pkg_dir)
            if code != 0:
                return None, f"run {i + 1} exited {code}"
            runs.extend(parse_runs(out, args.bench))
    return runs, ""


def report(args: argparse.Namespace, runs: list[Run]) -> int:
    kept = runs[1:]
    print(f"bench={args.bench} mode={args.mode} runs={len(runs)} kept={len(kept)} "
          f"iterations={sum(r.iterations for r in runs)}")
    units = sorted({u for r in kept for u in r.metrics}, key=lambda u: (u != GATE_UNIT, u))
    spreads: dict[str, float] = {}
    for unit in units:
        values = [r.metrics[unit] for r in kept if unit in r.metrics]
        spreads[unit] = spread_percent(values)
        print(f"{unit} median={median(values):.12g} min={min(values):.12g} max={max(values):.12g} spread={spreads[unit]:.1f}%")
    gate = spreads.get(GATE_UNIT)
    if gate is None:
        print(f"FAIL {args.bench} {args.mode}: no {GATE_UNIT} in the results")
        return 2
    if gate > args.max_spread:
        print(f"FAIL {args.bench} {args.mode}: {GATE_UNIT} spread {gate:.1f}% is over {args.max_spread:.1f}%")
        return 1
    return 0


def main(argv: list[str] | None = None, runner: Runner = subprocess_runner) -> int:
    parser = argparse.ArgumentParser(description="Run one Go benchmark by row S43's method.")
    parser.add_argument("--mode", choices=("warm", "cold"), required=True)
    parser.add_argument("--bench", required=True, help="benchmark name, matched exactly")
    parser.add_argument("--package", required=True, help="package directory under --repo")
    parser.add_argument("--repo", default=".", help="module root the go command runs in")
    parser.add_argument("--runs", type=int, default=11, help="runs in a set; the first is discarded")
    parser.add_argument("--max-spread", type=float, default=10.0, help="percent; ns/op spread above it fails")
    parser.add_argument("--go", default="go", help="the go command")
    args = parser.parse_args(argv)
    if args.runs < 2:
        print("FAIL usage: --runs must be at least 2 (one warm-up and one kept run)")
        return 2
    collect = collect_warm if args.mode == "warm" else collect_cold
    runs, problem = collect(args, runner)
    if runs is None:
        print(f"FAIL {args.bench} {args.mode}: {problem}")
        return 2
    if len(runs) != args.runs:
        print(f"FAIL {args.bench} {args.mode}: expected {args.runs} runs, parsed {len(runs)}")
        return 2
    return report(args, runs)


if __name__ == "__main__":
    sys.exit(main())
