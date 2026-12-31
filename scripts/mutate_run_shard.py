#!/usr/bin/env python3
"""G-mutate: run one host's chunks of a sharded mutation run in one detached process under the host's run lock.

Usage:
  mutate_run_shard.py launch --manifest FILE --host HOST [--label TEXT] [--timeout S] [--max-wait S] [--retain S]
                             [--ready-timeout S] [--heartbeat-s S] [--wrap ARGV_JSON] -- RUNNER...
  mutate_run_shard.py drive --manifest FILE --host HOST [--workdir DIR] [--heartbeat-s S] -- RUNNER...
  mutate_run_shard.py task-start --spec FILE      (Windows: what launch's scheduled task runs)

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
the wrapper's (HL14). Detaching: POSIX `start_new_session`; Windows the breakaway creation flags, the process
started suspended and resumed only when `IsProcessInJob` says it is in no job. A one-shot scheduled task is used
instead when the job this process is in refuses breakaway (GitHub's Windows runner does), when the process is still
in a job (an outer one that refuses it), or when that cannot be verified or the resume fails. A task starts with
the user's own environment, so it runs `task-start` on a spec in the user's `%LOCALAPPDATA%` holding the wrapping
command, its working directory and this process's environment; `task-start` deletes the spec as it reads it and
runs the command with them, its output appended to the `.launch` file. The launcher deletes the task once its ready
wait ends, and a task that never started is named (exit 1) with its spec removed, so it cannot start later. A
refused `schtasks` step, or a failed write, exits 2 and leaves nothing. A launcher that is killed outright deletes
nothing, so `launch` first sweeps what such a launcher left: each launch holds a lock on `<task>.owner` beside its
spec until it has deleted the task, the operating system drops the lock when the launcher dies, and a task whose
owner file can be locked, or has none, is stale: its spec and definition are removed and the task deleted. Only
tasks with a file in this user's directory are touched. A launcher killed between the suspended start and the
resume leaves a process that never runs: `<task>.suspended`, written under such a lock, holds its pid and
creation time, and the same sweep ends it when every thread of it still reads a suspend count of 1 or more; the
sweep only reads the counts and never suspends a thread (row F48). A second detached job on the host queues behind the first; given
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
import re
import subprocess
import sys
import threading
import time
import xml.etree.ElementTree as ET
from pathlib import Path
from typing import TextIO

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
CREATE_SUSPENDED = 0x00000004
PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
TH32CS_SNAPTHREAD = 0x00000004
THREAD_SUSPEND_RESUME = 0x0002
THREAD_QUERY_LIMITED_INFORMATION = 0x0800
# NtQueryInformationThread's ThreadSuspendCount class: undocumented by Microsoft (MADR row F48, amended 2026-12-30).
THREAD_SUSPEND_COUNT_CLASS = 35
THREAD_FAILED = 0xFFFFFFFF
PROCESS_TERMINATE = 0x0001
SYNCHRONIZE = 0x00100000
ERROR_INVALID_PARAMETER = 87
WAIT_OBJECT_0 = 0
END_WAIT_MS = 30000
TASK_PREFIX = "mutate-run-shard-"
TASK_NAME = re.compile(re.escape(TASK_PREFIX) + r"\d+")
OWNER_SUFFIX = ".owner"
MARKER_SUFFIX = ".suspended"
# What a launch keeps beside its owner file: the spec, the spec once claimed, and the task definition.
TASK_FILES = (".json", ".json.claimed", ".xml")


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


def _kernel32():
    """The kernel32 functions used here, typed so a handle is never cut to 32 bits, and the thread entry."""
    import ctypes
    from ctypes import wintypes

    class ThreadEntry(ctypes.Structure):
        _fields_ = [("dwSize", wintypes.DWORD), ("cntUsage", wintypes.DWORD), ("th32ThreadID", wintypes.DWORD),
                    ("th32OwnerProcessID", wintypes.DWORD), ("tpBasePri", wintypes.LONG),
                    ("tpDeltaPri", wintypes.LONG), ("dwFlags", wintypes.DWORD)]

    k = ctypes.WinDLL("kernel32", use_last_error=True)
    for name, restype, argtypes in (
            ("OpenProcess", wintypes.HANDLE, [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]),
            ("IsProcessInJob", wintypes.BOOL, [wintypes.HANDLE, wintypes.HANDLE, ctypes.POINTER(wintypes.BOOL)]),
            ("CreateToolhelp32Snapshot", wintypes.HANDLE, [wintypes.DWORD, wintypes.DWORD]),
            ("Thread32First", wintypes.BOOL, [wintypes.HANDLE, ctypes.POINTER(ThreadEntry)]),
            ("Thread32Next", wintypes.BOOL, [wintypes.HANDLE, ctypes.POINTER(ThreadEntry)]),
            ("OpenThread", wintypes.HANDLE, [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]),
            ("ResumeThread", wintypes.DWORD, [wintypes.HANDLE]),
            ("GetProcessIdOfThread", wintypes.DWORD, [wintypes.HANDLE]),
            ("GetProcessTimes", wintypes.BOOL, [wintypes.HANDLE, *[ctypes.POINTER(wintypes.FILETIME)] * 4]),
            ("TerminateProcess", wintypes.BOOL, [wintypes.HANDLE, wintypes.UINT]),
            ("WaitForSingleObject", wintypes.DWORD, [wintypes.HANDLE, wintypes.DWORD]),
            ("CloseHandle", wintypes.BOOL, [wintypes.HANDLE])):
        function = getattr(k, name)
        function.restype = restype
        function.argtypes = argtypes
    return ctypes, wintypes, k, ThreadEntry


def process_in_job(pid: int) -> bool:
    """Windows: whether the process is in any job (`IsProcessInJob` with a NULL job handle). A failed call raises
    OSError."""
    ctypes, wintypes, k, _ = _kernel32()
    handle = k.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, False, pid)
    if not handle:
        raise ctypes.WinError(ctypes.get_last_error())
    try:
        inside = wintypes.BOOL()
        if not k.IsProcessInJob(handle, None, ctypes.byref(inside)):
            raise ctypes.WinError(ctypes.get_last_error())
        return bool(inside.value)
    finally:
        k.CloseHandle(handle)


class ThreadGone(OSError):
    """A thread the snapshot listed has exited since: `OpenThread` finds no thread with its id
    (`ERROR_INVALID_PARAMETER`), or the id now names another process's thread. Any other refusal of the open is a
    plain OSError."""


def owned_threads(api, pid: int, access: int, skip_reused: bool = False) -> list:
    """A handle with access on each thread the snapshot lists for the process. A thread id is reused once its thread
    exits, so a thread whose owner (`GetProcessIdOfThread`) is now another process is closed, and then skipped with
    skip_reused, or else raises ThreadGone: this process's thread with that id has exited. The caller closes the
    handles returned; a failed step closes those opened and raises OSError."""
    threads = []
    try:
        for tid in api.thread_ids(pid):
            thread = api.open_thread(tid, access)
            try:
                mine = api.owner(thread) == pid
            except BaseException:
                api.close(thread)
                raise
            if mine:
                threads.append(thread)
                continue
            api.close(thread)
            if not skip_reused:
                raise ThreadGone(f"thread {tid} now names another process's thread")
    except BaseException:
        for thread in threads:
            api.close(thread)
        raise
    return threads


def resume_process(pid: int, api=None) -> None:
    """Windows: resume the suspended thread of a process started with CREATE_SUSPENDED. `subprocess` closes the
    thread's handle, so it is found again. OSError when a step fails or no thread of the process was suspended."""
    if api is None:
        api = ProcessApi()
    threads = owned_threads(api, pid, THREAD_SUSPEND_RESUME, skip_reused=True)
    resumed = 0
    try:
        for thread in threads:
            resumed += api.resume(thread) > 0
    finally:
        for thread in threads:
            api.close(thread)
    if not resumed:
        raise OSError(f"process {pid}: no suspended thread was resumed")


def suspend_counts(api, pid: int) -> list[int]:
    """The suspend count of each thread of the process, read with THREAD_QUERY_LIMITED_INFORMATION alone, so
    nothing is changed. OSError when a step fails."""
    threads = owned_threads(api, pid, THREAD_QUERY_LIMITED_INFORMATION)
    try:
        return [api.suspend_count(thread) for thread in threads]
    finally:
        for thread in threads:
            api.close(thread)


def _creation_time(k, ctypes, wintypes, handle) -> int:
    times = [wintypes.FILETIME() for _ in range(4)]
    if not k.GetProcessTimes(handle, *(ctypes.byref(t) for t in times)):
        raise ctypes.WinError(ctypes.get_last_error())
    return times[0].dwHighDateTime << 32 | times[0].dwLowDateTime


class ProcessApi:
    """The Windows calls of end_suspended and resume_process (the seam the sweep's tests replace). It has no call
    that suspends a thread: the sweep only reads suspend counts."""

    def __init__(self) -> None:
        self.ctypes, self.wintypes, self.k, self.ThreadEntry = _kernel32()
        self.nt = self.ctypes.WinDLL("ntdll")
        self.nt.NtQueryInformationThread.restype = self.ctypes.c_long
        self.nt.NtQueryInformationThread.argtypes = [
            self.wintypes.HANDLE, self.ctypes.c_int, self.ctypes.c_void_p, self.wintypes.ULONG,
            self.ctypes.POINTER(self.wintypes.ULONG)]

    def error(self) -> OSError:
        return self.ctypes.WinError(self.ctypes.get_last_error())

    def open(self, pid: int):
        """A handle on the running process for the query only (no right to end it), or None when no process has the
        pid or it has exited."""
        handle = self.k.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION | SYNCHRONIZE, False, pid)
        if not handle:
            if self.ctypes.get_last_error() == ERROR_INVALID_PARAMETER:
                return None
            raise self.error()
        if self.k.WaitForSingleObject(handle, 0) == WAIT_OBJECT_0:
            self.k.CloseHandle(handle)
            return None
        return handle

    def open_terminate(self, pid: int):
        """A handle that may end the process. Asked for only while a handle from open() is held, so the pid cannot
        have been reused in between and names the process whose creation time was checked."""
        handle = self.k.OpenProcess(PROCESS_TERMINATE | SYNCHRONIZE, False, pid)
        if not handle:
            raise self.error()
        return handle

    def created(self, handle) -> int:
        return _creation_time(self.k, self.ctypes, self.wintypes, handle)

    def thread_ids(self, pid: int) -> list[int]:
        """The ids of the process's threads, from a snapshot of the system's threads."""
        snapshot = self.k.CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD, 0)
        if snapshot == self.ctypes.c_void_p(-1).value:
            raise self.error()
        ids = []
        try:
            entry = self.ThreadEntry(dwSize=self.ctypes.sizeof(self.ThreadEntry))
            more = self.k.Thread32First(snapshot, self.ctypes.byref(entry))
            while more:
                if entry.th32OwnerProcessID == pid:
                    ids.append(entry.th32ThreadID)
                more = self.k.Thread32Next(snapshot, self.ctypes.byref(entry))
        finally:
            self.k.CloseHandle(snapshot)
        return ids

    def open_thread(self, tid: int, access: int):
        """A handle on the thread with access, and the limited query its owner check needs. ThreadGone when no
        thread has the id; OSError on any other refusal."""
        thread = self.k.OpenThread(access | THREAD_QUERY_LIMITED_INFORMATION, False, tid)
        if not thread:
            code = self.ctypes.get_last_error()
            if code == ERROR_INVALID_PARAMETER:
                raise ThreadGone(f"thread {tid} is gone")
            raise self.ctypes.WinError(code)
        return thread

    def owner(self, thread) -> int:
        pid = self.k.GetProcessIdOfThread(thread)
        if not pid:
            raise self.error()
        return pid

    def suspend_count(self, thread) -> int:
        """The thread's suspend count (NtQueryInformationThread, ThreadSuspendCount), read without changing it."""
        value = self.wintypes.ULONG()
        status = self.nt.NtQueryInformationThread(thread, THREAD_SUSPEND_COUNT_CLASS, self.ctypes.byref(value),
                                                  self.ctypes.sizeof(value), None)
        if status != 0:
            raise OSError(f"the suspend count query returned NTSTATUS {status & 0xFFFFFFFF:#010x}")
        return value.value

    def resume(self, thread) -> int:
        """Resume the thread once; the suspend count it had before. Only resume_process calls it."""
        previous = self.k.ResumeThread(thread)
        if previous == THREAD_FAILED:
            raise self.error()
        return previous

    def terminate(self, handle) -> None:
        """End the process and wait until it has exited, so its handles and working directory are free."""
        if not self.k.TerminateProcess(handle, 1):
            raise self.error()
        if self.k.WaitForSingleObject(handle, END_WAIT_MS) != WAIT_OBJECT_0:
            raise OSError("the process was told to end and has not exited")

    def close(self, handle) -> None:
        self.k.CloseHandle(handle)


def process_created(pid: int) -> int:
    """Windows: the creation time of the process, which with its pid names it for good."""
    api = ProcessApi()
    handle = api.open(pid)
    if handle is None:
        raise OSError(f"process {pid} is gone")
    try:
        return api.created(handle)
    finally:
        api.close(handle)


def end_suspended(pid: int, created: int, api=None) -> None:
    """End the process a killed launcher left suspended: the one with this pid and creation time, and only when every
    thread's suspend count reads 1 or more, so it was never resumed. A process with a running thread is left alone,
    and so is one with a thread gone before its open (row F48, amended 2026-12-31). Nothing is suspended or resumed
    here: counts are only read, so a sweep killed at any point changes nothing. OSError when that cannot be decided.
    Nothing on POSIX."""
    if api is None:
        if os.name != "nt":
            return
        api = ProcessApi()
    handle = api.open(pid)
    if handle is None:
        return
    try:
        if api.created(handle) != created:
            return
        try:
            counts = suspend_counts(api, pid)
        except ThreadGone:
            # A thread the snapshot listed has exited (gone before its open, or its id now another process's), which a
            # thread of a process never resumed cannot do by itself:
            # the process has run, or is being ended from outside. It is left alone; the rest must not decide, or a
            # running process whose only thread at 0 exited would be ended.
            return
        if not counts:
            raise OSError(f"process {pid}: no thread to examine")
        if min(counts) == 0:
            return
        ender = api.open_terminate(pid)
        try:
            api.terminate(ender)
        finally:
            api.close(ender)
    finally:
        api.close(handle)


class SuspendedMarker:
    """`<task>.suspended` in the spec directory: the pid and creation time of a wrapper started suspended, under the
    owner lock a sweep honours, so a launcher killed before the resume leaves what the next launch needs to end it."""

    def __init__(self, specs: Path) -> None:
        specs.mkdir(parents=True, exist_ok=True)
        name, self.owner = claim_owner(specs)
        self.path = specs / f"{name}{MARKER_SUFFIX}"

    def write(self, pid: int, created: int) -> None:
        self.path.write_text(json.dumps({"pid": pid, "created": created}) + "\n", encoding="utf-8")

    def release(self, remove: bool) -> None:
        """Drop the lock; with remove, the marker and owner file too. A removal that fails is reported and left to
        the next sweep."""
        if remove:
            try:
                self.path.unlink(missing_ok=True)
            except OSError as err:
                print(f"mutate_run_shard: {self.path.name} not removed: {err}", file=sys.stderr)
                remove = False
        self.owner.release(remove)


def reap_marker(path: Path) -> None:
    """Deal with a dead launch's marker, if there is one, and remove it; OSError keeps it for the next sweep."""
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
        pid, created = data["pid"], data["created"]
        if type(pid) is not int or type(created) is not int or pid <= 0:
            raise ValueError("not a process id and a creation time")
    except FileNotFoundError:
        return
    except (ValueError, KeyError, TypeError) as err:
        print(f"mutate_run_shard: corrupt marker {path.name} removed: {err}", file=sys.stderr)
    else:
        end_suspended(pid, created)
    path.unlink()


def start_breakaway(argv: list[str], cwd: Path, out: TextIO, specs: Path | None = None, popen=None,
                    in_job=None, resume=None, created=None) -> subprocess.Popen | None:
    """Windows: start argv suspended with breakaway and let it run only once it is verified to be in no job. A
    breakaway leaves the innermost job and each parent that allows it, so a start that succeeds can leave the
    process in an outer job. None, with the reason in out, when the start is refused or given up; a process given
    up is ended having run nothing. With specs, a marker there names the process while it is suspended."""
    popen = popen or subprocess.Popen
    flags = CREATE_NEW_PROCESS_GROUP | DETACHED_PROCESS | CREATE_BREAKAWAY_FROM_JOB | CREATE_SUSPENDED
    try:
        marker = SuspendedMarker(specs) if specs is not None else None
    except OSError as err:
        out.write(f"breakaway start given up (no marker: {err}); starting a one-shot scheduled task\n")
        return None
    try:
        child = popen(argv, cwd=cwd, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT,
                      creationflags=flags, close_fds=True)
    except OSError as err:
        if marker:
            marker.release(remove=True)
        out.write(f"breakaway refused ({err}); starting a one-shot scheduled task\n")
        return None
    resumed = False
    reason = ""
    try:
        if marker:
            marker.write(child.pid, (created or process_created)(child.pid))
        if (in_job or process_in_job)(child.pid):
            reason = "the process is still in a job after breakaway"
        elif child.poll() is not None:
            reason = "the process ended while suspended"
        else:
            (resume or resume_process)(child.pid)
            resumed = True
    except OSError as err:
        reason = str(err)
    finally:
        settled = resumed
        try:
            if not resumed:
                child.kill()
                child.wait()
                settled = True
        finally:
            # A process that could not be ended keeps its marker, unlocked, for the next sweep.
            if marker:
                marker.release(remove=settled)
    if resumed:
        return child
    out.write(f"breakaway start given up ({reason}); starting a one-shot scheduled task\n")
    return None


def spawn_detached(argv: list[str], cwd: Path, out_path: Path) -> subprocess.Popen | ScheduledStart:
    """Start argv detached from this process's session, its output in out_path; on Windows, when it cannot be
    started outside every job (start_breakaway), through a one-shot scheduled task instead."""
    with open(out_path, "w", encoding="utf-8") as out:
        if os.name != "nt":
            return subprocess.Popen(argv, cwd=cwd, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT,
                                    start_new_session=True, close_fds=True)
        child = start_breakaway(argv, cwd, out, specs_path())
        if child is not None:
            return child
    return schedule_once(argv, cwd, out_path)


def run_schtasks(args: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(["schtasks", *args], capture_output=True, text=True, check=False)


def specs_path() -> Path | None:
    """The directory for task specs, or None where there is no %LOCALAPPDATA%."""
    base = os.environ.get("LOCALAPPDATA", "")
    return Path(base) / TASK_PREFIX.rstrip("-") if base else None


def spec_dir() -> Path:
    """The user's own directory for task specs: %LOCALAPPDATA% is readable only by the user, SYSTEM and the
    administrators, the principals that can read this process's environment anyway."""
    path = specs_path()
    if path is None:
        raise UsageError("LOCALAPPDATA is not set: no private directory for the scheduled task's spec")
    path.mkdir(parents=True, exist_ok=True)
    return path


def task_xml(command: str, arguments: str, workdir: Path) -> str:
    """A task definition with no trigger (it runs on `/Run` only), run as the user who registers it in that user's
    session, that starts on battery, keeps running when the power goes, and has no execution limit: the wrapper's
    own `--timeout` bounds the job."""
    ns = "http://schemas.microsoft.com/windows/2004/02/mit/task"
    task = ET.Element("Task", {"version": "1.2", "xmlns": ns})
    info = ET.SubElement(task, "RegistrationInfo")
    ET.SubElement(info, "Description").text = "mutate_run_shard.py: a one-shot detached start"
    principal = ET.SubElement(ET.SubElement(task, "Principals"), "Principal", {"id": "Author"})
    ET.SubElement(principal, "LogonType").text = "InteractiveToken"
    ET.SubElement(principal, "RunLevel").text = "LeastPrivilege"
    settings = ET.SubElement(task, "Settings")
    for tag, value in (("MultipleInstancesPolicy", "IgnoreNew"), ("DisallowStartIfOnBatteries", "false"),
                       ("StopIfGoingOnBatteries", "false"), ("AllowStartOnDemand", "true"), ("Enabled", "true"),
                       ("ExecutionTimeLimit", "PT0S")):
        ET.SubElement(settings, tag).text = value
    action = ET.SubElement(ET.SubElement(task, "Actions", {"Context": "Author"}), "Exec")
    ET.SubElement(action, "Command").text = command
    ET.SubElement(action, "Arguments").text = arguments
    ET.SubElement(action, "WorkingDirectory").text = str(workdir)
    return '<?xml version="1.0" encoding="UTF-16"?>\n' + ET.tostring(task, encoding="unicode")


def try_lock(fd: int) -> bool:
    """Lock the open file without waiting; False while another holder has it. The lock goes when fd is closed, also
    by the operating system when its process dies."""
    try:
        if os.name == "nt":
            import msvcrt
            msvcrt.locking(fd, msvcrt.LK_NBLCK, 1)
        else:
            import fcntl
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        return False
    return True


def same_file(fd: int, path: Path) -> bool:
    try:
        return os.path.samestat(os.fstat(fd), os.stat(path))
    except FileNotFoundError:
        return False


class Owner:
    """A held lock on a launch's owner file: the launch, or a sweep of a dead one."""

    def __init__(self, path: Path, fd: int) -> None:
        self.path = path
        self.fd = fd

    def release(self, remove: bool) -> None:
        """Drop the lock; with remove, the file too. POSIX removes it under the lock. Windows removes no open file,
        so it closes first, and a removal refused then means another holds the file, whose it now is."""
        if remove and os.name != "nt":
            self.path.unlink(missing_ok=True)
        if os.name == "nt":
            import msvcrt
            os.lseek(self.fd, 0, os.SEEK_SET)
            msvcrt.locking(self.fd, msvcrt.LK_UNLCK, 1)
        os.close(self.fd)
        if remove and os.name == "nt":
            try:
                self.path.unlink(missing_ok=True)
            except PermissionError:
                pass


def claim_owner(specs: Path) -> tuple[str, Owner]:
    """A new task name and the lock on its owner file, held before any spec or task of that name exists. A sweep
    that met the file before it was locked has it locked or removed, so another name is taken."""
    for _ in range(REPLACE_TRIES):
        name = f"{TASK_PREFIX}{time.time_ns()}"
        path = specs / f"{name}{OWNER_SUFFIX}"
        try:
            fd = os.open(path, os.O_RDWR | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            time.sleep(REPLACE_PAUSE_S)
            continue
        if try_lock(fd):
            if same_file(fd, path):
                return name, Owner(path, fd)
        os.close(fd)
    raise OSError(f"no owner file could be locked in {specs} in {REPLACE_TRIES} tries")


def delete_task(name: str, schtasks) -> bool:
    """Delete the task; True when it is gone, whether deleted now or never registered."""
    proc = schtasks(["/Delete", "/F", "/TN", name])
    if proc.returncode == 0 or schtasks(["/Query", "/TN", name]).returncode != 0:
        return True
    print(f"mutate_run_shard: schtasks /Delete of {name} exited {proc.returncode}: "
          f"{(proc.stdout + proc.stderr).strip()}", file=sys.stderr)
    return False


def sweep_one(specs: Path, name: str, schtasks) -> None:
    """Remove what a dead launch left under name; do nothing while its launch holds the owner lock. A live launch
    holds it from before its spec exists until after its task is deleted, so a missing owner file is stale too."""
    path = specs / f"{name}{OWNER_SUFFIX}"
    try:
        fd = os.open(path, os.O_RDWR)
    except FileNotFoundError:
        fd = os.open(path, os.O_RDWR | os.O_CREAT, 0o600)
    if not try_lock(fd):
        os.close(fd)
        return
    owner = Owner(path, fd)
    gone = False
    try:
        for suffix in TASK_FILES:
            (specs / f"{name}{suffix}").unlink(missing_ok=True)
        reap_marker(specs / f"{name}{MARKER_SUFFIX}")
        gone = delete_task(name, schtasks)
    finally:
        # A marker not dealt with, or a task not deleted, keeps its owner file, so the next launch tries again.
        owner.release(remove=gone)


def sweep_stale(specs: Path, schtasks=None) -> None:
    """Sweep what launchers that were killed left in specs. A failure is reported and never stops a launch."""
    schtasks = schtasks if schtasks is not None else run_schtasks
    try:
        entries = [p.name for p in specs.iterdir()]
    except FileNotFoundError:
        return
    except OSError as err:
        print(f"mutate_run_shard: stale tasks not swept: {err}", file=sys.stderr)
        return
    names = set()
    for entry in entries:
        match = TASK_NAME.match(entry)
        if match and entry[match.end():] in (*TASK_FILES, MARKER_SUFFIX, OWNER_SUFFIX):
            names.add(match.group())
    for name in sorted(names):
        try:
            sweep_one(specs, name, schtasks)
        except OSError as err:
            print(f"mutate_run_shard: stale task {name} not swept: {err}", file=sys.stderr)


class ScheduledStart:
    """A wrapper started through a one-shot scheduled task. The task's process claims the spec by renaming it, so
    finish() can tell whether it started; its exit is not observable here (poll() is always None)."""

    def __init__(self, name: str, spec: Path, schtasks, owner: Owner) -> None:
        self.name = name
        self.spec = spec
        self.schtasks = schtasks
        self.owner = owner

    def poll(self) -> None:
        return None

    def finish(self) -> bool:
        """Delete the task and remove an unread spec, so the task cannot start later; True when it had started.
        Deleting a task leaves its running instance alone."""
        try:
            self.spec.unlink()
            started = False
        except FileNotFoundError:
            started = True
        self.owner.release(remove=delete_task(self.name, self.schtasks))
        return started


def schedule_once(argv: list[str], cwd: Path, out_path: Path, env: dict[str, str] | None = None,
                  schtasks=run_schtasks, specs: Path | None = None) -> ScheduledStart:
    """Windows: run argv once, now, as a scheduled task. A scheduled task starts with the user's own environment
    and none of this process's, so the task runs `task-start`, which reads the spec (argv, cwd, this process's
    environment and the output file) and runs argv with it. A refused `schtasks` step raises UsageError; that or a
    failed write leaves no task and no spec. The launch's owner lock is held until the task is deleted."""
    specs = specs if specs is not None else spec_dir()
    name, owner = claim_owner(specs)
    spec = specs / f"{name}.json"
    definition = specs / f"{name}.xml"
    created = False
    try:
        data = {"argv": argv, "cwd": str(cwd), "env": dict(os.environ if env is None else env), "out": str(out_path)}
        fd = os.open(spec, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(data, fh)
        arguments = subprocess.list2cmdline([str(Path(__file__).resolve()), "task-start", "--spec", str(spec)])
        definition.write_text(task_xml(sys.executable, arguments, specs), encoding="utf-16")
        with open(out_path, "a", encoding="utf-8") as out:
            out.write(f"scheduled task {name}\n")
        for args in (["/Create", "/F", "/TN", name, "/XML", str(definition)], ["/Run", "/TN", name]):
            proc = schtasks(args)
            if proc.returncode != 0:
                raise UsageError(f"schtasks {args[0]} exited {proc.returncode}: {(proc.stdout + proc.stderr).strip()}")
            created = True
    except BaseException:
        spec.unlink(missing_ok=True)
        if created:
            owner.release(remove=delete_task(name, schtasks))
        else:
            owner.release(remove=True)
        raise
    finally:
        definition.unlink(missing_ok=True)
    return ScheduledStart(name, spec, schtasks, owner)


def cmd_task_start(args: argparse.Namespace) -> int:
    """The scheduled task's process: claim the spec (a rename, so a launcher that gave up and removed it wins),
    delete it, and run the wrapper with the spec's argv, working directory and environment, appending its output
    to the launcher's file. It holds no handle and no working directory in the launcher's directories."""
    claimed = args.spec.with_name(args.spec.name + ".claimed")
    try:
        os.replace(args.spec, claimed)
    except FileNotFoundError:
        print(f"mutate_run_shard: {args.spec} is gone: the launcher gave up on this task; nothing run",
              file=sys.stderr)
        return 2
    try:
        data = json.loads(claimed.read_text(encoding="utf-8"))
    finally:
        claimed.unlink(missing_ok=True)
    with open(data["out"], "a", encoding="utf-8") as out:
        try:
            child = subprocess.Popen(data["argv"], cwd=data["cwd"], env=data["env"], stdin=subprocess.DEVNULL,
                                     stdout=out, stderr=subprocess.STDOUT, close_fds=True)
        except OSError as err:
            out.write(f"mutate_run_shard: the scheduled task could not start the wrapper: {err}\n")
            return 127
    return child.wait()


def wait_ready(ready: Path, child: subprocess.Popen | ScheduledStart | None, deadline: float) -> dict | None:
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
    specs = specs_path()
    if specs is not None:
        sweep_stale(specs)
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
    child = spawn_detached(argv, Path.cwd(), Path(str(log) + ".launch"))
    try:
        data = wait_ready(ready, child, time.monotonic() + args.ready_timeout)
    finally:
        started = child.finish() if isinstance(child, ScheduledStart) else True
    if data is None:
        if not started:
            print(f"FAIL host {args.host}: the scheduled task {child.name} never started within "
                  f"{args.ready_timeout:g} s; the task and its spec are removed, so it cannot start later")
            return 1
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
    ts = sub.add_parser("task-start", help="(Windows) the scheduled task's process: run the wrapper from its spec")
    ts.add_argument("--spec", type=Path, required=True)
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
        if args.cmd == "task-start":
            return cmd_task_start(args)
        return cmd_drive(args)
    except (UsageError, OSError, ValueError) as err:
        print(f"mutate_run_shard: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
