#!/usr/bin/env python3
"""Real Windows x64 helper with documented Winc stdio RPC mock, native child programs.

Does NOT exercise Winc GUI, native popup or actual ConPTY. No runtime installs.
"""
from pathlib import Path
import json,os,queue,shutil,subprocess,sys,tempfile,threading,traceback
from integration import Host
from config_integration_helpers import action,choice
if os.name!="nt":
    raise SystemExit("This is a native Windows verification, not a cross-build")
if len(sys.argv)!=2:
    raise SystemExit("Usage: windows_integration.py helper.exe")
binary=Path(sys.argv[1]).resolve()
failures=[]
class WinHost(Host):
    def __init__(self,*args,**kwargs):
        super().__init__(*args,**kwargs)
        self.messages=queue.Queue()
        def reader():
            try:
                while True:
                    headers={}
                    while True:
                        line=self.p.stdout.readline()
                        if not line:raise EOFError("helper quit")
                        if line==b"\r\n":break
                        k,v=line.decode("ascii").strip().split(":",1)
                        headers[k.lower()]=v.strip()
                    msg=json.loads(self.p.stdout.read(int(headers["content-length"])))
                    self.messages.put(msg)
            except Exception as e:self.messages.put(e)
        threading.Thread(target=reader,daemon=True).start()
    def read(self,method):
        msg=self.messages.get(timeout=20)
        if isinstance(msg,Exception):raise msg
        assert msg.get("method")==method,msg
        return msg
    def __enter__(self):return self
    def __exit__(self,*args):
        try:self.p.stdin.close();self.p.wait(timeout=8)
        except Exception:self.p.kill();self.p.wait()
        if not args[0]:assert self.p.returncode==0
def child_env():
    env=dict(os.environ)
    for k in tuple(env):
        if k.upper() in {"PYTHONUTF8","PYTHONIOENCODING"}:env.pop(k)
    return env
def raw_execute(params,env=None):
    return subprocess.run(params["argv"],cwd=params["cwd"]["path"],env=env or child_env(),stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=120)
def execute(params,env=None,expected=0):
    q=raw_execute(params,env)
    stdout=q.stdout.decode("utf-8",errors="strict")
    stderr=q.stderr.decode("utf-8",errors="replace")
    if expected==0:assert q.returncode==0,(q.returncode,stdout,stderr)
    else:assert q.returncode!=0,(q.returncode,stdout,stderr)
    return stdout,stderr
def one_run(root,file,settings=None,kind="run",env=None):
    with WinHost(binary,root,settings,env=env) as host:
        action(host,file,kind)
        msg=host.read("winc/openTerminal")
        return execute(msg["params"],env)
def fixture(root,name,source):
    file=root/name;file.parent.mkdir(parents=True,exist_ok=True);file.write_text(source,encoding="utf-8")
    return file
def assert_args(out,expected):
    actual=json.loads(next(line for line in out.splitlines() if line.startswith("ARGS="))[5:])
    assert actual==expected,(actual,expected)
def case(name,fn,require=None):
    if require is not None and not shutil.which(require):
        print("SKIP (preinstalled native tool missing):",name,require);return
    try:fn();print("PASS Windows native:",name)
    except Exception:
        failures.append(name);print("FAIL Windows native:",name);traceback.print_exc()
with tempfile.TemporaryDirectory(prefix="Winc runner ") as td:
    tmp=Path(td);root=tmp/"验收 空格";root.mkdir()
    ascii_root=tmp/"compiler path spaces";ascii_root.mkdir()
    def python_case():
        p=fixture(root,"脚本 空格.py","import sys,json\nprint('PY 中文')\nprint('ARGS='+json.dumps(sys.argv[1:],ensure_ascii=False))\n")
        # Explicit Windows Python executable; no UTF8 environment injection from
        # test harness. The plugin forceUTF8 setting is enabled by default.
        settings={"languageOverrides":json.dumps({"python":{"tool":sys.executable,"toolArgs":["-X","dev"],"args":'"two words" "中文 参数" "&literal" "" "C:\\path space\\end"'}})}
        out,_=one_run(root,p,settings)
        assert "PY 中文" in out,out
        assert_args(out,["two words","中文 参数","&literal","","C:\\path space\\end"])
        with WinHost(binary,root,settings) as h:
            action(h,p,"run-selection");m=h.read("winc/getEditor")
            h.reply(m,{"path":str(p),"remote":None,"text":"print('不运行')\nprint('选区 中文')\n","selections":[{"start":{"line":2,"column":1},"end":{"line":2,"column":len("print('选区 中文')")+1}}]})
            q=h.read("winc/openTerminal")["params"]
            assert q["save"]=="none"
            out,_=execute(q);assert "选区 中文" in out and "不运行" not in out,out
        enc=fixture(root,"encoding.py","import sys;print('ENC='+sys.stdout.encoding)")
        oldenv=child_env();oldenv.update(PYTHONUTF8="0",PYTHONIOENCODING="cp1252")
        out,_=one_run(root,enc,{"forceUTF8":False},env=oldenv);assert "ENC=cp1252" in out,out
        out,_=one_run(root,enc,{"forceUTF8":True},env=oldenv);assert "ENC=utf-8" in out,out
        assert oldenv["PYTHONIOENCODING"]=="cp1252" and oldenv["PYTHONUTF8"]=="0"
    case("Python UTF-8 + Unicode/space file and exact argv including shell literals/empty token + selection",python_case)
    def node_case():
        p=fixture(root,"节点 空格.js","console.log('NODE 中文');console.log('ARGS='+JSON.stringify(process.argv.slice(2)));")
        out,_=one_run(root,p,{"programArgs":'"two words" "中文 参数" "&literal"'})
        assert "NODE 中文" in out;assert_args(out,["two words","中文 参数","&literal"])
    case("Node",node_case,"node")
    def java_case():
        java=shutil.which("java")
        version=subprocess.run([java,"-version"],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=30)
        print("Windows runner Java:",version.stdout.decode("utf-8",errors="replace").splitlines()[0])
        source='class Main {public static void main(String[] a){System.out.println("JAVA 中文|" + System.getProperty("probe")+"|"+a[0]);}}'
        ascii_file=fixture(ascii_root,"Main.java",source)
        unicode_file=fixture(root,"Main.java",source)
        # Native JDK must support source-file mode, UTF8 file/output and JVM flags
        # in an ASCII path. Unicode launch arguments are tested independently.
        settings={"languageOverrides":json.dumps({"java":{"toolArgs":["-Dprobe=runtime value"],"args":'"main value"'}})}
        out,_=one_run(ascii_root,ascii_file,settings)
        assert "JAVA 中文|runtime value|main value" in out,out
        print("PASS Windows Java source-file mode, UTF8 output and JVM flags in ASCII/space path")
        def compare_direct(file,cwd,arg,label):
            argv=[java,"-Dprobe=runtime value",str(file),arg]
            env=child_env()
            env["JAVA_TOOL_OPTIONS"]=(env.get("JAVA_TOOL_OPTIONS","")+" -Dfile.encoding=UTF-8 -Dsun.stdout.encoding=UTF-8 -Dsun.stderr.encoding=UTF-8 -Dstdout.encoding=UTF-8 -Dstderr.encoding=UTF-8").strip()
            direct=subprocess.run(argv,cwd=cwd,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=120)
            via={"languageOverrides":json.dumps({"java":{"toolArgs":["-Dprobe=runtime value"],"args":json.dumps(arg,ensure_ascii=False)}})}
            with WinHost(binary,cwd,via) as h:
                action(h,file,"run");req=h.read("winc/openTerminal")["params"];actual=raw_execute(req)
            d_out=direct.stdout.decode("utf-8",errors="replace");a_out=actual.stdout.decode("utf-8",errors="replace")
            d_err=direct.stderr.decode("utf-8",errors="replace");a_err=actual.stderr.decode("utf-8",errors="replace")
            expected="JAVA 中文|runtime value|"+arg
            if direct.returncode==0 and expected in d_out:
                assert actual.returncode==0 and expected in a_out,(actual.returncode,a_out,a_err)
                print("PASS Windows Java direct/helper Unicode",label)
            else:
                # Only classify a known launcher encoding loss when the
                # independent direct Java invocation reproduces exactly.
                assert direct.returncode==actual.returncode,(direct.returncode,actual.returncode,d_err,a_err)
                if direct.returncode:
                    assert "Could not find or load main class" in d_err and "Could not find or load main class" in a_err,(d_err,a_err)
                    assert "?" in d_err and "?" in a_err,(d_err,a_err)
                else:
                    line=next(x for x in d_out.splitlines() if x.startswith("JAVA "))
                    assert line in a_out and line!=expected and "?" in line,(d_out,a_out)
                assert "Java launcher may lose characters" in a_err,a_err
                print("CONFIRMED JDK LIMITATION (direct java.exe reproduced same loss, helper warns):",label)
        compare_direct(unicode_file,root,"main value","non-ACP source path")
        compare_direct(ascii_file,ascii_root,"中文 参数","non-ACP main argument")
    case("Java source-file UTF8/JVM flags and direct Unicode launcher comparison",java_case,"java")
    def go_case():
        p=fixture(root,"main.go",'package main\nimport ("encoding/json";"fmt";"os")\nfunc main(){b,_:=json.Marshal(os.Args[1:]);fmt.Println("GO 中文");fmt.Println("ARGS="+string(b))}')
        out,_=one_run(root,p,{"programArgs":'"two words" "中文 参数"'})
        assert "GO 中文" in out;assert_args(out,["two words","中文 参数"])
    case("Go source in Unicode path",go_case,"go")
    def c_case():
        p=fixture(ascii_root,"main space.c",'#include <stdio.h>\nint main(int n,char**v){printf("C %d %d %s\\n",FLAG,n,v[1]);return 0;}')
        out,_=one_run(ascii_root,p,{"languageOverrides":json.dumps({"c":{"toolArgs":["-DFLAG=7"],"args":'"two words"'}})})
        assert "C 7 2 two words" in out,out
    case("GCC actual compile/run with spaces/compiler flags",c_case,"gcc")
    def cpp_case():
        p=fixture(ascii_root,"main space.cpp",'#include <iostream>\nint main(int n,char**v){std::cout<<(__cplusplus>201703L)<<"|"<<n<<"|"<<v[1];}')
        out,_=one_run(ascii_root,p,{"languageOverrides":json.dumps({"cpp":{"toolArgs":["-std=c++20"],"args":'"two words"'}})})
        assert "1|2|two words" in out,out
    case("G++ actual compile/run with spaces/C++20",cpp_case,"g++")
    def powershell_case():
        p=fixture(root,"脚本 空格.ps1","Write-Output ('PS 中文|' + ($args -join '|'))")
        out,_=one_run(root,p,{"programArgs":'"two words" "中文 参数" "&literal"'})
        assert "PS 中文|two words|中文 参数|&literal" in out,out
    case("PowerShell actual script and no-shell literal args",powershell_case,"pwsh")
    capture=fixture(tmp,"capture argv.py","import sys,json;print('ARGS='+json.dumps(sys.argv[1:]))")
    def make_batch(path):
        path.write_text(f'@echo off\n"{sys.executable}" "{capture}" %*\n',encoding="ascii",newline="\r\n")
    def sbt_case():
        project=tmp/"sbt project";project.mkdir()
        fixture(project,"build.sbt","")
        p=fixture(project,"Main.scala","package probe\nobject Main extends App {}")
        bindir=tmp/"fake sbt bin";bindir.mkdir()
        make_batch(bindir/"sbt.bat")
        env=child_env();env["PATH"]=str(bindir)+os.pathsep+str(Path(os.environ["SystemRoot"])/"System32")
        # Use a single real marker invocation; no native GUI selection requested.
        with WinHost(binary,project,{"programArgs":'--name "two words" 中文',"terminalChoice":True},env=env) as h:
            marks=h.open(p);assert len(marks)==2;h.click(marks[0]);q=h.read("winc/openTerminal")["params"]
            out,_=execute(q,env)
            assert_args(out,['Compile / runMain probe.Main --name "two words" 中文'])
            h.send("winc/action",{"action":"run-args","context":{"path":str(p),"remote":None}})
            r=h.read("winc/showInput");h.reply(r,{"value":"%PATH%"})
            err=h.read("winc/notify");assert "unsupported" in err["params"]["message"],err
    case("Controlled Windows sbt.bat one input-task argument and unsafe metacharacter rejection",sbt_case)
    def wrapper_case():
        project=tmp/"maven wrapper project";project.mkdir();fixture(project,"pom.xml","<project/>")
        p=fixture(project,"src/Main.java","class Main{}")
        make_batch(project/"mvnw.cmd")
        with WinHost(binary,project,{"projectArgs":'"two words" 中文'}) as h:
            action(h,p,"run-project");r=h.read("winc/showPick");choice(h,r,"Maven wrapper · test")
            q=h.read("winc/openTerminal")["params"];out,_=execute(q)
            assert_args(out,["test","two words","中文"])
        with WinHost(binary,project,{"projectArgs":"x&literal"}) as h:
            action(h,p,"run-project");r=h.read("winc/showPick");choice(h,r,"Maven wrapper · test")
            first=h.read("winc/openTerminal")["params"]
            _,err=execute(first,expected=1);assert "unsupported" in err
    case("Controlled Windows Maven wrapper BAT quoted argv and safe rejection",wrapper_case)
    def npm_case():
        project=tmp/"npm project space";project.mkdir()
        fixture(project,"package.json",'{"scripts":{"probe":"node probe.js"}}')
        p=fixture(project,"probe.js","console.log('ARGS='+JSON.stringify(process.argv.slice(2)));")
        with WinHost(binary,project,{"projectArgs":'-- "two words" 中文'}) as h:
            action(h,p,"run-project");r=h.read("winc/showPick");choice(h,r,"npm run probe")
            q=h.read("winc/openTerminal")["params"];out,_=execute(q)
            assert_args(out,["two words","中文"])
    case("Real Windows npm.cmd project script args",npm_case,"npm")
    def generic_batch_rejected():
        p=fixture(root,"blocked.zz","not a program")
        batch=tmp/"should never run.cmd";batch.write_text('@echo off\r\n',encoding="ascii")
        with WinHost(binary,root,{"customExecutors":json.dumps({"zz":[[str(batch)]]})}) as h:
            action(h,p,"run");q=h.read("winc/openTerminal")["params"]
            _,err=execute(q,expected=1);assert "batch executors" in err,err
    case("Generic BAT executor rejected (no implicit cmd.exe)",generic_batch_rejected)
if failures:
    raise SystemExit("Windows native failures: "+", ".join(failures))
print("All available native Windows child/stdio cases passed. GUI / interactive ConPTY not tested.")
