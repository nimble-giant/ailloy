package mold

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// Given a mold with no output mapping whose tree holds a nested .git (a
// vendored checkout, or a submodule's .git file)
// When temper validates it
// Then it reports the refusal cast gives, naming the dest, and a tree
// without one still passes
func TestTemper_RefusesGitDestWithoutOutputMapping(t *testing.T) {
	for _, tc := range []struct {
		name, gitPath string
	}{
		{"no .git", ""},
		{"vendored checkout", "commands/vendor/x/.git/HEAD"},
		{"submodule .git file", "skills/foo/.git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"mold.yaml":         &fstest.MapFile{Data: []byte("apiVersion: v1\nkind: mold\nname: test-mold\nversion: 1.0.0\n")},
				"commands/hello.md": &fstest.MapFile{Data: []byte("# Hello\n")},
			}
			if tc.gitPath != "" {
				fsys[tc.gitPath] = &fstest.MapFile{Data: []byte("ref: refs/heads/main\n")}
			}
			var errs []string
			for _, d := range Temper(fsys).Errors() {
				errs = append(errs, d.Message)
			}
			got := strings.Join(errs, "\n")
			if tc.gitPath == "" {
				if got != "" {
					t.Fatalf("Temper errors = %q, want none", got)
				}
				return
			}
			if !strings.Contains(got, "opens .git") || !strings.Contains(got, strconv.Quote(tc.gitPath)) {
				t.Fatalf("Temper errors = %q, want the refusal naming %q", got, tc.gitPath)
			}
		})
	}
}
