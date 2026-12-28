package main

import (
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Tok struct {
	text   string
	line   int
	indent int
}
type Entry struct {
	Line  int
	Class string
}

func identStart(r rune) bool { return unicode.IsLetter(r) || r == '_' || r == '$' }
func identPart(r rune) bool  { return identStart(r) || unicode.IsDigit(r) }

// Resource limits are per scan, independent of document-cache limits. Never
// return a partial runnable-entry set after exhausting any budget.
const maxScanTokens = 300000
const maxNormalizedTokens = 360000
const maxScanDepth = 128
const maxScanEntries = 2000
const maxTokenBytes = 4096
const maxClassBytes = 1024

var errScanBudget = errors.New("Scala source exceeds lightweight entry scan budget; no Run markers or partial entries produced")

// Tokenize using byte slices of the existing source, not a whole-file rune
// copy or per-token strings. Track only current physical line indentation.
func lex(s string) ([]Tok, error) {
	s = strings.TrimPrefix(s, "\ufeff")
	ts := make([]Tok, 0, 256)
	line, indent := 1, leadingIndent(s, 0)
	advance := func(start, end int) {
		for j := start; j < end; j++ {
			if s[j] == '\n' {
				line++
				indent = leadingIndent(s, j+1)
			}
		}
	}
	emit := func(text string, ln, ind int) bool {
		if len(ts) >= maxScanTokens || len(text) > maxTokenBytes {
			return false
		}
		ts = append(ts, Tok{text, ln, ind})
		return true
	}
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		if c == '\n' {
			line++
			i++
			indent = leadingIndent(s, i)
			continue
		}
		if unicode.IsSpace(c) {
			i += n
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			begin := i
			i += 2
			depth := 1
			for i < len(s) && depth > 0 {
				if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
					depth++
					if depth > maxScanDepth {
						return nil, errScanBudget
					}
					i += 2
					continue
				}
				if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			advance(begin, i)
			continue
		}
		if c == '"' {
			begin, ln, ind := i, line, indent
			next, ok := skipScalaString(s, i, 0)
			if !ok {
				return nil, errScanBudget
			}
			i = next
			advance(begin, i)
			if !emit("<literal>", ln, ind) {
				return nil, errScanBudget
			}
			continue
		}
		if c == '\'' {
			j := i + 1
			if j < len(s) && s[j] == '\\' {
				j++
				if j < len(s) {
					_, sz := utf8.DecodeRuneInString(s[j:])
					j += sz
				}
			} else if j < len(s) {
				_, sz := utf8.DecodeRuneInString(s[j:])
				j += sz
			}
			if j < len(s) && s[j] == '\'' {
				i = j + 1
				if !emit("<literal>", line, indent) {
					return nil, errScanBudget
				}
				continue
			}
			i++
			for i < len(s) {
				v, sz := utf8.DecodeRuneInString(s[i:])
				if !identPart(v) {
					break
				}
				i += sz
			}
			continue
		}
		if c == '`' {
			i++
			for i < len(s) && s[i] != '`' && s[i] != '\n' {
				i++
			}
			if i < len(s) && s[i] == '`' {
				i++
			}
			if !emit("<backtick>", line, indent) {
				return nil, errScanBudget
			}
			continue
		}
		if identStart(c) {
			j := i + n
			for j < len(s) {
				v, sz := utf8.DecodeRuneInString(s[j:])
				if !identPart(v) {
					break
				}
				j += sz
			}
			if !emit(s[i:j], line, indent) {
				return nil, errScanBudget
			}
			i = j
			continue
		}
		if !emit(s[i:i+n], line, indent) {
			return nil, errScanBudget
		}
		i += n
	}
	return ts, nil
}
func at(t []Tok, i int) string {
	if i < 0 || i >= len(t) {
		return ""
	}
	return t[i].text
}
func identifier(s string) bool {
	if s == "" {
		return false
	}
	first := true
	for _, c := range s {
		if first {
			if !identStart(c) {
				return false
			}
			first = false
		} else if !identPart(c) {
			return false
		}
	}
	return true
}
func pathAt(t []Tok, i int) (string, int) {
	if !identifier(at(t, i)) {
		return "", i
	}
	parts := []string{at(t, i)}
	bytes := len(parts[0])
	i++
	for at(t, i) == "." && identifier(at(t, i+1)) {
		bytes += 1 + len(at(t, i+1))
		if bytes <= maxClassBytes {
			parts = append(parts, at(t, i+1))
		}
		i += 2
	}
	if bytes > maxClassBytes {
		return "", i
	}
	return strings.Join(parts, "."), i
}
func closeAt(t []Tok, i int, open, close string) int {
	d := 0
	for j := i; j < len(t); j++ {
		if t[j].text == open {
			d++
		}
		if t[j].text == close {
			d--
			if d == 0 {
				return j
			}
		}
	}
	return len(t)
}
func joinPath(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "." + b
}
func declaration(s string) bool {
	switch s {
	case "object", "class", "trait", "enum", "package", "def", "val", "var", "type", "import", "export":
		return true
	}
	return false
}
func restricted(t []Tok, i int) bool {
	for j := i - 1; j >= 0 && i-j < 9; j-- {
		if at(t, j) == "private" || at(t, j) == "protected" {
			return true
		}
		if declaration(at(t, j)) || at(t, j) == ";" || at(t, j) == "{" || at(t, j) == "}" || at(t, j) == "=" {
			break
		}
		if t[j].line+1 < t[i].line {
			break
		}
	}
	return false
}
func mainSignature(t []Tok, i int) bool {
	if at(t, i) != "def" || at(t, i+1) != "main" || at(t, i+2) != "(" || restricted(t, i) {
		return false
	}
	end := closeAt(t, i+2, "(", ")")
	if end >= len(t) || !identifier(at(t, i+3)) || at(t, i+4) != ":" {
		return false
	}
	array, j := pathAt(t, i+5)
	if array != "Array" && array != "scala.Array" {
		return false
	}
	if at(t, j) != "[" {
		return false
	}
	elem, k := pathAt(t, j+1)
	if elem != "String" && elem != "java.lang.String" && elem != "scala.Predef.String" {
		return false
	}
	if at(t, k) != "]" || k+1 != end {
		return false
	}
	if at(t, end+1) == "(" || at(t, end+1) == "[" {
		return false
	}
	if at(t, end+1) == ":" {
		ret, next := pathAt(t, end+2)
		if ret != "Unit" && ret != "scala.Unit" {
			return false
		}
		return hasMethodBody(t, next)
	}
	return hasMethodBody(t, end+1)
}
func directMain(t []Tok, start, end int) bool {
	for i := start; i < end; i++ {
		if close := matchingClose(at(t, i)); close != "" {
			i = closeAt(t, i, at(t, i), close)
			continue
		}
		if mainSignature(t, i) {
			return true
		}
	}
	return false
}
func parseScope(t []Tok, start, end int, pkg string, out *[]Entry, depth int) bool {
	if depth > maxScanDepth || len(pkg) > maxClassBytes {
		return false
	}
	for i := start; i < end; {
		switch at(t, i) {
		case "package":
			if at(t, i+1) == "object" { // package objects not runnable top-level methods
				i += 2
				for i < end && at(t, i) != "{" && !declaration(at(t, i)) {
					i++
				}
				if at(t, i) == "{" {
					i = closeAt(t, i, "{", "}") + 1
				}
				continue
			}
			name, j := pathAt(t, i+1)
			if name == "" {
				if j > i+1 {
					return false
				}
				i++
				continue
			}
			if at(t, j) == "{" {
				k := closeAt(t, j, "{", "}")
				if k >= end {
					return true
				}
				if !parseScope(t, j+1, k, joinPath(pkg, name), out, depth+1) {
					return false
				}
				i = k + 1
				continue
			}
			if at(t, j) == ":" {
				return true
			}
			pkg = joinPath(pkg, name)
			if len(pkg) > maxClassBytes {
				return false
			}
			i = j
			continue
		case "@":
			if e, next, ok := annotationMain(t, i, end, pkg); ok {
				if len(*out) >= maxScanEntries || len(e.Class) > maxClassBytes {
					return false
				}
				*out = append(*out, e)
				i = next
				continue
			}
		case "object":
			name := at(t, i+1)
			if !validScalaName(name, false) || !declarationStart(t, i) {
				i++
				continue
			}
			isPrivate := restricted(t, i)
			app := false
			body := -1
			j := i + 2
			for j < end {
				v := at(t, j)
				if v == "{" {
					body = j
					break
				}
				if v == ";" || v == "}" || v == "@" || declaration(v) {
					break
				}
				if v == "extends" || v == "with" {
					base, _ := pathAt(t, j+1)
					if base == "App" || base == "scala.App" {
						app = true
					}
				}
				if v == "(" {
					j = closeAt(t, j, "(", ")") + 1
					continue
				}
				if v == "[" {
					j = closeAt(t, j, "[", "]") + 1
					continue
				}
				// A recognized Scala 3 template body is already normalized to virtual braces.
				if v == ":" {
					break
				}
				j++
			}
			runnable := app
			next := j
			if body >= 0 {
				k := closeAt(t, body, "{", "}")
				if k >= end {
					return true
				}
				runnable = runnable || directMain(t, body+1, k)
				next = k + 1
			} else if at(t, j) == ":" {
				runnable = false
			}
			if runnable && !isPrivate {
				if len(*out) >= maxScanEntries || len(pkg)+len(name) > maxClassBytes {
					return false
				}
				*out = append(*out, Entry{t[i].line, joinPath(pkg, name)})
			}
			if next <= i {
				next = i + 1
			}
			i = next
			continue
		case "{", "(", "[":
			i = closeAt(t, i, at(t, i), matchingClose(at(t, i))) + 1
			continue
		}
		i++
	}
	return true
}
func discoverChecked(s string) ([]Entry, error) {
	if len(s) > maxSource {
		return nil, errScanBudget
	}
	raw, e := lex(s)
	if e != nil {
		return nil, e
	}
	t, e := indentationTokens(raw)
	if e != nil {
		return nil, e
	}
	out := []Entry{}
	if !parseScope(t, 0, len(t), "", &out, 0) {
		return nil, errScanBudget
	}
	counts := map[string]int{}
	for _, v := range out {
		counts[v.Class]++
	}
	unique := []Entry{}
	for _, v := range out {
		if counts[v.Class] == 1 {
			unique = append(unique, v)
		}
	}
	sort.SliceStable(unique, func(i, j int) bool { return unique[i].Line < unique[j].Line })
	return unique, nil
}
func discover(s string) []Entry {
	out, e := discoverChecked(s)
	if e != nil {
		return []Entry{}
	}
	return out
}
