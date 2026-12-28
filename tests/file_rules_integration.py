#!/usr/bin/env python3
"""Ordered path/filename routing, explanations, and inert preview through real helper."""
import json,sys,tempfile
from pathlib import Path
from integration import Host
from runner_integration import run_action,execute
from config_integration_helpers import action,choice
binary=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="file-rules-") as d:
    root=Path(d);sub=root/"src"/"deep";sub.mkdir(parents=True)
    probe=sub/"example.test.js";probe.write_text("console.log('NODE')")
    plain=root/"plain.js";plain.write_text("console.log('NODE')")
    makefile=root/"Makefile";makefile.write_text("all:\n\t@echo 'not executed'\n")
    scala=root/"Main.scala";scala.write_text("object Main extends App {}")
    special=sub/"Special.scala";special.write_text("object Special extends App {}")
    (root/"build.sbt").write_text("")
    mark=root/"explicit-marker"
    settings={
      "scalaProfile":"auto",
      "namedTemplates":json.dumps({
        "Fast test":{"steps":[[sys.executable,"-c","import sys,pathlib;pathlib.Path(sys.argv[1]).touch();print('ROUTED',sys.argv[2:])",str(mark),"${file}","${args}"]],"args":"default"},
        "Makefile":{"steps":[[sys.executable,"-c","print('MAKEFILE ROUTED')"]]}
      }),
      "customExecutors":json.dumps({"js":[[sys.executable,"-c","print('EXTENSION ROUTED')"]]}),
      "fileRules":json.dumps([
        {"glob":"*.scala","template":"named:Missing"},
        {"glob":"src/**/*.test.js","template":"named:Fast test"},
        {"glob":"*.test.js","template":"javascript"},
        {"glob":"./Makefile","template":"named:Makefile"},
        {"glob":"src/**/Special.scala","template":"scala-cli"},
        {"glob":"../*","template":"python"}
      ])
    }
    h=Host(binary,root,settings)
    action(h,probe,"preview-run");p=h.read("winc/showPick")
    text="".join(i["detail"] for i in p["params"]["items"])
    assert "file rule #2" in text and "named:Fast test" in text and "default" in text,text
    h.reply(p,{"index":0});assert not mark.exists()
    # Explicit fixed picker overrides matching file rules. Preview is inert.
    action(h,probe,"preview-template");p=h.read("winc/showPick");choice(h,p,"JavaScript")
    p=h.read("winc/showPick");text="".join(i["detail"] for i in p["params"]["items"])
    assert "Explicit template: javascript" in text and "file rule #2" not in text,text
    h.reply(p,{"index":None})
    # Explicit Auto plus temporary args retains the actual route reason.
    action(h,probe,"preview-template-args");p=h.read("winc/showPick");choice(h,p,"Auto / 自动")
    p=h.read("winc/showInput");assert p["params"]["value"]=="default";h.reply(p,{"value":'"one time"'})
    p=h.read("winc/showPick");text="".join(i["detail"] for i in p["params"]["items"])
    assert "file rule #2" in text and "one time" in text,text
    h.reply(p,{"index":0});assert not mark.exists()
    action(h,probe,"check-tools");p=h.read("winc/showPick");labels={x["label"] for x in p["params"]["items"]}
    assert {"File rule #1 · CONFIG ERROR","File rule #2 · FIRST MATCH (Auto)","File rule #3 · SHADOWED","File rule #6 · CONFIG ERROR"}<=labels,labels
    h.reply(p,{"index":None})
    q=run_action(h,"run",probe);assert "ROUTED" in execute(q) and mark.exists()
    q=run_action(h,"run",plain);assert "EXTENSION ROUTED" in execute(q)
    q=run_action(h,"run",makefile);assert "MAKEFILE ROUTED" in execute(q)
    assert len(h.open(scala,document=1))==2
    assert len(h.open(special,document=2))==0
    action(h,scala,"preview-run");p=h.read("winc/showPick");v="".join(x["detail"] for x in p["params"]["items"]);assert "build.sbt found" in v and "runMain Main" in v,v
    h.reply(p,{"index":None})
    action(h,special,"preview-run");p=h.read("winc/showPick");v="".join(x["detail"] for x in p["params"]["items"]);assert "file rule #5" in v and "scala-cli" in v,v
    h.reply(p,{"index":None})
    # Changing the routing settings refreshes existing Scala marker documents.
    updated=dict(settings,fileRules="[]")
    h.send("winc/settingsChanged",{"settings":updated})
    updates=[h.read("winc/setDecorations"),h.read("winc/setDecorations")]
    assert all(len(x["params"]["items"])==2 for x in updates),updates
    h.close()
    print("PASS ordered relative glob/filename routes, explicit override/Auto reason, inert preview, per-rule diagnosis, extension fallback and pure sbt markers")
