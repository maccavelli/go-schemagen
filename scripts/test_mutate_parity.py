"""Tests of scripts/mutate_parity.py (row S48 of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md).

Each case writes a lift tree and a split tree of small Go files, and one mutate log for each, then runs the
gate over them.
"""
from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path

from testsupport import fail_lines, run_script, write_files

LIFT_SRC = {
    "model/protocol.go": (
        "package model\n"
        "\n"
        "func (m *Model) gate(r *rules) error {\n"
        "\tif r.helpers[name] != nil {\n"
        "\t\treturn nil\n"
        "\t}\n"
        "\tif err := check(); err != nil {\n"
        "\t\treturn err\n"
        "\t}\n"
        "\tif err := check(); err != nil {\n"
        "\t\treturn err\n"
        "\t}\n"
        "\treturn nil\n"
        "}\n"
        "\n"
        "func emitThing(x int) bool {\n"
        "\treturn x == load.Limit\n"
        "}\n"
        "\n"
        "func gone(a, b string) bool {\n"
        "\treturn a == b\n"
        "}\n"
    ),
}

SPLIT_SRC = {
    "internal/parity/acp/acpmodel/gates.go": (
        "package acpmodel\n"
        "\n"
        "// The function moved, with its receiver type's name kept, and its line\n"
        "// numbers shifted.\n"
        "func (m *Model) gate(r *rules) error {\n"
        "\tif r.Helpers[name] != nil {\n"
        "\t\treturn nil\n"
        "\t}\n"
        "\tif err := check(); err != nil {\n"
        "\t\treturn err\n"
        "\t}\n"
        "\tif err := check(); err != nil {\n"
        "\t\treturn err\n"
        "\t}\n"
        "\treturn nil\n"
        "}\n"
    ),
    "emit/thing.go": (
        "package emit\n"
        "\n"
        "func Thing(x int) bool {\n"
        "\treturn x == load.Limit\n"
        "}\n"
        "\n"
        "func added(a int) bool {\n"
        "\treturn a != 0\n"
        "}\n"
    ),
}

# Each row: lift site, operator, original, replacement; and the split site it maps to, or None.
SITES = [
    ("model/protocol.go:4:23", "eq-neq", "!=", "==", "internal/parity/acp/acpmodel/gates.go:6:23"),
    ("model/protocol.go:7:30", "eq-neq", "!=", "==", "internal/parity/acp/acpmodel/gates.go:9:30"),
    ("model/protocol.go:10:30", "eq-neq", "!=", "==", "internal/parity/acp/acpmodel/gates.go:12:30"),
    ("model/protocol.go:17:11", "eq-neq", "==", "!=", "emit/thing.go:4:11"),
    ("model/protocol.go:21:11", "eq-neq", "==", "!=", None),
]
SPLIT_ONLY = [("emit/thing.go:8:11", "eq-neq", "!=", "==")]

# A method line as internal/mutate writes it (row F16 of 0003-MADR-fast-mutation-runs.md).
METHOD = ("mutate: method select={select} last= j=4 timeout=20m floor=2m skip=^TestGeneratedFilesUpToDate$ "
          "tree=" + "a" * 64 + " goos=linux go=go1.27.5")


def log_text(rows: list[tuple[str, str, str, str, str]], *, closed: bool = True, method: str | None = None) -> str:
    """A mutate log: the method line when given, one progress line per (site, op, orig, repl, outcome), then the
    closing line."""
    n = len(rows)
    lines = [method] if method is not None else []
    lines += [f"[{i}/{n}] {site} {op} {orig} -> {repl}: {outcome} (1.0s)"
              for i, (site, op, orig, repl, outcome) in enumerate(rows, 1)]
    if closed:
        lines.append(f"mutate: {n} of {n} sites run; report r.json")
    return "\n".join(lines) + "\n"


class MutateParityTest(unittest.TestCase):
    """Runs of the gate over two small trees."""

    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory(prefix="test-mutate-parity-")
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.lift_src = self.root / "lift"
        self.split_src = self.root / "split"
        write_files(self.lift_src, LIFT_SRC)
        write_files(self.split_src, SPLIT_SRC)

    def run_gate(self, lift_outcomes: dict[str, str] | None = None, split_outcomes: dict[str, str] | None = None,
                 *, allow: dict | None = None, lift_closed: bool = True, crlf: bool = False,
                 lift_method: str | None = None, fail_sites: Path | None = None):
        lift_outcomes = lift_outcomes or {}
        split_outcomes = split_outcomes or {}
        lift_rows = [(s, op, o, r, lift_outcomes.get(s, "killed")) for s, op, o, r, _ in SITES]
        split_rows = [(t, op, o, r, split_outcomes.get(t, "killed")) for _, op, o, r, t in SITES if t]
        split_rows += [(s, op, o, r, split_outcomes.get(s, "killed")) for s, op, o, r in SPLIT_ONLY]
        lift_log = self.root / "lift.log"
        split_log = self.root / "split.log"
        text = log_text(lift_rows, closed=lift_closed, method=lift_method)
        lift_log.write_bytes((text.replace("\n", "\r\n") if crlf else text).encode())
        split_log.write_text(log_text(split_rows, method=METHOD.format(select="closure")), encoding="utf-8")
        args = ["--lift-log", str(lift_log), "--lift-src", str(self.lift_src),
                "--split-log", str(split_log), "--split-src", str(self.split_src)]
        if fail_sites is not None:
            args += ["--fail-sites", str(fail_sites)]
        if allow is not None:
            path = self.root / "allow.json"
            path.write_text(json.dumps(allow), encoding="utf-8")
            args += ["--allow", str(path)]
        return run_script("mutate_parity.py", *args)

    ALLOW_GONE = {"allow": [{"site": "model/protocol.go:21:11", "reason": "the comparison was removed"}]}

    def test_every_lift_kill_kept_passes(self) -> None:
        proc = self.run_gate(allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [])
        self.assertIn("4 lift kills kept, 1 allowed; 1 split mutants of new code; 0 FAIL", proc.stdout)

    def test_crlf_log_parses(self) -> None:
        proc = self.run_gate(allow=self.ALLOW_GONE, crlf=True)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_lift_kill_the_split_survives_fails_naming_both_sites(self) -> None:
        proc = self.run_gate({}, {"internal/parity/acp/acpmodel/gates.go:12:30": "survived"}, allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL lift kills model/protocol.go:10:30 eq-neq != -> ==; split survived at "
            "internal/parity/acp/acpmodel/gates.go:12:30 eq-neq != -> =="])

    def test_timeout_or_invalid_in_the_split_is_not_a_kill(self) -> None:
        proc = self.run_gate({}, {"emit/thing.go:4:11": "timeout",
                                  "internal/parity/acp/acpmodel/gates.go:6:23": "invalid"}, allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(len(fail_lines(proc.stdout)), 2, proc.stdout)

    def test_unmapped_lift_kill_fails_without_an_allow_entry(self) -> None:
        proc = self.run_gate()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL unmapped lift kill model/protocol.go:21:11 eq-neq == -> !=: no split mutant on that line"])

    def test_lift_survivor_needs_nothing_of_the_split(self) -> None:
        proc = self.run_gate({"model/protocol.go:21:11": "survived"},
                             {}, allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 0, proc.stdout)
        proc = self.run_gate({"model/protocol.go:4:23": "survived"},
                             {"internal/parity/acp/acpmodel/gates.go:6:23": "survived"}, allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 0, proc.stdout)

    def test_stale_allow_entry_fails(self) -> None:
        allow = {"allow": self.ALLOW_GONE["allow"] + [{"site": "model/protocol.go:4:23", "reason": "mapped"}]}
        proc = self.run_gate(allow=allow)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL allow entry model/protocol.go:4:23: names no unmapped lift mutant"])

    def test_allow_entry_without_reason_fails(self) -> None:
        proc = self.run_gate(allow={"allow": [{"site": "model/protocol.go:21:11", "reason": " "}]})
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("needs a site and a reason", proc.stdout)

    def test_explicit_map_must_be_the_same_change(self) -> None:
        allow = {"map": [{"lift": "model/protocol.go:21:11", "split": "emit/thing.go:8:11", "reason": "x"}]}
        proc = self.run_gate(allow=allow)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn(
            "FAIL map entry model/protocol.go:21:11 -> emit/thing.go:8:11: eq-neq == -> != is not eq-neq != -> ==",
            fail_lines(proc.stdout))

    def test_explicit_map_gates_the_pair(self) -> None:
        # A rewritten line paired by hand: the split's outcome there decides, as for any other pair.
        allow = {"map": [{"lift": "model/protocol.go:21:11", "split": "emit/thing.go:4:11", "reason": "x"}]}
        proc = self.run_gate({"model/protocol.go:17:11": "survived"}, {"emit/thing.go:4:11": "survived"},
                             allow=allow)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL lift kills model/protocol.go:21:11 eq-neq == -> !=; split survived at emit/thing.go:4:11 "
            "eq-neq == -> !="])

    def test_explicit_map_naming_a_site_twice_fails(self) -> None:
        allow = {"map": [{"lift": "model/protocol.go:21:11", "split": "emit/thing.go:4:11", "reason": "x"},
                         {"lift": "model/protocol.go:17:11", "split": "emit/thing.go:4:11", "reason": "y"}]}
        proc = self.run_gate(allow=allow)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL map entry model/protocol.go:17:11 -> emit/thing.go:4:11: a site is named twice",
                      fail_lines(proc.stdout))

    def test_incomplete_log_fails(self) -> None:
        proc = self.run_gate(allow=self.ALLOW_GONE, lift_closed=False)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("did not finish", proc.stdout)

    def test_missing_source_file_fails(self) -> None:
        (self.split_src / "emit" / "thing.go").unlink()
        proc = self.run_gate(allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL split source emit/thing.go: not in", proc.stdout)

    def test_lift_log_with_select_closure_fails(self) -> None:
        # Row F20: the reference side runs the whole module for every mutant.
        proc = self.run_gate(allow=self.ALLOW_GONE, lift_method=METHOD.format(select="closure"))
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(len(fail_lines(proc.stdout)), 1, proc.stdout)
        self.assertIn("method select=closure; a reference run uses select=module (F20)", proc.stdout)

    def test_lift_log_with_select_module_or_no_method_line_passes(self) -> None:
        proc = self.run_gate(allow=self.ALLOW_GONE, lift_method=METHOD.format(select="module"))
        self.assertEqual(proc.returncode, 0, proc.stdout)
        proc = self.run_gate(allow=self.ALLOW_GONE)
        self.assertEqual(proc.returncode, 0, proc.stdout)

    def test_malformed_lift_method_line_fails(self) -> None:
        proc = self.run_gate(allow=self.ALLOW_GONE, lift_method="mutate: method select=module skip=\"^Test")
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("malformed method line", proc.stdout)

    def test_fail_sites_lists_every_failing_split_site_including_timeouts(self) -> None:
        # Row F24: every FAIL with a split site is re-run with the reference method, timeouts included.
        out = self.root / "fail-sites.txt"
        proc = self.run_gate({}, {"internal/parity/acp/acpmodel/gates.go:12:30": "survived",
                                  "emit/thing.go:4:11": "timeout",
                                  "internal/parity/acp/acpmodel/gates.go:6:23": "invalid"},
                             allow=self.ALLOW_GONE, fail_sites=out)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(out.read_text(encoding="utf-8").splitlines(), [
            "emit/thing.go:4:11",
            "internal/parity/acp/acpmodel/gates.go:12:30",
            "internal/parity/acp/acpmodel/gates.go:6:23",
        ])

    def test_fail_sites_is_empty_when_every_kill_is_kept(self) -> None:
        out = self.root / "fail-sites.txt"
        proc = self.run_gate(allow=self.ALLOW_GONE, fail_sites=out)
        self.assertEqual(proc.returncode, 0, proc.stdout)
        self.assertEqual(out.read_text(encoding="utf-8"), "")

    def test_missing_log_is_a_usage_error(self) -> None:
        proc = run_script("mutate_parity.py", "--lift-log", str(self.root / "none.log"), "--lift-src",
                          str(self.lift_src), "--split-log", str(self.root / "none.log"), "--split-src",
                          str(self.split_src))
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
