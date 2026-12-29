#!/usr/bin/env python3
"""Native RPC helper, actual interpreter, controlled inherited PATH/alias fixtures."""
from pathlib import Path
import os,json,sys,tempfile,subprocess
from integration import Host

binary=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="runner-python-discovery-") as d:
    root=Path(d);file=root/"test.py"
    file.write_text("import sys; print('HELLO ' + repr(sys.argv[1:]))\n",encoding="utf-8")
    python=Path(sys.executable).resolve()
    directory=python.parent
    alias=root/"Microsoft"/"WindowsApps";alias.mkdir(parents=True)
    for name in (("python.exe","python3.exe") if os.name=="nt" else ("python","python3")):
        (alias/name).touch();(alias/name).chmod(0o700)
    clean=os.environ.copy()
    for key in ("VIRTUAL_ENV","CONDA_PREFIX"):clean.pop(key,None)
    def actuate(h,kind):
        h.send("winc/action",{"action":kind,"context":{"path":str(file),"remote":None}})
    def program(req):
        args=req["params"]["argv"]
        plan=json.loads(next(a.split("=",1)[1] for a in args if a.startswith("--executors=")))
        return plan["*"][0][0]
    # On Unix sys.executable may resolve to python3.11, but the containing
    # directory normally also provides python3. On Windows use real python.exe.
    env=dict(clean,PATH=str(alias)+os.pathsep+str(directory)+os.pathsep+clean.get("PATH",""))
    h=Host(binary,root,{"programArgs":'--name "two words"'},env)
    actuate(h,"run");msg=h.read("winc/openTerminal");selected=Path(program(msg))
    assert selected.parent==directory,(selected,directory)
    # Terminal environment can differ: exact absolute executable remains pinned.
    run=subprocess.run(msg["params"]["argv"],cwd=root,env=dict(clean,PATH=str(alias)+os.pathsep+clean.get("PATH","")),capture_output=True,text=True,timeout=30)
    assert run.returncode==0 and "HELLO" in run.stdout and "two words" in run.stdout,(run.returncode,run.stdout,run.stderr)
    h.reply(msg,{"id":1});h.send("winc/terminalExited",{"id":1,"code":0});rel=h.read("winc/releaseTerminal");h.reply(rel,{})
    actuate(h,"preview-run");preview=h.read("winc/showPick")
    preview_text="".join(x["detail"] for x in preview["params"]["items"])
    assert str(selected).replace("\\","\\\\") in preview_text or str(selected) in preview_text,preview_text
    h.reply(preview,{"index":None})
    actuate(h,"rerun");rerun=h.read("winc/openTerminal");assert program(rerun)==str(selected)
    h.close()
    h=Host(binary,root,{},dict(clean,PATH=str(alias)))
    actuate(h,"run");notice=h.read("winc/notify");assert "no usable Python interpreter" in notice["params"]["message"],notice
    h.close()
    h=Host(binary,root,{"languageOverrides":json.dumps({"python":{"tool":str(python)}})},dict(clean,PATH=str(alias)))
    actuate(h,"run");msg=h.read("winc/openTerminal");assert program(msg)==str(python)
    run=subprocess.run(msg["params"]["argv"],cwd=root,env=clean,capture_output=True,text=True,timeout=30)
    assert run.returncode==0 and "HELLO" in run.stdout,(run.returncode,run.stdout,run.stderr)
    h.close()
print("PASS actual Python execution through generated --executors; alias before real PATH, missing notice, explicit override, preview/rerun stable, differing terminal PATH")
