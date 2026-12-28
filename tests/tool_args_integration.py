#!/usr/bin/env python3
"""Check pre-file tool flags, independent temporary main args and non-executing preview."""
import json,sys,tempfile,shutil
from pathlib import Path
from integration import Host
from runner_integration import run_action,execute
from config_integration_helpers import action,choice
from project_integration import finish
binary=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="tool-args-") as d:
    root=Path(d)
    file=root/"main.py"
    file.write_text("import sys;print('DEV',sys.flags.dev_mode,'ARGS',sys.argv[1:])")
    settings={"languageOverrides":json.dumps({"python":{"tool":sys.executable,"toolArgs":["-X","dev"],"args":"default"}}),
              "namedTemplates":json.dumps({"Exact named":{"steps":[[sys.executable,"-c","import sys;print('NAMED',sys.argv[1:])","${args}"]],"args":"named-default"}})}
    h=Host(binary,root,settings)
    action(h,file,"run");req=h.read("winc/openTerminal");q=req["params"];out=execute(q)
    finish(h,req,499)
    assert "DEV True" in out and "'default'" in out,out
    action(h,file,"run-template-args");r=h.read("winc/showPick");choice(h,r,"Python")
    r=h.read("winc/showInput");assert r["params"]["value"]=="default";h.reply(r,{"value":'"two words" "&literal"'})
    req=h.read("winc/openTerminal");q=req["params"];out=execute(q)
    assert "DEV True" in out and "'two words', '&literal'" in out,out
    finish(h,req,500)
    action(h,file,"rerun");again=h.read("winc/openTerminal")
    assert again["params"]["argv"]==q["argv"]
    assert "'two words', '&literal'" in execute(again["params"])
    finish(h,again,501)
    # Exact temporary preview args, including quoted metacharacters, but no launch.
    action(h,file,"preview-template-args");r=h.read("winc/showPick");choice(h,r,"Python")
    r=h.read("winc/showInput");assert r["params"]["value"]=="default";h.reply(r,{"value":'"preview text" "&literal"'})
    r=h.read("winc/showPick")
    values="".join(x["detail"] for x in r["params"]["items"])
    assert '"-X","dev"' in values and '"preview text","&literal"' in values,values
    h.reply(r,{"index":0})
    action(h,file,"run-template-args");r=h.read("winc/showPick");choice(h,r,"Exact named")
    r=h.read("winc/showInput");assert r["params"]["value"]=="named-default";h.reply(r,{"value":'"named temp"'})
    q=h.read("winc/openTerminal")["params"];assert "'named temp'" in execute(q)
    # Cancel either input or picker; next action remains healthy.
    action(h,file,"run-template-args");r=h.read("winc/showPick");choice(h,r,"Python")
    r=h.read("winc/showInput");h.reply(r,{"value":None})
    action(h,file,"preview-template-args");r=h.read("winc/showPick");h.reply(r,{"index":None})
    q=run_action(h,"run",file);assert "'default'" in execute(q)
    h.close()
    if shutil.which("gcc"):
        inc=root/"include path";inc.mkdir();(inc/"test.h").write_text("#define OFFSET 5\n")
        c=root/"main.c";c.write_text('#include <stdio.h>\n#include "test.h"\nint main(int argc,char**argv){printf("%d %d %s\\n",PROBE+OFFSET,argc,argv[1]);}')
        h=Host(binary,root,{"languageOverrides":json.dumps({"c":{"toolArgs":["-DPROBE=7","-I${workspace}/include path"],"args":'"main arg"'}})})
        q=run_action(h,"run",c);out=execute(q);assert "12 2 main arg" in out,out
        h.close()
        print("PASS actual GCC pre-source define/include path and separately forwarded program args")
    if shutil.which("g++"):
        cpp=root/"main.cpp";cpp.write_text('#include <iostream>\nint main(int argc,char**argv){std::cout<<(__cplusplus>201703L)<<"|"<<argc<<"|"<<argv[1];}')
        h=Host(binary,root,{"languageOverrides":json.dumps({"cpp":{"toolArgs":["-std=c++20","-O2"],"args":'"CPP arg"'}})})
        q=run_action(h,"run",cpp);out=execute(q);assert "1|2|CPP arg" in out,out;h.close()
        print("PASS actual G++ configured C++20 overrides default C++17 and main args stay distinct")
    if shutil.which("java"):
        j=root/"Main.java";j.write_text('class Main {public static void main(String[] a){System.out.println(System.getProperty("probe")+"|"+a[0]);}}')
        h=Host(binary,root,{"languageOverrides":json.dumps({"java":{"toolArgs":["-Dprobe=runtime value"],"args":'"main value"'}})})
        q=run_action(h,"run",j);out=execute(q);assert "runtime value|main value" in out,out;h.close()
        print("PASS actual Java property before source and independent main args")
    (root/"build.sbt").write_text("");scala=root/"Main.scala";scala.write_text("object X extends App {}")
    h=Host(binary,root,{"programArgs":"--global 1"})
    action(h,scala,"preview-template-args");r=h.read("winc/showPick");choice(h,r,"Scala · sbt")
    r=h.read("winc/showInput");assert r["params"]["value"]=="--global 1";h.reply(r,{"value":'--name "two words"'})
    r=h.read("winc/showPick");v="".join(x["detail"] for x in r["params"]["items"]);assert 'Compile / runMain X --name "two words"' in v,v
    h.reply(r,{"index":None})
    import os
    mock=root/"mock-bin";mock.mkdir();sbt=mock/"sbt";sbt.write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n');sbt.chmod(0o700)
    action(h,scala,"run-template-args");r=h.read("winc/showPick");choice(h,r,"Scala · sbt")
    r=h.read("winc/showInput");h.reply(r,{"value":'--name once'});q=h.read("winc/openTerminal")["params"]
    env=dict(os.environ,PATH=str(mock)+os.pathsep+os.environ["PATH"]);out=execute(q,env=env)
    assert 'Compile / runMain X --name once' in out,out
    h.close()
    print("PASS real Python runtime flags, named template temporary args, preview-only and cancellation, preserved sbt task")
