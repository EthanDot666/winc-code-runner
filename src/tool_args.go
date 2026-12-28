package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

func validateToolArgs(args []string) error {
	if len(args) > 64 {
		return errors.New("toolArgs accepts at most 64 argv tokens")
	}
	bytes := 0
	for _, a := range args {
		bytes += len(a)
		if strings.Contains(a, "${args}") {
			return errors.New("toolArgs cannot contain ${args}; use the program args setting")
		}
		if strings.IndexFunc(a, unicode.IsControl) >= 0 {
			return errors.New("control character in toolArgs")
		}
	}
	if bytes > 4096 {
		return errors.New("toolArgs exceeds 4 KiB")
	}
	// The owner can use documented path placeholders; catch typos before any
	// invocation. Each array element remains an argv token, no shell expansion.
	_, e := expandPlan([][]string{append([]string{"tool"}, args...)}, planValues("/workspace", "/workspace/file.txt", "<temporary-output>", "/workspace"), nil)
	return e
}
func insertToolArgs(id string, steps [][]string, args []string) ([][]string, error) {
	if len(args) == 0 {
		return steps, nil
	}
	if e := validateToolArgs(args); e != nil {
		return nil, e
	}
	if len(steps) == 0 {
		return nil, errors.New("missing built-in command")
	}
	first := steps[0]
	at := -1
	for i, a := range first {
		if a == "${file}" {
			at = i
			break
		}
	}
	if at <= 0 {
		return nil, fmt.Errorf("toolArgs not supported by %s template", id)
	}
	// PowerShell -File requires the filename immediately afterward.
	if id == "powershell" && first[at-1] == "-File" {
		at--
	}
	// C/C++ compiler defaults appear first, chosen flags then source and the
	// owned temporary output. Go and Scala CLI retain the 'run' subcommand.
	// Java/Python/Node flags always precede their source file.
	merged := make([]string, 0, len(first)+len(args))
	merged = append(merged, first[:at]...)
	merged = append(merged, args...)
	merged = append(merged, first[at:]...)
	if len(merged) > 128 {
		return nil, errors.New("too many command tokens")
	}
	out := append([][]string(nil), steps...)
	out[0] = merged
	return out, nil
}
