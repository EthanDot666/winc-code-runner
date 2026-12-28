#!/usr/bin/env python3
"""Actual failed native programs + stable Winc output/diagnostic/history RPC host harness.
The Winc display itself (especially Windows GUI) is not simulated as proof.
"""
import sys
import subprocess
import tempfile
from pathlib import Path
from integration import Host
from project_integration import send_action, put

def begin(h,p):
    send_action(h,"run",p)
    clear=h.read("winc/setDiagnostics")
    assert clear["params"]=={"replace":True,"files":[]}
    req=h.read("winc/openTerminal")
    return req

def failed_output(req):
    params=req["params"]
    p=subprocess.run(params["argv"],cwd=params["cwd"]["path"],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,timeout=60)
    assert p.returncode!=0,p.stdout
    return p.returncode,p.stdout

def end_failed(h,req,tid,code,output):
    h.reply(req,{"id":tid})
    h.send("winc/terminalExited",{"id":tid,"code":code})
    capture=h.read("winc/terminalOutput")
    assert capture["params"]["id"]==tid and capture["params"]["limit"]==128*1024
    h.reply(capture,{"output":output,"truncated":False,"exitStatus":{"code":code}})
    diagnostics=h.read("winc/setDiagnostics")
    rel=h.read("winc/releaseTerminal")
    h.reply(rel,{})
    assert rel["params"]["id"]==tid and diagnostics["params"]["replace"] is True
    return diagnostics["params"]["files"]

def test(binary,root):
    samples=[
        ("bad source.c","int main(void) {\n return missing;\n}\n",2,"missing"),
        ("bad source.cpp","int main() {\n return missing;\n}\n",2,"missing"),
        ("bad.py","print('before')\nprint(missing)\n",2,"NameError"),
        ("bad.go","package main\nfunc main(){ missing() }\n",2,"undefined"),
    ]
    h=Host(binary,root,{"diagnosticsEnabled":True})
    runs=[]
    for tid,(name,source,line,fragment) in enumerate(samples,1):
        p=put(root/name,source)
        req=begin(h,p)
        code,output=failed_output(req)
        print("Actual failed tool",name,code)
        files=end_failed(h,req,tid,code,output)
        assert len(files)==1 and Path(files[0]["path"])==p,(files,output)
        items=files[0]["items"]
        assert any(d["start"]["line"]==line and fragment in d["message"] for d in items),(items,output)
        # Native picker and explicit navigation request
        send_action(h,"errors",p)
        ask=h.read("winc/showPick")
        assert ask["params"]["items"]
        h.reply(ask,{"index":0})
        jump=h.read("winc/openFile")["params"]
        assert Path(jump["path"])==p and jump["line"]==line and jump["view"]=="text",jump
        runs.append(req)
    print("PASS real GCC/G++/Python/Go failed-run diagnostics and native jump request")
    # History shows last 4 launches; explicitly repeat the oldest command.
    send_action(h,"history",root/"bad.go")
    ask=h.read("winc/showPick")
    assert len(ask["params"]["items"])==4 and "failed" in ask["params"]["items"][0]["label"]
    h.reply(ask,{"index":3})
    h.read("winc/setDiagnostics")
    q=h.read("winc/openTerminal")
    assert q["params"]["argv"]==runs[0]["params"]["argv"]
    code,output=failed_output(q)
    files=end_failed(h,q,5,code,output)
    assert Path(files[0]["path"])==root/"bad source.c"
    send_action(h,"clear-history");h.read("winc/notify")
    send_action(h,"history");n=h.read("winc/notify")
    assert "no session run history" in n["params"]["message"]
    send_action(h,"clear-errors")
    assert h.read("winc/setDiagnostics")["params"]["files"]==[]
    h.close()
    print("PASS bounded recent-run picker, exact previous-run rerun, clear history and diagnostics")
    # Default is opt-out: successful launch and legacy stop/rerun protocol do
    # not request terminal output. Also no capture after successful exit.
    p=put(root/"ok.py","print('success')\n")
    h=Host(binary,root,{"diagnosticsEnabled":True})
    req=begin(h,p);h.reply(req,{"id":10})
    h.send("winc/terminalExited",{"id":10,"code":0})
    rel=h.read("winc/releaseTerminal");assert rel["params"]["id"]==10;h.reply(rel,{})
    h.close()
    print("PASS no capture for successful runs")

if __name__=="__main__":
    binary=Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="runner-diagnostics-") as d:test(binary,Path(d))
