package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSbtProjectRules(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "build.sbt"), "not evaluated")
	file := filepath.Join(root, "modules", "core space", "src", "test", "scala", "Main.scala")
	if e := os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		t.Fatal(e)
	}
	writeFixture(t, file, "object Main extends App")
	settings := runSettings{ProjectID: "fallback", SbtProjectRules: `[{"glob":"modules/core space/src/test/**","projectId":"coreTests","scope":"auto"},{"glob":"modules/**","projectId":"core","scope":"Compile"}]`}
	r, e := settings.sbtRoute(root, file)
	if e != nil || r.ProjectID != "coreTests" || r.Scope != "Test" || r.Root != root || !strings.Contains(r.Reason, "#1") {
		t.Fatal(r, e)
	}
	task, e := taskForScope(r.Root, file, r.ProjectID, r.Scope)
	if e != nil || task != "coreTests / Test / runMain" {
		t.Fatal(task, e)
	}
	command, e := r.projectTask("compile")
	if e != nil || command != "coreTests / Test / compile" {
		t.Fatal(command, e)
	}
	command, e = r.projectTask("test")
	if e != nil || command != "coreTests / Test / test" {
		t.Fatal(command, e)
	}
	other := filepath.Join(root, "Main.scala")
	writeFixture(t, other, "")
	r, e = settings.sbtRoute(root, other)
	if e != nil || r.ProjectID != "fallback" || r.Scope != "Compile" {
		t.Fatal(r, e)
	}
	settings.SbtProjectRules = `[{"glob":"**","projectId":"","scope":"Test"}]`
	r, e = settings.sbtRoute(root, other)
	if e != nil || r.ProjectID != "" || r.Scope != "Test" {
		t.Fatal(r, e)
	}
	for _, raw := range []string{`[{"glob":"modules/**","projectId":"core;evil"}]`, `[{"glob":"../outside","projectId":"core"}]`, `[{"glob":"**","scope":"Test"}]`, `[{"glob":"**","projectId":"core","scope":"Runtime"}]`, `{"glob":"**"}`} {
		settings.SbtProjectRules = raw
		if _, e := settings.sbtRoute(root, file); e == nil {
			t.Fatalf("invalid mapping fell back: %s", raw)
		}
	}
}
func TestSbtNestedBuildAndScope(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "build.sbt"), "")
	nested := filepath.Join(root, "nested")
	if e := os.MkdirAll(nested, 0700); e != nil {
		t.Fatal(e)
	}
	writeFixture(t, filepath.Join(nested, "build.sbt"), "")
	file := filepath.Join(nested, "Main.scala")
	writeFixture(t, file, "")
	s := runSettings{SbtProjectRules: `[{"glob":"nested/**","projectId":"inside","scope":"Test"}]`}
	r, e := s.sbtRoute(root, file)
	if e != nil || r.Root != nested || r.ProjectID != "inside" || r.Scope != "Test" {
		t.Fatal(r, e)
	}
	r, e = s.sbtRoute(root, root)
	if e != nil || r.Root != root || r.ProjectID != "" {
		t.Fatal(r, e)
	}
	outside := t.TempDir()
	writeFixture(t, filepath.Join(outside, "build.sbt"), "")
	writeFixture(t, filepath.Join(outside, "Main.scala"), "")
	if e := os.Symlink(outside, filepath.Join(root, "escape")); e == nil {
		if _, e := s.sbtRoute(root, filepath.Join(root, "escape", "Main.scala")); e == nil {
			t.Fatal("outside symlink accepted")
		}
		bad := filepath.Join(root, "bad-marker")
		if e := os.Mkdir(bad, 0700); e != nil {
			t.Fatal(e)
		}
		writeFixture(t, filepath.Join(bad, "Main.scala"), "")
		if e := os.Symlink(filepath.Join(outside, "build.sbt"), filepath.Join(bad, "build.sbt")); e == nil {
			if _, e := s.sbtRoute(root, filepath.Join(bad, "Main.scala")); e == nil {
				t.Fatal("unsafe nested build fell back to parent")
			}
			if _, e := s.resolveProfile(root, filepath.Join(bad, "Main.scala"), "auto"); e == nil {
				t.Fatal("unsafe sbt marker fell back automatically")
			}
		}
	}
}
