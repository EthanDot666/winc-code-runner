package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPythonDiscoveryOrderedAndInherited(t *testing.T) {
	root := t.TempDir()
	windows := runtime.GOOS == "windows"
	name, alt, venvDir, condaDir := "python3", "python", "bin", "bin"
	if windows {
		name, alt, venvDir, condaDir = "python.exe", "python3.exe", "Scripts", ""
	}
	put := func(dir, name, content string) string {
		t.Helper()
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		p := filepath.Join(dir, name)
		if e := os.WriteFile(p, []byte(content), 0700); e != nil {
			t.Fatal(e)
		}
		return p
	}
	aliasDir := filepath.Join(root, "Microsoft", "WindowsApps")
	put(aliasDir, name, "")
	put(aliasDir, alt, "")
	first := filepath.Join(root, "first with space")
	second := filepath.Join(root, "second")
	pa := put(first, alt, "not executed")
	pb := put(second, name, "not executed")
	venv := filepath.Join(root, "virtual")
	conda := filepath.Join(root, "conda")
	pv := put(filepath.Join(venv, venvDir), name, "not executed")
	pc := put(filepath.Join(conda, condaDir), name, "not executed")
	path := strings.Join([]string{aliasDir, first, second}, string(os.PathListSeparator))
	env := map[string]string{"PATH": path}
	get := func(k string) string { return env[k] }
	expect := func(want string) {
		t.Helper()
		p, e := findPython(get)
		if e != nil || p != want {
			t.Fatalf("wanted %q got %q %v", want, p, e)
		}
	}
	expect(pa)
	env["PATH"] = strings.Join([]string{second, first, aliasDir}, string(os.PathListSeparator))
	expect(pb)
	env["CONDA_PREFIX"] = conda
	expect(pc)
	env["VIRTUAL_ENV"] = venv
	expect(pv)
	env["VIRTUAL_ENV"] = filepath.Join(root, "missing")
	expect(pc)
	delete(env, "CONDA_PREFIX")
	env["PATH"] = aliasDir
	if _, e := findPython(get); !errors.Is(e, errPythonMissing) {
		t.Fatalf("empty alias accepted: %v", e)
	}
	env["PATH"] = ""
	if _, e := findPython(get); !errors.Is(e, errPythonMissing) {
		t.Fatalf("missing accepted: %v", e)
	}
	if windows {
		py := put(first, "py.exe", "not executed")
		env["PATH"] = first
		if e := os.Remove(pa); e != nil {
			t.Fatal(e)
		}
		expect(py)
	}
}
func TestPythonExplicitOverrideDoesNotRequireDiscovery(t *testing.T) {
	t.Setenv("PATH", "")
	t.Setenv("CONDA_PREFIX", "")
	t.Setenv("VIRTUAL_ENV", "")
	s := decodeSettings(nil)
	p, _, e := s.configuredPlan("python", "test.py", false)
	if len(p) != 0 || !errors.Is(e, errPythonMissing) {
		t.Fatal(p, e)
	}
	s.LanguageOverrides = `{"python":{"tool":"my-python","toolArgs":["-X","dev"]}}`
	for _, selection := range []bool{false, true} {
		p, _, e = s.configuredPlan("python", "test.py", selection)
		if e != nil || p[0][0] != "my-python" || p[0][2] != "-X" {
			t.Fatal(p, e)
		}
	}
}
