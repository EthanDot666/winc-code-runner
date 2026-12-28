#!/usr/bin/env python3
"""Stable Winc RPC harness for exact configured argv and non-running preview."""
import json,sys,tempfile,subprocess
from pathlib import Path
from integration import Host
from runner_integration import run_action,execute
def action(h,p,kind):
    h.send("winc/action",{"action":kind,"context":{"source":"toolbar","target":"editor","path":str(p),"remote":None}})
def preview(h,p):
    action(h,p,"preview-run")
    picker=h.read("winc/showPick")
    assert "仅预览" in picker["params"]["title"]
    h.reply(picker,{"index":0})
    return "".join(x["detail"] for x in picker["params"]["items"])
with tempfile.TemporaryDirectory() as t:
    root=Path(t); sub=root/"folder space";sub.mkdir()
    p=sub/"probe.py";p.write_text("import os,sys;print(os.getcwd(),sys.argv[1:])")
    s={"languageOverrides":json.dumps({"python":{"tool":sys.executable,"args":'"override 中文"',"cwd":"project"}}),"programArgs":"global","namedTemplates":json.dumps({"Probe custom":{"steps":[[sys.executable,"-c","print('NAMED')","${args}"]],"args":"custom"}})}
    h=Host(Path(sys.argv[1]).resolve(),root,s)
    v=preview(h,p);assert "override 中文" in v and str(root) in v and sys.executable in v,v
    q=run_action(h,"run",p);assert "override 中文" in execute(q),q
    action(h,p,"run-args");r=h.read("winc/showInput");assert r["params"]["value"]=='"override 中文"'
    h.reply(r,{"value":"once"});q=h.read("winc/openTerminal")["params"];assert "once" in execute(q)
    action(h,p,"run-template");r=h.read("winc/showPick");i=next(i for i,x in enumerate(r["params"]["items"]) if x["label"]=="Probe custom");h.reply(r,{"index":i});q=h.read("winc/openTerminal")["params"];assert "NAMED" in execute(q)
    h.close()
    p=root/"test.c";p.write_text("int main(){return 0;}")
    h=Host(Path(sys.argv[1]).resolve(),root,{"cCompiler":"clang"})
    assert "clang" in preview(h,p);h.close()
    (root/"build.sbt").write_text("");p=root/"Main.scala";p.write_text("object A extends App {}\nobject B extends App {}")
    h=Host(Path(sys.argv[1]).resolve(),root)
    v=preview(h,p);assert "Compile / runMain A" in v and "Compile / runMain B" in v,v
    h.close()
    print("PASS real Python per-language executable/args/project cwd, temporary args prefill & override, named template, read-only C and multi-entry sbt preview")
