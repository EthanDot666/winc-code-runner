package main

import (
	"encoding/base64"
	"encoding/json"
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
	Settings                        runSettings
}

func (h *rpcHost) onAction(p actionParams) error {
	if !isLocal(p.Context.Path, p.Context.Remote) {
		return h.notice("Code Runner: open a saved local source file.")
	}
	file := filepath.Clean(p.Context.Path)
	root := h.root
	if root == "" {
		root = filepath.Dir(file)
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
	case "run":
		return h.runFile(a, "")
	case "run-args":
		id, e := h.request("winc/showInput", map[string]any{"title": "Code Runner · Program arguments / 本次参数", "value": a.Args, "placeholder": "--name \"two words\""})
		if e == nil {
			h.filePending[id] = a
		}
		return e
	case "run-template":
		items := []map[string]string{}
		for _, p := range profiles {
			items = append(items, map[string]string{"label": p.Label, "detail": p.Detail})
		}
		id, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Run with Template / 选用运行模板", "items": items})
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
		r := sbtRoot(root, file)
		if r == "" {
			return h.notice("Code Runner: no build.sbt in this workspace.")
		}
		_, e := h.request("winc/openTerminal", map[string]any{"argv": []string{h.executable, "--mode=discover", "--root", r, "--utf8=" + strconv.FormatBool(a.Settings.ForceUTF8)}, "cwd": map[string]string{"path": r}, "save": "all", "show": true, "title": "sbt: discoveredMainClasses"})
		return e
	}
	return nil
}
func (h *rpcHost) fileResponse(a fileAction, e rpcEnvelope) error {
	if len(e.Error) > 0 && string(e.Error) != "null" {
		return h.notice("Code Runner: Winc could not complete the requested action.")
	}
	if a.Settings != h.settings || (h.root != "" && a.Root != h.root) {
		return h.notice("Code Runner: workspace/settings changed; run again.")
	}
	switch a.Kind {
	case "run-args":
		var r struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Value == nil {
			return nil
		}
		a.Args = *r.Value
		return h.runFile(a, "")
	case "run-template":
		var r struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(e.Result, &r) != nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(profiles) {
			return nil
		}
		a.Profile = profiles[*r.Index].ID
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
	id, e := a.Settings.resolveProfile(a.Root, a.File, a.Profile)
	if e != nil {
		return h.notice("Code Runner: " + e.Error())
	}
	title := "Run: " + filepath.Base(a.File)
	argv := []string{h.executable}
	cwd := a.Root
	save := "all"
	if id == "scala-sbt" {
		if sel != "" {
			return h.notice("Code Runner: sbt needs a saved Scala main class; selection runs are not supported.")
		}
		cwd = sbtRoot(a.Root, a.File)
		if _, e = taskFor(cwd, a.File, a.Settings.ProjectID); e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		if _, e = parseProgramArgs(a.Args); e != nil {
			return h.notice("Code Runner/sbt: " + e.Error())
		}
		argv = append(argv, "--mode=run", "--file", a.File, "--root", cwd, "--project="+a.Settings.ProjectID, "--args="+a.Args, "--terminal="+strconv.FormatBool(a.Settings.TerminalChoice), "--utf8="+strconv.FormatBool(a.Settings.ForceUTF8))
		title = "sbt: " + filepath.Base(a.File)
	} else {
		if sel != "" && !supportedSelection(id) {
			return h.notice("Code Runner: this template requires a whole file; use Run instead.")
		}
		cwd, e = a.Settings.cwd(a.Root, a.File)
		if e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		if _, e = parseGenericArgs(a.Args); e != nil {
			return h.notice("Code Runner: " + e.Error())
		}
		argv = append(argv, "--mode=generic", "--profile="+id, "--file", a.File, "--root", a.Root, "--cwd", cwd, "--args="+a.Args, "--utf8="+strconv.FormatBool(a.Settings.ForceUTF8))
		if id == "custom" {
			m, e := readExecutors(a.Settings.CustomExecutors)
			if e != nil {
				return h.notice("Code Runner: " + e.Error())
			}
			// Send only one chosen executor to the native child; no arbitrary command
			// text interpolation into Winc's integrated shell.
			ext := fileExt(a.File)
			steps := m[ext]
			if len(steps) == 0 {
				steps = m["*"]
			}
			if len(steps) == 0 {
				return h.notice("Code Runner: no custom executor for this extension.")
			}
			if ext == "" {
				ext = "*"
			}
			b, _ := json.Marshal(executors{ext: steps})
			if len(b) > 8192 {
				return h.notice("Code Runner: selected custom executor exceeds 8 KiB.")
			}
			argv = append(argv, "--executors="+string(b))
		}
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
	_, e = h.request("winc/openTerminal", map[string]any{"argv": argv, "cwd": map[string]string{"path": launchDir}, "title": title, "show": true, "save": save})
	return e
}
