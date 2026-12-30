"""Shared fixtures for the scripts' tests: temporary git repositories and script runs.

Commits are made with git plumbing (write-tree, commit-tree, update-ref), so no hook runs and no
editor opens. Nothing here touches the working tree of this repository.
"""
from __future__ import annotations

import atexit
import contextlib
import os
import shutil
import stat
import subprocess
import sys
import tempfile
from pathlib import Path
from unittest import mock

SCRIPTS = Path(__file__).resolve().parent
REPO = SCRIPTS.parent

_GIT_ENV = {
    "GIT_AUTHOR_NAME": "fixture",
    "GIT_AUTHOR_EMAIL": "fixture@example.invalid",
    "GIT_COMMITTER_NAME": "fixture",
    "GIT_COMMITTER_EMAIL": "fixture@example.invalid",
    "GIT_CONFIG_NOSYSTEM": "1",
}


def git(repo: Path, *args: str, stdin: str | None = None) -> str:
    """Run git in repo with hooks off and return stdout; raise on failure."""
    env = {**os.environ, **_GIT_ENV}
    proc = subprocess.run(["git", "-c", f"core.hooksPath={os.devnull}", "-C", str(repo), *args],
                          input=stdin, capture_output=True, text=True, env=env, check=False)
    if proc.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)}: {proc.stderr.strip()}")
    return proc.stdout


def _clear_read_only(func, path, _exc) -> None:
    """shutil.rmtree onexc handler: clear the read-only bit (git object files on Windows) and retry."""
    os.chmod(path, stat.S_IWRITE)
    func(path)


def remove_tree(path: Path) -> None:
    """Remove a directory tree, git object files included, on every OS."""
    shutil.rmtree(path, onexc=_clear_read_only)


def init_repo(path: Path, files: dict[str, str]) -> str:
    """Create a git repository at path holding files, commit them, and return the commit id."""
    path.mkdir(parents=True, exist_ok=True)
    git(path, "init", "--quiet", "-b", "main")
    write_files(path, files)
    return commit_all(path)


def commit_all(path: Path) -> str:
    """Stage everything in path and commit it with plumbing; return the commit id."""
    git(path, "add", "-A")
    tree = git(path, "write-tree").strip()
    parents: list[str] = []
    head = subprocess.run(["git", "-C", str(path), "rev-parse", "--verify", "--quiet", "HEAD"],
                          capture_output=True, text=True, check=False)
    if head.returncode == 0:
        parents = ["-p", head.stdout.strip()]
    commit = git(path, "commit-tree", tree, *parents, stdin="fixture\n").strip()
    git(path, "update-ref", "refs/heads/main", commit)
    return commit


def write_files(root: Path, files: dict[str, str]) -> None:
    """Write each relative path in files under root, creating directories."""
    for rel, text in files.items():
        target = root / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text, encoding="utf-8", newline="\n")


def run_script(name: str, *args: str, cwd: Path | None = None,
               env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    """Run scripts/<name> with this interpreter; never raise on a non-zero exit."""
    full_env = {**os.environ, **(env or {})}
    return subprocess.run([sys.executable, str(SCRIPTS / name), *args], cwd=cwd, capture_output=True,
                          text=True, env=full_env, check=False, timeout=600)


_STUB_DIR: tempfile.TemporaryDirectory[str] | None = None
_STUB_BIN: Path | None = None
_STUB_COUNT = 0


def build_stub_go() -> Path:
    """Compile testdata/stubgo once per run with the real go build; return the binary (`.exe` on Windows).

    One Go program serves every OS, so no test writes a `#!` script, which Windows cannot run.
    """
    global _STUB_DIR, _STUB_BIN
    if _STUB_BIN is not None:
        return _STUB_BIN
    go = shutil.which("go")
    if go is None:
        raise RuntimeError("no go on PATH to build the stub go")
    _STUB_DIR = tempfile.TemporaryDirectory(prefix="stubgo-")
    atexit.register(_STUB_DIR.cleanup)
    out = Path(_STUB_DIR.name) / ("stubgo.exe" if os.name == "nt" else "stubgo")
    proc = subprocess.run([go, "build", "-o", str(out), str(REPO / "testdata" / "stubgo" / "main.go")],
                          capture_output=True, text=True, check=False, timeout=600,
                          env={**os.environ, "GOTOOLCHAIN": "local", "GOFLAGS": ""}, cwd=_STUB_DIR.name)
    if proc.returncode != 0:
        raise RuntimeError(f"go build of the stub go failed: {proc.stderr.strip()}")
    _STUB_BIN = out
    return out


def make_stub_go(version: str, *, need_gotoolchain_local: bool = False) -> str:
    """A copy of the stub go that answers `go env GOVERSION` with version; return its path.

    With need_gotoolchain_local the copy reports go0.0.0 unless GOTOOLCHAIN is `local`.
    """
    global _STUB_COUNT
    base = build_stub_go()
    _STUB_COUNT += 1
    copy = base.with_name(f"go{_STUB_COUNT}{base.suffix}")
    shutil.copyfile(base, copy)
    copy.chmod(0o755)
    cfg = version + "\n" + ("need-gotoolchain-local\n" if need_gotoolchain_local else "")
    Path(str(copy) + ".cfg").write_text(cfg, encoding="utf-8", newline="\n")
    return str(copy)


@contextlib.contextmanager
def refused_reads(name: str, errors: list):
    """The first len(errors) reads of a file called name raise them in turn; yields the list of its reads."""
    real = Path.read_text
    pending, reads = list(errors), []

    def read_text(path: Path, *args, **kwargs) -> str:
        if path.name == name:
            reads.append(path)
            if pending:
                raise pending.pop(0)(13, "injected refusal", str(path))
        return real(path, *args, **kwargs)

    with mock.patch.object(Path, "read_text", read_text):
        yield reads


def fail_lines(output: str) -> list[str]:
    """The FAIL lines of a gate's output."""
    return [line for line in output.splitlines() if line.startswith("FAIL")]
