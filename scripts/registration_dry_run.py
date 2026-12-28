#!/usr/bin/env python3
"""Print local TOML proposal; no network/PR changes. Commit must be supplied from main."""
import json,pathlib,re,subprocess,tomllib
root=pathlib.Path(__file__).resolve().parents[1]
commit=subprocess.check_output(["git","rev-parse","HEAD"],cwd=root,text=True).strip()
assert re.fullmatch("[a-f0-9]{40}",commit)
m=json.loads((root/"plugins/code-runner/plugin.json").read_text())
assert m["id"]=="dot.sbt-file-run" and len(m["main"]["binaries"])==4
toml=f'''repository = "EthanDot666/winc-code-runner"
owner_id = 374635107
repository_id = 1515079947
path = "plugins/code-runner"
version = "{m['version']}"
commit = "{commit}"

[[authors]]
name = "Ethan Dot"
github = "EthanDot666"
'''
assert tomllib.loads(toml)["version"]==m["version"]
print("# DRY-RUN: plugins/"+m["id"]+".toml (not submitted)")
print(toml,end="")
