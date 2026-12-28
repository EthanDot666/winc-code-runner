package main

import (
	"fmt"
	"strings"
	"unicode"
)

// Tokenize the user's intended main arguments, not shell code. Backslashes are literal (Windows paths).
// Only quote delimiters are interpreted; no expansion, command separators or substitutions are executed.
func parseProgramArgs(raw string) ([]string, error) {
	if len(raw) > 4096 {
		return nil, fmt.Errorf("program arguments are too long")
	}
	args := []string{}
	var b strings.Builder
	var quote rune
	started := false
	push := func() {
		if started {
			args = append(args, b.String())
			b.Reset()
			started = false
		}
	}
	for _, r := range raw {
		if unicode.IsControl(r) || strings.ContainsRune(";&|<>^%!`", r) {
			return nil, fmt.Errorf("program arguments contain an unsupported control or shell character: %q", r)
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			started = true
			continue
		}
		if unicode.IsSpace(r) {
			push()
			continue
		}
		b.WriteRune(r)
		started = true
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed quote in program arguments")
	}
	push()
	for _, a := range args {
		if strings.ContainsAny(a, "\"'") {
			return nil, fmt.Errorf("literal quotation marks inside a program argument are not supported")
		}
	}
	return args, nil
}

// sbt receives one input-task argument; quoted tokens are kept together by its argument parser.
func composeRunMain(task, class string, args []string) string {
	out := []string{task, class}
	for _, a := range args {
		if a == "" || strings.IndexFunc(a, unicode.IsSpace) >= 0 {
			out = append(out, `"`+a+`"`)
		} else {
			out = append(out, a)
		}
	}
	return strings.Join(out, " ")
}

// Scope UTF-8 JVM settings to the child process, preserving all unrelated environment values.
func utf8Environment(input []string) []string {
	out := []string{}
	var options string
	for _, v := range input {
		k, val, ok := strings.Cut(v, "=")
		if ok && strings.EqualFold(k, "JAVA_TOOL_OPTIONS") {
			options = val
			continue
		}
		out = append(out, v)
	}
	options = strings.TrimSpace(options + " -Dfile.encoding=UTF-8 -Dsun.stdout.encoding=UTF-8 -Dsun.stderr.encoding=UTF-8 -Dstdout.encoding=UTF-8 -Dstderr.encoding=UTF-8")
	return append(out, "JAVA_TOOL_OPTIONS="+options)
}

// Python chooses the Windows ANSI code page for redirected stdout/stderr
// unless UTF-8 mode or PYTHONIOENCODING is explicit. Winc's code-page change
// alone cannot cover redirected streams. Scope this to the selected child.
func pythonUTF8Environment(input []string) []string {
	out := make([]string, 0, len(input)+2)
	for _, v := range input {
		k, _, ok := strings.Cut(v, "=")
		if ok && (strings.EqualFold(k, "PYTHONUTF8") || strings.EqualFold(k, "PYTHONIOENCODING")) {
			continue
		}
		out = append(out, v)
	}
	return append(out, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
}
func pythonLauncher(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	if name == "python" || name == "py" {
		return true
	}
	suffix, ok := strings.CutPrefix(name, "python")
	if !ok || suffix == "" {
		return false
	}
	suffix = strings.TrimSuffix(suffix, "t")
	haveDigit := false
	for _, r := range suffix {
		if r >= '0' && r <= '9' {
			haveDigit = true
			continue
		}
		if r != '.' {
			return false
		}
	}
	return haveDigit
}
