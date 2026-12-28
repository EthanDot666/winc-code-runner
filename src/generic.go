package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

type profile struct{ ID, Label, Detail string }

var profiles = []profile{
	{"auto", "Auto / 自动", "Match extension; Scala chooses sbt when build.sbt exists"},
	{"scala-sbt", "Scala · sbt", "Pure sbt runMain (line markers + multi-entry chooser)"},
	{"scala-cli", "Scala · Scala CLI", "scala-cli run file"},
	{"python", "Python", "python -u / python3 -u"},
	{"javascript", "JavaScript", "node"},
	{"typescript", "TypeScript", "tsx"},
	{"c", "C", "gcc compile + run"},
	{"cpp", "C++", "g++ compile + run"},
	{"java", "Java", "java source-file mode (JDK 11+)"},
	{"go", "Go", "go run"},
	{"rust", "Rust", "rustc compile + run"},
	{"ruby", "Ruby", "ruby"},
	{"php", "PHP", "php"},
	{"lua", "Lua", "lua"},
	{"bash", "Shell · Bash", "bash"},
	{"powershell", "PowerShell", "pwsh / powershell.exe"},
	{"custom", "Custom / 自定义", "Executor JSON settings"},
}
var extensionProfile = map[string]string{
	"py": "python", "pyw": "python", "js": "javascript", "mjs": "javascript", "cjs": "javascript",
	"ts": "typescript", "mts": "typescript", "cts": "typescript", "c": "c", "cpp": "cpp", "cc": "cpp", "cxx": "cpp",
	"java": "java", "go": "go", "rs": "rust", "rb": "ruby", "php": "php", "lua": "lua", "sh": "bash", "bash": "bash", "ps1": "powershell",
}

func fileExt(file string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(file), ".")) }
func validProfile(id string) bool {
	for _, p := range profiles {
		if p.ID == id {
			return true
		}
	}
	return false
}

// Only search upwards as far as the explicitly opened workspace; the old
// project-root behavior is preserved for line markers and sbt runMain.
func sbtBuildRoot(root, file string) (string, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(file) || !underRoot(root, file) {
		return "", nil
	}
	dir := file
	if st, e := os.Stat(file); e != nil || !st.IsDir() {
		dir = filepath.Dir(file)
	}
	root = filepath.Clean(root)
	for depth := 0; depth < 64 && underRoot(root, dir); depth++ {
		marker := filepath.Join(dir, "build.sbt")
		// A nearest but unsafe/broken marker must not be ignored in favor
		// of an ancestor project that might have the same class name.
		if _, e := os.Lstat(marker); e == nil {
			if !safeRegular(root, marker) || !safeRegular(dir, marker) {
				return "", errors.New("nearest build.sbt is not a safe regular source inside the workspace/build root")
			}
			return dir, nil
		} else if !os.IsNotExist(e) {
			return "", fmt.Errorf("cannot inspect nearest sbt build marker: %w", e)
		}
		if dir == root || filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	return "", nil
}
func sbtRoot(root, file string) string { r, _ := sbtBuildRoot(root, file); return r }

// Commands supplied by the owner in plugin settings: extension -> list of
// argv vectors. No auto configuration from files opened by the editor.
type executors map[string][][]string

func readExecutors(raw string) (executors, error) {
	if strings.TrimSpace(raw) == "" {
		return executors{}, nil
	}
	if len(raw) > 32*1024 {
		return nil, errors.New("custom executors JSON exceeds 32 KiB")
	}
	var m executors
	if e := json.Unmarshal([]byte(raw), &m); e != nil {
		return nil, fmt.Errorf("custom executors JSON: %w", e)
	}
	if m == nil {
		return nil, errors.New("custom executors must be a JSON object")
	}
	for k, steps := range m {
		if k == "" || k != strings.ToLower(k) || strings.ContainsAny(k, "/\\. \t\r\n") {
			return nil, fmt.Errorf("invalid extension key %q: use lowercase extension without dot", k)
		}
		if len(steps) == 0 || len(steps) > 8 {
			return nil, fmt.Errorf("executor %s must have 1–8 steps", k)
		}
		for _, argv := range steps {
			if len(argv) == 0 || len(argv) > 128 || strings.TrimSpace(argv[0]) == "" {
				return nil, fmt.Errorf("invalid argv in %s", k)
			}
			for _, a := range argv {
				if strings.IndexByte(a, 0) >= 0 {
					return nil, fmt.Errorf("NUL in executor %s", k)
				}
			}
		}
	}
	return m, nil
}
func (s runSettings) resolveProfile(root, file, requested string) (string, error) {
	id, _, e := s.resolveProfileReason(root, file, requested)
	return id, e
}
func (s runSettings) resolveProfileReason(root, file, requested string) (string, string, error) {
	explicit := requested != ""
	if requested == "" {
		requested = s.DefaultProfile
	}
	if requested == "" {
		requested = "auto"
	}
	if strings.HasPrefix(requested, "named:") || validProfile(requested) && requested != "auto" {
		reason := "Configured default template: " + requested
		if explicit {
			reason = "Explicit template: " + requested
		}
		return requested, reason, nil
	}
	if !validProfile(requested) {
		return "", "", fmt.Errorf("unknown profile %q", requested)
	}
	// First valid owner-defined filename/path rule wins ONLY in Auto mode.
	if r, ok := s.fileRoute(root, file); ok {
		return r.Template, r.reason(), nil
	}
	// Preserve the existing exact extension, Scala and fallback behavior.
	m, e := readExecutors(s.CustomExecutors)
	if e != nil {
		return "", "", e
	}
	if _, ok := m[fileExt(file)]; ok {
		return "custom", "Auto: custom executor for ." + fileExt(file), nil
	}
	if fileExt(file) == "scala" || fileExt(file) == "sc" {
		switch s.ScalaProfile {
		case "scala-sbt":
			return "scala-sbt", "Auto: configured Scala sbt strategy", nil
		case "scala-cli":
			return "scala-cli", "Auto: configured Scala CLI strategy", nil
		case "", "auto":
			if fileExt(file) == "scala" {
				build, e := sbtBuildRoot(root, file)
				if e != nil {
					return "", "", e
				}
				if build != "" {
					return "scala-sbt", "Auto: build.sbt found in workspace", nil
				}
			}
			return "scala-cli", "Auto: Scala file without sbt project", nil
		default:
			return "", "", fmt.Errorf("invalid Scala profile %q", s.ScalaProfile)
		}
	}
	if id := extensionProfile[fileExt(file)]; id != "" {
		return id, "Auto: built-in extension ." + fileExt(file), nil
	}
	if _, ok := m["*"]; ok {
		return "custom", "Auto: wildcard custom executor", nil
	}
	return "", "", fmt.Errorf("no template for .%s; use Run with Template or configure a custom executor", fileExt(file))
}
func (s runSettings) cwd(root, file string) (string, error) {
	switch s.WorkingDirectory {
	case "", "file":
		return filepath.Dir(file), nil
	case "project":
		if root != "" {
			return root, nil
		}
		return filepath.Dir(file), nil
	case "custom":
		if !filepath.IsAbs(s.CustomDirectory) {
			return "", errors.New("custom working directory must be absolute")
		}
		st, e := os.Stat(s.CustomDirectory)
		if e != nil || !st.IsDir() {
			return "", errors.New("custom working directory does not exist")
		}
		return s.CustomDirectory, nil
	default:
		return "", fmt.Errorf("unknown working directory mode %q", s.WorkingDirectory)
	}
}

// General argv parser: unlike sbt's input-task string, regular native argv
// has no shell metacharacter expansion. Quotes group tokens, backslashes
// remain literal (including Windows paths). JSON executor arrays can represent
// literal quotes precisely when required.
func parseGenericArgs(raw string) ([]string, error) {
	if len(raw) > 8192 {
		return nil, errors.New("arguments exceed 8 KiB")
	}
	var q rune
	var b strings.Builder
	out := []string{}
	started := false
	push := func() {
		if started {
			out = append(out, b.String())
			b.Reset()
			started = false
		}
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return nil, errors.New("control character in arguments")
		}
		if q != 0 {
			if r == q {
				q = 0
			} else {
				b.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\'' || r == '"' {
			q = r
			started = true
			continue
		}
		if unicode.IsSpace(r) {
			push()
			continue
		}
		b.WriteRune(r)
		started = true
	}
	if q != 0 {
		return nil, errors.New("unclosed quote in arguments")
	}
	push()
	return out, nil
}
func chooseTool(names ...string) string {
	for _, n := range names {
		if p, e := exec.LookPath(n); e == nil {
			return p
		}
	}
	return names[0]
}
func pythonTool() string {
	if runtime.GOOS == "windows" {
		return chooseTool("python", "python3", "py")
	}
	return chooseTool("python3", "python")
}
func powershellTool() string {
	if runtime.GOOS == "windows" {
		return chooseTool("pwsh", "powershell.exe")
	}
	return chooseTool("pwsh")
}
func supportedSelection(p string) bool {
	return p == "python" || p == "javascript" || p == "ruby" || p == "php" || p == "lua" || p == "bash" || p == "powershell"
}
func builtInPlan(id string, selection bool) ([][]string, error) {
	file := "${file}"
	// Run selected text in a uniquely named temporary source, not via shell.
	// PHP selection may need a PHP opening tag as with a standalone script.
	if selection && !supportedSelection(id) {
		return nil, fmt.Errorf("%s requires a whole-file run; selection is not supported", id)
	}
	switch id {
	case "python":
		return [][]string{{pythonTool(), "-u", file, "${args}"}}, nil
	case "javascript":
		return [][]string{{"node", file, "${args}"}}, nil
	case "typescript":
		return [][]string{{"tsx", file, "${args}"}}, nil
	case "c":
		return [][]string{{"gcc", "-std=c17", file, "-o", "${output}"}, {"${output}", "${args}"}}, nil
	case "cpp":
		return [][]string{{"g++", "-std=c++17", file, "-o", "${output}"}, {"${output}", "${args}"}}, nil
	case "java":
		return [][]string{{"java", file, "${args}"}}, nil
	case "go":
		return [][]string{{"go", "run", file, "${args}"}}, nil
	case "rust":
		return [][]string{{"rustc", file, "-o", "${output}"}, {"${output}", "${args}"}}, nil
	case "ruby":
		return [][]string{{"ruby", file, "${args}"}}, nil
	case "php":
		return [][]string{{"php", file, "${args}"}}, nil
	case "lua":
		return [][]string{{"lua", file, "${args}"}}, nil
	case "bash":
		return [][]string{{"bash", file, "${args}"}}, nil
	case "powershell":
		return [][]string{{powershellTool(), "-NoProfile", "-File", file, "${args}"}}, nil
	case "scala-cli":
		return [][]string{{"scala-cli", "run", file, "--", "${args}"}}, nil
	}
	return nil, fmt.Errorf("unknown runnable template %s", id)
}
func expandPlan(steps [][]string, values map[string]string, userArgs []string) ([][]string, error) {
	result := make([][]string, 0, len(steps))
	for _, step := range steps {
		if len(step) == 0 {
			return nil, errors.New("empty command")
		}
		out := []string{}
		for i, a := range step {
			if a == "${args}" {
				if i == 0 {
					return nil, errors.New("${args} cannot be executable")
				}
				out = append(out, userArgs...)
				continue
			}
			// One-pass substitution; expanded paths and argument values are never
			// interpreted a second time (including literal ${...} in filenames).
			var b strings.Builder
			for {
				start := strings.Index(a, "${")
				if start < 0 {
					b.WriteString(a)
					break
				}
				b.WriteString(a[:start])
				a = a[start+2:]
				end := strings.IndexByte(a, '}')
				if end < 0 {
					return nil, errors.New("unclosed executor placeholder")
				}
				key := a[:end]
				value, ok := values[key]
				if !ok {
					return nil, fmt.Errorf("unknown executor placeholder ${%s}", key)
				}
				b.WriteString(value)
				a = a[end+1:]
			}
			out = append(out, b.String())
		}
		if len(out) == 0 || out[0] == "" {
			return nil, errors.New("empty expanded executable")
		}
		result = append(result, out)
	}
	return result, nil
}
func executePlan(steps [][]string, cwd string, in io.Reader, out, errOut io.Writer, forceUTF8 bool) error {
	for _, argv := range steps {
		program := argv[0]
		if !filepath.IsAbs(program) && strings.ContainsAny(program, "/\\") {
			program = filepath.Join(cwd, program)
		}
		// Batch files alone need cmd.exe interpretation; reject rather than quote
		// untrusted file/argument data into a shell. sbt retains its tested special wrapper.
		ext := strings.ToLower(filepath.Ext(program))
		if runtime.GOOS == "windows" && (ext == ".bat" || ext == ".cmd") {
			return errors.New("batch executors require an explicit safe shell wrapper; choose a native executable")
		}
		command := exec.Command(program, argv[1:]...)
		if command.Err != nil {
			return fmt.Errorf("%s was not found or executable on PATH. Install the corresponding compiler/interpreter (or choose an explicit executable in settings), then restart Winc if needed: %w", program, command.Err)
		}
		if runtime.GOOS == "windows" && (strings.EqualFold(filepath.Ext(command.Path), ".bat") || strings.EqualFold(filepath.Ext(command.Path), ".cmd")) {
			return errors.New("batch executors require a native alternative")
		}
		command.Dir = cwd
		command.Stdin = in
		command.Stdout = out
		command.Stderr = errOut
		launcher := strings.TrimSuffix(strings.ToLower(filepath.Base(command.Path)), ".exe")
		if launcher == "java" || launcher == "javac" {
			if forceUTF8 {
				command.Env = utf8Environment(os.Environ())
			}
			warnJavaACP(argv[1:], errOut)
		} else if runtime.GOOS == "windows" && forceUTF8 && pythonLauncher(filepath.Base(command.Path)) {
			command.Env = pythonUTF8Environment(os.Environ())
		}
		fmt.Fprintln(out, "[Code Runner]", program)
		if e := runTracked(command); e != nil {
			return fmt.Errorf("%s: %w", program, e)
		}
	}
	return nil
}
func runGeneric(root, file, cwd, profileID, rawArgs, customJSON, selection64 string, forceUTF8 bool) error {
	if !filepath.IsAbs(file) {
		return errors.New("open or save a source file first")
	}
	if root == "" {
		root = filepath.Dir(file)
	}
	if e := verifySourceScope(root, file); e != nil {
		return e
	}
	st, e := os.Stat(file)
	if e != nil || !st.Mode().IsRegular() {
		return errors.New("expected a saved regular source file")
	}
	if !filepath.IsAbs(cwd) {
		return errors.New("working directory must be absolute")
	}
	if st, e := os.Stat(cwd); e != nil || !st.IsDir() {
		return errors.New("working directory does not exist")
	}
	args, e := parseGenericArgs(rawArgs)
	if e != nil {
		return e
	}
	if selection64 != "" && !supportedSelection(profileID) {
		return errors.New("selection run supports script templates only")
	}
	temp, e := os.MkdirTemp("", "winc-code-runner-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(temp)
	original := file
	if selection64 != "" {
		selection, e := base64.RawStdEncoding.DecodeString(selection64)
		if e != nil || len(selection) == 0 || len(selection) > 8192 {
			return errors.New("selection must be between 1 and 8192 bytes")
		}
		file = filepath.Join(temp, "selection"+filepath.Ext(original))
		if e = os.WriteFile(file, selection, 0600); e != nil {
			return e
		}
	}
	steps, e := genericSteps(profileID, original, customJSON, selection64 != "")
	if e != nil {
		return e
	}
	output := filepath.Join(temp, "program")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	steps, e = expandPlan(steps, map[string]string{"file": file, "original": original, "dir": filepath.Dir(original), "name": filepath.Base(original), "stem": strings.TrimSuffix(filepath.Base(original), filepath.Ext(original)), "workspace": root, "output": output, "cwd": cwd}, args)
	if e != nil {
		return e
	}
	return executePlan(steps, cwd, os.Stdin, os.Stdout, os.Stderr, forceUTF8)
}
