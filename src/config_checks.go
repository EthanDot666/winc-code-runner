package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"
)

// Parse the outer object once; report each record independently so a malformed
// sibling does not obscure other safe settings or prevent unrelated runs.
func configEntries(raw string, max int) (map[string]json.RawMessage, error) {
	m := map[string]json.RawMessage{}
	if strings.TrimSpace(raw) == "" {
		return m, nil
	}
	if len(raw) > 32768 {
		return nil, errors.New("JSON exceeds 32 KiB")
	}
	if e := json.Unmarshal([]byte(raw), &m); e != nil || m == nil {
		return nil, errors.New("expected a valid JSON object")
	}
	if len(m) > max {
		return nil, fmt.Errorf("at most %d entries", max)
	}
	return m, nil
}
func keys(m map[string]json.RawMessage) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
func oneEntry(key string, raw json.RawMessage) string {
	b, _ := json.Marshal(map[string]json.RawMessage{key: raw})
	return string(b)
}
func selectedOverride(raw, id string) (languageOverride, error) {
	m, e := configEntries(raw, 64)
	if e != nil {
		return languageOverride{}, e
	}
	v, ok := m[id]
	if !ok {
		return languageOverride{}, nil
	}
	p, e := readOverrides(oneEntry(id, v))
	return p[id], e
}
func selectedNamed(raw, name string) (namedTemplate, error) {
	m, e := configEntries(raw, 32)
	if e != nil {
		return namedTemplate{}, e
	}
	v, ok := m[name]
	if !ok {
		return namedTemplate{}, errors.New("unknown named template")
	}
	p, e := readNamed(oneEntry(name, v))
	return p[name], e
}
func validateFields(raw json.RawMessage, allowed ...string) error {
	var m map[string]json.RawMessage
	if e := json.Unmarshal(raw, &m); e != nil || m == nil {
		return errors.New("expected an object")
	}
	for k := range m {
		ok := false
		for _, v := range allowed {
			if k == v {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("unknown field %q", k)
		}
	}
	return nil
}
func validateOverride(v languageOverride) error {
	if e := validateToolArgs(v.ToolArgs); e != nil {
		return e
	}
	if v.Args != nil {
		if _, e := parseGenericArgs(*v.Args); e != nil {
			return e
		}
	}
	switch v.Cwd {
	case "", "file", "project":
		if v.Directory != "" {
			return errors.New("directory requires cwd=custom")
		}
	case "custom":
		if !filepath.IsAbs(v.Directory) {
			return errors.New("cwd=custom requires an absolute directory")
		}
	default:
		return fmt.Errorf("invalid cwd %q", v.Cwd)
	}
	return nil
}
func validatePlaceholders(steps [][]string) error {
	_, e := expandPlan(steps, planValues("/workspace", "/workspace/source.txt", "<temporary-output>", "/workspace"), nil)
	return e
}
func clipText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max-3]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "..."
}
func toolRow(label, detail string) map[string]string {
	return map[string]string{"label": clipText(label, 195), "detail": clipText(detail, 195)}
}
func toolStatus(program, cwd string) (string, string) {
	if program == "" {
		return "MISSING", "Empty executable"
	}
	if strings.Contains(program, "<temporary-output>") {
		return "GENERATED", "Earlier step creates a temporary output; not executed"
	}
	if strings.Contains(program, "<current-file>") {
		return "DEFERRED", "Select a local saved file to resolve this executable"
	}
	if !filepath.IsAbs(program) && strings.ContainsAny(program, "/\\") {
		if cwd == "" {
			return "DEFERRED", "Relative executable: " + program
		}
		program = filepath.Join(cwd, program)
	}
	ext := strings.ToLower(filepath.Ext(program))
	if runtime.GOOS == "windows" && (ext == ".bat" || ext == ".cmd") {
		return "UNSUPPORTED", "Generic batch executor requires native executable: " + program
	}
	p, e := exec.LookPath(program)
	if e != nil {
		return "MISSING", program
	}
	if runtime.GOOS == "windows" && (strings.EqualFold(filepath.Ext(p), ".bat") || strings.EqualFold(filepath.Ext(p), ".cmd")) {
		return "UNSUPPORTED", p
	}
	return "AVAILABLE", p
}
func probePlan(label string, steps [][]string, v languageOverride, s runSettings, root, file string) []map[string]string {
	rows := []map[string]string{}
	if e := validatePlaceholders(steps); e != nil {
		return []map[string]string{toolRow(label+" · CONFIG ERROR", e.Error())}
	}
	args := s.ProgramArgs
	if v.Args != nil {
		args = *v.Args
	}
	argv, e := parseGenericArgs(args)
	if e != nil {
		return []map[string]string{toolRow(label+" · CONFIG ERROR", e.Error())}
	}
	cwd := ""
	if file != "" {
		cwd, e = s.configuredCwd(v, root, file)
		if e != nil {
			return []map[string]string{toolRow(label+" · CONFIG ERROR", e.Error())}
		}
	} else if v.Cwd == "custom" || (v.Cwd == "" && s.WorkingDirectory == "custom") {
		cwd, e = s.configuredCwd(v, root, file)
		if e != nil {
			return []map[string]string{toolRow(label+" · CONFIG ERROR", e.Error())}
		}
	}
	contextFile := file
	if contextFile == "" {
		contextFile = "<current-file>"
	}
	values := planValues(root, contextFile, "<temporary-output>", cwd)
	if file == "" {
		for _, k := range []string{"file", "original", "dir", "name", "stem"} {
			values[k] = "<current-file>"
		}
	}
	if root == "" {
		values["workspace"] = "<current-file>"
	}
	if cwd == "" {
		values["cwd"] = "<current-file>"
	}
	expanded, e := expandPlan(steps, values, argv)
	if e != nil {
		return []map[string]string{toolRow(label+" · CONFIG ERROR", e.Error())}
	}
	for idx, step := range expanded {
		status, detail := toolStatus(step[0], cwd)
		itemLabel := label
		if len(expanded) > 1 {
			itemLabel = fmt.Sprintf("%s · Step %d", label, idx+1)
		}
		// Long paths are displayed in ordered, inert chunks rather than hidden.
		if len([]rune(detail)) > 180 {
			r := []rune(detail)
			for i := 0; i < len(r); i += 180 {
				end := i + 180
				if end > len(r) {
					end = len(r)
				}
				rows = append(rows, map[string]string{"label": clipText(fmt.Sprintf("%s · %s [%d]", itemLabel, status, i/180+1), 195), "detail": string(r[i:end])})
			}
		} else {
			rows = append(rows, map[string]string{"label": clipText(itemLabel+" · "+status, 195), "detail": detail})
		}
	}
	return rows
}
func (h *rpcHost) checkTools(p actionParams) error {
	if len(h.filePending) > 0 || len(h.pending) > 0 {
		return h.notice("Code Runner: finish the current choice first.")
	}
	root, file := h.root, ""
	if isLocal(p.Context.Path, p.Context.Remote) {
		path := filepath.Clean(p.Context.Path)
		if root == "" {
			root = filepath.Dir(path)
		}
		if st, e := os.Stat(path); e == nil && st.Mode().IsRegular() && verifySourceScope(root, path) == nil {
			file = path
		}
	}
	items := []map[string]string{}
	s := h.settings
	for _, v := range []struct {
		label, value string
		allowed      []string
	}{
		{"C compiler", s.CCompiler, []string{"", "gcc", "clang"}},
		{"C++ compiler", s.CPPCompiler, []string{"", "g++", "clang++"}},
		{"Working directory", s.WorkingDirectory, []string{"", "file", "project", "custom"}},
		{"Scala strategy", s.ScalaProfile, []string{"", "auto", "scala-sbt", "scala-cli"}},
	} {
		ok := false
		for _, x := range v.allowed {
			if x == v.value {
				ok = true
				break
			}
		}
		if !ok {
			items = append(items, toolRow(v.label+" · CONFIG ERROR", "Unsupported value: "+v.value))
		}
	}
	if s.DefaultProfile != "" && !validProfile(s.DefaultProfile) {
		items = append(items, toolRow("Default template · CONFIG ERROR", "Unsupported value: "+s.DefaultProfile))
	}
	if _, e := parseGenericArgs(s.ProgramArgs); e != nil {
		items = append(items, toolRow("Default program arguments · CONFIG ERROR", e.Error()))
	}
	if flags, e := parseGenericArgs(s.ProjectToolArgs); e != nil {
		items = append(items, toolRow("Project tool flags · CONFIG ERROR", e.Error()))
	} else if e = validateProjectFlags("", "", flags); e != nil {
		items = append(items, toolRow("Project tool flags · CONFIG ERROR", e.Error()))
	}
	if _, e := parseGenericArgs(s.ProjectArgs); e != nil {
		items = append(items, toolRow("Project arguments · CONFIG ERROR", e.Error()))
	}
	// No tool process, version check, install or generated files. Only PATH
	// lookup, stat, bounded owner-provided JSON and explicit source context.
	for _, p := range profiles {
		if p.ID == "auto" || p.ID == "custom" {
			continue
		}
		if p.ID == "scala-sbt" {
			v := profileTool(p.ID, s.launchers())
			status := "AVAILABLE"
			if v == "" {
				status = "MISSING"
				if _, e := s.launchers().executable("", "", "sbt"); e != nil {
					v = e.Error()
				} else {
					v = "sbt"
				}
			}
			items = append(items, toolRow(p.Label+" · "+status, v))
			continue
		}
		steps, v, e := s.configuredPlan(p.ID, file, false)
		if e != nil {
			status := "CONFIG ERROR"
			if errors.Is(e, errPythonMissing) {
				status = "MISSING"
			}
			items = append(items, toolRow(p.Label+" · "+status, e.Error()))
			continue
		}
		items = append(items, probePlan(p.Label, steps, v, s, root, file)...)
	}
	for _, kind := range []string{"cargo", "go", "npm", "maven", "gradle", "make", "sbt"} {
		v, e := projectExecutable("", "", kind, s.launchers())
		status := "AVAILABLE"
		if e != nil {
			status = "MISSING"
			v = e.Error()
		}
		items = append(items, toolRow(kind+" · "+status, v))
	}
	// Existing build markers and project wrappers may be inspected, never run.
	if root != "" {
		at := file
		if at == "" {
			at = root
		}
		roots := findProjectRoots(root, at)
		for _, kind := range []string{"maven", "gradle"} {
			dir := roots[kind]
			if dir == "" {
				continue
			}
			name := kind + "-wrapper"
			if wrapperPath(root, dir, name) == "" {
				continue
			}
			path, e := projectExecutable(root, dir, name)
			status := "AVAILABLE"
			if e != nil {
				status = "MISSING"
				path = e.Error()
			}
			items = append(items, toolRow(name+" · "+status, path))
		}
	}

	items = append(items, s.launchers().configRows()...)
	items = append(items, s.projectConfigRows()...)
	for _, c := range s.namedProjectCandidates(h.root) {
		if c.Tool == "named-project-error" {
			items = append(items, toolRow(c.Label, c.Detail))
			continue
		}
		t, e := s.namedProject(c.Task)
		if e != nil {
			items = append(items, toolRow(c.Label+" · CONFIG ERROR", e.Error()))
			continue
		}
		dir, steps, e := namedProjectPlan(h.root, t, t.Args, s.launchers())
		if e != nil {
			items = append(items, toolRow(c.Label+" · CONFIG ERROR", e.Error()))
			continue
		}
		for i, step := range steps {
			state, detail := toolStatus(step.Argv[0], dir)
			if step.Alias != "" {
				state = "AVAILABLE"
				detail = step.Argv[0]
			}
			items = append(items, toolRow(fmt.Sprintf("%s · step %d · %s", c.Label, i+1, state), detail))
		}
	}
	items = append(items, s.fileRuleRows(root, file)...)
	at := file
	if at == "" {
		at = root
	}
	items = append(items, s.sbtRuleRows(root, at)...)
	// Validate every map entry, including invalid names or unsupported ids that
	// never appear among built-ins. One bad record never hides healthy siblings.
	for _, group := range []struct {
		label, raw string
		limit      int
	}{{"Language override", s.LanguageOverrides, 64}, {"Named template", s.NamedTemplates, 32}, {"Custom extension", s.CustomExecutors, 128}} {
		m, e := configEntries(group.raw, group.limit)
		if e != nil {
			items = append(items, toolRow(group.label+" · CONFIG ERROR", e.Error()))
			continue
		}
		for _, name := range keys(m) {
			if len(items) >= 300 {
				break
			}
			label := group.label + " · " + name
			switch group.label {
			case "Language override":
				_, e := readOverrides(oneEntry(name, m[name]))
				if e != nil {
					items = append(items, toolRow(label+" · CONFIG ERROR", e.Error()))
				}
			case "Named template":
				n, e := selectedNamed(group.raw, name)
				if e != nil {
					items = append(items, toolRow(label+" · CONFIG ERROR", e.Error()))
					continue
				}
				items = append(items, probePlan(label, n.Steps, languageOverride{Args: n.Args, Cwd: n.Cwd, Directory: n.Directory}, s, root, file)...)
			case "Custom extension":
				ext, e := readExecutors(oneEntry(name, m[name]))
				if e != nil {
					items = append(items, toolRow(label+" · CONFIG ERROR", e.Error()))
					continue
				}
				f := file
				if name != "*" && fileExt(file) != name {
					f = ""
				}
				items = append(items, probePlan(label, ext[name], languageOverride{}, s, root, f)...)
			}
		}
	}
	if len(items) >= 300 {
		items = append(items[:300], toolRow("LIMIT", "Additional items omitted; reduce configuration size"))
	}
	req, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Tool & configuration checks / 只读检查", "items": items})
	if e == nil {
		h.filePending[req] = fileAction{Kind: "tools", Settings: h.settings, Root: h.root}
	}
	return e
}
