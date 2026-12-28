#!/usr/bin/env python3
"""Native controlled launcher probes plus actual selected JDK executable."""
import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
from pathlib import Path
from integration import Host
from project_integration import send_action, choose_project, put, finish
from named_project_integration import choose

def data(q,env,expected=0):
    p=q["params"]
    o=subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,capture_output=True,text=True,encoding="utf-8",timeout=60)
    assert o.returncode==expected,(o.returncode,o.stdout,o.stderr)
    if expected:return o
    row=next((x[6:] for x in o.stdout.splitlines() if x.startswith("PROBE ")),None)
    assert row,o.stdout
    return json.loads(row)

def task_preview(h,action,path):
    send_action(h,action,path)
    preview=h.read("winc/showPick")
    return preview,"".join(i["detail"] for i in preview["params"]["items"])

def java_home():
    suffix=".exe" if os.name=="nt" else ""
    for home in (os.getenv("WINC_TEST_JAVA_HOME"),os.getenv("JAVA_HOME"),os.getenv("JAVA_HOME_17_X64"),str(Path(shutil.which("javac") or "/missing").resolve().parent.parent)):
        if home and (Path(home)/"bin"/("java"+suffix)).is_file() and (Path(home)/"bin"/("javac"+suffix)).is_file():
            return str(Path(home).resolve())
    raise AssertionError("Full JDK required for launcher integration test")

def test(binary,root):
    suffix=".exe" if os.name=="nt" else ""
    source=put(root/"probe.go",'''package main
import("encoding/json";"fmt";"os";"os/exec";"path/filepath";"time")
func main(){ cwd,_:=os.Getwd();home:=os.Getenv("JAVA_HOME");v:=map[string]any{"args":os.Args[1:],"home":home,"cwd":cwd,"exe":os.Args[0],"path":os.Getenv("PATH")}
if os.Getenv("PROBE_REAL_JDK")=="1" && home!="" && home!="inherited-sentinel" { tool:=filepath.Join(home,"bin","java");if filepath.Ext(os.Args[0])==".exe"{tool+=".exe"};out,e:=exec.Command(tool,"-version").CombinedOutput();v["javaOK"]=(e==nil);v["javaVersion"]=string(out) }
if marker:=os.Getenv("PROBE_MARKER");marker!=""{_ = os.WriteFile(marker,[]byte("ran"),0600)}; b,_:=json.Marshal(v);fmt.Println("PROBE "+string(b));if os.Getenv("PROBE_PAUSE")=="1"{time.Sleep(time.Minute)}}
''')
    # Compile actual native probe, no modules or network.
    bin=root/"专用 tool space";bin.mkdir()
    exe=bin/("selected launcher"+suffix)
    subprocess.run(["go","build","-o",str(exe),str(source)],check=True,timeout=60)
    jdk=java_home()
    marker=root/"launcher-was-run"
    env={**os.environ,"JAVA_HOME":"inherited-sentinel","PROBE_REAL_JDK":"1","PROBE_MARKER":str(marker)}
    workspace=root/"project space";workspace.mkdir()
    scala=put(workspace/"Demo.scala","object Main extends App {}\n")
    put(workspace/"build.sbt","")
    put(workspace/"go.mod","module example.com/probe\ngo 1.23\n")
    cfg={"sbtExecutable":str(exe),"sbtJavaHome":jdk,
         "projectExecutables":json.dumps({"go":str(exe),"cargo":str(root/"missing-cargo")}),
         "namedProjectTasks":json.dumps({"Unified":{"steps":[["sbt","Compile / runMain Main"],["go","version"]]}}),
         "showExecutionSummary":True}
    h=Host(binary,workspace,cfg,env)
    p,text=task_preview(h,"preview-run",scala)
    assert str(exe) in text and jdk in text and "Compile / runMain Main" in text,text
    assert not marker.exists()
    h.reply(p,{"index":None})
    marks=h.open(scala);h.click(marks[0])
    q=h.read("winc/openTerminal")
    d=data(q,env);assert d["args"]==["Compile / runMain Main"] and d["home"]==jdk and d["javaOK"] and d["path"]==env["PATH"],d
    assert "--sbt-executable="+str(exe) in q["params"]["argv"] and "--sbt-java-home="+jdk in q["params"]["argv"]
    finish(h,q,1)
    send_action(h,"rerun",scala);r=h.read("winc/openTerminal")
    assert r["params"]["argv"]==q["params"]["argv"];assert data(r,env)["home"]==jdk;finish(h,r,2)
    send_action(h,"discover",scala);q=h.read("winc/openTerminal");d=data(q,env)
    assert d["args"]==["show Compile / discoveredMainClasses"] and d["home"]==jdk;finish(h,q,3)
    q=choose_project(h,scala,"sbt · compile");d=data(q,env)
    assert d["args"]==["compile"] and d["home"]==jdk;finish(h,q,4)
    q=choose_project(h,scala,"Go · test module (./...)");d=data(q,env)
    assert d["args"]==["test","./..."] and d["home"]=="inherited-sentinel" and d["path"]==env["PATH"],d;finish(h,q,5)
    choose(h,"preview-project","Custom · Unified")
    r=h.read("winc/showPick");t="".join(i["detail"] for i in r["params"]["items"])
    assert jdk in t and "runMain Main" in t and "version" in t,t;h.reply(r,{"index":None})
    choose(h,"run-project","Custom · Unified")
    q=h.read("winc/openTerminal");params=q["params"]
    o=subprocess.run(params["argv"],cwd=params["cwd"]["path"],env=env,capture_output=True,text=True,encoding="utf-8",timeout=60)
    assert o.returncode==0,(o.stdout,o.stderr)
    results=[json.loads(x[6:]) for x in o.stdout.splitlines() if x.startswith("PROBE ")]
    assert len(results)==2 and results[0]["home"]==jdk and results[1]["home"]=="inherited-sentinel" and results[0]["javaOK"],results
    finish(h,q,6)
    assert marker.exists();marker.unlink()
    send_action(h,"check-tools",scala);r=h.read("winc/showPick")
    labels=[i["label"] for i in r["params"]["items"]]
    assert any("sbt JAVA_HOME · AVAILABLE"==x for x in labels) and any("Project executable · cargo · CONFIG ERROR"==x for x in labels),labels
    assert not marker.exists()
    h.reply(r,{"index":None});h.close()
    print("PASS actual selected native launcher (Unicode/space path), real JDK java -version, sbt line/discover/project/named scope; non-sbt Go child unchanged; exact rerun and read-only probe")
    # Explicit missing path must never silently fall back to available sbt PATH.
    for key,value,expected in [("sbtExecutable",str(root/"missing-launcher"),"configured sbt executable missing"),("sbtJavaHome",str(root/"invalid-jdk"),"JAVA_HOME directory is missing")]:
        h=Host(binary,workspace,{**cfg,key:value},env)
        send_action(h,"run",scala);q=h.read("winc/openTerminal");o=data(q,env,1)
        assert expected in o.stderr and "PROBE " not in o.stdout,(o.stdout,o.stderr)
        h.close()
    print("PASS missing explicit launcher/JDK rejected without running fallback")
    # Real explicitly configured launcher process tree under the stable Stop
    # protocol harness. A separate unrelated process must remain alive.
    env_stop={**env,"PROBE_PAUSE":"1","PROBE_REAL_JDK":"0"}
    h=Host(binary,workspace,cfg,env_stop)
    send_action(h,"run",scala);q=h.read("winc/openTerminal")
    opts={"creationflags":subprocess.CREATE_NEW_PROCESS_GROUP} if os.name=="nt" else {"start_new_session":True}
    child=subprocess.Popen(q["params"]["argv"],cwd=workspace,env=env_stop,stdout=subprocess.PIPE,text=True,encoding="utf-8",**opts)
    other=subprocess.Popen([sys.executable,"-c","import time;time.sleep(60)"],**opts)
    def kill(proc):
        if proc.poll() is None:
            if os.name=="nt":subprocess.run(["taskkill","/PID",str(proc.pid),"/T","/F"],capture_output=True,check=True,timeout=15)
            else:os.killpg(proc.pid,signal.SIGTERM)
            proc.wait(timeout=10)
    try:
        while True:
            line=child.stdout.readline()
            assert line,"launcher exited before readiness"
            if line.startswith("PROBE "):break
        h.reply(q,{"id":55});send_action(h,"stop")
        k=h.read("winc/killTerminal");assert k["params"]=={"id":55}
        kill(child);assert child.returncode!=0 and other.poll() is None
        h.reply(k,{})
        h.send("winc/terminalExited",{"id":55,"code":child.returncode})
        h.reply(h.read("winc/releaseTerminal"),{})
    finally:
        kill(child);kill(other);h.close()
    print("PASS actual configured launcher process-tree Stop; unrelated process untouched")
    if os.name=="nt":
        bat=bin/"sbt selected.bat"
        # Batch explicitly invokes the trusted synthetic native probe.
        # %~dp0 resolution preserves the Unicode/spaced path without ANSI codepage conversion.
        put(bat,'@echo off\n"%~dp0selected launcher.exe" %*\nexit /b %errorlevel%\n')
        h=Host(binary,workspace,{**cfg,"sbtExecutable":str(bat)},env)
        send_action(h,"run",scala);q=h.read("winc/openTerminal")
        d=data(q,env);assert d["args"]==["Compile / runMain Main"] and d["home"]==jdk and d["javaOK"],d
        finish(h,q,1);h.close()
        print("PASS actual explicit Windows BAT path Unicode/space and scoped JDK")
        bad=bin/"sbt & unsafe.bat";put(bad,"@echo off\nexit /b 0\n")
        h=Host(binary,workspace,{**cfg,"sbtExecutable":str(bad)},env)
        send_action(h,"run",scala);q=h.read("winc/openTerminal");o=data(q,env,1)
        assert "cmd argument" in o.stderr,o.stderr;h.close()
        print("PASS unsafe explicit Windows BAT path rejected")

if __name__=="__main__":
    with tempfile.TemporaryDirectory(prefix="winc-launchers-") as d:
        test(Path(sys.argv[1]).resolve(),Path(d))
