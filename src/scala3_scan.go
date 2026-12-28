package main

import (
	"strings"
	"unicode/utf8"
)

// Track indentation on demand instead of allocating an index for every
// newline (a 4 MiB blank file otherwise creates millions of integer entries).
func leadingIndent(s string, i int) int {
	n := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		n++
		i++
	}
	return n
}

// Ignore whole interpolated strings, nested literals and comments. Explicitly
// propagate lexical depth overflow rather than pretending the rest was empty.
func skipScalaString(s string, i, depth int) (int, bool) {
	if depth >= maxScanDepth {
		return len(s), false
	}
	interpolated := false
	if i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		interpolated = identPart(r)
	}
	triple := i+2 < len(s) && s[i+1] == '"' && s[i+2] == '"'
	if triple {
		i += 3
	} else {
		i++
	}
	for i < len(s) {
		if triple && i+2 < len(s) && s[i] == '"' && s[i+1] == '"' && s[i+2] == '"' {
			return i + 3, true
		}
		if !triple && s[i] == '"' {
			return i + 1, true
		}
		if !triple && s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if interpolated && s[i] == '$' && i+1 < len(s) {
			if s[i+1] == '$' {
				i += 2
				continue
			}
			if s[i+1] == '{' {
				next, ok := skipScalaInterpolation(s, i+2, depth+1)
				if !ok {
					return next, false
				}
				i = next
				continue
			}
		}
		i++
	}
	return i, true
}
func skipScalaInterpolation(s string, i, depth int) (int, bool) {
	if depth >= maxScanDepth {
		return len(s), false
	}
	braces := 1
	for i < len(s) {
		if s[i] == '"' {
			next, ok := skipScalaString(s, i, depth+1)
			if !ok {
				return next, false
			}
			i = next
			continue
		}
		if s[i] == '\'' && i+2 < len(s) {
			j := i + 1
			if s[j] == '\\' {
				j++
			}
			if j < len(s) {
				_, sz := utf8.DecodeRuneInString(s[j:])
				j += sz
			}
			if j < len(s) && s[j] == '\'' {
				i = j + 1
				continue
			}
		}
		if s[i] == '`' {
			i++
			for i < len(s) && s[i] != '`' && s[i] != '\n' {
				i++
			}
			if i < len(s) && s[i] == '`' {
				i++
			}
			continue
		}
		if i+1 < len(s) && s[i] == '/' && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
			i += 2
			n := 1
			for i < len(s) && n > 0 {
				if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
					n++
					if depth+n >= maxScanDepth {
						return len(s), false
					}
					i += 2
					continue
				}
				if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
					n--
					i += 2
					continue
				}
				i++
			}
			continue
		}
		if s[i] == '{' {
			braces++
			if depth+braces >= maxScanDepth {
				return len(s), false
			}
		}
		if s[i] == '}' {
			braces--
			if braces == 0 {
				return i + 1, true
			}
		}
		i++
	}
	return i, true
}
func matchingClose(open string) string {
	switch open {
	case "{":
		return "}"
	case "(":
		return ")"
	case "[":
		return "]"
	}
	return ""
}

type indentFrame struct {
	indent, braceDepth, headerIndent int
	template                         bool
}

// Convert only clear Scala 3 block introducers to virtual braces. Keep real
// braces and parenthesized multiline signatures untouched. Virtual frames
// close on dedent or closure of the real enclosing brace.
func indentationTokens(t []Tok) ([]Tok, error) {
	if len(t) == 0 {
		return t, nil
	}
	var out []Tok
	ensure := func(i int) {
		if out == nil {
			out = make([]Tok, 0, len(t)+16)
			out = append(out, t[:i]...)
		}
	}
	stack := []indentFrame{}
	braceDepth, parenDepth, bracketDepth := 0, 0, 0
	closeFrame := func(v Tok) { out = append(out, Tok{"}", v.line, v.indent}); stack = stack[:len(stack)-1] }
	for i, v := range t {
		if i > 0 && v.line > t[i-1].line && parenDepth == 0 && bracketDepth == 0 {
			invalidIndent := false
			for len(stack) > 0 && stack[len(stack)-1].braceDepth == braceDepth && v.indent < stack[len(stack)-1].indent {
				frame := stack[len(stack)-1]
				if frame.template && v.indent > frame.headerIndent && v.text != "}" {
					invalidIndent = true
				}
				closeFrame(v)
			}
			if invalidIndent {
				// Intermediate dedent from a Scala 3 template is not
				// a valid sibling scope. Hide its malformed region.
				ensure(i)
				out = append(out, Tok{"{", v.line, v.indent})
				stack = append(stack, indentFrame{v.indent, braceDepth, v.indent, false})
			}
			prev := t[i-1]
			if v.indent > prev.indent && v.text != "}" && v.text != "{" {
				switch prev.text {
				case ":":
					// A type annotation or colon-call is not a template header.
					// Keep its colon so a multiline non-Unit return type cannot
					// look like a Scala 2 procedure body.
					ensure(i)
					isTemplate := templateColon(t, i-1)
					if isTemplate && len(out) > 0 && out[len(out)-1].text == ":" {
						out[len(out)-1].text = "{"
					} else {
						ensure(i)
						out = append(out, Tok{"{", prev.line, prev.indent})
					}
					stack = append(stack, indentFrame{v.indent, braceDepth, prev.indent, isTemplate})
				case "=", "then", "do", "match", "try", "else", "catch", "finally", "yield", "with", "if", "for", "while":
					ensure(i)
					out = append(out, Tok{"{", prev.line, prev.indent})
					stack = append(stack, indentFrame{v.indent, braceDepth, prev.indent, false})
				case ")":
					// Scala 3 extension groups may introduce an indented
					// method body without a colon after the parameter clause.
					if extensionHeader(t, i-1) {
						ensure(i)
						out = append(out, Tok{"{", prev.line, prev.indent})
						stack = append(stack, indentFrame{v.indent, braceDepth, prev.indent, false})
					}
				case ">":
					if i > 1 && t[i-2].text == "=" {
						ensure(i)
						out = append(out, Tok{"{", prev.line, prev.indent})
						stack = append(stack, indentFrame{v.indent, braceDepth, prev.indent, false})
					}
				}
			}
		}
		if v.text == "}" {
			for len(stack) > 0 && stack[len(stack)-1].braceDepth == braceDepth {
				closeFrame(v)
			}
		}
		if out != nil {
			out = append(out, v)
			if len(out) > maxNormalizedTokens {
				return nil, errScanBudget
			}
		}
		switch v.text {
		case "{":
			braceDepth++
		case "}":
			if braceDepth > 0 {
				braceDepth--
			}
		case "(":
			parenDepth++
		case ")":
			if parenDepth > 0 {
				parenDepth--
			}
		case "[":
			bracketDepth++
		case "]":
			if bracketDepth > 0 {
				bracketDepth--
			}
		}
		if braceDepth+parenDepth+bracketDepth+len(stack) > maxScanDepth {
			return nil, errScanBudget
		}
	}
	// A real brace left unclosed must not borrow a virtual closer.
	for len(stack) > 0 && stack[len(stack)-1].braceDepth == braceDepth {
		closeFrame(t[len(t)-1])
	}
	if out == nil {
		return t, nil
	}
	if len(out) > maxNormalizedTokens {
		return nil, errScanBudget
	}
	return out, nil
}
func extensionHeader(t []Tok, i int) bool {
	line := t[i].line
	for j := i - 1; j >= 0 && t[j].line == line; j-- {
		switch at(t, j) {
		case "extension":
			return declarationStart(t, j)
		case "def", "=", ";", "{", "}":
			return false
		}
	}
	return false
}
func templateColon(t []Tok, i int) bool {
	line := t[i].line
	for j := i - 1; j >= 0; j-- {
		if t[j].line != line && t[j].indent >= t[i].indent {
			return false
		}
		switch at(t, j) {
		case "object", "class", "trait", "enum", "package":
			return true
		case "def", "val", "var", "type", "=", ";", "{", "}":
			return false
		}
		if t[j].line+2 < line {
			return false
		}
	}
	return false
}
func declarationStart(t []Tok, i int) bool {
	for j := i - 1; j >= 0 && t[j].line == t[i].line; {
		switch at(t, j) {
		case "{", "}", ";":
			return true
		case "final", "sealed", "abstract", "case", "implicit", "lazy", "override", "private", "protected", "open", "transparent", "inline":
			j--
			continue
		case ")":
			// Walk over same-line annotation arguments. Ordinary function
			// calls are not declaration prefixes unless an @ path follows.
			n := 1
			j--
			for j >= 0 && t[j].line == t[i].line && n > 0 {
				switch at(t, j) {
				case ")":
					n++
				case "(":
					n--
				}
				j--
			}
			if n != 0 {
				return false
			}
		}
		if !identifier(at(t, j)) {
			return false
		}
		j--
		for at(t, j) == "." && identifier(at(t, j-1)) {
			j -= 2
		}
		if at(t, j) != "@" {
			return false
		}
		j--
	}
	return true
}
func validScalaName(s string, scala3 bool) bool {
	if !identifier(s) || !safeClass.MatchString(s) {
		return false
	}
	if contains([]string{"abstract", "case", "catch", "class", "def", "do", "else", "extends", "false", "final", "finally", "for", "forSome", "if", "implicit", "import", "lazy", "match", "new", "null", "object", "override", "package", "private", "protected", "return", "sealed", "super", "this", "throw", "trait", "true", "try", "type", "val", "var", "while", "with", "yield", "_"}, s) {
		return false
	}
	return !scala3 || !contains([]string{"enum", "export", "given", "then"}, s)
}
func hasMethodBody(t []Tok, i int) bool {
	if at(t, i) == "{" {
		return closeAt(t, i, "{", "}") < len(t)
	}
	if at(t, i) != "=" {
		return false
	}
	next := at(t, i+1)
	return next != "" && next != "}" && next != ";" && !declaration(next)
}

// Top-level @main functions compile to a public class named package.method,
// not the enclosing File$package synthetic object. Deliberately recognize
// only simple direct built-in annotation spellings and verified basic
// parameter forms, not arbitrary custom FromString types or aliases.
func annotationMain(t []Tok, i, end int, pkg string) (Entry, int, bool) {
	var zero Entry
	name, j := pathAt(t, i+1)
	if !declarationStart(t, i) || !contains([]string{"main", "scala.main", "_root_.scala.main"}, name) || restricted(t, i) || at(t, j) != "def" || restricted(t, j) {
		return zero, i + 1, false
	}
	method := at(t, j+1)
	if !validScalaName(method, true) {
		return zero, i + 1, false
	}
	line := t[j].line
	k := j + 2
	if at(t, k) == "(" {
		close := closeAt(t, k, "(", ")")
		if close >= end {
			return zero, i + 1, false
		}
		p := k + 1
		params := map[string]bool{}
		for p < close {
			if !validScalaName(at(t, p), true) || params[at(t, p)] || at(t, p+1) != ":" {
				return zero, i + 1, false
			}
			params[at(t, p)] = true
			typ, next := pathAt(t, p+2)
			// Compiler-verified String/Int/Boolean/Double, plus the other
			// standard primitive numeric FromString types.
			base := strings.TrimPrefix(typ, "scala.")
			if typ == "java.lang.String" || typ == "scala.Predef.String" {
				base = "String"
			}
			if !contains([]string{"String", "Boolean", "Byte", "Short", "Int", "Long", "Float", "Double"}, base) {
				return zero, i + 1, false
			}
			if at(t, next) == "*" {
				next++
				if next != close {
					return zero, i + 1, false
				}
			}
			if next == close {
				p = close
				break
			}
			if at(t, next) != "," || next+1 >= close {
				return zero, i + 1, false
			}
			p = next + 1
		}
		k = close + 1
	}
	if at(t, k) == ":" {
		ret, next := pathAt(t, k+1)
		if ret != "Unit" && ret != "scala.Unit" {
			return zero, i + 1, false
		}
		k = next
	}
	if k >= end || !hasMethodBody(t, k) {
		return zero, i + 1, false
	}
	return Entry{line, joinPath(pkg, method)}, k, true
}
