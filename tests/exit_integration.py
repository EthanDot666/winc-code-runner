#!/usr/bin/env python3
"""Real native helper exit codes and stable Winc protocol metadata only."""
import json
import os
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from integration import Host
from project_integration import send_action, choose_project, put

def begin(h,p):
    send_action(h,"run",p)
    return h.read("winc/openTerminal")

def run(q, expected, token, env=None, stdin=None):
    p=q["params"]
    o=subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,
                     input=stdin,capture_output=True,text=True,encoding="utf-8",timeout=60)
    assert o.returncode==expected,(o.returncode,o.stdout,o.stderr)
    if token:
        assert token in o.stdout,(token,o.stdout,o.stderr)
    else:
        assert "[Code Runner] Done:" not in o.stdout,o.stdout
    return o

def finish(h,q,tid,code,early=False,signal=None):
    e={"id":tid,"code":code}
    if signal:e["signal"]=signal
    if early:h.send("winc/terminalExited",e)
    h.reply(q,{"id":tid})
    if not early:h.send("winc/terminalExited",e)
    rel=h.read("winc/releaseTerminal")
    assert rel["params"]["id"]==tid
    h.reply(rel,{})

def history(h,p):
    send_action(h,"history",p)
    picker=h.read("winc/showPick")
    items=picker["params"]["items"]
    h.reply(picker,{"index":None})
    return items

def test(binary,root):
    file=put(root/"script space 中文.zz","ignored")
    def stages(code):
        return [[sys.executable,"-c",f"import sys,time;time.sleep(.025);sys.exit({code})"]]
    settings={"showExecutionSummary":True,"customExecutors":json.dumps({"zz":stages(7)})}
    h=Host(binary,root,settings)
    q=begin(h,file)
    assert "--summary=true" in q["params"]["argv"]
    h.reply(q,{"id":1})
    o=run(q,7,"launcher exit code 7 (failed)")
    assert "elapsed " in o.stdout
    h.send("winc/terminalExited",{"id":1,"code":o.returncode})
    h.reply(h.read("winc/releaseTerminal"),{})
    rows=history(h,file)
    assert "failed (terminal exit 7)" in rows[0]["label"] and "observed " in rows[0]["detail"],rows
    q=begin(h,file)
    h.write({"jsonrpc":"2.0","id":q["id"],"error":{"code":-1,"message":"controlled terminal open failure"}})
    h.read("winc/notify")
    rows=history(h,file)
    assert "launch failed" in rows[0]["label"] and "observed " in rows[0]["detail"],rows
    q=begin(h,file)
    finish(h,q,3,7,early=True)
    rows=history(h,file)
    assert "terminal exit 7" in rows[0]["label"] and "observed " in rows[0]["detail"],rows
    # Host owns the helper terminal; Stop must address only this ID.
    q=begin(h,file);h.reply(q,{"id":4})
    send_action(h,"stop",file);kill=h.read("winc/killTerminal")
    assert kill["params"]=={"id":4},kill
    h.reply(kill,{})
    h.send("winc/terminalExited",{"id":4,"code":None,"signal":"SIGTERM"})
    h.reply(h.read("winc/releaseTerminal"),{})
    rows=history(h,file)
    assert "stopped" in rows[0]["label"] and "observed " in rows[0]["detail"],rows
    h.close()
    print("PASS real exit 7 + normal/early/failed-open history, elapsed, owned Stop, no terminalOutput")
    for code,summary in [(0,False),(23,False),(0,True)]:
        settings={"customExecutors":json.dumps({"zz":stages(code)}),"showExecutionSummary":summary}
        h=Host(binary,root,settings);q=begin(h,file)
        run(q,code,"launcher exit code 0 (success)" if summary else None)
        h.close()
    h=Host(binary,root,{"showExecutionSummary":True,"customExecutors":json.dumps({"zz":stages(17)+[[sys.executable,"-c","from pathlib import Path;Path('never-run').touch()"]]})})
    run(begin(h,file),17,"launcher exit code 17 (failed)")
    assert not (root/"never-run").exists()
    h.close()
    h=Host(binary,root,{"showExecutionSummary":True,"customExecutors":json.dumps({"zz":[[str(root/"missing-native-tool")]]})})
    run(begin(h,file),1,"launch failed (no child started)")
    h.close()
    print("PASS default quiet, actual child codes 0/17/23, missing executable distinguished, no second step")
    # Actual npm launcher: compare direct invocation, never infer nested process exit.
    p=put(root/"index.js","process.exit(23)")
    put(root/"package.json",'{"name":"exit-fixture","version":"1.0.0","scripts":{"test":"node index.js"}}')
    direct=subprocess.run([os.environ.get("ComSpec","cmd.exe"),"/D","/C","npm.cmd","run","test"] if os.name=="nt" else ["npm","run","test"],cwd=root,capture_output=True)
    assert direct.returncode!=0
    h=Host(binary,root,{"showExecutionSummary":True})
    q=choose_project(h,p,"npm run test")
    run(q,direct.returncode,f"launcher exit code {direct.returncode} (failed)")
    h.close()
    print("PASS actual npm observed wrapper code equals direct npm:",direct.returncode)
    # Independent controlled sbt launcher, legacy cancellation, marker run.
    sbt_root=root/"sbt project";put(sbt_root/"build.sbt","")
    scala=put(sbt_root/"Multi.scala","object One extends App {}\nobject Two extends App {}\n")
    fake=root/"controlled tools";fake.mkdir()
    if os.name=="nt":
        put(fake/"sbt.bat","@echo off\nexit /b 29\n")
    else:
        p=put(fake/"sbt","#!/bin/sh\nexit 29\n");p.chmod(0o700)
    env={**os.environ,"PATH":str(fake)+os.pathsep+os.environ["PATH"]}
    h=Host(binary,sbt_root,{"showExecutionSummary":True,"terminalChoice":True},env)
    q=begin(h,scala)
    run(q,0,"Cancelled; no child launched",env,"0\n")
    finish(h,q,10,0)
    rows=history(h,scala)
    assert "exited (terminal exit 0)" in rows[0]["label"],rows
    marks=h.open(scala);h.click(marks[0]);q=h.read("winc/openTerminal")
    run(q,29,"launcher exit code 29 (failed)",env)
    h.close()
    print("PASS controlled sbt direct wrapper code 29, actual helper selection cancellation, no false history success")
    if os.name != "nt":
        h=Host(binary,root,{"showExecutionSummary":True,"customExecutors":json.dumps({"zz":[[sys.executable,"-c","import os,signal;os.kill(os.getpid(), signal.SIGTERM)"]]})})
        run(begin(h,file),143,"launcher exit code 143 (failed)")
        h.close();print("PASS actual child SIGTERM maps to conventional 143")
    # Real owned process tree termination, with the host RPC simulated.
    # Never kill unrelated processes, and don't claim this tests GUI/ConPTY.
    wait_script="import time;print('OWNED READY',flush=True);time.sleep(60)"
    h=Host(binary,root,{"showExecutionSummary":True,"customExecutors":json.dumps({"zz":[[sys.executable,"-c",wait_script]]})})
    q=begin(h,file)
    opts={"creationflags":subprocess.CREATE_NEW_PROCESS_GROUP} if os.name=="nt" else {"start_new_session":True}
    child=subprocess.Popen(q["params"]["argv"],cwd=root,stdout=subprocess.PIPE,text=True,encoding="utf-8",**opts)
    unrelated=subprocess.Popen([sys.executable,"-c","import time;time.sleep(60)"],**opts)
    def kill_tree(proc):
        if proc.poll() is None:
            if os.name=="nt":
                subprocess.run(["taskkill","/PID",str(proc.pid),"/T","/F"],capture_output=True,check=True,timeout=15)
            else:
                os.killpg(proc.pid,signal.SIGTERM)
            proc.wait(timeout=10)
    try:
        while True:
            line=child.stdout.readline()
            assert line,"owned child quit before readiness"
            if "OWNED READY" in line:break
        h.reply(q,{"id":42})
        send_action(h,"stop",file)
        kill=h.read("winc/killTerminal")
        assert kill["params"]=={"id":42}
        kill_tree(child)
        assert child.returncode!=0 and unrelated.poll() is None
        h.reply(kill,{})
        h.send("winc/terminalExited",{"id":42,"code":child.returncode})
        h.reply(h.read("winc/releaseTerminal"),{})
        rows=history(h,file)
        assert "stopped" in rows[0]["label"],rows
    finally:
        kill_tree(child)
        kill_tree(unrelated)
        h.close()
    print("PASS actual owned child process tree terminated; other process untouched; host Stop protocol")

if __name__=="__main__":
    with tempfile.TemporaryDirectory(prefix="winc-exit-") as d:
        test(Path(sys.argv[1]).resolve(),Path(d))
