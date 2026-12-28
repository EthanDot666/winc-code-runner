#!/usr/bin/env python3
"""Cross-platform actual project tool flags, temporary args, preview and cancellation."""
import json,os,shutil,subprocess,sys,tempfile
from pathlib import Path
from integration import Host
from config_integration_helpers import action,choice
from project_integration import finish
binary=Path(sys.argv[1]).resolve()
def put(root,name,text):
    p=root/name;p.parent.mkdir(parents=True,exist_ok=True);p.write_text(text,encoding="utf-8");return p
def choose(h,p,mode,label):
    action(h,p,mode);r=h.read("winc/showPick");choice(h,r,label)
def answer(h,value,default=None):
    q=h.read("winc/showInput")
    if default is not None:assert q["params"]["value"]==default,q
    h.reply(q,{"value":value})
def preview(h):
    r=h.read("winc/showPick");assert "仅预览" in r["params"]["title"]
    # Preview rows may be chunked, preserve exact argv by joining matching label chunks.
    val="".join(x["detail"] for x in r["params"]["items"] if x["label"].startswith("Project argv"))
    h.reply(r,{"index":0});return json.loads(val)
def execute(req,env=None):
    p=req["params"];q=subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=120)
    assert q.returncode==0,(q.returncode,q.stdout,q.stderr)
    return q.stdout.decode("utf-8")
def fake_script(path,capture):
    if os.name=="nt":
        path.write_text(f'@echo off\n"{sys.executable}" "{capture}" %*\n',encoding="ascii",newline="\r\n")
    else:
        path.write_text(f'#!/bin/sh\nexec "{sys.executable}" "{capture}" "$@"\n',encoding="utf-8");path.chmod(0o700)
def args_line(out):return json.loads(next(x for x in out.splitlines() if x.startswith("ARGS="))[5:])
with tempfile.TemporaryDirectory(prefix="project options ") as td:
    root=Path(td)
    go=root/"go project";go.mkdir()
    put(go,"go.mod","module example.com/projectopts\ngo 1.23\n")
    p=put(go,"main.go",'package main\nimport ("os";"fmt";"encoding/json")\nvar label="none"\nfunc main(){os.WriteFile("ran.marker",[]byte("ok"),0600);b,_:=json.Marshal(os.Args[1:]);fmt.Println("LABEL="+label);fmt.Println("ARGS="+string(b))}')
    cfg={"projectToolArgs":"-race","projectArgs":"fallback","projectOverrides":json.dumps({"go":{"tasks":{"run":{"flags":'-ldflags "-X main.label=configured"',"args":'"default arg"'},"build":{"flags":"", "args":""}}}})}
    with_host=Host(binary,go,cfg)
    h=with_host
    # Cancel independently at each stage. Nothing launches.
    action(h,p,"run-project-args");q=h.read("winc/showPick");h.reply(q,{"index":None})
    choose(h,p,"run-project-args","Go · run current package (.)");answer(h,None,'-ldflags "-X main.label=configured"')
    choose(h,p,"run-project-args","Go · run current package (.)");answer(h,'-ldflags "-X main.label=cancel"');answer(h,None,'"default arg"')
    choose(h,p,"preview-project-args","Go · run current package (.)");answer(h,'-ldflags "-X main.label=preview"');answer(h,'"preview arg"')
    argv=preview(h);assert argv[1:]==["run","-ldflags","-X main.label=preview",".","preview arg"],argv
    assert not (go/"ran.marker").exists()
    choose(h,p,"run-project-args","Go · run current package (.)");answer(h,'-ldflags "-X main.label=temporary"');answer(h,'"temp arg" 中文')
    req=h.read("winc/openTerminal");out=execute(req)
    assert "LABEL=temporary" in out and args_line(out)==["temp arg","中文"],out
    finish(h,req,401)
    action(h,p,"rerun");again=h.read("winc/openTerminal");assert again["params"]["argv"]==req["params"]["argv"]
    out=execute(again);assert "LABEL=temporary" in out;finish(h,again,402)
    choose(h,p,"preview-project","Go · run current package (.)")
    argv=preview(h);assert argv[1:]==["run","-ldflags","-X main.label=configured",".","default arg"],argv
    choose(h,p,"run-project","Go · run current package (.)");req=h.read("winc/openTerminal")
    out=execute(req);assert "LABEL=configured" in out and args_line(out)==["default arg"],out
    finish(h,req,403)
    # Build flags precede package; no second/main args input.
    choose(h,p,"run-project-args","Go · build module (./...)")
    answer(h,'-o "compiled program.exe" -ldflags "-X main.label=build"',"")
    req=h.read("winc/openTerminal");execute(req);assert (go/"compiled program.exe").exists();finish(h,req,404)
    h.close()
    print("PASS actual Go flags before package, temporary run/build options, defaults unchanged, exact rerun, cancel and preview inert")
    if shutil.which("npm") and shutil.which("node"):
        npm=root/"npm project";npm.mkdir()
        put(npm,"package.json",'{"scripts":{"probe":"node probe.js"}}')
        p=put(npm,"probe.js","console.log('ARGS='+JSON.stringify(process.argv.slice(2)));")
        h=Host(binary,npm,{"projectOverrides":json.dumps({"npm":{"flags":"--silent","args":'-- "default word"'}})})
        choose(h,p,"preview-project-args","npm run probe");answer(h,"--silent","--silent");answer(h,'-- "preview word"','-- "default word"')
        argv=preview(h);assert argv[1:]==["--silent","run","probe","--","preview word"],argv
        choose(h,p,"run-project-args","npm run probe");answer(h,"--silent","--silent");answer(h,'-- "temp word" 中文')
        req=h.read("winc/openTerminal");out=execute(req);assert args_line(out)==["temp word","中文"],out
        h.close();print("PASS actual npm flags before run and -- script args (native npm.cmd on Windows)")
    if os.name!="nt" and shutil.which("make"):
        make=root/"make project";make.mkdir();p=put(make,"Makefile",'show:\n\t@printf "%s\\n" "$(NAME)"\n')
        h=Host(binary,make,{"projectOverrides":json.dumps({"make":{"tasks":{"show":{"flags":"-s","args":"NAME=default"}}}})})
        choose(h,p,"run-project-args","Make · select target…");answer(h,None)
        choose(h,p,"preview-project-args","Make · select target…");answer(h,"show");answer(h,"-s","-s");answer(h,'"NAME=preview words"',"NAME=default")
        argv=preview(h);assert argv[1:]==["-s","show","NAME=preview words"],argv
        choose(h,p,"run-project-args","Make · select target…");answer(h,"show");answer(h,"-s","-s");answer(h,'"NAME=actual words"')
        out=execute(h.read("winc/openTerminal"));assert "actual words" in out
        h.close();print("PASS actual Make target prompt, flags and variable tail")
    capture=put(root,"capture.py","import sys,json;print('ARGS='+json.dumps(sys.argv[1:]))")
    maven=root/"maven project";maven.mkdir();put(maven,"pom.xml","<project/>")
    p=put(maven,"Main.java","class Main{}")
    fake_script(maven/("mvnw.cmd" if os.name=="nt" else "mvnw"),capture)
    h=Host(binary,maven,{"projectOverrides":json.dumps({"maven":{"flags":"-q","tasks":{"test":{"args":"-Dprobe=base"}}},"maven-wrapper":{"flags":"-B"}})})
    choose(h,p,"preview-project","Maven wrapper · test");argv=preview(h);assert argv[1:]==["-B","test","-Dprobe=base"],argv
    choose(h,p,"run-project-args","Maven wrapper · test");answer(h,"-B","-B");answer(h,'"two words"','-Dprobe=base')
    out=execute(h.read("winc/openTerminal"));assert args_line(out)==["-B","test","two words"],out
    h.close();print("PASS controlled native Maven wrapper inherited defaults and exact flags/task/tail")
    gradle=root/"gradle project";gradle.mkdir();put(gradle,"build.gradle","")
    p=put(gradle,"Main.java","class Main{}")
    fake_script(gradle/("gradlew.bat" if os.name=="nt" else "gradlew"),capture)
    h=Host(binary,gradle,{"projectOverrides":json.dumps({"gradle":{"flags":"--offline","tasks":{"run":{"args":'--args="base word"'}}}})})
    choose(h,p,"preview-project","Gradle wrapper · run");argv=preview(h)
    assert argv[1:]==["--offline","run","--args=base word"],argv
    choose(h,p,"run-project-args","Gradle wrapper · run");answer(h,"--offline","--offline");answer(h,'--args="temp words"','--args="base word"')
    out=execute(h.read("winc/openTerminal"));assert args_line(out)==["--offline","run","--args=temp words"],out
    h.close();print("PASS controlled Gradle wrapper global flags and task-specific --args")
    cargo=root/"cargo project";cargo.mkdir();put(cargo,"Cargo.toml","[package]")
    p=put(cargo,"src/main.rs","fn main(){}")
    cargo_bin=root/"fake cargo";cargo_bin.mkdir();fake_script(cargo_bin/("cargo.cmd" if os.name=="nt" else "cargo"),capture)
    cargo_env=dict(os.environ,PATH=str(cargo_bin)+(os.pathsep+str(Path(os.environ["SystemRoot"])/"System32") if os.name=="nt" else os.pathsep+os.environ["PATH"]))
    h=Host(binary,cargo,{"projectOverrides":json.dumps({"cargo":{"flags":"--release","args":'-- "base word"'}})},env=cargo_env)
    choose(h,p,"preview-project","Cargo · run");argv=preview(h);assert argv[1:]==["run","--release","--","base word"],argv
    choose(h,p,"run-project-args","Cargo · run");answer(h,"--release","--release");answer(h,'-- "temp word"','-- "base word"')
    out=execute(h.read("winc/openTerminal"),env=cargo_env);assert args_line(out)==["run","--release","--","temp word"],out
    h.close();print("PASS controlled Cargo subcommand flags and -- program args")
    sbt=root/"sbt project";sbt.mkdir();put(sbt,"build.sbt","");p=put(sbt,"Main.scala","object Main extends App {}")
    bin=root/"fake sbt";bin.mkdir();fake_script(bin/("sbt.bat" if os.name=="nt" else "sbt"),capture)
    env=dict(os.environ,PATH=str(bin)+os.pathsep+(str(Path(os.environ["SystemRoot"])/"System32") if os.name=="nt" else os.environ["PATH"]))
    h=Host(binary,sbt,{"projectToolArgs":"-race","projectArgs":"unrelated","programArgs":"--main value"},env=env)
    choose(h,p,"preview-project","sbt · compile");argv=preview(h);assert argv[1:]==["compile"],argv
    choose(h,p,"run-project-args","sbt · test");answer(h,"not allowed","");r=h.read("winc/notify");assert "no extra arguments" in r["params"]["message"]
    choose(h,p,"run-project-args","sbt · test");answer(h,"","");out=execute(h.read("winc/openTerminal"),env=env);assert args_line(out)==["test"],out
    assert len(h.open(p))==2;h.close()
    print("PASS fixed sbt project task independent of unrelated project flags/args, old line markers retained")
