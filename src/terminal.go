package main

import (
	"encoding/json"
	"sort"
	"time"
)

type terminalRun struct {
	Argv                        []string
	Cwd, Title, Save, Workspace string
	Settings                    runSettings
	Sequence                    uint64
	ReadyAt                     time.Time
	RequestedAt                 time.Time
}
type activeTerminal struct {
	Run      terminalRun
	Stopping bool
}

func (h *rpcHost) info(message string) error {
	return h.note("winc/notify", map[string]any{"level": "info", "message": message})
}
func (h *rpcHost) openRun(argv []string, cwd, title, save string) error {
	if len(h.opening)+len(h.active)+len(h.captures) >= 32 {
		return h.notice("Code Runner: at most 32 owned terminals can run; stop or finish a run first.")
	}
	if h.settings.ShowExecutionSummary && runFlag(argv, "summary") == "" {
		argv = append(append([]string(nil), argv...), "--summary=true")
	}
	mode := runFlag(argv, "mode")
	if contains([]string{"run", "discover", "project", "named-project"}, mode) {
		cfg := h.settings.launchers()
		for _, p := range []struct{ key, value string }{{"sbt-executable", cfg.SbtExecutable}, {"sbt-java-home", cfg.SbtJavaHome}, {"project-executables", cfg.ProjectExecutables}} {
			if p.key == "project-executables" && mode != "project" && mode != "named-project" {
				continue
			}
			if p.value != "" && runFlag(argv, p.key) == "" {
				argv = append(append([]string(nil), argv...), "--"+p.key+"="+p.value)
			}
		}
		size := 0
		for _, a := range argv {
			size += len(a) + 3
		}
		if size > 20000 {
			return h.notice("Code Runner: launcher and task configuration exceed safe terminal argument size.")
		}
	}
	h.runSequence++
	r := terminalRun{Argv: append([]string(nil), argv...), Cwd: cwd, Title: title, Save: save, Workspace: h.root, Settings: h.settings, Sequence: h.runSequence, RequestedAt: time.Now()}
	if h.settings.DiagnosticsEnabled {
		h.diagnosticSequence = r.Sequence
		if e := h.clearProblems(true); e != nil {
			return e
		}
	}
	id, e := h.request("winc/openTerminal", map[string]any{"argv": r.Argv, "cwd": map[string]string{"path": r.Cwd}, "title": r.Title, "show": true, "save": r.Save})
	if e == nil {
		h.opening[id] = r
	}
	return e
}
func (h *rpcHost) handleOpenResponse(r terminalRun, e rpcEnvelope) error {
	if len(e.Error) > 0 && string(e.Error) != "null" {
		var x struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(e.Error, &x)
		if x.Message == "" {
			x.Message = "Winc could not open the terminal"
		}
		h.rememberRun(r, "launch failed", nil)
		h.recordDuration(r, time.Now())
		return h.notice("Code Runner: " + x.Message)
	}
	var result struct {
		ID uint64 `json:"id"`
	}
	if json.Unmarshal(e.Result, &result) != nil || result.ID == 0 {
		h.rememberRun(r, "launch failed", nil)
		h.recordDuration(r, time.Now())
		return h.notice("Code Runner: invalid terminal handle returned by Winc.")
	}
	r.ReadyAt = nowReady()
	if early, ok := h.earlyExit[result.ID]; ok {
		delete(h.earlyExit, result.ID)
		h.rememberRun(r, exitState(early.Exit, false), early.Exit.Code)
		h.recordDuration(r, early.At)
		if !early.Released {
			return h.maybeCapture(result.ID, r, early.Exit, false)
		}
	} else {
		h.active[result.ID] = activeTerminal{Run: r}
		h.rememberRun(r, "running", nil)
	}
	return nil
}
func (h *rpcHost) releaseRun(id uint64) error {
	_, e := h.request("winc/releaseTerminal", map[string]uint64{"id": id})
	return e
}
func (h *rpcHost) exitRun(exit terminalExit) error {
	id := exit.ID
	if v, ok := h.active[id]; ok {
		delete(h.active, id)
		h.recordExit(v.Run, exit, v.Stopping)
		return h.maybeCapture(id, v.Run, exit, v.Stopping)
	}
	// The host sends only process-owned terminal notifications. If exit
	// precedes openTerminal response, retain a small metadata-only record.
	// Hold the handle solely for opt-in failed-run output, until its reply.
	if len(h.earlyExit) >= 64 {
		for tid, old := range h.earlyExit {
			if !old.Released {
				if e := h.releaseRun(tid); e != nil {
					return e
				}
			}
			delete(h.earlyExit, tid)
			break
		}
	}
	hold := len(h.opening) > 0 && h.settings.DiagnosticsEnabled && exit.Code != nil && *exit.Code != 0
	h.earlyExit[id] = earlyTerminalExit{Exit: exit, Released: !hold, At: time.Now()}
	if hold {
		return nil
	}
	return h.releaseRun(id)
}
func (h *rpcHost) stopRun(id uint64) error {
	v, ok := h.active[id]
	if !ok {
		return h.info("Code Runner: this run is already finished.")
	}
	if v.Stopping {
		return h.info("Code Runner: stop already requested.")
	}
	req, e := h.request("winc/killTerminal", map[string]uint64{"id": id})
	if e == nil {
		v.Stopping = true
		h.active[id] = v
		h.stopping[req] = id
	}
	return e
}
func (h *rpcHost) stopPicker() error {
	ids := []uint64{}
	for id, v := range h.active {
		if !v.Stopping {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return h.active[ids[i]].Run.Sequence > h.active[ids[j]].Run.Sequence })
	if len(ids) == 0 {
		if len(h.opening) > 0 {
			return h.info("Code Runner: a terminal is still opening; stop when Winc returns its handle.")
		}
		return h.info("Code Runner: no active run owned by this plugin.")
	}
	if len(ids) == 1 {
		return h.stopRun(ids[0])
	}
	if len(h.filePending) > 0 || len(h.pending) > 0 {
		return h.notice("Code Runner: finish the current choice first.")
	}
	items := []map[string]string{}
	for _, id := range ids {
		v := h.active[id]
		items = append(items, map[string]string{"label": v.Run.Title, "detail": v.Run.Cwd})
	}
	req, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Stop owned run / 选择停止的运行", "items": items})
	if e == nil {
		h.filePending[req] = fileAction{Kind: "stop-picker", TerminalIDs: ids, Settings: h.settings, Root: h.root}
	}
	return e
}
func (h *rpcHost) rerun() error {
	if h.lastRun == nil {
		return h.info("Code Runner: no successful previous launch in this session (or settings/workspace changed).")
	}
	return h.rerunRecord(*h.lastRun)
}
