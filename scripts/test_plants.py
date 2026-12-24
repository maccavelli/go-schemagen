#!/usr/bin/env python3
"""Tests for scripts/plants.py (G-plants): a plant is applied to a scratch copy, never the work tree,
and a plant that nothing catches, or a stale plant, is a FAIL line.
"""
from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path

from testsupport import REPO, fail_lines, git, init_repo, run_script, write_files

CHECK = """import os, sys
from pathlib import Path
problems = []
value = Path("value.txt")
if not value.exists():
    problems.append("bad value: missing")
elif value.read_text() != "good\\n":
    problems.append("bad value: " + value.read_text().strip())
if Path("extra.txt").exists():
    problems.append("extra present")
flag_dir = os.environ.get("FLAG_DIR")
if flag_dir and Path(flag_dir, "flag").exists():
    problems.append("flag seen")
for p in problems:
    print(p)
sys.exit(1 if problems else 0)
"""


def plant(pid: str, **fields: object) -> dict[str, object]:
    base: dict[str, object] = {"id": pid, "phase": "PX", "row": "T1", "command": ["{python}", "check.py"]}
    base.update(fields)
    return base


class PlantsTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.base = Path(self._tmp.name)
        self.repo = self.base / "repo"
        init_repo(self.repo, {"check.py": CHECK, "value.txt": "good\n", "other.txt": "inert\n",
                              "twice.txt": "x and x\n"})
        self.plants_file = self.base / "plants.json"

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def run_plants(self, plants: list[dict[str, object]], *extra: str):
        self.plants_file.write_text(json.dumps({"plants": plants}), encoding="utf-8")
        return run_script("plants.py", "--repo", str(self.repo), "--plants", str(self.plants_file), *extra)

    def assert_one(self, plants: list[dict[str, object]], caught: bool, needle: str = "", *extra: str) -> None:
        proc = self.run_plants(plants, "--phase", "PX", *extra)
        out = proc.stdout
        if caught:
            self.assertEqual(proc.returncode, 0, out + proc.stderr)
            self.assertIn(f"CAUGHT {plants[0]['id']}", out)
            self.assertEqual(fail_lines(out), [])
        else:
            self.assertEqual(proc.returncode, 1, out + proc.stderr)
            fails = fail_lines(out)
            self.assertTrue(any(str(plants[0]["id"]) in f and needle in f for f in fails), fails)

    def test_caught_replace_plant(self) -> None:
        self.assert_one([plant("c1", file="value.txt", anchor="good", replacement="evil", expect="bad value")],
                        caught=True)

    def test_plant_no_test_catches_is_fail(self) -> None:
        self.assert_one([plant("u1", file="other.txt", anchor="inert", replacement="changed", expect="bad value")],
                        caught=False, needle="not caught")

    def test_caught_exit_with_other_output_is_fail(self) -> None:
        self.assert_one([plant("w1", file="value.txt", anchor="good", replacement="evil", expect="no such text")],
                        caught=False, needle="not caught")

    def test_anchor_absent_is_stale(self) -> None:
        self.assert_one([plant("s1", file="value.txt", anchor="absent", replacement="y", expect="bad value")],
                        caught=False, needle="anchor")

    def test_anchor_twice_is_stale(self) -> None:
        self.assert_one([plant("s2", file="twice.txt", anchor="x", replacement="y", expect="bad value")],
                        caught=False, needle="anchor")

    def test_delete_plant(self) -> None:
        self.assert_one([plant("d1", file="value.txt", action="delete", expect="missing")], caught=True)

    def test_create_plant_with_env(self) -> None:
        self.assert_one([plant("e1", file="flags/flag", action="create", content="1\n",
                               env={"FLAG_DIR": "{root}/flags"}, expect="flag seen")], caught=True)

    def test_create_over_existing_file_is_stale(self) -> None:
        self.assert_one([plant("e2", file="other.txt", action="create", content="1\n", expect="bad value")],
                        caught=False, needle="exists")

    def test_failing_baseline_is_fail(self) -> None:
        write_files(self.repo, {"value.txt": "bad\n"})
        git(self.repo, "add", "-A")
        self.assert_one([plant("b1", file="extra.txt", action="create", content="1\n", expect="extra")],
                        caught=False, needle="baseline")

    def test_uncommitted_changes_are_planted(self) -> None:
        """By default the copy is HEAD plus the work tree's changes, so a pass can plant before its commit."""
        write_files(self.repo, {"value.txt": "good\n", "new.txt": "fresh\n"})
        self.assert_one([plant("o1", file="new.txt", action="delete", expect="x",
                               command=["{python}", "-c", "import sys; sys.exit(0)"])],
                        caught=False, needle="not caught")
        self.assert_one([plant("o2", file="new.txt", anchor="fresh", replacement="stale", expect="new.txt",
                               command=["{python}", "-c",
                                        "import sys; from pathlib import Path; "
                                        "sys.exit('new.txt changed' if Path('new.txt').read_text() != 'fresh\\n' else 0)"])],
                        caught=True)

    def test_head_only_ignores_uncommitted_changes(self) -> None:
        write_files(self.repo, {"new.txt": "fresh\n"})
        self.assert_one([plant("h1", file="new.txt", anchor="fresh", replacement="stale", expect="x")],
                        False, "anchor", "--head-only")

    def test_work_tree_is_never_touched(self) -> None:
        write_files(self.repo, {"other.txt": "uncommitted\n"})
        before = git(self.repo, "status", "--porcelain")
        self.run_plants([plant("t1", file="value.txt", anchor="good", replacement="evil", expect="bad value"),
                         plant("t2", file="other.txt", action="delete", expect="x")], "--phase", "PX")
        self.assertEqual(git(self.repo, "status", "--porcelain"), before)
        self.assertEqual((self.repo / "value.txt").read_text(), "good\n")
        self.assertEqual((self.repo / "other.txt").read_text(), "uncommitted\n")

    def test_every_plant_reported(self) -> None:
        proc = self.run_plants([plant("a1", file="value.txt", anchor="good", replacement="evil", expect="bad value"),
                                plant("a2", file="other.txt", anchor="inert", replacement="z", expect="bad value"),
                                plant("a3", file="value.txt", action="delete", expect="missing")], "--phase", "PX")
        self.assertEqual(proc.returncode, 1)
        self.assertIn("CAUGHT a1", proc.stdout)
        self.assertIn("CAUGHT a3", proc.stdout)
        self.assertEqual(len(fail_lines(proc.stdout)), 1, proc.stdout)

    def test_unclonable_repo_is_a_fail_line_per_plant(self) -> None:
        """A repository git cannot clone is a FAIL line for each plant, not a traceback that ends the run."""
        notrepo = self.base / "notrepo"
        notrepo.mkdir()
        plants = [plant("n1", file="value.txt", anchor="good", replacement="evil", expect="bad value"),
                  plant("n2", file="value.txt", anchor="good", replacement="evil", expect="bad value")]
        self.plants_file.write_text(json.dumps({"plants": plants}), encoding="utf-8")
        proc = run_script("plants.py", "--repo", str(notrepo), "--plants", str(self.plants_file), "--phase", "PX")
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        for pid in ("n1", "n2"):
            self.assertTrue(any(pid in f and "cannot make a scratch copy" in f for f in fails), fails)

    def test_scratch_copy_failure_does_not_stop_the_run(self) -> None:
        """Ids `x/1` and `x_1` name one scratch directory, so the second copy fails; the third plant still runs."""
        good = dict(file="value.txt", anchor="good", replacement="evil", expect="bad value")
        proc = self.run_plants([plant("x/1", **good), plant("x_1", **good), plant("z3", **good)], "--phase", "PX")
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertIn("CAUGHT x/1", proc.stdout)
        self.assertTrue(any("x_1" in f and "cannot make a scratch copy" in f for f in fails), fails)
        self.assertIn("CAUGHT z3", proc.stdout)

    def test_phase_filter(self) -> None:
        other = plant("p2", file="other.txt", anchor="inert", replacement="z", expect="bad value")
        other["phase"] = "PY"
        proc = self.run_plants([plant("p1", file="value.txt", anchor="good", replacement="evil",
                                      expect="bad value"), other], "--phase", "PX")
        self.assertEqual(proc.returncode, 0, proc.stdout)
        self.assertNotIn("p2", proc.stdout)

    def test_no_plants_for_phase_is_fail(self) -> None:
        proc = self.run_plants([plant("p1", file="value.txt", anchor="good", replacement="evil",
                                      expect="bad value")], "--phase", "PZ")
        self.assertEqual(proc.returncode, 1)
        self.assertTrue(fail_lines(proc.stdout))

    def test_malformed_plant_is_fail(self) -> None:
        self.assert_one([{"id": "m1", "phase": "PX", "file": "value.txt"}], caught=False, needle="malformed")

    def test_non_object_plant_entry_is_a_fail_line_naming_its_index(self) -> None:
        """An entry that is not an object is a FAIL line naming its index; the other plants still run."""
        good = plant("g1", file="value.txt", anchor="good", replacement="evil", expect="bad value")
        for bad in ("a string", 7, None, ["x"]):
            with self.subTest(entry=bad):
                for extra in ((), ("--phase", "PX")):
                    proc = self.run_plants([good, bad, good | {"id": "g2"}], *(extra or ("--all",)))
                    fails = fail_lines(proc.stdout)
                    self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
                    self.assertNotIn("Traceback", proc.stderr)
                    self.assertTrue(any("plant entry 1" in f and "not an object" in f for f in fails), fails)
                    self.assertIn("CAUGHT g1", proc.stdout)
                    self.assertIn("CAUGHT g2", proc.stdout)

    def eight_entries(self) -> list[object]:
        """Eight entries, phases mixed; position 7 is a malformed PY object, position 5 is set per test."""
        good = plant("g", file="value.txt", anchor="good", replacement="evil", expect="bad value")
        entries: list[object] = []
        for i in range(8):
            entries.append(good | {"id": f"g{i}", "phase": "PY" if i % 2 == 0 else "PX"})
        entries[7] = {"id": "bad7", "phase": "PY", "file": "value.txt"}
        return entries

    def test_phase_mode_names_file_position_of_malformed_entry(self) -> None:
        """I1: with --phase, a malformed entry's FAIL line names its position in the file."""
        entries = self.eight_entries()
        entries[7] = entries[7] | {"phase": "PX"}  # odd positions are PX; 7 is PX, filtered list index is 3
        proc = self.run_plants(entries, "--phase", "PX")
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertTrue(any("bad7" in f and "malformed (entry 7)" in f for f in fails), fails)

    def test_phase_mode_names_file_position_of_non_object_entry(self) -> None:
        """I3: a non-object entry kept in phase mode names its file position, not the filtered one."""
        entries = self.eight_entries()
        entries[5] = "a string"
        proc = self.run_plants(entries[:7], "--phase", "PX")
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertTrue(any("plant entry 5" in f and "not an object" in f for f in fails), fails)

    def test_all_mode_names_file_position(self) -> None:
        """I2: with --all the file position is the list position, and the malformed line names it."""
        entries = self.eight_entries()
        proc = self.run_plants(entries, "--all")
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertTrue(any("bad7" in f and "malformed (entry 7)" in f for f in fails), fails)

    def test_plants_value_that_is_not_a_list_is_fail(self) -> None:
        self.plants_file.write_text(json.dumps({"plants": {"id": "x"}}), encoding="utf-8")
        proc = run_script("plants.py", "--repo", str(self.repo), "--plants", str(self.plants_file), "--all")
        self.assertNotIn("Traceback", proc.stderr)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)

    def test_duplicate_ids_are_fail(self) -> None:
        proc = self.run_plants([plant("d", file="value.txt", anchor="good", replacement="evil", expect="bad value"),
                                plant("d", file="value.txt", action="delete", expect="missing")], "--phase", "PX")
        self.assertEqual(proc.returncode, 1)
        self.assertTrue(any("duplicate" in f for f in fail_lines(proc.stdout)), proc.stdout)

    def test_committed_plants_file_is_well_formed(self) -> None:
        data = json.loads((REPO / "testdata" / "plants.json").read_text(encoding="utf-8"))
        ids = [p["id"] for p in data["plants"]]
        self.assertEqual(len(ids), len(set(ids)))
        for p in data["plants"]:
            for key in ("id", "phase", "row", "file", "command", "expect"):
                self.assertIn(key, p, p.get("id"))


if __name__ == "__main__":
    unittest.main()
