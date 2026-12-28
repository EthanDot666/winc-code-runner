#!/usr/bin/env python3
"""Native picker chaining, isolated validation, and no-execution tool checks."""
import json,sys,tempfile
from pathlib import Path
from integration import Host
from runner_integration import run_action,execute
def action(h,p,kind):
    h.send("winc/action",{"action":kind,"context":{"source":"toolbar","target":"editor","path":str(p),"remote":None}})
def choice(h,r,label):
    i=next(i for i,v in enumerate(r["params"]["items"]) if v["label"]==label)
    h.reply(r,{"index":i})
binary=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory() as d:
    root=Path(d);p=root/"file.py";p.write_text("print('HEALTHY')")
    marker=root/"not-run"
    helper=root/"detect-tool";helper.write_text("#!/bin/sh\ntouch '"+str(marker)+"'\n");helper.chmod(0o700)
    settings={"languageOverrides":json.dumps({"python":{"tool":sys.executable},"cpp":{"invalidKey":True},"java":{"cwd":"invalid"}}),
      "namedTemplates":json.dumps({
        "Bad":{"steps":[["echo","${unknown}"]]},
        "Check only":{"steps":[[str(helper),"${file}"],["${output}"],["missing-tool-41007"]],"cwd":"project"},
        "Runnable":{"steps":[[sys.executable,"-c","print('RUNNABLE')"]]}
      }),
      "customExecutors":json.dumps({"unknown":[["not-a-real-tool-42341"]],"broken":[["echo","${unknown}"]]})}
    h=Host(binary,root,settings)
    action(h,p,"preview-template");r=h.read("winc/showPick");choice(h,r,"Check only")
    r=h.read("winc/showPick")
    assert "仅预览" in r["params"]["title"]
    assert str(helper) in "".join(i["detail"] for i in r["params"]["items"])
    h.reply(r,{"index":0})
    action(h,p,"check-tools");r=h.read("winc/showPick")
    items=r["params"]["items"];labels={i["label"]:i["detail"] for i in items}
    assert "Named template · Check only · Step 1 · AVAILABLE" in labels, labels
    assert labels["Named template · Check only · Step 1 · AVAILABLE"]==str(helper),labels
    assert "Named template · Check only · Step 2 · GENERATED" in labels
    assert "Named template · Check only · Step 3 · MISSING" in labels
    assert "Named template · Bad · CONFIG ERROR" in labels
    assert "Language override · cpp · CONFIG ERROR" in labels
    assert "Language override · java · CONFIG ERROR" in labels
    assert "Custom extension · broken · CONFIG ERROR" in labels
    assert "Custom extension · unknown · MISSING" in labels
    assert not marker.exists()
    h.reply(r,{"index":0})
    action(h,p,"preview-template");r=h.read("winc/showPick");assert any(i["label"]=="Bad · CONFIG ERROR" for i in r["params"]["items"])
    h.reply(r,{"index":None}) # cancel never executes
    # Malformed named and language siblings do not prevent healthy actions.
    action(h,p,"run-template");r=h.read("winc/showPick");choice(h,r,"Runnable")
    q=h.read("winc/openTerminal")["params"];assert "RUNNABLE" in execute(q)
    q=run_action(h,"run",p);assert "HEALTHY" in execute(q)
    assert not marker.exists()
    h.close()
    print("PASS named preview chaining, cancel, no tool execution, each tool/step + malformed configuration status, healthy sibling runs")
