package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type projectOptions struct{ Flags, Args string }
type projectOptionPatch struct {
	Flags *string `json:"flags"`
	Args  *string `json:"args"`
}
type projectToolPatch struct {
	Flags *string                    `json:"flags"`
	Args  *string                    `json:"args"`
	Tasks map[string]json.RawMessage `json:"tasks"`
}

func validProjectTool(tool string) bool {
	return contains(projectKinds, tool) || tool == "maven-wrapper" || tool == "gradle-wrapper"
}
func projectTaskKey(task string) string {
	if task == "" {
		return "<default>"
	}
	return task
}
func validProjectTask(tool, task string) bool {
	switch strings.TrimSuffix(tool, "-wrapper") {
	case "cargo", "go":
		return contains([]string{"run", "build", "test"}, task)
	case "maven":
		return contains([]string{"compile", "package", "test"}, task)
	case "gradle":
		return contains([]string{"build", "test", "run"}, task)
	case "sbt":
		return task == "compile" || task == "test"
	case "npm":
		return safeTask.MatchString(task)
	case "make":
		return task == "<default>" || safeTask.MatchString(task) && !strings.Contains(task, "=")
	}
	return false
}
func validateProjectPatch(tool, task string, p projectOptionPatch) error {
	if p.Flags != nil {
		flags, e := parseGenericArgs(*p.Flags)
		if e != nil {
			return e
		}
		if e = validateProjectFlags(tool, task, flags); e != nil {
			return e
		}
	}
	if p.Args != nil {
		args, e := parseGenericArgs(*p.Args)
		if e != nil {
			return e
		}
		if tool == "go" && task == "build" {
			if e = validateProjectFlags(tool, task, args); e != nil {
				return e
			}
		}
	}
	return nil
}
func projectPatchAt(tool, task string, raw json.RawMessage) (projectOptionPatch, error) {
	var p projectOptionPatch
	if !validProjectTask(tool, task) {
		return p, fmt.Errorf("unsupported task %q", task)
	}
	if e := validateFields(raw, "flags", "args"); e != nil {
		return p, e
	}
	if e := json.Unmarshal(raw, &p); e != nil {
		return p, e
	}
	if e := validateProjectPatch(tool, task, p); e != nil {
		return p, e
	}
	if tool == "sbt" && ((p.Flags != nil && strings.TrimSpace(*p.Flags) != "") || (p.Args != nil && strings.TrimSpace(*p.Args) != "")) {
		return p, errors.New("sbt compile/test defaults must remain empty")
	}
	return p, nil
}
func readProjectToolPatch(tool string, raw json.RawMessage) (projectToolPatch, error) {
	var p projectToolPatch
	if !validProjectTool(tool) {
		return p, errors.New("unknown project tool ID")
	}
	if e := validateFields(raw, "flags", "args", "tasks"); e != nil {
		return p, e
	}
	if e := json.Unmarshal(raw, &p); e != nil {
		return p, e
	}
	if len(p.Tasks) > 64 {
		return p, errors.New("at most 64 per-task defaults")
	}
	if e := validateProjectPatch(tool, "", projectOptionPatch{p.Flags, p.Args}); e != nil {
		return p, e
	}
	if tool == "sbt" && ((p.Flags != nil && strings.TrimSpace(*p.Flags) != "") || (p.Args != nil && strings.TrimSpace(*p.Args) != "")) {
		return p, errors.New("sbt compile/test defaults must remain empty")
	}
	return p, nil
}
func applyProjectPatch(v *projectOptions, p projectOptionPatch) {
	if p.Flags != nil {
		v.Flags = *p.Flags
	}
	if p.Args != nil {
		v.Args = *p.Args
	}
}
func (s runSettings) projectOptions(c projectCommand) (projectOptions, error) {
	v := projectOptions{Flags: s.ProjectToolArgs, Args: s.ProjectArgs}
	if c.Tool == "sbt" {
		v = projectOptions{}
	} // fixed sbt tasks never inherit unrelated tool flags
	m, e := configEntries(s.ProjectOverrides, 16)
	if e != nil {
		return v, e
	}
	// Wrapper defaults inherit base tool, then explicit wrapper overrides.
	base := strings.TrimSuffix(c.Tool, "-wrapper")
	order := []string{base}
	if base != c.Tool {
		order = append(order, c.Tool)
	}
	for _, id := range order {
		raw, ok := m[id]
		if !ok {
			continue
		}
		p, e := readProjectToolPatch(id, raw)
		if e != nil {
			return v, fmt.Errorf("%s: %w", id, e)
		}
		applyProjectPatch(&v, projectOptionPatch{p.Flags, p.Args})
		if raw, ok := p.Tasks[projectTaskKey(c.Task)]; ok {
			q, e := projectPatchAt(id, projectTaskKey(c.Task), raw)
			if e != nil {
				return v, fmt.Errorf("%s/%s: %w", id, c.Task, e)
			}
			applyProjectPatch(&v, q)
		}
	}
	// Parse individually before combining legacy Go build flags; quote boundaries
	// from two settings cannot accidentally pair across settings.
	if _, e := parseGenericArgs(v.Flags); e != nil {
		return v, e
	}
	if _, e := parseGenericArgs(v.Args); e != nil {
		return v, e
	}
	if c.Tool == "go" && c.Task == "build" {
		// There is no program to receive arguments. Historical global projectArgs
		// for Go build now correctly act as flags BEFORE the package pattern.
		v.Flags = strings.TrimSpace(v.Flags + " " + v.Args)
		v.Args = ""
	}
	return v, nil
}
func (s runSettings) projectConfigRows() []map[string]string {
	m, e := configEntries(s.ProjectOverrides, 16)
	if e != nil {
		return []map[string]string{toolRow("Project settings · CONFIG ERROR", e.Error())}
	}
	rows := []map[string]string{}
	for _, tool := range keys(m) {
		p, e := readProjectToolPatch(tool, m[tool])
		if e != nil {
			rows = append(rows, toolRow("Project settings · "+tool+" · CONFIG ERROR", e.Error()))
			continue
		}
		for _, task := range keys(p.Tasks) {
			if len(rows) >= 120 {
				return append(rows, toolRow("Project settings · LIMIT", "More errors omitted; reduce configuration size"))
			}
			if _, e := projectPatchAt(tool, task, p.Tasks[task]); e != nil {
				rows = append(rows, toolRow("Project settings · "+tool+"/"+task+" · CONFIG ERROR", e.Error()))
			}
		}
	}
	return rows
}
func isProjectAction(action string) bool {
	return contains([]string{"run-project", "run-project-args", "preview-project", "preview-project-args"}, action)
}
func projectPreview(mode string) bool   { return strings.HasPrefix(mode, "preview-") }
func projectTemporary(mode string) bool { return strings.HasSuffix(mode, "-args") }
func projectFlagsHint(c projectCommand) string {
	switch strings.TrimSuffix(c.Tool, "-wrapper") {
	case "cargo":
		return "--release"
	case "go":
		return "-race -tags debug"
	case "npm":
		return "--silent"
	case "maven":
		return "-q -B"
	case "gradle":
		return "--offline"
	case "make":
		return "-s -j4"
	}
	return ""
}
func projectTailHint(c projectCommand) string {
	switch c.Tool {
	case "cargo", "npm":
		return `-- "main argument"`
	case "go":
		if c.Task == "test" {
			return `-args "test argument"`
		}
		return `"main argument" (after package)`
	case "gradle", "gradle-wrapper":
		return `--args="main argument"`
	case "make":
		return "NAME=value"
	}
	return `"argument with spaces"`
}
func validateProjectFlags(kind, task string, flags []string) error {
	for _, v := range flags {
		if v == "--" {
			return errors.New("put the -- delimiter in project trailing arguments, not tool flags")
		}
		if kind == "go" && v == "-args" {
			return errors.New("Go -args must follow the package pattern in trailing arguments")
		}
	}
	return nil
}
