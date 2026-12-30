"""Tests of scripts/no_breakaway_job.py: a Windows job object that refuses breakaway, as the CI runner's does.

GitHub's Windows runner starts every step inside a job object that does not allow breakaway, so a
`CREATE_BREAKAWAY_FROM_JOB` start fails there with WinError 5 (the dated deviation of 2026-12-30, CI's breakaway, in
docs/decisions/0003-PLAN-fast-mutation-runs.md). The harness puts a command in such a job on any Windows host, so a
laptop and the tests can meet the same refusal. Job objects exist only on Windows; elsewhere the harness refuses
with exit 2, which the last test checks.
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
import types
import unittest
from unittest import mock

import no_breakaway_job
from testsupport import SCRIPTS

HARNESS = str(SCRIPTS / "no_breakaway_job.py")

# Tries a start that breaks away from the job; prints `allowed` or `refused <winerror>`.
BREAKAWAY_PROBE = r'''
import subprocess, sys
try:
    subprocess.Popen([sys.executable, "-c", "pass"], creationflags=0x01000000 | 0x00000008 | 0x00000200).wait()
    print("allowed")
except OSError as err:
    print("refused", getattr(err, "winerror", None))
'''

# Prints the limit flags of the innermost job this process is in, or `none` when it is in no job.
LIMITS_PROBE = r'''
import ctypes
from ctypes import wintypes
k = ctypes.WinDLL("kernel32", use_last_error=True)
class Basic(ctypes.Structure):
    _fields_ = [("a", ctypes.c_int64), ("b", ctypes.c_int64), ("flags", wintypes.DWORD), ("mn", ctypes.c_size_t),
                ("mx", ctypes.c_size_t), ("apl", wintypes.DWORD), ("aff", ctypes.c_size_t), ("pc", wintypes.DWORD),
                ("sc", wintypes.DWORD)]
k.IsProcessInJob.argtypes = [wintypes.HANDLE, wintypes.HANDLE, ctypes.POINTER(wintypes.BOOL)]
k.QueryInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD,
                                        ctypes.POINTER(wintypes.DWORD)]
k.GetCurrentProcess.restype = wintypes.HANDLE
inside = wintypes.BOOL()
k.IsProcessInJob(k.GetCurrentProcess(), None, ctypes.byref(inside))
if not inside.value:
    print("none")
else:
    info = Basic()
    if not k.QueryInformationJobObject(None, 2, ctypes.byref(info), ctypes.sizeof(info), None):
        print("error", ctypes.get_last_error())
    else:
        print(hex(info.flags))
'''

# Starts a grandchild that outlives it, prints the grandchild's pid and exits 0.
STRAGGLER_PROBE = r'''
import subprocess, sys
child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(600)"])
print(child.pid)
'''

# Starts a child that breaks away from the innermost job and stays alive; prints its pid.
BREAKAWAY_STRAGGLER_PROBE = r'''
import subprocess, sys
child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(600)"],
                         creationflags=0x01000000 | 0x00000008 | 0x00000200)
print(child.pid)
'''

JOB_OBJECT_LIMIT_BREAKAWAY_OK = 0x00000800
JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK = 0x00001000


def harness(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, HARNESS, *args], capture_output=True, text=True, check=False, timeout=300)


def python(code: str) -> list[str]:
    return [sys.executable, "-c", code]


def result_line(proc: subprocess.CompletedProcess[str]) -> dict:
    for line in proc.stderr.splitlines():
        if line.startswith("NO-BREAKAWAY-JOB "):
            return json.loads(line.split(" ", 1)[1])
    raise AssertionError(f"no NO-BREAKAWAY-JOB line: {proc.stdout + proc.stderr}")


def alive(pid: int) -> bool:
    import ctypes
    from ctypes import wintypes
    k = ctypes.WinDLL("kernel32", use_last_error=True)
    k.OpenProcess.restype = wintypes.HANDLE
    k.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
    k.GetExitCodeProcess.argtypes = [wintypes.HANDLE, ctypes.POINTER(wintypes.DWORD)]
    k.CloseHandle.argtypes = [wintypes.HANDLE]
    handle = k.OpenProcess(0x1000, False, pid)  # PROCESS_QUERY_LIMITED_INFORMATION
    if not handle:
        return False
    try:
        code = wintypes.DWORD()
        k.GetExitCodeProcess(handle, ctypes.byref(code))
        return code.value == 259  # STILL_ACTIVE
    finally:
        k.CloseHandle(handle)


@unittest.skipUnless(os.name == "nt", "job objects are Windows only; the refusal elsewhere is tested below")
class NoBreakawayJobTest(unittest.TestCase):
    def test_breakaway_is_refused_inside_the_job(self) -> None:
        proc = harness("--", *python(BREAKAWAY_PROBE))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(proc.stdout.strip(), "refused 5")

    def test_the_control_job_allows_breakaway(self) -> None:
        # Breakaway is decided by the innermost job: a start from a job that allows it succeeds even when an outer
        # job (CI's runner, or this harness run inside itself) refuses it, and the new process stays in that outer
        # job (seen on a Windows laptop, 2026-12-30). So the control is `allowed` on every host.
        proc = harness("--allow-breakaway", "--", *python(BREAKAWAY_PROBE))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(proc.stdout.strip(), "allowed")

    def test_the_command_runs_in_a_job_without_breakaway(self) -> None:
        proc = harness("--", *python(LIMITS_PROBE))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        flags = proc.stdout.strip()
        self.assertTrue(flags.startswith("0x"), flags)
        self.assertEqual(int(flags, 16) & (JOB_OBJECT_LIMIT_BREAKAWAY_OK | JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK), 0)

    def test_the_control_job_sets_only_the_asked_for_breakaway(self) -> None:
        # Silent breakaway would take every child out of the job, so no straggler could be seen.
        proc = harness("--allow-breakaway", "--", *python(LIMITS_PROBE))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        flags = int(proc.stdout.strip(), 16)
        self.assertEqual(flags & (JOB_OBJECT_LIMIT_BREAKAWAY_OK | JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK),
                         JOB_OBJECT_LIMIT_BREAKAWAY_OK)

    def test_the_nested_inner_job_allows_breakaway(self) -> None:
        proc = harness("--nested", "--", *python(LIMITS_PROBE))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        flags = int(proc.stdout.strip(), 16)
        self.assertEqual(flags & (JOB_OBJECT_LIMIT_BREAKAWAY_OK | JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK),
                         JOB_OBJECT_LIMIT_BREAKAWAY_OK)

    def test_a_breakaway_from_the_nested_inner_job_stays_in_the_outer(self) -> None:
        proc = harness("--nested", "--", *python(BREAKAWAY_STRAGGLER_PROBE))
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        # A probe that fails also exits 1: only the result line tells it from a straggler.
        self.assertEqual(result_line(proc), {"exit": 0, "stragglers": 1}, proc.stdout + proc.stderr)
        pid = int(proc.stdout.strip())
        self.assertFalse(alive(pid), "the straggler was left running")

    def test_a_refused_open_ends_the_suspended_command(self) -> None:
        ctypes, k, nt, extended, accounting = no_breakaway_job._win32()
        k.OpenProcess = lambda *args: None
        started: list[subprocess.Popen] = []
        real = subprocess.Popen

        def popen(*args, **kwargs):
            started.append(real(*args, **kwargs))
            return started[-1]

        with mock.patch.object(no_breakaway_job, "_win32", lambda: (ctypes, k, nt, extended, accounting)), \
                mock.patch.object(no_breakaway_job.subprocess, "Popen", popen), self.assertRaises(OSError):
            no_breakaway_job.run_in_job(python("pass"))
        [proc] = started
        ended = proc.returncode
        if ended is None:
            proc.kill()
            proc.wait()
        self.assertIsNotNone(ended, "the command was left suspended")

    def test_the_exit_status_passes_through(self) -> None:
        proc = harness("--", *python("import sys; sys.exit(7)"))
        self.assertEqual(proc.returncode, 7, proc.stdout + proc.stderr)
        self.assertEqual(result_line(proc), {"exit": 7, "stragglers": 0})

    def test_a_straggler_is_reported_and_ended(self) -> None:
        proc = harness("--", *python(STRAGGLER_PROBE))
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(result_line(proc), {"exit": 0, "stragglers": 1}, proc.stdout + proc.stderr)
        pid = int(proc.stdout.strip())
        self.assertIn("FAIL stragglers:", proc.stderr)
        self.assertFalse(alive(pid), "the straggler was left running")


class SuspendedCommandTest(unittest.TestCase):
    """On every OS, with stand-ins for the Windows calls: a command that cannot be opened is not left suspended."""

    def test_a_refused_open_kills_the_command(self) -> None:
        ended: list[str] = []
        proc = types.SimpleNamespace(pid=1, kill=lambda: ended.append("kill"), wait=lambda: ended.append("wait"))
        kernel = types.SimpleNamespace(CreateJobObjectW=lambda *a: 1, SetInformationJobObject=lambda *a: True,
                                       OpenProcess=lambda *a: None, CloseHandle=lambda *a: True)
        ctypes = types.SimpleNamespace(byref=lambda x: x, sizeof=lambda x: 0, get_last_error=lambda: 5)

        def limits():
            return types.SimpleNamespace(BasicLimitInformation=types.SimpleNamespace(LimitFlags=0))

        with mock.patch.object(no_breakaway_job, "os", types.SimpleNamespace(name="nt")), \
                mock.patch.object(no_breakaway_job, "_win32", lambda: (ctypes, kernel, None, limits, None)), \
                mock.patch.object(no_breakaway_job, "subprocess",
                                  types.SimpleNamespace(Popen=lambda *a, **k: proc)), \
                self.assertRaisesRegex(OSError, "OpenProcess"):
            no_breakaway_job.run_in_job(["x"])
        self.assertEqual(ended, ["kill", "wait"], "the command was left suspended")


class NoBreakawayJobElsewhereTest(unittest.TestCase):
    @unittest.skipIf(os.name == "nt", "the refusal is for hosts with no job objects")
    def test_refuses_off_windows(self) -> None:
        proc = harness("--", sys.executable, "-c", "pass")
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        self.assertIn("Windows only", proc.stderr)

    def test_refuses_no_command(self) -> None:
        proc = harness("--")
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
