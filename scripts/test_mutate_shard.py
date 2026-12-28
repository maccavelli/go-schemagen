"""Tests of scripts/mutate_shard.py (rows F23, F27, F41, F43 and F47 of
docs/decisions/0003-MADR-fast-mutation-runs.md).

Each case writes a site list, and where it needs one a small tree, into a temporary directory and runs the script.
"""
from __future__ import annotations

import json
import sys
import tempfile
import unittest
from collections import Counter
from fractions import Fraction
from pathlib import Path

from testsupport import fail_lines, run_script, write_files


def site_lines(n: int, file: str = "model/m.go") -> list[str]:
    return [f"{file}:{i}:5 eq-neq == -> !=" for i in range(1, n + 1)]


class ShardTest(unittest.TestCase):
    """Runs of mutate_shard.py over generated site lists."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-shard-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def write_list(self, lines: list[str], name: str = "sites.txt") -> Path:
        path = self.root / name
        path.write_text("".join(f"{line}\n" for line in lines), encoding="utf-8", newline="\n")
        return path

    def plan(self, lines: list[str], hosts: list[str], *extra: str, out: str = "run"):
        args = ["plan", "--list", str(self.write_list(lines)), "--out", str(self.root / out), "--src", str(self.root)]
        for h in hosts:
            args += ["--host", h]
        return run_script("mutate_shard.py", *args, *extra)

    def manifest(self, out: str = "run", name: str = "manifest.json") -> dict:
        return json.loads((self.root / out / name).read_text(encoding="utf-8"))

    def dealt(self, manifest: dict, out: str = "run") -> dict[str, list[str]]:
        retired = set(manifest["retired"])
        by_host: dict[str, list[str]] = {}
        for c in manifest["chunks"]:
            if c["id"] in retired:
                continue
            sites = (self.root / out / c["sites"]).read_text(encoding="utf-8").split()
            by_host.setdefault(c["host"], []).extend(sites)
        return by_host

    def test_union_equals_the_list_with_shares_within_one_site_of_the_weights(self) -> None:
        # Row F23: every site lands in exactly one shard, in proportion to the weights.
        for n in (1, 7, 100, 3017):
            for weights in ((1, 1), (3, 1, 2), (5, 7, 11, 13)):
                with self.subTest(n=n, weights=weights):
                    out = f"run-{n}-{len(weights)}"
                    hosts = [f"h{i}:{w}:linux" for i, w in enumerate(weights)]
                    lines = site_lines(n)
                    proc = self.plan(lines, hosts, "--chunk-size", "40", out=out)
                    self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
                    by_host = self.dealt(self.manifest(out), out)
                    union = [s for sites in by_host.values() for s in sites]
                    self.assertEqual(Counter(union), Counter(line.split()[0] for line in lines))
                    total = sum(weights)
                    for i, w in enumerate(weights):
                        share = Fraction(n * w, total)
                        self.assertLess(abs(len(by_host.get(f"h{i}", [])) - share), 1, by_host)

    def test_sites_are_interleaved_in_list_order_and_chunked(self) -> None:
        proc = self.plan(site_lines(10), ["a:1:linux", "b:1:linux"], "--chunk-size", "2")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        manifest = self.manifest()
        by_host = self.dealt(manifest)
        self.assertEqual(by_host["a"], [f"model/m.go:{i}:5" for i in (1, 3, 5, 7, 9)])
        self.assertEqual(len([c for c in manifest["chunks"] if c["host"] == "a"]), 3)
        self.assertEqual(manifest["list"]["sites"], 10)
        self.assertIsNone(manifest["supersedes"])

    def test_constrained_file_with_mixed_operating_systems_fails(self) -> None:
        # Row F27: a _windows.go site cannot be dealt over shards on different operating systems.
        write_files(self.root, {"model/m.go": "package model\n", "model/m_windows.go": "package model\n"})
        lines = site_lines(3) + site_lines(2, "model/m_windows.go")
        proc = self.plan(lines, ["a:1:linux", "b:1:windows"])
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL site file model/m_windows.go has a GOOS or GOARCH file-name suffix, and the shards run on "
            "linux, windows (F27)"])
        self.assertFalse((self.root / "run" / "manifest.json").exists())

    def test_build_line_with_mixed_operating_systems_fails_and_one_os_passes(self) -> None:
        write_files(self.root, {"model/c.go": "//go:build !windows\n\npackage model\n", "model/m.go": "package model\n"})
        lines = site_lines(2) + site_lines(1, "model/c.go")
        proc = self.plan(lines, ["a:1:linux", "b:1:darwin"])
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL site file model/c.go has a build constraint line, and the shards run on darwin, linux (F27)"])
        proc = self.plan(lines, ["a:1:linux", "b:1:linux"], out="same-os")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_unconstrained_files_on_mixed_operating_systems_pass(self) -> None:
        write_files(self.root, {"model/m.go": "package model\n"})
        proc = self.plan(site_lines(4), ["a:1:linux", "b:1:windows", "c:1:darwin"])
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_malformed_host_and_list_are_usage_errors(self) -> None:
        self.assertEqual(self.plan(site_lines(2), ["a:0:linux"]).returncode, 2)
        self.assertEqual(self.plan(site_lines(2), ["a:1:beos"]).returncode, 2)
        self.assertEqual(self.plan(["not a site"], ["a:1:linux"], out="bad").returncode, 2)

    def redeal_setup(self, decided: list[str]) -> tuple[dict, list[str]]:
        """A plan over hosts a, b, c, with a log for host b's first chunk deciding the given sites."""
        write_files(self.root, {"model/m.go": "package model\n"})
        proc = self.plan(site_lines(30), ["a:1:linux", "b:1:linux", "c:2:linux"], "--chunk-size", "4")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        old = self.manifest()
        b_sites = self.dealt(old)["b"]
        first_b = next(c for c in old["chunks"] if c["host"] == "b")
        log = [f"[{i}/{len(decided)}] {s} eq-neq == -> !=: survived (1.0s)" for i, s in enumerate(decided, 1)]
        (self.root / "run" / first_b["log"]).write_text("\n".join(log) + "\n", encoding="utf-8")
        return old, b_sites

    def test_redeal_returns_every_pulled_site_exactly_once_and_supersedes(self) -> None:
        # Rows F41 and F47: every site of the pulled host, decided or not, goes to the others exactly once.
        old, b_sites = self.redeal_setup([])
        decided = b_sites[:2]
        first_b = next(c for c in old["chunks"] if c["host"] == "b")
        log = [f"[{i}/2] {s} eq-neq == -> !=: survived (1.0s)" for i, s in enumerate(decided, 1)]
        (self.root / "run" / first_b["log"]).write_text("\n".join(log) + "\n", encoding="utf-8")
        proc = run_script("mutate_shard.py", "redeal", "--manifest", str(self.root / "run" / "manifest.json"),
                          "--pull", "b", "--out", str(self.root / "run" / "manifest-2.json"), "--chunk-size", "4")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        new = self.manifest(name="manifest-2.json")
        self.assertEqual(new["supersedes"], old["id"])
        self.assertEqual(new["pulled"], ["b"])
        self.assertEqual(sorted(new["retired"]), sorted(c["id"] for c in old["chunks"] if c["host"] == "b"))
        self.assertEqual(new["returned"], sorted(decided))
        before = self.dealt(old)
        after = self.dealt(new)
        self.assertNotIn("b", after)
        moved = Counter(s for h in ("a", "c") for s in after[h] if s not in before[h])
        self.assertEqual(moved, Counter(b_sites))
        for h in ("a", "c"):
            self.assertEqual(after[h][:len(before[h])], before[h])
        union = Counter(s for sites in after.values() for s in sites)
        self.assertEqual(union, Counter(line.split()[0] for line in site_lines(30)))

    def test_redeal_never_overwrites_and_needs_an_active_host(self) -> None:
        self.redeal_setup([])
        m = str(self.root / "run" / "manifest.json")
        proc = run_script("mutate_shard.py", "redeal", "--manifest", m, "--pull", "b", "--out", m)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        proc = run_script("mutate_shard.py", "redeal", "--manifest", m, "--pull", "zz",
                          "--out", str(self.root / "run" / "m3.json"))
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)

    def launch(self, versions: dict[str, str]):
        """Plan over the hosts of versions, then launch with a probe that prints each host's version and a launch
        command that writes a marker per host."""
        write_files(self.root, {"model/m.go": "package model\n"})
        hosts = [f"{h}:1:linux" for h in versions]
        proc = self.plan(site_lines(6), hosts)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        table = self.root / "versions.json"
        table.write_text(json.dumps(versions), encoding="utf-8")
        probe = self.root / "probe.py"
        probe.write_text("import json, sys\nprint(json.load(open(sys.argv[1]))[sys.argv[2]])\n", encoding="utf-8")
        marker = self.root / "launched"
        starter = self.root / "start.py"
        starter.write_text("import pathlib, sys\np = pathlib.Path(sys.argv[1])\np.mkdir(exist_ok=True)\n"
                           "(p / sys.argv[2]).write_text(sys.argv[3])\n", encoding="utf-8")
        return run_script("mutate_shard.py", "launch", "--manifest", str(self.root / "run" / "manifest.json"),
                          "--probe", json.dumps([sys.executable, str(probe), str(table), "{host}"]),
                          "--launch", json.dumps([sys.executable, str(starter), str(marker), "{host}", "{manifest}"])), \
            marker

    def test_launch_refuses_mismatched_go_versions_before_launching_anything(self) -> None:
        # Row F43: every host reports the same Go version before any shard starts.
        proc, marker = self.launch({"a": "go1.27.5", "b": "go1.27.4", "c": "go1.27.5"})
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(fail_lines(proc.stdout), [
            "FAIL the hosts' Go versions differ, so nothing is launched (F43): a go1.27.5, b go1.27.4, c go1.27.5"])
        self.assertFalse(marker.exists(), "a shard was launched")

    def test_launch_with_one_go_version_launches_every_host(self) -> None:
        proc, marker = self.launch({"a": "go1.27.5", "b": "go1.27.5"})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(sorted(p.name for p in marker.iterdir()), ["a", "b"])


if __name__ == "__main__":
    unittest.main()
