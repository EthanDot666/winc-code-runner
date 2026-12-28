package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type launcherConfig struct {
	SbtExecutable      string
	SbtJavaHome        string
	ProjectExecutables string
}

func (s runSettings) launchers() launcherConfig {
	return launcherConfig{s.SbtExecutable, s.SbtJavaHome, s.ProjectExecutables}
}
func launcherOrDefault(v []launcherConfig) launcherConfig {
	if len(v) > 0 {
		return v[0]
	}
	return launcherConfig{}
}
func projectExecutableKeys() []string {
	return []string{"cargo", "go", "npm", "maven", "gradle", "make"}
}
func executableFile(path, kind string) (string, error) {
	if !filepath.IsAbs(path) || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n\"") {
		return "", errors.New("configured executable must be an absolute unquoted file path")
	}
	path = filepath.Clean(path)
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("configured %s executable missing or not a file: %s", kind, path)
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		batchAllowed := kind == "sbt" && ext == ".bat" || contains([]string{"npm", "maven", "gradle"}, kind) && (ext == ".cmd" || ext == ".bat")
		if ext != ".exe" && !batchAllowed {
			return "", fmt.Errorf("configured %s executable requires a native .exe or its explicitly supported batch launcher", kind)
		}
		if batchAllowed {
			if _, e := windowsBatchArguments([]string{path}); e != nil {
				return "", e
			}
		}
	} else if _, e = exec.LookPath(path); e != nil {
		return "", fmt.Errorf("configured %s file is not executable: %w", kind, e)
	}
	return path, nil
}
func (c launcherConfig) javaHome() (string, error) {
	if c.SbtJavaHome == "" {
		return "", nil
	}
	path := c.SbtJavaHome
	if !filepath.IsAbs(path) || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n\"") {
		return "", errors.New("sbt JAVA_HOME must be an absolute unquoted JDK directory")
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(path, "%!^&|<>") {
		return "", errors.New("unsupported Windows batch metacharacter in sbt JAVA_HOME")
	}
	path = filepath.Clean(path)
	st, e := os.Stat(path)
	if e != nil || !st.IsDir() {
		return "", errors.New("configured sbt JAVA_HOME directory is missing")
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, tool := range []string{"java", "javac"} {
		if _, e := executableFile(filepath.Join(path, "bin", tool+suffix), "JDK "+tool); e != nil {
			return "", fmt.Errorf("invalid sbt JAVA_HOME (requires JDK bin/java and bin/javac): %w", e)
		}
	}
	return path, nil
}
func (c launcherConfig) projectPaths() (map[string]json.RawMessage, error) {
	if len(c.ProjectExecutables) > 8192 {
		return nil, errors.New("project executable settings exceed 8 KiB")
	}
	return configEntries(c.ProjectExecutables, 16)
}
func (c launcherConfig) override(kind string) (string, error) {
	if kind == "sbt" {
		if _, e := c.javaHome(); e != nil {
			return "", e
		}
		if c.SbtExecutable != "" {
			return executableFile(c.SbtExecutable, kind)
		}
		return "", nil
	}
	if !contains(projectExecutableKeys(), kind) {
		return "", nil
	}
	m, e := c.projectPaths()
	if e != nil {
		return "", e
	}
	raw, ok := m[kind]
	if !ok {
		return "", nil
	}
	var path string
	if e := json.Unmarshal(raw, &path); e != nil || strings.TrimSpace(string(raw)) == "null" {
		return "", fmt.Errorf("configured %s executable must be an absolute path string", kind)
	}
	if path == "" {
		return "", nil
	}
	return executableFile(path, kind)
}
func (c launcherConfig) executable(workspace, dir, kind string) (string, error) {
	path, e := c.override(kind)
	if e != nil {
		return "", e
	}
	if path != "" {
		return path, nil
	}
	path, e = defaultProjectExecutable(workspace, dir, kind)
	if e != nil {
		return "", e
	}
	if kind == "sbt" {
		return executableFile(path, kind)
	}
	return path, nil
}
func configuredSbt(root, task string, utf8 bool, c launcherConfig) error {
	path, e := c.executable(root, root, "sbt")
	if e != nil {
		return e
	}
	home, e := c.javaHome()
	if e != nil {
		return e
	}
	return executeSbtPath(root, path, task, utf8, home)
}

// Never modify the host or global PATH. If unset, inherit exactly as before.
func sbtChildEnvironment(input []string, home string, utf8 bool) []string {
	out := append([]string(nil), input...)
	if home != "" {
		out = out[:0]
		for _, entry := range input {
			k, _, ok := strings.Cut(entry, "=")
			if ok && (k == "JAVA_HOME" || runtime.GOOS == "windows" && strings.EqualFold(k, "JAVA_HOME")) {
				continue
			}
			out = append(out, entry)
		}
		out = append(out, "JAVA_HOME="+home)
	}
	if utf8 && runtime.GOOS == "windows" {
		out = utf8Environment(out)
	}
	return out
}
func (c launcherConfig) configRows() []map[string]string {
	out := []map[string]string{}
	if home, e := c.javaHome(); e != nil {
		out = append(out, toolRow("sbt JAVA_HOME · CONFIG ERROR", e.Error()))
	} else if home != "" {
		out = append(out, toolRow("sbt JAVA_HOME · AVAILABLE", home))
	} else {
		out = append(out, toolRow("sbt JAVA_HOME · INHERITED", "Inherited environment / default launcher JDK; not executed"))
	}
	m, e := c.projectPaths()
	if e != nil {
		return append(out, toolRow("Project executables · CONFIG ERROR", e.Error()))
	}
	for _, tool := range keys(m) {
		if !contains(projectExecutableKeys(), tool) {
			out = append(out, toolRow("Project executable · "+tool+" · CONFIG ERROR", "Unknown project tool ID; sbt has a dedicated setting"))
			continue
		}
		if _, e := c.override(tool); e != nil {
			out = append(out, toolRow("Project executable · "+tool+" · CONFIG ERROR", e.Error()))
		}
	}
	return out
}
func (c launcherConfig) sbtRows() []map[string]string {
	rows := []map[string]string{}
	p, e := c.executable("", "", "sbt")
	if e != nil {
		rows = append(rows, previewRows("sbt executable (unavailable)", e.Error())...)
	} else {
		rows = append(rows, previewRows("sbt executable", p)...)
	}
	home, e := c.javaHome()
	if e != nil {
		rows = append(rows, previewRows("sbt JAVA_HOME (invalid)", e.Error())...)
	} else if home == "" {
		rows = append(rows, previewRows("sbt JAVA_HOME", "Inherited environment")...)
	} else {
		rows = append(rows, previewRows("sbt JAVA_HOME", home)...)
	}
	return rows
}
