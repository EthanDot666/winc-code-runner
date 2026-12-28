package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const diagnosticOutputLimit = 128 * 1024
const diagnosticCountLimit = 100
const diagnosticFileLimit = 24
const diagnosticSourceBudget = 16 * 1024 * 1024

type runDiagnostic struct {
	Path, Message, Severity, Code string
	Line, Column                  int
	Modified                      time.Time
	Size                          int64
}
type diagnosticItem struct {
	Start    point  `json:"start"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Code     string `json:"code,omitempty"`
}
type diagnosticFile struct {
	Path  string           `json:"path"`
	Items []diagnosticItem `json:"items"`
}
type diagnosticCapture struct {
	Terminal uint64
	Run      terminalRun
}

var ansiEscape = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
var cLocation = regexp.MustCompile(`^(.+?):([0-9]+):([0-9]+):\s*(fatal error|error|warning|note):\s*(.+)$`)
var goLocation = regexp.MustCompile(`^(.+?\.go):([0-9]+):([0-9]+):\s*(.+)$`)
var rustMessage = regexp.MustCompile(`^(error|warning)(?:\[([A-Z][0-9]+)\])?:\s*(.+)$`)
var rustLocation = regexp.MustCompile(`^\s*-->\s*(.+?):([0-9]+):([0-9]+)\s*$`)
var pythonLocation = regexp.MustCompile(`^\s*File "([^"]+)", line ([0-9]+)(?:, in .*)?\s*$`)
var pythonError = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.]*(?:Error|Exception|Interrupt))(?::\s*(.*))?\s*$`)

func runFlag(argv []string, key string) string {
	prefix := "--" + key + "="
	for i, a := range argv {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
		if a == "--"+key && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}
func diagnosticKind(r terminalRun) string {
	if r.Save == "none" {
		return ""
	} // ephemeral selection has no reliable file location
	mode, id := runFlag(r.Argv, "mode"), runFlag(r.Argv, "profile")
	if mode == "project" {
		switch id {
		case "cargo":
			return "rust"
		case "go":
			return "go"
		case "make":
			return "c"
		case "sbt", "maven", "maven-wrapper", "gradle", "gradle-wrapper":
			return "jvm"
		}
	} else if mode == "run" && fileExt(runFlag(r.Argv, "file")) == "scala" {
		return "jvm"
	} else if mode == "generic" {
		switch id {
		case "c", "cpp":
			return "c"
		case "go", "rust", "python":
			return id
		case "java", "scala-cli":
			return "jvm"
		}
	}
	return ""
}
func diagnosticRoot(r terminalRun) string {
	if r.Workspace != "" {
		return r.Workspace
	}
	return runFlag(r.Argv, "root")
}
func cleanMessage(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) {
			continue
		}
		if n >= 300 {
			b.WriteString("…")
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
func parseOrdinal(v string) int {
	i, e := strconv.Atoi(v)
	if e != nil || i < 1 || i > 1000000 {
		return 0
	}
	return i
}
func allowedDiagnosticExtension(kind, file string) bool {
	switch kind {
	case "c":
		return contains([]string{"c", "cpp", "cc", "cxx", "h", "hpp", "hh", "hxx"}, fileExt(file))
	case "go":
		return fileExt(file) == "go"
	case "rust":
		return fileExt(file) == "rs"
	case "python":
		return fileExt(file) == "py"
	case "jvm":
		return contains([]string{"scala", "sc", "java"}, fileExt(file))
	}
	return false
}

// Parsing stores only bounded diagnostics, never terminal text or source lines.
// Compiler-derived paths are restricted to regular source files in the run's
// workspace (both lexical and real path) before any content is read.
func parseRunDiagnostics(r terminalRun, output string) []runDiagnostic {
	kind := diagnosticKind(r)
	root := diagnosticRoot(r)
	cwd := r.Cwd
	if actual := runFlag(r.Argv, "cwd"); filepath.IsAbs(actual) {
		cwd = actual
	}
	if kind == "" || !filepath.IsAbs(root) || r.ReadyAt.IsZero() {
		return nil
	}
	if len(output) > diagnosticOutputLimit {
		output = output[len(output)-diagnosticOutputLimit:]
		if i := strings.IndexByte(output, '\n'); i >= 0 {
			output = output[i+1:]
		} else {
			return nil
		}
	}
	output = ansiEscape.ReplaceAllString(output, "")
	lines := strings.SplitSeq(strings.ReplaceAll(output, "\r", ""), "\n")
	raw := []runDiagnostic{}
	keyset := map[string]bool{}
	add := func(path, l, c, severity, message, code string) {
		if len(raw) >= diagnosticCountLimit {
			return
		}
		path = strings.TrimSpace(path)
		if len(path) > 4096 || path == "" || strings.IndexFunc(path, unicode.IsControl) >= 0 {
			return
		}
		line, col := parseOrdinal(l), parseOrdinal(c)
		if line == 0 || col == 0 {
			return
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		path = filepath.Clean(path)
		if !underRoot(root, path) || !allowedDiagnosticExtension(kind, path) || verifySourceScope(root, path) != nil {
			return
		}
		info, e := os.Stat(path)
		if e != nil || !info.Mode().IsRegular() || info.Size() > maxSource || info.ModTime().After(r.ReadyAt) {
			return
		}
		message = cleanMessage(message)
		if message == "" {
			return
		}
		if severity == "fatal error" {
			severity = "error"
		}
		if severity == "note" {
			severity = "info"
		}
		k := fmt.Sprintf("%s:%d:%d:%s:%s", path, line, col, severity, message)
		if keyset[k] {
			return
		}
		keyset[k] = true
		raw = append(raw, runDiagnostic{path, message, severity, code, line, col, info.ModTime(), info.Size()})
	}
	var jvm jvmParser
	pendingRust := []string(nil)
	pythonPath, pythonLine := "", ""
	for line := range lines {
		if len(raw) >= diagnosticCountLimit {
			break
		}
		if len(line) > 8192 {
			if kind == "jvm" {
				jvm.flush(add)
			}
			continue
		}
		switch kind {
		case "jvm":
			jvm.feed(line, add)
		case "c":
			if m := cLocation.FindStringSubmatch(line); m != nil {
				add(m[1], m[2], m[3], m[4], m[5], "")
			}
		case "go":
			if m := goLocation.FindStringSubmatch(line); m != nil {
				add(m[1], m[2], m[3], "error", m[4], "")
			}
		case "rust":
			if m := rustMessage.FindStringSubmatch(line); m != nil {
				pendingRust = m
				continue
			}
			if m := rustLocation.FindStringSubmatch(line); m != nil && pendingRust != nil {
				add(m[1], m[2], m[3], pendingRust[1], pendingRust[3], pendingRust[2])
				pendingRust = nil
			}
		case "python":
			if m := pythonLocation.FindStringSubmatch(line); m != nil {
				// Remember the last in-workspace Python frame, not stdlib/site-packages.
				p := m[1]
				if !filepath.IsAbs(p) {
					p = filepath.Join(cwd, p)
				}
				p = filepath.Clean(p)
				if underRoot(root, p) && allowedDiagnosticExtension(kind, p) && verifySourceScope(root, p) == nil {
					pythonPath, pythonLine = p, m[2]
				}
				continue
			}
			if m := pythonError.FindStringSubmatch(line); m != nil && pythonPath != "" {
				add(pythonPath, pythonLine, "1", "error", strings.TrimSpace(m[1]+": "+m[2]), m[1])
				pythonPath, pythonLine = "", ""
			}
		}
	}
	if kind == "jvm" {
		jvm.flush(add)
	}
	// Map reported columns only on unambiguous ASCII lines, otherwise use the
	// line start: compilers disagree on byte/display/Unicode columns. Verify
	// source line exists, reject edited files, and cap aggregate file reads.
	byFile := map[string][]int{}
	order := []string{}
	for i, d := range raw {
		if _, ok := byFile[d.Path]; !ok {
			if len(order) >= diagnosticFileLimit {
				continue
			}
			order = append(order, d.Path)
		}
		byFile[d.Path] = append(byFile[d.Path], i)
	}
	out := []runDiagnostic{}
	budget := int64(diagnosticSourceBudget)
	for _, path := range order {
		indices := byFile[path]
		if len(indices) == 0 {
			continue
		}
		first := raw[indices[0]]
		if first.Size > budget || !diagnosticStillCurrent(first, root) {
			continue
		}
		budget -= first.Size
		want := map[int][]int{}
		maxLine := 0
		for _, i := range indices {
			n := raw[i].Line
			want[n] = append(want[n], i)
			if n > maxLine {
				maxLine = n
			}
		}
		f, e := os.Open(path)
		if e != nil {
			continue
		}
		scan := bufio.NewScanner(io.LimitReader(f, maxSource))
		scan.Buffer(make([]byte, 4096), 256*1024)
		valid := []runDiagnostic{}
		for n := 1; n <= maxLine && scan.Scan(); n++ {
			list := want[n]
			if len(list) == 0 {
				continue
			}
			line := strings.TrimSuffix(scan.Text(), "\r")
			ascii := utf8.RuneCountInString(line) == len(line) && !strings.ContainsRune(line, '\t')
			for _, i := range list {
				d := raw[i]
				if !ascii {
					d.Column = 1
				} else if d.Column > len(line)+1 {
					d.Column = len(line) + 1
				}
				valid = append(valid, d)
			}
		}
		f.Close()
		if scan.Err() == nil && diagnosticStillCurrent(first, root) {
			out = append(out, valid...)
		}
	}
	return out
}
func diagnosticStillCurrent(d runDiagnostic, root string) bool {
	if !underRoot(root, d.Path) || verifySourceScope(root, d.Path) != nil {
		return false
	}
	info, e := os.Stat(d.Path)
	return e == nil && info.Mode().IsRegular() && info.Size() == d.Size && info.ModTime().Equal(d.Modified)
}
func diagnosticFiles(items []runDiagnostic) []diagnosticFile {
	m := map[string][]diagnosticItem{}
	for _, d := range items {
		m[d.Path] = append(m[d.Path], diagnosticItem{point{d.Line, d.Column}, d.Severity, d.Message, d.Code})
	}
	paths := []string{}
	for path := range m {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	files := []diagnosticFile{}
	for _, p := range paths {
		files = append(files, diagnosticFile{p, m[p]})
	}
	return files
}
func (h *rpcHost) clearProblems(force bool) error {
	had := len(h.errors) > 0
	h.errors = nil
	h.errorRoot = ""
	if had || force {
		return h.note("winc/setDiagnostics", map[string]any{"replace": true, "files": []diagnosticFile{}})
	}
	return nil
}
func (h *rpcHost) maybeCapture(id uint64, r terminalRun, exit terminalExit, stopped bool) error {
	if stopped || exit.Code == nil || *exit.Code == 0 || !h.settings.DiagnosticsEnabled || r.Sequence != h.diagnosticSequence || r.Settings != h.settings || r.Workspace != h.root || diagnosticKind(r) == "" || len(h.captures) >= 4 {
		return h.releaseRun(id)
	}
	req, e := h.request("winc/terminalOutput", map[string]any{"id": id, "limit": diagnosticOutputLimit})
	if e == nil {
		h.captures[req] = diagnosticCapture{id, r}
	}
	return e
}
func (h *rpcHost) captureResponse(c diagnosticCapture, e rpcEnvelope) error {

	if len(e.Error) == 0 || string(e.Error) == "null" {
		if h.settings.DiagnosticsEnabled && c.Run.Sequence == h.diagnosticSequence && c.Run.Settings == h.settings && c.Run.Workspace == h.root {
			var res struct {
				Output    string `json:"output"`
				Truncated bool   `json:"truncated"`
			}
			if json.Unmarshal(e.Result, &res) == nil {
				// No raw output retained. Only extracted bounded locations/messages.
				if res.Truncated {
					if i := strings.IndexByte(res.Output, '\n'); i >= 0 {
						res.Output = res.Output[i+1:]
					} else {
						res.Output = ""
					}
				}
				h.errors = parseRunDiagnostics(c.Run, res.Output)
				h.errorRoot = diagnosticRoot(c.Run)
				if err := h.note("winc/setDiagnostics", map[string]any{"replace": true, "files": diagnosticFiles(h.errors)}); err != nil {
					return err
				}
			}
		}
	}
	return h.releaseRun(c.Terminal)
}
func (h *rpcHost) errorsPicker() error {
	if len(h.filePending) > 0 || len(h.pending) > 0 {
		return h.notice("Code Runner: finish the current choice first.")
	}
	if len(h.errors) == 0 {
		return h.info("Code Runner: no captured errors. Enable run diagnostics in settings; failed supported runs report file locations.")
	}
	items := []map[string]string{}
	action := fileAction{Kind: "errors-picker", Root: h.root, Settings: h.settings, ErrorRoot: h.errorRoot, ErrorSequence: h.diagnosticSequence}
	for _, d := range h.errors {
		if !diagnosticStillCurrent(d, h.errorRoot) {
			continue
		}
		relative, _ := filepath.Rel(h.errorRoot, d.Path)
		items = append(items, map[string]string{"label": fmt.Sprintf("%s:%d:%d · %s", relative, d.Line, d.Column, d.Severity), "detail": d.Message})
		action.Errors = append(action.Errors, d)
	}
	if len(items) == 0 {
		return h.info("Code Runner: diagnostic sources changed; rerun to refresh.")
	}
	req, e := h.request("winc/showPick", map[string]any{"title": "Code Runner · Compiler locations / 错误定位", "items": items})
	if e == nil {
		h.filePending[req] = action
	}
	return e
}
