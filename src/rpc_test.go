package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func frames(t *testing.T, b *bytes.Buffer) []rpcEnvelope {
	t.Helper()
	r := bufio.NewReader(b)
	var out []rpcEnvelope
	for {
		body, e := readFrame(r)
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		var m rpcEnvelope
		if e = json.Unmarshal(body, &m); e != nil {
			t.Fatal(e)
		}
		out = append(out, m)
	}
	return out
}
func inject(t *testing.T, h *rpcHost, method string, p any) {
	t.Helper()
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.handle(rpcEnvelope{JSONRPC: "2.0", Method: method, Params: b}); e != nil {
		t.Fatal(e)
	}
}
func projectFixture(t *testing.T) (string, string) {
	t.Helper()
	r := t.TempDir()
	if e := os.WriteFile(filepath.Join(r, "build.sbt"), []byte("scalaVersion := \"2.12.20\""), 0600); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(r, "src", "main", "scala", "Main.scala")
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	return r, p
}
func initHost(t *testing.T, b *bytes.Buffer, root string) *rpcHost {
	t.Helper()
	h := newHost(b, "/native/sbt-file-run")
	inject(t, h, "winc/initialize", map[string]any{"workspace": map[string]string{"path": root}, "settings": map[string]any{"projectId": "sub", "programArgs": "--name \"my rtl\"", "forceUTF8": false}})
	return h
}
func decorationsFrom(t *testing.T, b *bytes.Buffer) []decoration {
	t.Helper()
	f := frames(t, b)
	if len(f) != 1 || f[0].Method != "winc/setDecorations" {
		t.Fatal(f)
	}
	var p struct {
		Items []decoration `json:"items"`
	}
	if e := json.Unmarshal(f[0].Params, &p); e != nil {
		t.Fatal(e)
	}
	return p.Items
}
func openDoc(t *testing.T, h *rpcHost, p, s string, rev uint64) {
	inject(t, h, "winc/documentOpened", map[string]any{"document": 1, "revision": rev, "path": p, "text": s})
}
func click(t *testing.T, h *rpcHost, d decoration, rev uint64) {
	inject(t, h, "winc/decorationClicked", clickParams{Document: 1, Revision: rev, Line: d.Line, ID: d.ID})
}
func terminalArgs(t *testing.T, b *bytes.Buffer) []string {
	t.Helper()
	f := frames(t, b)
	if len(f) != 1 || f[0].Method != "winc/openTerminal" {
		t.Fatal(f)
	}
	var p struct {
		Argv  []string          `json:"argv"`
		Title string            `json:"title"`
		Save  string            `json:"save"`
		Show  bool              `json:"show"`
		Cwd   map[string]string `json:"cwd"`
	}
	if e := json.Unmarshal(f[0].Params, &p); e != nil || p.Save != "all" || !p.Show || p.Cwd["path"] == "" {
		t.Fatal(p, e)
	}
	return p.Argv
}
func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
func TestRPCZeroSingleMultiAndExactClicks(t *testing.T) {
	r, p := projectFixture(t)
	var b bytes.Buffer
	h := initHost(t, &b, r)
	openDoc(t, h, p, "package demo\nclass NoMain", 1)
	if got := decorationsFrom(t, &b); len(got) != 0 {
		t.Fatal(got)
	}
	text := "package demo\nobject First extends App {}\nobject Second { def main(args: Array[String]): Unit = () }\n"
	openDoc(t, h, p, text, 2)
	marks := decorationsFrom(t, &b)
	if len(marks) != 4 || marks[0].Line != 2 || marks[1].Text != "Run + Args" || marks[2].Line != 3 || marks[0].Icon != "winc:run" || marks[1].Icon != "" {
		t.Fatal(marks)
	}
	click(t, h, marks[2], 2)
	args := terminalArgs(t, &b)
	for _, a := range []string{"--entry=demo.Second", "--line=3", "--project=sub", "--args=--name \"my rtl\"", "--utf8=false", "--source-sha256=" + sourceHash(text)} {
		if !hasArg(args, a) {
			t.Fatal(args, a)
		}
	}
	if hasArg(args, "--entry=demo.First") {
		t.Fatal(args)
	}
	openDoc(t, h, p, "object Alone extends App {}", 3)
	one := decorationsFrom(t, &b)
	if len(one) != 2 {
		t.Fatal(one)
	}
	click(t, h, marks[0], 3)
	if f := frames(t, &b); len(f) != 1 || f[0].Method != "winc/notify" {
		t.Fatal("stale click was not rejected", f)
	}
	click(t, h, one[0], 3)
	if !hasArg(terminalArgs(t, &b), "--entry=Alone") {
		t.Fatal("wrong entry")
	}
}
func TestRPCArgsCancelAndStale(t *testing.T) {
	r, p := projectFixture(t)
	var b bytes.Buffer
	h := initHost(t, &b, r)
	openDoc(t, h, p, "object Main extends App {}", 1)
	marks := decorationsFrom(t, &b)
	click(t, h, marks[1], 1)
	f := frames(t, &b)
	if len(f) != 1 || f[0].Method != "winc/showInput" {
		t.Fatal(f)
	}
	var req uint64
	json.Unmarshal(f[0].ID, &req)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"value":null}`)})
	if b.Len() != 0 {
		t.Fatal("cancel should not run")
	}
	click(t, h, marks[1], 1)
	f = frames(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"value":"--mode fast"}`)})
	if !hasArg(terminalArgs(t, &b), "--args=--mode fast") {
		t.Fatal("override not passed")
	}
	click(t, h, marks[1], 1)
	f = frames(t, &b)
	inject(t, h, "winc/documentChanged", map[string]any{"document": 1, "revision": 2, "text": "object NewMain extends App {}"})
	_ = decorationsFrom(t, &b)
	h.handle(rpcEnvelope{JSONRPC: "2.0", ID: f[0].ID, Result: json.RawMessage(`{"value":""}`)})
	if fs := frames(t, &b); len(fs) != 1 || fs[0].Method != "winc/notify" {
		t.Fatal("stale input should not run", fs)
	}
}
func TestRPCIncrementalUnicodeAndRemote(t *testing.T) {
	r, p := projectFixture(t)
	var b bytes.Buffer
	h := initHost(t, &b, r)
	openDoc(t, h, p, "//中文😀\r\nobject Before extends App {}\r\n", 1)
	_ = decorationsFrom(t, &b)
	inject(t, h, "winc/documentChanged", map[string]any{"document": 1, "revision": 2, "baseRevision": 1, "changes": []textChange{
		{Start: point{1, 3}, End: point{1, 6}, Text: "ok"},
		{Start: point{2, 8}, End: point{2, 14}, Text: "After"},
	}})
	got := decorationsFrom(t, &b)
	if len(got) != 2 || h.docs[1].text != "//ok\r\nobject After extends App {}\r\n" {
		t.Fatal(h.docs[1].text, got)
	}
	click(t, h, got[0], 2)
	if !hasArg(terminalArgs(t, &b), "--entry=After") {
		t.Fatal("incorrect incremental entry")
	}
	inject(t, h, "winc/documentChanged", map[string]any{"document": 1, "revision": 3, "baseRevision": 0, "changes": []textChange{}})
	if len(decorationsFrom(t, &b)) != 0 {
		t.Fatal("bad revision kept decorations")
	}
	inject(t, h, "winc/documentOpened", map[string]any{"document": 2, "revision": 1, "path": nil, "remote": map[string]string{"host": "ssh", "path": "/code/Main.scala"}, "text": "object Nope extends App {}"})
	if len(decorationsFrom(t, &b)) != 0 {
		t.Fatal("remote decorated")
	}
	openDoc(t, h, filepath.Join(filepath.Dir(r), "Outside.scala"), "object Nope extends App {}", 1)
	if len(decorationsFrom(t, &b)) != 0 {
		t.Fatal("outside project decorated")
	}
}
func TestExactEntryRevalidatesSavedContent(t *testing.T) {
	text := "package demo\nobject Gen extends App {}\n"
	e, err := exactEntry("\ufeff"+strings.ReplaceAll(text, "\n", "\r\n"), "demo.Gen", sourceHash(text), 2)
	if err != nil || e.Class != "demo.Gen" {
		t.Fatal(e, err)
	}
	for _, v := range []struct {
		source, class, digest string
		line                  int
	}{
		{text + "// later", "demo.Gen", sourceHash(text), 2},
		{text, "demo.Other", sourceHash(text), 2},
		{text, "demo.Gen", sourceHash(text), 3},
		{text, "demo.Gen;evil", sourceHash(text), 2},
	} {
		if _, err := exactEntry(v.source, v.class, v.digest, v.line); err == nil {
			t.Fatal("unsafe exact entry accepted", v)
		}
	}
}
func TestRPCFraming(t *testing.T) {
	var input, output bytes.Buffer
	r, p := projectFixture(t)
	for _, v := range []map[string]any{
		{"jsonrpc": "2.0", "method": "winc/initialize", "params": map[string]any{"workspace": map[string]string{"path": r}}},
		{"jsonrpc": "2.0", "method": "winc/documentOpened", "params": map[string]any{"document": 1, "revision": 1, "path": p, "text": "//中文\nobject Hello extends App {}"}},
	} {
		b, _ := json.Marshal(v)
		fmt.Fprintf(&input, "Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	if e := serveRPC(&input, &output); e != nil {
		t.Fatal(e)
	}
	if got := decorationsFrom(t, &output); len(got) != 2 || got[0].Line != 2 {
		t.Fatal(got)
	}
}
