package mold

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// Given ore and ingot install names
// When CheckInstallName checks them
// Then an ore's is accepted exactly when it is snake_case, the rule `ailloy
// ore add` applies, and an ingot's when it is one path segment that no
// filesystem opens as .git; every refusal wraps ErrInstallName and quotes
// the name
func TestCheckInstallName(t *testing.T) {
	for _, tc := range []struct {
		kind, name string
		ok         bool
	}{
		{"ore", "status", true},
		{"ore", "agent_targets", true},
		{"ore", "github_status", true},
		{"ore", "a", true},
		{"ore", "ore2", true},
		{"ore", "", false},
		{"ore", ".", false},
		{"ore", "..", false},
		{"ore", "../../.git/hooks", false},
		{"ore", "a/b", false},
		{"ore", `a\b`, false},
		{"ore", "/abs", false},
		{"ore", "C:x", false},
		{"ore", ".git", false},
		{"ore", "GIT~1", false},
		{"ore", "Status", false},
		{"ore", "status-ore", false},
		{"ore", "2fa", false},
		{"ore", "_status", false},
		{"ore", "status\n", false},

		{"ingot", "team-preamble", true},
		{"ingot", "github-patterns", true},
		{"ingot", "pr-helpers", true},
		{"ingot", "pr-format", true},
		{"ingot", "My_Ingot", true},
		{"ingot", "v1.2", true},
		{"ingot", "a..b", true},
		{"ingot", "git", true},
		{"ingot", ".gitignore", true},
		{"ingot", ".github", true},
		{"ingot", "GIT~X", true},
		{"ingot", "", false},
		{"ingot", ".", false},
		{"ingot", "..", false},
		{"ingot", "...", false},
		{"ingot", ". ", false},
		{"ingot", ".. ", false},
		{"ingot", "../x", false},
		{"ingot", "a/b", false},
		{"ingot", `a\b`, false},
		{"ingot", `..\x`, false},
		{"ingot", "/abs", false},
		{"ingot", "C:x", false},
		{"ingot", "x:y", false},
		{"ingot", ".git", false},
		{"ingot", ".GIT", false},
		{"ingot", ".git.", false},
		{"ingot", ".git ", false},
		{"ingot", "GIT~1", false},
		{"ingot", "git~12", false},
		{"ingot", ".g\u200cit", false},
		{"ingot", "\ufeff.git", false},

		{"mold", "status", false},
		{"", "status", false},
	} {
		err := CheckInstallName(tc.kind, tc.name)
		if (err == nil) != tc.ok {
			t.Errorf("CheckInstallName(%q, %q) = %v, want ok=%v", tc.kind, tc.name, err, tc.ok)
			continue
		}
		if err != nil {
			if !errors.Is(err, ErrInstallName) {
				t.Errorf("CheckInstallName(%q, %q) = %v, want it to wrap ErrInstallName", tc.kind, tc.name, err)
			}
			if !strings.Contains(err.Error(), strconv.Quote(tc.name)) {
				t.Errorf("CheckInstallName(%q, %q) = %v, want it to quote the name", tc.kind, tc.name, err)
			}
		}
	}
}

// Given install names recorded in installed.yaml
// When CheckInstallDir checks them before a removal
// Then a name is accepted when it is one path segment, legacy names that
// are not snake_case included, and refused when .ailloy/<kind>s/<name> would
// be that directory itself, its parent or a path below another directory
func TestCheckInstallDir(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"status", true},
		{"My-Status", true},
		{"team-preamble", true},
		{"a..b", true},
		{"", false},
		{".", false},
		{"..", false},
		{"...", false},
		{". .", false},
		{"../../.git", false},
		{"a/b", false},
		{"a/", false},
		{`a\b`, false},
		{"/abs", false},
		{"C:x", false},
		{"x:", false},
	} {
		err := CheckInstallDir(tc.name)
		if (err == nil) != tc.ok {
			t.Errorf("CheckInstallDir(%q) = %v, want ok=%v", tc.name, err, tc.ok)
			continue
		}
		if err != nil {
			if !errors.Is(err, ErrInstallName) {
				t.Errorf("CheckInstallDir(%q) = %v, want it to wrap ErrInstallName", tc.name, err)
			}
			if !strings.Contains(err.Error(), strconv.Quote(tc.name)) {
				t.Errorf("CheckInstallDir(%q) = %v, want it to quote the name", tc.name, err)
			}
		}
	}
}
