package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobRuleMatching(t *testing.T) {
	cases := []struct {
		pattern, file string
		fold, want    bool
	}{
		{"*.test.js", "src/thing.test.js", false, true},
		{"./*.py", "src/main.py", false, false},
		{"./*.py", "main.py", false, true},
		{"src/**/main.scala", "src/main.scala", false, true},
		{"src/**/main.scala", "src/a/b/main.scala", false, true},
		{"src/**/main.scala", "other/src/main.scala", false, false},
		{"src\\**\\Main.scala", "src/a/Main.scala", false, true},
		{"Makefile", "nested/Makefile", false, true},
		{"*.SCALA", "a.scala", true, true},
		{"*.SCALA", "a.scala", false, false},
		{"src/*/x", "src/a/b/x", false, false},
		{"src/**/**/**/x", "src/a/b/x", false, true},
	}
	for _, c := range cases {
		p, relative, e := normalizeGlob(c.pattern)
		if e != nil {
			t.Fatal(c.pattern, e)
		}
		got := matchRule(fileRule{Pattern: p, Relative: relative}, c.file, c.fold)
		if got != c.want {
			t.Fatalf("%q %q => %v", p, c.file, got)
		}
	}
	for _, g := range []string{"", "/etc/*", "C:/file", "../*", "src/../*.py", "a//b", "src/**x", "foo[", "a\n", "./", "src/./file", strings.Repeat("x", 257)} {
		if _, _, e := normalizeGlob(g); e == nil {
			t.Fatalf("accepted unsafe/invalid glob %q", g)
		}
	}
}
func TestOrderedFileRuleResolution(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "build.sbt"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	s := decodeSettings(nil)
	s.ScalaProfile = "auto" // Explicit historical Auto routing.
	s.NamedTemplates = `{"Probe":{"steps":[["echo","ok"]]}}`
	s.CustomExecutors = `{"py":[["python","old"]]}`
	s.FileRules = `[{"glob":"*.scala","template":"named:Missing"},{"glob":"src/**/special.scala","template":"named:Probe"},{"glob":"*.py","template":"javascript"},{"glob":"special.py","template":"java"},{"glob":"../*","template":"java"}]`
	cases := []struct{ path, profile, reason string }{
		{"other.scala", "scala-sbt", "build.sbt"},
		{"src/special.scala", "named:Probe", "rule #2"},
		{"src/a/special.scala", "named:Probe", "rule #2"},
		{"special.py", "javascript", "rule #3"},
		{"other.js", "javascript", "built-in extension"},
	}
	for _, c := range cases {
		f := filepath.Join(root, filepath.FromSlash(c.path))
		id, why, e := s.resolveProfileReason(root, f, "")
		if e != nil || id != c.profile || !strings.Contains(why, c.reason) {
			t.Fatalf("%s %s %s %v", f, id, why, e)
		}
	}
	id, why, e := s.resolveProfileReason(root, filepath.Join(root, "special.py"), "python")
	if e != nil || id != "python" || !strings.Contains(why, "Explicit") {
		t.Fatalf("%s %s %v", id, why, e)
	}
	if _, ok := s.fileRoute(root, filepath.Join(root, "..", "special.py")); ok {
		t.Fatal("escaped workspace matched")
	}
	if _, ok := s.fileRoute(root, root); ok {
		t.Fatal("directory root matched")
	}
	s.DefaultProfile = "python"
	id, _, e = s.resolveProfileReason(root, filepath.Join(root, "special.py"), "")
	if e != nil || id != "python" {
		t.Fatal(id, e)
	}
	s.DefaultProfile = "auto"
	s.FileRules = "{invalid"
	id, _, e = s.resolveProfileReason(root, filepath.Join(root, "other.scala"), "")
	if e != nil || id != "scala-sbt" {
		t.Fatal(id, e)
	}
	id, _, e = s.resolveProfileReason(root, filepath.Join(root, "special.py"), "")
	if e != nil || id != "custom" {
		t.Fatal(id, e)
	}
}
