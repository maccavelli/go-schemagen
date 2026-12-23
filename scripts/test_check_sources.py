#!/usr/bin/env python3
"""Tests for scripts/check_sources.py (G-sources): row S23.

Each case builds scratch source clones in a temporary directory and a manifest naming their commits.
"""
from __future__ import annotations

import json
import re
import tempfile
import unittest
from pathlib import Path

from testsupport import REPO, commit_all, fail_lines, init_repo, run_script, write_files

PLAN = REPO / "docs" / "decisions" / "0001-PLAN-shared-go-stdlib-schema-generator.md"


class CheckSourcesTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.base = Path(self._tmp.name)
        self.root = self.base / "src"
        self.commits = {
            "alpha": init_repo(self.root / "alpha", {"a.txt": "a\n"}),
            "beta": init_repo(self.root / "beta", {"b.txt": "b\n"}),
        }
        self.manifest = self.base / "sources.json"
        self.write_manifest(self.commits)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def write_manifest(self, commits: dict[str, str]) -> None:
        data = {"sources": [{"name": name, "commit": sha} for name, sha in commits.items()]}
        self.manifest.write_text(json.dumps(data), encoding="utf-8")

    def gate(self, *extra: str):
        return run_script("check_sources.py", "--root", str(self.root), "--manifest", str(self.manifest), *extra)

    def assert_fails(self, *needles: str) -> list[str]:
        proc = self.gate()
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        for needle in needles:
            self.assertTrue(any(needle in line for line in fails), f"no FAIL line with {needle!r}: {fails}")
        return fails

    def test_clean_clones_at_recorded_commits_pass(self) -> None:
        proc = self.gate()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [])

    def test_modified_tracked_file_fails(self) -> None:
        write_files(self.root / "alpha", {"a.txt": "changed\n"})
        self.assert_fails("alpha", "dirty")

    def test_untracked_file_fails(self) -> None:
        write_files(self.root / "beta", {"new.txt": "x\n"})
        self.assert_fails("beta", "dirty")

    def test_other_commit_fails(self) -> None:
        write_files(self.root / "alpha", {"a.txt": "next\n"})
        commit_all(self.root / "alpha")
        self.assert_fails("alpha", self.commits["alpha"][:12])

    def test_missing_clone_fails(self) -> None:
        self.write_manifest({**self.commits, "gamma": "0" * 40})
        self.assert_fails("gamma", "missing")

    def test_every_failure_reported(self) -> None:
        write_files(self.root / "alpha", {"a.txt": "changed\n"})
        write_files(self.root / "beta", {"new.txt": "x\n"})
        fails = self.assert_fails("alpha", "beta")
        self.assertGreaterEqual(len(fails), 2)

    def test_manifest_entry_missing_name_or_commit_is_a_fail_line(self) -> None:
        """A malformed entry is a FAIL line naming it, and the entries after it are still checked."""
        data = {"sources": [{"name": "alpha"}, {"commit": "0" * 40},
                            {"name": "beta", "commit": self.commits["beta"]}, "oops"]}
        self.manifest.write_text(json.dumps(data), encoding="utf-8")
        proc = self.gate()
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        for index in (0, 1, 3):
            self.assertTrue(any(f"manifest entry {index}" in f for f in fails), fails)
        self.assertIn("ok   beta", proc.stdout)

    def test_root_is_required(self) -> None:
        proc = run_script("check_sources.py", "--manifest", str(self.manifest))
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)

    def test_committed_manifest_matches_p0_record(self) -> None:
        """testdata/sources.json is the PLAN's P0 "Source commits" table, row for row."""
        text = PLAN.read_text(encoding="utf-8")
        section = text.split("**Source commits (row S23).**", 1)[1].split("**Step 2", 1)[0]
        recorded = dict(re.findall(r"^\| ([a-z0-9-]+) \| `([0-9a-f]{40})` \|", section, re.MULTILINE))
        self.assertEqual(len(recorded), 6, recorded)
        manifest = json.loads((REPO / "testdata" / "sources.json").read_text(encoding="utf-8"))
        self.assertEqual({s["name"]: s["commit"] for s in manifest["sources"]}, recorded)


if __name__ == "__main__":
    unittest.main()
