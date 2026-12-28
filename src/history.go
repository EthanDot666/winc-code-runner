package main

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

const historyCountLimit = 20
const historyBytesLimit = 256 * 1024

type terminalExit struct {
	ID     uint64 `json:"id"`
	Code   *int   `json:"code"`
	Signal string `json:"signal"`
}
type earlyTerminalExit struct {
	Exit     terminalExit
	Released bool
	At       time.Time
}
type historyRecord struct {
	Run      terminalRun
	Status   string
	Exit     *int
	Duration time.Duration
	Finished bool
}

func runBytes(r terminalRun) int {
	n := len(r.Cwd) + len(r.Title) + len(r.Save) + len(r.Workspace) + len(r.Settings.FileRules) + len(r.Settings.LanguageOverrides) + len(r.Settings.NamedTemplates) + len(r.Settings.CustomExecutors) + len(r.Settings.ProgramArgs) + len(r.Settings.ProjectArgs) + len(r.Settings.ProjectToolArgs) + len(r.Settings.ProjectOverrides) + len(r.Settings.NamedProjectTasks) + len(r.Settings.SbtProjectRules) + len(r.Settings.SbtExecutable) + len(r.Settings.SbtJavaHome) + len(r.Settings.ProjectExecutables) + len(r.Settings.CustomDirectory) + 512
	for _, a := range r.Argv {
		n += len(a) + 24
	}
	return n
}
func (h *rpcHost) rememberRun(r terminalRun, status string, code *int) {
	if r.Sequence <= h.historyFloor || r.Workspace != h.root || r.Settings != h.settings {
		return
	}
	h.history = append(h.history, historyRecord{Run: r, Status: status, Exit: code})
	sort.Slice(h.history, func(i, j int) bool { return h.history[i].Run.Sequence > h.history[j].Run.Sequence })
	bytes := 0
	keep := 0
	for _, v := range h.history {
		size := runBytes(v.Run)
		if keep >= historyCountLimit || bytes+size > historyBytesLimit {
			break
		}
		keep++
		bytes += size
	}
	// Zero discarded entries so underlying slices don't retain older selection
	// snapshots/argv after pruning.
	for i := keep; i < len(h.history); i++ {
		h.history[i] = historyRecord{}
	}
	h.history = h.history[:keep]
	if len(h.history) > 0 {
		last := h.history[0].Run
		h.lastRun = &last
	} else {
		h.lastRun = nil
	}
}
func (h *rpcHost) recordExit(r terminalRun, e terminalExit, stopped bool) {
	h.recordDuration(r, time.Now())
	state := exitState(e, stopped)
	for i := range h.history {
		if h.history[i].Run.Sequence == r.Sequence {
			h.history[i].Status = state
			h.history[i].Exit = e.Code
			break
		}
	}
}
func (h *rpcHost) recordDuration(r terminalRun, at time.Time) {
	for i := range h.history {
		if h.history[i].Run.Sequence == r.Sequence && !r.RequestedAt.IsZero() {
			h.history[i].Duration = at.Sub(r.RequestedAt)
			h.history[i].Finished = true
			break
		}
	}
}
func exitState(e terminalExit, stopped bool) string {
	if stopped || e.Signal != "" {
		return "stopped"
	}
	if e.Code == nil {
		return "finished"
	}
	if *e.Code == 0 {
		return "success"
	}
	return "failed"
}
func (h *rpcHost) clearHistory() {
	for i := range h.history {
		h.history[i] = historyRecord{}
	}
	h.history = nil
	h.lastRun = nil
	h.historyFloor = h.runSequence
}
func (h *rpcHost) historyPicker() error {
	if len(h.filePending) > 0 || len(h.pending) > 0 {
		return h.notice("Code Runner: finish the current choice first.")
	}
	if len(h.history) == 0 {
		return h.info("Code Runner: no session run history.")
	}
	items := []map[string]string{}
	a := fileAction{Kind: "history-picker", Root: h.root, Settings: h.settings}
	for _, v := range h.history {
		state := v.Status
		if state == "success" && runFlag(v.Run.Argv, "mode") == "run" && runFlag(v.Run.Argv, "entry") == "" {
			// The legacy in-terminal sbt picker can exit zero on cancellation.
			// Stable Winc supplies the terminal exit only, not the picker result.
			state = "exited"
		}
		if v.Exit != nil {
			// Host observes the helper/launcher, not a nested JVM, shell or compiler.
			state = fmt.Sprintf("%s (terminal exit %d)", state, *v.Exit)
		}
		kind := runFlag(v.Run.Argv, "profile")
		if kind == "" {
			kind = runFlag(v.Run.Argv, "mode")
		}
		start := v.Run.RequestedAt
		if start.IsZero() {
			start = v.Run.ReadyAt
		}
		detail := start.Format("15:04:05") + " · " + kind
		if v.Finished {
			detail += " · observed " + elapsedText(v.Duration)
		}
		detail += " · " + v.Run.Cwd
		items = append(items, map[string]string{"label": v.Run.Title + " · " + state, "detail": detail})
		a.HistorySequences = append(a.HistorySequences, v.Run.Sequence)
	}
	req, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Recent launches / 会话运行记录", "items": items})
	if e == nil {
		h.filePending[req] = a
	}
	return e
}
func (h *rpcHost) rerunSequence(seq uint64) error {
	for _, v := range h.history {
		if v.Run.Sequence == seq {
			return h.rerunRecord(v.Run)
		}
	}
	return h.info("Code Runner: that run is no longer in this session history.")
}
func (h *rpcHost) rerunRecord(r terminalRun) error {
	if len(h.opening) > 0 {
		return h.info("Code Runner: a run is still opening; wait for the terminal before rerunning.")
	}
	if r.Sequence <= h.historyFloor || r.Workspace != h.root || r.Settings != h.settings {
		return h.notice("Code Runner: workspace/settings changed; run again with the current configuration.")
	}
	for _, v := range h.active {
		if v.Run.Sequence == r.Sequence || (v.Run.Cwd == r.Cwd && v.Run.Save == r.Save && slices.Equal(v.Run.Argv, r.Argv)) {
			return h.info("Code Runner: this run is still active. Stop it or wait before rerunning.")
		}
	}
	return h.openRun(r.Argv, r.Cwd, r.Title, r.Save)
}

// A timestamp taken after the host returns its terminal handle is used as
// a conservative cutoff for on-disk source changes before diagnostic capture.
func nowReady() time.Time { return time.Now() }
