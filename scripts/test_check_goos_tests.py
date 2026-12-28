"""Tests of scripts/check_goos_tests.py (row F44 of docs/decisions/0003-MADR-fast-mutation-runs.md).

Each case writes a small tree of `_test.go` files and a list into a temporary directory and runs the gate. The last
case runs it over this repository, so `make test-scripts` keeps the committed list equal to the tree.
"""
from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from testsupport import fail_lines, run_script, write_files

GATED = """package output

import (
	"runtime"
	"testing"
)

func TestWrite(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Log("posix only")
	}
}

func TestPlain(t *testing.T) {
	t.Log(runtime.GOOS) // a mention, not a condition
}
"""


HELPER = """package output

import (
	"runtime"
	"testing"
)

var isWindows = runtime.GOOS == "windows"

func skipOnWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix only")
	}
}

func TestUsesHelper(t *testing.T) {
	skipOnWindows(t)
}
"""

METHOD = """package output

import (
	"runtime"
	"testing"
)

type S struct{}

func TestPlainBefore(t *testing.T) {
	t.Log("no condition")
}

func (s *S) TestX(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Log("posix only")
	}
}
"""

LOCAL_ALIAS = """package model

import (
	"runtime"
	"testing"
)

var hostOS = runtime.GOOS

func TestLocalAlias(t *testing.T) {
	goos := runtime.GOOS
	g := goos
	if g == "windows" {
		t.Skip("posix only")
	}
}
"""

PACKAGE_ALIAS = """package model

import "testing"

func TestPackageAlias(t *testing.T) {
	switch hostOS {
	case "linux":
	}
}
"""

PARAM = """package pkg

import (
	"runtime"
	"testing"
)

func skipIf(t *testing.T, goos string) {
	if goos == "windows" {
		t.Skip()
	}
}

func TestParam(t *testing.T) {
	skipIf(t, runtime.GOOS)
}

func TestParamAcrossLines(t *testing.T) {
	skipIf(
		t,
		runtime.GOOS,
	)
}
"""

CLEAN_HELPER = """package pkg

import "testing"

func skipIf(t *testing.T, goos string) {
	if goos == "windows" {
		t.Skip()
	}
}

func TestClean(t *testing.T) {
	skipIf(t, "linux")
}
"""

GETTER = """package pkg

import (
	"runtime"
	"testing"
)

func hostOS() string { return runtime.GOOS }

func viaLocal() string {
	g := runtime.GOOS
	return g
}

func TestGetter(t *testing.T) {
	if hostOS() == "windows" {
		t.Skip()
	}
}

func TestGetterThroughLocal(t *testing.T) {
	switch viaLocal() {
	case "linux":
	}
}
"""

URL = """package pkg

import (
	"runtime"
	"testing"
)

func TestURL(t *testing.T) {
	u := ""
	if u == "http://x" || runtime.GOOS == "windows" {
		t.Skip()
	}
}

func TestRuneAndRawString(t *testing.T) {
	q := '"'
	raw := `a // b`
	if q == '"' && raw != "" || runtime.GOOS == "plan9" {
		t.Skip()
	}
}

func TestComment(t *testing.T) {
	u := "http://x" // if runtime.GOOS == "windows"
	/* if runtime.GOOS == "windows" {
	   not a condition either */
	t.Log(u)
}
"""

OUTSIDE = "has an operating-system condition outside a test; the list names tests, so move the condition into the " \
          "tests it gates (F44)"


class CheckGoosTestsTest(unittest.TestCase):
    """Runs of the scan gate over small trees."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-check-goos-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def gate(self, files: dict[str, str], listed: str):
        write_files(self.root, {**files, "testdata/goos-gated-tests.txt": listed})
        return run_script("check_goos_tests.py", "--root", str(self.root))

    def test_unlisted_runtime_goos_condition_fails(self) -> None:
        proc = self.gate({"output/w_test.go": GATED}, "# none yet\n")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL output/w_test.go: TestWrite has an operating-system condition and is not in goos-gated-tests.txt "
            "(F44)"])

    def test_listed_condition_passes_and_a_mention_is_not_a_condition(self) -> None:
        proc = self.gate({"output/w_test.go": GATED}, "output TestWrite\n")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_goos_environment_switch_and_build_constraint_are_conditions(self) -> None:
        files = {
            "model/e_test.go": "package model\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestEnv(t *testing.T) {\n"
                               "\tswitch os.Getenv(\"GOOS\") {\n\t}\n}\n",
            "model/c_test.go": "//go:build !windows\n\npackage model\n\nimport \"testing\"\n\n"
                               "func TestOnlyPosix(t *testing.T) {}\n",
            "model/x_windows_test.go": "package model\n\nimport \"testing\"\n\nfunc TestOnlyWindows(t *testing.T) {}\n",
        }
        proc = self.gate(files, "")
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(len(fail_lines(proc.stdout)), 3, proc.stdout)
        proc = self.gate(files, "model TestEnv\nmodel TestOnlyPosix\nmodel TestOnlyWindows\n")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_stale_entry_fails(self) -> None:
        proc = self.gate({"output/w_test.go": GATED}, "output TestWrite\noutput TestPlain\noutput TestGone\n")
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL goos-gated-tests.txt:2: output TestPlain has no operating-system condition; remove the entry (F44)",
            "FAIL goos-gated-tests.txt:3: output TestGone is not a test in the tree; remove the entry (F44)"])

    def test_testdata_directories_are_not_scanned(self) -> None:
        proc = self.gate({"output/testdata/w_test.go": GATED}, "")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_malformed_list_is_a_usage_error(self) -> None:
        proc = self.gate({}, "output\n")
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)

    def test_condition_in_a_helper_or_at_package_level_fails(self) -> None:
        # The review of FM1: a helper such as skipOnWindows(t) gates the tests that call it, which the list cannot
        # name, so a condition outside a test fails whatever the list says.
        proc = self.gate({"output/h_test.go": HELPER}, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            f"FAIL output/h_test.go:8: a package-level declaration {OUTSIDE}",
            f"FAIL output/h_test.go:11: function skipOnWindows {OUTSIDE}"])

    def test_condition_in_a_method_is_outside_a_test_and_not_the_previous_function(self) -> None:
        # The review of FM1: a method is matched as a function of its own; go test does not run (*S).TestX itself.
        proc = self.gate({"output/m_test.go": METHOD}, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [f"FAIL output/m_test.go:15: function (*S).TestX {OUTSIDE}"])

    def test_aliases_of_goos_are_followed_in_a_function_and_across_the_package(self) -> None:
        # The review of FM1: `goos := runtime.GOOS` then `if goos == ...`, through a second alias, and a
        # package-level alias used in another file of the package.
        files = {"model/a_test.go": LOCAL_ALIAS, "model/b_test.go": PACKAGE_ALIAS}
        proc = self.gate(files, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL model/a_test.go: TestLocalAlias has an operating-system condition and is not in "
            "goos-gated-tests.txt (F44)",
            "FAIL model/b_test.go: TestPackageAlias has an operating-system condition and is not in "
            "goos-gated-tests.txt (F44)"])
        proc = self.gate(files, "model TestLocalAlias\nmodel TestPackageAlias\n")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_the_operating_system_passed_as_a_parameter_taints_the_callee(self) -> None:
        # Pass 3: `skipIf(t, runtime.GOOS)` with `if goos == ...` inside the helper (a call may span lines).
        proc = self.gate({"pkg/p_test.go": PARAM}, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [f"FAIL pkg/p_test.go:9: function skipIf {OUTSIDE}"])
        # The same helper called only with a constant is not a condition on the operating system.
        proc = self.gate({"pkg/p_test.go": CLEAN_HELPER}, "")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_a_getter_returning_the_operating_system_is_a_reference(self) -> None:
        # Pass 3: `func hostOS() string { return runtime.GOOS }` then `if hostOS() == ...`, and a getter that
        # returns a local alias.
        proc = self.gate({"pkg/g_test.go": GETTER}, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL pkg/g_test.go: TestGetter has an operating-system condition and is not in goos-gated-tests.txt (F44)",
            "FAIL pkg/g_test.go: TestGetterThroughLocal has an operating-system condition and is not in "
            "goos-gated-tests.txt (F44)"])

    def test_a_double_slash_inside_a_string_does_not_cut_the_line(self) -> None:
        # Pass 3: `u == "http://x" || runtime.GOOS == ...`; a rune '"' and a raw string do not open or hide a
        # comment, and real comments (line and block) hold no condition.
        proc = self.gate({"pkg/u_test.go": URL}, "")
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL pkg/u_test.go: TestRuneAndRawString has an operating-system condition and is not in "
            "goos-gated-tests.txt (F44)",
            "FAIL pkg/u_test.go: TestURL has an operating-system condition and is not in goos-gated-tests.txt (F44)"])

    def test_this_repository_matches_its_list(self) -> None:
        proc = run_script("check_goos_tests.py")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
