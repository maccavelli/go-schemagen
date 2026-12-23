#!/usr/bin/env python3
"""Tests for scripts/check_ci_steps.py (G-ci): every make target ci.yml runs is in `make ci-local`, in
the same order, and the reverse.
"""
from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from testsupport import REPO, fail_lines, run_script, write_files

CI = """name: CI
jobs:
  validate:
    steps:
      - name: make, if the runner has none
        shell: pwsh
        run: |
          if (-not (Get-Command make -ErrorAction SilentlyContinue)) { choco install make --no-progress }
          make --version
      - run: make module-check PYTHON="$PYTHON"
      # make not-a-step: a comment, never a step
      - name: tests
        run: make test
      - name: lint
        run: |
          set -euo pipefail
          GOLANGCI_LINT="$(go env GOPATH)/bin/golangci-lint" make fmt-check lint
"""
MAKEFILE = """PYTHON ?= python3

ci-local: module-check test \\
\tfmt-check lint

module-check:
\t$(PYTHON) scripts/check_module.py

test:
\tgo test ./...

fmt-check:
\tgofmt -l .

lint:
\tgolangci-lint run ./...
"""


class CheckCIStepsTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        write_files(self.root, {".github/workflows/ci.yml": CI, "Makefile": MAKEFILE})

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def edit(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertEqual(text.count(old), 1, f"{old!r} not once in {rel}")
        path.write_text(text.replace(old, new), encoding="utf-8")

    def gate(self):
        return run_script("check_ci_steps.py", "--root", str(self.root))

    def assert_fails(self, *needles: str) -> None:
        proc = self.gate()
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        for needle in needles:
            self.assertTrue(any(needle in line for line in fails), f"no FAIL line with {needle!r}: {fails}")

    def test_matching_lists_pass(self) -> None:
        proc = self.gate()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [])
        self.assertIn("module-check test fmt-check lint", proc.stdout)

    def test_ci_target_missing_from_ci_local_fails(self) -> None:
        self.edit("Makefile", "\tfmt-check lint\n\nmodule", "\tlint\n\nmodule")
        self.assert_fails("fmt-check", "ci-local")

    def test_ci_local_target_not_in_ci_fails(self) -> None:
        self.edit("Makefile", "\tfmt-check lint\n\nmodule", "\tfmt-check lint vet\n\nvet:\n\tgo vet ./...\n\nmodule")
        self.assert_fails("vet", "ci.yml")

    def test_order_difference_fails(self) -> None:
        self.edit("Makefile", "ci-local: module-check test", "ci-local: test module-check")
        self.assert_fails("order")

    def test_ci_target_not_defined_fails(self) -> None:
        self.edit(".github/workflows/ci.yml", "run: make test\n", "run: make test nope\n")
        self.edit("Makefile", "\tfmt-check lint\n\nmodule", "\tfmt-check lint nope\n\nmodule")
        self.assert_fails("nope", "not defined")

    def test_missing_ci_local_fails(self) -> None:
        self.edit("Makefile", "ci-local: module-check test \\\n\tfmt-check lint\n", "")
        self.assert_fails("ci-local")

    def test_missing_workflow_fails(self) -> None:
        (self.root / ".github/workflows/ci.yml").unlink()
        self.assert_fails("ci.yml")

    def test_repository_passes(self) -> None:
        proc = run_script("check_ci_steps.py", "--root", str(REPO))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
