"""Tests of scripts/mutate_run_shard.py (rows F40 and F45 of docs/decisions/0003-MADR-fast-mutation-runs.md, as
amended by dotfiles 0056-MADR-host-lock-for-detached-heavy-jobs.md, rulings HL01, HL16 and HL22).

The runner is a stand-in for `go run ./internal/mutate` that writes a log and a report for its `-only-file`, and
can wait for an event first. The wrapper is a stand-in for `run-heavy --detached`: it records its arguments,
writes the ready file, takes a lock directory (refusing with exit 75 under `--max-wait 0` while it is held), runs
the job as its child and releases the lock. Every wait is for an event (a file appearing or changing); the bound
on each only guards a hang, and the runner's own guard is far above the test's, so no clock decides a case.

A test's cleanup waits for every wrapper it launched to record its end before the directory is removed, so a test
that fails early does not remove it under a running driver.

Before its last signal (the exit record), the stand-in wrapper lets go of everything it holds in
the test's temporary directory: its stdout and stderr (the launcher's `.launch` file) and its working directory. On
Windows an open handle or a working directory keeps a file or directory from being removed, so otherwise the test's
cleanup races the wrapper's exit (WinError 32).
"""
from __future__ import annotations

import contextlib
import io
import json
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest import mock

import mutate_run_shard
from testsupport import refused_reads, run_script

BOUND_S = 60.0
# The runner's guard against a hang: far above every wait of the test, so it ends a runner only after the test has
# already failed on BOUND_S.
RUNNER_BOUND_S = 10 * BOUND_S

RUNNER = r'''
import json, sys, time
from pathlib import Path
cfg = json.loads(Path(sys.argv[1]).read_text())
args = sys.argv[2:]
sites_file = Path(args[args.index("-only-file") + 1])
report = Path(args[args.index("-o") + 1])
chunk = sites_file.name.split(".")[0]
refuse = list(cfg.get("refuse", []))
def read(path):
    if refuse:
        raise {"PermissionError": PermissionError, "FileNotFoundError": FileNotFoundError}[refuse.pop(0)](str(path))
    return path.read_text()
waits = cfg.get("waits", {}).get(chunk)
if waits:
    path, kind = Path(waits["path"]), waits["kind"]
    end = time.monotonic() + cfg.get("bound", 30)
    while time.monotonic() < end:
        if kind == "exists" and path.exists():
            break
        if kind == "seq2" and path.exists():
            try:
                if json.loads(read(path)).get("seq", 0) >= 2:
                    break
            except (ValueError, PermissionError, FileNotFoundError):
                pass  # being replaced by the driver: read it again
        time.sleep(0.02)
    else:
        print("runner: waited out its bound for", path)
        sys.exit(3)
sites = sites_file.read_text().split()
print("mutate: method select=module last= j=1 timeout=20m floor=2m skip= tree=" + "a" * 64 + " goos=linux go=go1.27.5")
for i, s in enumerate(sites, 1):
    print(f"[{i}/{len(sites)}] {s} eq-neq == -> !=: survived (1.0s)")
print(f"mutate: {len(sites)} of {len(sites)} sites run; report {report}")
report.write_text(json.dumps({"mutants": []}))
sys.exit(1 if chunk in cfg.get("fail", []) else 0)
'''

WRAPPER = r'''
import json, os, subprocess, sys, tempfile, time
from pathlib import Path
argv = sys.argv[1:]
cut = argv.index("--")
opts, job = argv[:cut], argv[cut + 1:]
def opt(name):
    return opts[opts.index(name) + 1] if name in opts else None
def let_go():
    # Release the launch file (stdout, stderr) and the test's directory (the working directory) before the last
    # signal, so the test's cleanup never meets an open handle on Windows.
    sys.stdout.flush()
    sys.stderr.flush()
    null = os.open(os.devnull, os.O_RDWR)
    os.dup2(null, 1)
    os.dup2(null, 2)
    os.close(null)
    os.chdir(tempfile.gettempdir())
log = open(opt("--log"), "a")
record = Path(os.environ["STANDIN_RECORD"])
record.mkdir(exist_ok=True)
entry = {"argv": sys.argv[1:], "pid": os.getpid()}
Path(opt("--ready-file")).write_text(json.dumps({"ticket": f"t-{os.getpid()}", "pid": os.getpid()}))
lock = Path(os.environ["STANDIN_LOCK"])
end = time.monotonic() + 60
while True:
    try:
        lock.mkdir()
        break
    except FileExistsError:
        if opt("--max-wait") == "0" or time.monotonic() > end:
            let_go()
            log.write("refused: the run lock is held, exit 75\n")
            log.close()
            record.joinpath(f"{os.getpid()}.json").write_text(json.dumps({**entry, "exit": 75}))
            sys.exit(75)
        time.sleep(0.02)
child = subprocess.Popen(job, stdout=log, stderr=log)
entry["child"] = child.pid
(record / f"{os.getpid()}.json").write_text(json.dumps(entry))
code = child.wait()
hold = os.environ.get("STANDIN_HOLD")
while hold and not Path(hold).exists() and time.monotonic() < end:
    time.sleep(0.02)
lock.rmdir()
log.write(f"exit {code}\n")
log.close()
let_go()
entry["exit"] = code
(record / f"{os.getpid()}.json").write_text(json.dumps(entry))
'''


def wait_for(check, what: str) -> None:
    """Wait for an event; the bound only guards a hang."""
    end = time.monotonic() + BOUND_S
    while time.monotonic() < end:
        if check():
            return
        time.sleep(0.02)
    raise AssertionError(f"{what} did not happen within {BOUND_S:.0f} s")


def state(path: Path) -> str | None:
    try:
        return json.loads(path.read_text(encoding="utf-8")).get("state")
    except (OSError, ValueError):
        return None


class RunShardTest(unittest.TestCase):
    """The driver and its launcher, with stand-ins for the runner and the wrapping command."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-run-shard-")
        self.addCleanup(tmp.cleanup)
        # Runs after a test's own cleanups (which release its runners) and before the directory is removed.
        self.launched = 0
        self.addCleanup(self.await_wrappers)
        self.root = Path(tmp.name)
        (self.root / "runner.py").write_text(RUNNER, encoding="utf-8")
        (self.root / "wrapper.py").write_text(WRAPPER, encoding="utf-8")
        (self.root / "src" / "model").mkdir(parents=True)
        (self.root / "src" / "model" / "m.go").write_text("package model\n", encoding="utf-8")
        self.lock = self.root / "lock"
        self.record = self.root / "record"
        # An empty DEV_HOST_DETACH_DIR means no root was handed over, whatever this process's environment says.
        self.env = {"STANDIN_LOCK": str(self.lock), "STANDIN_RECORD": str(self.record), "DEV_HOST_DETACH_DIR": ""}

    def plan(self, name: str, sites: int = 4) -> Path:
        out = self.root / name
        lst = self.root / f"{name}.txt"
        lst.write_text("".join(f"model/m.go:{i}:5 eq-neq == -> !=\n" for i in range(1, sites + 1)), encoding="utf-8")
        proc = run_script("mutate_shard.py", "plan", "--list", str(lst), "--out", str(out), "--host", "h:1:linux",
                          "--chunk-size", "2", "--src", str(self.root / "src"))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        return out / "manifest.json"

    def runner(self, cfg: dict) -> list[str]:
        path = self.root / f"runner-{len(list(self.root.glob('runner-*.json')))}.json"
        path.write_text(json.dumps({"bound": RUNNER_BOUND_S, **cfg}), encoding="utf-8")
        return [sys.executable, str(self.root / "runner.py"), str(path)]

    def launch(self, manifest: Path, runner: list[str], *extra: str, env: dict[str, str] | None = None):
        full = {**self.env, **(env or {})}
        proc = run_script("mutate_run_shard.py", "launch", "--manifest", str(manifest), "--host", "h",
                          "--wrap", json.dumps([sys.executable, str(self.root / "wrapper.py")]),
                          "--heartbeat-s", "0.05", "--ready-timeout", str(BOUND_S), *extra, "--", *runner,
                          cwd=self.root, env=full)
        self.launched += proc.returncode == 0
        return proc

    def records(self) -> list[dict]:
        """The stand-in wrapper's records; one it is still writing counts as not there yet."""
        out = []
        for p in sorted(self.record.glob("*.json")):
            try:
                out.append(json.loads(p.read_text(encoding="utf-8")))
            except (OSError, ValueError):
                continue
        return out

    def await_wrappers(self) -> None:
        wait_for(lambda: sum("exit" in r for r in self.records()) >= self.launched, "every wrapper ending")

    def release(self, path: Path) -> None:
        path.write_text("go", encoding="utf-8")

    def test_failed_chunk_does_not_stop_the_next(self) -> None:
        # Row F40: one driver runs every chunk in order and goes on after a failed one.
        manifest = self.plan("run")
        runner = self.runner({"fail": ["chunk-000"]})
        proc = run_script("mutate_run_shard.py", "drive", "--manifest", str(manifest), "--host", "h",
                          "--heartbeat-s", "0.05", "--", *runner)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        run = manifest.parent
        self.assertEqual(state(run / "h" / "chunk-000.status"), "failed")
        self.assertEqual(state(run / "h" / "chunk-001.status"), "done")
        self.assertIn("mutate: 2 of 2 sites run", (run / "h" / "chunk-001.log").read_text(encoding="utf-8"))

    def test_detached_driver_outlives_its_launcher_and_beats(self) -> None:
        # Row F45: the launcher returns at the ready file; the driver goes on, writes its pid and refreshes its
        # heartbeat while a chunk runs.
        manifest = self.plan("run")
        run = manifest.parent
        go = self.root / "go"
        self.addCleanup(self.release, go)
        runner = self.runner({"waits": {"chunk-000": {"path": str(run / "h" / "heartbeat.json"), "kind": "seq2"},
                                        "chunk-001": {"path": str(go), "kind": "exists"}}})
        proc = self.launch(manifest, runner)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("MUTATE-RUN-SHARD-READY", proc.stdout)
        wait_for(lambda: state(run / "h" / "chunk-001.status") == "running", "chunk-001 starting")
        self.release(go)
        wait_for(lambda: state(run / "h" / "chunk-001.status") == "done", "chunk-001 finishing after the launcher")
        self.assertEqual(state(run / "h" / "chunk-000.status"), "done", "the heartbeat did not refresh")
        pid = (run / "h" / "driver.pid").read_text(encoding="utf-8").strip()
        self.assertTrue(pid.isdigit(), pid)
        wait_for(lambda: any("exit" in r for r in self.records()), "the wrapper ending")
        self.assertEqual(self.records()[0]["child"], int(pid), "the driver is not the wrapper's child")

    def test_driver_runs_only_under_its_wrapping_command(self) -> None:
        # Rulings HL01 and HL16: the host lock is the wrapper's run lock; a handed-over root is named.
        manifest = self.plan("run", sites=2)
        detach = self.root / "handed.detached"
        detach.mkdir()
        proc = self.launch(manifest, self.runner({}), "--label", "shard h", "--timeout", "99", "--max-wait", "5",
                           env={"DEV_HOST_DETACH_DIR": str(detach)})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        wait_for(lambda: any("exit" in r for r in self.records()), "the wrapper ending")
        rec = self.records()[0]
        argv = rec["argv"]
        cut = argv.index("--")
        opts = argv[:cut]
        self.assertEqual(opts[:3], ["--detached", "--label", "shard h"])
        values = {opts[i]: opts[i + 1] for i in range(1, len(opts) - 1, 2)}
        self.assertEqual(Path(values["--ready-file"]).parent, detach)
        self.assertEqual(Path(values["--log"]).parent, detach)
        self.assertEqual(values["--timeout"], "99")
        self.assertEqual(values["--max-wait"], "5")
        self.assertEqual(Path(values["--work-root"]).resolve(), self.root.resolve())
        self.assertEqual(values["--retain"], "259200")
        self.assertIn("drive", argv[cut + 1:])
        pid = (manifest.parent / "h" / "driver.pid").read_text(encoding="utf-8").strip()
        self.assertEqual(rec["child"], int(pid))
        self.assertEqual(rec["exit"], 0)

    def test_second_driver_on_a_held_host_never_starts_under_max_wait_0(self) -> None:
        # Ruling HL22: the second detached job queues behind the first; with --max-wait 0 its wrapper refuses.
        first = self.plan("one", sites=2)
        second = self.plan("two", sites=2)
        hold = self.root / "hold"
        self.addCleanup(self.release, hold)
        proc = self.launch(first, self.runner({"waits": {"chunk-000": {"path": str(hold), "kind": "exists"}}}))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        wait_for(lambda: state(first.parent / "h" / "chunk-000.status") == "running", "the first driver running")
        proc = self.launch(second, self.runner({}), "--max-wait", "0")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        logs = list((second.parent / "h").glob("wrapper-*.log"))
        self.assertEqual(len(logs), 1, logs)
        wait_for(lambda: "exit 75" in logs[0].read_text(encoding="utf-8"), "the second wrapper refusing")
        self.assertFalse((second.parent / "h" / "chunk-000.status").exists(), "the second driver started")
        self.assertFalse((second.parent / "h" / "driver.pid").exists(), "the second driver started")
        self.release(hold)
        wait_for(lambda: state(first.parent / "h" / "chunk-000.status") == "done", "the first driver finishing")
        wait_for(lambda: any(r.get("exit") == 0 for r in self.records()), "the first wrapper ending")

    def test_a_refused_heartbeat_read_does_not_fail_the_chunk(self) -> None:
        # On Windows a read that meets the driver's replace of heartbeat.json raises PermissionError; elsewhere a
        # reader may see the file missing. The stand-in runner's first two reads raise, by injection.
        manifest = self.plan("run", sites=2)
        run = manifest.parent
        runner = self.runner({"refuse": ["PermissionError", "FileNotFoundError"],
                              "waits": {"chunk-000": {"path": str(run / "h" / "heartbeat.json"), "kind": "seq2"}}})
        proc = run_script("mutate_run_shard.py", "drive", "--manifest", str(manifest), "--host", "h",
                          "--heartbeat-s", "0.05", "--", *runner)
        log = (run / "h" / "chunk-000.log").read_text(encoding="utf-8")
        self.assertEqual(state(run / "h" / "chunk-000.status"), "done", log)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_cleanup_waits_for_the_wrapper_of_a_test_that_ended_early(self) -> None:
        # A test that fails between its launch and its own wait must not remove the directory while the wrapper still
        # holds its log there (WinError 32). The wrapper is held until the cleanup's wait releases it.
        outer = tempfile.TemporaryDirectory(prefix="test-mutate-hold-")
        self.addCleanup(outer.cleanup)
        hold = Path(outer.name) / "hold"
        self.addCleanup(self.release, hold)
        at_removal: list[list] = []
        real_wait_for = wait_for

        def releasing_wait_for(check, what: str) -> None:
            if what == "every wrapper ending":
                self.release(hold)
            real_wait_for(check, what)

        class Probe(RunShardTest):
            def setUp(probe) -> None:
                real_cleanup = tempfile.TemporaryDirectory.cleanup

                def observed(tmp) -> None:
                    at_removal.append([r.get("exit") for r in probe.records()])
                    real_cleanup(tmp)

                with mock.patch.object(tempfile.TemporaryDirectory, "cleanup", observed):
                    super().setUp()
                probe.env["STANDIN_HOLD"] = str(hold)

            def probe(probe) -> None:
                proc = probe.launch(probe.plan("run", sites=2), probe.runner({}))
                probe.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

        result = unittest.TestResult()
        with mock.patch(f"{__name__}.wait_for", releasing_wait_for):
            Probe("probe").run(result)
        self.assertEqual((result.errors, result.failures), ([], []))
        self.assertEqual(at_removal, [[0]], "the directory was removed while the wrapper was still running")

    def test_launch_refuses_a_bad_wrap_and_a_zero_timeout(self) -> None:
        manifest = self.plan("run", sites=2)
        full = dict(self.env)
        proc = run_script("mutate_run_shard.py", "launch", "--manifest", str(manifest), "--host", "h",
                          "--timeout", "0", "--", "x", cwd=self.root, env=full)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        proc = run_script("mutate_run_shard.py", "launch", "--manifest", str(manifest), "--host", "zz", "--", "x",
                          cwd=self.root, env=full)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)


class WaitReadyTest(unittest.TestCase):
    """The launcher's read of the ready file, against a read refused while the file is being replaced."""

    def test_a_refused_ready_read_is_read_again(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-ready-")
        self.addCleanup(tmp.cleanup)
        ready = Path(tmp.name) / "ready.json"
        ready.write_text('{"ticket": "t-1"}', encoding="utf-8")
        for error in (PermissionError, FileNotFoundError):
            with self.subTest(error.__name__):
                with refused_reads(ready.name, [error]) as reads:
                    try:
                        data = mutate_run_shard.wait_ready(ready, None, time.monotonic() + BOUND_S)
                    except OSError as err:
                        self.fail(f"the launcher gave up on a refused read: {err!r}")
                self.assertEqual((data, len(reads)), ({"ticket": "t-1"}, 2))


class WriteJsonTest(unittest.TestCase):
    """write_json against a replace that Windows refuses while a reader holds the target (the review of FM1)."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-write-json-")
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / "status.json"

    def refusing(self, times: int):
        calls = []

        def replace(src, dst) -> None:
            calls.append(dst)
            if len(calls) <= times:
                raise PermissionError(13, "The process cannot access the file", str(dst))
            Path(src).replace(dst)
        return replace, calls

    def test_permission_error_is_retried_until_the_replace_lands(self) -> None:
        replace, calls = self.refusing(3)
        mutate_run_shard.write_json(self.path, {"state": "done"}, replace=replace)
        self.assertEqual(len(calls), 4)
        self.assertEqual(json.loads(self.path.read_text(encoding="utf-8")), {"state": "done"})

    def test_retries_are_bounded_by_a_count(self) -> None:
        replace, calls = self.refusing(10 ** 6)
        with mock.patch.object(mutate_run_shard.time, "sleep"):
            with self.assertRaises(PermissionError):
                mutate_run_shard.write_json(self.path, {"state": "done"}, replace=replace)
        self.assertEqual(len(calls), mutate_run_shard.REPLACE_TRIES)
        self.assertFalse(self.path.exists())


class HeartbeatTest(unittest.TestCase):
    """The heartbeat thread outlives a write that fails (the review of FM1)."""

    def test_a_failed_write_does_not_end_the_heartbeat(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-heartbeat-")
        self.addCleanup(tmp.cleanup)
        writes: list[str] = []
        third = threading.Event()

        def flaky(path: Path, data: dict, replace=None) -> None:
            writes.append(data["state"])
            if len(writes) == 2:
                raise PermissionError(13, "held by a reader", str(path))
            if len(writes) == 3:
                third.set()

        beat = mutate_run_shard.Heartbeat(Path(tmp.name) / "heartbeat.json", 0.01)
        err = io.StringIO()
        with mock.patch.object(mutate_run_shard, "write_json", flaky), contextlib.redirect_stderr(err):
            beat.start()
            # An event wait: the third write, or the thread's end; the bound only guards a hang.
            end = time.monotonic() + BOUND_S
            while not third.is_set() and beat.thread.is_alive() and time.monotonic() < end:
                third.wait(0.02)
            alive = beat.thread.is_alive()
            beat.stop()
        self.assertTrue(third.is_set(), f"the heartbeat stopped after a failed write (thread alive: {alive})")
        self.assertEqual(beat.missed, 1)
        self.assertIn("heartbeat", err.getvalue())


if __name__ == "__main__":
    unittest.main()
