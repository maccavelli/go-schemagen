"""Tests of scripts/bench_runs.py (row B9 of docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).

The runner is driven through its injectable command runner, so no case starts a Go toolchain: a fake runner
returns canned benchmark output, and the cases assert the median, the spread, the iteration total, the discarded
first run, the exit status and the FAIL line. The last group runs the parser on lines a real `go test -bench`
prints. Every case is a subTest, so one failure is reported and the next case still runs.
"""
from __future__ import annotations

import io
import sys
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


if __name__ == "__main__":
    unittest.main()
