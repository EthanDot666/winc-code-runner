#!/usr/bin/env python3
"""Native multi-module sbt target routing, optional isolated actual sbt build."""
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path
from integration import Host
from project_integration import put, send_action, choose_project, finish

RULES=[
 {"glob":"modules/alpha space/src/test/**","projectId":"alpha","scope":"Test"},
 {"glob":"modules/alpha space/**","projectId":"alpha"},
 {"glob":"modules/beta/**","projectId":"beta"},
 {"glob":"custom/**","projectId":"beta","scope":"Test"},
]
def fixture(root):
    a=put(root/"modules"/"alpha space"/"src"/"main"/"scala"/"Main.scala",'package dupe\nobject Main extends App { println("ALPHA " + args.mkString("|")) }\n')
    b=put(root/"modules"/"beta"/"src"/"main"/"scala"/"Main.scala",'package dupe\nobject Main extends App { println("BETA " + args.mkString("|")) }\n')
    ta=put(root/"modules"/"alpha space"/"src"/"test"/"scala"/"Entry.scala",'package dupe\nobject TestEntry extends App { println("ALPHA TEST " + args.mkString("|")) }\n')
    tb=put(root/"modules"/"beta"/"src"/"test"/"scala"/"Entry.scala",'package dupe\nobject TestEntry extends App { println("BETA TEST " + args.mkString("|")) }\n')
    put(root/"modules"/"alpha space"/"src"/"main"/"scala"/"AlphaOnly.scala",'package dupe\nobject AlphaOnly extends App\n')
    put(root/"modules"/"beta"/"src"/"main"/"scala"/"BetaOnly.scala",'package dupe\nobject BetaOnly extends App\n')
    return a,b,ta,tb
def run(req,expected=None):
    p=req["params"];o=subprocess.run(p["argv"],cwd=p["cwd"]["path"],capture_output=True,text=True,encoding="utf-8",timeout=120)
    assert o.returncode==0,(o.stdout,o.stderr)
    if expected:assert expected in o.stdout,(expected,o.stdout,o.stderr)
    return o.stdout
def probe(req,expected):
    out=run(req)
    got=json.loads(next(x[5:] for x in out.splitlines() if x.startswith("ARGS ")))
    assert got==[expected],(got,expected)
def preview(h,p,action,label=None):
    send_action(h,action,p)
    q=h.read("winc/showPick")
    if label:
        labels=[i["label"] for i in q["params"]["items"]];h.reply(q,{"index":labels.index(label)})
        q=h.read("winc/showPick")
    text="".join(i["detail"] for i in q["params"]["items"]);h.reply(q,{"index":None})
    return text

def native(binary,root):
    # Arbitrary syntax in build.sbt is never evaluated by discovery or preview.
    put(root/"build.sbt","THIS IS NOT VALID SBT; NEVER EVALUATED BY HELPER")
    a,b,ta,tb=fixture(root)
    custom=put(root/"custom"/"source.scala","object Other extends App\n")
    fallback=put(root/"unmapped.scala","object Fallback extends App\n")
    exe=root/("probe sbt.exe" if os.name=="nt" else "probe sbt")
    source=put(root/"probe.go",'''package main
import("encoding/json";"fmt";"os")
func main(){b,_:=json.Marshal(os.Args[1:]);fmt.Println("ARGS "+string(b))}
''')
    subprocess.run(["go","build","-o",str(exe),str(source)],cwd=root,check=True,timeout=60)
    settings={"sbtExecutable":str(exe),"sbtProjectRules":json.dumps(RULES),"projectId":"fallback","programArgs":'"same name"'}
    h=Host(binary,root,settings)
    docs=[]
    for tid,(p,id,scope,name) in enumerate([(a,"alpha","Compile","dupe.Main"),(b,"beta","Compile","dupe.Main"),(ta,"alpha","Test","dupe.TestEntry"),(tb,"beta","Test","dupe.TestEntry"),(custom,"beta","Test","Other"),(fallback,"fallback","Compile","Fallback")],1):
        marks=h.open(p,document=tid);assert len(marks)==2,marks
        assert id+" / "+scope in marks[0]["tooltip"],marks
        docs.append((p,marks))
        h.click(marks[0],document=tid);q=h.read("winc/openTerminal")
        assert "--project="+id in q["params"]["argv"] and "--scope="+scope in q["params"]["argv"]
        probe(q,f'{id} / {scope} / runMain {name} "same name"');finish(h,q,tid)
    text=preview(h,ta,"preview-run")
    assert "sbt rule #1" in text and "alpha / Test / runMain dupe.TestEntry" in text,text
    text=preview(h,ta,"preview-project","sbt · compile")
    assert "alpha / Test / compile" in text,text
    q=choose_project(h,ta,"sbt · compile")
    probe(q,"alpha / Test / compile");finish(h,q,10)
    q=choose_project(h,b,"sbt · test");probe(q,"beta / Test / test");finish(h,q,11)
    send_action(h,"discover",tb);q=h.read("winc/openTerminal")
    probe(q,"show beta / Test / discoveredMainClasses");finish(h,q,12)
    send_action(h,"discover");q=h.read("winc/openTerminal")
    probe(q,"show fallback / Compile / discoveredMainClasses");finish(h,q,13)
    send_action(h,"check-tools",ta);r=h.read("winc/showPick")
    labels=[i["label"] for i in r["params"]["items"]]
    assert "sbt project rule #1 · FIRST MATCH" in labels and "sbt project rule #2 · SHADOWED" in labels,labels
    h.reply(r,{"index":None})
    # Changing mapping revokes previous marker ID even with identical document revision.
    replacement={**settings,"sbtProjectRules":json.dumps([{"glob":"**","projectId":"newTarget"}])}
    h.send("winc/settingsChanged",{"settings":replacement})
    for _ in docs:h.read("winc/setDecorations")
    h.click(docs[0][1][0],document=1)
    assert "stale Run marker" in h.read("winc/notify")["params"]["message"]
    # Malformed rule must not choose global fallback and accidentally run duplicate main.
    h.send("winc/settingsChanged",{"settings":{**settings,"sbtProjectRules":json.dumps([{"glob":"**","projectId":"alpha;evil"}])}})
    for _ in docs:assert h.read("winc/setDecorations")["params"]["items"]==[]
    send_action(h,"run",a)
    assert "fix rules before running sbt" in h.read("winc/notify")["params"]["message"]
    h.close()
    print("PASS native exact duplicate main routing, first-match/shadowed, explicit scope/fallback, line/toolbar/discover/project/preview consistency, stale marker revocation and invalid fail-closed")
    # Explicit empty project ID overrides global fallback, no source file needed for default Project/Discover.
    h=Host(binary,root,{**settings,"sbtProjectRules":json.dumps([{"glob":"**","projectId":""}])})
    send_action(h,"run",a);q=h.read("winc/openTerminal");probe(q,'Compile / runMain dupe.Main "same name"')
    h.close()
    print("PASS explicit build root override; no guessed subproject name")

def real_sbt(binary):
    project=os.getenv("WINC_MULTI_SBT_PROJECT");sbt=os.getenv("WINC_MULTI_SBT")
    if not project or not sbt:
        print("SKIP real multi-module sbt fixture not supplied to CI");return
    root=Path(project);a,b,ta,tb=fixture(root)
    h=Host(binary,root,{"sbtExecutable":sbt,"sbtProjectRules":json.dumps(RULES),"programArgs":'"same name"'})
    for tid,(p,id,expected) in enumerate([(a,"alpha","ALPHA same name"),(b,"beta","BETA same name"),(ta,"alpha","ALPHA TEST same name"),(tb,"beta","BETA TEST same name")],1):
        marks=h.open(p,document=tid)
        assert len(marks)==2
        h.click(marks[0],document=tid);q=h.read("winc/openTerminal")
        assert "--project="+id in q["params"]["argv"]
        run(q,expected);finish(h,q,tid)
    send_action(h,"discover",a);q=h.read("winc/openTerminal");out=run(q,"dupe.AlphaOnly")
    assert "dupe.BetaOnly" not in out;finish(h,q,5)
    send_action(h,"discover",b);q=h.read("winc/openTerminal");out=run(q,"dupe.BetaOnly")
    assert "dupe.AlphaOnly" not in out;finish(h,q,6)
    send_action(h,"discover",ta);q=h.read("winc/openTerminal");run(q,"dupe.TestEntry");finish(h,q,7)
    q=choose_project(h,tb,"sbt · compile");run(q);finish(h,q,8)
    h.close()
    print("PASS actual sbt multi-module duplicate classes selected correctly in Compile/Test, scoped discover isolation and project Test compile")

if __name__=="__main__":
    binary=Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="winc-sbt-routes-") as d:native(binary,Path(d))
    real_sbt(binary)
