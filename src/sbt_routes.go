package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type sbtRoute struct {
	Root, ProjectID, Scope, Reason string
}
type sbtRule struct {
	Number                             int
	Pattern, ProjectID, Scope, Problem string
}
type sbtRuleInput struct {
	Glob      string  `json:"glob"`
	ProjectID *string `json:"projectId"`
	Scope     string  `json:"scope"`
}

func validSbtProjectID(id string) bool {
	return id == "" || len(id) <= 120 && safeProject.MatchString(id)
}
func normalizeSbtScope(s string) (string, error) {
	switch strings.ToLower(s) {
	case "", "auto":
		return "", nil
	case "compile":
		return "Compile", nil
	case "test":
		return "Test", nil
	}
	return "", errors.New("sbt scope must be auto, Compile or Test")
}
func (s runSettings) sbtRules() ([]sbtRule, error) {
	raw := strings.TrimSpace(s.SbtProjectRules)
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	if len(raw) > 32768 {
		return nil, errors.New("sbt project rules exceed 32 KiB")
	}
	var entries []json.RawMessage
	if e := json.Unmarshal([]byte(raw), &entries); e != nil || entries == nil {
		return nil, errors.New("sbt project rules must be a JSON array")
	}
	if len(entries) > 64 {
		return nil, errors.New("at most 64 sbt project rules")
	}
	out := make([]sbtRule, 0, len(entries))
	for i, entry := range entries {
		r := sbtRule{Number: i + 1}
		var v sbtRuleInput
		if e := validateFields(entry, "glob", "projectId", "scope"); e != nil {
			r.Problem = e.Error()
		} else if e := json.Unmarshal(entry, &v); e != nil {
			r.Problem = "invalid sbt rule fields"
		} else {
			r.Pattern = v.Glob
			p, _, e := normalizeGlob(v.Glob)
			if e != nil {
				r.Problem = e.Error()
			} else if v.ProjectID == nil || !validSbtProjectID(*v.ProjectID) {
				r.Problem = "projectId must be a safe sbt ID string (empty explicitly selects build root)"
			} else if scope, e := normalizeSbtScope(v.Scope); e != nil {
				r.Problem = e.Error()
			} else {
				r.Pattern = p
				r.ProjectID = *v.ProjectID
				r.Scope = scope
			}
		}
		out = append(out, r)
	}
	return out, nil
}
func sbtScopeFor(root, at, override string) (string, error) {
	scope, e := normalizeSbtScope(override)
	if e != nil {
		return "", e
	}
	if scope != "" {
		return scope, nil
	}
	rel, e := filepath.Rel(root, at)
	if e != nil || !underRoot(root, at) {
		return "", errors.New("source outside sbt build root")
	}
	if runtime.GOOS == "windows" {
		rel = strings.ToLower(rel)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "src" && parts[i+1] == "test" {
			return "Test", nil
		}
	}
	return "Compile", nil
}
func sbtProjectLabel(id string) string {
	if id == "" {
		return "<build root>"
	}
	return id
}
func (r sbtRoute) qualified(task string) string {
	text := r.Scope + " / " + task
	if r.ProjectID != "" {
		text = r.ProjectID + " / " + text
	}
	return text
}
func (r sbtRoute) projectTask(task string) (string, error) {
	if !contains([]string{"compile", "test"}, task) {
		return "", errors.New("unsupported sbt project task")
	}
	// Preserve historical unqualified compile/test on a default root. Explicit
	// module routing and Test compilation always use scoped slash syntax.
	if task == "test" {
		if r.ProjectID == "" {
			return "test", nil
		}
		return r.ProjectID + " / Test / test", nil
	}
	if r.ProjectID == "" && r.Scope == "Compile" {
		return "compile", nil
	}
	return r.qualified("compile"), nil
}
func (s runSettings) sbtRoute(workspace, at string) (sbtRoute, error) {
	root, e := sbtBuildRoot(workspace, at)
	if e != nil {
		return sbtRoute{}, e
	}
	if root == "" {
		return sbtRoute{}, errors.New("no safe build.sbt in this workspace; open an sbt project, or explicitly select Scala CLI for standalone Scala files (requires an installed Scala CLI)")
	}
	if !underRoot(workspace, at) {
		return sbtRoute{}, errors.New("source outside workspace")
	}
	if _, e := os.Stat(at); e == nil && verifySourceScope(workspace, at) != nil {
		return sbtRoute{}, errors.New("source resolves outside workspace")
	}
	rules, e := s.sbtRules()
	if e != nil {
		return sbtRoute{}, e
	}
	// Strict fail-closed: a malformed rule could have selected a different
	// module containing a same-named main class. Never silently fall back.
	for _, r := range rules {
		if r.Problem != "" {
			return sbtRoute{}, fmt.Errorf("sbt project rule #%d: %s; fix rules before running sbt", r.Number, r.Problem)
		}
	}
	id, scope := s.ProjectID, ""
	reason := "Global projectId fallback"
	if id == "" {
		reason = "Build root fallback"
	}
	if rel, ok := ruleRelativePath(workspace, at); ok {
		for _, r := range rules {
			if matchRule(fileRule{Pattern: r.Pattern, Relative: true}, rel, runtime.GOOS == "windows") {
				id, scope = r.ProjectID, r.Scope
				reason = fmt.Sprintf("sbt rule #%d %s → %s", r.Number, r.Pattern, sbtProjectLabel(id))
				break
			}
		}
	}
	if !validSbtProjectID(id) {
		return sbtRoute{}, errors.New("invalid sbt projectId fallback")
	}
	selected, e := sbtScopeFor(root, at, scope)
	if e != nil {
		return sbtRoute{}, e
	}
	return sbtRoute{root, id, selected, reason}, nil
}
func (s runSettings) sbtRuleRows(root, at string) []map[string]string {
	rules, e := s.sbtRules()
	if e != nil {
		return []map[string]string{toolRow("sbt project rules · CONFIG ERROR", e.Error())}
	}
	rows := []map[string]string{}
	blocked := false
	for _, r := range rules {
		if r.Problem != "" {
			blocked = true
		}
	}
	rel, have := ruleRelativePath(root, at)
	winner := false
	for _, r := range rules {
		label := fmt.Sprintf("sbt project rule #%d", r.Number)
		if r.Problem != "" {
			rows = append(rows, toolRow(label+" · CONFIG ERROR", r.Problem))
			continue
		}
		status := "READY"
		if blocked {
			status = "BLOCKED (invalid rules)"
		} else if have && matchRule(fileRule{Pattern: r.Pattern, Relative: true}, rel, runtime.GOOS == "windows") {
			if !winner {
				status = "FIRST MATCH"
				winner = true
			} else {
				status = "SHADOWED"
			}
		}
		scope := r.Scope
		if scope == "" {
			scope = "auto"
		}
		rows = append(rows, toolRow(label+" · "+status, r.Pattern+" → "+sbtProjectLabel(r.ProjectID)+" / "+scope))
	}
	if !validSbtProjectID(s.ProjectID) {
		rows = append(rows, toolRow("sbt projectId fallback · CONFIG ERROR", "Invalid global sbt project ID"))
	}
	if b, e := sbtBuildRoot(root, at); root != "" && at != "" && (b != "" || e != nil) {
		if r, e := s.sbtRoute(root, at); e != nil {
			rows = append(rows, toolRow("sbt selected target · CONFIG ERROR", e.Error()))
		} else {
			rows = append(rows, toolRow("sbt selected target · "+sbtProjectLabel(r.ProjectID)+" / "+r.Scope, r.Reason))
		}
	}
	return rows
}
