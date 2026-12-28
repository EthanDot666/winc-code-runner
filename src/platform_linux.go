package main

import (
	"io"
	"os"
	"os/exec"
)

func nativeChoose(entries []Entry) (int, bool, bool) { return 0, false, false }
func configureConsoleUTF8(enabled bool) func()       { return func() {} }
func executeSbt(root, task string, utf8Output bool) error {
	cmd := exec.Command("sbt", task)
	cmd.Dir = root
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func executeProjectCommand(argv []string, cwd string, in io.Reader, out, errOut io.Writer, utf8 bool) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = errOut
	return cmd.Run()
}

func warnJavaACP(_ []string, _ io.Writer) {}
