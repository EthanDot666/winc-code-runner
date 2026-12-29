package main

import "syscall"

// App Installer's default python.exe/python3.exe are zero-length AppExecLink
// reparse points, as are genuine Store Python aliases. Never execute a probe:
// a redirector may open the Store or hang. Inspect metadata only; AppExecLink
// payload is an implementation detail, so accept positively recognized actual
// Store Python runtimes only. Unknown/manager aliases remain explicit opt-in.
// No target is dereferenced or executed; retain the original registered alias.
func installedPythonAlias(path string) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	fd, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(fd)
	buf := make([]byte, syscall.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err = syscall.DeviceIoControl(fd, syscall.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil || n > uint32(len(buf)) {
		return false
	}
	return storePythonReparse(buf[:n])
}
