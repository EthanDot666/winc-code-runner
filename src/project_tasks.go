package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const namedProjectTool = "named-project"

type namedProjectTask struct {
	Steps     [][]string `json:"steps"`
	Directory string     `json:"directory,omitempty"`
	Args      string     `json:"args,omitempty"`
}

// Project task directories are relative to the opened workspace, not the
// active file, and never create a directory or follow an escaping symlink.
func taskRelativeDirectory(raw string) (string, error) {
	if raw == "" || raw == "." {
		return ".", nil
	}
	if len(raw) > 1024 || strings.ContainsAny(raw, ":\x00\r\n") || strings.TrimSpace(raw) != raw {
		return "", errors.New("invalid workspace-relative task directory")
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	for _, part := range strings.Split(raw, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimSpace(part) != part {
			return "", errors.New("task directory must be a clean workspace-relative path, without . or .. components")
		}
	}
	return filepath.FromSlash(raw), nil
}
func taskDirectory(root, relative string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", errors.New("open a local workspace for custom project tasks")
	}
	rel, e := taskRelativeDirectory(relative)
	if e != nil {
		return "", e
	}
	dir := filepath.Join(root, rel)
	if !underRoot(root, dir) || verifySourceScope(root, dir) != nil {
		return "", errors.New("custom task directory is missing or resolves outside the workspace")
	}
	if st, e := os.Stat(dir); e != nil || !st.IsDir() {
		return "", errors.New("custom task directory is not an existing directory")
	}
	return dir, nil
}
func parseNamedProject(name string, raw json.RawMessage) (namedProjectTask, error) {
	var t namedProjectTask
	if name == "" || len(name) > 80 || strings.TrimSpace(name) != name || strings.ContainsAny(name, "\x00\r\n") {
		return t, errors.New("invalid project task name")
	}
	if len(raw) > 8192 {
		return t, errors.New("task definition exceeds 8 KiB")
	}
	if e := validateFields(raw, "steps", "directory", "args"); e != nil {
		return t, e
	}
	if e := json.Unmarshal(raw, &t); e != nil {
		return t, e
	}
	if _, e := taskRelativeDirectory(t.Directory); e != nil {
		return t, e
	}
	if _, e := parseGenericArgs(t.Args); e != nil {
		return t, e
	}
	b, _ := json.Marshal(executors{"*": t.Steps})
	if _, e := readExecutors(string(b)); e != nil {
		return t, e
	}
	// Project-only substitutions. No implicit source or compiler temporary
	// files. Arguments are used only at explicit whole-token ${args} positions.
	if _, e := expandPlan(t.Steps, map[string]string{"workspace": "<workspace>", "cwd": "<cwd>"}, nil); e != nil {
		return t, e
	}
	return t, nil
}
func (s runSettings) namedProject(name string) (namedProjectTask, error) {
	m, e := configEntries(s.NamedProjectTasks, 32)
	if e != nil {
		return namedProjectTask{}, e
	}
	raw, ok := m[name]
	if !ok {
		return namedProjectTask{}, errors.New("unknown custom project task")
	}
	return parseNamedProject(name, raw)
}
func (s runSettings) namedProjectCandidates(root string) []projectCommand {
	if root == "" {
		return nil
	}
	m, e := configEntries(s.NamedProjectTasks, 32)
	if e != nil {
		return []projectCommand{{Tool: "named-project-error", Label: "Custom project tasks · CONFIG ERROR", Detail: clipText(e.Error(), 195)}}
	}
	out := []projectCommand{}
	for _, name := range keys(m) {
		t, e := parseNamedProject(name, m[name])
		dir := ""
		if e == nil {
			dir, e = taskDirectory(root, t.Directory)
		}
		c := projectCommand{Tool: namedProjectTool, Task: name, Dir: dir, Label: "Custom · " + name, Detail: clipText(fmt.Sprintf("cwd: %s · %d step(s) · user settings only", dir, len(t.Steps)), 195)}
		if e != nil {
			c.Tool = "named-project-error"
			c.Label = clipText(c.Label+" · CONFIG ERROR", 195)
			c.Detail = clipText(e.Error(), 195)
		}
		out = append(out, c)
	}
	return out
}

// Exact fixed aliases for the already supported project build tools. Only
// these may resolve to known Windows batch launchers; arbitrary .bat/.cmd
// commands still follow the ordinary generic-runner rejection.
func taskAlias(s string) string {
	switch s {
	case "sbt", "npm", "gradle", "cargo", "go", "make":
		return s
	case "mvn":
		return "maven"
	}
	return ""
}

type namedProjectStep struct {
	Argv  []string
	Alias string
}

func namedProjectPlan(root string, t namedProjectTask, args string, configs ...launcherConfig) (string, []namedProjectStep, error) {
	dir, e := taskDirectory(root, t.Directory)
	if e != nil {
		return "", nil, e
	}
	argv, e := parseGenericArgs(args)
	if e != nil {
		return "", nil, e
	}
	if len(argv) > 0 {
		used := false
		for _, step := range t.Steps {
			for _, arg := range step {
				if arg == "${args}" {
					used = true
				}
			}
		}
		if !used {
			return "", nil, errors.New("custom task has arguments but no whole-token ${args} position")
		}
	}
	raw, _ := json.Marshal(t)
	if len(raw)+len(args) > 12000 {
		return "", nil, errors.New("custom task and arguments exceed 12 KB")
	}
	steps, e := expandPlan(t.Steps, map[string]string{"workspace": root, "cwd": dir}, argv)
	if e != nil {
		return "", nil, e
	}
	out := []namedProjectStep{}
	for _, step := range steps {
		alias := taskAlias(step[0])
		if alias != "" {
			p, e := projectExecutable(root, dir, alias, configs...)
			if e != nil {
				return "", nil, e
			}
			if alias == "sbt" && len(step) != 2 {
				return "", nil, errors.New("custom sbt step requires exactly one complete sbt input-task argument")
			}
			step[0] = p
			if runtime.GOOS == "windows" && (strings.EqualFold(filepath.Ext(p), ".cmd") || strings.EqualFold(filepath.Ext(p), ".bat")) {
				if _, e := windowsBatchArguments(step); e != nil {
					return "", nil, e
				}
				if alias == "sbt" && strings.ContainsAny(step[1], ";") {
					return "", nil, errors.New("unsupported sbt batch task metacharacter")
				}
			}
		} else if runtime.GOOS == "windows" && (strings.EqualFold(filepath.Ext(step[0]), ".cmd") || strings.EqualFold(filepath.Ext(step[0]), ".bat")) {
			return "", nil, errors.New("custom task batch executors require a native executable or an exact supported build-tool alias")
		}
		out = append(out, namedProjectStep{step, alias})
	}
	return dir, out, nil
}
func runNamedProject(root, name, raw, args string, utf8 bool, configs ...launcherConfig) error {
	t, e := parseNamedProject(name, json.RawMessage(raw))
	if e != nil {
		return e
	}
	dir, steps, e := namedProjectPlan(root, t, args, configs...)
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stdout, "[Code Runner/project]", name)
	for _, step := range steps {
		// Recheck cwd even after a previous task step changed the filesystem.
		current, e := taskDirectory(root, t.Directory)
		if e != nil {
			return e
		}
		if current != dir {
			return errors.New("custom task working directory changed")
		}
		if step.Alias == "sbt" {
			home, e := launcherOrDefault(configs).javaHome()
			if e != nil {
				return e
			}
			if e := executeSbtPath(dir, step.Argv[0], step.Argv[1], utf8, home); e != nil {
				return e
			}
		} else if step.Alias != "" {
			if e := executeProjectCommand(step.Argv, dir, os.Stdin, os.Stdout, os.Stderr, utf8); e != nil {
				return e
			}
		} else if e := executePlan([][]string{step.Argv}, dir, os.Stdin, os.Stdout, os.Stderr, utf8); e != nil {
			return e
		}
	}
	return nil
}
func (h *rpcHost) runNamedProjectChoice(a fileAction) error {
	c := a.ProjectChoice
	t, e := a.Settings.namedProject(c.Task)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	dir, steps, e := namedProjectPlan(a.Root, t, a.ProjectOptions.Args, a.Settings.launchers())
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	if projectPreview(a.ProjectMode) {
		rows := previewRows("Custom project task", c.Task)
		rows = append(rows, previewRows("Working directory", dir)...)
		for i, step := range steps {
			rows = append(rows, previewRows(fmt.Sprintf("Step %d argv", i+1), jsonArgv(step.Argv))...)
			if step.Alias == "sbt" {
				rows = append(rows, a.Settings.launchers().sbtRows()...)
			}
		}
		if len(rows) > 150 {
			return h.notice("Code Runner: project task preview too long.")
		}
		return h.preview(a, rows)
	}
	raw, _ := json.Marshal(t)
	argv := []string{h.executable, "--mode=named-project", "--root", a.Root, "--project-task=" + c.Task, "--executors=" + string(raw), "--args=" + a.ProjectOptions.Args, "--utf8=" + strconv.FormatBool(a.Settings.ForceUTF8)}
	return h.openRun(argv, dir, c.Label, "all")
}
