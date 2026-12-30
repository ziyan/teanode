#!/usr/bin/env python3
"""Keep the recorded test sleeps exact and explain the ones left."""

import os
from pathlib import Path
import re
import subprocess
import sys


MANIFEST = Path("scripts/tests-with-sleeps.txt")
SLEEP = re.compile(r"\btime\.Sleep\s*\(")


def sleep_counts() -> dict[str, int]:
    counts = {}
    for root in (Path("cmd"), Path("internal")):
        for path in root.rglob("*_test.go"):
            count = len(SLEEP.findall(path.read_text()))
            if count:
                counts[path.as_posix()] = count
    return counts


def previous_sleep_count() -> int:
    base = "origin/" + (os.environ.get("GITHUB_BASE_REF") or "main")
    if subprocess.run(["git", "rev-parse", "--verify", "--quiet", base + "^{commit}"], capture_output=True).returncode:
        raise RuntimeError(f"test sleep check: base branch {base} is unavailable; fetch it")
    merged = subprocess.run(["git", "merge-base", "HEAD", base], capture_output=True, text=True)
    if merged.returncode:
        raise RuntimeError(f"test sleep check: no merge base with {base}; fetch its history")
    result = subprocess.run(
        ["git", "grep", "-oE", r"time[.]Sleep[[:space:]]*[(]", merged.stdout.strip(), "--", "cmd/*_test.go", "internal/*_test.go"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode not in (0, 1):
        raise RuntimeError(result.stderr.strip())
    return len(result.stdout.splitlines())


def main() -> int:
    recorded = {}
    for line in MANIFEST.read_text().splitlines():
        path, count, reason = line.split("\t")
        if not reason.strip():
            print(f"test sleep has no reason: {path}", file=sys.stderr)
            return 1
        recorded[path] = int(count)
    actual = sleep_counts()
    if recorded != actual:
        print("test sleep manifest differs from the test files:", file=sys.stderr)
        for path in sorted(recorded.keys() | actual.keys()):
            if recorded.get(path) != actual.get(path):
                print(f"  {path}: recorded {recorded.get(path, 0)}, actual {actual.get(path, 0)}", file=sys.stderr)
        return 1
    try:
        previous = previous_sleep_count()
    except RuntimeError as err:
        print(err, file=sys.stderr)
        return 1
    total = sum(actual.values())
    if total > previous:
        print(f"test sleep count grew from {previous} to {total} compared with the merge base", file=sys.stderr)
        return 1
    print(f"test sleeps: {total} calls in {len(actual)} files; none grew")
    return 0


if __name__ == "__main__":
    sys.exit(main())
