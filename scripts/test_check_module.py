#!/usr/bin/env python3
"""Tests for scripts/check_module.py (G-mod): rows S10, S15, S18, S38 (version gate) and S42.

Each case builds a module tree in a temporary directory and runs the gate on it, with a stub `go`
that reports the Go version the case needs. Run: python3 -m unittest discover -s scripts -p 'test_*.py'
"""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

import check_module
from testsupport import REPO, fail_lines, make_stub_go, run_script, write_files

GO_MOD = "module github.com/maccavelli/go-schemagen\n\ngo 1.27.5\n"
LICENSE = ("                                 Apache License\n"
           "                           Version 2.0, January 2004\n"
           "                        http://www.apache.org/licenses/\n")
NOTICE = ("go-schemagen\n\n"
          "- acp-go-sdk2 (github.com/maccavelli/acp-go-sdk2): the engine.\n"
          "- go-mcp-lib (github.com/maccavelli/go-mcp-lib): the publish layer.\n"
          "- go-llmprovider-sdk (github.com/maccavelli/go-llmprovider-sdk): the reflector reference.\n")
BENCH_GO_MOD = ("module github.com/maccavelli/go-schemagen/bench\n\ngo 1.27.5\n\n"
                "require (\n"
                "\tgithub.com/google/jsonschema-go v0.4.3\n"
                "\tgithub.com/maccavelli/go-schemagen v0.0.0-00010101000000-000000000000\n"
                ")\n\n"
                "replace github.com/maccavelli/go-schemagen => ..\n")


class CheckModuleTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name) / "module"
        write_files(self.root, {"go.mod": GO_MOD, "LICENSE": LICENSE, "NOTICE": NOTICE})
        self.go = self.stub_go("go1.27.5")

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def stub_go(self, version: str) -> str:
        """A fake `go` that answers `go env GOVERSION` with version."""
        return make_stub_go(version)

    def gate(self, go: str | None = None, env: dict[str, str] | None = None):
        return run_script("check_module.py", "--root", str(self.root), "--go", go or self.go, env=env)

    def assert_fails(self, needle: str, go: str | None = None) -> None:
        proc = self.gate(go)
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertTrue(any(needle in line for line in fails), f"no FAIL line with {needle!r}: {fails}")

    def edit(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertEqual(text.count(old), 1, f"{old!r} not once in {rel}")
        path.write_text(text.replace(old, new), encoding="utf-8")

    # A clean tree passes.
    def test_valid_module_passes(self) -> None:
        proc = self.gate()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [])

    # S15: the module path.
    def test_s15_module_path_altered_fails(self) -> None:
        self.edit("go.mod", "github.com/maccavelli/go-schemagen", "github.com/example/go-schemagen")
        self.assert_fails("module path")

    def test_s15_missing_go_mod_fails(self) -> None:
        (self.root / "go.mod").unlink()
        self.assert_fails("go.mod")

    # S10: the go line.
    def test_s10_go_line_other_version_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5", "go 1.27.4")
        self.assert_fails("go line")

    # S38 (as amended): no toolchain line; the running Go is go1.27.5.
    def test_s38_toolchain_line_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\ntoolchain go1.27.5\n")
        self.assert_fails("toolchain")

    def test_s38_version_gate_other_go_fails(self) -> None:
        self.assert_fails("go1.27.4", go=self.stub_go("go1.27.4"))

    def test_s38_version_gate_go_missing_fails(self) -> None:
        self.assert_fails("running Go", go=str(Path(self._tmp.name) / "no-such-go"))

    def test_s38_version_gate_sets_gotoolchain_local(self) -> None:
        # The Makefile and CI export GOTOOLCHAIN=local, so the test sets `auto` itself: only the gate's own
        # override can make the stub report the right version.
        proc = self.gate(make_stub_go("go1.27.5", need_gotoolchain_local=True), env={"GOTOOLCHAIN": "auto"})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    # S18: the root go.mod requires nothing and replaces nothing.
    def test_s18_root_require_line_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\nrequire example.com/plant v1.0.0\n")
        self.assert_fails("require")

    def test_s18_root_require_block_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\nrequire (\n\texample.com/plant v1.0.0 // indirect\n)\n")
        self.assert_fails("example.com/plant")

    def test_s18_root_replace_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\nreplace example.com/plant => ../plant\n")
        self.assert_fails("replace")

    # S18 and the Q3 amendment: bench/go.mod may require jsonschema-go v0.4.3 and this module only.
    def test_s18_bench_module_as_ruled_passes(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD})
        proc = self.gate()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_s18_bench_second_requirement_fails(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD.replace(
            "require (\n", "require (\n\texample.com/plant v1.0.0\n")})
        self.assert_fails("bench/go.mod")

    def test_s18_bench_other_jsonschema_version_fails(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD.replace("v0.4.3", "v0.4.2")})
        self.assert_fails("jsonschema-go")

    def test_s18_bench_replace_elsewhere_fails(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD.replace("=> ..\n", "=> ../../elsewhere\n")})
        self.assert_fails("replace")

    def test_s18_bench_without_replace_fails(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD.replace(
            "\nreplace github.com/maccavelli/go-schemagen => ..\n", "")})
        self.assert_fails("replace")

    def test_s38_bench_toolchain_line_fails(self) -> None:
        write_files(self.root, {"bench/go.mod": BENCH_GO_MOD.replace("go 1.27.5\n", "go 1.27.5\n\ntoolchain go1.27.5\n")})
        self.assert_fails("toolchain")

    # Go reads any white space after a verb, and `require(` with no space: the gate must read what Go reads.
    def test_s38_tab_toolchain_line_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\ntoolchain\tgo1.28.0\n")
        self.assert_fails("go.mod toolchain line (S38)")

    def test_s18_root_require_block_without_space_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\nrequire(\n\texample.com/plant v1.0.0\n)\n")
        self.assert_fails("go.mod require (S18)")

    def test_s18_root_tab_replace_fails(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\nreplace\texample.com/plant => ../plant\n")
        self.assert_fails("go.mod replace (S18)")

    def test_s18_bench_tab_forms_fail(self) -> None:
        bench = BENCH_GO_MOD.replace("go 1.27.5\n", "go 1.27.5\n\ntoolchain\tgo1.28.0\n")
        bench = bench.replace("require (\n", "require(\n\texample.com/plant v1.0.0\n")
        write_files(self.root, {"bench/go.mod": bench})
        proc = self.gate()
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        for needle in ("bench/go.mod toolchain line (S38)", "example.com/plant v1.0.0 is not one of"):
            self.assertTrue(any(needle in line for line in fails), f"{needle!r} missing from {fails}")

    def test_parser_agrees_with_go_mod_edit(self) -> None:
        """The parser reads each form as `go mod edit -json` does (GOTOOLCHAIN=local), when go is on PATH."""
        go = shutil.which("go")
        if go is None:
            self.skipTest("no go on PATH to act as the oracle")
        forms = {
            "tab toolchain": "module m.example/x\n\ngo 1.27.5\n\ntoolchain\tgo1.28.0\n",
            "require block, no space": "module m.example/x\n\ngo 1.27.5\n\nrequire(\n\ta.example/p v1.0.0\n)\n",
            "require block, tab verb": "module m.example/x\n\ngo 1.27.5\n\nrequire\t(\n\ta.example/p v1.0.0 // indirect\n\tb.example/q\tv1.2.0\n)\n",
            "tab replace": "module m.example/x\n\ngo 1.27.5\n\nreplace\ta.example/p\t=>\t../p\n",
            "replace block with version": "module m.example/x\n\ngo 1.27.5\n\nreplace (\n\ta.example/p v1.0.0 => b.example/p v1.1.0\n)\n",
            "quoted module path": 'module "m.example/x"\n\ngo 1.27.5\n',
            "single-line require": "module m.example/x\n\ngo 1.27.5\n\nrequire a.example/p v1.0.0\n",
            # A `//` starts a comment even with no space before it.
            "comment with no space": "module m.example/x\n\ngo 1.27.5\n\nrequire a.example/p v1.0.0//x\n",
            # Only \n ends a line comment: U+2028 inside one is comment text, not a line break.
            "line separator in a comment": "module m.example/x\n\ngo 1.27.5\n\n// c\u2028toolchain go1.28.0\n",
            "line separator in a trailing comment":
                "module m.example/x\n\ngo 1.27.5\n\nrequire a.example/p v1.0.0 // c\u2028toolchain go1.28.0\n",
        }
        for label, text in forms.items():
            with self.subTest(form=label):
                path = Path(self._tmp.name) / "oracle.mod"
                path.write_text(text, encoding="utf-8", newline="\n")
                proc = subprocess.run([go, "mod", "edit", "-json", str(path)], capture_output=True, text=True,
                                      env={**os.environ, "GOTOOLCHAIN": "local"}, check=False, timeout=120)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                want = json.loads(proc.stdout)
                mod = check_module.parse_go_mod(text)
                self.assertEqual(mod.module, want["Module"]["Path"])
                self.assertEqual(mod.go, want["Go"])
                self.assertEqual(mod.toolchain, [want["Toolchain"]] if "Toolchain" in want else [])
                self.assertEqual(mod.requires, [(r["Path"], r["Version"]) for r in want.get("Require", [])])
                self.assertEqual(mod.replaces, [(r["Old"]["Path"], r["New"]["Path"] + (" " + r["New"]["Version"]
                                                 if r["New"].get("Version") else ""))
                                                for r in want.get("Replace", [])])

    # S42: LICENSE and NOTICE.
    def test_s42_license_missing_fails(self) -> None:
        (self.root / "LICENSE").unlink()
        self.assert_fails("LICENSE")

    def test_s42_license_not_apache_fails(self) -> None:
        (self.root / "LICENSE").write_text("MIT License\n", encoding="utf-8")
        self.assert_fails("LICENSE")

    def test_s42_notice_missing_fails(self) -> None:
        (self.root / "NOTICE").unlink()
        self.assert_fails("NOTICE")

    def test_s42_each_notice_entry_required(self) -> None:
        for name in ("acp-go-sdk2", "go-mcp-lib", "go-llmprovider-sdk"):
            with self.subTest(name=name):
                write_files(self.root, {"NOTICE": NOTICE})
                lines = [ln for ln in NOTICE.splitlines(keepends=True) if not ln.startswith(f"- {name} ")]
                (self.root / "NOTICE").write_text("".join(lines), encoding="utf-8")
                self.assert_fails(name)

    # Every failure is reported, not just the first.
    def test_every_failure_reported(self) -> None:
        self.edit("go.mod", "go 1.27.5\n", "go 1.27.5\n\ntoolchain go1.27.5\nrequire example.com/plant v1.0.0\n")
        (self.root / "LICENSE").unlink()
        proc = self.gate(self.stub_go("go1.27.4"))
        fails = fail_lines(proc.stdout)
        self.assertEqual(proc.returncode, 1)
        for needle in ("toolchain", "require", "LICENSE", "go1.27.4"):
            self.assertTrue(any(needle in line for line in fails), f"{needle!r} missing from {fails}")

    # The repository itself passes under the real toolchain.
    def test_repository_passes(self) -> None:
        proc = run_script("check_module.py", "--root", str(REPO))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
