package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, path, body string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestProjectDetectionAndScope(t *testing.T) {
	r := t.TempDir()
	sub := filepath.Join(r, "module", "pkg")
	writeFixture(t, filepath.Join(r, "go.mod"), "module example.org/demo\ngo 1.23\n")
	writeFixture(t, filepath.Join(sub, "main.go"), "package main")
	writeFixture(t, filepath.Join(r, "package.json"), `{"scripts":{"build":"exit 0","test:unit":"exit 0","--danger":"exit 1"}}`)
	writeFixture(t, filepath.Join(r, "module", "Cargo.toml"), "[package]")
	roots := findProjectRoots(r, filepath.Join(sub, "main.go"))
	if roots["cargo"] != filepath.Join(r, "module") || roots["go"] != r || roots["npm"] != r {
		t.Fatal(roots)
	}
	commands := projectCandidates(r, filepath.Join(sub, "main.go"))
	found := false
	script := false
	for _, c := range commands {
		if c.Tool == "go" && c.Task == "run" && c.Dir == sub {
			found = true
		}
		if c.Tool == "npm" && c.Task == "--danger" {
			t.Fatal("option-like npm scripts accepted")
		}
		if c.Tool == "npm" && c.Task == "test:unit" {
			script = true
		}
	}
	if !found || !script {
		t.Fatal(commands)
	}
	other := t.TempDir()
	writeFixture(t, filepath.Join(other, "package.json"), `{"scripts":{"hidden":"echo hidden"}}`)
	if e := os.Symlink(filepath.Join(other, "package.json"), filepath.Join(r, "module", "package.json")); e == nil {
		if roots := findProjectRoots(r, sub); roots["npm"] != r {
			t.Fatal("outside symlink was used", roots)
		}
	}
	if len(findProjectRoots(r, other)) != 0 {
		t.Fatal("outside project scanned")
	}
}
func TestProjectPlanAndMissingTool(t *testing.T) {
	r := t.TempDir()
	writeFixture(t, filepath.Join(r, "package.json"), `{"scripts":{"test":"exit 0"}}`)
	bin := t.TempDir()
	name, body := "npm", "#!/bin/sh\nexit 0\n"
	if runtime.GOOS == "windows" {
		name, body = "npm.cmd", "@echo off\r\nexit /b 0\r\n"
	}
	writeFixture(t, filepath.Join(bin, name), body)
	if e := os.Chmod(filepath.Join(bin, name), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin)
	if _, e := projectPlan(r, r, "npm", "test", []string{"--", "a b"}); e != nil {
		t.Fatal(e)
	}
	writeFixture(t, filepath.Join(r, "package.json"), `{"scripts":{"other":"exit 0"}}`)
	if _, e := projectPlan(r, r, "npm", "test", nil); e == nil {
		t.Fatal("stale npm script allowed")
	}
	if _, e := projectExecutable("", "", "cargo"); e == nil || !strings.Contains(e.Error(), "not found on PATH") {
		t.Fatal(e)
	}
	if _, e := projectPlan(r, r, "go", "run", nil); e == nil {
		t.Fatal("missing go.mod accepted")
	}
}
func TestTerminalLifecycleRerunAndStopOwnership(t *testing.T) {
	var b bytes.Buffer
	h := newHost(&b, "/native/code-runner")
	r := t.TempDir()
	h.root = r
	if e := h.openRun([]string{"/native/code-runner", "--mode=generic"}, r, "Run: x", "all"); e != nil {
		t.Fatal(e)
	}
	f := frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/openTerminal" {
		t.Fatal(f)
	}
	if e := h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"id":41}`)}); e != nil {
		t.Fatal(e)
	}
	if len(h.active) != 1 || h.lastRun == nil {
		t.Fatal("handle not tracked")
	}
	if e := h.stopPicker(); e != nil {
		t.Fatal(e)
	}
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/killTerminal" || !strings.Contains(string(f[0].Params), "41") {
		t.Fatal(f)
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{}`)})
	inject(t, h, "winc/terminalExited", map[string]any{"id": 41, "code": 0})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/releaseTerminal" || len(h.active) != 0 {
		t.Fatal(f)
	}
	if e := h.rerun(); e != nil {
		t.Fatal(e)
	}
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/openTerminal" || !strings.Contains(string(f[0].Params), "--mode=generic") {
		t.Fatal(f)
	}
	// Early-exit race: do not accidentally track a finished terminal.
	inject(t, h, "winc/terminalExited", map[string]any{"id": 42, "code": 0})
	_ = frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"id":42}`)})
	if len(h.active) != 0 {
		t.Fatal("resurrected exited terminal")
	}
	inject(t, h, "winc/settingsChanged", map[string]any{"settings": map[string]any{"programArgs": "different"}})
	if h.lastRun != nil {
		t.Fatal("stale rerun survived settings change")
	}
}
func TestStopPickerTargetsOnlyChosenOwnedHandle(t *testing.T) {
	var b bytes.Buffer
	h := newHost(&b, "/native/code-runner")
	r := t.TempDir()
	h.root = r
	for i, id := range []int{77, 88} {
		if err := h.openRun([]string{"/native/code-runner"}, r, "job"+string(rune('A'+i)), "all"); err != nil {
			t.Fatal(err)
		}
		f := frames(t, &b)
		reply, _ := json.Marshal(map[string]int{"id": id})
		h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: reply})
	}
	h.stopPicker()
	f := frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/showPick" {
		t.Fatal(f)
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"index":1}`)})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/killTerminal" || !strings.Contains(string(f[0].Params), "77") {
		t.Fatal(f)
	}
	if h.active[88].Stopping {
		t.Fatal("other owned terminal was wrongly stopped")
	}
}
func TestWindowsBatchLiteralArgumentGate(t *testing.T) {
	q, e := windowsBatchArguments([]string{`C:\Program Files (x86)\nodejs\npm.cmd`, "run", "test", "--", "two words", "中文"})
	if e != nil || q != `"C:\Program Files (x86)\nodejs\npm.cmd" "run" "test" "--" "two words" "中文"` {
		t.Fatal(q, e)
	}
	for _, a := range []string{"x&whoami", "a|b", "%PATH%", "!x!", "quoted\"in", "line\nrun", "(test)", `C:\two words\`} {
		if _, e := windowsBatchArguments([]string{`C:\npm.cmd`, a}); e == nil {
			t.Fatal("unsafe batch argument accepted", a)
		}
	}
}
