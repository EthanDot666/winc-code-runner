package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type languageOverride struct {
	Tool      string   `json:"tool"`
	ToolArgs  []string `json:"toolArgs"`
	Args      *string  `json:"args"`
	Cwd       string   `json:"cwd"`
	Directory string   `json:"directory"`
}
type namedTemplate struct {
	Steps     [][]string `json:"steps"`
	Args      *string    `json:"args"`
	Cwd       string     `json:"cwd"`
	Directory string     `json:"directory"`
}

func readOverrides(raw string) (map[string]languageOverride, error) {
	m := map[string]languageOverride{}
	if strings.TrimSpace(raw) == "" {
		return m, nil
	}
	if len(raw) > 32768 {
		return nil, errors.New("language overrides exceed 32 KiB")
	}
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return nil, errors.New("invalid language overrides JSON")
	}
	raws, err := configEntries(raw, 64)
	if err != nil {
		return nil, err
	}
	for id, v := range m {
		if e := validateFields(raws[id], "tool", "toolArgs", "args", "cwd", "directory"); e != nil {
			return nil, fmt.Errorf("%s: %w", id, e)
		}
		if e := validateOverride(v); e != nil {
			return nil, fmt.Errorf("%s: %w", id, e)
		}
		if !validProfile(id) || id == "auto" || id == "custom" || id == "scala-sbt" {
			return nil, fmt.Errorf("invalid language override %q (sbt has separate settings)", id)
		}
		if strings.ContainsAny(v.Tool, "\x00\r\n") || strings.Contains(v.Tool, "${") {
			return nil, fmt.Errorf("invalid tool in %s", id)
		}
	}
	return m, nil
}
func readNamed(raw string) (map[string]namedTemplate, error) {
	m := map[string]namedTemplate{}
	if strings.TrimSpace(raw) == "" {
		return m, nil
	}
	if len(raw) > 32768 {
		return nil, errors.New("named templates exceed 32 KiB")
	}
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return nil, errors.New("invalid named templates JSON")
	}
	if len(m) > 32 {
		return nil, errors.New("at most 32 named templates")
	}
	raws, err := configEntries(raw, 32)
	if err != nil {
		return nil, err
	}
	for name, v := range m {
		if e := validateFields(raws[name], "steps", "args", "cwd", "directory"); e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		if e := validateOverride(languageOverride{Args: v.Args, Cwd: v.Cwd, Directory: v.Directory}); e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		if e := validatePlaceholders(v.Steps); e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		if strings.TrimSpace(name) != name || name == "" || len(name) > 80 || strings.ContainsAny(name, "\x00\r\n") {
			return nil, errors.New("invalid template name")
		}
		b, _ := json.Marshal(executors{"*": v.Steps})
		if _, e := readExecutors(string(b)); e != nil {
			return nil, fmt.Errorf("template %s: %w", name, e)
		}
	}
	return m, nil
}
func (s runSettings) templateChoices() ([]profile, error) {
	result := append([]profile(nil), profiles...)
	m, e := configEntries(s.NamedTemplates, 32)
	if e != nil {
		return append(result, profile{"config-error:named", "Named templates · CONFIG ERROR", clipText(e.Error(), 195)}), nil
	}
	for _, n := range keys(m) {
		if _, e := selectedNamed(s.NamedTemplates, n); e != nil {
			result = append(result, profile{"config-error:named:" + n, clipText(n+" · CONFIG ERROR", 195), clipText(e.Error(), 195)})
		} else {
			result = append(result, profile{"named:" + n, n, "Custom named template"})
		}
	}
	return result, nil
}
func genericSteps(id, file, customJSON string, selection bool) ([][]string, error) {
	if id == "custom" || customJSON != "" {
		m, e := readExecutors(customJSON)
		if e != nil {
			return nil, e
		}
		steps := m[fileExt(file)]
		if len(steps) == 0 {
			steps = m["*"]
		}
		if len(steps) == 0 {
			return nil, errors.New("no custom executor for this extension")
		}
		return steps, nil
	}
	return builtInPlan(id, selection)
}
func (s runSettings) configuredPlan(id, file string, selection bool) ([][]string, languageOverride, error) {
	var v languageOverride
	if strings.HasPrefix(id, "named:") {
		if selection {
			return nil, v, errors.New("named templates require a whole file")
		}
		n, e := selectedNamed(s.NamedTemplates, strings.TrimPrefix(id, "named:"))
		if e != nil {
			return nil, v, e
		}

		return n.Steps, languageOverride{Args: n.Args, Cwd: n.Cwd, Directory: n.Directory}, nil
	}
	var e error
	if id != "custom" {
		v, e = selectedOverride(s.LanguageOverrides, id)
		if e != nil {
			return nil, v, e
		}
	}
	var steps [][]string
	if id == "python" && v.Tool != "" {
		// An explicitly chosen interpreter must work without auto-discovery.
		steps = [][]string{{v.Tool, "-u", "${file}", "${args}"}}
	} else {
		steps, e = genericSteps(id, file, func() string {
			if id == "custom" {
				return s.CustomExecutors
			}
			return ""
		}(), selection)
		if e != nil {
			return nil, v, e
		}
	}
	switch id {
	case "c":
		if s.CCompiler == "clang" {
			steps[0][0] = "clang"
		}
	case "cpp":
		if s.CPPCompiler == "clang++" {
			steps[0][0] = "clang++"
		}
	}
	if v.Tool != "" {
		steps[0][0] = v.Tool
	}
	if len(v.ToolArgs) > 0 {
		steps, e = insertToolArgs(id, steps, v.ToolArgs)
		if e != nil {
			return nil, v, e
		}
	}
	return steps, v, nil
}
func (s runSettings) configuredCwd(v languageOverride, root, file string) (string, error) {
	if v.Cwd != "" {
		s.WorkingDirectory = v.Cwd
		s.CustomDirectory = v.Directory
	}
	return s.cwd(root, file)
}
func planValues(root, file, output, cwd string) map[string]string {
	return map[string]string{"file": file, "original": file, "dir": filepath.Dir(file), "name": filepath.Base(file), "stem": strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)), "workspace": root, "output": output, "cwd": cwd}
}

// Inspect only: read source and settings; never open a terminal or allocate
// a compiled executable. Each picker row is display-only.
func (h *rpcHost) preview(a fileAction, rows []map[string]string) error {
	id, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Preview only / 仅预览（不运行）", "items": rows})
	if e == nil {
		a.Kind = "preview-result"
		h.filePending[id] = a
	}
	return e
}
func previewRows(label, value string) []map[string]string {
	// Picker strings are limited by stable Winc. Split long text instead of truncating.
	out := []map[string]string{}
	r := []rune(value)
	if len(r) == 0 {
		return []map[string]string{{"label": label, "detail": ""}}
	}
	for i := 0; i < len(r); i += 100 {
		end := i + 100
		if end > len(r) {
			end = len(r)
		}
		out = append(out, map[string]string{"label": fmt.Sprintf("%s [%d]", label, 1+i/100), "detail": string(r[i:end])})
	}
	return out
}
func jsonArgv(argv []string) string {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(argv)
	return strings.TrimSuffix(b.String(), "\n")
}
func (h *rpcHost) previewGeneric(a fileAction, cwd, id string, steps [][]string, args []string) error {
	if e := verifySourceScope(a.Root, a.File); e != nil {
		return h.notice(e.Error())
	}
	if st, e := os.Stat(a.File); e != nil || !st.Mode().IsRegular() {
		return h.notice("Code Runner: expected a saved regular source file.")
	}
	plan, e := expandPlan(steps, planValues(a.Root, a.File, "<temporary-output>", cwd), args)
	if e != nil {
		return h.notice(e.Error())
	}
	rows := previewRows("Template", id)
	rows = append(rows, previewRows("Selection reason", a.Reason)...)
	rows = append(rows, previewRows("Working directory", cwd)...)
	for i, argv := range plan {
		rows = append(rows, previewRows(fmt.Sprintf("Step %d argv", i+1), jsonArgv(argv))...)
	}
	if len(rows) > 150 {
		return h.notice("Code Runner: preview too long; shorten the command or arguments.")
	}
	return h.preview(a, rows)
}
func (h *rpcHost) previewSbt(a fileAction) error {
	route, e := a.Settings.sbtRoute(a.Root, a.File)
	if e != nil {
		return h.notice(e.Error())
	}
	cwd := route.Root
	task, e := taskForScope(cwd, a.File, route.ProjectID, route.Scope)
	if e != nil {
		return h.notice(e.Error())
	}
	if e = verifySourceScope(cwd, a.File); e != nil {
		return h.notice(e.Error())
	}
	args, e := parseProgramArgs(a.Args)
	if e != nil {
		return h.notice(e.Error())
	}
	entries, e := candidates(a.File)
	if e != nil {
		return h.notice(e.Error())
	}
	if len(entries) == 0 {
		return h.notice("Code Runner: no Scala main entry.")
	}
	rows := previewRows("Template", "scala-sbt")
	rows = append(rows, previewRows("Selection reason", a.Reason)...)
	rows = append(rows, previewRows("sbt target selection", route.Reason+" · "+sbtProjectLabel(route.ProjectID)+" / "+route.Scope)...)
	rows = append(rows, previewRows("Working directory", cwd)...)
	rows = append(rows, a.Settings.launchers().sbtRows()...)
	for _, entry := range entries {
		rows = append(rows, previewRows("sbt entry", composeRunMain(task, entry.Class, args))...)
		if len(rows) > 150 {
			return h.notice("Code Runner: preview too long; choose a smaller file or fewer arguments.")
		}
	}
	return h.preview(a, rows)
}
