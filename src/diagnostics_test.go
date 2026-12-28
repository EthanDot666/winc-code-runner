package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func diagnosticRun(root, kind string) terminalRun {
	return terminalRun{Argv: []string{"/native/code-runner", "--mode=generic", "--profile=" + kind, "--cwd", root}, Cwd: root, Workspace: root, Save: "all", ReadyAt: time.Now().Add(time.Second)}
}
func TestCompilerDiagnosticFormatsAndScope(t *testing.T) {
	r := t.TempDir()
	outside := t.TempDir()
	writeFixture(t, filepath.Join(r, "a space.c"), "int main() {\n  return x;\n}\n")
	writeFixture(t, filepath.Join(r, "unicode.c"), "//测试\n")
	writeFixture(t, filepath.Join(outside, "secret.c"), "int x;\n")
	_ = os.Symlink(filepath.Join(outside, "secret.c"), filepath.Join(r, "link.c"))
	lines := "a space.c:2:10: error: x undeclared\n" + "a space.c:2:10: error: x undeclared\n" + "unicode.c:1:5: warning: demo\n" + filepath.Join(outside, "secret.c") + ":1:2: error: hidden\nlink.c:1:2: error: hidden\n"
	d := parseRunDiagnostics(diagnosticRun(r, "c"), lines)
	if len(d) != 2 || d[0].Line != 2 || d[0].Column != 10 || d[1].Column != 1 {
		t.Fatal(d)
	}
	// Real disk changes after launch invalidate results; no stale jump.
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(r, "a space.c"), future, future)
	if got := parseRunDiagnostics(diagnosticRun(r, "c"), "a space.c:2:10: error: stale"); len(got) != 0 {
		t.Fatal(got)
	}
	if diagnosticStillCurrent(d[0], r) {
		t.Fatal("stale source allowed")
	}
	writeFixture(t, filepath.Join(r, "main.go"), "package main\nfunc main(){ missing() }")
	got := parseRunDiagnostics(diagnosticRun(r, "go"), "./main.go:2:14: undefined: missing\n")
	if len(got) != 1 || got[0].Message != "undefined: missing" {
		t.Fatal(got)
	}
	writeFixture(t, filepath.Join(r, "main.rs"), "fn main(){ missing(); }\n")
	got = parseRunDiagnostics(diagnosticRun(r, "rust"), "error[E0425]: cannot find function\n --> main.rs:1:12\n")
	if len(got) != 1 || got[0].Code != "E0425" || got[0].Line != 1 {
		t.Fatal(got)
	}
	writeFixture(t, filepath.Join(r, "bad.py"), "print(missing)\n")
	got = parseRunDiagnostics(diagnosticRun(r, "python"), fmt.Sprintf("Traceback (most recent call last):\n  File %q, line 1, in <module>\n    print(missing)\nNameError: name 'missing' is not defined\n", filepath.Join(r, "bad.py")))
	if len(got) != 1 || got[0].Code != "NameError" || got[0].Line != 1 {
		t.Fatal(got)
	}
}
func TestBoundedOutputAndHistory(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "x.c")
	writeFixture(t, p, strings.Repeat("int x;\n", 200))
	lines := strings.Repeat("irrelevant bytes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\n", 5000)
	for i := 1; i <= 130; i++ {
		lines += fmt.Sprintf("x.c:%d:1: error: test\n", i)
	}
	d := parseRunDiagnostics(diagnosticRun(r, "c"), lines)
	if len(d) != diagnosticCountLimit {
		t.Fatal(len(d))
	}
	var b bytes.Buffer
	h := newHost(&b, "/native/code-runner")
	h.root = r
	for i := 1; i <= 30; i++ {
		h.rememberRun(terminalRun{Argv: []string{"/native/code-runner", "--args=example"}, Workspace: r, Settings: h.settings, Sequence: uint64(i), ReadyAt: time.Now()}, "success", nil)
		h.runSequence = uint64(i)
	}
	if len(h.history) != 20 || h.history[0].Run.Sequence != 30 || h.history[19].Run.Sequence != 11 {
		t.Fatal(len(h.history))
	}
	h.clearHistory()
	if h.lastRun != nil || len(h.history) > 0 {
		t.Fatal("history not cleared")
	}
	h.rememberRun(terminalRun{Workspace: r, Settings: h.settings, Sequence: 30}, "running", nil)
	if len(h.history) > 0 {
		t.Fatal("old response resurrected cleared history")
	}
}
func TestDiagnosticCaptureLifecycleAndStaleRace(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "bad.c")
	writeFixture(t, p, "int bad(){ return x; }\n")
	var b bytes.Buffer
	h := newHost(&b, "/native/code-runner")
	h.root = r
	h.settings.DiagnosticsEnabled = true
	argv := []string{"/native/code-runner", "--mode=generic", "--profile=c", "--file", p, "--cwd", r}
	h.openRun(argv, r, "Run: bad.c", "all")
	f := frames(t, &b)
	if len(f) != 2 || f[0].Method != "winc/setDiagnostics" || f[1].Method != "winc/openTerminal" {
		t.Fatal(f)
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[1].ID, Result: json.RawMessage(`{"id":91}`)})
	inject(t, h, "winc/terminalExited", map[string]any{"id": 91, "code": 1})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/terminalOutput" {
		t.Fatal(f)
	}
	result, _ := json.Marshal(map[string]any{"output": p + ":1:19: error: undeclared\n", "truncated": false})
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: result})
	f = frames(t, &b)
	if len(f) != 2 || f[0].Method != "winc/setDiagnostics" || f[1].Method != "winc/releaseTerminal" || len(h.errors) != 1 {
		t.Fatal(f, h.errors)
	}
	if !strings.Contains(string(f[0].Params), `"line":1`) || !strings.Contains(string(f[0].Params), `"severity":"error"`) {
		t.Fatal(f)
	}
	h.errorsPicker()
	f = frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"index":0}`)})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/openFile" {
		t.Fatal(f)
	}
	// A new launch clears old and won't publish late previous output.
	h.openRun(argv, r, "Run: bad.c", "all")
	f = frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[1].ID, Result: json.RawMessage(`{"id":92}`)})
	inject(t, h, "winc/terminalExited", map[string]any{"id": 92, "code": 1})
	capture := frames(t, &b)
	h.openRun(argv, r, "Run: bad.c", "all")
	_ = frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: capture[0].ID, Result: result})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/releaseTerminal" || len(h.errors) != 0 {
		t.Fatal(f)
	}
}
func TestHistoryPickerRerunExactPrior(t *testing.T) {
	r := t.TempDir()
	var b bytes.Buffer
	h := newHost(&b, "/native/code-runner")
	h.root = r
	for i, id := range []uint64{100, 101} {
		argv := []string{"/native/code-runner", fmt.Sprintf("--args=run%d", i)}
		h.openRun(argv, r, fmt.Sprintf("run%d", i), "all")
		f := frames(t, &b)
		result, _ := json.Marshal(map[string]uint64{"id": id})
		h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: result})
		inject(t, h, "winc/terminalExited", map[string]any{"id": id, "code": 0})
		_ = frames(t, &b)
	}
	h.historyPicker()
	f := frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"index":1}`)})
	if !hasArg(terminalArgs(t, &b), "--args=run0") {
		t.Fatal("wrong history entry")
	}
}
func TestOptInFastExitCaptureAndHistoryByteBudget(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "bad.c")
	writeFixture(t, p, "int main(){ return x; }\n")
	var b bytes.Buffer
	h := newHost(&b, "/native")
	h.root = r
	h.settings.DiagnosticsEnabled = true
	argv := []string{"/native", "--mode=generic", "--profile=c", "--cwd", r}
	h.openRun(argv, r, "bad", "all")
	f := frames(t, &b)
	open := f[1]
	inject(t, h, "winc/terminalExited", map[string]any{"id": 10, "code": 1})
	if b.Len() != 0 || len(h.earlyExit) != 1 {
		t.Fatal("fast failed exit prematurely released")
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: open.ID, Result: json.RawMessage(`{"id":10}`)})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/terminalOutput" || len(h.active) != 0 {
		t.Fatal(f)
	}
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Error: json.RawMessage(`{"code":-32007,"message":"closed"}`)})
	f = frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/releaseTerminal" {
		t.Fatal("failed capture leaked handle")
	}
	for i := 2; i <= 30; i++ {
		h.rememberRun(terminalRun{Argv: []string{"/native", strings.Repeat("a", 32*1024)}, Workspace: r, Settings: h.settings, Sequence: uint64(i), ReadyAt: time.Now()}, "success", nil)
	}
	n := 0
	for _, v := range h.history {
		n += runBytes(v.Run)
	}
	if n > historyBytesLimit || len(h.history) > historyCountLimit || h.history[0].Run.Sequence != 30 {
		t.Fatal("history budget", n, len(h.history))
	}
}
