package main

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

func storePythonReparse(buf []byte) bool {
	// Standard Windows Microsoft reparse data header; known AppExecLink tag.
	if len(buf) < 12 || binary.LittleEndian.Uint32(buf) != 0x8000001b {
		return false
	}
	end := 8 + int(binary.LittleEndian.Uint16(buf[4:6]))
	if end > len(buf) || end < 14 || (end-12)%2 != 0 {
		return false
	}
	// The AppExecLink payload starts with a version followed by NUL-separated
	// UTF-16 strings. Do not assume future layouts or trust target paths.
	if binary.LittleEndian.Uint32(buf[8:12]) != 3 {
		return false
	}
	words := make([]uint16, 0, (end-12)/2)
	for i := 12; i+1 < end; i += 2 {
		words = append(words, binary.LittleEndian.Uint16(buf[i:i+2]))
	}
	fields := strings.Split(strings.ToLower(string(utf16.Decode(words))), "\x00")
	installed := false
	for _, field := range fields {
		if strings.Contains(field, "desktopappinstaller") || strings.Contains(field, "pythonredirector") || strings.Contains(field, "pythonmanager") || strings.Contains(field, "pymanager") {
			return false
		}
		if strings.HasPrefix(field, "pythonsoftwarefoundation.python.3.") && strings.Contains(field, "_qbz5n2kfra8p0") {
			installed = true
		}
	}
	return installed
}
