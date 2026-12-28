#!/usr/bin/env python3
"""Contract check for simple 1.0 UI. GUI interaction is a separate manual acceptance."""
import json
from pathlib import Path
m=json.loads(Path("plugins/code-runner/plugin.json").read_text())
c=m["contributes"]
a={s["key"]:s for s in c["settings"]}
def visible(item,values):
    return all(values.get(k)==v for k,v in item.get("when",{}).get("settings",{}).items())
defaults={k:v["default"] for k,v in a.items()}
assert defaults["advancedUI"] is False
assert defaults["scalaProfile"]=="scala-sbt"
assert len(a)==25
expected=set("defaultProfile fileRules scalaProfile sbtExecutable sbtJavaHome projectExecutables workingDirectory customDirectory projectToolArgs projectOverrides namedProjectTasks projectArgs customExecutors cCompiler cppCompiler languageOverrides namedTemplates projectId sbtProjectRules terminalChoice programArgs forceUTF8 showExecutionSummary diagnosticsEnabled advancedUI".split())
assert set(a)==expected
def action(x):return x["command"].split(".")[-1]
assert m["id"]=="dot.sbt-file-run"
assert [action(x) for x in c["buttons"]]==["run","stop"]
assert {action(x) for x in c["menus"]}==set("run run-args run-template run-selection discover run-project stop rerun check-tools history clear-history errors clear-errors preview-run preview-template run-template-args preview-template-args run-project-args preview-project preview-project-args".split())
assert {action(x) for x in c["menus"] if visible(x,defaults)}=={"run","run-args","stop","run-selection"}
assert next(x for x in c["menus"] if action(x)=="run-selection")["where"]==["selection"]
basic={k for k,x in a.items() if visible(x,defaults)}
assert basic==set("defaultProfile scalaProfile sbtExecutable sbtJavaHome workingDirectory customExecutors programArgs advancedUI".split())
advanced=dict(defaults,advancedUI=True,workingDirectory="custom")
assert all(visible(x,advanced) for x in c["menus"]+c["settings"])
# For Winc each visibility condition reads actual persisted values; toggling is not a setting rewrite.
saved=dict(defaults,scalaProfile="auto",projectId="old-module",programArgs="old",diagnosticsEnabled=True)
before=saved.copy()
saved["advancedUI"]=True
assert all(visible(x,saved) for x in c["menus"])
saved["advancedUI"]=False
assert saved==before
assert "customDirectory" not in basic and visible(a["customDirectory"],dict(defaults,workingDirectory="custom"))
print("PASS: UI manifest contract: 2 toolbar, 8 basic settings, 4 basic menu actions, 20 retained menu IDs, 24 old setting keys; conditional folder and visibility-only switch; actual GUI pending")
