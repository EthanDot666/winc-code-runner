package main

import (
	"strings"
	"testing"
)

func TestLanguageOverridesAndNamed(t *testing.T) {
	s := decodeSettings(nil)
	s.CCompiler = "clang"
	s.LanguageOverrides = `{"python":{"tool":"python-custom","args":"","cwd":"project"},"c":{"tool":"my-cc"}}`
	p, v, e := s.configuredPlan("python", "a.py", false)
	if e != nil || p[0][0] != "python-custom" || v.Args == nil || *v.Args != "" || v.Cwd != "project" {
		t.Fatalf("%v %v %v", p, v, e)
	}
	p, _, e = s.configuredPlan("c", "a.c", false)
	if e != nil || p[0][0] != "my-cc" || len(p) != 2 {
		t.Fatalf("%v %v", p, e)
	}
	s.NamedTemplates = `{"Z":{"steps":[["echo","value"]]},"A":{"steps":[["echo","first"]]}}`
	choices, e := s.templateChoices()
	if e != nil || choices[len(choices)-2].ID != "named:A" {
		t.Fatalf("%v %v", choices, e)
	}
	p, _, e = s.configuredPlan("named:Z", "x", false)
	if e != nil || p[0][1] != "value" {
		t.Fatalf("%v %v", p, e)
	}
}
func TestTemplateValidationAndPreviewLength(t *testing.T) {
	for _, v := range []string{`null`, `{"scala-sbt":{"tool":"echo"}}`, `{"python":{"tool":"${file}"}}`} {
		if _, e := readOverrides(v); e == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	for _, v := range []string{`null`, `{"x":{"steps":[]}}`, `{"x":{"steps":[[""]]}}`} {
		if _, e := readNamed(v); e == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	rows := previewRows("test", strings.Repeat("中", 201))
	if len(rows) != 3 || len([]rune(rows[0]["detail"])) != 100 || rows[2]["detail"] != "中" {
		t.Fatalf("%v", rows)
	}
}
