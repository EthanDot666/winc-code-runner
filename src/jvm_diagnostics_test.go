package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJVMCompilerFormats(t *testing.T) {
	root := t.TempDir()
	scala := filepath.Join(root, "空间 space", "Broken.scala")
	java := filepath.Join(root, "空间 space", "Broken.java")
	writeFixture(t, scala, "object Broken {\n  val n: Int = \"wrong\"\n  val x = missingName\nmissing\n  val 中文 = missing\n}\n")
	writeFixture(t, java, "class Broken {\n  int n = missingName;\n  String x = 5;\n}\n")
	r := diagnosticRun(root, "java")
	out := fmt.Sprintf("%s:2: error: cannot find symbol\r\n  int n = missingName;\r\n          ^\r\n  symbol:   variable missingName\r\n  location: class Broken\r\n%s:3: error: incompatible types: int cannot be converted to String\r\n  String x = 5;\r\n             ^\r\n2 errors\r\n", java, java)
	d := parseRunDiagnostics(r, out)
	if len(d) != 2 || d[0].Column != 11 || d[1].Column != 14 || !strings.Contains(d[0].Message, "symbol: variable missingName") || strings.Contains(d[0].Message, "int n =") {
		t.Fatal(d)
	}
	// Scala raw 2.13.18 header/caret and multi-line found/required.
	r = diagnosticRun(root, "scala-cli")
	out = fmt.Sprintf("%s:2: error: type mismatch;\n found   : String(\"wrong\")\n required: Int\n  val n: Int = \"wrong\"\n               ^\n%s:3: error: not found: value missingName\n  val x = missingName\n          ^\n2 errors\n", scala, scala)
	d = parseRunDiagnostics(r, out)
	if len(d) != 2 || d[0].Column != 16 || d[1].Column != 11 || !strings.Contains(d[0].Message, "required: Int") {
		t.Fatal(d)
	}
	// Actual Zinc/sbt 1.12 has one-based coordinates already.
	r.Argv = []string{"helper", "--mode=run", "--file", scala, "--root", root}
	out = fmt.Sprintf("[error] %s:2:16: type mismatch;\r\n[error]  found   : String(\"wrong\")\r\n[error]  required: Int\r\n[error]   val n: Int = \"wrong\"\r\n[error]                ^\r\n[warn] %s:3:11: warning message\r\n[error] two errors found\r\n", scala, scala)
	d = parseRunDiagnostics(r, out)
	if len(d) != 2 || d[0].Column != 16 || d[1].Severity != "warning" || !strings.Contains(d[0].Message, "found: String") {
		t.Fatal(d)
	}
	// Scala 3 dotc heads report zero-based columns, including column 0.
	out = fmt.Sprintf("\x1b[31m[error] -- [E007] Type Mismatch Error: %s:2:15 ---\x1b[0m\r\n[error] 2 |  val n: Int = \"wrong\"\r\n[error]   |               ^^^^^^^\r\n[error]   |               Found:    (\"wrong\" : String)\r\n[error]   |               Required: Int\r\n[error] -- [E006] Not Found Error: %s:4:0 \r\n[error] 4 |missing\r\n[error]   |^^^^^^^\r\n[error]   |Not found: missing\r\n[error] -- Error: %s:5:10 \r\n[error]   |Not found: missing\r\n[error] 3 errors found\r\n", scala, scala, scala)
	d = parseRunDiagnostics(r, out)
	if len(d) != 3 || d[0].Column != 16 || d[0].Code != "E007" || d[1].Column != 1 || d[1].Code != "E006" || d[2].Column != 1 || !strings.Contains(d[0].Message, "required: Int") || strings.Contains(d[0].Message, "val n") {
		t.Fatal(d)
	}
	// Maven compiler plugin bracket location and repeated headers.
	r.Argv = []string{"helper", "--mode=project", "--profile=maven", "--cwd", root}
	out = fmt.Sprintf("[ERROR] %s:[2,11] cannot find symbol\n[ERROR]   symbol: variable missingName\n[ERROR]   location: class Broken\n[ERROR] %s:[2,11] cannot find symbol\n[ERROR] Failed to execute goal\n", java, java)
	d = parseRunDiagnostics(r, out)
	if len(d) != 1 || d[0].Column != 11 || !strings.Contains(d[0].Message, "symbol: variable missingName") {
		t.Fatal(d)
	}
}
func TestJVMRejectRuntimeOutsideStaleAndLimit(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	inside := filepath.Join(root, "Good.scala")
	other := filepath.Join(outside, "Other.scala")
	writeFixture(t, inside, strings.Repeat("value\n", 200))
	writeFixture(t, other, "bad\n")
	r := diagnosticRun(root, "scala-cli")
	if e := os.Symlink(other, filepath.Join(root, "Link.scala")); e != nil {
		t.Log("symlink unavailable; outside absolute path still checked")
	}
	noise := fmt.Sprintf("Exception in thread main\n    at Good.scala:1\n%s:1:1: not a compiler diagnostic\n[info] %s:1:1: information not error\n[error] %s:1:1: outside\n[error] %s:1:1: outside via link\n[error] %s:9999:1: nonexistent source line\n", inside, inside, other, filepath.Join(root, "Link.scala"), inside)
	if d := parseRunDiagnostics(r, noise); len(d) != 0 {
		t.Fatal(d)
	}
	tail := strings.Repeat("partial output text \n", 10000)
	for i := 1; i <= 130; i++ {
		tail += fmt.Sprintf("[error] %s:%d:1: error %d\n", inside, i, i)
	}
	d := parseRunDiagnostics(r, tail)
	if len(d) != diagnosticCountLimit {
		t.Fatal(len(d))
	}
	future := time.Now().Add(time.Hour)
	os.Chtimes(inside, future, future)
	if d := parseRunDiagnostics(r, fmt.Sprintf("[error] %s:1:1: stale", inside)); len(d) != 0 {
		t.Fatal(d)
	}
}

func TestJVMKindAllowlist(t *testing.T) {
	for _, v := range []struct{ mode, id, file, want string }{
		{"run", "", "Main.scala", "jvm"}, {"run", "", "Main.txt", ""}, {"discover", "scala-sbt", "Main.scala", ""},
		{"generic", "java", "Main.java", "jvm"}, {"generic", "scala-cli", "Main.scala", "jvm"},
		{"generic", "named:Custom", "Main.scala", ""}, {"project", "sbt", "", "jvm"},
		{"project", "maven-wrapper", "", "jvm"}, {"project", "gradle", "", "jvm"},
	} {
		r := terminalRun{Save: "all", Argv: []string{"helper", "--mode=" + v.mode, "--profile=" + v.id, "--file=" + v.file}}
		if got := diagnosticKind(r); got != v.want {
			t.Fatalf("%v: %s", v, got)
		}
		r.Save = "none"
		if diagnosticKind(r) != "" {
			t.Fatal("selection output should not be captured")
		}
	}
}
