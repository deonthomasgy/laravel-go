#!/usr/bin/env python3
"""Verify the generated Laravel Go example catalog and documentation pages.

This compatibility command now verifies the Go translation pipeline. Use
``scripts/sync-go-examples.py --check`` directly for the same check.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main() -> int:
    command = [
        sys.executable,
        str(ROOT / "scripts" / "sync-go-examples.py"),
        "--check",
    ]
    return subprocess.run(command, cwd=ROOT, check=False).returncode


if __name__ == "__main__":
    raise SystemExit(main())
