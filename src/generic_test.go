package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveProfileAndOverrides(t *testing.T) {
	r, p := projectFixture(t)
	s := decodeSettings(nil)
	for _, v := range []struct{ file, expected string }{{p, "scala-sbt"}, {filepath.Join(r, "scratch.sc"), "scala-sbt"}, {filepath.Join(r, "demo.py"), "python"}, {filepath.Join(r, "demo.cc"), "cpp"}, {filepath.Join(r, "main.rs"), "rust"}} {
		got, e := s.resolveProfile(r, v.file, "")
		if e != nil || got != v.expected {
			t.Fatal(v, got, e)
		}
	}
	s.ScalaProfile = "scala-cli"
	if got, _ := s.resolveProfile(r, p, ""); got != "scala-cli" {
		t.Fatal(got)
	}
	s.CustomExecutors = `{"py":[["python","-u","${file}","${args}"]]}`
	if got, _ := s.resolveProfile(r, filepath.Join(r, "x.py"), ""); got != "custom" {
		t.Fatal(got)
	}
	if got, _ := s.resolveProfile(r, filepath.Join(r, "x.py"), "python"); got != "python" {
		t.Fatal(got)
	}
	s.DefaultProfile = "cpp"
	if got, _ := s.resolveProfile(r, p, ""); got != "cpp" {
		t.Fatal(got)
	}
	if got, _ := s.resolveProfile(r, p, "auto"); got != "scala-cli" {
		t.Fatal(got)
	}
}
func TestExpansionAndGenericArgv(t *testing.T) {
	raw := `--name "two words" "C:\a b" x;y &literal ""`
	want := []string{"--name", "two words", `C:\a b`, "x;y", "&literal", ""}
	args, e := parseGenericArgs(raw)
	if e != nil || !reflect.DeepEqual(args, want) {
		t.Fatal(args, e)
	}
	vals := map[string]string{"file": "/tmp/a ${name}.py", "name": "NO"}
	plan, e := expandPlan([][]string{{"python", "${file}", "${args}"}}, vals, args)
	if e != nil || !reflect.DeepEqual(plan[0], append([]string{"python", "/tmp/a ${name}.py"}, want...)) {
		t.Fatal(plan, e)
	}
	if _, e = expandPlan([][]string{{"python", "${unknown}"}}, vals, args); e == nil {
		t.Fatal("unknown placeholder accepted")
	}
	if _, e = readExecutors(`{"py":["python"]}`); e == nil {
		t.Fatal("invalid shape accepted")
	}
}
func TestSettingsChangeRemovesSbtMarkers(t *testing.T) {
	r, p := projectFixture(t)
	var b bytes.Buffer
	h := initHost(t, &b, r)
	openDoc(t, h, p, "object Hello extends App {}", 1)
	if len(decorationsFrom(t, &b)) != 2 {
		t.Fatal("old default lost")
	}
	inject(t, h, "winc/settingsChanged", map[string]any{"settings": map[string]any{"scalaProfile": "scala-cli"}})
	if len(decorationsFrom(t, &b)) != 0 {
		t.Fatal("Scala CLI retains sbt markers")
	}
	inject(t, h, "winc/settingsChanged", map[string]any{"settings": map[string]any{"scalaProfile": "scala-sbt"}})
	if len(decorationsFrom(t, &b)) != 2 {
		t.Fatal("sbt restores markers")
	}
}
func TestRunTemplateAndSelection(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "hello.py")
	os.WriteFile(p, []byte("print(1)"), 0600)
	var b bytes.Buffer
	h := initHost(t, &b, r)
	inject(t, h, "winc/action", map[string]any{"action": "run-template", "context": map[string]any{"path": p}})
	f := frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/showPick" {
		t.Fatal(f)
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"index":3}`)})
	if !hasArg(terminalArgs(t, &b), "--profile=python") {
		t.Fatal("picker did not launch Python")
	}
	inject(t, h, "winc/action", map[string]any{"action": "run-selection", "context": map[string]any{"path": p}})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/getEditor" {
		t.Fatal(f)
	}
	result, _ := json.Marshal(map[string]any{"path": p, "text": "#中文\nprint(2)\n", "selections": []map[string]point{{"start": {2, 1}, "end": {2, 9}}}})
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: result})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/openTerminal" {
		t.Fatal(f)
	}
	if !strings.Contains(string(f[0].Params), "--selection-base64=") || !strings.Contains(string(f[0].Params), `"save":"none"`) {
		t.Fatal(f[0])
	}
}

func TestSimpleScalaDefaultAndAdvancedCompatibility(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "Standalone.scala")
	if e := os.WriteFile(file, []byte("object Standalone extends App {}"), 0600); e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	h := initHost(t, &b, root)
	inject(t, h, "winc/action", map[string]any{"action": "run", "context": map[string]any{"path": file}})
	f := frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/notify" || !strings.Contains(string(f[0].Params), "explicitly select Scala CLI") {
		t.Fatal(f)
	}
	for _, profile := range []string{"auto", "scala-cli"} {
		old := decodeSettings(json.RawMessage(`{"scalaProfile":"` + profile + `","projectId":"legacy","diagnosticsEnabled":true,"namedProjectTasks":"{}","programArgs":"foo"}`))
		toggled := decodeSettings(json.RawMessage(`{"advancedUI":true,"scalaProfile":"` + profile + `","projectId":"legacy","diagnosticsEnabled":true,"namedProjectTasks":"{}","programArgs":"foo"}`))
		if old != toggled || old.ScalaProfile != profile || !old.DiagnosticsEnabled || old.ProjectID != "legacy" || old.ProgramArgs != "foo" {
			t.Fatal(old, toggled)
		}
		id, e := old.resolveProfile(root, file, "")
		if id != "scala-cli" || e != nil {
			t.Fatal(id, e)
		}
		inject(t, h, "winc/settingsChanged", map[string]any{"settings": map[string]any{"advancedUI": true, "scalaProfile": profile}})
		id, e = h.settings.resolveProfile(root, file, "")
		if id != "scala-cli" || e != nil {
			t.Fatal(id, e)
		}
	}
}
