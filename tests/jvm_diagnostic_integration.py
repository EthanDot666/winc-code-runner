#!/usr/bin/env python3
"""Real javac / Java source failure, controlled Scala2/3 Windows-format transcripts.
Optional local official cached Scala compilers and actual offline sbt fixture.
"""
import json,os,shutil,subprocess,sys,tempfile
from pathlib import Path
from integration import Host
from project_integration import send_action,put
from config_integration_helpers import choice
from diagnostic_integration import end_failed
binary=Path(sys.argv[1]).resolve()
def failed(req,env=None):
    p=req["params"];res=subprocess.run(p["argv"],cwd=p["cwd"]["path"],env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=120)
    assert res.returncode!=0,res.stdout
    return res.returncode,res.stdout.decode("utf-8",errors="replace")
def start(h,p,mode="run",label=None):
    send_action(h,mode,p)
    if label:
        r=h.read("winc/showPick");choice(h,r,label)
    assert h.read("winc/setDiagnostics")["params"]["files"]==[]
    return h.read("winc/openTerminal")
def check(h,req,tid,code,output,p,expect):
    files=end_failed(h,req,tid,code,output)
    assert len(files)==1 and Path(files[0]["path"]).resolve()==p.resolve(),(files,output)
    items=files[0]["items"]
    for line,col,msg,diagnostic_code in expect:
        assert any(x["start"]=={"line":line,"column":col} and msg in x["message"] and (not diagnostic_code or x.get("code")==diagnostic_code) for x in items),(expect,items,output)
    # Native Winc Problems + picker and one explicit source jump.
    send_action(h,"errors",p);ask=h.read("winc/showPick")
    assert ask["params"]["items"];h.reply(ask,{"index":0})
    jump=h.read("winc/openFile")["params"]
    assert Path(jump["path"]).resolve()==p.resolve() and jump["line"]==expect[0][0],jump
    return items
with tempfile.TemporaryDirectory(prefix="jvm diagnostic ") as td:
    root=Path(td)
    # Real native Java source mode and javac; ASCII/space path required for
    # Windows JDK17 ACP launcher (Unicode Windows format tested below via fixture).
    java=put(root/"Broken.java",'class Broken {\n  int n = missingName;\n  String x = 5;\n}\n')
    if shutil.which("java"):
        h=Host(binary,root,{"diagnosticsEnabled":True})
        req=start(h,java);code,out=failed(req)
        check(h,req,1,code,out,java,[(2,11,"symbol: variable missingName",""),(3,14,"incompatible types","")])
        h.close();print("PASS real Java source launcher failed compile diagnostics")
    javac=os.environ.get("WINC_JAVAC") or shutil.which("javac")
    if javac:
        dest=root/"javac output";dest.mkdir()
        settings={"diagnosticsEnabled":True,"languageOverrides":json.dumps({"java":{"tool":javac,"toolArgs":["-encoding","UTF-8","-d",str(dest)]}})}
        h=Host(binary,root,settings);req=start(h,java);code,out=failed(req)
        check(h,req,2,code,out,java,[(2,11,"symbol: variable missingName",""),(3,14,"incompatible types","")]);h.close()
        print("PASS real javac failed compile, structured symbol/location and caret")
    else:print("SKIP actual javac: no preinstalled javac; Java source-mode still verified")
    # Native path with Unicode/space under current OS, actual on-disk source,
    # compiler-style controlled CRLF output (not claiming a Windows Scala build).
    project=root/"工程 空格";project.mkdir();put(project/"build.sbt","")
    p=put(project/"src/Broken.scala",'object Broken {\n  val n: Int = "wrong"\n  val x = missingName\nmissing\n}\n')
    outside=put(root/"Outside.scala","object Outside{}")
    h=Host(binary,project,{"diagnosticsEnabled":True})
    req=start(h,p)
    scala2=f"[error] {p}:2:16: type mismatch;\r\n[error]  found   : String(\"wrong\")\r\n[error]  required: Int\r\n[error]   val n: Int = \"wrong\"\r\n[error]                ^\r\n[error] {p}:3:11: not found: value missingName\r\n[error] {outside}:1:1: outside ignored\r\n[error] two errors found\r\n"
    items=check(h,req,3,1,scala2,p,[(2,16,"required: Int",""),(3,11,"missingName","")])
    assert len(items)==2 and not any("val n" in x["message"] for x in items),items
    req=start(h,p,"run-template","Scala · Scala CLI")
    scala3=f"\x1b[31m-- [E007] Type Mismatch Error: {p}:2:15 -----\x1b[0m\r\n2 |  val n: Int = \"wrong\"\r\n  |               ^^^^^^^\r\n  |               Found:    (\"wrong\" : String)\r\n  |               Required: Int\r\n-- [E006] Not Found Error: {p}:4:0 \r\n4 |missing\r\n  |^^^^^^^\r\n  |Not found: missing\r\n2 errors found\r\n"
    items=check(h,req,4,1,scala3,p,[(2,16,"required: Int","E007"),(4,1,"missing","E006")])
    assert len(items)==2
    h.close()
    # Default opt-out for sbt failure: no terminal-output request at all.
    h=Host(binary,project);send_action(h,"run",p);q=h.read("winc/openTerminal");h.reply(q,{"id":5})
    h.send("winc/terminalExited",{"id":5,"code":1});release=h.read("winc/releaseTerminal");h.reply(release,{});h.close()
    print("PASS controlled Scala2/sbt and Scala3 compiler transcripts, native path/CRLF/ANSI, zero-based dotc conversion, outside-file rejection, default-off capture")
    # Actual Scala2/Scala3 compiler jars may be supplied locally. No downloads.
    for version,envkey,main in [("Scala2","WINC_SCALA2_CP","scala.tools.nsc.Main"),("Scala3","WINC_SCALA3_CP","dotty.tools.dotc.Main")]:
        cp=os.environ.get(envkey)
        if not cp:continue
        src=put(root/version/"Broken.scala",'object Broken {\n  val n: Int = "wrong"\n  val x = missingName\n}\n')
        dest=src.parent/"out";dest.mkdir()
        argv=[os.environ.get("WINC_JAVA","java"),"-cp",cp,main]
        if version=="Scala2":argv+=["-usejavacp"]
        else:argv+=["-classpath",os.environ["WINC_SCALA3_LIB"],"-color:never"]
        argv += ["-d",str(dest),str(src)]
        res=subprocess.run(argv,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=90)
        out=res.stdout.decode("utf-8",errors="replace");assert res.returncode!=0,out
        h=Host(binary,src.parent,{"diagnosticsEnabled":True})
        req=start(h,src,"run-template","Scala · Scala CLI")
        expected=[(2,16,"required: Int","E007" if version=="Scala3" else ""),(3,11,"missingName","E006" if version=="Scala3" else "")]
        check(h,req,6,res.returncode,out,src,expected);h.close()
        print("PASS real cached",version,"compiler failures + actual native parser/Problems RPC")
    # Optional actual offline sbt fixture (official launcher, project owned by test).
    actual=os.environ.get("WINC_SBT_FIXTURE")
    if actual:
        project=Path(actual).resolve();src=project/"src/main/scala/Broken.scala"
        env=dict(os.environ,PATH=os.environ["WINC_SBT_BIN"]+os.pathsep+os.environ["PATH"])
        h=Host(binary,project,{"diagnosticsEnabled":True},env=env)
        req=start(h,src,"run-project","sbt · compile");code,out=failed(req,env)
        check(h,req,7,code,out,src,[(2,16,"required: Int",""),(3,11,"missingName","")])
        marks=h.open(src);assert len(marks)==2;h.click(marks[0])
        assert h.read("winc/setDiagnostics")["params"]["files"]==[]
        req=h.read("winc/openTerminal");code,out=failed(req,env)
        check(h,req,8,code,out,src,[(2,16,"required: Int",""),(3,11,"missingName","")]);h.close()
        print("PASS actual isolated offline sbt compile and pure sbt line runMain failure + Problems")
