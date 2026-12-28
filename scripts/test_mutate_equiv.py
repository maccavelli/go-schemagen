"""Tests of scripts/mutate_equiv.py (rows F10, F21 and F42 of docs/decisions/0003-MADR-fast-mutation-runs.md).

Each case makes a small git repository, writes a reference log and a candidate log of its tree, and runs the check.
The candidate's tree hash is computed here as the runner computes it, from `git ls-files -s`, so a case also pins
that the script's hash at a commit, from `git ls-tree -r`, is the runner's.
"""
from __future__ import annotations

import hashlib
import json
import tempfile
import unittest
from pathlib import Path

from testsupport import commit_all, fail_lines, git, init_repo, remove_tree, run_script, write_files

FILES = {
    "go.mod": "module example.com/m\n\ngo 1.27.5\n",
    "model/a.go": "package model\n\nfunc Pos(n int) bool { return n > 0 }\n",
    "testdata/x.txt": "one\n",
}

# The reference run of the tree: three kills, a survivor, a timeout and an invalid mutant.
REFERENCE = [
    "model/a.go:3:33 boundary > -> >=: killed (4.0s)",
    "model/a.go:4:10 eq-neq == -> !=: killed (3.0s)",
    "model/a.go:5:10 eq-neq == -> !=: killed (3.0s)",
    "model/a.go:6:10 and-or && -> ||: survived (9.0s)",
    "model/a.go:7:10 plus-minus-one + 1 -> - 1: timeout (1200.0s)",
    "model/a.go:8:3 continue-break break -> continue: invalid (2.0s)",
]

# The candidate run keeps every kill, kills the timeout site in an earlier stage (row F10) and the survivor too.
CANDIDATE = [
    "model/a.go:3:33 boundary > -> >=: killed (1.0s)",
    "model/a.go:4:10 eq-neq == -> !=: killed (1.0s)",
    "model/a.go:5:10 eq-neq == -> !=: killed (1.0s)",
    "model/a.go:6:10 and-or && -> ||: killed (2.0s)",
    "model/a.go:7:10 plus-minus-one + 1 -> - 1: killed (1.0s)",
    "model/a.go:8:3 continue-break break -> continue: invalid (1.0s)",
]


def runner_tree(repo: Path) -> str:
    """The runner's tree hash of repo's work tree: sha256 over path and blob id from git ls-files -s."""
    entries = []
    for rec in git(repo, "ls-files", "-s", "-z").split("\0"):
        if rec:
            meta, _, path = rec.partition("\t")
            entries.append((path.encode(), meta.split()[1].encode()))
    h = hashlib.sha256()
    for path, blob in sorted(entries):
        h.update(path + b"\0" + blob + b"\0")
    return h.hexdigest()


def log_text(lines: list[str], method: str | None) -> str:
    out = [method] if method else []
    out += [f"[{i}/{len(lines)}] {line}" for i, line in enumerate(lines, 1)]
    out.append(f"mutate: {len(lines)} of {len(lines)} sites run; report r.json")
    return "\n".join(out) + "\n"


class EquivTest(unittest.TestCase):
    def setUp(self) -> None:
        self.dir = Path(tempfile.mkdtemp(prefix="equiv-"))
        self.addCleanup(remove_tree, self.dir)
        self.repo = self.dir / "repo"
        self.commit = init_repo(self.repo, FILES)
        self.tree = runner_tree(self.repo)

    def write(self, name: str, lines: list[str], method: str | None) -> Path:
        path = self.dir / name
        path.write_text(log_text(lines, method), encoding="utf-8", newline="\n")
        return path

    def method(self, tree: str | None = None) -> str:
        t = self.tree if tree is None else tree
        return (f"mutate: method select=closure last=./p j=4 timeout=20m floor=2m skip=^TestG$ tree={t} goos=linux "
                "go=go1.27.5")

    def check(self, candidate: list[str], *extra: str, method: str | None = None, commit: str | None = None,
              reference: list[str] | None = None):
        ref = self.write("reference.log", reference if reference is not None else REFERENCE, None)
        cand = self.write("candidate.log", candidate, method if method is not None else self.method())
        args = ["--reference", str(ref), "--candidate", str(cand), "--repo", str(self.repo), *extra]
        if commit is None:
            args += ["--reference-commit", self.commit]
        elif commit:
            args += ["--reference-commit", commit]
        return run_script("mutate_equiv.py", *args)

    def test_equal_trees_compare_and_keep_every_kill(self) -> None:
        report = self.dir / "report.json"
        proc = self.check(CANDIDATE, "--report", str(report))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [])
        self.assertIn(f"reference commit {self.commit}, tree {self.tree}", proc.stdout)
        self.assertIn("3 reference kills kept", proc.stdout)
        self.assertIn("extra kill (F22): model/a.go:6:10 candidate killed, reference survived", proc.stdout)
        data = json.loads(report.read_text(encoding="utf-8"))
        self.assertEqual((data["reference_commit"], data["tree"], data["kills_kept"]), (self.commit, self.tree, 3))
        self.assertEqual(data["killed_where_reference_survived"], ["model/a.go:6:10"])

    def test_a_lost_reference_kill_is_a_fail_naming_the_site(self) -> None:
        lost = list(CANDIDATE)
        lost[1] = lost[1].replace(": killed", ": survived")
        proc = self.check(lost)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout),
                         ["FAIL reference kills model/a.go:4:10 eq-neq == -> !=; candidate survived"])

    def test_a_reference_kill_the_candidate_did_not_run_fails(self) -> None:
        proc = self.check(CANDIDATE[:2] + CANDIDATE[3:])
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout),
                         ["FAIL reference kills model/a.go:5:10 eq-neq == -> !=; candidate no result"])

    def test_a_candidate_kill_against_a_reference_timeout_is_listed(self) -> None:
        report = self.dir / "report.json"
        proc = self.check(CANDIDATE, "--report", str(report))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("listed (F10): model/a.go:7:10 candidate killed, reference timeout", proc.stdout)
        self.assertIn("1 candidate kills where the reference timed out or did not build (F10)", proc.stdout)
        data = json.loads(report.read_text(encoding="utf-8"))
        self.assertEqual(data["killed_where_reference_timeout_or_invalid"],
                         ["model/a.go:7:10 candidate killed, reference timeout"])

    def test_a_candidate_on_another_tree_is_refused(self) -> None:
        write_files(self.repo, {"testdata/x.txt": "two\n"})
        other = commit_all(self.repo)
        lost = list(CANDIDATE)
        lost[0] = lost[0].replace(": killed", ": survived")
        proc = self.check(lost, method=self.method(runner_tree(self.repo)), commit=self.commit)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        fails = fail_lines(proc.stdout)
        self.assertEqual(len(fails), 1, proc.stdout)
        self.assertTrue(fails[0].startswith("FAIL refused: the candidate ran on tree"), fails)
        self.assertNotIn("reference kills", proc.stdout)
        self.assertNotIn("kills kept", proc.stdout)
        # The same candidate against the commit it ran at is compared.
        proc = self.check(lost, method=self.method(runner_tree(self.repo)), commit=other)
        self.assertEqual(fail_lines(proc.stdout),
                         ["FAIL reference kills model/a.go:3:33 boundary > -> >=; candidate survived"])

    def test_a_missing_reference_commit_is_refused(self) -> None:
        proc = self.check(CANDIDATE, commit="")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(len(fail_lines(proc.stdout)), 1, proc.stdout)
        self.assertIn("FAIL refused: --reference-commit is required", proc.stdout)
        self.assertNotIn("kills kept", proc.stdout)

    def test_an_unreadable_commit_and_a_candidate_with_no_tree_hash_are_refused(self) -> None:
        proc = self.check(CANDIDATE, commit="0" * 40)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn("FAIL refused: the tree of --reference-commit", proc.stdout)
        for method in ("mutate: method select=closure tree=none goos=linux go=go1.27.5",
                       "mutate: method select=closure goos=linux go=go1.27.5"):
            proc = self.check(CANDIDATE, method=method)
            self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
            self.assertIn("is not a tree hash", proc.stdout)
            self.assertNotIn("kills kept", proc.stdout)

    def test_an_incomplete_log_fails(self) -> None:
        ref = self.write("reference.log", REFERENCE, None)
        cand = self.dir / "candidate.log"
        text = log_text(CANDIDATE, self.method())
        cand.write_text(text.rsplit("mutate: ", 1)[0], encoding="utf-8", newline="\n")
        proc = run_script("mutate_equiv.py", "--reference", str(ref), "--candidate", str(cand), "--repo",
                          str(self.repo), "--reference-commit", self.commit)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn("did not finish", proc.stdout)

    def test_a_changed_operator_at_a_site_fails(self) -> None:
        changed = list(CANDIDATE)
        changed[0] = changed[0].replace("boundary > -> >=", "eq-neq == -> !=")
        proc = self.check(changed)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn("FAIL site model/a.go:3:33: the reference ran boundary > -> >=", proc.stdout)


if __name__ == "__main__":
    unittest.main()
