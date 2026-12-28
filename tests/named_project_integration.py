#!/usr/bin/env python3
"""Real native helper named project task workflow, no source editor required."""
import json
import os
import signal
import subprocess
import sys
import tempfile
from pathlib import Path
from integration import Host
from project_integration import send_action, put, finish

def choose(h,action,label):
    send_action(h,action)
    p=h.read("winc/showPick")
    labels=[i["label"] for i in p["params"]["items"]]
    assert label in labels,labels
    h.reply(p,{"index":labels.index(label)})

def execute(q,expected=0,env=None):
    p=q["params"]
    result=subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,capture_output=True,text=True,encoding="utf-8",timeout=60)
    assert result.returncode==expected,(result.returncode,result.stdout,result.stderr)
    return result

def test(binary,root):
    cwd=root/"workspace child 中文";cwd.mkdir()
    out=cwd/"result.json"
    # Use actual native interpreter and separate argv. The fixture only writes
    # temporary synthetic data, no shell and no workspace config evaluation.
    first=[sys.executable,"-c","import pathlib;pathlib.Path('first').write_text('1')"]
    second=[sys.executable,"-c","import json,pathlib,sys,os;pathlib.Path('result.json').write_text(json.dumps([os.getcwd(),*sys.argv[1:]]))","${workspace}","${cwd}","${args}"]
    good={"steps":[first,second],"directory":cwd.name,"args":'"默认 value" "" &literal'}
    tasks={
        "Build simulation":good,
        "Bad placeholder":{"steps":[[sys.executable,"${file}"]]},
        "Escape":{"steps":[[sys.executable]],"directory":"../outside"},
        "Fail first":{"steps":[[sys.executable,"-c","import sys;sys.exit(19)"],[sys.executable,"-c","import pathlib;pathlib.Path('never').touch()"]]},
        "No arg slot":{"steps":[[sys.executable,"-c","print('no args')"]]},
    }
    # File with a plausible task name contains arbitrary content; must not
    # create candidates without user settings.
    put(root/".winc-tasks.json",'{"Untrusted project task":{"steps":[["never-run"]]}}')
    h=Host(binary,root)
    send_action(h,"run-project")
    assert "no supported project build file or configured custom task" in h.read("winc/notify")["params"]["message"]
    h.close()
    settings={"namedProjectTasks":json.dumps(tasks,ensure_ascii=False),"showExecutionSummary":True}
    h=Host(binary,root,settings)
    choose(h,"preview-project-args","Custom · Build simulation")
    prompt=h.read("winc/showInput");assert prompt["params"]["value"]==good["args"],prompt
    h.reply(prompt,{"value":'"本次 value" "" &literal'})
    preview=h.read("winc/showPick")
    text="".join(row["detail"] for row in preview["params"]["items"])
    assert "本次 value" in text and "&literal" in text and cwd.name in text,text
    assert not out.exists() and not (cwd/"first").exists()
    h.reply(preview,{"index":0})
    choose(h,"run-project-args","Custom · Build simulation")
    prompt=h.read("winc/showInput");h.reply(prompt,{"value":None})
    assert not out.exists()
    choose(h,"run-project","Custom · Bad placeholder · CONFIG ERROR")
    assert "unknown executor placeholder" in h.read("winc/notify")["params"]["message"]
    choose(h,"run-project","Custom · Escape · CONFIG ERROR")
    assert "workspace-relative" in h.read("winc/notify")["params"]["message"]
    choose(h,"run-project-args","Custom · No arg slot")
    prompt=h.read("winc/showInput");h.reply(prompt,{"value":"cannot-be-silently-lost"})
    assert "no whole-token" in h.read("winc/notify")["params"]["message"]
    choose(h,"run-project-args","Custom · Build simulation")
    prompt=h.read("winc/showInput");h.reply(prompt,{"value":'"本次 value" "" &literal'})
    q=h.read("winc/openTerminal")
    assert q["params"]["cwd"]["path"]==str(cwd) and "--mode=named-project" in q["params"]["argv"],q
    result=execute(q)
    assert "launcher exit code 0" in result.stdout and (cwd/"first").exists()
    assert json.loads(out.read_text())==[str(cwd),str(root),str(cwd),"本次 value","","&literal"]
    finish(h,q,1)
    send_action(h,"rerun");again=h.read("winc/openTerminal")
    assert again["params"]["argv"]==q["params"]["argv"]
    execute(again);finish(h,again,2)
    choose(h,"run-project","Custom · Build simulation")
    q=h.read("winc/openTerminal");execute(q)
    assert json.loads(out.read_text())[-3:]==["默认 value","","&literal"]
    finish(h,q,3)
    choose(h,"run-project","Custom · Fail first")
    q=h.read("winc/openTerminal");result=execute(q,19)
    assert "launcher exit code 19" in result.stdout and not (root/"never").exists()
    finish(h,q,4)
    send_action(h,"check-tools");p=h.read("winc/showPick")
    labels=[i["label"] for i in p["params"]["items"]]
    assert any("Custom · Build simulation · step 1 · AVAILABLE"==l for l in labels),labels
    assert any("Custom · Escape · CONFIG ERROR"==l for l in labels),labels
    h.reply(p,{"index":None})
    h.close()
    print("PASS actual no-source custom multi-step cwd+Unicode+empty/literal argv, preview/cancel inert, invalid sibling, no args loss, exact rerun, fail-fast, no repository-loaded config")
    # Explicit aliases for known build launchers: controlled sbt, actual npm.
    # No implicit arbitrary .bat/.cmd interpreter.
    tools=root/"controlled bin";tools.mkdir()
    sbt=tools/("sbt.bat" if os.name=="nt" else "sbt")
    put(sbt,"@echo off\nexit /b 31\n" if os.name=="nt" else "#!/bin/sh\nexit 31\n")
    if os.name!="nt":sbt.chmod(0o700)
    env={**os.environ,"PATH":str(tools)+os.pathsep+os.environ["PATH"]}
    put(cwd/"package.json",'{"name":"named-task-fixture","version":"1.0.0","scripts":{"test":"node -e \\"process.exit(0)\\""}}')
    aliases={"Sbt task":{"steps":[["sbt","Compile / runMain demo.Main"]]},
             "Npm task":{"steps":[["npm","run","test"]],"directory":cwd.name}}
    h=Host(binary,root,{"namedProjectTasks":json.dumps(aliases)},env)
    choose(h,"run-project","Custom · Sbt task")
    execute(h.read("winc/openTerminal"),31,env)
    choose(h,"run-project","Custom · Npm task")
    execute(h.read("winc/openTerminal"),0,env)
    h.close()
    print("PASS controlled sbt exact single input-task launcher and actual npm native known wrapper")
    # Run an actual named task process tree, then honor only its owned terminal.
    stop_tasks={"Wait":{"steps":[[sys.executable,"-c","import time;print('TASK READY',flush=True);time.sleep(60)"],[sys.executable,"-c","import pathlib;pathlib.Path('after-stop').touch()"]]}}
    h=Host(binary,root,{"namedProjectTasks":json.dumps(stop_tasks)})
    choose(h,"run-project","Custom · Wait")
    q=h.read("winc/openTerminal")
    opts={"creationflags":subprocess.CREATE_NEW_PROCESS_GROUP} if os.name=="nt" else {"start_new_session":True}
    child=subprocess.Popen(q["params"]["argv"],cwd=root,stdout=subprocess.PIPE,text=True,encoding="utf-8",**opts)
    other=subprocess.Popen([sys.executable,"-c","import time;time.sleep(60)"],**opts)
    def kill(proc):
        if proc.poll() is None:
            if os.name=="nt":subprocess.run(["taskkill","/PID",str(proc.pid),"/T","/F"],capture_output=True,check=True,timeout=15)
            else:os.killpg(proc.pid,signal.SIGTERM)
            proc.wait(timeout=10)
    try:
        while True:
            line=child.stdout.readline()
            assert line,"task exited before readiness"
            if "TASK READY" in line:break
        h.reply(q,{"id":29})
        send_action(h,"stop")
        stop=h.read("winc/killTerminal")
        assert stop["params"]=={"id":29}
        kill(child)
        assert child.returncode!=0 and other.poll() is None and not (root/"after-stop").exists()
        h.reply(stop,{})
        h.send("winc/terminalExited",{"id":29,"code":child.returncode})
        h.reply(h.read("winc/releaseTerminal"),{})
    finally:
        kill(child);kill(other);h.close()
    print("PASS actual named task owned process-tree stop, later step not started, unrelated process untouched")
    if os.name=="nt":
        forbidden={"Batch":{"steps":[[str(sbt),"anything"]]}}
        h=Host(binary,root,{"namedProjectTasks":json.dumps(forbidden)},env)
        choose(h,"run-project","Custom · Batch")
        assert "batch executors require" in h.read("winc/notify")["params"]["message"]
        h.close()
        print("PASS arbitrary Windows batch task rejected instead of implicit shell")

if __name__=="__main__":
    with tempfile.TemporaryDirectory(prefix="winc-project-tasks-") as d:
        test(Path(sys.argv[1]).resolve(),Path(d))
