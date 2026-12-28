package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type projectCommand struct {
	Tool, Task, Dir, Label, Detail string
}

var safeTask = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./:+-]{0,120}$`)
var buildMarkers = map[string][]string{
	"cargo": {"Cargo.toml"}, "go": {"go.mod"}, "npm": {"package.json"}, "maven": {"pom.xml"},
	"gradle": {"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"},
	"make":   {"GNUmakefile", "Makefile", "makefile"}, "sbt": {"build.sbt"},
}
var projectKinds = []string{"cargo", "go", "npm", "maven", "gradle", "make", "sbt"}

func underRoot(root, path string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return false
	}
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func safeRegular(root, path string) bool {
	if !underRoot(root, path) {
		return false
	}
	st, e := os.Stat(path)
	return e == nil && st.Mode().IsRegular() && verifySourceScope(root, path) == nil
}
func markerExists(workspace, dir, kind string) bool {
	if verifySourceScope(workspace, dir) != nil {
		return false
	}
	for _, name := range buildMarkers[kind] {
		if safeRegular(workspace, filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}
func findProjectRoots(workspace, path string) map[string]string {
	roots := map[string]string{}
	if !underRoot(workspace, path) {
		return roots
	}
	if st, e := os.Stat(path); e != nil || !st.IsDir() {
		path = filepath.Dir(path)
	}
	workspace = filepath.Clean(workspace)
	path = filepath.Clean(path)
	for depth := 0; depth < 64 && underRoot(workspace, path); depth++ {
		for _, kind := range projectKinds {
			if roots[kind] == "" && markerExists(workspace, path, kind) {
				roots[kind] = path
			}
		}
		if path == workspace || filepath.Dir(path) == path {
			break
		}
		path = filepath.Dir(path)
	}
	return roots
}
func npmScripts(workspace, dir string) []string {
	path := filepath.Join(dir, "package.json")
	if !safeRegular(workspace, path) {
		return nil
	}
	st, e := os.Stat(path)
	if e != nil || st.Size() > 256*1024 {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 256*1024+1))
	if e != nil || len(b) > 256*1024 {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return nil
	}
	out := []string{}
	for name, command := range pkg.Scripts {
		if safeTask.MatchString(name) && strings.TrimSpace(command) != "" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	if len(out) > 96 {
		out = out[:96]
	}
	return out
}
func wrapperPath(workspace, dir, kind string) string {
	name := map[string]string{"maven-wrapper": "mvnw", "gradle-wrapper": "gradlew"}[kind]
	if name == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		if kind == "maven-wrapper" {
			name += ".cmd"
		} else {
			name += ".bat"
		}
	}
	p := filepath.Join(dir, name)
	if safeRegular(workspace, p) {
		return p
	}
	return ""
}
func projectExecutable(workspace, dir, kind string, configs ...launcherConfig) (string, error) {
	return launcherOrDefault(configs).executable(workspace, dir, kind)
}
func defaultProjectExecutable(workspace, dir, kind string) (string, error) {
	if kind == "maven-wrapper" || kind == "gradle-wrapper" {
		p := wrapperPath(workspace, dir, kind)
		if p == "" {
			return "", fmt.Errorf("project wrapper is missing: %s", kind)
		}
		if runtime.GOOS != "windows" {
			st, _ := os.Stat(p)
			if st == nil || st.Mode().Perm()&0111 == 0 {
				return "", fmt.Errorf("project wrapper %s must be executable; grant permission explicitly or use the installed tool", p)
			}
		}
		return p, nil
	}
	tool := kind
	switch kind {
	case "maven":
		tool = "mvn"
	case "gradle":
		tool = "gradle"
	}
	names := []string{tool}
	if runtime.GOOS == "windows" {
		names = []string{tool + ".exe", tool + ".cmd", tool + ".bat", tool}
		if kind == "sbt" {
			names = []string{"sbt.exe", "sbt.bat"}
		}
	}
	for _, n := range names {
		if p, e := exec.LookPath(n); e == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s was not found on PATH. Install or add the tool to PATH, then restart Winc if required; Code Runner does not install tools automatically", tool)
}
func projectCandidates(workspace, path string, configs ...launcherConfig) []projectCommand {
	roots := findProjectRoots(workspace, path)
	out := []projectCommand{}
	add := func(kind, dir, task, label string) {
		rel, _ := filepath.Rel(workspace, dir)
		detail := "cwd: " + rel
		if p, e := projectExecutable(workspace, dir, kind, configs...); e == nil {
			detail += " · " + p
		} else {
			detail += " · " + clipText(e.Error(), 140)
		}
		if strings.HasSuffix(kind, "-wrapper") {
			detail += " · executes the project wrapper / 执行项目脚本"
		}
		out = append(out, projectCommand{kind, task, dir, label, detail})
	}
	if d := roots["cargo"]; d != "" {
		for _, t := range []string{"run", "build", "test"} {
			add("cargo", d, t, "Cargo · "+t)
		}
	}
	if d := roots["go"]; d != "" {
		// Respect the current Go package rather than forcing every run to module
		// root. If current folder has no Go file, explicitly run module root.
		pkg := d
		folder := path
		if st, e := os.Stat(path); e != nil || !st.IsDir() {
			folder = filepath.Dir(path)
		}
		if underRoot(d, folder) {
			if matches, _ := filepath.Glob(filepath.Join(folder, "*.go")); len(matches) > 0 && verifySourceScope(workspace, folder) == nil {
				pkg = folder
			}
		}
		add("go", pkg, "run", "Go · run current package (.)")
		add("go", d, "test", "Go · test module (./...)")
		add("go", d, "build", "Go · build module (./...)")
	}
	if d := roots["npm"]; d != "" {
		for _, script := range npmScripts(workspace, d) {
			add("npm", d, script, "npm run "+script)
		}
	}
	if d := roots["maven"]; d != "" {
		for _, t := range []string{"test", "package", "compile"} {
			add("maven", d, t, "Maven · "+t)
			if wrapperPath(workspace, d, "maven-wrapper") != "" {
				add("maven-wrapper", d, t, "Maven wrapper · "+t)
			}
		}
	}
	if d := roots["gradle"]; d != "" {
		for _, t := range []string{"build", "test", "run"} {
			add("gradle", d, t, "Gradle · "+t)
			if wrapperPath(workspace, d, "gradle-wrapper") != "" {
				add("gradle-wrapper", d, t, "Gradle wrapper · "+t)
			}
		}
	}
	if d := roots["make"]; d != "" {
		add("make", d, "", "Make · default target")
		add("make", d, "prompt", "Make · select target…")
	}
	if d := roots["sbt"]; d != "" {
		for _, t := range []string{"compile", "test"} {
			add("sbt", d, t, "sbt · "+t)
		}
	}
	return out
}
func contains(items []string, key string) bool {
	for _, i := range items {
		if i == key {
			return true
		}
	}
	return false
}
func projectPlan(workspace, dir, kind, task string, extra []string) ([]string, error) {
	return projectPlanWithFlags(workspace, dir, kind, task, nil, extra)
}
func projectPlanWithFlags(workspace, dir, kind, task string, flags, extra []string, configs ...launcherConfig) ([]string, error) {
	if kind == "go" && task == "build" {
		flags = append(append([]string(nil), flags...), extra...)
		extra = nil
	}
	if e := validateProjectFlags(kind, task, flags); e != nil {
		return nil, e
	}
	if !underRoot(workspace, dir) || verifySourceScope(workspace, dir) != nil {
		return nil, errors.New("project working directory is outside the workspace")
	}
	markerKind := strings.TrimSuffix(kind, "-wrapper")
	if kind == "go" {
		// go run . may execute a package under a module root.
		if findProjectRoots(workspace, dir)["go"] == "" {
			return nil, errors.New("go.mod no longer found in this workspace")
		}
	} else if !markerExists(workspace, dir, markerKind) {
		return nil, fmt.Errorf("%s build file is missing or outside the workspace", markerKind)
	}
	path, e := projectExecutable(workspace, dir, kind, configs...)
	if e != nil {
		return nil, e
	}
	argv := []string{path}
	switch kind {
	case "cargo":
		if !contains([]string{"run", "build", "test"}, task) {
			return nil, errors.New("unsupported Cargo task")
		}
		argv = append(argv, task)
		argv = append(argv, flags...)
	case "go":
		switch task {
		case "run":
			argv = append(argv, "run")
			argv = append(argv, flags...)
			argv = append(argv, ".")
		case "test":
			argv = append(argv, "test")
			argv = append(argv, flags...)
			argv = append(argv, "./...")
		case "build":
			argv = append(argv, "build")
			argv = append(argv, flags...)
			argv = append(argv, "./...")
		default:
			return nil, errors.New("unsupported Go task")
		}
	case "npm":
		if !contains(npmScripts(workspace, dir), task) {
			return nil, errors.New("npm script no longer exists in package.json")
		}
		argv = append(argv, flags...)
		argv = append(argv, "run", task)
	case "maven", "maven-wrapper":
		if !contains([]string{"test", "package", "compile"}, task) {
			return nil, errors.New("unsupported Maven goal")
		}
		argv = append(argv, flags...)
		argv = append(argv, task)
	case "gradle", "gradle-wrapper":
		if !contains([]string{"build", "test", "run"}, task) {
			return nil, errors.New("unsupported Gradle task")
		}
		argv = append(argv, flags...)
		argv = append(argv, task)
	case "make":
		argv = append(argv, flags...)
		if task != "" {
			if !safeTask.MatchString(task) || strings.Contains(task, "=") {
				return nil, errors.New("invalid Make target")
			}
			argv = append(argv, task)
		}
	case "sbt":
		if !contains([]string{"compile", "test"}, task) || len(extra) > 0 || len(flags) > 0 {
			return nil, errors.New("sbt project tasks accept only compile/test; use the Scala Run command for program arguments")
		}
		argv = append(argv, task)
	default:
		return nil, errors.New("unknown project template")
	}
	argv = append(argv, extra...)
	if runtime.GOOS == "windows" && kind != "sbt" && (strings.EqualFold(filepath.Ext(argv[0]), ".cmd") || strings.EqualFold(filepath.Ext(argv[0]), ".bat")) {
		if _, e := windowsBatchArguments(argv); e != nil {
			return nil, e
		}
	}
	return argv, nil
}
func runProject(workspace, dir, kind, task, rawFlags, raw string, utf8 bool, projectID, scope string, configs ...launcherConfig) error {
	flags, e := parseGenericArgs(rawFlags)
	if e != nil {
		return e
	}

	extra, e := parseGenericArgs(raw)
	if e != nil {
		return e
	}
	argv, e := projectPlanWithFlags(workspace, dir, kind, task, flags, extra, configs...)
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stdout, "[Code Runner/project]", kind, task)
	if kind == "sbt" {
		home, e := launcherOrDefault(configs).javaHome()
		if e != nil {
			return e
		}
		if !validSbtProjectID(projectID) {
			return errors.New("invalid sbt project ID")
		}
		resolved, e := sbtScopeFor(dir, dir, scope)
		if e != nil {
			return e
		}
		qualified, e := (sbtRoute{ProjectID: projectID, Scope: resolved}).projectTask(task)
		if e != nil {
			return e
		}
		return executeSbtPath(dir, argv[0], qualified, utf8, home)
	}
	return executeProjectCommand(argv, dir, os.Stdin, os.Stdout, os.Stderr, utf8)
}
func profileTool(id string, configs ...launcherConfig) string {
	if id == "scala-sbt" {
		if p, e := projectExecutable("", "", "sbt", configs...); e == nil {
			return p
		}
		return ""
	}
	plan, e := builtInPlan(id, false)
	if e != nil || len(plan) == 0 {
		return ""
	}
	p, e := exec.LookPath(plan[0][0])
	if e != nil {
		return ""
	}
	return p
}

// windowsBatchArguments is separately testable on Linux. cmd /S strips the
// outer pair supplied by the Windows-only caller; every token lives in its own
// quotes. Reject ambiguous/expanding characters rather than reinterpreting data.
func windowsBatchArguments(argv []string) (string, error) {
	quoted := []string{}
	for i, a := range argv {
		if strings.ContainsAny(a, "\"%\r\n!^&|<>\x00") || (i > 0 && strings.ContainsAny(a, "()")) ||
			(i > 0 && strings.HasSuffix(a, "\\") && strings.ContainsAny(a, " \t")) {
			return "", errors.New("unsupported/ambiguous cmd argument; use simple literal arguments or a native executable")
		}
		quoted = append(quoted, `"`+a+`"`)
	}
	return strings.Join(quoted, " "), nil
}
