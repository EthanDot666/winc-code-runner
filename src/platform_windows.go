package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")

func nativeChoose(entries []Entry) (int, bool, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	type Point struct{ X, Y int32 }
	var pt Point
	if r, _, _ := user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return 0, false, false
	}
	// Own the menu in this helper's own hidden tool window; do not inject into Winc.
	class, _ := syscall.UTF16PtrFromString("STATIC")
	title, _ := syscall.UTF16PtrFromString("Winc Code Runner")
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0x80, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), 0x80000000, uintptr(pt.X), uintptr(pt.Y), 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		return 0, false, false
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return 0, false, false
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	for i, e := range entries {
		label, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%s  (line %d)", strings.ReplaceAll(e.Class, "&", "&&"), e.Line))
		r, _, _ := user32.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(label)))
		if r == 0 {
			return 0, false, false
		}
	}
	user32.NewProc("ShowWindow").Call(hwnd, 4) // SW_SHOWNOACTIVATE, then attempt normal activation for dismissal.
	if r, _, _ := user32.NewProc("SetForegroundWindow").Call(hwnd); r == 0 {
		return 0, false, false
	}
	picked, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x100|0x80|0x2, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	user32.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
	if picked == 0 || picked > uintptr(len(entries)) {
		return 0, false, true
	}
	return int(picked) - 1, true, true
}

// Console code pages belong to this invocation's attached console. Restore when done.
func configureConsoleUTF8(enabled bool) func() {
	if !enabled {
		return func() {}
	}
	k32 := syscall.NewLazyDLL("kernel32.dll")
	getIn, getOut := k32.NewProc("GetConsoleCP"), k32.NewProc("GetConsoleOutputCP")
	setIn, setOut := k32.NewProc("SetConsoleCP"), k32.NewProc("SetConsoleOutputCP")
	prevIn, _, _ := getIn.Call()
	prevOut, _, _ := getOut.Call()
	if prevIn != 0 {
		setIn.Call(65001)
	}
	if prevOut != 0 {
		setOut.Call(65001)
	}
	return func() {
		if prevIn != 0 {
			setIn.Call(prevIn)
		}
		if prevOut != 0 {
			setOut.Call(prevOut)
		}
	}
}
func executeSbt(root, task string, utf8Output bool) error {
	if exe, err := exec.LookPath("sbt.exe"); err == nil {
		cmd := exec.Command(exe, task)
		cmd.Dir = root
		if utf8Output {
			cmd.Env = utf8Environment(os.Environ())
		}
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	bat, err := exec.LookPath("sbt.bat")
	if err != nil {
		return fmt.Errorf("sbt.bat not found on PATH: %w", err)
	}
	bat, err = filepath.Abs(bat)
	if err != nil {
		return err
	}
	// cmd's batch semantics: keep the task as one arg, reject % expansion and metacharacters in paths.
	if strings.ContainsAny(bat, "\"%\r\n!^&|<>") || strings.ContainsAny(task, "%\r\n!^&|<>;") {
		return fmt.Errorf("unsupported shell metacharacter in sbt path or task; use a regular sbt installation path")
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	if !filepath.IsAbs(comspec) {
		return fmt.Errorf("invalid ComSpec")
	}
	cmd := exec.Command(comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + comspec + `" /D /V:OFF /S /C ""` + bat + `" ` + syscall.EscapeArg(task) + `"`}
	cmd.Dir = root
	if utf8Output {
		cmd.Env = utf8Environment(os.Environ())
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// .cmd/.bat are unavoidable for npm and the official Maven/Gradle wrappers.
// Keep tokens independent, restrict metacharacters and disable expansion.
// This path is deliberately limited to the selected known project tools;
// generic custom executors never silently invoke cmd.exe.
func executeProjectCommand(argv []string, cwd string, in io.Reader, out, errOut io.Writer, utf8 bool) error {
	program := argv[0]
	ext := strings.ToLower(filepath.Ext(program))
	var cmd *exec.Cmd
	if ext == ".cmd" || ext == ".bat" {
		quoted, err := windowsBatchArguments(argv)
		if err != nil {
			return err
		}
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
		}
		if !filepath.IsAbs(comspec) {
			return fmt.Errorf("invalid ComSpec")
		}
		cmd = exec.Command(comspec)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + comspec + `" /D /V:OFF /S /C "` + quoted + `"`}
	} else {
		cmd = exec.Command(program, argv[1:]...)
	}
	cmd.Dir = cwd
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = errOut
	return cmd.Run()
}
