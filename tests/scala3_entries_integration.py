#!/usr/bin/env python3
"""Actual native Winc protocol marker and exact runMain selection across OS;
optional real Scala3 compiler/JVM and isolated sbt on a cached local machine.
"""
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path
from integration import Host
from project_integration import put, send_action, finish

SOURCE='''package entrytest:
  object Plain:
    def main(args: Array[String]): Unit =
      println("OBJECT " + args.mkString("|"))
  object Legacy extends App:
    println("LEGACY")
  @main def hello(): Unit = println("HELLO")
  @main
  def typed(name: String, count: Int): Unit =
    println(s"TYPED $name $count")
  @scala.main def qualified(flag: Boolean, rate: Double): Unit =
    println(s"QUALIFIED $flag $rate")
  @main def varargs(items: String*): Unit =
    println("VARARGS " + items.mkString("|"))
  @main def zero = println("ZERO")
  @main def inferred(name: String) = println(s"INFERRED $name")
'''
TYPES='''package entrytypes
@_root_.scala.main def roots(b: Byte, s: Short, l: Long, f: Float): Unit =
  println(s"$b $s $l $f")
@main def qual(s: java.lang.String, i: scala.Int): Unit =
  println(s"$s $i")
'''
EXPECTED=[
    (2,"entrytest.Plain",["a","b"],"OBJECT a|b"),
    (5,"entrytest.Legacy",[],"LEGACY"),
    (7,"entrytest.hello",[],"HELLO"),
    (9,"entrytest.typed",["name with space","5"],"TYPED name with space 5"),
    (11,"entrytest.qualified",["true","1.5"],"QUALIFIED true 1.5"),
    (13,"entrytest.varargs",["a","b"],"VARARGS a|b"),
    (15,"entrytest.zero",[],"ZERO"),
    (16,"entrytest.inferred",["name"],"INFERRED name"),
]
TYPE_EXPECTED=[
    (2,"entrytypes.roots",["1","2","3","4.5"],"1 2 3 4.5"),
    (4,"entrytypes.qual",["hi","6"],"hi 6"),
]
BAD='''object Outer:
  object Hidden extends App
  @main def nested(): Unit = ()
  def wrapper =
    def main(args: Array[String]): Unit = ()
val x = s"nested ${ "object Fake extends App" } @main def Fake2(): Unit = ()"
/* @main def Comment(): Unit = () */
val s = """
@main def Fake3(): Unit = ()
object Fake4 extends App
"""
private object Private extends App
@main private def hidden(): Unit = ()
@main def unknown(x: Other): Unit = ()
@main def duplicate(x: Int, x: Int): Unit = ()
@main def invalid[T](): Unit = ()
@main def wrong(x: Int*, y: Int): Unit = ()
@main def missingBody(): Unit
object Wrong:
  def main(args: Array[String]): Int = 0
object Incomplete extends App:
'''
def cli_list(binary,root,file):
    o=subprocess.run([str(binary),"--mode=list","--root",str(root),"--file",str(file)],cwd=root,capture_output=True,text=True,encoding="utf-8",timeout=20)
    assert o.returncode==0,(o.stdout,o.stderr)
    return [(int(line),name) for name,line in (row.split("\t") for row in o.stdout.splitlines())]

def native_protocol(binary,root):
    put(root/"build.sbt",'scalaVersion := "3.3.8"\n')
    # UTF-8 BOM and CRLF are preserved on disk; Winc sends normalized editor text.
    source=root/"Entry 中文.scala";source.write_bytes(("\ufeff"+SOURCE.replace("\n","\r\n")).encode("utf-8"))
    types=put(root/"Types.scala",TYPES)
    bad=put(root/"NotRunnable.scala",BAD)
    assert cli_list(binary,root,source)==[(n,c) for n,c,_,_ in EXPECTED]
    assert cli_list(binary,root,types)==[(n,c) for n,c,_,_ in TYPE_EXPECTED]
    assert cli_list(binary,root,bad)==[]
    tools=root/"mock sbt space";tools.mkdir()
    # A native Go probe avoids shell-echo encoding issues and verifies the exact
    # single sbt input task string on both Windows and Linux.
    probe=put(root/"probe.go",'''package main
import("encoding/json";"fmt";"os")
func main(){b,_:=json.Marshal(os.Args[1:]);fmt.Println("ARGS "+string(b))}
''')
    fake=tools/("sbt.exe" if os.name=="nt" else "sbt")
    subprocess.run(["go","build","-o",str(fake),str(probe)],cwd=root,check=True,timeout=60)
    cfg={"sbtExecutable":str(fake),"programArgs":"\"default space\""}
    h=Host(binary,root,cfg)
    marks=h.open(source)
    assert len(marks)==2*len(EXPECTED),marks
    assert [m["line"] for m in marks[::2]]==[n for n,*_ in EXPECTED],marks
    # Exact line click goes to method class, not File$package; temporary args
    # are one sbt input-task string, retaining quotes and spaces.
    for tid,(line,name,_,_) in enumerate(EXPECTED,1):
        h.click(marks[(tid-1)*2]);q=h.read("winc/openTerminal")
        p=q["params"]
        assert "--entry="+name in p["argv"] and "--line="+str(line) in p["argv"],p
        o=subprocess.run(p["argv"],cwd=p["cwd"]["path"],capture_output=True,text=True,encoding="utf-8",timeout=30)
        assert o.returncode==0,(o.stdout,o.stderr)
        args=json.loads(next(x[5:] for x in o.stdout.splitlines() if x.startswith("ARGS ")))
        assert args==['Compile / runMain '+name+' "default space"'],args
        finish(h,q,tid)
    h.click(marks[7]);prompt=h.read("winc/showInput");h.reply(prompt,{"value":'"name with space" 17'})
    q=h.read("winc/openTerminal");p=q["params"];o=subprocess.run(p["argv"],cwd=root,capture_output=True,text=True,encoding="utf-8")
    assert o.returncode==0 and json.loads(next(x[5:] for x in o.stdout.splitlines() if x.startswith("ARGS ")))==['Compile / runMain entrytest.typed "name with space" 17'],o.stdout
    finish(h,q,20)
    h.click(marks[0]);stale=h.read("winc/openTerminal")
    source.write_bytes(source.read_bytes()+b"\r\n// edited after click")
    o=subprocess.run(stale["params"]["argv"],cwd=root,capture_output=True,text=True,encoding="utf-8")
    assert o.returncode!=0 and "saved source changed" in o.stderr and "ARGS " not in o.stdout,o
    assert h.open(bad,document=2)==[]
    h.close()
    # Scala3 test-source mapping uses Test / runMain just like Scala2.
    testfile=put(root/"src"/"test"/"scala"/"TestEntry.scala","package check\n@main def entry(): Unit = ()\n")
    h=Host(binary,root,cfg);marks=h.open(testfile);assert len(marks)==2
    h.click(marks[0]);q=h.read("winc/openTerminal");o=subprocess.run(q["params"]["argv"],cwd=root,capture_output=True,text=True,encoding="utf-8")
    assert o.returncode==0 and json.loads(next(x[5:] for x in o.stdout.splitlines() if x.startswith("ARGS ")))==['Test / runMain check.entry "default space"'],o.stdout
    h.close()
    print("PASS native Scala3 exact package+method and object lines, BOM/CRLF, Scala3 Test / runMain, temporary args, stale source, invalid/nested/private/comment/string false positives")

def real_compiler(binary,root):
    cp=os.getenv("WINC_SCALA3_CP");lib=os.getenv("WINC_SCALA3_LIB");java=os.getenv("WINC_JAVA","java")
    if not cp or not lib:
        print("SKIP actual Scala3 compiler not provided; native marker/launcher fixture verified");return
    source=put(root/"Actual.scala",SOURCE);types=put(root/"ActualTypes.scala",TYPES);out=root/"classes";out.mkdir()
    subprocess.run([java,"-cp",cp,"dotty.tools.dotc.Main","-classpath",lib,"-d",str(out),str(source),str(types)],check=True,timeout=60)
    for file,rows in [(source,EXPECTED),(types,TYPE_EXPECTED)]:
        assert cli_list(binary,root,file)==[(line,name) for line,name,_,_ in rows]
        for line,name,args,expected in rows:
            assert (out/Path(*name.split("."))).with_suffix(".class").is_file(),name
            p=subprocess.run([java,"-cp",str(out)+os.pathsep+lib,name,*args],capture_output=True,text=True,encoding="utf-8",timeout=30)
            assert p.returncode==0 and expected in p.stdout,(line,name,p.stdout,p.stderr)
    print("PASS actual Scala3 compiler and JVM execution of all 10 detected object/function entry classes and typed/varargs arguments")

def real_sbt(binary):
    project=os.getenv("WINC_SCALA3_SBT_PROJECT");sbt=os.getenv("WINC_SCALA3_SBT")
    if not project or not sbt:
        print("SKIP actual Scala3 sbt project not supplied to CI");return
    root=Path(project);file=put(root/"src"/"main"/"scala"/"Entry.scala",SOURCE)
    h=Host(binary,root,{"sbtExecutable":sbt})
    marks=h.open(file)
    # Compiler discovered main classes and direct Winc line action must agree.
    send_action(h,"discover",file);q=h.read("winc/openTerminal")
    p=subprocess.run(q["params"]["argv"],cwd=root,capture_output=True,text=True,encoding="utf-8",timeout=120)
    assert p.returncode==0 and all(name in p.stdout for _,name,_,_ in EXPECTED),(p.stdout,p.stderr)
    finish(h,q,1)
    for tid,index in enumerate([0,3,5],2):
        line,name,args,expected=EXPECTED[index]
        h.click(marks[index*2+1]);prompt=h.read("winc/showInput")
        h.reply(prompt,{"value":" ".join('"'+x+'"' if " " in x else x for x in args)})
        q=h.read("winc/openTerminal")
        p=subprocess.run(q["params"]["argv"],cwd=root,capture_output=True,text=True,encoding="utf-8",timeout=120)
        assert p.returncode==0 and expected in p.stdout,(name,p.stdout,p.stderr)
        finish(h,q,tid)
    h.close()
    print("PASS actual sbt Scala3 discoveredMainClasses and exact Winc line runMain object/typed @main/varargs with real arguments")

if __name__=="__main__":
    binary=Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="winc-scala3-entries-") as d:
        root=Path(d);native_protocol(binary,root);real_compiler(binary,root)
    real_sbt(binary)
