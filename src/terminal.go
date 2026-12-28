package main

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
)

type terminalRun struct {
	Argv                        []string
	Cwd, Title, Save, Workspace string
	Settings                    runSettings
	Sequence                    uint64
}
type activeTerminal struct {
	Run      terminalRun
	Stopping bool
}

func (h *rpcHost) info(message string) error {
	return h.note("winc/notify", map[string]any{"level": "info", "message": message})
}
func (h *rpcHost) openRun(argv []string, cwd, title, save string) error {
	if len(h.opening)+len(h.active) >= 32 {
		return h.notice("Code Runner: at most 32 owned terminals can run; stop or finish a run first.")
	}
	h.runSequence++
	r := terminalRun{append([]string(nil), argv...), cwd, title, save, h.root, h.settings, h.runSequence}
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
		return h.notice("Code Runner: " + x.Message)
	}
	var result struct {
		ID uint64 `json:"id"`
	}
	if json.Unmarshal(e.Result, &result) != nil || result.ID == 0 {
		return h.notice("Code Runner: invalid terminal handle returned by Winc.")
	}
	// A fast process can exit before openTerminal response is handled.
	if !h.earlyExit[result.ID] {
		h.active[result.ID] = activeTerminal{Run: r}
	} else {
		delete(h.earlyExit, result.ID)
	}
	if r.Workspace == h.root && r.Settings == h.settings && (h.lastRun == nil || r.Sequence > h.lastRun.Sequence) {
		h.lastRun = &r
	}
	return nil
}
func (h *rpcHost) exitRun(id uint64) error {
	if _, ok := h.active[id]; ok {
		delete(h.active, id)
	} else {
		if len(h.earlyExit) >= 64 {
			h.earlyExit = map[uint64]bool{}
		}
		h.earlyExit[id] = true
	}
	// Only a notification from Winc's process-owned terminal channel reaches
	// this method. Retain the completed user's output tab, release its handle.
	_, e := h.request("winc/releaseTerminal", map[string]uint64{"id": id})
	return e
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
	if len(h.opening) > 0 {
		return h.info("Code Runner: a run is still opening; wait for the terminal before rerunning.")
	}
	if h.lastRun == nil {
		return h.info("Code Runner: no successful previous launch in this session (or settings/workspace changed).")
	}
	last := h.lastRun
	if last.Workspace != h.root || last.Settings != h.settings {
		return h.notice("Code Runner: workspace/settings changed; run again with the current configuration.")
	}
	// Reject duplicate rerun while the previous run is still executing.
	for _, v := range h.active {
		if v.Run.Sequence == last.Sequence {
			return h.info("Code Runner: the last run is still active. Stop it or wait before rerunning.")
		}
	}
	// Selection snapshots are intentional repeats; exact sbt marker launches
	// preserve their source digest so changed declarations fail closed.
	if last.Save == "none" && strings.HasPrefix(last.Title, "Selection: ") {
		lastTitle := "Selection: " + filepath.Base(strings.TrimPrefix(last.Title, "Selection: "))
		return h.openRun(last.Argv, last.Cwd, lastTitle, last.Save)
	}
	return h.openRun(last.Argv, last.Cwd, last.Title, last.Save)
}
