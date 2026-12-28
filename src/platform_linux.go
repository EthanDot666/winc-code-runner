package main

import (
	"io"
	"os"
	"os/exec"
	"syscall"
)

func nativeChoose(entries []Entry) (int, bool, bool) { return 0, false, false }
func configureConsoleUTF8(enabled bool) func()       { return func() {} }
func executeSbt(root, task string, utf8Output bool) error {
	return executeSbtPath(root, "sbt", task, utf8Output, "")
}
func executeSbtPath(root, path, task string, utf8Output bool, javaHome string) error {
	cmd := exec.Command(path, task)
	if javaHome != "" {
		cmd.Env = sbtChildEnvironment(os.Environ(), javaHome, utf8Output)
	}
	cmd.Dir = root
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return runTracked(cmd)
}

func executeProjectCommand(argv []string, cwd string, in io.Reader, out, errOut io.Writer, utf8 bool) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = errOut
	return runTracked(cmd)
}

func warnJavaACP(_ []string, _ io.Writer) {}

func nativeExitCode(e *exec.ExitError) (int, bool) {
	if status, ok := e.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal()), true
	}
	c := e.ExitCode()
	if c < 0 {
		return 1, false
	}
	return c, true
}
