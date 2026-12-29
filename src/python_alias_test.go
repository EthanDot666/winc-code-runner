package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestStoreAliasMetadataOnly(t *testing.T) {
	fixture := func(fields ...string) []byte {
		words := utf16.Encode([]rune(strings.Join(fields, "\x00") + "\x00"))
		buf := make([]byte, 12+len(words)*2)
		binary.LittleEndian.PutUint32(buf, 0x8000001b)
		binary.LittleEndian.PutUint16(buf[4:], uint16(len(buf)-8))
		binary.LittleEndian.PutUint32(buf[8:], 3)
		for i, v := range words {
			binary.LittleEndian.PutUint16(buf[12+i*2:], v)
		}
		return buf
	}
	actual := fixture("PythonSoftwareFoundation.Python.3.13_qbz5n2kfra8p0", "App", "C:\\Program Files\\WindowsApps\\PythonSoftwareFoundation.Python.3.13\\python.exe")
	redirect := fixture("Microsoft.DesktopAppInstaller_8wekyb3d8bbwe", "PythonRedirector", "AppInstallerPythonRedirector.exe")
	manager := fixture("PythonSoftwareFoundation.PythonManager_qbz5n2kfra8p0", "App", "pymanager.exe")
	if !storePythonReparse(actual) {
		t.Fatal("known Store runtime rejected")
	}
	for _, b := range [][]byte{redirect, manager, fixture("Unknown.App", "App", "python.exe"), actual[:10], actual[:len(actual)-1], nil} {
		if storePythonReparse(b) {
			t.Fatal("non-runtime, unknown or truncated alias accepted")
		}
	}
	actual[8] = 4
	if storePythonReparse(actual) {
		t.Fatal("unknown version accepted")
	}
}
