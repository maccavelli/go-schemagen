"""Tests of scripts/mutate_merge.py (rows F24, F25, F26, F40, F41, F43, F45 and F47 of
docs/decisions/0003-MADR-fast-mutation-runs.md).

Each case writes a sharded run into a temporary directory: a site list, a manifest, and per chunk its sites file,
log, status and report. Rows F41's thresholds are also checked on the flagging function directly.
"""
from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import mutate_merge
import mutate_run_shard
from mutate_parity import Gate, read_log
from testsupport import fail_lines, refused_reads, run_script

TREE = "a" * 64
OTHER_TREE = "b" * 64


def method(**over: str) -> str:
    fields = {"select": "closure", "last": "./internal/parity/cmd/paritygen", "j": "4", "timeout": "20m",
              "floor": "2m", "skip": "^TestGeneratedFilesUpToDate$", "tree": TREE, "goos": "linux", "go": "go1.27.5"}
    fields.update(over)
    return "mutate: method " + " ".join(f"{k}={v}" for k, v in fields.items())


def site(i: int) -> str:
    return f"model/m.go:{i}:5"


def log_text(rows: list[tuple[str, str]], method_line: str | None, *, closed: bool = True) -> str:
    lines = [method_line] if method_line else []
    lines += [f"[{i}/{len(rows)}] {s} eq-neq == -> !=: {o} (1.0s)" for i, (s, o) in enumerate(rows, 1)]
    if closed:
        lines.append(f"mutate: {len(rows)} of {len(rows)} sites run; report r.json")
    return "\n".join(lines) + "\n"


class MergeTest(unittest.TestCase):
    """Merges of generated runs."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-merge-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.run_dir = self.root / "run"

    def make_run(self, hosts: dict[str, list[tuple[str, str]]], *, methods: dict[str, str] | None = None,
                 states: dict[str, str] | None = None, no_log: frozenset[str] = frozenset(),
                 extra_list: tuple[str, ...] = (), closed: bool = True) -> None:
        """One chunk per host: sites file, log, status and report; a manifest; and the list of every site."""
        methods = methods or {}
        states = states or {}
        chunks = []
        listed: list[str] = []
        for host, rows in hosts.items():
            stem = f"{host}/chunk-000"
            (self.run_dir / host).mkdir(parents=True, exist_ok=True)
            (self.run_dir / f"{stem}.sites").write_text("".join(f"{s}\n" for s, _ in rows), encoding="utf-8")
            if host not in no_log:
                (self.run_dir / f"{stem}.log").write_text(
                    log_text(rows, methods.get(host, method()), closed=closed), encoding="utf-8")
                (self.run_dir / f"{stem}.status").write_text(json.dumps({"state": states.get(host, "done")}),
                                                              encoding="utf-8")
                report = {"mutants": [{"file": s.rsplit(":", 2)[0], "line": int(s.rsplit(":", 2)[1]),
                                       "column": 5, "failed": ["TestX"] if o == "killed" else [], "goos": "linux"}
                                      for s, o in rows]}
                (self.run_dir / f"{stem}.json").write_text(json.dumps(report), encoding="utf-8")
            chunks.append({"id": stem, "host": host, "sites": f"{stem}.sites", "log": f"{stem}.log",
                           "report": f"{stem}.json", "status": f"{stem}.status"})
            listed += [s for s, _ in rows if s not in listed]
        manifest = {"version": 1, "id": "m1", "supersedes": None, "retired": [], "hosts": {h: {} for h in hosts},
                    "chunks": chunks}
        (self.run_dir / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
        ordered = sorted({*listed, *extra_list}, key=lambda s: int(s.rsplit(":", 2)[1]))
        (self.root / "sites.txt").write_text("".join(f"{s} eq-neq == -> !=\n" for s in ordered), encoding="utf-8")

    def merge(self, *extra: str, manifest: str = "manifest.json"):
        return run_script("mutate_merge.py", "--manifest", str(self.run_dir / manifest), "--list",
                          str(self.root / "sites.txt"), "--out-log", str(self.root / "merged.log"),
                          "--out-report", str(self.root / "merged.json"), *extra)

    def two_hosts(self, **kw) -> None:
        self.make_run({"a": [(site(1), "killed"), (site(3), "survived")],
                       "b": [(site(2), "killed"), (site(4), "timeout")]}, **kw)

    def assert_refused(self, proc, line: str) -> None:
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn(line, fail_lines(proc.stdout))
        self.assertFalse((self.root / "merged.log").exists(), "a refused merge wrote a log")

    def test_complete_shards_merge_into_one_log_and_report_with_origins(self) -> None:
        self.two_hosts(methods={"b": method(j="8", goos="windows")})
        proc = self.merge()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        text = (self.root / "merged.log").read_text(encoding="utf-8")
        lines = text.splitlines()
        self.assertTrue(lines[0].startswith("mutate: method select=closure"), lines[0])
        self.assertIn(" j=4,8 ", lines[0])
        self.assertIn(" goos=linux,windows ", lines[0])
        self.assertEqual(lines[1:5], [f"[{i}/4] {site(i)} eq-neq == -> !=: {o} (1.0s)"
                                      for i, o in ((1, "killed"), (2, "killed"), (3, "survived"), (4, "timeout"))])
        self.assertTrue(lines[5].startswith("mutate: 4 of 4 sites run"), lines[5])
        gate = Gate()
        self.assertEqual(len(read_log(self.root / "merged.log", "merged", gate)), 4)
        self.assertEqual(gate.fails, [])
        report = json.loads((self.root / "merged.json").read_text(encoding="utf-8"))
        first = report["mutants"][0]
        self.assertEqual(first["failed"], ["TestX"])
        self.assertEqual(first["origin"]["kind"], "shard")
        self.assertEqual(first["origin"]["host"], "a")
        self.assertEqual(first["origin"]["tree"], TREE)
        self.assertEqual(first["origin"]["method"]["select"], "closure")
        self.assertEqual(report["mutants"][1]["origin"]["goos"], "linux")

    def test_tree_hash_mismatch_fails(self) -> None:
        # Row F25: shards of different trees never merge.
        self.two_hosts(methods={"b": method(tree=OTHER_TREE)})
        self.assert_refused(self.merge(), f"FAIL shard b/chunk-000: tree hash {OTHER_TREE} differs from {TREE} in "
                                          "shard a/chunk-000 (F25)")

    def test_shards_differing_only_in_j_and_goos_merge(self) -> None:
        # Rows F26 and F43: j, the host and goos may differ.
        self.two_hosts(methods={"b": method(j="16", goos="darwin")})
        proc = self.merge()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_any_other_method_field_differing_fails(self) -> None:
        # Row F26: every other field must agree.
        self.two_hosts(methods={"b": method(skip="^TestOther$")})
        self.assert_refused(self.merge(), "FAIL shard b/chunk-000: method field skip=^TestOther$ differs from "
                                          "skip=^TestGeneratedFilesUpToDate$ in shard a/chunk-000 (F26)")

    def test_go_version_differing_fails_naming_both(self) -> None:
        # Row F43: the same Go on every shard.
        self.two_hosts(methods={"b": method(go="go1.27.4")})
        self.assert_refused(self.merge(), "FAIL shard b/chunk-000: Go version go1.27.4 differs from go1.27.5 in "
                                          "shard a/chunk-000 (F43)")

    def test_input_without_a_tree_hash_fails(self) -> None:
        # Row F17 (owner ruling 2026-12-27): every input names its tree; tree=none, another value or no field fails.
        self.two_hosts(methods={"a": method(tree="none"), "b": method(tree="none")})
        self.assert_refused(self.merge(), "FAIL shard a/chunk-000: tree=none is not a tree hash; a run hashes git's "
                                          "blob ids of its tracked files, or refuses to run (F17)")
        no_field = method().replace(f" tree={TREE}", "")
        self.two_hosts(methods={"b": no_field})
        self.assert_refused(self.merge(), "FAIL shard b/chunk-000: tree=(missing) is not a tree hash; a run hashes "
                                          "git's blob ids of its tracked files, or refuses to run (F17)")
        self.two_hosts(extra_list=(site(7),))
        carried = self.root / "carried.log"
        carried.write_text(log_text([(site(7), "killed")], method(tree="A" * 64)), encoding="utf-8")
        self.assert_refused(self.merge("--carried", str(carried)),
                            f"FAIL carried {carried}: tree={'A' * 64} is not a tree hash; a run hashes git's blob ids "
                            "of its tracked files, or refuses to run (F17)")

    def test_site_missing_from_every_shard_fails(self) -> None:
        self.two_hosts(extra_list=(site(9),))
        self.assert_refused(self.merge(), f"FAIL site {site(9)}: no result in any shard or flagged input (F25)")

    def test_site_in_two_shards_fails(self) -> None:
        self.make_run({"a": [(site(1), "killed")], "b": [(site(1), "killed"), (site(2), "survived")]})
        self.assert_refused(self.merge(), f"FAIL site {site(1)}: in a/chunk-000 and in b/chunk-000 (F25)")

    def test_incomplete_shard_fails(self) -> None:
        self.two_hosts(closed=False)
        proc = self.merge()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL chunk a/chunk-000: no closing 'mutate: N of M sites run' line; the run did not finish",
                      fail_lines(proc.stdout))

    def test_manifest_chunk_with_no_log_fails_naming_it(self) -> None:
        # Row F40: a chunk the manifest names is never a silent gap.
        self.two_hosts(no_log=frozenset({"b"}))
        self.assert_refused(self.merge(), "FAIL chunk b/chunk-000: no log b/chunk-000.log (status not started) (F40)")

    def test_failed_chunk_fails(self) -> None:
        self.two_hosts(states={"b": "failed"})
        self.assert_refused(self.merge(), "FAIL chunk b/chunk-000: status failed, not done (F40)")

    def test_a_heartbeat_read_that_meets_a_replace_is_retried(self) -> None:
        # The merge can read a live run's heartbeat and status while the driver replaces them. A refused read is
        # tried again; without that, a live driver is reported gone.
        for name in ("heartbeat.json", "chunk-000.status"):
            for error in (PermissionError, FileNotFoundError):
                with self.subTest(file=name, error=error.__name__):
                    messages, reads = self.running_chunk_read(name, [error] * 3)
                    self.assertEqual(messages, ["chunk b/chunk-000: still running (heartbeat 10 s old): incomplete, "
                                                "not merged (F45)"])
                    self.assertEqual(len(reads), 4)

    def test_heartbeat_read_retries_are_bounded_by_a_count(self) -> None:
        messages, reads = self.running_chunk_read("heartbeat.json", [PermissionError] * 1000)
        self.assertEqual(len(reads), mutate_run_shard.REPLACE_TRIES)
        self.assertEqual(messages, ["chunk b/chunk-000: status running, but the heartbeat is inf s old (over 300 s): "
                                    "the driver is gone, the chunk failed (F45)"])

    def running_chunk_read(self, name: str, errors: list) -> tuple[list[str], list]:
        """chunk_state of a running chunk whose file called name refuses its first reads."""
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-merge-read-")
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        (root / "b").mkdir()
        (root / "b" / "chunk-000.status").write_text(json.dumps({"state": "running"}), encoding="utf-8")
        (root / "b" / "heartbeat.json").write_text(json.dumps({"time": 1000.0}), encoding="utf-8")
        chunk = {"id": "b/chunk-000", "host": "b", "status": "b/chunk-000.status", "log": "b/chunk-000.log"}
        messages: list[str] = []
        gate = mock.Mock(fail=messages.append)
        with refused_reads(name, errors) as reads, mock.patch.object(mutate_run_shard.time, "sleep"):
            self.assertFalse(mutate_merge.chunk_state(root, chunk, 1010.0, 300.0, gate))
        return messages, reads

    def test_running_chunk_is_failed_when_its_heartbeat_is_stale_and_incomplete_when_live(self) -> None:
        # Row F45: a running chunk is never merged; a stale heartbeat names it failed.
        self.two_hosts(states={"b": "running"})
        (self.run_dir / "b" / "heartbeat.json").write_text(json.dumps({"time": 1000.0, "seq": 3}), encoding="utf-8")
        self.assert_refused(self.merge("--now", "1301", "--max-heartbeat-age", "300"),
                            "FAIL chunk b/chunk-000: status running, but the heartbeat is 301 s old (over 300 s): "
                            "the driver is gone, the chunk failed (F45)")
        self.assert_refused(self.merge("--now", "1010", "--max-heartbeat-age", "300"),
                            "FAIL chunk b/chunk-000: still running (heartbeat 10 s old): incomplete, not merged (F45)")

    def test_anomalous_host_is_refused_unless_accepted(self) -> None:
        # Row F41: P2's bad host, 6 invalid of 14, against a clean host.
        bad = [(site(i), "invalid" if i <= 6 else "killed") for i in range(1, 15)]
        good = [(site(i), "killed") for i in range(100, 200)]
        self.make_run({"good": good, "bad": bad})
        self.assert_refused(self.merge(), "FAIL host bad: 6 invalid of 14 results (42.9 %) is anomalous; its results "
                                          "are not merged until the owner or the execution record rules on it (F41)")
        proc = self.merge("--accept-host", "bad")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        report = json.loads((self.root / "merged.json").read_text(encoding="utf-8"))
        self.assertEqual(report["accepted_hosts"], ["bad"])

    def test_carried_input_merges_through_its_flag_and_is_listed(self) -> None:
        # Row F47: a carried log may be of another tree; it fills sites no shard ran and is listed.
        self.two_hosts(extra_list=(site(7),))
        carried = self.root / "carried.log"
        carried.write_text(log_text([(site(7), "killed"), (site(1), "survived")], method(tree=OTHER_TREE)),
                           encoding="utf-8")
        proc = self.merge("--carried", str(carried))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        report = json.loads((self.root / "merged.json").read_text(encoding="utf-8"))
        self.assertEqual(report["carried"], [site(7)])
        by_site = {m["site"]: m for m in report["mutants"]}
        self.assertEqual(by_site[site(1)]["outcome"], "killed", "a shard's result must replace a carried one")
        self.assertEqual(by_site[site(7)]["origin"]["tree"], OTHER_TREE)

    def test_carried_input_without_its_flag_is_refused(self) -> None:
        # Row F47: another tree's results enter only through --carried, never as a re-run.
        self.two_hosts()
        carried = self.root / "carried.log"
        carried.write_text(log_text([(site(1), "survived")], method(tree=OTHER_TREE)), encoding="utf-8")
        self.assert_refused(self.merge("--rerun", str(carried)),
                            f"FAIL rerun {carried}: tree hash {OTHER_TREE} differs from {TREE} in shard a/chunk-000 "
                            "(F25)")

    def test_rerun_input_merges_only_through_its_flag(self) -> None:
        # Row F47: a re-run's method differs (the reference method), so it is refused as a carried input.
        self.two_hosts()
        rerun = self.root / "rerun.log"
        rerun.write_text(log_text([(site(3), "killed")], method(select="module", last="", j="1")), encoding="utf-8")
        self.assert_refused(self.merge("--carried", str(rerun)),
                            f"FAIL carried {rerun}: method field last= differs from "
                            "last=./internal/parity/cmd/paritygen in shard a/chunk-000 (F26)")
        proc = self.merge("--rerun", str(rerun), "--rerun-host", "ref")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        report = json.loads((self.root / "merged.json").read_text(encoding="utf-8"))
        self.assertEqual(report["rerun"], [site(3)])
        self.assertEqual(report["mutants"][2]["origin"]["host"], "ref")

    def test_newest_result_decides(self) -> None:
        # Row F24: a re-run replaces the shard's result, and a later re-run an earlier one.
        self.two_hosts()
        first = self.root / "rerun-1.log"
        second = self.root / "rerun-2.log"
        first.write_text(log_text([(site(3), "killed"), (site(4), "killed")], method(select="module")),
                         encoding="utf-8")
        second.write_text(log_text([(site(4), "survived")], method(select="module")), encoding="utf-8")
        proc = self.merge("--rerun", str(first), "--rerun", str(second))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        lines = (self.root / "merged.log").read_text(encoding="utf-8").splitlines()
        self.assertEqual(lines[3], f"[3/4] {site(3)} eq-neq == -> !=: killed (1.0s)")
        self.assertEqual(lines[4], f"[4/4] {site(4)} eq-neq == -> !=: survived (1.0s)")

    def test_superseding_manifest_needs_no_retired_chunk(self) -> None:
        # Row F47: after --redeal the pulled host's chunks are retired; the old manifest still needs them.
        sites_file = self.root / "sites.txt"
        sites_file.write_text("".join(f"{site(i)} eq-neq == -> !=\n" for i in range(1, 13)), encoding="utf-8")
        src = self.root / "src"
        (src / "model").mkdir(parents=True)
        (src / "model" / "m.go").write_text("package model\n", encoding="utf-8")
        proc = run_script("mutate_shard.py", "plan", "--list", str(sites_file), "--out", str(self.run_dir),
                          "--host", "a:1:linux", "--host", "b:1:linux", "--host", "c:1:linux", "--chunk-size", "2",
                          "--src", str(src))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        old = json.loads((self.run_dir / "manifest.json").read_text(encoding="utf-8"))
        self.finish_chunks([c for c in old["chunks"] if c["host"] != "b"])
        proc = run_script("mutate_shard.py", "redeal", "--manifest", str(self.run_dir / "manifest.json"),
                          "--pull", "b", "--out", str(self.run_dir / "manifest-2.json"), "--chunk-size", "2")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        new = json.loads((self.run_dir / "manifest-2.json").read_text(encoding="utf-8"))
        self.finish_chunks([c for c in new["chunks"] if c["id"] not in {x["id"] for x in old["chunks"]}])
        proc = self.merge(manifest="manifest-2.json")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        proc = self.merge()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("FAIL chunk b/chunk-000: no log b/chunk-000.log (status not started) (F40)",
                      fail_lines(proc.stdout))

    def finish_chunks(self, chunks: list[dict]) -> None:
        """Write a done status and a complete log, every site survived, for each chunk."""
        for c in chunks:
            rows = [(s, "survived") for s in (self.run_dir / c["sites"]).read_text(encoding="utf-8").split()]
            (self.run_dir / c["log"]).write_text(log_text(rows, method()), encoding="utf-8")
            (self.run_dir / c["status"]).write_text(json.dumps({"state": "done"}), encoding="utf-8")


class FlagThresholdTest(unittest.TestCase):
    """Row F41's thresholds, as the owner ruled them (case 7): at least 5 results, at least 3 invalid, and a share
    strictly over 3 times the larger of the others' pooled share and 1 %."""

    @staticmethod
    def shard(host: str, invalid: int, total: int) -> mutate_merge.Input:
        results = [mutate_merge.Result(site(i), "eq-neq", "==", "!=", "invalid" if i < invalid else "killed", "1.0")
                   for i in range(total)]
        return mutate_merge.Input("shard", host, host, {}, results)

    def flagged(self, invalid: int, total: int, others_invalid: int) -> bool:
        shards = [self.shard("h", invalid, total), self.shard("o", others_invalid, 100)]
        return "h" in mutate_merge.flagged_hosts(shards)

    def test_thresholds(self) -> None:
        for others, cases in ((0, ((6, 14, True), (2, 5, False), (3, 5, True), (4, 100, True), (3, 100, False),
                                   (4, 4, False))),
                              (1, ((6, 14, True), (2, 5, False), (3, 5, True), (4, 100, True), (3, 100, False),
                                   (4, 4, False)))):
            for invalid, total, want in cases:
                with self.subTest(others_percent=others, invalid=invalid, total=total):
                    self.assertEqual(self.flagged(invalid, total, others), want)

    def test_host_at_the_pooled_rate_is_not_flagged(self) -> None:
        self.assertFalse(self.flagged(10, 100, 10))


if __name__ == "__main__":
    unittest.main()
