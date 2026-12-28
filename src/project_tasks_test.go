package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNamedProjectPlan(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "space 中文")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	task := namedProjectTask{Directory: "space 中文", Steps: [][]string{{"native", "--root=${workspace}", "${cwd}", "${args}"}}}
	raw, _ := json.Marshal(task)
	v, e := parseNamedProject("Build", raw)
	if e != nil {
		t.Fatal(e)
	}
	cwd, steps, e := namedProjectPlan(root, v, `"space arg" "" "&literal"`)
	if e != nil || cwd != dir || !reflect.DeepEqual(steps[0].Argv, []string{"native", "--root=" + root, dir, "space arg", "", "&literal"}) {
		t.Fatalf("%q %+v %v", cwd, steps, e)
	}
	for _, path := range []string{"../outside", "/absolute", "\\absolute", "X:relative", "dir/../else", "dir//bad", "./dir", "C:\\folder"} {
		if _, e := taskRelativeDirectory(path); e == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	for _, token := range []string{"${file}", "${output}", "x${args}"} {
		task.Steps = [][]string{{"native", token}}
		raw, _ := json.Marshal(task)
		if _, e := parseNamedProject("Build", raw); e == nil {
			t.Fatalf("accepted %q", token)
		}
	}
	task.Steps = [][]string{{"native"}}
	if _, _, e := namedProjectPlan(root, task, "ignored"); e == nil {
		t.Fatal("unconsumed args accepted")
	}
}
func TestNamedProjectScope(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if e := os.Symlink(outside, filepath.Join(root, "escape")); e != nil {
		t.Skip("symlink unavailable: " + e.Error())
	}
	if _, e := taskDirectory(root, "escape"); e == nil {
		t.Fatal("escaping symlink accepted")
	}
}
func TestNamedProjectSiblingIsolation(t *testing.T) {
	root := t.TempDir()
	s := runSettings{NamedProjectTasks: `{"Bad":{"steps":[["x","${file}"]]},"Good":{"steps":[["x"]]}}`}
	v := s.namedProjectCandidates(root)
	if len(v) != 2 || v[0].Tool != "named-project-error" || v[1].Tool != namedProjectTool {
		t.Fatal(v)
	}
}
