#!/usr/bin/env python3
"""Run official Windows GUI-subsystem executable's actual CLI and check stderr/stdout."""
import os
from pathlib import Path
import subprocess
import sys

if os.name != "nt":
    raise SystemExit("Native Windows only")
exe=Path(sys.argv[1]).resolve()
for arg in sys.argv[2:]:
    directory=Path(arg).resolve()
    result=subprocess.run([str(exe),"plugin","check",str(directory)],stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=90)
    out=result.stdout.decode("utf-8",errors="replace")
    print(f"Official Winc CLI: {directory.name}\n{out}")
    assert result.returncode==0,(result.returncode,out)
    assert "0 errors, 0 warnings" in out,("CLI did not confirm zero errors/warnings",out)
