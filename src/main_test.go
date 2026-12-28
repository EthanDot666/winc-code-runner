package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChoice(t *testing.T) {
	a := []Entry{{2, "a.Gen"}, {4, "a.Sim"}}
	shouldNot := func([]Entry) (int, bool) { t.Fatal("single main opened chooser"); return 0, false }
	v, ok := chooseEntry(a[:1], shouldNot)
	if !ok || v.Class != "a.Gen" {
		t.Fatal(v, ok)
	}
	v, ok = chooseEntry(a, func(es []Entry) (int, bool) { return 1, true })
	if !ok || v.Class != "a.Sim" {
		t.Fatal(v, ok)
	}
	_, ok = chooseEntry(a, func(es []Entry) (int, bool) { return 0, false })
	if ok {
		t.Fatal("cancel ran")
	}
	_, ok = chooseEntry(nil, shouldNot)
	if ok {
		t.Fatal("zero ran")
	}
	var b bytes.Buffer
	i, ok := chooseTerminal(a, strings.NewReader("2\n"), &b)
	if i != 1 || !ok || !strings.Contains(b.String(), "a.Sim") {
		t.Fatal(i, ok, b.String())
	}
}
func TestTask(t *testing.T) {
	r := t.TempDir()
	os.WriteFile(filepath.Join(r, "build.sbt"), nil, 0600)
	src := filepath.Join(r, "src", "main", "scala", "Main.scala")
	task, err := taskFor(r, src, "")
	if err != nil || task != "Compile / runMain" {
		t.Fatal(task, err)
	}
	task, err = taskFor(r, filepath.Join(r, "src", "test", "scala", "Main.scala"), "sub")
	if err != nil || task != "sub / Test / runMain" {
		t.Fatal(task, err)
	}
	if _, err = taskFor(r, filepath.Join(r, "..", "Main.scala"), ""); err == nil {
		t.Fatal("escaped root")
	}
	if _, err = taskFor(r, src, "x;other"); err == nil {
		t.Fatal("unsafe project")
	}
}
