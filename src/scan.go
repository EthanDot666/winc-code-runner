package main

import (
	"sort"
	"strings"
	"unicode"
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

// Tokenize structure without interpreting code in comments, multiline strings, string literals, or backticks.
func lex(s string) []Tok {
	r := []rune(strings.TrimPrefix(s, "\ufeff"))
	indents := lineIndents(r)
	ts := []Tok{}
	line := 1
	emit := func(text string, ln int) { ts = append(ts, Tok{text, ln, indents[ln-1]}) }
	for i := 0; i < len(r); {
		c := r[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if unicode.IsSpace(c) {
			i++
			continue
		}
		if c == '/' && i+1 < len(r) && r[i+1] == '/' {
			for i < len(r) && r[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(r) && r[i+1] == '*' {
			i += 2
			depth := 1
			for i < len(r) && depth > 0 {
				if r[i] == '\n' {
					line++
				}
				if i+1 < len(r) && r[i] == '/' && r[i+1] == '*' {
					depth++
					i += 2
				} else if i+1 < len(r) && r[i] == '*' && r[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			continue
		}
		if c == '"' {
			start, ln := i, line
			i = skipScalaString(r, i, 0)
			for _, v := range r[start:i] {
				if v == '\n' {
					line++
				}
			}
			emit("<literal>", ln)
			continue
		}
		if c == '\'' { // A char literal, or Scala 2 symbol literal. Do not swallow the rest of the source.
			j := i + 1
			if j < len(r) && r[j] == '\\' {
				j += 2
			} else {
				j++
			}
			if j < len(r) && r[j] == '\'' {
				i = j + 1
				emit("<literal>", line)
				continue
			}
			i++
			for i < len(r) && identPart(r[i]) {
				i++
			}
			continue
		}
		if c == '`' {
			i++
			for i < len(r) && r[i] != '`' && r[i] != '\n' {
				i++
			}
			if i < len(r) && r[i] == '`' {
				i++
			}
			emit("<backtick>", line)
			continue
		}
		if identStart(c) {
			j := i + 1
			for j < len(r) && identPart(r[j]) {
				j++
			}
			emit(string(r[i:j]), line)
			i = j
			continue
		}
		emit(string(c), line)
		i++
	}
	return ts
}
func at(t []Tok, i int) string {
	if i < 0 || i >= len(t) {
		return ""
	}
	return t[i].text
}
func identifier(s string) bool {
	a := []rune(s)
	if len(a) == 0 || !identStart(a[0]) {
		return false
	}
	for _, c := range a[1:] {
		if !identPart(c) {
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
	i++
	for at(t, i) == "." && identifier(at(t, i+1)) {
		parts = append(parts, at(t, i+1))
		i += 2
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
func parseScope(t []Tok, start, end int, pkg string, out *[]Entry) {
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
				i++
				continue
			}
			if at(t, j) == "{" {
				k := closeAt(t, j, "{", "}")
				if k >= end {
					return
				}
				parseScope(t, j+1, k, joinPath(pkg, name), out)
				i = k + 1
				continue
			}
			if at(t, j) == ":" {
				return
			}
			pkg = joinPath(pkg, name)
			i = j
			continue
		case "@":
			if e, next, ok := annotationMain(t, i, end, pkg); ok {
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
					return
				}
				runnable = runnable || directMain(t, body+1, k)
				next = k + 1
			} else if at(t, j) == ":" {
				runnable = false
			}
			if runnable && !isPrivate {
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
}
func discover(s string) []Entry {
	t := indentationTokens(lex(s))
	out := []Entry{}
	parseScope(t, 0, len(t), "", &out)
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
	return unique
}
