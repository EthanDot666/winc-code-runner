package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// Rules are owner-provided settings only. Nothing is loaded from project files,
// no traversal is performed, and matching itself is pure lexical comparison.
type fileRule struct {
	Number                     int
	Pattern, Template, Problem string
	Relative                   bool
}
type fileRuleInput struct {
	Glob     string `json:"glob"`
	Template string `json:"template"`
}

func normalizeGlob(g string) (string, bool, error) {
	if len(g) == 0 || len(g) > 256 || strings.IndexFunc(g, unicode.IsControl) >= 0 {
		return "", false, errors.New("glob must contain 1–256 bytes without control characters")
	}
	g = strings.ReplaceAll(g, "\\", "/")
	relative := strings.Contains(g, "/")
	if strings.HasPrefix(g, "./") {
		g = strings.TrimPrefix(g, "./")
	}
	if strings.HasPrefix(g, "/") || strings.Contains(g, ":") || g == "" {
		return "", false, errors.New("glob must be a filename or workspace-relative path")
	}
	parts := strings.Split(g, "/")
	if len(parts) > 64 {
		return "", false, errors.New("glob has too many path segments")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false, errors.New("empty, dot and parent path segments are not allowed")
		}
		if part == "**" {
			continue
		}
		if strings.Contains(part, "**") {
			return "", false, errors.New("** is allowed only as an entire path segment")
		}
		if _, e := path.Match(part, ""); e != nil {
			return "", false, e
		}
	}
	return g, relative, nil
}
func (s runSettings) fileRules() ([]fileRule, error) {
	raw := strings.TrimSpace(s.FileRules)
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	if len(raw) > 32768 {
		return nil, errors.New("file rules JSON exceeds 32 KiB")
	}
	var entries []json.RawMessage
	if e := json.Unmarshal([]byte(raw), &entries); e != nil || entries == nil {
		return nil, errors.New("file rules must be a JSON array")
	}
	if len(entries) > 64 {
		return nil, errors.New("at most 64 ordered file rules")
	}
	result := make([]fileRule, 0, len(entries))
	for i, b := range entries {
		r := fileRule{Number: i + 1}
		var input fileRuleInput
		if e := json.Unmarshal(b, &input); e != nil {
			r.Problem = "invalid rule object"
		} else if e := validateFields(b, "glob", "template"); e != nil {
			r.Problem = e.Error()
		} else {
			r.Pattern = input.Glob
			r.Template = input.Template
			p, relative, e := normalizeGlob(input.Glob)
			if e != nil {
				r.Problem = e.Error()
			} else {
				r.Pattern = p
				r.Relative = relative
				if !validProfile(r.Template) && !strings.HasPrefix(r.Template, "named:") {
					r.Problem = "unknown template ID"
				}
				if r.Template == "auto" || r.Template == "named:" {
					r.Problem = "rule requires a concrete template (not Auto)"
				}
			}
		}
		result = append(result, r)
	}
	return result, nil
}
func ruleRelativePath(root, file string) (string, bool) {
	if !filepath.IsAbs(file) {
		return "", false
	}
	if root == "" {
		root = filepath.Dir(file)
	}
	if !filepath.IsAbs(root) || !underRoot(root, file) {
		return "", false
	}
	rel, e := filepath.Rel(root, file)
	if e != nil || rel == "." {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if len(rel) > 4096 || strings.Count(rel, "/") >= 64 {
		return "", false
	}
	return rel, true
}

// Dynamic programming bounds recursive wildcard matching to at most 65×65
// states, rather than exponential backtracking across repeated ** segments.
func matchRule(r fileRule, rel string, fold bool) bool {
	glob := r.Pattern
	if fold {
		glob = strings.ToLower(glob)
		rel = strings.ToLower(rel)
	}
	if !r.Relative {
		if glob == "**" {
			return true
		}
		ok, _ := path.Match(glob, path.Base(rel))
		return ok
	}
	parts, segments := strings.Split(glob, "/"), strings.Split(rel, "/")
	if len(parts) > 64 || len(segments) > 64 {
		return false
	}
	var dp [65][65]bool
	dp[0][0] = true
	for i, part := range parts {
		for j := 0; j <= len(segments); j++ {
			if part == "**" {
				if dp[i][j] || (j > 0 && dp[i+1][j-1]) {
					dp[i+1][j] = true
				}
			} else if j > 0 && dp[i][j-1] {
				ok, _ := path.Match(part, segments[j-1])
				dp[i+1][j] = ok
			}
		}
	}
	return dp[len(parts)][len(segments)]
}
func (s runSettings) ruleTargetError(r fileRule) string {
	if r.Problem != "" {
		return r.Problem
	}
	if strings.HasPrefix(r.Template, "named:") {
		if _, e := selectedNamed(s.NamedTemplates, strings.TrimPrefix(r.Template, "named:")); e != nil {
			return e.Error()
		}
	}
	return ""
}
func (s runSettings) fileRoute(root, file string) (fileRule, bool) {
	if raw := strings.TrimSpace(s.FileRules); raw == "" || raw == "[]" {
		return fileRule{}, false
	}
	rel, ok := ruleRelativePath(root, file)
	if !ok {
		return fileRule{}, false
	}
	rules, e := s.fileRules()
	if e != nil {
		return fileRule{}, false
	}
	for _, r := range rules {
		if r.Problem == "" && matchRule(r, rel, runtime.GOOS == "windows") && s.ruleTargetError(r) == "" {
			return r, true
		}
	}
	return fileRule{}, false
}
func (r fileRule) reason() string {
	return fmt.Sprintf("Auto: file rule #%d %s → %s", r.Number, r.Pattern, r.Template)
}
func (s runSettings) fileRuleRows(root, file string) []map[string]string {
	rules, e := s.fileRules()
	if e != nil {
		return []map[string]string{toolRow("File rules · CONFIG ERROR", e.Error())}
	}
	rows := []map[string]string{}
	winner, matched := s.fileRoute(root, file)
	rel, haveFile := ruleRelativePath(root, file)
	for _, r := range rules {
		label := fmt.Sprintf("File rule #%d", r.Number)
		if e := s.ruleTargetError(r); e != "" {
			rows = append(rows, toolRow(label+" · CONFIG ERROR", r.Pattern+": "+e))
			continue
		}
		status := "READY"
		if haveFile && matchRule(r, rel, runtime.GOOS == "windows") {
			status = "SHADOWED"
			if matched && winner.Number == r.Number {
				status = "FIRST MATCH (Auto)"
			}
		}
		rows = append(rows, toolRow(label+" · "+status, r.Pattern+" → "+r.Template))
	}
	return rows
}
