#!/usr/bin/env python3
"""Real native executable + Winc stable message harness and actual installed tools."""
import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path
from integration import Host, mock_test
import sys

def run_action(h,kind,path,reply=None):
    h.send("winc/action",{"action":kind,"context":{"source":"toolbar","target":"editor","path":str(path),"remote":None}})
    if kind=="run-template":
        r=h.read("winc/showPick")
        assert r["params"]["items"][reply]["label"]
        h.reply(r,{"index":reply})
    elif kind=="run-args":
        r=h.read("winc/showInput");h.reply(r,{"value":reply})
    elif kind=="run-selection":
        r=h.read("winc/getEditor");h.reply(r,reply)
    return h.read("winc/openTerminal")["params"]

def execute(p,env=None,input=None):
    assert p["show"] is True
    return subprocess.run(p["argv"], cwd=p["cwd"]["path"], env=env, input=input, check=True,
                          capture_output=True,text=True,timeout=90).stdout

def fixture(root,name,text):
    p=root/name;p.write_text(text,encoding="utf-8");return p

def test(binary):
    with tempfile.TemporaryDirectory(prefix="runner-integration-") as d:
        root=Path(d)/"space 中文";root.mkdir()
        p=fixture(root,"hello space.py",'import sys, os\nprint("PY",sys.argv[1:],os.getcwd())\n')
        h=Host(binary,root,{"programArgs":'--name "two words"', "workingDirectory":"project"})
        q=run_action(h,"run",p);assert q["save"]=="all" and "--profile=python" in q["argv"]
        o=execute(q);assert "two words" in o and str(root) in o,o
        q=run_action(h,"run-args",p,'--name "中文 参数" "&literal"')
        assert "中文 参数" in execute(q)
        q=run_action(h,"run-template",p,3);assert "--profile=python" in q["argv"] and "PY" in execute(q)
        q=run_action(h,"run-selection",p,{"path":str(p),"remote":None,"text":"print('do not run')\nprint('SELECT 中文')\n","selections":[{"start":{"line":2,"column":1},"end":{"line":2,"column":len("print('SELECT 中文')")+1}}]})
        assert q["save"]=="none" and "SELECT 中文" in execute(q) and "do not run" not in execute(q)
        h.close()
        print("PASS: native action Run, Run + Args, fixed-template picker, unsaved selected-script snapshot, Unicode/spaces")
        examples=[
            ("node","test.js",'console.log("NODE")\n',"NODE"),
            ("gcc","test.c",'#include <stdio.h>\nint main(void){ puts("C OK");return 0;}\n',"C OK"),
            ("g++","test.cpp",'#include <iostream>\nint main(){std::cout<<"CPP OK";}\n',"CPP OK"),
            ("go","test.go",'package main\nimport "fmt"\nfunc main(){fmt.Println("GO OK")}\n',"GO OK"),
            ("java","Test.java",'class Test {public static void main(String[] args){System.out.println("JAVA OK");}}\n',"JAVA OK"),
        ]
        for tool,name,source,expected in examples:
            if not shutil.which(tool):
                print("SKIP missing",tool);continue
            # This environment may expose a Java JRE without compiler support;
            # genuine failures remain test failures unless missing compiler module.
            p=fixture(root,name,source);h=Host(binary,root)
            try:
                q=run_action(h,"run",p)
                out=execute(q);assert expected in out,out
                print("PASS actual",tool)
            except subprocess.CalledProcessError as e:
                if tool=="java" and ("jdk.compiler" in e.stderr or "source-file" in e.stderr):
                    print("SKIP Java source mode needs full JDK:",e.stderr.strip())
                else:raise
            finally:h.close()
        p=fixture(root,"custom.zz",'ignored')
        commands={"zz":[[sys.executable,"-c","import sys,os; print('CUSTOM',repr(sys.argv[1:]),os.getcwd())","${file}","${args}"]]}
        h=Host(binary,root,{"customExecutors":json.dumps(commands),"programArgs":'"a b" "中文"',"workingDirectory":"custom","customDirectory":str(root)})
        q=run_action(h,"run",p)
        assert "--profile=custom" in q["argv"] and "CUSTOM" in execute(q) and "中文" in execute(q)
        h.close();print("PASS real custom argv, literal quoted Python program, cwd and parameters")
        # Failure of an earlier compilation step must not run the subsequent command.
        commands={"zz":[[sys.executable,"-c","import sys; sys.exit(7)"],[sys.executable,"-c","import pathlib; pathlib.Path('should-not-be-created').touch()"]]}
        h=Host(binary,root,{"customExecutors":json.dumps(commands)})
        q=run_action(h,"run",p)
        result=subprocess.run(q["argv"],cwd=root,capture_output=True,text=True)
        assert result.returncode and not (root/"should-not-be-created").exists()
        h.close();print("PASS stop-on-compilation-error")
if __name__=="__main__":
    binary=Path(sys.argv[1]).resolve()
    mock_test(binary)
    test(binary)
