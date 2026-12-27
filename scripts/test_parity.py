"""Tests of scripts/parity.py (rows S22 and S38 of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md).

The clone each case regenerates is a git repository made from the SDK test data,
internal/parity/acp/testdata/sdk, which holds acp-go-sdk2's schema, hand-written runtime
and generated files at the P0 commit.
"""
from __future__ import annotations

import json
import shutil
import tempfile
import unittest
from pathlib import Path

import parity
from testsupport import REPO, commit_all, fail_lines, git, make_stub_go, remove_tree, run_script

SDK = REPO / "internal" / "parity" / "acp" / "testdata" / "sdk"


def make_clone(root: Path) -> Path:
    """A git repository holding the SDK test data, committed, under root."""
    clone = root / "acp-go-sdk2"
    shutil.copytree(SDK, clone)
    git(clone, "init", "--quiet", "-b", "main")
    commit_all(clone)
    return clone


class ParityRunTest(unittest.TestCase):
    """Runs of the script against a clone; each builds and runs paritygen."""

    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory(prefix="test-parity-")
        self.addCleanup(self.tmp.cleanup)
        self.clone = make_clone(Path(self.tmp.name))
        self.sources = Path(self.tmp.name) / "sources.json"
        self.record(git(self.clone, "rev-parse", "HEAD").strip())

    def record(self, commit: str) -> None:
        """Write the sources file the runs read, recording commit for acp-go-sdk2."""
        self.sources.write_text(json.dumps({"sources": [{"name": "acp-go-sdk2", "commit": commit}]}), encoding="utf-8")

    def run_parity(self, *extra: str):
        return run_script("parity.py", "acp", "--clone", str(self.clone), "--sources", str(self.sources), *extra)

    def test_clone_at_another_commit_fails(self) -> None:
        recorded = git(self.clone, "rev-parse", "HEAD").strip()
        (self.clone / "NOTE").write_text("moved\n", encoding="utf-8")
        commit_all(self.clone)
        moved = git(self.clone, "rev-parse", "HEAD").strip()
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn(f"FAIL source commit: the clone is at {moved}; sources.json records {recorded} for acp-go-sdk2",
                      fail_lines(proc.stdout))

    def test_clone_that_is_not_a_work_tree_fails(self) -> None:
        remove_tree(self.clone / ".git")
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertTrue(any(line.startswith("FAIL source commit: the clone is not a git work tree")
                            for line in fail_lines(proc.stdout)), proc.stdout)

    def test_generator_that_writes_nothing_fails(self) -> None:
        noop = make_stub_go("noop")
        proc = self.run_parity("--generator", noop)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        lines = fail_lines(proc.stdout)
        for rel in parity.PROFILES["acp"]["generated"]:
            self.assertIn(f"FAIL inventory {rel}: removed by the run", lines)
            self.assertIn(f"FAIL generated {rel}: missing after the run", lines)

    def test_identical_clone_passes(self) -> None:
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("identical", proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [])

    def test_changed_byte_fails_naming_the_file(self) -> None:
        path = self.clone / "types_gen.go"
        data = path.read_bytes()
        path.write_bytes(data.replace(b"package acp", b"package acp ", 1))
        commit_all(self.clone)
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL bytes types_gen.go: changed by the run", fail_lines(proc.stdout))

    def test_crlf_generated_file_fails(self) -> None:
        path = self.clone / "constants_gen.go"
        path.write_bytes(path.read_bytes().replace(b"\n", b"\r\n"))
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL bytes constants_gen.go: changed by the run", fail_lines(proc.stdout))

    def test_missing_generated_file_fails(self) -> None:
        (self.clone / "unstable" / "unstable_gen.go").unlink()
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL inventory unstable/unstable_gen.go: added by the run", fail_lines(proc.stdout))

    def test_every_difference_is_listed(self) -> None:
        for name in ("agent_gen.go", "client_gen.go"):
            path = self.clone / name
            path.write_bytes(path.read_bytes() + b"// stray\n")
        proc = self.run_parity()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        lines = fail_lines(proc.stdout)
        self.assertIn("FAIL bytes agent_gen.go: changed by the run", lines)
        self.assertIn("FAIL bytes client_gen.go: changed by the run", lines)

    def test_other_go_version_fails_before_running(self) -> None:
        stub = make_stub_go("go1.27.4")
        proc = self.run_parity("--go", stub)
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(len(fail_lines(proc.stdout)), 1, proc.stdout)
        self.assertIn("FAIL running Go (S38 version gate)", proc.stdout)
        self.assertIn("go1.27.4", proc.stdout)


class ParityUnitTest(unittest.TestCase):
    """The checks parity.py runs after the generator, on files it writes itself."""

    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory(prefix="test-parity-unit-")
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)

    def test_carriage_return_in_a_generated_file_is_a_fail_line(self) -> None:
        (self.root / "a_gen.go").write_bytes(b"package a\r\n")
        (self.root / "b_gen.go").write_bytes(b"package b\n")
        gate = parity.Gate()
        parity.check_carriage_returns(gate, self.root, ["a_gen.go", "b_gen.go", "c_gen.go"])
        self.assertEqual(gate.failures, 2)

    def test_compare_lists_added_removed_and_changed(self) -> None:
        gate = parity.Gate()
        compared = parity.compare(gate, {"a": "1", "b": "2", "c": "3"}, {"a": "1", "b": "9", "d": "4"})
        self.assertEqual(compared, 2)
        self.assertEqual(gate.failures, 3)


if __name__ == "__main__":
    unittest.main()
