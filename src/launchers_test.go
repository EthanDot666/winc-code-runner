package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExplicitLauncherValidation(t *testing.T) {
	root := t.TempDir()
	name := "launcher"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(root, name)
	if e := os.WriteFile(path, []byte("fixture"), 0700); e != nil {
		t.Fatal(e)
	}
	cfg := launcherConfig{SbtExecutable: path}
	if got, e := cfg.executable("", "", "sbt"); e != nil || got != path {
		t.Fatalf("%q %v", got, e)
	}
	cfg.SbtExecutable = filepath.Join(root, "missing")
	if _, e := cfg.executable("", "", "sbt"); e == nil {
		t.Fatal("missing explicit override fell back to PATH")
	}
	cfg.SbtExecutable = "relative"
	if _, e := cfg.executable("", "", "sbt"); e == nil {
		t.Fatal("relative override accepted")
	}
	cfg.SbtExecutable = path
	cfg.SbtJavaHome = root
	if _, e := cfg.executable("", "", "sbt"); e == nil {
		t.Fatal("JRE/missing JDK accepted")
	}
	if _, e := executableFile(root, "go"); e == nil {
		t.Fatal("directory accepted")
	}
}
func TestSbtChildEnvDoesNotMutate(t *testing.T) {
	input := []string{"JAVA_HOME=old", "PATH=unchanged", "UNRELATED=preserve", "JAVA_TOOL_OPTIONS=-Xms64m"}
	result := sbtChildEnvironment(input, "new with space", true)
	joined := strings.Join(result, "\n")
	if !strings.Contains(joined, "JAVA_HOME=new with space") || strings.Contains(joined, "JAVA_HOME=old") || !strings.Contains(joined, "PATH=unchanged") || !strings.Contains(joined, "UNRELATED=preserve") || input[0] != "JAVA_HOME=old" {
		t.Fatal(result, input)
	}
	if runtime.GOOS == "windows" && !strings.Contains(joined, "-Dfile.encoding=UTF-8") {
		t.Fatal(result)
	}
}
