#!/usr/bin/env python3
"""G-mutate: run one host's chunks of a sharded mutation run in one detached process under the host's run lock.

Usage:
  mutate_run_shard.py launch --manifest FILE --host HOST [--label TEXT] [--timeout S] [--max-wait S] [--retain S]
                             [--ready-timeout S] [--heartbeat-s S] [--wrap ARGV_JSON] -- RUNNER...
  mutate_run_shard.py drive --manifest FILE --host HOST [--workdir DIR] [--heartbeat-s S] -- RUNNER...

`launch` is what `run-on-host --detach --host HOST` runs on the host (rows F40 and F45 of
docs/decisions/0003-MADR-fast-mutation-runs.md, as amended by dotfiles `0056-MADR-host-lock-for-detached-heavy-jobs.md`,
rulings HL01, HL14, HL16 and HL22). It starts, detached from its own session, the wrapping command

    <wrap> --detached --label TEXT --ready-file R --log L --timeout S [--max-wait S] [--work-root DIR --retain S]
           -- python3 mutate_run_shard.py drive ...

where <wrap> is `run-heavy` (the default, `~/.agents/skills/available-dev-hosts/scripts/run-heavy` run by this
Python) or the --wrap argument list, the seam the tests use. The wrapper queues a detached ticket and holds the host's
run lock while the driver, its child, runs: that lock is the host lock. The launcher returns once the wrapper has
written its ready file, that is once the ticket is queued; it never waits for the driver to start. With
`DEV_HOST_DETACH_DIR` set (run-on-host's hand-over of its work root), the ready file and the wrapper's log go there and
`--work-root` names the current directory; otherwise they go to `<manifest dir>/<host>/`. Keeping the host awake is
the wrapper's (HL14). Detaching: POSIX `start_new_session`; Windows the breakaway creation flags, and a one-shot
scheduled task when breakaway is refused. A second detached job on the host queues behind the first; given
`--max-wait 0`, its wrapper refuses at once with exit 75 in its log, and its driver never starts (HL22).

`drive` is the job. It writes `<host>/driver.pid`, rewrites `<host>/heartbeat.json` (time, pid, sequence number,
chunk) every --heartbeat-s seconds, marks every chunk without a status `not started`, then runs the host's chunks in
manifest order, skipping a chunk already `done`: each as RUNNER with `-only-file <sites> -o <report>` appended, its
output in the chunk's log, its status `running` while it runs, then `done` (exit 0) or `failed` (the exit status). A
failed chunk does not stop the next. Exit 0 when every chunk is done, 1 otherwise, 2 on a usage error.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import threading
import time
from pathlib import Path

from mutate_shard import UsageError, load_manifest

RUN_HEAVY = "~/.agents/skills/available-dev-hosts/scripts/run-heavy"
DEFAULT_TIMEOUT_S = 7200
DEFAULT_RETAIN_S = 259200
DEFAULT_READY_TIMEOUT_S = 300.0
DEFAULT_HEARTBEAT_S = 15.0
POLL_S = 0.05
REPLACE_TRIES = 50
REPLACE_PAUSE_S = 0.02
# The Windows creation flags, by value, so the module imports on every OS.
CREATE_NEW_PROCESS_GROUP = 0x00000200
DETACHED_PROCESS = 0x00000008
CREATE_BREAKAWAY_FROM_JOB = 0x01000000


def write_json(path: Path, data: dict, replace=os.replace) -> None:
    """Write data atomically: a reader sees the old file or the new one, never a part.

    On Windows the replace raises PermissionError while a reader (the merge, a test) has the target open, so it is
    retried up to REPLACE_TRIES times, a short pause apart; the count, not a clock, bounds it, and the last
    PermissionError is raised."""
    tmp = path.with_name(path.name + ".tmp")
    tmp.write_text(json.dumps(data) + "\n", encoding="utf-8", newline="\n")
    for attempt in range(1, REPLACE_TRIES + 1):
        try:
            replace(tmp, path)
            return
        except PermissionError:
            if attempt == REPLACE_TRIES:
                raise
            time.sleep(REPLACE_PAUSE_S)


def read_replaced(path: Path) -> str:
    """The text of a file another process replaces (write_json). A read that meets the replace is refused
    (PermissionError on Windows) or may find no file, so it is tried up to REPLACE_TRIES times, a short pause apart;
    the count, not a clock, bounds it, and the last error is raised."""
    for attempt in range(1, REPLACE_TRIES):
        try:
            return path.read_text(encoding="utf-8")
        except (PermissionError, FileNotFoundError):
            time.sleep(REPLACE_PAUSE_S)
    return path.read_text(encoding="utf-8")


def host_chunks(manifest: dict, host: str) -> list[dict]:
    retired = set(manifest.get("retired", []))
    return [c for c in manifest["chunks"] if c["host"] == host and c["id"] not in retired]


class Heartbeat:
    """Rewrites the heartbeat file at a fixed interval until stopped."""

    def __init__(self, path: Path, interval: float) -> None:
        self.path = path
        self.interval = interval
        self.seq = 0
        self.missed = 0
        self.chunk = ""
        self.stopped = threading.Event()
        self.lock = threading.Lock()
        self.thread = threading.Thread(target=self.loop, daemon=True)

    def write(self, state: str) -> None:
        with self.lock:
            self.seq += 1
            write_json(self.path, {"time": time.time(), "pid": os.getpid(), "seq": self.seq, "chunk": self.chunk,
                                   "state": state})

    def loop(self) -> None:
        # A heartbeat that cannot be written this time (a reader holding the file past the retries, a full disk) is
        # reported and the next one tried: the thread never dies silently, so the driver stays visibly alive.
        while not self.stopped.wait(self.interval):
            try:
                self.write("running")
            except OSError as err:
                self.missed += 1
                print(f"mutate_run_shard: heartbeat {self.seq} not written: {err}", file=sys.stderr, flush=True)

    def start(self) -> None:
        self.write("running")
        self.thread.start()

    def stop(self) -> None:
        self.stopped.set()
        if self.thread.is_alive():
            self.thread.join()
        self.write("finished")


def set_status(root: Path, chunk: dict, state: str, code: int | None = None) -> None:
    write_json(root / chunk["status"], {"state": state, "exit": code, "time": time.time()})


def run_chunk(root: Path, chunk: dict, runner: list[str]) -> int:
    argv = [*runner, "-only-file", str(root / chunk["sites"]), "-o", str(root / chunk["report"])]
    with open(root / chunk["log"], "w", encoding="utf-8") as log:
        try:
            return subprocess.run(argv, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT,
                                  check=False).returncode
        except OSError as err:
            log.write(f"mutate_run_shard: could not run the runner: {err}\n")
            return 127


def cmd_drive(args: argparse.Namespace) -> int:
    if args.workdir:
        os.chdir(args.workdir)
    manifest = load_manifest(args.manifest)
    root = args.manifest.resolve().parent
    chunks = host_chunks(manifest, args.host)
    if not chunks:
        raise UsageError(f"host {args.host}: no active chunk in {args.manifest}")
    hdir = root / args.host
    hdir.mkdir(parents=True, exist_ok=True)
    for chunk in chunks:
        if not (root / chunk["status"]).exists():
            set_status(root, chunk, "not started")
    (hdir / "driver.pid").write_text(f"{os.getpid()}\n", encoding="utf-8")
    beat = Heartbeat(hdir / "heartbeat.json", args.heartbeat_s)
    beat.start()
    failed = 0
    try:
        for chunk in chunks:
            status = json.loads((root / chunk["status"]).read_text(encoding="utf-8"))
            if status.get("state") == "done":
                continue
            beat.chunk = chunk["id"]
            set_status(root, chunk, "running")
            code = run_chunk(root, chunk, args.runner)
            set_status(root, chunk, "done" if code == 0 else "failed", code)
            if code != 0:
                failed += 1
    finally:
        beat.stop()
    return 1 if failed else 0


def spawn_detached(argv: list[str], cwd: Path, out_path: Path, work: Path) -> subprocess.Popen | None:
    """Start argv detached from this process's session; None when it went to a scheduled task (Windows)."""
    with open(out_path, "w", encoding="utf-8") as out:
        if os.name != "nt":
            return subprocess.Popen(argv, cwd=cwd, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT,
                                    start_new_session=True, close_fds=True)
        flags = CREATE_NEW_PROCESS_GROUP | DETACHED_PROCESS | CREATE_BREAKAWAY_FROM_JOB
        try:
            return subprocess.Popen(argv, cwd=cwd, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT,
                                    creationflags=flags, close_fds=True)
        except OSError as err:
            out.write(f"breakaway refused ({err}); starting a one-shot scheduled task\n")
    schedule_once(argv, cwd, work)
    return None


def schedule_once(argv: list[str], cwd: Path, work: Path) -> None:
    """Windows: run argv once, now, as a scheduled task, through a command file (the task's command line is
    limited to 261 characters)."""
    name = f"mutate-run-shard-{time.time_ns()}"
    script = work / f"{name}.cmd"
    script.write_text(f'cd /d "{cwd}"\r\n{subprocess.list2cmdline(argv)}\r\n', encoding="utf-8", newline="")
    for cmd in (["schtasks", "/Create", "/F", "/TN", name, "/SC", "ONCE", "/ST", "23:59", "/TR", str(script)],
                ["schtasks", "/Run", "/TN", name]):
        proc = subprocess.run(cmd, capture_output=True, text=True, check=False)
        if proc.returncode != 0:
            raise UsageError(f"{' '.join(cmd[:2])} exited {proc.returncode}: {(proc.stdout + proc.stderr).strip()}")


def wait_ready(ready: Path, child: subprocess.Popen | None, deadline: float) -> dict | None:
    """The ready file's content once it is complete, or None when the child ended first or time ran out."""
    while time.monotonic() < deadline:
        if ready.is_file():
            try:
                data = json.loads(ready.read_text(encoding="utf-8"))
                if isinstance(data, dict):
                    return data
            except (ValueError, PermissionError, FileNotFoundError):
                pass  # half written, or being replaced: read it again
        if child is not None and child.poll() is not None and not ready.is_file():
            return None
        time.sleep(POLL_S)
    return None


def cmd_launch(args: argparse.Namespace) -> int:
    manifest = load_manifest(args.manifest)
    if not host_chunks(manifest, args.host):
        raise UsageError(f"host {args.host}: no active chunk in {args.manifest}")
    root = args.manifest.resolve().parent
    handed = os.environ.get("DEV_HOST_DETACH_DIR", "")
    work = Path(handed) if handed else root / args.host
    work.mkdir(parents=True, exist_ok=True)
    stamp = time.time_ns()
    ready = work / f"ready-{args.host}-{stamp}.json"
    log = work / f"wrapper-{args.host}-{stamp}.log"
    if ready.exists():
        raise UsageError(f"{ready} exists")
    wrap = json.loads(args.wrap) if args.wrap else [sys.executable, os.path.expanduser(RUN_HEAVY)]
    if not isinstance(wrap, list) or not wrap or not all(isinstance(w, str) for w in wrap):
        raise UsageError("--wrap: want a non-empty JSON list of strings")
    wrap_args = ["--detached", "--label", args.label or f"mutate shard {args.host}", "--ready-file", str(ready),
                 "--log", str(log), "--timeout", str(args.timeout)]
    if args.max_wait is not None:
        wrap_args += ["--max-wait", str(args.max_wait)]
    if handed:
        wrap_args += ["--work-root", os.getcwd(), "--retain", str(args.retain)]
    job = [sys.executable, str(Path(__file__).resolve()), "drive", "--manifest", str(args.manifest.resolve()),
           "--host", args.host, "--workdir", os.getcwd(), "--heartbeat-s", str(args.heartbeat_s), "--", *args.runner]
    argv = [*wrap, *wrap_args, "--", *job]
    child = spawn_detached(argv, Path.cwd(), Path(str(log) + ".launch"), work)
    data = wait_ready(ready, child, time.monotonic() + args.ready_timeout)
    if data is None:
        tail = Path(str(log) + ".launch").read_text(encoding="utf-8", errors="replace").strip()[-400:]
        print(f"FAIL host {args.host}: the wrapper wrote no ready file {ready} ({tail or 'no output'})")
        return 1
    print("MUTATE-RUN-SHARD-READY " + json.dumps({"host": args.host, "ready": str(ready), "log": str(log),
                                                  "ticket": data.get("ticket")}))
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    la = sub.add_parser("launch", help="start the detached driver under the host's run lock")
    dr = sub.add_parser("drive", help="run the host's chunks in order (the detached job)")
    for p in (la, dr):
        p.add_argument("--manifest", type=Path, required=True)
        p.add_argument("--host", required=True)
        p.add_argument("--heartbeat-s", type=float, default=DEFAULT_HEARTBEAT_S)
        p.add_argument("runner", nargs="+", help="the runner command, after --")
    la.add_argument("--label")
    la.add_argument("--timeout", type=int, default=DEFAULT_TIMEOUT_S)
    la.add_argument("--max-wait", type=int)
    la.add_argument("--retain", type=int, default=DEFAULT_RETAIN_S)
    la.add_argument("--ready-timeout", type=float, default=DEFAULT_READY_TIMEOUT_S)
    la.add_argument("--wrap", help="the wrapping command as a JSON argument list (default run-heavy)")
    dr.add_argument("--workdir")
    args = ap.parse_args(argv)
    try:
        if args.cmd == "launch":
            if args.timeout < 1:
                raise UsageError("--timeout must be positive: every detached job has a bound")
            return cmd_launch(args)
        return cmd_drive(args)
    except (UsageError, OSError, ValueError) as err:
        print(f"mutate_run_shard: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
