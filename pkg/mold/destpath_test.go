package mold

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCanonicalDest(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"./.github/workflows/a.yml", ".github/workflows/a.yml"},
		{"x/../.github/workflows/b.yml", ".github/workflows/b.yml"},
		{".github//workflows/c.yml", ".github/workflows/c.yml"},
		{".github/agents/../workflows/d.yml", ".github/workflows/d.yml"},
		{"./AGENTS.md", "AGENTS.md"},
		{"AGENTS.md", "AGENTS.md"},
		{".github/agents/a.agent.md", ".github/agents/a.agent.md"},
		{".github/copilot-instructions.md", ".github/copilot-instructions.md"},
		{"docs/.GITHUB/x.md", "docs/.GITHUB/x.md"},
		{".githubx/a.md", ".githubx/a.md"},
		{".github/workflows-docs/a.md", ".github/workflows-docs/a.md"},
	} {
		got, err := CanonicalDest(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("CanonicalDest(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}

	const githubAlias = `is how some filesystems spell ".github"`
	const workflowsAlias = `is how some filesystems spell "workflows"`
	for _, tc := range []struct{ in, wantErr string }{
		{"", "empty"},
		{".", "not a file path"},
		{"./", "not a file path"},
		{"..", "escapes the project"},
		{"../x.yml", "escapes the project"},
		{"a/../../x.yml", "escapes the project"},
		{"/abs/x.yml", "is absolute"},
		{`.github\workflows\x.yml`, "backslashes and colons are not allowed"},
		{`docs\x.md`, "backslashes and colons are not allowed"},
		{"C:x.yml", "backslashes and colons are not allowed"},
		{".github::$INDEX_ALLOCATION/workflows/x.yml", "backslashes and colons are not allowed"},
		{".GITHUB/workflows/x.yml", githubAlias},
		{".Github/x.md", githubAlias},
		{".GİTHUB/x.md", githubAlias},
		{".gıthub/x.md", githubAlias},
		{".github./workflows/x.yml", githubAlias},
		{".github /workflows/x.yml", githubAlias},
		{".github. ./x.md", githubAlias},
		{"GITHUB~1/workflows/x.yml", githubAlias},
		{"github~12/x.md", githubAlias},
		{".git\u200chub/workflows/x.yml", githubAlias},
		{"\ufeff.github/x.md", githubAlias},
		{".github/WORKFLOWS/x.yml", workflowsAlias},
		{".github/Workflows/x.yml", workflowsAlias},
		{".github/workflows./x.yml", workflowsAlias},
		{".github/workflows /x.yml", workflowsAlias},
		{".github/WORKFL~1/x.yml", workflowsAlias},
	} {
		got, err := CanonicalDest(tc.in)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("CanonicalDest(%q) = %q, %v; want an error saying %q", tc.in, got, err, tc.wantErr)
			continue
		}
		if tc.in != "" && !strings.Contains(err.Error(), strconv.Quote(tc.in)) {
			t.Errorf("CanonicalDest(%q) error %q does not name the dest", tc.in, err)
		}
	}
}

// Given file mappings, an ore's own output entry and a consumer from: entry
// whose dests are spelled non-canonically
// When they are resolved
// Then every DestPath is canonical, so the gate, the writers and
// installed.yaml all see .github/workflows/..., and spellings of one path
// dedupe to the consumer's entry
func TestResolveFiles_CanonicalDest(t *testing.T) {
	moldFS := fstest.MapFS{
		"wf/a.yml":  &fstest.MapFile{Data: []byte("a")},
		"wf/b.yml":  &fstest.MapFile{Data: []byte("b")},
		"AGENTS.md": &fstest.MapFile{Data: []byte("x")},
	}
	oreFS := fstest.MapFS{
		"blanks/o.yml": &fstest.MapFile{Data: []byte("o")},
		"blanks/f.yml": &fstest.MapFile{Data: []byte("f")},
		"blanks/r.md":  &fstest.MapFile{Data: []byte("r")},
	}
	output := map[string]any{
		"wf/a.yml":  "./.github/workflows/a.yml",
		"wf/b.yml":  "x/../.github/workflows/b.yml",
		"AGENTS.md": "./AGENTS.md",
		"f":         map[string]any{"from": "ore/ns/blanks/f.yml", "dest": ".github//workflows/f.yml"},
	}
	ores := []OreSource{{Namespace: "ns", FS: oreFS, Output: map[string]any{
		"blanks/o.yml": "./.github/workflows/o.yml",
		"blanks/r.md":  "AGENTS.md",
	}}}
	files, err := ResolveFilesWithOreSources(output, moldFS, ores, TargetsFor(nil))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		if _, dup := got[f.DestPath]; dup {
			t.Errorf("dest %q resolved twice", f.DestPath)
		}
		got[f.DestPath] = f.Origin
		if strings.HasPrefix(f.DestPath, ".github/") != f.WorkflowGated() {
			t.Errorf("%q: WorkflowGated() = %v", f.DestPath, f.WorkflowGated())
		}
	}
	want := map[string]string{
		".github/workflows/a.yml": "",
		".github/workflows/b.yml": "",
		".github/workflows/f.yml": "ns",
		".github/workflows/o.yml": "ns",
		"AGENTS.md":               "",
	}
	if len(got) != len(want) {
		t.Errorf("resolved %v, want %v", got, want)
	}
	for dest, origin := range want {
		if o, ok := got[dest]; !ok || o != origin {
			t.Errorf("dest %q: origin %q (present %v), want %q", dest, o, ok, origin)
		}
	}
}

// Given an alias or escaping dest in each place a dest can come from
// When it is resolved
// Then resolution fails with an error naming the source and the dest
func TestResolveFiles_RefusesAliasAndEscapingDests(t *testing.T) {
	moldFS := fstest.MapFS{
		"commands/x.md": &fstest.MapFile{Data: []byte("x")},
		"wf/a.yml":      &fstest.MapFile{Data: []byte("a")},
	}
	oreFS := fstest.MapFS{"o.yml": &fstest.MapFile{Data: []byte("o")}}
	for _, tc := range []struct {
		name    string
		output  any
		ores    []OreSource
		wantErr []string
	}{
		{"file mapping alias", map[string]any{"wf/a.yml": ".GITHUB/workflows/a.yml"}, nil,
			[]string{`output for "wf/a.yml"`, `".GITHUB/workflows/a.yml"`, `spell ".github"`}},
		{"dir mapping alias", map[string]any{"wf": ".Github/workflows"}, nil,
			[]string{`output for "wf/a.yml"`, `spell ".github"`}},
		{"string output escape", "../x", nil,
			[]string{"escapes the project"}},
		{"absolute file mapping", map[string]any{"wf/a.yml": "/etc/a.yml"}, nil,
			[]string{`"/etc/a.yml" is absolute`}},
		{"ore output escape", map[string]any{"commands": ".claude/commands"},
			[]OreSource{{Namespace: "ns", FS: oreFS, Output: map[string]any{"o.yml": "../o.yml"}}},
			[]string{`output for "o.yml"`, "escapes the project"}},
		{"from entry alias", map[string]any{"f": map[string]any{"from": "ore/ns/o.yml", "dest": "GITHUB~1/workflows/o.yml"}},
			[]OreSource{{Namespace: "ns", FS: oreFS}},
			[]string{`"ore/ns/o.yml"`, `spell ".github"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveFilesWithOreSources(tc.output, moldFS, tc.ores, TargetsFor(nil))
			if err == nil {
				t.Fatal("want an error")
			}
			for _, want := range tc.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func writeFile(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowsAlias(t *testing.T) {
	workflows := func(t *testing.T, root string) {
		if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, root string)
		dest  string
		want  bool
	}{
		{"dir link to .github", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, ".github", filepath.Join(root, "ci"))
		}, "ci/workflows/x.yml", true},
		{"absolute dir link to workflows", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, filepath.Join(root, ".github", "workflows"), filepath.Join(root, "w"))
		}, "w/x.yml", true},
		{"dir link to workflows", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, ".github/workflows", filepath.Join(root, "w"))
		}, "w/x.yml", true},
		{"dir link into a workflows subdir", func(t *testing.T, root string) {
			workflows(t, root)
			writeFile(t, filepath.Join(root, ".github", "workflows", "sub", "keep"))
			symlink(t, "../.github/workflows/sub", filepath.Join(root, "tools", "s"))
		}, "tools/s/x.yml", true},
		{"file link to a workflow", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github", "workflows", "ci.yml"))
			symlink(t, ".github/workflows/ci.yml", filepath.Join(root, "notes.yml"))
		}, "notes.yml", true},
		{"dangling file link into workflows", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, ".github/workflows/new.yml", filepath.Join(root, "new.yml"))
		}, "new.yml", true},
		{"chained file links", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github", "workflows", "ci.yml"))
			symlink(t, ".github/workflows/ci.yml", filepath.Join(root, "b.yml"))
			symlink(t, "b.yml", filepath.Join(root, "a.yml"))
		}, "a.yml", true},
		{"relative link resolved from its real dir", func(t *testing.T, root string) {
			workflows(t, root)
			if err := os.MkdirAll(filepath.Join(root, ".github", "notes"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".github/notes", filepath.Join(root, "x"))
			symlink(t, "../workflows/ci.yml", filepath.Join(root, ".github", "notes", "l.yml"))
		}, "x/l.yml", true},
		{"file link that climbs back out of a dir link", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github", "workflows", "deep", "keep"))
			symlink(t, ".github/workflows/deep", filepath.Join(root, "sub"))
			symlink(t, "sub/../ci.yml", filepath.Join(root, "notes.yml"))
		}, "notes.yml", true},
		{"dir link that climbs back out of a dir link", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github", "workflows", "deep", "keep"))
			symlink(t, ".github/workflows/deep", filepath.Join(root, "sub"))
			symlink(t, "sub/..", filepath.Join(root, "d"))
		}, "d/x.yml", true},
		{"dir link to a .github alias", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, ".GITHUB", "workflows"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".GITHUB", filepath.Join(root, "ci"))
		}, "ci/workflows/x.yml", true},
		{"workflows not created yet", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, ".github"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".github", filepath.Join(root, "ci"))
		}, "ci/workflows/x.yml", true},
		{"link loop fails closed", func(t *testing.T, root string) {
			symlink(t, "b", filepath.Join(root, "a"))
			symlink(t, "a", filepath.Join(root, "b"))
		}, "a", true},
		{"workflows by its real path, with .github a link", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, ".config", "gh", "workflows"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".config/gh", filepath.Join(root, ".github"))
		}, ".config/gh/workflows/x.yml", true},
		{"spelled path", workflows, ".github/workflows/x.yml", true},
		{"file link elsewhere in .github", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github", "copilot-instructions.md"))
			symlink(t, ".github/copilot-instructions.md", filepath.Join(root, "AGENTS.md"))
		}, "AGENTS.md", false},
		{"dir link to .github, outside workflows", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, ".github", filepath.Join(root, "ci"))
		}, "ci/agents/a.md", false},
		{"link out of the project", func(t *testing.T, root string) {
			workflows(t, root)
			symlink(t, t.TempDir(), filepath.Join(root, "ext"))
		}, "ext/workflows/x.yml", false},
		{"plain path", workflows, "docs/x.md", false},
		{"no .github", func(t *testing.T, root string) {}, "ci/workflows/x.yml", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)
			if got := WorkflowsAlias(root, tc.dest); got != tc.want {
				t.Errorf("WorkflowsAlias(%q) = %v, want %v", tc.dest, got, tc.want)
			}
		})
	}
}

// The real filesystem check, on a filesystem that folds case (macOS, Windows).
// Linux CI pins the same spellings without a filesystem through
// TestCanonicalDest and TestResolvedFile_WorkflowGated.
func TestWorkflowsAlias_CaseInsensitiveFilesystem(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "probe"))
	if _, err := os.Stat(filepath.Join(root, "PROBE")); err != nil {
		t.Skip("temp dir is case-sensitive")
	}
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{".GITHUB/workflows/x.yml", ".github/WORKFLOWS/x.yml", ".Github/Workflows/x.yml"} {
		if !WorkflowsAlias(root, dest) {
			t.Errorf("WorkflowsAlias(%q) = false on a case-insensitive filesystem", dest)
		}
	}
}
