package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestProgramArgs(t *testing.T) {
	raw := `--xlen 64 --reset-vector 0x80000000 --with-mul --target-directory "D:\work files\gen"`
	a, err := parseProgramArgs(raw)
	want := []string{"--xlen", "64", "--reset-vector", "0x80000000", "--with-mul", "--target-directory", `D:\work files\gen`}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Fatal(a, err)
	}
	task := composeRunMain("Compile / runMain", "demo.Main", a)
	if task != `Compile / runMain demo.Main --xlen 64 --reset-vector 0x80000000 --with-mul --target-directory "D:\work files\gen"` {
		t.Fatal(task)
	}
	a, err = parseProgramArgs("")
	if err != nil || len(a) != 0 {
		t.Fatal(a, err)
	}
	if composeRunMain("Compile / runMain", "demo.Main", a) != "Compile / runMain demo.Main" {
		t.Fatal("unexpected default args")
	}
	for _, bad := range []string{`--xlen 64;clean`, `--xlen "64`, `a&whoami`, `--path %TEMP%`, `a|b`, "a\nb"} {
		if _, err := parseProgramArgs(bad); err == nil {
			t.Fatalf("accepted unsafe or invalid input %q", bad)
		}
	}
}
func TestUTF8Env(t *testing.T) {
	v := utf8Environment([]string{"PATH=test", "JAVA_TOOL_OPTIONS=-Xmx1g", "OTHER=keep"})
	if len(v) != 3 || v[0] != "PATH=test" || v[1] != "OTHER=keep" || !strings.Contains(v[2], "JAVA_TOOL_OPTIONS=-Xmx1g -Dfile.encoding=UTF-8") || !strings.Contains(v[2], "-Dsun.stdout.encoding=UTF-8") {
		t.Fatal(v)
	}
}

func TestPythonUTF8EnvironmentScoped(t *testing.T) {
	before := []string{"PATH=existing", "PYTHONUTF8=0", "pythonioencoding=cp1252", "OTHER=value"}
	got := pythonUTF8Environment(before)
	want := []string{"PATH=existing", "OTHER=value", "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatal(got)
	}
	if before[1] != "PYTHONUTF8=0" || before[2] != "pythonioencoding=cp1252" {
		t.Fatal("input mutated")
	}
	for _, name := range []string{"python", "Python.EXE", "python3.exe", "python3.12.exe", "python3.13t.exe", "py.exe"} {
		if !pythonLauncher(name) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"node.exe", "java.exe", "python-wrapper.exe", "pythonw.exe", "python...exe"} {
		if pythonLauncher(name) {
			t.Fatal(name)
		}
	}
}
