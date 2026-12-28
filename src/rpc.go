package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Winc 0.4.0 code-plugin protocol, JSON-RPC 2.0 Content-Length framing.
// No filesystem reads of source are needed to decorate: use editor snapshots.
const maxSource = 4 * 1024 * 1024
const maxFrame = 32 * 1024 * 1024
const maxDocuments = 64
const maxCached = 16 * 1024 * 1024
const maxCachedEntries = 8000
const maxCachedEntryBytes = 2 * 1024 * 1024
const maxChangeWork = 64 * 1024 * 1024
const maxChangesPerMessage = 256

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}
type place struct {
	Path   string          `json:"path"`
	Remote json.RawMessage `json:"remote"`
}
type runSettings struct {
	SbtExecutable        string `json:"sbtExecutable"`
	SbtJavaHome          string `json:"sbtJavaHome"`
	ProjectExecutables   string `json:"projectExecutables"`
	SbtProjectRules      string `json:"sbtProjectRules"`
	ProjectID            string `json:"projectId"`
	ProgramArgs          string `json:"programArgs"`
	ForceUTF8            bool   `json:"forceUTF8"`
	TerminalChoice       bool   `json:"terminalChoice"`
	DefaultProfile       string `json:"defaultProfile"`
	ScalaProfile         string `json:"scalaProfile"`
	WorkingDirectory     string `json:"workingDirectory"`
	CustomDirectory      string `json:"customDirectory"`
	CustomExecutors      string `json:"customExecutors"`
	ProjectArgs          string `json:"projectArgs"`
	ProjectToolArgs      string `json:"projectToolArgs"`
	NamedProjectTasks    string `json:"namedProjectTasks"`
	ProjectOverrides     string `json:"projectOverrides"`
	LanguageOverrides    string `json:"languageOverrides"`
	NamedTemplates       string `json:"namedTemplates"`
	FileRules            string `json:"fileRules"`
	CCompiler            string `json:"cCompiler"`
	CPPCompiler          string `json:"cppCompiler"`
	ShowExecutionSummary bool   `json:"showExecutionSummary"`
	DiagnosticsEnabled   bool   `json:"diagnosticsEnabled"`
}

func decodeSettings(raw json.RawMessage) runSettings {
	s := runSettings{ForceUTF8: true, DefaultProfile: "auto", ScalaProfile: "scala-sbt", WorkingDirectory: "file"}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

type initParams struct {
	Settings  json.RawMessage `json:"settings"`
	Workspace place           `json:"workspace"`
	Locale    string          `json:"locale"`
}
type openDocument struct {
	Document uint64          `json:"document"`
	Revision uint64          `json:"revision"`
	Path     string          `json:"path"`
	Remote   json.RawMessage `json:"remote"`
	Text     *string         `json:"text"`
}
type point struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}
type textChange struct {
	Start point  `json:"start"`
	End   point  `json:"end"`
	Text  string `json:"text"`
}
type changedDocument struct {
	Document     uint64       `json:"document"`
	Revision     uint64       `json:"revision"`
	BaseRevision *uint64      `json:"baseRevision"`
	Text         *string      `json:"text"`
	Changes      []textChange `json:"changes"`
}
type clickParams struct {
	Document uint64 `json:"document"`
	Revision uint64 `json:"revision"`
	Line     int    `json:"line"`
	ID       string `json:"id"`
	Item     string `json:"item"`
}
type decoration struct {
	Line    int    `json:"line"`
	Text    string `json:"text"`
	Icon    string `json:"icon,omitempty"`
	ID      string `json:"id"`
	Tooltip string `json:"tooltip"`
	Color   string `json:"color"`
}
type choice struct {
	Entry    Entry
	WithArgs bool
	Route    sbtRoute
}
type docState struct {
	path      string
	text      string
	revision  uint64
	valid     bool
	entries   []Entry
	parsed    bool
	scanErr   error
	digest    string
	visible   bool
	route     sbtRoute
	routeHash string
}
type pendingInput struct {
	click    clickParams
	root     string
	settings runSettings
}
type rpcHost struct {
	out                io.Writer
	root               string
	executable         string
	locale             string
	settings           runSettings
	docs               map[uint64]*docState
	pending            map[uint64]pendingInput
	filePending        map[uint64]fileAction
	opening            map[uint64]terminalRun
	active             map[uint64]activeTerminal
	stopping           map[uint64]uint64
	earlyExit          map[uint64]earlyTerminalExit
	history            []historyRecord
	historyFloor       uint64
	captures           map[uint64]diagnosticCapture
	diagnosticSequence uint64
	errors             []runDiagnostic
	errorRoot          string
	lastRun            *terminalRun
	runSequence        uint64

	next uint64
}

func newHost(out io.Writer, exe string) *rpcHost {
	return &rpcHost{out: out, executable: exe, settings: runSettings{ForceUTF8: true}, docs: map[uint64]*docState{}, pending: map[uint64]pendingInput{}, filePending: map[uint64]fileAction{}, opening: map[uint64]terminalRun{}, active: map[uint64]activeTerminal{}, stopping: map[uint64]uint64{}, earlyExit: map[uint64]earlyTerminalExit{}, captures: map[uint64]diagnosticCapture{}}
}
func isLocal(p string, remote json.RawMessage) bool {
	return filepath.IsAbs(p) && (len(remote) == 0 || string(remote) == "null")
}
func (h *rpcHost) emit(m map[string]any) error {
	m["jsonrpc"] = "2.0"
	b, e := json.Marshal(m)
	if e != nil {
		return e
	}
	if _, e = fmt.Fprintf(h.out, "Content-Length: %d\r\n\r\n", len(b)); e != nil {
		return e
	}
	_, e = h.out.Write(b)
	return e
}
func (h *rpcHost) note(method string, params any) error {
	return h.emit(map[string]any{"method": method, "params": params})
}
func (h *rpcHost) request(method string, params any) (uint64, error) {
	h.next++
	return h.next, h.emit(map[string]any{"id": h.next, "method": method, "params": params})
}
func (h *rpcHost) notice(message string) error {
	return h.note("winc/notify", map[string]any{"level": "error", "message": message})
}
func markerID(id, rev uint64, index int, args bool, routeHash, digest string) string {
	return fmt.Sprintf("%d:%d:%d:%t:%s:%s", id, rev, index, args, routeHash[:16], digest[:16])
}
func (d *docState) invalidateScan() {
	d.entries = nil
	d.parsed = false
	d.scanErr = nil
	d.digest = ""
	d.visible = false
	d.route = sbtRoute{}
	d.routeHash = ""
}
func (h *rpcHost) parsedEntries(d *docState) ([]Entry, error) {
	if d.parsed {
		return d.entries, d.scanErr
	}
	d.parsed = true
	entries, e := scanEntries(d.text)
	if e != nil {
		d.scanErr = e
		return nil, e
	}
	count, bytes := len(entries), 0
	for _, v := range entries {
		bytes += len(v.Class) + 32
	}
	for _, other := range h.docs {
		if other == d {
			continue
		}
		count += len(other.entries)
		for _, v := range other.entries {
			bytes += len(v.Class) + 32
		}
	}
	if count > maxCachedEntries || bytes > maxCachedEntryBytes {
		d.scanErr = errors.New("Scala session entry cache budget exceeded; close/reopen a document")
		return nil, d.scanErr
	}
	d.entries = entries
	if len(entries) > 0 {
		d.digest = sourceHash(d.text)
	}
	return entries, nil
}
func (h *rpcHost) decorations(id uint64, d *docState) error {
	d.visible = false
	d.route = sbtRoute{}
	d.routeHash = ""
	items := []decoration{}
	if d.valid && len(d.text) <= maxSource && h.isSbt(d.path) {
		if route, e := h.settings.sbtRoute(h.root, d.path); e == nil {
			entries, e := h.parsedEntries(d)
			if e == nil && len(entries) > 0 {
				d.visible = true
				d.route = route
				d.routeHash = sourceHash(route.Root + "\x00" + route.ProjectID + "\x00" + route.Scope + "\x00" + route.Reason)
				items = make([]decoration, 0, len(entries)*2)
				// Entries are already source ordered, so neighboring entries
				// suffice for the same-line label without a separate map.
				for i, entry := range entries {
					multi := i > 0 && entries[i-1].Line == entry.Line || i+1 < len(entries) && entries[i+1].Line == entry.Line
					for _, args := range []bool{false, true} {
						label, icon := "Run", "winc:run"
						if args {
							label, icon = "Run + Args", ""
						}
						if multi {
							label += " " + entry.Class
						}
						key := markerID(id, d.revision, i, args, d.routeHash, d.digest)
						items = append(items, decoration{Line: entry.Line, Text: label, Icon: icon, ID: key, Tooltip: label + " " + entry.Class + " (sbt " + sbtProjectLabel(route.ProjectID) + " / " + route.Scope + ")", Color: "accent"})
					}
				}
			}
		}
	}
	return h.note("winc/setDecorations", map[string]any{"document": id, "revision": d.revision, "items": items})
}
func (h *rpcHost) memoryOK(id uint64, text string) bool {
	if len(text) > maxSource {
		return false
	}
	total := len(text)
	for k, d := range h.docs {
		if k != id {
			total += len(d.text)
		}
	}
	return total <= maxCached && (len(h.docs) < maxDocuments || h.docs[id] != nil)
}
func (h *rpcHost) setWorkspace(p place) error {
	root := ""
	if isLocal(p.Path, p.Remote) {
		root = filepath.Clean(p.Path)
	}
	if h.root == root {
		return nil
	}
	// Pending dialog answers are no longer valid in another project.
	h.pending = map[uint64]pendingInput{}
	h.filePending = map[uint64]fileAction{}
	h.clearHistory()
	h.errors = nil
	h.errorRoot = ""
	h.diagnosticSequence = 0
	h.root = root
	for id, d := range h.docs {
		if e := h.decorations(id, d); e != nil {
			return e
		}
	}
	return nil
}

// Winc incremental ranges are 1-based Unicode scalar columns, in the document
// before each successive edit. Exclude the CR/LF from a line's valid positions.
func byteOffset(text string, p point) (int, bool) {
	if p.Line < 1 || p.Column < 1 {
		return 0, false
	}
	start := 0
	for line := 1; line < p.Line; line++ {
		i := strings.IndexByte(text[start:], '\n')
		if i < 0 {
			return 0, false
		}
		start += i + 1
	}
	end := len(text)
	if i := strings.IndexByte(text[start:], '\n'); i >= 0 {
		end = start + i
	}
	if end > start && text[end-1] == '\r' {
		end--
	}
	off := start
	for col := 1; col < p.Column; col++ {
		if off >= end {
			return 0, false
		}
		_, n := utf8.DecodeRuneInString(text[off:end])
		off += n
	}
	return off, off <= end
}
func applyChanges(old string, changes []textChange) (string, bool) {
	if len(changes) > maxChangesPerMessage {
		return "", false
	}
	v := old
	work := 0
	for _, c := range changes {
		work += len(v) + len(c.Text)
		if work > maxChangeWork {
			return "", false
		}
		a, ok := byteOffset(v, c.Start)
		if !ok {
			return "", false
		}
		b, ok := byteOffset(v, c.End)
		if !ok || b < a || len(v)-(b-a)+len(c.Text) > maxSource {
			return "", false
		}
		v = v[:a] + c.Text + v[b:]
	}
	return v, true
}
func localScalaDocument(path string, remote json.RawMessage) bool {
	return isLocal(path, remote) && fileExt(path) == "scala"
}
func (h *rpcHost) clearDocument(id, revision uint64) error {
	delete(h.docs, id)
	return h.note("winc/setDecorations", map[string]any{"document": id, "revision": revision, "items": []decoration{}})
}
func (h *rpcHost) onOpen(p openDocument) error {
	if !localScalaDocument(p.Path, p.Remote) {
		return h.clearDocument(p.Document, p.Revision)
	}
	if len(h.docs) >= maxDocuments && h.docs[p.Document] == nil {
		return h.clearDocument(p.Document, p.Revision)
	}
	// Retain bounded Scala metadata if the snapshot was too large; a
	// subsequent full snapshot can recover without reconstructing edits.
	d := &docState{path: filepath.Clean(p.Path), revision: p.Revision}
	if p.Text != nil && h.memoryOK(p.Document, *p.Text) {
		d.text = *p.Text
		d.valid = true
	}
	h.docs[p.Document] = d
	return h.decorations(p.Document, d)
}
func (h *rpcHost) onChange(p changedDocument) error {
	d := h.docs[p.Document]
	if d == nil || p.Revision < d.revision {
		return nil
	}
	var text string
	valid := false
	if p.Text != nil {
		text, valid = *p.Text, true
	} else if d.valid && p.BaseRevision != nil && *p.BaseRevision == d.revision {
		text, valid = applyChanges(d.text, p.Changes)
	}
	d.revision = p.Revision
	valid = valid && h.memoryOK(p.Document, text)
	if !valid || !d.valid || text != d.text {
		d.invalidateScan()
	}
	d.valid = valid
	if valid {
		d.text = text
	} else {
		d.text = ""
	}
	return h.decorations(p.Document, d)
}
func (h *rpcHost) lookup(p clickParams) (*docState, choice, bool) {
	d := h.docs[p.Document]
	if d == nil || !d.valid || !d.visible || d.revision != p.Revision || p.Item != "" || len(p.ID) > 160 {
		return nil, choice{}, false
	}
	parts := strings.Split(p.ID, ":")
	if len(parts) != 6 {
		return nil, choice{}, false
	}
	index, e := strconv.Atoi(parts[2])
	if e != nil || index < 0 || index >= len(d.entries) {
		return nil, choice{}, false
	}
	args, e := strconv.ParseBool(parts[3])
	if e != nil {
		return nil, choice{}, false
	}
	entry := d.entries[index]
	if entry.Line != p.Line || p.ID != markerID(p.Document, p.Revision, index, args, d.routeHash, d.digest) {
		return nil, choice{}, false
	}
	if !h.isSbt(d.path) {
		return nil, choice{}, false
	}
	if route, e := h.settings.sbtRoute(h.root, d.path); e != nil || route != d.route {
		return nil, choice{}, false
	}
	return d, choice{Entry: entry, WithArgs: args, Route: d.route}, true
}
func (h *rpcHost) launch(p clickParams, args string) error {
	d, c, ok := h.lookup(p)
	if !ok {
		return h.notice("Code Runner/sbt: stale Run marker or invalid sbt project; click the current marker again.")
	}
	if _, err := parseProgramArgs(args); err != nil {
		return h.notice("Code Runner/sbt: " + err.Error())
	}
	// Launch the same bundled native helper through Winc's terminal. It checks
	// the selected main and saved source digest again AFTER Winc saves documents.
	root := c.Route.Root
	argv := []string{h.executable, "--mode=run", "--file", d.path, "--root", root, "--project=" + c.Route.ProjectID, "--scope=" + c.Route.Scope, "--entry=" + c.Entry.Class, "--line=" + strconv.Itoa(c.Entry.Line), "--source-sha256=" + d.digest, "--args=" + args, "--utf8=" + strconv.FormatBool(h.settings.ForceUTF8)}
	return h.openRun(argv, root, "sbt: "+c.Entry.Class, "all")
}
func (h *rpcHost) onClick(p clickParams) error {
	_, c, ok := h.lookup(p)
	if !ok {
		return h.notice("Code Runner/sbt: stale Run marker or invalid project; click the current marker again.")
	}
	if c.WithArgs {
		if len(h.pending) > 0 || len(h.filePending) > 0 {
			return nil
		} // Winc can display one plugin input dialog at once.
		id, e := h.request("winc/showInput", map[string]any{"title": "Run " + c.Entry.Class + " with arguments", "value": h.settings.ProgramArgs, "placeholder": "--xlen 64 --name \"My design\""})
		if e == nil {
			h.pending[id] = pendingInput{click: p, root: h.root, settings: h.settings}
		}
		return e
	}
	return h.launch(p, h.settings.ProgramArgs)
}
func (h *rpcHost) onResponse(e rpcEnvelope) error {
	var id uint64
	if json.Unmarshal(e.ID, &id) != nil {
		return nil
	}
	if capture, ok := h.captures[id]; ok {
		delete(h.captures, id)
		return h.captureResponse(capture, e)
	}
	if run, ok := h.opening[id]; ok {
		delete(h.opening, id)
		return h.handleOpenResponse(run, e)
	}
	if terminal, ok := h.stopping[id]; ok {
		delete(h.stopping, id)
		if len(e.Error) > 0 && string(e.Error) != "null" {
			if v, ok := h.active[terminal]; ok {
				v.Stopping = false
				h.active[terminal] = v
			}
			return h.notice("Code Runner: Winc could not stop the selected terminal.")
		}
		return nil
	}
	if p, ok := h.filePending[id]; ok {
		delete(h.filePending, id)
		return h.fileResponse(p, e)
	}
	p, ok := h.pending[id]
	if ok {
		delete(h.pending, id)
		if len(e.Error) > 0 && string(e.Error) != "null" {
			return nil
		}
		var result struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(e.Result, &result) != nil || result.Value == nil {
			return nil
		}
		if p.root != h.root || p.settings != h.settings {
			return h.notice("Code Runner/sbt: project/settings changed; click Run + Args again.")
		}
		return h.launch(p.click, *result.Value)
	}
	// Winc openTerminal errors are visible to the user; report a concise error
	// rather than silently starting another command. Release acknowledgments
	// are empty objects and need no further work.
	if len(e.Error) > 0 && string(e.Error) != "null" {
		var v struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &v) == nil && v.Message != "" {
			return h.notice("Code Runner/sbt: " + v.Message)
		}
	}
	return nil
}
func (h *rpcHost) handle(e rpcEnvelope) error {
	if e.JSONRPC != "2.0" {
		return nil
	}
	if e.Method == "" {
		return h.onResponse(e)
	}
	switch e.Method {
	case "winc/initialize":
		var p initParams
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		h.settings = decodeSettings(p.Settings)
		h.locale = p.Locale
		return h.setWorkspace(p.Workspace)
	case "winc/settingsChanged":
		var p struct {
			Settings json.RawMessage `json:"settings"`
		}
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		newSettings := decodeSettings(p.Settings)
		if newSettings != h.settings {
			h.clearHistory()
			h.diagnosticSequence = 0
			if len(h.errors) > 0 {
				if e := h.clearProblems(false); e != nil {
					return e
				}
			}
		}
		h.settings = newSettings
		for id, d := range h.docs {
			if e := h.decorations(id, d); e != nil {
				return e
			}
		}
		return nil
	case "winc/workspaceChanged":
		var p place
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		return h.setWorkspace(p)
	case "winc/documentOpened":
		var p openDocument
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		return h.onOpen(p)
	case "winc/documentChanged":
		var p changedDocument
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		return h.onChange(p)
	case "winc/documentClosed":
		var p struct {
			Document uint64 `json:"document"`
		}
		if json.Unmarshal(e.Params, &p) == nil {
			delete(h.docs, p.Document)
		}
		return nil
	case "winc/action":
		var p actionParams
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		return h.onAction(p)
	case "winc/decorationClicked":
		var p clickParams
		if json.Unmarshal(e.Params, &p) != nil {
			return nil
		}
		return h.onClick(p)
	case "winc/terminalExited":
		var p terminalExit
		if json.Unmarshal(e.Params, &p) != nil || p.ID == 0 {
			return nil
		}
		return h.exitRun(p)
	default:
		if len(e.ID) > 0 {
			return h.emit(map[string]any{"id": e.ID, "error": map[string]any{"code": -32601, "message": "Method not found"}})
		}
		return nil
	}
}
func readFrame(r *bufio.Reader) ([]byte, error) {
	size := -1
	for count := 0; count < 32; count++ {
		line, e := r.ReadString('\n')
		if e != nil {
			return nil, e
		}
		if len(line) > 8192 {
			return nil, errors.New("RPC header too long")
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if size < 0 || size > maxFrame {
				return nil, errors.New("invalid RPC frame length")
			}
			body := make([]byte, size)
			_, e = io.ReadFull(r, body)
			return body, e
		}
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "Content-Length") {
			if size != -1 {
				return nil, errors.New("duplicate RPC length")
			}
			size, e = strconv.Atoi(strings.TrimSpace(value))
			if e != nil {
				return nil, e
			}
		}
	}
	return nil, errors.New("too many RPC headers")
}

type documentEnvelopeMeta struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  struct {
		Document uint64          `json:"document"`
		Revision uint64          `json:"revision"`
		Path     string          `json:"path"`
		Remote   json.RawMessage `json:"remote"`
	} `json:"params"`
}

func (h *rpcHost) documentFrame(body []byte) (bool, error) {
	var meta documentEnvelopeMeta
	if json.Unmarshal(body, &meta) != nil || meta.JSONRPC != "2.0" {
		return false, nil
	}
	p := meta.Params
	switch meta.Method {
	case "winc/documentOpened":
		if !localScalaDocument(p.Path, p.Remote) {
			return true, h.clearDocument(p.Document, p.Revision)
		}
		if len(h.docs) >= maxDocuments && h.docs[p.Document] == nil {
			return true, h.clearDocument(p.Document, p.Revision)
		}
		var msg struct {
			Params openDocument `json:"params"`
		}
		if json.Unmarshal(body, &msg) != nil {
			return true, nil
		}
		return true, h.onOpen(msg.Params)
	case "winc/documentChanged":
		if d := h.docs[p.Document]; d == nil || p.Revision < d.revision {
			return true, nil
		}
		var msg struct {
			Params changedDocument `json:"params"`
		}
		if json.Unmarshal(body, &msg) != nil {
			return true, nil
		}
		return true, h.onChange(msg.Params)
	}
	return false, nil
}
func serveRPC(in io.Reader, out io.Writer) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	host := newHost(out, exe)
	r := bufio.NewReader(in)
	for {
		body, e := readFrame(r)
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		if handled, e := host.documentFrame(body); handled {
			if e != nil {
				return e
			}
			continue
		}
		var m rpcEnvelope
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		if e = host.handle(m); e != nil {
			return e
		}
	}
}
