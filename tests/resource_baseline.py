#!/usr/bin/env python3
"""Fetch one pinned public prior release solely for same-machine CI comparison."""
import hashlib
import os
import sys
import urllib.request
import zipfile
from pathlib import Path

URL="https://github.com/EthanDot666/winc-code-runner/releases/download/v0.17.0/winc-code-runner-0.17.0.zip"
SHA="015ff22443ba6a567c3c4cf445be7fbd46b432a7347b5e80d44e33a4b5b9ba77"
SIZE=3409260
root=Path(sys.argv[1]);root.mkdir(parents=True,exist_ok=True)
archive=root/"baseline.zip"
with urllib.request.urlopen(urllib.request.Request(URL,headers={"User-Agent":"winc-code-runner-ci"}),timeout=90) as response:
    data=response.read(SIZE+1)
assert len(data)==SIZE and hashlib.sha256(data).hexdigest()==SHA,"baseline release checksum mismatch"
archive.write_bytes(data)
name="winc-code-runner.exe" if os.name=="nt" else "winc-code-runner"
with zipfile.ZipFile(archive) as z:
    info=z.getinfo("bin/"+name)
    assert info.file_size<16*1024*1024
    file=root/name;file.write_bytes(z.read(info))
if os.name!="nt":file.chmod(0o700)
print("Verified public baseline v0.17.0 SHA256",SHA)
