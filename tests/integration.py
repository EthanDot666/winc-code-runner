#!/usr/bin/env python3
"""Exercise the real native executable with Winc 0.4.0 framing and terminal argv.
Linux test host simulates only Winc's documented editor/terminal messages. With
--real-project, use actual sbt in the supplied public SpinalTemplateSbt checkout.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile

class Host:
    def __init__(self, binary, root, settings=None, env=None):
        self.p = subprocess.Popen([str(binary), "--mode=rpc"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=env)
        self.send("winc/initialize", {"protocol": 1, "version": "0.4.0", "workspace": {"path": str(root)}, "settings": settings or {}})
    def write(self, obj):
        raw = json.dumps(obj, ensure_ascii=False).encode()
        self.p.stdin.write(f"Content-Length: {len(raw)}\r\n\r\n".encode()+raw)
        self.p.stdin.flush()
    def send(self, method, params):
        self.write({"jsonrpc":"2.0","method":method,"params":params})
    def read(self, method):
        headers = {}
        while True:
            line = self.p.stdout.readline()
            if not line:
                raise RuntimeError("plugin quit unexpectedly")
            if line == b"\r\n":
                break
            k,v = line.decode().strip().split(":",1);headers[k.lower()] = v.strip()
        msg=json.loads(self.p.stdout.read(int(headers["content-length"])))
        assert msg["method"]==method, msg
        return msg
    def open(self, path, document=1, revision=1):
        self.send("winc/documentOpened", {"document":document,"revision":revision,"path":str(path),"text":path.read_text()})
        return self.read("winc/setDecorations")["params"]["items"]
    def click(self, mark, document=1, revision=1):
        self.send("winc/decorationClicked",{"document":document,"revision":revision,"line":mark["line"],"id":mark["id"]})
    def reply(self, request, result):
        self.write({"jsonrpc":"2.0","id":request["id"],"result":result})
    def close(self):
        self.p.stdin.close()
        assert self.p.wait(timeout=10)==0

def launch(msg, env, expected):
    p=msg["params"]
    assert p["save"]=="all" and p["show"] is True
    assert any(a=="--entry="+expected for a in p["argv"]), p
    return subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,check=True,text=True,capture_output=True,timeout=180)

def mock_test(binary):
    with tempfile.TemporaryDirectory(prefix="winc-rpc-") as t:
        root=Path(t)/"test project";root.mkdir()
        (root/"build.sbt").write_text("")
        p=root/"Main.scala";p.write_text("package test\nobject One extends App {}\nobject Two { def main(args: Array[String]): Unit = () }\n")
        bin=Path(t)/"bin";bin.mkdir()
        log=Path(t)/"sbt.log"
        fake=bin/"sbt";fake.write_text('#!/bin/sh\nprintf "%s\\n" "$@" >> "$FAKE_LOG"\n')
        fake.chmod(0o700)
        env=dict(os.environ, PATH=str(bin)+os.pathsep+os.environ["PATH"],FAKE_LOG=str(log))
        h=Host(binary,root,{"projectId":"sub","programArgs":"--xlen 64","forceUTF8":False})
        marks=h.open(p);assert len(marks)==4
        h.click(marks[2]);req=h.read("winc/openTerminal")
        launch(req,env,"test.Two")
        assert log.read_text().splitlines()==["sub / Compile / runMain test.Two --xlen 64"]
        h.click(marks[1]);ask=h.read("winc/showInput");h.reply(ask,{"value":"--name \"two words\""})
        launch(h.read("winc/openTerminal"),env,"test.One")
        assert log.read_text().splitlines()[-1]=='sub / Compile / runMain test.One --name "two words"'
        h.click(marks[2]);stale=h.read("winc/openTerminal");p.write_text(p.read_text()+"// edited after click\n")
        failed=subprocess.run(stale["params"]["argv"],cwd=root,env=env,capture_output=True,text=True)
        assert failed.returncode!=0 and "saved source changed" in failed.stderr
        assert len(log.read_text().splitlines())==2
        h.send("winc/terminalExited",{"id":1,"code":0});h.read("winc/releaseTerminal")
        h.close()
        print("Native protocol + mock sbt passed: exact multi-entry, default/temporary args, stale saved source, terminal release.")

def real_test(binary,root):
    h=Host(binary,root)
    src=root/"hw/spinal/projectname/MyTopLevel.scala"
    marks=h.open(src);assert len(marks)==4,marks
    for idx,entry,output in [(0,"projectname.MyTopLevelVerilog","MyTopLevel.v"),(2,"projectname.MyTopLevelVhdl","MyTopLevel.vhd")]:
        h.click(marks[idx])
        res=launch(h.read("winc/openTerminal"),os.environ,entry)
        assert (root/"hw/gen"/output).is_file()
        print(res.stdout[-4000:])
        print("Real sbt generated",output)
    # Only a temporary input/echo main in the test checkout, not the real user's project.
    p=root/"hw/spinal/projectname/DotArgsProbe.scala"
    try:
        p.write_text('package projectname\nobject DotArgsProbe extends App { println("DOT_ARGS=" + args.mkString("|")) }\n')
        marks=h.open(p,document=2)
        assert len(marks)==2
        h.click(marks[1],document=2)
        ask=h.read("winc/showInput");h.reply(ask,{"value":"--name \"two words\" --xlen 32"})
        res=launch(h.read("winc/openTerminal"),os.environ,"projectname.DotArgsProbe")
        assert "DOT_ARGS=--name|two words|--xlen|32" in res.stdout,res.stdout
        print(res.stdout[-3000:])
        print("Real sbt preserved quoted temporary main arguments.")
    finally:
        p.unlink(missing_ok=True)
        h.close()

if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("binary",type=Path)
    parser.add_argument("--real-project",type=Path)
    a=parser.parse_args()
    mock_test(a.binary.resolve())
    if a.real_project:real_test(a.binary.resolve(),a.real_project.resolve())
