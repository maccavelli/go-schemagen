"""Tests of scripts/bench_runs.py (row B9 of docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).

The runner is driven through its injectable command runner, so no case starts a Go toolchain: a fake runner
returns canned benchmark output, and the cases assert the median, the spread, the iteration total, the discarded
first run, the exit status and the FAIL line. The last group runs the parser on lines a real `go test -bench`
prints. Every case is a subTest, so one failure is reported and the next case still runs.
"""
from __future__ import annotations

import io
import json
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import bench_runs  # noqa: E402  (the path is set above)


def line(iterations: int, ns: float, b_op: int = 1000, allocs: int = 10, extra: str = "") -> str:
    return f"BenchmarkE1-10\t{iterations}\t{ns} ns/op\t{b_op} B/op\t{allocs} allocs/op{extra}\n"


class FakeRunner:
    """Replaces the subprocess call: returns canned stdout per call and records each argument list."""

    def __init__(self, outputs: list[str], returncode: int = 0) -> None:
        self.outputs = list(outputs)
        self.returncode = returncode
        self.calls: list[tuple[list[str], str | None]] = []

    def __call__(self, args: list[str], cwd: str | None) -> tuple[int, str]:
        self.calls.append((list(args), cwd))
        if not self.outputs:
            return self.returncode, ""
        return self.returncode, self.outputs.pop(0)


def run_main(argv: list[str], runner: FakeRunner) -> tuple[int, str]:
    out = io.StringIO()
    with redirect_stdout(out):
        code = bench_runs.main(argv, runner=runner)
    return code, out.getvalue()


def warm_output(first: float, rest: list[float], iterations: list[int] | None = None) -> str:
    times = [first, *rest]
    counts = iterations or [1] + [3] * (len(times) - 1)
    return "goos: darwin\n" + "".join(line(n, t) for n, t in zip(counts, times)) + "PASS\n"


class ParseTests(unittest.TestCase):
    def test_parse_line(self) -> None:
        cases = {
            "all three metrics": (line(3, 412.5), {"ns/op": 412.5, "B/op": 1000.0, "allocs/op": 10.0}, 3),
            "custom metric": (line(1, 9.0, extra="\t2030000 ns/def"),
                              {"ns/op": 9.0, "B/op": 1000.0, "allocs/op": 10.0, "ns/def": 2030000.0}, 1),
        }
        for name, (text, want, iterations) in cases.items():
            with self.subTest(name):
                got = bench_runs.parse_runs(text, "BenchmarkE1")
                self.assertEqual(len(got), 1, f"FAIL {name}: runs parsed {got}")
                self.assertEqual(got[0].metrics, want, f"FAIL {name}")
                self.assertEqual(got[0].iterations, iterations, f"FAIL {name}")

    def test_other_benchmark_ignored(self) -> None:
        text = "BenchmarkOther-10\t5\t1.0 ns/op\n" + line(2, 7.0)
        got = bench_runs.parse_runs(text, "BenchmarkE1")
        self.assertEqual([r.iterations for r in got], [2], "FAIL other benchmark's line was kept")

    def test_result_split_by_stderr_lines(self) -> None:
        # The generator logs to stderr while the benchmark runs, so `go test` prints the name, the log lines, then
        # the numbers on a line of their own (seen on the real E1 run, 2026-12-28).
        log = "generate: unstable: a value was skipped\n"
        text = ("BenchmarkE1-10    \t       1\t1016590500 ns/op\t470046336 B/op\t 6282524 allocs/op\n"
                "BenchmarkE1-10    \t" + log + log + "       3\t 408986222 ns/op\t239254592 B/op\t 3319417 allocs/op\nPASS\n")
        got = bench_runs.parse_runs(text, "BenchmarkE1")
        self.assertEqual([r.iterations for r in got], [1, 3], f"FAIL split result lost: {got}")
        self.assertEqual(got[1].metrics["ns/op"], 408986222.0, "FAIL split result's numbers")

    def test_name_without_result_is_dropped(self) -> None:
        text = "BenchmarkE1-10    \tlog line\n--- FAIL: BenchmarkE1\n"
        self.assertEqual(bench_runs.parse_runs(text, "BenchmarkE1"), [], "FAIL a name with no numbers made a run")

    def test_median_even_and_odd(self) -> None:
        self.assertEqual(bench_runs.median([3.0, 1.0, 2.0]), 2.0, "FAIL odd median")
        self.assertEqual(bench_runs.median([4.0, 1.0, 2.0, 3.0]), 2.5, "FAIL even median")

    def test_spread_is_range_over_median(self) -> None:
        got = bench_runs.spread_percent([90.0, 100.0, 110.0])
        self.assertAlmostEqual(got, 20.0, msg="FAIL spread of 90..110 around 100 is 20 percent")
        self.assertEqual(bench_runs.spread_percent([0.0, 0.0]), 0.0, "FAIL zero median must not divide")


class RunTests(unittest.TestCase):
    def test_warm_discards_first_and_takes_median(self) -> None:
        # The first run is a 10x outlier; only the other ten count.
        runner = FakeRunner([warm_output(1000.0, [100, 101, 102, 103, 104, 105, 106, 107, 108, 109])])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 0, f"FAIL warm exit {code}:\n{out}")
        self.assertIn("ns/op median=104.5", out, "FAIL median not of the last ten")
        self.assertIn("iterations=31", out, "FAIL iteration total must count all 11 runs")
        self.assertIn("kept=10", out, "FAIL kept count")
        self.assertEqual(len(runner.calls), 1, "FAIL warm is one process")
        args = runner.calls[0][0]
        for want in ("-count=11", "-benchmem", "-run=^$", "-bench=^BenchmarkE1$"):
            self.assertIn(want, args, f"FAIL warm argument {want} missing from {args}")

    def test_spread_over_limit_fails_with_a_fail_line(self) -> None:
        noisy = [100, 100, 100, 100, 100, 100, 100, 100, 100, 130]
        runner = FakeRunner([warm_output(100.0, noisy)])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 1, f"FAIL noisy set exit {code}:\n{out}")
        self.assertRegex(out, r"FAIL BenchmarkE1 warm: ns/op spread 30\.0% is over 10\.0%", "FAIL fail line")

    def test_spread_exactly_at_limit_passes(self) -> None:
        runner = FakeRunner([warm_output(100.0, [95, 100, 100, 100, 100, 100, 100, 100, 100, 105])])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 0, f"FAIL a 10.0 percent spread is within the limit:\n{out}")

    def test_wrong_run_count_is_a_failure(self) -> None:
        runner = FakeRunner([warm_output(1.0, [1.0, 1.0])])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 2, f"FAIL 3 runs of 11 must fail:\n{out}")
        self.assertIn("FAIL BenchmarkE1 warm: expected 11 runs, parsed 3", out, "FAIL message")

    def test_tool_failure_is_exit_2(self) -> None:
        runner = FakeRunner(["boom\n"], returncode=1)
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 2, f"FAIL a failing go test exits 2:\n{out}")
        self.assertIn("FAIL BenchmarkE1 warm: go test exited 1", out, "FAIL message")

    def test_cold_compiles_once_and_runs_eleven_processes(self) -> None:
        outs = ["", *[line(1, 500.0 + i) for i in range(11)]]
        runner = FakeRunner(outs)
        code, out = run_main(["--mode", "cold", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 0, f"FAIL cold exit {code}:\n{out}")
        self.assertEqual(len(runner.calls), 12, "FAIL cold is one compile and eleven runs")
        self.assertEqual(runner.calls[0][0][:3], ["go", "test", "-c"], "FAIL first call compiles")
        for call in runner.calls[1:]:
            self.assertIn("-test.benchtime=1x", call[0], "FAIL cold run is one iteration")
            self.assertEqual(call[1], "pkg", "FAIL cold run starts in the package directory")
        self.assertIn("iterations=11", out, "FAIL cold total is 11")
        self.assertIn("ns/op median=505.5", out, "FAIL median of 501..510 (first, 500, discarded)")

    def test_median_min_max_print_full_precision(self) -> None:
        # EH0 step 10: runner precision is %.12g, so a median near a threshold is not rounded to six digits.
        rest = [396850123.5] * 9 + [396850125.5]
        runner = FakeRunner([warm_output(400000000.0, rest)])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 0, f"FAIL exit {code}:\n{out}")
        self.assertIn("ns/op median=396850123.5 min=396850123.5 max=396850125.5 ", out,
                      f"FAIL median, min and max must print all digits:\n{out}")

    def test_extra_metric_is_reported(self) -> None:
        text = "".join(line(1, 1000.0 + i, extra="\t2000 ns/def") for i in range(11))
        runner = FakeRunner([text])
        code, out = run_main(["--mode", "warm", "--bench", "BenchmarkE1", "--package", "pkg"], runner)
        self.assertEqual(code, 0, f"FAIL exit {code}:\n{out}")
        self.assertIn("ns/def median=2000", out, "FAIL custom metric missing")


NS_BOUND = 436_535_000
B_BOUND = 263_062_374
E1 = "BenchmarkRegenerateACP"


def e1_output(ns: float, b_op: int | None, *, without_b_op: tuple[int, ...] = ()) -> str:
    """Eleven E1 result lines at ns and b_op; the runs numbered in without_b_op (0 is the warm-up) lack B/op."""
    out = []
    for i in range(11):
        memory = "" if b_op is None or i in without_b_op else f"\t{b_op} B/op"
        out.append(f"{E1}-10\t3\t{ns} ns/op{memory}\t10 allocs/op\n")
    return "".join(out) + "PASS\n"


class BoundTests(unittest.TestCase):
    """The committed bounds of a benchmark's median ns/op and B/op (row B21 and E1's time bound)."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name)

    def config(self, content: object) -> str:
        path = self.dir / "bounds.json"
        path.write_text(content if isinstance(content, str) else json.dumps(content), encoding="utf-8")
        return str(path)

    def run_e1(self, output: str, config: str | None, mode: str = "warm") -> tuple[int, str, FakeRunner]:
        outputs = [output] if mode == "warm" else ["", *output.splitlines(keepends=True)[:11]]
        runner = FakeRunner(outputs)
        argv = ["--mode", mode, "--bench", E1, "--package", "pkg"]
        if config is not None:
            argv += ["--config", config]
        code, out = run_main(argv, runner)
        return code, out, runner

    def bounds(self) -> str:
        return self.config({E1: {"warm": {"ns/op": NS_BOUND, "B/op": B_BOUND}}})

    def test_bounds(self) -> None:
        time_line = f"FAIL {E1} warm: ns/op median {NS_BOUND + 1} is over the bound {NS_BOUND}"
        bytes_line = f"FAIL {E1} warm: B/op median {B_BOUND + 1} is over the bound {B_BOUND}"
        missing = f"FAIL {E1} warm: B/op is missing from {{}} of 10 kept runs; the bound {B_BOUND} is not checked"
        cases = {
            "under both": (e1_output(NS_BOUND - 1, B_BOUND - 1), 0, []),
            "exactly at both": (e1_output(NS_BOUND, B_BOUND), 0, []),
            "over time": (e1_output(NS_BOUND + 1, B_BOUND), 1, [time_line]),
            "over bytes": (e1_output(NS_BOUND, B_BOUND + 1), 1, [bytes_line]),
            "over both": (e1_output(NS_BOUND + 1, B_BOUND + 1), 1, [time_line, bytes_line]),
            "no B/op at all": (e1_output(NS_BOUND, None), 2, [missing.format(10)]),
            "no B/op in one kept run": (e1_output(NS_BOUND, B_BOUND, without_b_op=(5,)), 2, [missing.format(1)]),
            "no B/op in the warm-up only": (e1_output(NS_BOUND, B_BOUND, without_b_op=(0,)), 0, []),
            "over time and no B/op": (e1_output(NS_BOUND + 1, None), 2, [time_line, missing.format(10)]),
        }
        for name, (output, want_code, want_lines) in cases.items():
            with self.subTest(name):
                code, out, _ = self.run_e1(output, self.bounds())
                self.assertEqual(code, want_code, f"FAIL {name}: exit {code}:\n{out}")
                fails = [ln for ln in out.splitlines() if ln.startswith("FAIL")]
                self.assertEqual(fails, want_lines, f"FAIL {name}:\n{out}")

    def test_the_bounds_in_force_are_printed(self) -> None:
        _, out, _ = self.run_e1(e1_output(1.0, 1), self.bounds())
        self.assertIn(f"bounds ns/op<={NS_BOUND} B/op<={B_BOUND}\n", out, f"FAIL bounds line:\n{out}")

    def test_noisy_and_over_reports_both(self) -> None:
        lines = e1_output(NS_BOUND + 1, B_BOUND).splitlines(keepends=True)
        lines[5] = lines[5].replace(f"{NS_BOUND + 1} ns/op", f"{NS_BOUND * 2} ns/op")
        code, out, _ = self.run_e1("".join(lines), self.bounds())
        self.assertEqual(code, 1, f"FAIL exit {code}:\n{out}")
        self.assertIn("ns/op spread", out, "FAIL spread line missing")
        self.assertIn("is over the bound", out, "FAIL bound line missing")

    def test_no_entry_is_said_and_not_bounded(self) -> None:
        other = {"BenchmarkOther": {"warm": {"ns/op": 1}}}
        cases = {"another benchmark's entry": (other, "warm"), "a warm entry, run cold": (None, "cold")}
        for name, (content, mode) in cases.items():
            with self.subTest(name):
                config = self.config(content) if content else self.bounds()
                code, out, _ = self.run_e1(e1_output(NS_BOUND * 2, B_BOUND * 2), config, mode)
                self.assertEqual(code, 0, f"FAIL {name}: exit {code}:\n{out}")
                self.assertIn(f"bounds none for {E1} {mode}\n", out, f"FAIL {name}:\n{out}")

    def test_unusable_config_fails_before_any_run(self) -> None:
        cases = {
            "not JSON": "{",
            "not an object": [1],
            "a benchmark that is no object": {E1: 5},
            "an unknown mode": {E1: {"wram": {"ns/op": 1}}},
            "a mode with no bound": {E1: {"warm": {}}},
            "a text bound": {E1: {"warm": {"ns/op": "1"}}},
            "a true bound": {E1: {"warm": {"ns/op": True}}},
            "a zero bound": {E1: {"warm": {"ns/op": 0}}},
            "an infinite bound": '{"%s": {"warm": {"ns/op": Infinity}}}' % E1,
        }
        paths = {name: None for name in cases}
        for name in [*paths, "no such file"]:
            with self.subTest(name):
                config = self.config(cases[name]) if name in cases else str(self.dir / "absent.json")
                code, out, runner = self.run_e1(e1_output(1.0, 1), config)
                self.assertEqual(code, 2, f"FAIL {name}: exit {code}:\n{out}")
                self.assertTrue(out.startswith("FAIL config "), f"FAIL {name}:\n{out}")
                self.assertEqual(runner.calls, [], f"FAIL {name}: the benchmark ran")

    def test_committed_bounds_are_the_default(self) -> None:
        path = Path(bench_runs.__file__).with_name("bench_bounds.json")
        self.assertEqual(json.loads(path.read_text(encoding="utf-8")),
                         {E1: {"warm": {"ns/op": NS_BOUND, "B/op": B_BOUND}}}, "FAIL committed bounds")
        code, out, _ = self.run_e1(e1_output(NS_BOUND + 1, B_BOUND + 1), None)
        self.assertEqual(code, 1, f"FAIL exit {code}:\n{out}")
        self.assertEqual(out.count("is over the bound"), 2, f"FAIL both default bounds:\n{out}")


if __name__ == "__main__":
    unittest.main()
