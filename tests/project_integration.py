#!/usr/bin/env python3
"""Real native binary with actual Winc 0.4.0 message shapes.
Tool execution is real for Go/npm/Make, other build tools use controlled probes.
Terminal lifecycle is a host-protocol harness, not Winc GUI verification.
"""
import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from integration import Host
from runner_integration import execute

def send_action(h,action,path=None):
    context={"source":"toolbar","target":"editor"}
    if path is not None:context.update(path=str(path),remote=None)
    h.send("winc/action",{"action":action,"context":context})

def choose_project(h,path,label):
    send_action(h,"run-project",path)
    ask=h.read("winc/showPick")
    choices=[x["label"] for x in ask["params"]["items"]]
    assert label in choices,(label,choices)
    h.reply(ask,{"index":choices.index(label)})
    request=h.read("winc/openTerminal")
    return request

def finish(h,request,tid):
    h.reply(request,{"id":tid})
    h.send("winc/terminalExited",{"id":tid,"code":0})
    rel=h.read("winc/releaseTerminal")
    assert rel["params"]["id"]==tid;h.reply(rel,{})

def put(p,body):
    p.parent.mkdir(parents=True,exist_ok=True);p.write_text(body,encoding="utf-8");return p

def real_projects(binary,root):
    r=root/"go project";p=put(r/"cmd"/"demo"/"main.go",'package main\nimport "fmt"\nfunc main(){fmt.Println("GO PACKAGE")}\n')
    put(r/"go.mod","module example.com/probe\ngo 1.23\n")
    h=Host(binary,r)
    q=choose_project(h,p,"Go · run current package (.)")
    assert q["params"]["cwd"]["path"]==str(p.parent)
    assert "GO PACKAGE" in execute(q["params"]);finish(h,q,1)
    q=choose_project(h,p,"Go · test module (./...)")
    assert q["params"]["cwd"]["path"]==str(r)
    execute(q["params"]);finish(h,q,2);h.close()
    print("PASS actual Go package run + module test")
    r=root/"npm project"
    p=put(r/"index.js",'console.log("NPM SCRIPT",process.argv.slice(2).join("|"))\n')
    put(r/"package.json",json.dumps({"name":"synthetic-runner","version":"1.0.0","scripts":{"test":"node index.js","build":"node index.js"}}))
    h=Host(binary,r,{"projectArgs":'-- "a b" 中文'})
    q=choose_project(h,p,"npm run test")
    assert "NPM SCRIPT a b|中文" in execute(q["params"])
    finish(h,q,1);h.close();print("PASS actual npm listed script + quoted args, no install/network")
    r=root/"make project";p=put(r/"Makefile","default:\n\t@echo MAKE DEFAULT\ncheck:\n\t@echo MAKE TARGET\n")
    h=Host(binary,r);q=choose_project(h,p,"Make · default target")
    assert "MAKE DEFAULT" in execute(q["params"]);finish(h,q,1)
    send_action(h,"run-project",p);ask=h.read("winc/showPick")
    i=[x["label"] for x in ask["params"]["items"]].index("Make · select target…")
    h.reply(ask,{"index":i});prompt=h.read("winc/showInput");h.reply(prompt,{"value":"check"})
    q=h.read("winc/openTerminal");assert "MAKE TARGET" in execute(q["params"]);finish(h,q,2);h.close()
    print("PASS actual Make default + prompted target")

def probe_projects(binary,root):
    b=root/"probe-bin";b.mkdir()
    env={**os.environ,"PATH":str(b)+os.pathsep+os.environ["PATH"]}
    # Controlled fake build tools verify all invocation paths and exact task labels.
    for tool in ("cargo","mvn","gradle","sbt"):
        p=put(b/tool,'#!/bin/sh\nprintf "TOOL %s\n" "$@"\n')
        p.chmod(0o700)
    for name,marker,labels in [
        ("rust-probe","Cargo.toml",["Cargo · run","Cargo · build","Cargo · test"]),
        ("mvn-probe","pom.xml",["Maven · test","Maven · package","Maven · compile","Maven wrapper · test"]),
        ("gradle-probe","build.gradle",["Gradle · build","Gradle · test","Gradle · run","Gradle wrapper · build"]),
        ("sbt-probe","build.sbt",["sbt · compile","sbt · test"])]:
        r=root/name;p=put(r/marker,"")
        if name=="mvn-probe":
            wrapper=put(r/"mvnw",'#!/bin/sh\nprintf "WRAPPER %s\n" "$@"\n');wrapper.chmod(0o700)
        if name=="gradle-probe":
            wrapper=put(r/"gradlew",'#!/bin/sh\nprintf "WRAPPER %s\n" "$@"\n');wrapper.chmod(0o700)
        h=Host(binary,r,env=env)
        for tid,label in enumerate(labels,1):
            q=choose_project(h,p,label)
            out=execute(q["params"],env=env)
            assert ("TOOL " in out or "WRAPPER " in out),out
            assert label.split(" · ")[-1] in out
            finish(h,q,tid)
        h.close();print("PASS controlled tool/wrapper probe",name)
    # Missing executable discovery does not run the tool
    r=root/"missing";r.mkdir();h=Host(binary,r,env={**os.environ,"PATH":str(r)})
    send_action(h,"check-tools")
    q=h.read("winc/showPick")
    assert any("cargo · MISSING"==i["label"] for i in q["params"]["items"])
    h.reply(q,{"index":None});h.close();print("PASS missing-tool detector (no command executed)")

def terminal_control(binary,root):
    r=root/"terminal";p=put(r/"sleep.py","import time\nprint('OWN',flush=True)\ntime.sleep(90)\n")
    h=Host(binary,r)
    send_action(h,"run",p);q=h.read("winc/openTerminal")
    # Winc creates an owned native terminal. The harness launches equivalent
    # test child in a separate process group and emulates the terminal stop.
    child=subprocess.Popen(q["params"]["argv"],cwd=r,stdout=subprocess.PIPE,text=True,start_new_session=True)
    foreign=subprocess.Popen([sys.executable,"-c","import time;time.sleep(90)"],start_new_session=True)
    try:
        h.reply(q,{"id":100})
        send_action(h,"rerun",p);notice=h.read("winc/notify")
        assert "still active" in notice["params"]["message"]
        send_action(h,"stop",p);kill=h.read("winc/killTerminal")
        assert kill["params"]["id"]==100
        os.killpg(child.pid,signal.SIGTERM);child.wait(timeout=5)
        assert foreign.poll() is None
        h.reply(kill,{})
        h.send("winc/terminalExited",{"id":100,"code":None,"signal":"SIGTERM"})
        release=h.read("winc/releaseTerminal");assert release["params"]["id"]==100;h.reply(release,{})
        send_action(h,"rerun",p);again=h.read("winc/openTerminal")
        assert again["params"]["argv"]==q["params"]["argv"]
        finish(h,again,101)
        send_action(h,"stop",p);notice=h.read("winc/notify");assert "no active" in notice["params"]["message"]
    finally:
        if child.poll() is None:os.killpg(child.pid,signal.SIGTERM);child.wait(timeout=5)
        if foreign.poll() is None:os.killpg(foreign.pid,signal.SIGTERM);foreign.wait(timeout=5)
        h.close()
    print("PASS native owned-stop protocol, unrelated process untouched, rerun exact argv, finished handles released")

if __name__=="__main__":
    binary=Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="winc-project-") as d:
        root=Path(d)
        real_projects(binary,root);probe_projects(binary,root);terminal_control(binary,root)
