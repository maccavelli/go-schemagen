#!/usr/bin/env python3
"""Run a command inside a new Windows job object that refuses breakaway, as GitHub's Windows runner does.

Usage: no_breakaway_job.py [--allow-breakaway | --nested] -- CMD...

The command starts suspended, is put in a fresh job whose limits leave `JOB_OBJECT_LIMIT_BREAKAWAY_OK` and
`JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK` unset (--allow-breakaway, the control, sets the first only: the second would
take every child out of the job unasked, and no straggler could be seen), and is then resumed, so
it and every process it starts are in the job from their first instruction; a `CREATE_BREAKAWAY_FROM_JOB` start
inside it fails with WinError 5. A job nests inside the one this process is in, if any.

--nested puts the command in a second job inside the first, one that allows breakaway: a breakaway start succeeds
there and leaves only the inner job, so the new process stays in the outer one, which counts it as a straggler.
The command is assigned to the outer job first, then the inner, as Windows requires to nest them.

When the command ends, a process it left in the job is a straggler: each is counted, the job is ended, and the
harness exits 1 with a FAIL line even when the command exited 0. Otherwise it exits with the command's status. On
stderr it writes `NO-BREAKAWAY-JOB {"exit": N, "stragglers": M}`. Exit 2 on a usage error and on a host with no job
objects (every OS but Windows).
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import time

JobObjectBasicAccountingInformation = 1
JobObjectExtendedLimitInformation = 9
JOB_OBJECT_LIMIT_BREAKAWAY_OK = 0x00000800
JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK = 0x00001000
CREATE_SUSPENDED = 0x00000004
PROCESS_SET_QUOTA = 0x0100
PROCESS_TERMINATE = 0x0001
PROCESS_SUSPEND_RESUME = 0x0800
# After the job is ended, its processes are counted again up to this many times, a short pause apart.
DRAIN_TRIES = 200
DRAIN_PAUSE_S = 0.05


class UsageError(Exception):
    pass


def _win32():
    """The kernel32 and ntdll functions used here, typed so a handle is never cut to 32 bits."""
    import ctypes
    from ctypes import wintypes

    class Basic(ctypes.Structure):
        _fields_ = [("PerProcessUserTimeLimit", ctypes.c_int64), ("PerJobUserTimeLimit", ctypes.c_int64),
                    ("LimitFlags", wintypes.DWORD), ("MinimumWorkingSetSize", ctypes.c_size_t),
                    ("MaximumWorkingSetSize", ctypes.c_size_t), ("ActiveProcessLimit", wintypes.DWORD),
                    ("Affinity", ctypes.c_size_t), ("PriorityClass", wintypes.DWORD),
                    ("SchedulingClass", wintypes.DWORD)]

    class Extended(ctypes.Structure):
        # The breakaway limits can be set only through this structure (JobObjectExtendedLimitInformation).
        _fields_ = [("BasicLimitInformation", Basic), ("IoInfo", ctypes.c_uint64 * 6),
                    ("ProcessMemoryLimit", ctypes.c_size_t), ("JobMemoryLimit", ctypes.c_size_t),
                    ("PeakProcessMemoryUsed", ctypes.c_size_t), ("PeakJobMemoryUsed", ctypes.c_size_t)]

    class Accounting(ctypes.Structure):
        _fields_ = [("TotalUserTime", ctypes.c_int64), ("TotalKernelTime", ctypes.c_int64),
                    ("ThisPeriodTotalUserTime", ctypes.c_int64), ("ThisPeriodTotalKernelTime", ctypes.c_int64),
                    ("TotalPageFaultCount", wintypes.DWORD), ("TotalProcesses", wintypes.DWORD),
                    ("ActiveProcesses", wintypes.DWORD), ("TotalTerminatedProcesses", wintypes.DWORD)]

    k = ctypes.WinDLL("kernel32", use_last_error=True)
    nt = ctypes.WinDLL("ntdll")
    k.CreateJobObjectW.restype = wintypes.HANDLE
    k.CreateJobObjectW.argtypes = [ctypes.c_void_p, wintypes.LPCWSTR]
    k.SetInformationJobObject.restype = wintypes.BOOL
    k.SetInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD]
    k.QueryInformationJobObject.restype = wintypes.BOOL
    k.QueryInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD,
                                            ctypes.POINTER(wintypes.DWORD)]
    k.AssignProcessToJobObject.restype = wintypes.BOOL
    k.AssignProcessToJobObject.argtypes = [wintypes.HANDLE, wintypes.HANDLE]
    k.TerminateJobObject.restype = wintypes.BOOL
    k.TerminateJobObject.argtypes = [wintypes.HANDLE, wintypes.UINT]
    k.OpenProcess.restype = wintypes.HANDLE
    k.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
    k.CloseHandle.restype = wintypes.BOOL
    k.CloseHandle.argtypes = [wintypes.HANDLE]
    nt.NtResumeProcess.restype = ctypes.c_long
    nt.NtResumeProcess.argtypes = [wintypes.HANDLE]
    return ctypes, k, nt, Extended, Accounting


def _check(ok, what: str, ctypes) -> None:
    if not ok:
        raise OSError(ctypes.get_last_error(), f"{what} failed")


def active_processes(job, k, ctypes, Accounting) -> int:
    info = Accounting()
    _check(k.QueryInformationJobObject(job, JobObjectBasicAccountingInformation, ctypes.byref(info),
                                       ctypes.sizeof(info), None), "QueryInformationJobObject", ctypes)
    return int(info.ActiveProcesses)


def create_job(allow_breakaway: bool, k, ctypes, Extended):
    job = k.CreateJobObjectW(None, None)
    _check(job, "CreateJobObjectW", ctypes)
    limits = Extended()
    if allow_breakaway:
        limits.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_BREAKAWAY_OK
    ok = k.SetInformationJobObject(job, JobObjectExtendedLimitInformation, ctypes.byref(limits),
                                   ctypes.sizeof(limits))
    if not ok:
        error = ctypes.get_last_error()
        k.CloseHandle(job)
        raise OSError(error, "SetInformationJobObject failed")
    return job


def run_in_job(argv: list[str], allow_breakaway: bool = False, nested: bool = False) -> tuple[int, int]:
    """Run argv in a new job (nested: in a second one inside it that allows breakaway); return (its exit status,
    the processes it left in the outer job, since ended)."""
    if os.name != "nt":
        raise UsageError("job objects are Windows only")
    ctypes, k, nt, Extended, Accounting = _win32()
    job = create_job(allow_breakaway, k, ctypes, Extended)
    inner = None
    try:
        if nested:
            inner = create_job(True, k, ctypes, Extended)
        proc = subprocess.Popen(argv, creationflags=CREATE_SUSPENDED)
        handle = None
        try:
            handle = k.OpenProcess(PROCESS_SET_QUOTA | PROCESS_TERMINATE | PROCESS_SUSPEND_RESUME, False, proc.pid)
            _check(handle, "OpenProcess", ctypes)
            _check(k.AssignProcessToJobObject(job, handle), "AssignProcessToJobObject", ctypes)
            if inner:
                _check(k.AssignProcessToJobObject(inner, handle), "AssignProcessToJobObject (inner)", ctypes)
            status = nt.NtResumeProcess(handle)
            if status != 0:
                raise OSError(status, f"NtResumeProcess failed (NTSTATUS {status & 0xFFFFFFFF:#x})")
        except BaseException:
            # The command is still suspended: end it, or it stays so for ever.
            proc.kill()
            proc.wait()
            raise
        finally:
            if handle:
                k.CloseHandle(handle)
        code = proc.wait()
        stragglers = active_processes(job, k, ctypes, Accounting)
        if stragglers:
            _check(k.TerminateJobObject(job, 1), "TerminateJobObject", ctypes)
            for _ in range(DRAIN_TRIES):
                if active_processes(job, k, ctypes, Accounting) == 0:
                    break
                time.sleep(DRAIN_PAUSE_S)
        return code, stragglers
    finally:
        if inner:
            k.CloseHandle(inner)
        k.CloseHandle(job)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    kind = ap.add_mutually_exclusive_group()
    kind.add_argument("--allow-breakaway", action="store_true", help="the control: a job that allows breakaway")
    kind.add_argument("--nested", action="store_true",
                      help="a job that allows breakaway inside one that refuses it")
    ap.add_argument("cmd", nargs="*", help="the command, after --")
    args = ap.parse_args(argv)
    try:
        if not args.cmd:
            raise UsageError("no command given")
        code, stragglers = run_in_job(args.cmd, args.allow_breakaway, args.nested)
    except (UsageError, OSError) as err:
        print(f"no_breakaway_job: {err}", file=sys.stderr)
        return 2
    print("NO-BREAKAWAY-JOB " + json.dumps({"exit": code, "stragglers": stragglers}), file=sys.stderr, flush=True)
    if stragglers:
        print(f"FAIL stragglers: {stragglers} process(es) left in the job by the command; ended", file=sys.stderr)
        return 1
    return code


if __name__ == "__main__":
    sys.exit(main())
