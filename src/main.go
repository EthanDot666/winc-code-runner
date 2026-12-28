// Winc Code Runner: run a selected main object in the current Scala file.
package main

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var safeProject = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
var safeClass = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(\.[A-Za-z_$][A-Za-z0-9_$]*)*$`)

func taskFor(root, file, project string) (string, error) {
	return taskForScope(root, file, project, "")
}
func taskForScope(root, file, project, scope string) (string, error) {
	if root == "" || file == "" || !filepath.IsAbs(root) || !filepath.IsAbs(file) {
		return "", errors.New("open a saved Scala file in an sbt project")
	}
	if !safeRegular(root, filepath.Join(root, "build.sbt")) {
		return "", errors.New("no build.sbt in opened project root")
	}
	r, err := filepath.Rel(root, file)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", errors.New("Scala file is not under the opened project root")
	}
	if strings.ToLower(filepath.Ext(file)) != ".scala" {
		return "", errors.New("current file must be a .scala file")
	}
	if !validSbtProjectID(project) {
		return "", errors.New("invalid sbt subproject id")
	}
	selected, e := sbtScopeFor(root, file, scope)
	if e != nil {
		return "", e
	}
	return (sbtRoute{ProjectID: project, Scope: selected}).qualified("runMain"), nil
}

// Resolve source symlinks before opening the saved file; an input outside the
// selected workspace is never read or run.
func verifySourceScope(root, file string) error {
	actualRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	actualFile, err := filepath.EvalSymlinks(file)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(actualRoot, actualFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("Scala source resolves outside the project root")
	}
	return nil
}
func readSource(file string) (string, error) {
	f, e := os.Open(file)
	if e != nil {
		return "", e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return "", e
	}
	if !info.Mode().IsRegular() || info.Size() > maxSource {
		return "", errors.New("expected a regular Scala source under 4 MiB")
	}
	b, e := io.ReadAll(io.LimitReader(f, maxSource+1))
	if e != nil {
		return "", e
	}
	if len(b) > maxSource {
		return "", errScanBudget
	}
	return string(b), nil
}
func sourceHash(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	if !strings.Contains(text, "\r\n") {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	}
	h := sha256.New()
	var buf [32768]byte
	n := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		buf[n] = text[i]
		n++
		if n == len(buf) {
			_, _ = h.Write(buf[:])
			n = 0
		}
	}
	_, _ = h.Write(buf[:n])
	return fmt.Sprintf("%x", h.Sum(nil))
}
func scanEntries(text string) ([]Entry, error) {
	entries, e := discoverChecked(text)
	if e != nil {
		return nil, e
	}
	out := entries[:0]
	for _, v := range entries {
		if safeClass.MatchString(v.Class) {
			out = append(out, v)
		}
	}
	return out, nil
}
func entriesFor(text string) []Entry { out, _ := scanEntries(text); return out }
func candidates(file string) ([]Entry, error) {
	text, err := readSource(file)
	if err != nil {
		return nil, err
	}
	return scanEntries(text)
}
func exactEntry(text, class, digest string, line int) (Entry, error) {
	if !safeClass.MatchString(class) || line < 1 || digest == "" || sourceHash(text) != digest {
		return Entry{}, errors.New("the saved source changed; click the current Run marker again")
	}
	entries, err := scanEntries(text)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range entries {
		if e.Class == class && e.Line == line {
			return e, nil
		}
	}
	return Entry{}, errors.New("the selected entry no longer exists; no sbt command was executed")
}
func chooseTerminal(entries []Entry, in io.Reader, out io.Writer) (int, bool) {
	fmt.Fprintln(out, "Select Scala main class (0 = cancel):")
	for i, e := range entries {
		fmt.Fprintf(out, "  %d. %s (line %d)\n", i+1, e.Class, e.Line)
	}
	fmt.Fprint(out, "Run: ")
	s := bufio.NewScanner(in)
	if !s.Scan() {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(s.Text()))
	return n - 1, err == nil && n >= 1 && n <= len(entries)
}
func chooseEntry(entries []Entry, chooser func([]Entry) (int, bool)) (Entry, bool) {
	if len(entries) == 0 {
		return Entry{}, false
	}
	if len(entries) == 1 {
		return entries[0], true
	}
	i, ok := chooser(entries)
	if !ok || i < 0 || i >= len(entries) {
		return Entry{}, false
	}
	return entries[i], true
}
func run() error {
	mode := flag.String("mode", "run", "run, list, generic or rpc")
	selected := flag.String("entry", "", "exact main class selected by line marker")
	selectedLine := flag.Int("line", 0, "selected entry line")
	digest := flag.String("source-sha256", "", "expected normalized saved source digest")
	file := flag.String("file", "", "current source file")
	root := flag.String("root", "", "opened sbt project root")
	project := flag.String("project", "", "optional sbt subproject ID")
	sbtScope := flag.String("scope", "", "explicit sbt scope (Compile or Test, default auto)")
	terminal := flag.Bool("terminal", false, "force numbered selection instead of Windows popup")
	version := flag.Bool("version", false, "show version")
	profileID := flag.String("profile", "", "generic or project runner template")
	projectTask := flag.String("project-task", "", "explicit selected project task")
	projectFlags := flag.String("project-flags", "", "project tool flags before target/package")
	cwd := flag.String("cwd", "", "generic runner working directory")
	executors := flag.String("executors", "", "explicit executor JSON")
	selection := flag.String("selection-base64", "", "explicit selected script snapshot")
	programArgs := flag.String("args", "", "arguments for Scala main (not sbt options)")
	utf8Output := flag.Bool("utf8", true, "temporarily use UTF-8 on Windows")
	sbtExecutable := flag.String("sbt-executable", "", "explicit sbt executable")
	sbtJavaHome := flag.String("sbt-java-home", "", "sbt-only JAVA_HOME")
	projectExecutables := flag.String("project-executables", "", "project executable overrides")
	summary := flag.Bool("summary", false, "show command completion status and elapsed time")
	flag.Parse()
	launchers := launcherConfig{*sbtExecutable, *sbtJavaHome, *projectExecutables}
	execution.summary = *summary && (*mode == "run" || *mode == "generic" || *mode == "project" || *mode == "discover" || *mode == "named-project")
	if *version {
		fmt.Println("Winc Code Runner 0.19.0")
		return nil
	}
	if *mode == "rpc" {
		return serveRPC(os.Stdin, os.Stdout)
	}
	if *mode == "named-project" {
		restore := configureConsoleUTF8(*utf8Output)
		defer restore()
		return runNamedProject(*root, *projectTask, *executors, *programArgs, *utf8Output, launchers)
	}
	if *mode == "project" {
		restore := configureConsoleUTF8(*utf8Output)
		defer restore()
		return runProject(*root, *cwd, *profileID, *projectTask, *projectFlags, *programArgs, *utf8Output, *project, *sbtScope, launchers)
	}
	if *mode == "discover" {
		if !filepath.IsAbs(*root) || !safeRegular(*root, filepath.Join(*root, "build.sbt")) || !validSbtProjectID(*project) {
			return errors.New("invalid sbt build root or project ID")
		}
		scope, e := sbtScopeFor(*root, *root, *sbtScope)
		if e != nil {
			return e
		}
		restore := configureConsoleUTF8(*utf8Output)
		defer restore()
		return configuredSbt(*root, "show "+(sbtRoute{ProjectID: *project, Scope: scope}).qualified("discoveredMainClasses"), *utf8Output, launchers)
	}
	if *mode == "generic" {
		restore := configureConsoleUTF8(*utf8Output)
		defer restore()
		return runGeneric(*root, *file, *cwd, *profileID, *programArgs, *executors, *selection, *utf8Output)
	}
	if *mode != "run" && *mode != "list" {
		return errors.New("unknown mode")
	}
	restore := configureConsoleUTF8(*utf8Output)
	defer restore()
	args, err := parseProgramArgs(*programArgs)
	if err != nil {
		return err
	}
	task, err := taskForScope(*root, *file, *project, *sbtScope)
	if err != nil {
		return err
	}
	if err := verifySourceScope(*root, *file); err != nil {
		return err
	}
	text, err := readSource(*file)
	if err != nil {
		return err
	}
	if *mode == "run" && (*selected != "" || *selectedLine != 0 || *digest != "") {
		entry, err := exactEntry(text, *selected, *digest, *selectedLine)
		if err != nil {
			return err
		}
		command := composeRunMain(task, entry.Class, args)
		fmt.Printf("[Code Runner/sbt] %s\n", command)
		return configuredSbt(*root, command, *utf8Output, launchers)
	}
	entries, err := scanEntries(text)
	if err != nil {
		return err
	}
	if *mode == "list" {
		for _, e := range entries {
			fmt.Printf("%s\t%d\n", e.Class, e.Line)
		}
		return nil
	}
	if len(entries) == 0 {
		return errors.New("No supported main entry found in this file. Expected a supported top-level object extends App, object main(args: Array[String]), or Scala 3 @main method.")
	}
	pick := func(es []Entry) (int, bool) {
		if !*terminal {
			if i, ok, available := nativeChoose(es); available {
				return i, ok
			}
		}
		return chooseTerminal(es, os.Stdin, os.Stdout)
	}
	entry, ok := chooseEntry(entries, pick)
	if !ok {
		execution.cancelled = true
		fmt.Println("Cancelled. No sbt command executed.")
		return nil
	}
	command := composeRunMain(task, entry.Class, args)
	fmt.Printf("[Code Runner/sbt] %s\n", command)
	return configuredSbt(*root, command, *utf8Output, launchers)
}
func main() {
	start := time.Now()
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[Code Runner]", err)
	}
	if execution.summary {
		if summary := completion(err, time.Since(start)); summary != "" {
			fmt.Println(summary)
		}
	}
	if err != nil {
		code, _ := runExitCode(err)
		os.Exit(code)
	}
}
