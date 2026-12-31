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

The Windows fallback, a one-shot scheduled task when breakaway is refused, is tested twice (the dated deviation of
2026-12-30 in docs/decisions/0003-PLAN-fast-mutation-runs.md): on Windows the launch tests run again with each
launcher inside a job object that refuses breakaway, as on GitHub's runner, through the real Task Scheduler; on every
OS through a stand-in for `schtasks` that starts the task's action from its definition with a scrubbed environment.

A launcher that is killed leaves its task and spec; the next launch sweeps them (pass 2 of the same deviation). A
launch is live while it holds the lock on its owner file, so the tests decide live and stale by a process holding
that lock or having been killed, never by a time.
"""
from __future__ import annotations

import contextlib
import io
import json
import os
import re
import shlex
import subprocess
import sys
import tempfile
import threading
import time
import types
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path
from unittest import mock

import mutate_run_shard
from testsupport import SCRIPTS, refused_reads, run_script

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

        class Probe(type(self)):  # the class running this test, so the job variant launches in its job too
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

    def test_a_task_that_never_starts_is_named_and_removed(self) -> None:
        # The fallback's task is registered but never runs (no interactive session, a policy): the launch names it,
        # deletes the task and removes the unread spec, so a trampoline that starts later runs nothing.
        manifest = self.plan("run", sites=2)
        specs = self.root / "specs"
        specs.mkdir()
        sched = StandInScheduler(run=False)

        def spawn(argv: list[str], cwd: Path, out_path: Path):
            out_path.write_text("breakaway refused (injected)\n", encoding="utf-8")
            return mutate_run_shard.schedule_once(argv, cwd, out_path, schtasks=sched, specs=specs)

        out = io.StringIO()
        with mock.patch.object(mutate_run_shard, "spawn_detached", spawn), mock.patch.dict(os.environ, self.env), \
                contextlib.redirect_stdout(out), contextlib.chdir(self.root):
            code = mutate_run_shard.main(["launch", "--manifest", str(manifest), "--host", "h", "--wrap",
                                          json.dumps([sys.executable, str(self.root / "wrapper.py")]),
                                          "--ready-timeout", "0", "--", *self.runner({})])
        self.assertEqual(code, 1, out.getvalue())
        [name] = sched.tasks
        self.assertIn(f"the scheduled task {name} never started", out.getvalue())
        self.assertIn(["/Delete", "/F", "/TN", name], sched.calls)
        self.assertEqual(sorted(p.name for p in specs.iterdir()), [])
        proc = run_script("mutate_run_shard.py", "task-start", "--spec", sched.spec_of(name), cwd=self.root,
                          env=self.env)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        self.assertEqual(self.records(), [], "a trampoline started after the launcher gave up ran the wrapper")

    def test_launch_refuses_a_bad_wrap_and_a_zero_timeout(self) -> None:
        manifest = self.plan("run", sites=2)
        full = dict(self.env)
        proc = run_script("mutate_run_shard.py", "launch", "--manifest", str(manifest), "--host", "h",
                          "--timeout", "0", "--", "x", cwd=self.root, env=full)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        proc = run_script("mutate_run_shard.py", "launch", "--manifest", str(manifest), "--host", "zz", "--", "x",
                          cwd=self.root, env=full)
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)


@unittest.skipUnless(os.name == "nt", "job objects are Windows only; the fallback is tested on every OS below")
class RunShardNoBreakawayTest(RunShardTest):
    """The launch tests again, each launcher inside a job object that refuses breakaway (scripts/no_breakaway_job.py),
    as every step of GitHub's Windows runner is. Breakaway fails there with WinError 5, so each launch must take the
    scheduled-task fallback, and must leave no task registered (the dated deviation of 2026-12-30, CI's breakaway)."""

    test_failed_chunk_does_not_stop_the_next = None
    test_a_refused_heartbeat_read_does_not_fail_the_chunk = None
    test_a_task_that_never_starts_is_named_and_removed = None
    test_launch_refuses_a_bad_wrap_and_a_zero_timeout = None

    job: tuple[str, ...] = ()  # the harness's options: none is one job that refuses breakaway

    def launch(self, manifest: Path, runner: list[str], *extra: str, env: dict[str, str] | None = None):
        full = {**self.env, **(env or {})}
        before = set(self.root.rglob("*.launch"))
        proc = run_script("no_breakaway_job.py", *self.job, "--", sys.executable, str(SCRIPTS / "mutate_run_shard.py"),
                          "launch", "--manifest", str(manifest), "--host", "h",
                          "--wrap", json.dumps([sys.executable, str(self.root / "wrapper.py")]),
                          "--heartbeat-s", "0.05", "--ready-timeout", str(BOUND_S), *extra, "--", *runner,
                          cwd=self.root, env=full)
        self.launched += proc.returncode == 0
        new = sorted(set(self.root.rglob("*.launch")) - before)
        self.assertEqual(len(new), 1, new)
        text = new[0].read_text(encoding="utf-8", errors="replace")
        task = re.search(r"scheduled task (mutate-run-shard-\d+)", text)
        self.assertIsNotNone(task, f"the launch did not take the scheduled-task fallback: {text}{proc.stderr}")
        query = subprocess.run(["schtasks", "/Query", "/TN", task.group(1)], capture_output=True, text=True,
                               check=False)
        self.assertNotEqual(query.returncode, 0, f"the scheduled task {task.group(1)} was left registered")
        return proc


@unittest.skipUnless(os.name == "nt", "job objects are Windows only; the decision is tested on every OS below")
class RunShardNestedJobTest(RunShardNoBreakawayTest):
    """The launch tests in a nested pair of jobs: the outer refuses breakaway, the inner allows it. The breakaway
    start succeeds there and leaves only the inner job, so the launcher must see that its wrapper is still in a job
    and take the scheduled-task fallback (the dated deviation of 2026-12-30, the nested job)."""

    job = ("--nested",)


class StandInChild:
    """A suspended process: records what is done to it."""

    def __init__(self, calls: list[str], code: int | None = None, kill_error: OSError | None = None) -> None:
        self.pid = 4321
        self.calls = calls
        self.code = code
        self.kill_error = kill_error

    def poll(self) -> int | None:
        return self.code

    def kill(self) -> None:
        self.calls.append("kill")
        if self.kill_error:
            raise self.kill_error

    def wait(self) -> None:
        self.calls.append("wait")


class StartBreakawayTest(unittest.TestCase):
    """The breakaway start on every OS, with stand-ins for the Windows calls: the wrapper starts suspended and runs
    only when it is verified to be in no job; otherwise it is ended unrun and the caller takes the task."""

    def setUp(self) -> None:
        self.calls: list[str] = []
        self.flags = 0
        self.out = io.StringIO()

    def start(self, inside: object = False, resume_error: OSError | None = None, refused: bool = False, **child):
        stand_in = StandInChild(self.calls, **child)

        def popen(argv, **kwargs):
            if refused:
                raise OSError(5, "Access is denied (injected)")
            self.flags = kwargs["creationflags"]
            self.calls.append("start")
            return stand_in

        def in_job(pid: int) -> bool:
            self.calls.append(f"query {pid}")
            if isinstance(inside, BaseException):
                raise inside
            return inside

        def resume(pid: int) -> None:
            self.calls.append(f"resume {pid}")
            if resume_error:
                raise resume_error

        got = mutate_run_shard.start_breakaway(["x"], Path("."), self.out, popen=popen, in_job=in_job, resume=resume)
        self.assertIn(got, (None, stand_in))
        return got

    def test_a_wrapper_in_no_job_is_resumed_after_the_query(self) -> None:
        self.assertIsNotNone(self.start())
        self.assertEqual(self.calls, ["start", "query 4321", "resume 4321"])
        self.assertEqual(self.flags, 0x01000000 | 0x00000008 | 0x00000200 | 0x00000004)
        self.assertEqual(self.out.getvalue(), "")

    def test_a_wrapper_still_in_a_job_is_ended_unrun(self) -> None:
        self.assertIsNone(self.start(inside=True))
        self.assertEqual(self.calls, ["start", "query 4321", "kill", "wait"])
        self.assertIn("still in a job", self.out.getvalue())

    def test_a_failed_query_ends_the_wrapper_unrun(self) -> None:
        self.assertIsNone(self.start(inside=OSError("query refused (injected)")))
        self.assertEqual(self.calls, ["start", "query 4321", "kill", "wait"])
        self.assertIn("query refused (injected)", self.out.getvalue())

    def test_a_failed_resume_ends_the_wrapper(self) -> None:
        self.assertIsNone(self.start(resume_error=OSError("resume refused (injected)")))
        self.assertEqual(self.calls, ["start", "query 4321", "resume 4321", "kill", "wait"])
        self.assertIn("resume refused (injected)", self.out.getvalue())

    def test_a_wrapper_that_died_suspended_is_not_resumed(self) -> None:
        self.assertIsNone(self.start(code=1))
        self.assertEqual(self.calls, ["start", "query 4321", "kill", "wait"])
        self.assertIn("ended while suspended", self.out.getvalue())

    def test_a_refused_breakaway_starts_nothing(self) -> None:
        self.assertIsNone(self.start(refused=True))
        self.assertEqual(self.calls, [])
        self.assertIn("breakaway refused", self.out.getvalue())

    def test_an_interrupt_leaves_no_suspended_wrapper(self) -> None:
        with self.assertRaises(KeyboardInterrupt):
            self.start(inside=KeyboardInterrupt())
        self.assertEqual(self.calls, ["start", "query 4321", "kill", "wait"])

    def test_a_wrapper_that_cannot_be_ended_is_an_error(self) -> None:
        with self.assertRaisesRegex(OSError, "terminate refused"):
            self.start(inside=True, kill_error=OSError("terminate refused (injected)"))

    def test_on_windows_only_an_abandoned_start_takes_the_task(self) -> None:
        for child in ("the child", None):
            with self.subTest(child=child), tempfile.TemporaryDirectory(prefix="test-mutate-spawn-") as tmp:
                out = Path(tmp) / "w.launch"
                with mock.patch.object(mutate_run_shard, "os", types.SimpleNamespace(name="nt", environ={})), \
                        mock.patch.object(mutate_run_shard, "start_breakaway", lambda *a: child), \
                        mock.patch.object(mutate_run_shard, "schedule_once", lambda *a: "the task"):
                    got = mutate_run_shard.spawn_detached(["x"], Path(tmp), out)
                self.assertEqual(got, child or "the task")


@unittest.skipUnless(os.name == "nt", "the real thread resume is Windows only")
class ResumeProcessTest(unittest.TestCase):
    def test_a_suspended_process_runs_once_resumed(self) -> None:
        proc = subprocess.Popen([sys.executable, "-c", "raise SystemExit(5)"], creationflags=0x00000004)
        self.addCleanup(proc.wait)
        self.addCleanup(proc.kill)
        mutate_run_shard.resume_process(proc.pid)
        self.assertEqual(proc.wait(timeout=BOUND_S), 5)

    def test_a_process_that_is_not_suspended_is_an_error(self) -> None:
        proc = subprocess.Popen([sys.executable, "-c", "import sys; sys.stdin.read()"], stdin=subprocess.PIPE)
        self.addCleanup(proc.communicate)
        with self.assertRaisesRegex(OSError, "no suspended thread"):
            mutate_run_shard.resume_process(proc.pid)


# The environment a scheduled task's process starts with: none of the launcher's own variables.
SCRUBBED_KEYS = ("PATH", "SYSTEMROOT", "SystemRoot")

PROBE = r'''
import json, os, sys
from pathlib import Path
Path(sys.argv[1]).write_text(json.dumps({"marker": os.environ.get("SHARD_TEST_MARKER"), "cwd": os.getcwd()}))
print("probe-output")
'''


class StandInScheduler:
    """Stands in for `schtasks`: records every call, keeps each task's definition, and on `/Run` starts the task's
    action as Task Scheduler does, from its definition, in its working directory, with a scrubbed environment."""

    NS = "{http://schemas.microsoft.com/windows/2004/02/mit/task}"

    def __init__(self, refuse: str | None = None, run: bool = True) -> None:
        self.refuse = refuse
        self.run = run
        self.calls: list[list[str]] = []
        self.tasks: dict[str, ET.Element] = {}
        self.procs: list[subprocess.Popen] = []
        self.deleted: set[str] = set()

    def __call__(self, args: list[str]) -> subprocess.CompletedProcess:
        self.calls.append(list(args))
        if args[0] == self.refuse:
            return subprocess.CompletedProcess(args, 1, "", f"ERROR: {args[0]} refused (injected)")
        name = args[args.index("/TN") + 1]
        if args[0] in ("/Delete", "/Query"):
            if name not in self.tasks or name in self.deleted:
                return subprocess.CompletedProcess(args, 1, "", "ERROR: no such task")
            if args[0] == "/Delete":
                self.deleted.add(name)
        elif args[0] == "/Create":
            self.tasks[name] = ET.fromstring(Path(args[args.index("/XML") + 1]).read_bytes())
        elif args[0] == "/Run" and self.run:
            command, arguments, workdir = (self.find(name, tag).text for tag in ("Command", "Arguments",
                                                                                 "WorkingDirectory"))
            line = f'"{command}" {arguments}' if os.name == "nt" else [command, *shlex.split(arguments)]
            env = {k: os.environ[k] for k in SCRUBBED_KEYS if k in os.environ}
            self.procs.append(subprocess.Popen(line, cwd=workdir, env=env, stdin=subprocess.DEVNULL,
                                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL))
        return subprocess.CompletedProcess(args, 0, "SUCCESS", "")

    def find(self, name: str, tag: str) -> ET.Element:
        found = self.tasks[name].find(f".//{self.NS}{tag}")
        if found is None:
            raise AssertionError(f"task {name} has no {tag}")
        return found

    def spec_of(self, name: str) -> str:
        args = shlex.split(self.find(name, "Arguments").text, posix=os.name != "nt")
        return args[args.index("--spec") + 1].strip('"')

    def wait(self) -> None:
        for proc in self.procs:
            proc.wait(timeout=BOUND_S)


class ScheduledStartTest(unittest.TestCase):
    """The scheduled-task fallback on every OS, through a stand-in for `schtasks` (row F45, the dated deviation of
    2026-12-30 in docs/decisions/0003-PLAN-fast-mutation-runs.md)."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-task-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.specs = self.root / "specs"
        self.specs.mkdir()
        self.cwd = self.root / "launch cwd"  # a space, so the definition's quoting is exercised
        self.cwd.mkdir()
        self.out = self.root / "wrapper.log.launch"
        self.out.write_text("breakaway refused (injected)\n", encoding="utf-8")
        (self.root / "probe.py").write_text(PROBE, encoding="utf-8")
        self.result = self.root / "result.json"

    def schedule(self, sched: StandInScheduler, **env: str):
        argv = [sys.executable, str(self.root / "probe.py"), str(self.result)]
        started = mutate_run_shard.schedule_once(argv, self.cwd, self.out, env={**os.environ, **env},
                                                 schtasks=sched, specs=self.specs)
        self.addCleanup(sched.wait)
        return started

    def test_a_scheduled_start_carries_the_environment_cwd_and_output(self) -> None:
        sched = StandInScheduler()
        started = self.schedule(sched, SHARD_TEST_MARKER="from-the-launcher")
        wait_for(self.result.exists, "the scheduled wrapper running")
        sched.wait()
        seen = json.loads(self.result.read_text(encoding="utf-8"))
        self.assertEqual(seen["marker"], "from-the-launcher", "the launcher's environment did not reach the wrapper")
        self.assertEqual(Path(seen["cwd"]).resolve(), self.cwd.resolve())
        log = self.out.read_text(encoding="utf-8")
        self.assertTrue(log.startswith("breakaway refused (injected)\n"), log)
        self.assertIn("probe-output", log, "the wrapper's output did not reach the .launch file")
        self.assertTrue(started.finish(), "a task that ran counted as never started")
        self.assertEqual(sorted(p.name for p in self.specs.iterdir()), [], "the spec or the definition was left")

    def test_the_scheduled_task_is_deleted_on_every_path(self) -> None:
        for run in (True, False):
            with self.subTest(task_runs=run):
                sched = StandInScheduler(run=run)
                started = self.schedule(sched)
                if run:
                    wait_for(self.result.exists, "the scheduled wrapper running")
                    sched.wait()
                self.assertEqual(started.finish(), run)
                self.assertIn(["/Delete", "/F", "/TN", started.name], sched.calls)
                self.assertEqual(sorted(p.name for p in self.specs.iterdir()), [])
                self.result.unlink(missing_ok=True)

    def test_the_task_definition_runs_on_battery_without_a_limit(self) -> None:
        sched = StandInScheduler(run=False)
        started = self.schedule(sched)
        self.addCleanup(started.finish)
        settings = {tag: sched.find(started.name, tag).text for tag in
                    ("DisallowStartIfOnBatteries", "StopIfGoingOnBatteries", "ExecutionTimeLimit", "LogonType",
                     "RunLevel")}
        self.assertEqual(settings, {"DisallowStartIfOnBatteries": "false", "StopIfGoingOnBatteries": "false",
                                    "ExecutionTimeLimit": "PT0S", "LogonType": "InteractiveToken",
                                    "RunLevel": "LeastPrivilege"})
        self.assertIsNone(sched.tasks[started.name].find(f"{sched.NS}Triggers"), "a one-shot task needs no trigger")
        self.assertEqual(sched.find(started.name, "Command").text, sys.executable)

    def test_a_failed_write_of_the_spec_or_the_definition_leaves_nothing(self) -> None:
        # The spec holds the whole environment: a write that fails part way must not leave it.
        def half_dump(data, fh) -> None:
            fh.write("{")
            raise OSError(28, "No space left on device (injected)")

        real_write_text = Path.write_text

        def no_definition(path: Path, *args, **kwargs):
            if path.suffix == ".xml":
                real_write_text(path, "<", encoding="utf-8")
                raise OSError(28, "No space left on device (injected)")
            return real_write_text(path, *args, **kwargs)

        for name, patch in (("spec", mock.patch.object(mutate_run_shard.json, "dump", half_dump)),
                            ("definition", mock.patch.object(Path, "write_text", no_definition))):
            with self.subTest(failed=name):
                sched = StandInScheduler(run=False)
                with patch, self.assertRaises(OSError):
                    self.schedule(sched)
                self.assertEqual(sorted(p.name for p in self.specs.iterdir()), [])
                self.assertEqual(sched.calls, [])

    def test_a_refused_scheduler_leaves_nothing(self) -> None:
        for step in ("/Create", "/Run"):
            with self.subTest(refused=step):
                sched = StandInScheduler(refuse=step)
                with self.assertRaises(mutate_run_shard.UsageError) as caught:
                    self.schedule(sched)
                self.assertIn(f"schtasks {step} exited 1", str(caught.exception))
                self.assertEqual(sorted(p.name for p in self.specs.iterdir()), [])
                deleted = [c for c in sched.calls if c[0] == "/Delete"]
                self.assertEqual(len(deleted), 1 if step == "/Run" else 0, sched.calls)
                self.assertFalse(self.result.exists())


# A launcher that schedules a task and then waits to be killed. argv: the scripts' directory, the specs directory,
# the directory to work in, and `real` to register the task with the real Task Scheduler. The task is never run.
LAUNCHER = r'''
import subprocess, sys
from pathlib import Path
sys.path.insert(0, sys.argv[1])
import mutate_run_shard

def scheduler(args):
    if sys.argv[4:] == ["real"] and args[0] != "/Run":
        return mutate_run_shard.run_schtasks(args)
    return subprocess.CompletedProcess(args, 0, "", "")

started = mutate_run_shard.schedule_once([sys.executable, "-c", "pass"], Path(sys.argv[3]),
                                         Path(sys.argv[3]) / "killed.launch", schtasks=scheduler,
                                         specs=Path(sys.argv[2]))
print(started.name, flush=True)
sys.stdin.read()
'''


class SweepCase(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="test-mutate-sweep-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.specs = self.root / "mutate-run-shard"
        self.specs.mkdir()

    def launcher(self, *mode: str) -> tuple[str, subprocess.Popen]:
        """A launcher process holding a scheduled task it has not finished; returns the task's name."""
        proc = subprocess.Popen([sys.executable, "-c", LAUNCHER, str(SCRIPTS), str(self.specs), str(self.root),
                                 *mode], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.addCleanup(self.kill, proc)
        name = proc.stdout.readline().strip()
        self.assertRegex(name, r"^mutate-run-shard-\d+$")
        return name, proc

    @staticmethod
    def kill(proc: subprocess.Popen) -> None:
        proc.kill()
        proc.wait(timeout=BOUND_S)
        proc.stdin.close()
        proc.stdout.close()

    def files(self) -> list[str]:
        return sorted(p.name for p in self.specs.iterdir())

    def plant(self, name: str, *suffixes: str) -> None:
        for suffix in suffixes:
            (self.specs / f"{name}{suffix}").write_text("{}", encoding="utf-8")


class SweepTest(SweepCase):
    """The sweep of what a killed launcher left, on every OS through the stand-in for `schtasks`."""

    def test_a_live_launch_is_left_alone_and_a_killed_one_is_swept(self) -> None:
        live, _ = self.launcher()
        dead, proc = self.launcher()
        sched = StandInScheduler()
        sched.tasks = {live: ET.Element("Task"), dead: ET.Element("Task")}
        both = self.files()
        self.assertIn(f"{dead}.json", both)
        mutate_run_shard.sweep_stale(self.specs, schtasks=sched)
        self.assertEqual((self.files(), sched.calls), (both, []), "a live launch's spec or task was touched")
        self.kill(proc)
        mutate_run_shard.sweep_stale(self.specs, schtasks=sched)
        self.assertEqual(self.files(), [n for n in both if n.startswith(live)])
        self.assertEqual(sched.deleted, {dead})

    def test_files_with_no_owner_are_stale_and_other_files_are_not_touched(self) -> None:
        self.plant("mutate-run-shard-1", ".json", ".xml")
        self.plant("mutate-run-shard-2", ".json.claimed")
        self.plant("mutate-run-shard-3", ".owner")
        self.plant("mutate-run-shard-4", ".txt")
        self.plant("other-5", ".json")
        sched = StandInScheduler()
        sched.tasks = {f"mutate-run-shard-{n}": ET.Element("Task") for n in (1, 2, 3, 9)}
        mutate_run_shard.sweep_stale(self.specs, schtasks=sched)
        self.assertEqual(self.files(), ["mutate-run-shard-4.txt", "other-5.json"])
        self.assertEqual(sched.deleted, {f"mutate-run-shard-{n}" for n in (1, 2, 3)},
                         "a task with no file here is not this user's to delete")

    def test_a_task_that_cannot_be_deleted_keeps_its_owner_for_the_next_sweep(self) -> None:
        self.plant("mutate-run-shard-1", ".json", ".owner")
        sched = StandInScheduler(refuse="/Delete")
        sched.tasks = {"mutate-run-shard-1": ET.Element("Task")}
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            mutate_run_shard.sweep_stale(self.specs, schtasks=sched)
        self.assertEqual(self.files(), ["mutate-run-shard-1.owner"], "the spec goes; the owner marks the task")
        self.assertIn("mutate-run-shard-1", err.getvalue())
        sched.refuse = None
        mutate_run_shard.sweep_stale(self.specs, schtasks=sched)
        self.assertEqual((self.files(), sched.deleted), ([], {"mutate-run-shard-1"}))

    def test_a_failing_sweep_is_reported_and_goes_on(self) -> None:
        self.plant("mutate-run-shard-1", ".json")
        self.plant("mutate-run-shard-2", ".json")

        def broken(args: list[str]):
            if "mutate-run-shard-1" in args:
                raise OSError("no scheduler (injected)")
            return subprocess.CompletedProcess(args, 0, "", "")

        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            mutate_run_shard.sweep_stale(self.specs, schtasks=broken)
        self.assertIn("mutate-run-shard-1", err.getvalue())
        self.assertNotIn("mutate-run-shard-2.json", self.files())

    @unittest.skipIf(os.name == "nt", "Windows refuses to remove an open file, so a sweep cannot take it")
    def test_an_owner_file_swept_before_it_was_locked_is_not_used(self) -> None:
        # A sweep can meet a new launch's owner file before the launch has locked it, and remove it.
        real = mutate_run_shard.try_lock
        swept: list[str] = []

        def sweeping(fd: int) -> bool:
            if not swept:
                [path] = self.specs.glob("*.owner")
                swept.append(path.name)
                path.unlink()
            return real(fd)

        with mock.patch.object(mutate_run_shard, "try_lock", sweeping):
            name, owner = mutate_run_shard.claim_owner(self.specs)
        self.addCleanup(owner.release, True)
        self.assertEqual(self.files(), [f"{name}.owner"], "the launch holds a lock on a file that is gone")

    def test_launch_sweeps_before_it_starts_the_wrapper(self) -> None:
        self.plant("mutate-run-shard-1", ".json", ".owner")
        sched = StandInScheduler()
        sched.tasks = {"mutate-run-shard-1": ET.Element("Task")}
        run = self.root / "run"
        (self.root / "src" / "model").mkdir(parents=True)
        (self.root / "src" / "model" / "m.go").write_text("package model\n", encoding="utf-8")
        (self.root / "list.txt").write_text("model/m.go:1:5 eq-neq == -> !=\n", encoding="utf-8")
        proc = run_script("mutate_shard.py", "plan", "--list", str(self.root / "list.txt"), "--out", str(run),
                          "--host", "h:1:linux", "--chunk-size", "2", "--src", str(self.root / "src"))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        seen: list[list[str]] = []

        def spawn(argv: list[str], cwd: Path, out_path: Path):
            seen.append(self.files())
            out_path.write_text("not started (injected)\n", encoding="utf-8")

        env = {"LOCALAPPDATA": str(self.root), "DEV_HOST_DETACH_DIR": ""}
        with mock.patch.object(mutate_run_shard, "spawn_detached", spawn), mock.patch.dict(os.environ, env), \
                mock.patch.object(mutate_run_shard, "run_schtasks", sched), \
                contextlib.redirect_stdout(io.StringIO()):
            code = mutate_run_shard.main(["launch", "--manifest", str(run / "manifest.json"), "--host", "h",
                                          "--ready-timeout", "0", "--", "x"])
        self.assertEqual((code, seen, sched.deleted), (1, [[]], {"mutate-run-shard-1"}))


# A launcher like SUSPENDING with a real suspended process. The breakaway flag is dropped, so the start works inside
# any job object. argv: the scripts' directory, the specs directory, the directory to work in.
REAL_SUSPENDING = r"""
import subprocess, sys
from pathlib import Path
sys.path.insert(0, sys.argv[1])
import mutate_run_shard

def popen(argv, **kwargs):
    kwargs["creationflags"] &= ~mutate_run_shard.CREATE_BREAKAWAY_FROM_JOB
    return subprocess.Popen(argv, **kwargs)

def resume(pid):
    print(pid, flush=True)
    sys.stdin.read()

root = Path(sys.argv[3])
with open(root / "wrapper.launch", "w", encoding="utf-8") as out:
    mutate_run_shard.start_breakaway([sys.executable, "-c", "open('ran', 'w').close()"], root, out,
                                     Path(sys.argv[2]), popen=popen, in_job=lambda pid: False, resume=resume)
"""


class Watched:
    """A handle on a process that is not this one's child (Windows)."""

    def __init__(self, pid: int) -> None:
        import ctypes
        from ctypes import wintypes
        self.k = ctypes.WinDLL("kernel32", use_last_error=True)
        self.k.OpenProcess.restype = wintypes.HANDLE
        self.k.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
        self.k.WaitForSingleObject.argtypes = [wintypes.HANDLE, wintypes.DWORD]
        self.k.TerminateProcess.argtypes = [wintypes.HANDLE, wintypes.UINT]
        self.k.CloseHandle.argtypes = [wintypes.HANDLE]
        self.handle = self.k.OpenProcess(0x00100001, False, pid)  # SYNCHRONIZE | PROCESS_TERMINATE
        if not self.handle:
            raise ctypes.WinError(ctypes.get_last_error())

    def alive(self) -> bool:
        return self.k.WaitForSingleObject(self.handle, 0) == 0x102  # WAIT_TIMEOUT

    def end(self) -> None:
        if self.alive():
            self.k.TerminateProcess(self.handle, 1)
            self.k.WaitForSingleObject(self.handle, int(BOUND_S * 1000))
        self.k.CloseHandle(self.handle)


# A child that waits on its stdin; READY prints its main thread's id first, once it runs.
WAITING = "import sys; sys.stdin.read()"
READY = "import sys, threading; print(threading.get_native_id(), flush=True); sys.stdin.read()"


@unittest.skipUnless(os.name == "nt", "the real Task Scheduler is Windows only")
class SweepSchedulerTest(SweepCase):
    """The sweep against the real Task Scheduler and real processes: a launcher killed outright leaves a registered
    task and its spec, or a suspended process and its marker."""

    @staticmethod
    def registered(name: str) -> bool:
        return mutate_run_shard.run_schtasks(["/Query", "/TN", name]).returncode == 0

    def test_a_killed_launchers_task_is_deleted_and_a_live_ones_is_kept(self) -> None:
        live, _ = self.launcher("real")
        self.addCleanup(mutate_run_shard.run_schtasks, ["/Delete", "/F", "/TN", live])
        dead, proc = self.launcher("real")
        self.addCleanup(mutate_run_shard.run_schtasks, ["/Delete", "/F", "/TN", dead])
        self.kill(proc)
        self.assertTrue(self.registered(dead), "the killed launcher's task was never registered")
        mutate_run_shard.sweep_stale(self.specs)
        self.assertFalse(self.registered(dead), "the killed launcher's task was left registered")
        self.assertTrue(self.registered(live), "a live launcher's task was deleted")
        self.assertEqual([n for n in self.files() if not n.startswith(live)], [])
        self.assertIn(f"{live}.json", self.files())

    def test_a_killed_launchers_suspended_process_is_ended(self) -> None:
        proc = subprocess.Popen([sys.executable, "-c", REAL_SUSPENDING, str(SCRIPTS), str(self.specs),
                                 str(self.root)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.addCleanup(self.kill, proc)
        child = Watched(int(proc.stdout.readline()))
        self.addCleanup(child.end)
        mutate_run_shard.sweep_stale(self.specs)
        self.assertTrue(child.alive(), "a live launch's suspended process was ended")
        self.kill(proc)
        self.assertTrue(child.alive(), "the reproduction needs a process that outlives its launcher")
        mutate_run_shard.sweep_stale(self.specs)
        self.assertFalse(child.alive(), "the killed launcher's suspended process was left behind")
        self.assertFalse((self.root / "ran").exists(), "the wrapper ran")
        self.assertEqual(self.files(), [])

    def marked(self, offset: int, code: str = WAITING, **popen) -> subprocess.Popen:
        """A process with a marker naming it, its creation time off by offset, and a free owner."""
        proc = subprocess.Popen([sys.executable, "-c", code], stdin=subprocess.PIPE, **popen)
        self.addCleanup(proc.communicate)
        self.addCleanup(proc.kill)
        born = mutate_run_shard.process_created(proc.pid) + offset
        (self.specs / "mutate-run-shard-1.suspended").write_text(json.dumps({"pid": proc.pid, "created": born}),
                                                                 encoding="utf-8")
        return proc

    @staticmethod
    def suspend_counts(pid: int) -> list[int]:
        """Each thread's suspend count, read without changing it."""
        return mutate_run_shard.suspend_counts(mutate_run_shard.ProcessApi(), pid)

    def main_thread(self, proc: subprocess.Popen) -> int:
        """The id of the child's main thread, which the child prints once it runs (READY): its readiness signal."""
        line = proc.stdout.readline()
        self.assertRegex(line, r"^\d+\n$", "the child never printed its main thread's id")
        return int(line)

    def main_thread_count(self, pid: int, tid: int) -> int:
        """The suspend count of the child's main thread alone. That thread cannot exit while the child waits on its
        stdin, and no other thread is read, so a loader thread that starts or exits meanwhile cannot change what is
        read (PLAN pass 3, case b)."""
        api = mutate_run_shard.ProcessApi()
        thread = api.open_thread(tid, mutate_run_shard.THREAD_QUERY_LIMITED_INFORMATION)
        try:
            self.assertEqual(api.owner(thread), pid, "the id printed is not a thread of the child")
            return api.suspend_count(thread)
        finally:
            api.close(thread)

    def test_the_suspend_count_is_read_without_changing_it(self) -> None:
        # ThreadSuspendCount is undocumented by Microsoft: this pins what the sweep relies on (MADR row F48).
        proc = subprocess.Popen([sys.executable, "-c", READY], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                text=True, creationflags=0x00000004)
        self.addCleanup(proc.communicate)
        self.addCleanup(proc.kill)
        self.assertEqual(self.suspend_counts(proc.pid), [1], "a process created suspended")
        self.assertEqual(self.suspend_counts(proc.pid), [1], "reading the count changed it")
        mutate_run_shard.resume_process(proc.pid)
        self.assertEqual(self.main_thread_count(proc.pid, self.main_thread(proc)), 0, "a resumed process")

    def test_a_running_process_is_left_running(self) -> None:
        proc = self.marked(0, READY, stdout=subprocess.PIPE, text=True)
        tid = self.main_thread(proc)
        mutate_run_shard.sweep_stale(self.specs)
        self.assertIsNone(proc.poll(), "a running process was ended")
        self.assertEqual(self.main_thread_count(proc.pid, tid), 0, "a thread was left suspended")
        self.assertEqual(self.files(), [])

    def test_an_id_that_names_no_thread_is_gone(self) -> None:
        # OpenThread fails with ERROR_INVALID_PARAMETER for an id that names no thread, as for a thread that has
        # exited (PLAN pass 4, probe); the sweep must read it as gone, never as a refusal. Thread ids are multiples of
        # 4 far below this one, so no thread can have it.
        api = mutate_run_shard.ProcessApi()
        try:
            thread = api.open_thread(0xFFFFFFFC, mutate_run_shard.THREAD_QUERY_LIMITED_INFORMATION)
        except mutate_run_shard.ThreadGone:
            return
        except OSError as err:
            self.fail(f"an id that names no thread was taken for a refusal: {err!r}")
        api.close(thread)
        self.fail("an id that names no thread was opened")

    def test_a_process_created_at_another_time_is_not_touched(self) -> None:
        proc = self.marked(1, creationflags=0x00000004)
        mutate_run_shard.sweep_stale(self.specs)
        self.assertIsNone(proc.poll(), "another process was ended")
        self.assertEqual(self.suspend_counts(proc.pid), [1])
        self.assertEqual(self.files(), [])


# A launcher that starts its wrapper suspended (a stand-in) and then waits to be killed just before the resume.
# argv: the scripts' directory, the specs directory.
SUSPENDING = r"""
import io, sys
from pathlib import Path
sys.path.insert(0, sys.argv[1])
import mutate_run_shard

class Child:
    pid = 4321
    def poll(self): return None
    def kill(self): pass
    def wait(self): pass

def resume(pid):
    print("at-resume", flush=True)
    sys.stdin.read()

mutate_run_shard.start_breakaway(["x"], Path("."), io.StringIO(), Path(sys.argv[2]), popen=lambda *a, **k: Child(),
                                 in_job=lambda pid: False, resume=resume, created=lambda pid: 77)
"""


class SuspendedMarkerTest(SweepCase):
    """The marker of a suspended start and its sweep, on every OS with stand-ins (MADR row F48)."""

    def setUp(self) -> None:
        super().setUp()
        self.ended: list[tuple[int, int]] = []
        self.out = io.StringIO()
        self.err = io.StringIO()
        self.sched = StandInScheduler()

    def sweep(self, fail: bool = False, during=None, api: StandInProcesses | None = None) -> None:
        """Sweep with a stand-in for end_suspended, or, given api, with the real one over that stand-in process."""
        real = mutate_run_shard.end_suspended

        def end(pid: int, created: int) -> None:
            self.ended.append((pid, created))
            if during:
                during()
            if fail:
                raise OSError("query refused (injected)")
            if api is not None:
                real(pid, created, api)

        with mock.patch.object(mutate_run_shard, "end_suspended", end), contextlib.redirect_stderr(self.err):
            mutate_run_shard.sweep_stale(self.specs, schtasks=self.sched)

    def marker(self, content: str = '{"pid": 4321, "created": 77}', name: str = "mutate-run-shard-1") -> None:
        (self.specs / f"{name}.suspended").write_text(content, encoding="utf-8")
        (self.specs / f"{name}.owner").write_text("", encoding="utf-8")

    def start(self, child: StandInChild, inside: bool = False, created=lambda pid: 77, resume=lambda pid: None):
        def popen(argv, **kwargs):
            child.calls.append("start")
            return child

        with contextlib.redirect_stderr(self.err):
            return mutate_run_shard.start_breakaway(["x"], Path("."), self.out, self.specs, popen=popen,
                                                    in_job=lambda pid: inside, resume=resume, created=created)

    def test_a_killed_launchers_marker_is_acted_on_and_a_live_ones_is_not(self) -> None:
        proc = subprocess.Popen([sys.executable, "-c", SUSPENDING, str(SCRIPTS), str(self.specs)],
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.addCleanup(self.kill, proc)
        self.assertEqual(proc.stdout.readline().strip(), "at-resume")
        live = self.files()
        self.sweep()
        self.assertEqual((self.ended, self.files()), ([], live), "a live launch's marker was touched")
        self.kill(proc)
        self.sweep()
        self.assertEqual(self.ended, [(4321, 77)], "the killed launcher's suspended process was left behind")
        self.assertEqual(self.files(), [])

    def test_the_marker_is_there_at_the_resume_and_gone_after(self) -> None:
        seen: list[dict] = []

        def resume(pid: int) -> None:
            seen.extend(json.loads(p.read_text(encoding="utf-8")) for p in self.specs.glob("*.suspended"))

        self.assertIsNotNone(self.start(StandInChild([]), resume=resume))
        self.assertEqual((seen, self.files()), ([{"pid": 4321, "created": 77}], []))

    def test_a_given_up_start_leaves_no_marker(self) -> None:
        calls: list[str] = []
        self.assertIsNone(self.start(StandInChild(calls), inside=True))
        self.assertEqual((calls, self.files()), (["start", "kill", "wait"], []))

    def test_a_marker_that_cannot_be_written_gives_the_start_up(self) -> None:
        def refused(*args):
            raise OSError("refused (injected)")

        calls: list[str] = []
        self.assertIsNone(self.start(StandInChild(calls), created=refused))
        self.assertEqual((calls, self.files()), (["start", "kill", "wait"], []))
        calls.clear()
        with mock.patch.object(mutate_run_shard, "claim_owner", refused):
            self.assertIsNone(self.start(StandInChild(calls)))
        self.assertEqual(calls, [], "a wrapper was started that no sweep could find")
        self.assertIn("refused (injected)", self.out.getvalue())

    def test_a_wrapper_that_cannot_be_ended_keeps_its_marker(self) -> None:
        with self.assertRaisesRegex(OSError, "terminate refused"):
            self.start(StandInChild([], kill_error=OSError("terminate refused (injected)")), inside=True)
        self.sweep()
        self.assertEqual((self.ended, self.files()), ([(4321, 77)], []))

    def test_a_marker_that_cannot_be_removed_does_not_fail_the_launch(self) -> None:
        real = Path.unlink

        def held(path: Path, *args, **kwargs):
            if path.suffix == ".suspended":
                raise PermissionError(13, "held (injected)", str(path))
            return real(path, *args, **kwargs)

        with mock.patch.object(Path, "unlink", held):
            self.assertIsNotNone(self.start(StandInChild([])))
        self.assertIn("held (injected)", self.err.getvalue())
        self.assertEqual(sorted(Path(n).suffix for n in self.files()), [".owner", ".suspended"])
        # The next sweep finds the wrapper running: the stale marker goes and the wrapper is left alone.
        api = StandInProcesses([0])
        self.sweep(api=api)
        self.assertEqual((api.ended, api.counts, self.files()), (False, [0], []))
        self.assertNotIn("suspend", api.calls, "the sweep suspended the running wrapper")

    def test_a_running_wrappers_stale_marker_is_removed_and_the_wrapper_left_alone(self) -> None:
        self.marker()
        api = StandInProcesses([0, 0])
        self.sweep(api=api)
        self.assertEqual((api.ended, api.counts, self.files()), (False, [0, 0], []))
        self.assertNotIn("suspend", api.calls, "the sweep suspended the running wrapper")
        self.assertNotIn("open_terminate", api.calls)

    def test_a_never_resumed_wrapper_is_ended_and_its_marker_removed(self) -> None:
        self.marker()
        api = StandInProcesses([1])
        self.sweep(api=api)
        self.assertEqual((api.ended, self.files()), (True, []))

    def test_a_refused_query_keeps_the_marker_and_is_reported(self) -> None:
        for step in ("open", "open_thread", "owner", "suspend_count"):
            with self.subTest(step=step):
                self.err = io.StringIO()
                self.marker()
                api = StandInProcesses([1], fail=step)
                self.sweep(api=api)
                self.assertEqual(self.files(), ["mutate-run-shard-1.owner", "mutate-run-shard-1.suspended"])
                self.assertIn(f"{step} refused", self.err.getvalue())
                self.assertEqual((api.ended, api.counts), (False, [1]))
                (self.specs / "mutate-run-shard-1.suspended").unlink()
                (self.specs / "mutate-run-shard-1.owner").unlink()

    def test_a_gone_thread_removes_the_marker_and_a_refused_one_keeps_it(self) -> None:
        # Thread 1 of [1, 1] is gone before its open: the process has run, so it is left alone, the marker removed and
        # nothing reported. The same open refused any other way (access denied, or a plain failure) decides nothing:
        # the marker is kept for the next sweep and the refusal reported (PLAN pass 4).
        self.marker()
        api = StandInProcesses([1, 1], fail="open_thread@1", error="gone")
        self.sweep(api=api)
        self.assertEqual((api.ended, self.files(), self.err.getvalue()), (False, [], ""),
                         "a gone thread kept the marker, or the process was ended")
        for error in ("denied", ""):
            with self.subTest(error=error or "plain"):
                self.err = io.StringIO()
                self.marker()
                api = StandInProcesses([1, 1], fail="open_thread@1", error=error)
                self.sweep(api=api)
                self.assertEqual(self.files(), ["mutate-run-shard-1.owner", "mutate-run-shard-1.suspended"],
                                 "a refused open removed the marker")
                self.assertIn("open_thread refused", self.err.getvalue())
                self.assertFalse(api.ended)
                (self.specs / "mutate-run-shard-1.suspended").unlink()
                (self.specs / "mutate-run-shard-1.owner").unlink()

    def test_a_reused_thread_id_removes_the_marker_and_leaves_the_process_alone(self) -> None:
        # Thread 1 of [1, 0] now names another process's thread: ours has exited, so the process has run. It is left
        # alone and the marker removed, nothing reported (owner ruling 2026-12-31, "Treat reused ID like gone
        # (Recommended)"; PLAN pass 4).
        self.marker()
        api = StandInProcesses([1, 0], owners=[4321, 999])
        self.sweep(api=api)
        self.assertEqual((api.ended, self.files(), self.err.getvalue()), (False, [], ""),
                         "a reused thread id ended the process, or kept the marker")

    def test_a_refused_terminate_after_the_match_keeps_the_marker_and_is_reported(self) -> None:
        for step in ("open_terminate", "terminate"):
            with self.subTest(step=step):
                self.err = io.StringIO()
                self.marker()
                api = StandInProcesses([1], fail=step)
                self.sweep(api=api)
                self.assertEqual(self.files(), ["mutate-run-shard-1.owner", "mutate-run-shard-1.suspended"])
                self.assertIn(f"{step} refused", self.err.getvalue())
                self.assertFalse(api.ended)
                (self.specs / "mutate-run-shard-1.suspended").unlink()
                (self.specs / "mutate-run-shard-1.owner").unlink()

    def test_a_corrupt_marker_is_removed_and_no_process_touched(self) -> None:
        for content in ("", "{", "[]", "{}", '{"pid": 0, "created": 77}', '{"pid": true, "created": 77}',
                        '{"pid": 4321, "created": "77"}'):
            with self.subTest(content=content):
                self.err = io.StringIO()
                self.marker(content)
                self.sweep()
                self.assertEqual((self.ended, self.files()), ([], []))
                self.assertIn("corrupt", self.err.getvalue())

    def test_an_undecided_marker_is_kept_for_the_next_sweep(self) -> None:
        self.marker()
        self.sweep(fail=True)
        self.assertEqual(self.files(), ["mutate-run-shard-1.owner", "mutate-run-shard-1.suspended"])
        self.assertIn("query refused", self.err.getvalue())
        self.sweep()
        self.assertEqual((len(self.ended), self.files()), (2, []))

    def test_two_sweeps_act_once(self) -> None:
        self.marker()
        self.sweep(during=lambda: mutate_run_shard.sweep_stale(self.specs, schtasks=self.sched))
        self.assertEqual((self.ended, self.files()), ([(4321, 77)], []))


class StandInProcesses:
    """Stands in for the Windows process calls of end_suspended: one process, and its threads' suspend counts and
    owners (an owner other than 4321 is a thread id that now names another process's thread). Every call is logged
    in order. `suspend` is no call of the sweep's: it is here so that a sweep that suspends is seen doing it.

    `fail` names the step refused: "<step>" refuses every call of it, "<step>@<n>" only its call numbered n (from
    0), so a later thread's step can fail after an earlier thread's handle was kept. Each closed handle is logged.
    `error` says how it is refused: "" a plain OSError, "denied" a PermissionError (access denied), "gone" the
    ThreadGone a thread open raises when no thread has the id (PLAN pass 4)."""

    def __init__(self, counts: list[int], created: int = 77, gone: bool = False, fail: str = "",
                 owners: list[int] | None = None, error: str = "") -> None:
        self.counts = list(counts)
        self.owners = list(owners) if owners is not None else [4321] * len(self.counts)
        self.birth = created
        self.gone = gone
        step, _, nth = fail.partition("@")
        self.fail = step
        self.fail_nth = int(nth) if nth else None
        self.error = error
        self.ended = False
        self.open_handles = 0
        self.calls: list[str] = []
        self.access: list[int] = []
        self.closed: list = []

    def refuse(self, step: str) -> None:
        nth = self.calls.count(step)
        self.calls.append(step)
        if self.fail == step and self.fail_nth in (None, nth):
            if self.error == "gone":
                raise mutate_run_shard.ThreadGone(f"{step}: no thread has the id (injected)")
            if self.error == "denied":
                raise PermissionError(13, f"{step} refused: access is denied (injected)")
            raise OSError(f"{step} refused (injected)")

    def open(self, pid: int):
        self.refuse("open")
        if self.gone:
            return None
        self.open_handles += 1
        return "process"

    def created(self, handle) -> int:
        self.refuse("created")
        return self.birth

    def thread_ids(self, pid: int) -> list[int]:
        self.refuse("thread_ids")
        return list(range(len(self.counts)))

    def open_thread(self, tid: int, access: int) -> int:
        self.refuse("open_thread")
        self.access.append(access)
        self.open_handles += 1
        return tid

    def owner(self, thread: int) -> int:
        self.refuse("owner")
        return self.owners[thread]

    def suspend_count(self, thread: int) -> int:
        self.refuse("suspend_count")
        return self.counts[thread]

    def resume(self, thread: int) -> int:
        self.refuse("resume")
        previous = self.counts[thread]
        self.counts[thread] = max(previous - 1, 0)
        return previous

    def suspend(self, thread: int) -> int:
        self.refuse("suspend")
        self.counts[thread] += 1
        return self.counts[thread] - 1

    def open_terminate(self, pid: int):
        self.refuse("open_terminate")
        self.open_handles += 1
        return "terminate"

    def terminate(self, handle) -> None:
        self.refuse("terminate")
        if handle != "terminate":
            raise AssertionError(f"terminated through the {handle!r} handle")
        self.ended = True

    def close(self, handle) -> None:
        self.closed.append(handle)
        self.open_handles -= 1


class ResumeStandInTest(unittest.TestCase):
    """What the resume does, on every OS through stand-ins for the Windows calls."""

    def test_a_reused_thread_id_is_skipped_by_the_resume(self) -> None:
        # The resume, unlike the sweep, skips a thread id that now names another process's thread (row F48, amended
        # 2026-12-31) and resumes the process's own threads.
        api = StandInProcesses([1, 1], owners=[999, 4321])
        try:
            mutate_run_shard.resume_process(4321, api)
        except OSError as err:
            self.fail(f"a reused thread id stopped the resume: {err!r}")
        self.assertEqual(api.counts, [1, 0], "the wrong thread was resumed")
        self.assertEqual(sorted(api.closed), [0, 1], "a thread handle opened was not closed")
        self.assertEqual(api.open_handles, 0, "a handle was left open")


class EndSuspendedTest(unittest.TestCase):
    """What the sweep does to the process a marker names, on every OS through stand-ins for the Windows calls."""

    def end(self, api: StandInProcesses) -> StandInProcesses:
        """Run the sweep's decision on api. On every path, raised or not: no handle is left open, no thread is
        suspended, and every thread is opened for the limited query only (THREAD_QUERY_LIMITED_INFORMATION)."""
        try:
            mutate_run_shard.end_suspended(4321, 77, api)
        finally:
            self.assertEqual(api.open_handles, 0, "a handle was left open")
            self.assertNotIn("suspend", api.calls, "the sweep suspended a thread")
            self.assertEqual(set(api.access) - {0x0800}, set(), "a thread was opened for more than the query")
        return api

    def assert_untouched(self, api: StandInProcesses, counts: list[int]) -> None:
        self.assertEqual((api.ended, api.counts), (False, counts), "the process was changed")
        self.assertNotIn("open_terminate", api.calls, "the right to end the process was asked for")

    def test_a_process_still_suspended_is_ended(self) -> None:
        for counts in ([1], [1, 2]):
            with self.subTest(counts=counts):
                api = self.end(StandInProcesses(counts))
                self.assertTrue(api.ended, "a never-run process was left behind")
                self.assertEqual(api.counts, counts)

    def test_the_right_to_end_is_asked_for_only_after_the_creation_time_matched(self) -> None:
        api = self.end(StandInProcesses([1]))
        self.assertEqual(api.calls[:2], ["open", "created"])
        self.assertLess(api.calls.index("created"), api.calls.index("open_terminate"))
        self.assertEqual(api.calls[-1], "terminate")

    def test_a_resumed_process_is_left_running(self) -> None:
        self.assert_untouched(self.end(StandInProcesses([0, 0])), [0, 0])

    def test_one_running_thread_leaves_the_process_alone(self) -> None:
        for counts in ([1, 0], [0, 1], [2, 0]):
            with self.subTest(counts=counts):
                self.assert_untouched(self.end(StandInProcesses(counts)), counts)

    def test_a_reused_pid_is_not_touched(self) -> None:
        api = self.end(StandInProcesses([1], created=78))
        self.assert_untouched(api, [1])
        self.assertEqual(api.calls, ["open", "created"], "another process's threads were examined")

    def test_a_reused_thread_id_leaves_the_process_alone(self) -> None:
        # A thread id from the snapshot that now names another process's thread: this process's thread with that id
        # has exited, which a thread of a process never resumed cannot do by itself, so the process has run, as for a
        # thread gone before its open. Its count is not read, and the rest do not decide. Owner ruling 2026-12-31:
        # "Treat reused ID like gone (Recommended)" (PLAN pass 4).
        for counts, owners in (([1, 0], [4321, 999]), ([1, 1], [4321, 999]), ([0, 1], [999, 4321]),
                               ([1, 0], [999, 4321]), ([1], [999])):
            with self.subTest(counts=counts, owners=owners):
                api = StandInProcesses(counts, owners=owners)
                try:
                    self.end(api)
                except OSError as err:
                    self.fail(f"a reused thread id was taken for a refusal: {err!r}")
                self.assert_untouched(api, counts)
                self.assertNotIn("suspend_count", api.calls, "a count was read once a thread id was found reused")
                reused = next(i for i, owner in enumerate(owners) if owner != 4321)
                self.assertEqual(sorted(h for h in api.closed if h != "process"), list(range(reused + 1)),
                                 "a thread handle opened was not closed")

    def test_a_process_that_is_gone_is_nothing(self) -> None:
        api = self.end(StandInProcesses([1], gone=True))
        self.assert_untouched(api, [1])

    def test_a_refused_step_changes_nothing_and_raises(self) -> None:
        for step, counts in (("open", [1]), ("created", [1]), ("thread_ids", [1]), ("open_thread", [1, 1]),
                             ("owner", [1, 1]), ("suspend_count", [1, 1]), ("suspend_count", [0]),
                             ("open_terminate", [1]), ("terminate", [1])):
            with self.subTest(failed=step, counts=counts):
                api = StandInProcesses(counts, fail=step)
                with self.assertRaisesRegex(OSError, f"{step} refused"):
                    self.end(api)
                self.assertEqual((api.ended, api.counts), (False, counts))

    def test_a_step_refused_on_a_later_thread_closes_every_handle_already_opened(self) -> None:
        # The cases above refuse a thread's open or owner read on thread 0, before any handle is kept; these refuse it
        # on thread 1, so thread 0's handle is already kept and must be closed on the way out (PLAN pass 3, case a).
        for step, threads_closed in (("open_thread", [0]), ("owner", [0, 1])):
            with self.subTest(failed=f"{step}@1"):
                api = StandInProcesses([1, 1], fail=f"{step}@1")
                with self.assertRaisesRegex(OSError, f"{step} refused"):
                    self.end(api)
                self.assertEqual(api.calls.count(step), 2, "the refusal was not on thread 1")
                self.assertEqual(sorted(h for h in api.closed if h != "process"), threads_closed,
                                 "a thread handle already opened was not closed")
                self.assertEqual(api.open_handles, 0, "a handle was left open")
                self.assertEqual((api.ended, api.counts), (False, [1, 1]))

    def test_a_thread_gone_before_its_open_leaves_the_process_alone(self) -> None:
        # The snapshot listed the thread as this process's and no thread has its id now: it has exited, which a thread
        # of a process never resumed cannot do by itself. The process has run, or is being ended from outside, so it is
        # left alone whatever the other threads read; the remaining threads deciding instead could end a running
        # process whose only thread at 0 exited (PLAN pass 4).
        for counts, nth, kept in (([1], 0, []), ([1, 1], 0, []), ([1, 1], 1, [0]), ([1, 2, 1], 2, [0, 1])):
            with self.subTest(counts=counts, gone=nth):
                api = StandInProcesses(counts, fail=f"open_thread@{nth}", error="gone")
                try:
                    self.end(api)
                except OSError as err:
                    self.fail(f"a thread gone before its open was taken for a refusal: {err!r}")
                self.assert_untouched(api, counts)
                self.assertNotIn("suspend_count", api.calls, "a count was read once a thread was found gone")
                self.assertEqual(sorted(h for h in api.closed if h != "process"), kept,
                                 "a thread handle already opened was not closed")

    def test_no_thread_of_the_process_is_undecided(self) -> None:
        # A snapshot that lists no thread of the process. (One whose only thread id now names another process's thread
        # is a reused id since pass 4: test_a_reused_thread_id_leaves_the_process_alone.)
        api = StandInProcesses([])
        with self.assertRaisesRegex(OSError, "no thread"):
            self.end(api)
        self.assert_untouched(api, [])

    def test_on_posix_nothing_is_done(self) -> None:
        with mock.patch.object(mutate_run_shard, "os", types.SimpleNamespace(name="posix")):
            self.assertIsNone(mutate_run_shard.end_suspended(os.getpid(), 1))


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
