package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestToolArgsPlacement(t *testing.T) {
	cases := []struct {
		id            string
		before, after string
	}{
		{"c", "-std=c17", "${file}"}, {"cpp", "-std=c++17", "${file}"},
		{"python", "-u", "${file}"}, {"javascript", "node", "${file}"},
		{"typescript", "tsx", "${file}"}, {"java", "java", "${file}"},
		{"go", "run", "${file}"}, {"scala-cli", "run", "${file}"},
		{"rust", "rustc", "${file}"}, {"powershell", "-NoProfile", "-File"},
	}
	for _, c := range cases {
		s := decodeSettings(nil)
		s.LanguageOverrides = `{"` + c.id + `":{"toolArgs":["one token","&literal"]}}`
		p, _, e := s.configuredPlan(c.id, "sample", false)
		if e != nil {
			t.Fatal(c.id, e)
		}
		idx := -1
		for i, a := range p[0] {
			if a == "one token" {
				idx = i
				break
			}
		}
		if idx < 1 || idx+2 >= len(p[0]) || !reflect.DeepEqual(p[0][idx-1:idx+3], []string{c.before, "one token", "&literal", c.after}) {
			t.Fatalf("%s %v", c.id, p)
		}
		if len(p) > 1 && !reflect.DeepEqual(p[1], []string{"${output}", "${args}"}) {
			t.Fatalf("%s main args leaked into compile step %v", c.id, p)
		}
	}
}
func TestToolArgsValidation(t *testing.T) {
	for _, v := range [][]string{{"${args}"}, {"bad\narg"}, {"${wrong}"}, {strings.Repeat("a", 4097)}, make([]string, 65)} {
		if e := validateToolArgs(v); e == nil {
			t.Fatalf("accepted invalid tool args")
		}
	}
	if e := validateToolArgs([]string{"-I${workspace}/include path", "-DNAME=a b", "&literal"}); e != nil {
		t.Fatal(e)
	}
	s := decodeSettings(nil)
	s.LanguageOverrides = `{"scala-sbt":{"toolArgs":["foo"]}}`
	if _, e := readOverrides(s.LanguageOverrides); e == nil {
		t.Fatal("sbt override accepted")
	}
}
