package main

import (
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
