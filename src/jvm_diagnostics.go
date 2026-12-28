package main

import (
	"regexp"
	"strconv"
	"strings"
)

// These formats require a real compiler location and severity, not a runtime
// stack frame. Scala 3 dotc reports zero-based columns; Scala 2/Zinc/Maven
// locations and javac caret positions are one-based (as Winc expects).
var dottyHeader = regexp.MustCompile(`^--\s+(?:\[([A-Z][0-9]+)\]\s+)?(.+?):\s+(.+?\.(?i:scala|sc|java)):([0-9]+):([0-9]+)(?:\s+-+)?\s*$`)
var jvmBracketLocation = regexp.MustCompile(`^(.+?\.(?i:scala|sc|java)):\[([0-9]+),([0-9]+)\]\s*(.+)$`)
var jvmPlainLocation = regexp.MustCompile(`^(.+?\.(?i:scala|sc|java)):([0-9]+):(?:([0-9]+):)?\s*(?:(?i:(fatal error|error|warning|warn|note)):\s*)?(.*)$`)
var jvmDetailSpaced = regexp.MustCompile(`(?i)^[ \t]*(not found|found|required|symbol|location|reason)[ \t]*:[ \t]*(.+)$`)
var jvmCaret = regexp.MustCompile(`^[ \t]*\^+~*[ \t]*$`)
var jvmDottyMargin = regexp.MustCompile(`^[ \t]*\|[ \t]*(.*)$`)
var jvmSummary = regexp.MustCompile(`(?i)^(?:[0-9]+|one|two|three)\s+(?:errors?|warnings?)\b`)

type diagnosticAdd func(path, l, c, severity, message, code string)
type jvmPending struct {
	path, line, col, severity, header, message, code, prefix string
	explicitColumn, dotty, sawCaret                          bool
	age, details                                             int
}
type jvmParser struct {
	pending *jvmPending
	seen    map[string]bool
}

func compilerPrefix(line string) (body, severity string) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if end := strings.IndexByte(trimmed, ']'); end > 0 && end <= 10 {
			switch strings.ToLower(trimmed[1:end]) {
			case "error":
				severity = "error"
			case "warn", "warning":
				severity = "warning"
			case "info":
				severity = "info"
			case "note":
				severity = "info"
			}
			if severity != "" {
				return strings.TrimPrefix(trimmed[end+1:], " "), severity
			}
		}
	}
	return line, ""
}
func normalizeCompilerSeverity(s string) string {
	switch strings.ToLower(s) {
	case "error", "fatal error":
		return "error"
	case "warning", "warn":
		return "warning"
	case "note", "info":
		return "info"
	}
	return ""
}
func dottyColumn(s string) string {
	n, e := strconv.Atoi(s)
	if e != nil || n < 0 || n >= 1000000 {
		return ""
	}
	return strconv.Itoa(n + 1)
}
func newJVMHeader(body, prefix string) *jvmPending {
	if m := dottyHeader.FindStringSubmatch(body); m != nil {
		typ := strings.ToLower(m[2])
		severity := ""
		if strings.HasSuffix(typ, "error") {
			severity = "error"
		} else if strings.HasSuffix(typ, "warning") {
			severity = "warning"
		} else {
			return nil
		}
		col := dottyColumn(m[5])
		if col == "" || parseOrdinal(m[4]) == 0 {
			return nil
		}
		return &jvmPending{path: m[3], line: m[4], col: col, severity: severity, header: cleanMessage(m[2]), message: cleanMessage(m[2]), code: m[1], prefix: prefix, explicitColumn: true, dotty: true}
	}
	if m := jvmBracketLocation.FindStringSubmatch(body); m != nil && (prefix == "error" || prefix == "warning") {
		if parseOrdinal(m[2]) == 0 || parseOrdinal(m[3]) == 0 {
			return nil
		}
		title := cleanMessage(m[4])
		if title == "" {
			return nil
		}
		return &jvmPending{path: m[1], line: m[2], col: m[3], severity: prefix, header: title, message: title, prefix: prefix, explicitColumn: true}
	}
	if m := jvmPlainLocation.FindStringSubmatch(body); m != nil {
		severity := normalizeCompilerSeverity(m[4])
		if severity == "" && (prefix == "error" || prefix == "warning") {
			severity = prefix
		}
		if severity == "" || parseOrdinal(m[2]) == 0 {
			return nil
		}
		col := m[3]
		explicit := col != ""
		if !explicit {
			col = "1"
		} else if parseOrdinal(col) == 0 {
			return nil
		}
		msg := cleanMessage(m[5])
		if msg == "" {
			return nil
		}
		return &jvmPending{path: m[1], line: m[2], col: col, severity: severity, header: msg, message: msg, prefix: prefix, explicitColumn: explicit}
	}
	return nil
}
func (p *jvmParser) flush(add diagnosticAdd) {
	d := p.pending
	if d == nil {
		return
	}
	p.pending = nil
	key := strings.Join([]string{d.path, d.line, d.col, d.severity, d.code, d.header}, "\x00")
	if p.seen == nil {
		p.seen = map[string]bool{}
	}
	if p.seen[key] {
		return
	}
	if len(p.seen) < 200 {
		p.seen[key] = true
	}
	add(d.path, d.line, d.col, d.severity, d.message, d.code)
}
func (d *jvmPending) detail(text string) {
	if d.details >= 4 {
		return
	}
	text = cleanMessage(text)
	if text == "" {
		return
	}
	d.message = cleanMessage(d.message + " | " + text)
	d.details++
}
func (p *jvmParser) feed(line string, add diagnosticAdd) {
	body, prefix := compilerPrefix(line)
	if d := newJVMHeader(body, prefix); d != nil {
		p.flush(add)
		p.pending = d
		return
	}
	d := p.pending
	if d == nil {
		return
	}
	d.age++
	if d.age > 16 || jvmSummary.MatchString(strings.TrimSpace(body)) || (d.prefix != "" && prefix != "" && d.prefix != prefix) {
		p.flush(add)
		return
	}
	// Never retain numbered source snippets, raw caret lines or explanation
	// blocks. Only recognized compiler-provided summary/detail text is retained.
	if d.dotty {
		m := jvmDottyMargin.FindStringSubmatch(body)
		if m == nil {
			return
		}
		text := strings.TrimSpace(m[1])
		if jvmCaret.MatchString(text) {
			d.sawCaret = true
			return
		}
		if m := jvmDetailSpaced.FindStringSubmatch(text); m != nil {
			d.detail(strings.ToLower(m[1]) + ": " + m[2])
			return
		}
		if d.sawCaret && d.details == 0 && text != "" {
			lower := strings.ToLower(text)
			// Common one-line Dotty prose without a Found:/Required: label.
			for _, start := range []string{"value ", "no given ", "cannot ", "type ", "method ", "not enough ", "missing ", "too many ", "ambiguous ", "recursive "} {
				if strings.HasPrefix(lower, start) {
					d.detail(text)
					break
				}
			}
		}
		return
	}
	if jvmCaret.MatchString(body) {
		if !d.explicitColumn && !d.sawCaret {
			// Tabs/display width or non-ASCII are ambiguous; the later source check
			// also falls back to column 1 for these lines.
			if i := strings.IndexByte(body, '^'); i >= 0 && !strings.ContainsRune(body[:i], '\t') {
				d.col = strconv.Itoa(i + 1)
			}
		}
		d.sawCaret = true
		return
	}
	if m := jvmDetailSpaced.FindStringSubmatch(body); m != nil {
		d.detail(strings.ToLower(m[1]) + ": " + m[2])
	}
}
