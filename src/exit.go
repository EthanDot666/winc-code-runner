package main

import (
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// Execution state belongs to the short-lived runner process, not the RPC
// server. Children inherit the terminal directly; no output is intercepted.
var execution struct {
	summary   bool
	cancelled bool
	launched  int
}

func runTracked(cmd *exec.Cmd) error {
	err := cmd.Run()
	if cmd.Process != nil {
		execution.launched++
	}
	return err
}

func runExitCode(err error) (int, bool) {
	if err == nil {
		return 0, true
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nativeExitCode(exit)
	}
	return 1, false
}

func elapsedText(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(time.Millisecond).String()
}

func completion(err error, elapsed time.Duration) string {
	if execution.cancelled {
		return "[Code Runner] Cancelled; no child launched."
	}
	if err == nil && execution.launched == 0 {
		return ""
	}
	state := "launcher exit code 0 (success)"
	if code, known := runExitCode(err); err != nil {
		if known {
			state = fmt.Sprintf("launcher exit code %d (failed)", code)
		} else {
			if execution.launched == 0 {
				state = "launch failed (no child started)"
			} else {
				state = "could not launch or finish the requested command"
			}
		}
	}
	return fmt.Sprintf("[Code Runner] Done: %s; elapsed %s", state, elapsedText(elapsed))
}
