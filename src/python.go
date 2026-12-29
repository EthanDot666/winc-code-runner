package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var errPythonMissing = errors.New("no usable Python interpreter visible to Code Runner")

// Look only at explicit inherited activation prefixes and absolute PATH dirs.
// Do not enumerate installations, execute a probe, start a shell, or change PATH.
// Freeze the selected absolute path in the plan so preview, selection and rerun
// cannot silently use a different interpreter in a terminal child.
func pythonTool() (string, error) {
	return findPython(os.Getenv)
}

func findPython(getenv func(string) string) (string, error) {
	windows := runtime.GOOS == "windows"
	direct := []string{"python3", "python"}
	if windows {
		direct = []string{"python.exe", "python3.exe"}
	}
	seen := map[string]bool{}
	skippedAlias := false
	check := func(candidate string) string {
		if !filepath.IsAbs(candidate) {
			return ""
		}
		candidate = filepath.Clean(candidate)
		key := candidate
		if windows {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return ""
		}
		seen[key] = true
		stat, err := os.Stat(candidate)
		if err != nil || stat.IsDir() {
			return ""
		}
		if windows && (!stat.Mode().IsRegular() || stat.Size() == 0) {
			if !installedPythonAlias(candidate) {
				skippedAlias = true
				return ""
			}
		} else if !stat.Mode().IsRegular() || stat.Size() == 0 {
			return ""
		}
		if p, err := exec.LookPath(candidate); err == nil && filepath.IsAbs(p) {
			return p
		}
		return ""
	}
	// A nested activated virtualenv takes precedence over its conda base.
	for _, key := range []string{"VIRTUAL_ENV", "CONDA_PREFIX"} {
		prefix := getenv(key)
		if !filepath.IsAbs(prefix) {
			continue
		}
		dir := filepath.Join(prefix, "bin")
		if windows {
			dir = prefix
			if key == "VIRTUAL_ENV" {
				dir = filepath.Join(prefix, "Scripts")
			}
		}
		for _, name := range direct {
			if p := check(filepath.Join(dir, name)); p != "" {
				return p, nil
			}
		}
	}
	dirs := filepath.SplitList(getenv("PATH"))
	// Prefer actual interpreters, in PATH directory order, over py launchers.
	// Absolute paths avoid current-directory executable lookup (Go ErrDot).
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, name := range direct {
			if p := check(filepath.Join(dir, name)); p != "" {
				return p, nil
			}
		}
	}
	if windows {
		for _, dir := range dirs {
			if !filepath.IsAbs(dir) {
				continue
			}
			if p := check(filepath.Join(dir, "py.exe")); p != "" {
				return p, nil
			}
		}
	}
	hint := "Activate the intended environment before starting a fresh Winc instance, or set Advanced → Language overrides JSON: {\"python\":{\"tool\":\"absolute path to python executable\"}}. Use python -c \"import sys; print(sys.executable)\" in your intended shell to find it."
	if skippedAlias {
		hint = "Unverified Windows app aliases/empty launchers were skipped. " + hint
	}
	return "", fmt.Errorf("%w. %s", errPythonMissing, hint)
}
