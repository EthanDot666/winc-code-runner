package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (h *rpcHost) isSbt(file string) bool {
	id, e := h.settings.resolveProfile(h.root, file, "")
	return e == nil && id == "scala-sbt" && fileExt(file) == "scala"
}

type actionParams struct {
	Action  string `json:"action"`
	Context struct {
		Path   string          `json:"path"`
		Remote json.RawMessage `json:"remote"`
		Target string          `json:"target"`
	} `json:"context"`
}
type fileAction struct {
	Kind, File, Root, Profile, Args string
	Reason                          string
	Settings                        runSettings
	Candidates                      []projectCommand
	TerminalIDs                     []uint64
	ProjectChoice                   projectCommand
	ProjectMode                     string
	ProjectOptions                  projectOptions
	HistorySequences                []uint64
	Errors                          []runDiagnostic
	ErrorRoot                       string
	ErrorSequence                   uint64
	TemplateIDs                     []profile
}

func (h *rpcHost) onAction(p actionParams) error {
	switch p.Action {
	case "history":
		return h.historyPicker()
	case "clear-history":
		h.clearHistory()
		return h.info("Code Runner: session run history cleared.")
	case "errors":
		return h.errorsPicker()
	case "clear-errors":
		h.diagnosticSequence = 0
		return h.clearProblems(true)
	case "stop":
		return h.stopPicker()
	case "rerun":
		return h.rerun()
	case "check-tools":
		return h.checkTools(p)

	}
	if (isProjectAction(p.Action) || p.Action == "discover") && p.Context.Path == "" && h.root != "" {
		p.Context.Path = h.root
	}
	if !isLocal(p.Context.Path, p.Context.Remote) {
		return h.notice("Code Runner: open a saved local source file.")
	}
	file := filepath.Clean(p.Context.Path)
	root := h.root
	if root == "" {
		root = filepath.Dir(file)
		if isProjectAction(p.Action) {
			if st, e := os.Stat(file); e == nil && st.IsDir() {
				root = file
			}
		}
	}
	rel, e := filepath.Rel(root, file)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return h.notice("Code Runner: source is outside the opened workspace.")
	}
	a := fileAction{Kind: p.Action, File: file, Root: root, Settings: h.settings, Args: h.settings.ProgramArgs}
	if len(h.filePending) > 0 || len(h.pending) > 0 {
		return h.notice("Code Runner: finish the current choice first.")
	}
	switch p.Action {
	case "run", "preview-run":
		return h.runFile(a, "")
	case "run-project", "run-project-args", "preview-project", "preview-project-args":
		a.ProjectMode = p.Action
		a.Candidates = projectCandidates(root, file, a.Settings.launchers())
		for i, c := range a.Candidates {
			if c.Tool == "sbt" {
				if r, e := a.Settings.sbtRoute(root, file); e != nil {
					a.Candidates[i].Detail = clipText(a.Candidates[i].Detail+" · "+e.Error(), 195)
				} else if task, e := r.projectTask(c.Task); e == nil {
					a.Candidates[i].Detail = clipText(task+" · "+r.Reason+" · "+a.Candidates[i].Detail, 195)
				}
			}
		}
		if h.root != "" {
			a.Candidates = append(a.Candidates, a.Settings.namedProjectCandidates(h.root)...)
		}
		if len(a.Candidates) == 0 {
			return h.notice("Code Runner: no supported project build file or configured custom task in the workspace.")
		}
		items := []map[string]string{}
		for _, c := range a.Candidates {
			items = append(items, map[string]string{"label": c.Label, "detail": c.Detail})
		}
		title := "Code Runner · Run Project / 选择项目任务"
		if projectPreview(a.ProjectMode) {
			title = "Code Runner · Preview Project / 仅预览项目任务"
		}
		if projectTemporary(a.ProjectMode) {
			title += " + Args"
		}
		req, e := h.request("winc/showPick", map[string]any{"title": title, "items": items})
		if e == nil {
			h.filePending[req] = a
		}
		return e
	case "run-args":
		return h.askTemplateArgs(a, false)
	case "run-template", "preview-template", "run-template-args", "preview-template-args":
		items := []map[string]string{}
		choices, err := a.Settings.templateChoices()
		if err != nil {
			return h.notice(err.Error())
		}
		a.TemplateIDs = choices
		for _, p := range choices {
			items = append(items, map[string]string{"label": p.Label, "detail": p.Detail})
		}
		title := "Code Runner · Run with Template / 选用运行模板"
		switch p.Action {
		case "preview-template":
			title = "Code Runner · Preview Template / 选择仅预览模板"
		case "run-template-args":
			title = "Code Runner · Run Template + Args / 选择模板和本次参数"
		case "preview-template-args":
			title = "Code Runner · Preview Template + Args / 选择仅预览及本次参数"
		}
		id, e := h.request("winc/showPick", map[string]any{"title": title, "items": items})
		if e == nil {
			h.filePending[id] = a
		}
		return e
	case "run-selection":
		id, e := h.request("winc/getEditor", map[string]any{"text": true})
		if e == nil {
			h.filePending[id] = a
		}
		return e
	case "discover":
		r, e := a.Settings.sbtRoute(root, file)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		return h.openRun([]string{h.executable, "--mode=discover", "--root", r.Root, "--project=" + r.ProjectID, "--scope=" + r.Scope, "--utf8=" + strconv.FormatBool(a.Settings.ForceUTF8)}, r.Root, "sbt: discoveredMainClasses", "all")
	}
	return nil
}
func (h *rpcHost) askTemplateArgs(a fileAction, preview bool) error {
	id, reason, e := a.Settings.resolveProfileReason(a.Root, a.File, a.Profile)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	if id != "scala-sbt" {
		_, v, e := a.Settings.configuredPlan(id, a.File, false)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		if v.Args != nil {
			a.Args = *v.Args
		}
	}
	a.Profile = id // lock the specific chosen plan through the one-time prompt
	a.Reason = reason
	a.Kind = "run-args"
	title := "Code Runner · Program arguments / 本次主程序参数"
	if preview {
		a.Kind = "preview-run-args"
		title = "Code Runner · Preview arguments / 仅预览本次主程序参数"
	}
	req, e := h.request("winc/showInput", map[string]any{"title": title, "value": a.Args, "placeholder": "--name \"two words\""})
	if e == nil {
		h.filePending[req] = a
	}
	return e
}

func (h *rpcHost) fileResponse(a fileAction, e rpcEnvelope) error {
	if len(e.Error) > 0 && string(e.Error) != "null" {
		return h.notice("Code Runner: Winc could not complete the requested action.")
	}
	if a.Kind == "tools" || a.Kind == "preview-result" {
		return nil
	}
	if a.Kind == "stop-picker" {
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(a.TerminalIDs) {
			return nil
		}
		return h.stopRun(a.TerminalIDs[*r.Index])
	}
	if a.Settings != h.settings || (h.root != "" && a.Root != h.root) {
		return h.notice("Code Runner: workspace/settings changed; run again.")
	}
	switch a.Kind {
	case "history-picker":
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(a.HistorySequences) {
			return nil
		}
		return h.rerunSequence(a.HistorySequences[*r.Index])
	case "errors-picker":
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(a.Errors) {
			return nil
		}
		d := a.Errors[*r.Index]
		if a.ErrorSequence != h.diagnosticSequence || a.ErrorRoot != h.errorRoot || !diagnosticStillCurrent(d, a.ErrorRoot) {
			return h.info("Code Runner: source or diagnostics changed; rerun before navigating.")
		}
		return h.note("winc/openFile", map[string]any{"path": d.Path, "line": d.Line, "column": d.Column, "view": "text"})
	case "run-project", "run-project-args", "preview-project", "preview-project-args":
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(a.Candidates) {
			return nil
		}
		c := a.Candidates[*r.Index]
		if c.Tool == "named-project-error" {
			return h.notice("Code Runner: " + c.Detail)
		}
		if c.Tool == "make" && c.Task == "prompt" {
			a.ProjectChoice = c
			return h.askProjectInput(a, "project-target", "Make · target / 目标", "", "test")
		}
		return h.beginProjectChoice(a, c)
	case "project-target":
		var r struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Value == nil || strings.TrimSpace(*r.Value) == "" {
			return nil
		}
		c := a.ProjectChoice
		c.Task = strings.TrimSpace(*r.Value)
		c.Label = "Make · " + c.Task
		return h.beginProjectChoice(a, c)
	case "project-named-args", "project-flags", "project-tail", "project-sbt":
		var r struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Value == nil {
			return nil
		}
		if a.Kind == "project-named-args" {
			a.ProjectOptions.Args = *r.Value
			return h.runNamedProjectChoice(a)
		}
		if a.Kind == "project-sbt" {
			if strings.TrimSpace(*r.Value) != "" {
				return h.notice("Code Runner: sbt compile/test accepts no extra arguments.")
			}
			return h.runPreparedProject(a)
		}
		if a.Kind == "project-tail" {
			a.ProjectOptions.Args = *r.Value
			return h.runPreparedProject(a)
		}
		a.ProjectOptions.Flags = *r.Value
		if a.ProjectChoice.Tool == "go" && a.ProjectChoice.Task == "build" {
			return h.runPreparedProject(a)
		}
		return h.askProjectInput(a, "project-tail", "Project trailing arguments / 项目尾部参数", a.ProjectOptions.Args, projectTailHint(a.ProjectChoice))

	case "run-args", "preview-run-args":
		var r struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Value == nil {
			return nil
		}
		a.Args = *r.Value
		return h.runFile(a, "")
	case "run-template", "preview-template", "run-template-args", "preview-template-args":
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(a.TemplateIDs) {
			return nil
		}
		choice := a.TemplateIDs[*r.Index]
		if strings.HasPrefix(choice.ID, "config-error:") {
			return h.notice("Code Runner: " + choice.Detail)
		}
		a.Profile = choice.ID
		switch a.Kind {
		case "preview-template":
			a.Kind = "preview-run"
		case "run-template-args":
			return h.askTemplateArgs(a, false)
		case "preview-template-args":
			return h.askTemplateArgs(a, true)
		}
		return h.runFile(a, "")
	case "run-selection":
		var r struct {
			Path       string                       `json:"path"`
			Remote     json.RawMessage              `json:"remote"`
			Text       *string                      `json:"text"`
			Selections []struct{ Start, End point } `json:"selections"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Text == nil || !isLocal(r.Path, r.Remote) || filepath.Clean(r.Path) != a.File || len(r.Selections) == 0 {
			return h.notice("Code Runner: select script code in the current editor.")
		}
		from, ok := byteOffset(*r.Text, r.Selections[0].Start)
		if !ok {
			return h.notice("Code Runner: invalid selection.")
		}
		to, ok := byteOffset(*r.Text, r.Selections[0].End)
		if !ok || to <= from || to-from > 8192 {
			return h.notice("Code Runner: select between 1 and 8192 bytes of standalone script code.")
		}
		return h.runFile(a, base64.RawStdEncoding.EncodeToString([]byte((*r.Text)[from:to])))
	}
	return nil
}
func (h *rpcHost) runFile(a fileAction, sel string) error {
	id, reason, e := a.Settings.resolveProfileReason(a.Root, a.File, a.Profile)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	if a.Reason == "" {
		a.Reason = reason
	}
	title := "Run: " + filepath.Base(a.File)
	argv := []string{h.executable}
	cwd := a.Root
	save := "all"
	if id == "scala-sbt" {
		if a.Kind == "preview-run" || a.Kind == "preview-run-args" {
			return h.previewSbt(a)
		}
		if sel != "" {
			return h.notice("Code Runner: sbt needs a saved Scala main class; selection runs are not supported.")
		}
		route, e := a.Settings.sbtRoute(a.Root, a.File)
		if e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		cwd = route.Root
		if _, e = taskForScope(cwd, a.File, route.ProjectID, route.Scope); e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		if _, e = parseProgramArgs(a.Args); e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		argv = append(argv, "--mode=run", "--file", a.File, "--root", cwd, "--project="+route.ProjectID, "--scope="+route.Scope, "--args="+a.Args, "--terminal="+strconv.FormatBool(a.Settings.TerminalChoice), "--utf8="+strconv.FormatBool(a.Settings.ForceUTF8))
		title = "sbt: " + filepath.Base(a.File)
	} else {
		if sel != "" && !supportedSelection(id) {
			return h.notice("Code Runner: this template requires a whole file; use Run instead.")
		}
		steps, override, e := a.Settings.configuredPlan(id, a.File, sel != "")
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		cwd, e = a.Settings.configuredCwd(override, a.Root, a.File)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		if override.Args != nil && a.Kind != "run-args" && a.Kind != "preview-run-args" {
			a.Args = *override.Args
		}
		args, e := parseGenericArgs(a.Args)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		// The same prepared executor and validation apply to preview and live run.
		b, _ := json.Marshal(executors{"*": steps})
		if len(b) > 8192 {
			return h.notice("Code Runner: selected executor exceeds 8 KiB.")
		}
		if e := validatePlaceholders(steps); e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		if a.Kind == "preview-run" || a.Kind == "preview-run-args" {
			return h.previewGeneric(a, cwd, id, steps, args)
		}
		argv = append(argv, "--mode=generic", "--profile="+id, "--file", a.File, "--root", a.Root, "--cwd", cwd, "--args="+a.Args, "--utf8="+strconv.FormatBool(a.Settings.ForceUTF8))
		// Transmit the exact resolved argv template to preserve reruns and override choices.
		argv = append(argv, "--executors="+string(b))
		if sel != "" {
			argv = append(argv, "--selection-base64="+sel)
			save = "none"
			title = "Selection: " + filepath.Base(a.File)
		}
	}
	// Winc's cwd may be constrained to the workspace. The helper can choose
	// an explicit configured cwd for the child; launch it from the source root.
	launchDir := cwd
	if id != "scala-sbt" {
		launchDir = a.Root
	}
	return h.openRun(argv, launchDir, title, save)
}

func (h *rpcHost) askProjectInput(a fileAction, kind, title, value, hint string) error {
	a.Kind = kind
	if projectPreview(a.ProjectMode) {
		title = "Preview only / 仅预览 · " + title
	}
	req, e := h.request("winc/showInput", map[string]any{"title": title, "value": value, "placeholder": hint})
	if e == nil {
		h.filePending[req] = a
	}
	return e
}
func (h *rpcHost) beginProjectChoice(a fileAction, c projectCommand) error {
	if c.Tool == namedProjectTool {
		t, e := a.Settings.namedProject(c.Task)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		a.ProjectChoice = c
		a.ProjectOptions = projectOptions{Args: t.Args}
		if projectTemporary(a.ProjectMode) {
			return h.askProjectInput(a, "project-named-args", "Custom project task arguments / 本次自定义任务参数", t.Args, "\"argument with spaces\"")
		}
		return h.runNamedProjectChoice(a)
	}
	options, e := a.Settings.projectOptions(c)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	a.ProjectChoice = c
	a.ProjectOptions = options
	if !projectTemporary(a.ProjectMode) {
		return h.runPreparedProject(a)
	}
	if c.Tool == "sbt" {
		return h.askProjectInput(a, "project-sbt", "sbt fixed compile/test / 留空继续", "", "No extra arguments")
	}
	return h.askProjectInput(a, "project-flags", "Project tool flags / 构建工具前置参数", options.Flags, projectFlagsHint(c))
}
func (h *rpcHost) runPreparedProject(a fileAction) error {
	c, v := a.ProjectChoice, a.ProjectOptions
	flags, e := parseGenericArgs(v.Flags)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	extra, e := parseGenericArgs(v.Args)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	plan, e := projectPlanWithFlags(a.Root, c.Dir, c.Tool, c.Task, flags, extra, a.Settings.launchers())
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	var route sbtRoute
	if c.Tool == "sbt" {
		route, e = a.Settings.sbtRoute(a.Root, a.File)
		if e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		if route.Root != c.Dir {
			return h.notice("Code Runner: sbt build root changed; select the task again.")
		}
		task, e := route.projectTask(c.Task)
		if e != nil {
			return h.notice(e.Error())
		}
		plan[1] = task
	}
	if projectPreview(a.ProjectMode) {
		rows := previewRows("Project tool", c.Tool)
		rows = append(rows, previewRows("Task", c.Label)...)
		rows = append(rows, previewRows("Working directory", c.Dir)...)
		rows = append(rows, previewRows("Project argv", jsonArgv(plan))...)
		if c.Tool == "sbt" {
			rows = append(rows, a.Settings.launchers().sbtRows()...)
			rows = append(rows, previewRows("sbt target selection", route.Reason+" · "+sbtProjectLabel(route.ProjectID)+" / "+route.Scope)...)
		}
		if len(rows) > 150 {
			return h.notice("Code Runner: project preview too long.")
		}
		return h.preview(a, rows)
	}
	argv := []string{h.executable, "--mode=project", "--root", a.Root, "--cwd", c.Dir, "--profile=" + c.Tool, "--project-task=" + c.Task, "--project-flags=" + v.Flags, "--args=" + v.Args, "--utf8=" + strconv.FormatBool(a.Settings.ForceUTF8)}
	if c.Tool == "sbt" {
		argv = append(argv, "--project="+route.ProjectID, "--scope="+route.Scope)
	}
	return h.openRun(argv, c.Dir, c.Label, "all")
}
