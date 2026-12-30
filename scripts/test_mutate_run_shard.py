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

    def launch(self, manifest: Path, runner: list[str], *extra: str, env: dict[str, str] | None = None):
        full = {**self.env, **(env or {})}
        before = set(self.root.rglob("*.launch"))
        proc = run_script("no_breakaway_job.py", "--", sys.executable, str(SCRIPTS / "mutate_run_shard.py"),
                          "launch", "--manifest", str(manifest), "--host", "h",
                          "--wrap", json.dumps([sys.executable, str(self.root / "wrapper.py")]),
                          "--heartbeat-s", "0.05", "--ready-timeout", str(BOUND_S), *extra, "--", *runner,
                          cwd=self.root, env=full)
        self.launched += proc.returncode == 0
        new = sorted(set(self.root.rglob("*.launch")) - before)
        self.assertEqual(len(new), 1, new)
        text = new[0].read_text(encoding="utf-8", errors="replace")
        task = re.search(r"scheduled task (mutate-run-shard-\d+)", text)
        self.assertIsNotNone(task, f"the launch did not take the scheduled-task fallback: {text}")
        query = subprocess.run(["schtasks", "/Query", "/TN", task.group(1)], capture_output=True, text=True,
                               check=False)
        self.assertNotEqual(query.returncode, 0, f"the scheduled task {task.group(1)} was left registered")
        return proc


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

    def __call__(self, args: list[str]) -> subprocess.CompletedProcess:
        self.calls.append(list(args))
        if args[0] == self.refuse:
            return subprocess.CompletedProcess(args, 1, "", f"ERROR: {args[0]} refused (injected)")
        name = args[args.index("/TN") + 1]
        if args[0] == "/Create":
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
                    ("DisallowStartIfOnBatteries", "StopIfGoingOnBatteries", "ExecutionTimeLimit", "LogonType")}
        self.assertEqual(settings, {"DisallowStartIfOnBatteries": "false", "StopIfGoingOnBatteries": "false",
                                    "ExecutionTimeLimit": "PT0S", "LogonType": "InteractiveToken"})
        self.assertIsNone(sched.tasks[started.name].find(f"{sched.NS}Triggers"), "a one-shot task needs no trigger")
        self.assertEqual(sched.find(started.name, "Command").text, sys.executable)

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
