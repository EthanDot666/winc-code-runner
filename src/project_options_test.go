package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestProjectOptionPrecedence(t *testing.T) {
	s := decodeSettings(nil)
	s.ProjectToolArgs = "global-flags"
	s.ProjectArgs = "global-args"
	s.ProjectOverrides = `{"go":{"flags":"-race","tasks":{"run":{"args":"\"main argument\""},"build":{"args":"-tags debug"},"test":{"oops":1}}},"maven":{"flags":"-q","tasks":{"test":{"args":"-Dprobe=base"}}},"maven-wrapper":{"flags":"-B"}}`
	for _, v := range []struct{ tool, task, flags, args string }{
		{"go", "run", "-race", `"main argument"`},
		{"go", "build", "-race -tags debug", ""},
		{"maven-wrapper", "test", "-B", "-Dprobe=base"},
		{"maven", "test", "-q", "-Dprobe=base"},
		{"sbt", "compile", "", ""},
	} {
		got, e := s.projectOptions(projectCommand{Tool: v.tool, Task: v.task})
		if e != nil || got.Flags != v.flags || got.Args != v.args {
			t.Fatalf("%v => %v %v", v, got, e)
		}
	}
	if _, e := s.projectOptions(projectCommand{Tool: "go", Task: "test"}); e == nil {
		t.Fatal("malformed task silently accepted")
	}
	if len(s.projectConfigRows()) != 1 {
		t.Fatal(s.projectConfigRows())
	}
	s.ProjectOverrides = `{"sbt":{"flags":"-foo"}}`
	if _, e := s.projectOptions(projectCommand{Tool: "sbt", Task: "compile"}); e == nil {
		t.Fatal("unsupported sbt flags")
	}
}
func TestProjectArgvOrdering(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	for _, m := range []string{"go.mod", "Cargo.toml", "package.json", "pom.xml", "build.gradle", "Makefile", "build.sbt"} {
		body := ""
		if m == "package.json" {
			body = `{"scripts":{"probe":"echo probe"}}`
		}
		writeFixture(t, filepath.Join(root, m), body)
	}
	// Only check argv construction. These fixture executables are never run.
	for _, name := range []string{"go", "cargo", "npm", "mvn", "gradle", "make", "sbt"} {
		fn := name
		if runtime.GOOS == "windows" {
			fn += ".exe"
		}
		p := filepath.Join(bin, fn)
		writeFixture(t, p, "test fixture, not executed")
		if e := os.Chmod(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("PATH", bin)
	for _, v := range []struct {
		tool, task        string
		flags, tail, want []string
	}{
		{"go", "run", []string{"-race"}, []string{"main arg"}, []string{"run", "-race", ".", "main arg"}},
		{"go", "test", []string{"-run", "TestX"}, []string{"-args", "custom"}, []string{"test", "-run", "TestX", "./...", "-args", "custom"}},
		{"go", "build", []string{"-race"}, []string{"-tags", "x"}, []string{"build", "-race", "-tags", "x", "./..."}},
		{"cargo", "run", []string{"--release"}, []string{"--", "main arg"}, []string{"run", "--release", "--", "main arg"}},
		{"npm", "probe", []string{"--silent"}, []string{"--", "main arg"}, []string{"--silent", "run", "probe", "--", "main arg"}},
		{"maven", "test", []string{"-q"}, []string{"-Dprobe=1"}, []string{"-q", "test", "-Dprobe=1"}},
		{"gradle", "run", []string{"--offline"}, []string{"--args=main arg"}, []string{"--offline", "run", "--args=main arg"}},
		{"make", "show", []string{"-s"}, []string{"NAME=value"}, []string{"-s", "show", "NAME=value"}},
		{"sbt", "test", nil, nil, []string{"test"}},
	} {
		plan, e := projectPlanWithFlags(root, root, v.tool, v.task, v.flags, v.tail)
		if e != nil || !reflect.DeepEqual(plan[1:], v.want) {
			t.Fatalf("%v => %v %v", v, plan, e)
		}
	}
	if _, e := projectPlanWithFlags(root, root, "sbt", "compile", []string{"-x"}, nil); e == nil {
		t.Fatal("sbt flags accepted")
	}
	if _, e := projectPlanWithFlags(root, root, "go", "test", []string{"-args", "x"}, nil); e == nil {
		t.Fatal("Go -args moved ahead of package")
	}
}
