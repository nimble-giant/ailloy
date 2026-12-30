package mold

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const opensGit = "opens .git"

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
		{".gitignore", ".gitignore"},
		{".gitattributes", ".gitattributes"},
		{".gitmodules", ".gitmodules"},
		{".gitkeep", ".gitkeep"},
		{"docs/.gitkeep", "docs/.gitkeep"},
		{".gitlab-ci.yml", ".gitlab-ci.yml"},
		{".git-blame-ignore-revs", ".git-blame-ignore-revs"},
		{".gitx/a.md", ".gitx/a.md"},
		{"..git/x.md", "..git/x.md"},
		{".git~1/x.md", ".git~1/x.md"},
		{"git/config", "git/config"},
		{"docs/git~/x.md", "docs/git~/x.md"},
		{"a/.git/../b.md", "a/b.md"},
	} {
		got, err := CanonicalDest(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("CanonicalDest(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}

	const githubAlias = `is how some filesystems spell ".github"`
	const workflowsAlias = `is how some filesystems spell "workflows"`
	const dotsAndSpaces = "is made only of dots and spaces"
	for _, tc := range []struct{ in, wantErr string }{
		{"", "empty"},
		{".", "not a file path"},
		{"./", "not a file path"},
		{"..", "escapes the project"},
		{"../x.yml", "escapes the project"},
		{"a/../../x.yml", "escapes the project"},
		{"/abs/x.yml", "is absolute"},
		{".. /x.md", dotsAndSpaces},
		{"a/.. /x.md", dotsAndSpaces},
		{"... /x.md", dotsAndSpaces},
		{". /x.md", dotsAndSpaces},
		{" /x.md", dotsAndSpaces},
		{"docs/.../x.md", dotsAndSpaces},
		{"docs/.. ", dotsAndSpaces},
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
		{".git\u200fhub/x.md", githubAlias},
		{".git\u202ahub/x.md", githubAlias},
		{".git\u202ehub/x.md", githubAlias},
		{".git\u206ahub/x.md", githubAlias},
		{".git\u206fhub/x.md", githubAlias},
		{"\ufeff.github/x.md", githubAlias},
		{".github/WORKFLOWS/x.yml", workflowsAlias},
		{".github/Workflows/x.yml", workflowsAlias},
		{".github/workflows./x.yml", workflowsAlias},
		{".github/workflows /x.yml", workflowsAlias},
		{".github/WORKFL~1/x.yml", workflowsAlias},
		{".github/wor\u212aflows/x.yml", workflowsAlias},
		{".github/workflow\u017f/x.yml", workflowsAlias},
		{".git/hooks/pre-commit", opensGit},
		{".git/config", opensGit},
		{".git", opensGit},
		{".git/", opensGit},
		{"sub/.git/config", opensGit},
		{"vendor/x/.git/hooks/post-checkout", opensGit},
		{"docs/.git", opensGit},
		{"./.git/config", opensGit},
		{"x/../.git/config", opensGit},
		{".GIT/hooks/pre-commit", opensGit},
		{".Git/config", opensGit},
		{".gİt/config", opensGit},
		{".gıt/config", opensGit},
		{".git./config", opensGit},
		{".git /config", opensGit},
		{".git. ./config", opensGit},
		{"GIT~1/config", opensGit},
		{"git~1/hooks/pre-commit", opensGit},
		{"git~12/config", opensGit},
		{".g\u200cit/config", opensGit},
		{".git\u200d/config", opensGit},
		{".gi\u206at/config", opensGit},
		{"\ufeff.git/config", opensGit},
		{"docs/.GIT/config", opensGit},
		{".GITHUB/.git/x", opensGit},
		{".git::$INDEX_ALLOCATION/hooks/x", "backslashes and colons are not allowed"},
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
		{"dir mapping into .git", map[string]any{"wf": ".git/hooks"}, nil,
			[]string{`output for "wf/a.yml"`, `".git/hooks/a.yml"`, opensGit}},
		{"string output .git", ".git", nil,
			[]string{`".git/commands/x.md"`, opensGit}},
		{"ore output into .git", map[string]any{"commands": ".claude/commands"},
			[]OreSource{{Namespace: "ns", FS: oreFS, Output: map[string]any{"o.yml": ".git/config"}}},
			[]string{`output for "o.yml"`, `".git/config"`, opensGit}},
		{"from entry into .git", map[string]any{"f": map[string]any{"from": "ore/ns/o.yml", "dest": ".git/hooks/pre-commit"}},
			[]OreSource{{Namespace: "ns", FS: oreFS}},
			[]string{`"ore/ns/o.yml"`, `".git/hooks/pre-commit"`, opensGit}},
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

// Given a harness declared in flux whose agents surface is under .git
// When a targets: entry expands for it and resolves
// Then resolution refuses the expanded dest
func TestResolveFiles_RefusesTargetsExpandedIntoGit(t *testing.T) {
	flux := map[string]any{
		"agent": map[string]any{"targets": []any{"rogue"}},
		"ore": map[string]any{"agent_targets": map[string]any{
			"enabled":   true,
			"harnesses": map[string]any{"rogue": map[string]any{"agents": ".git/hooks"}},
		}},
		"output": map[string]any{"agents": map[string]any{"targets": "agents"}},
	}
	output, err := OutputFor(flux)
	if err != nil {
		t.Fatal(err)
	}
	moldFS := fstest.MapFS{"agents/pre-commit": &fstest.MapFile{Data: []byte("x")}}
	_, err = ResolveFilesWithOreSources(output, moldFS, nil, TargetsFor(flux))
	if err == nil || !strings.Contains(err.Error(), opensGit) || !strings.Contains(err.Error(), `".git/hooks/pre-commit"`) {
		t.Fatalf("err = %v, want a refusal naming .git/hooks/pre-commit", err)
	}
}

func TestNamesGit(t *testing.T) {
	for _, seg := range []string{".git", ".GIT", ".git.", ".git ", ".git:x", ".git::$INDEX_ALLOCATION", "GIT~1", "git~7", ".g\u200cit", "\ufeff.git"} {
		if !namesGit(seg) {
			t.Errorf("namesGit(%q) = false, want true", seg)
		}
	}
	for _, seg := range []string{".github", ".gitignore", ".gitkeep", "git", "git~", "git~a", ".git~1", "..git", "x.git"} {
		if namesGit(seg) {
			t.Errorf("namesGit(%q) = true, want false", seg)
		}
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

func TestLandsInWorkflows(t *testing.T) {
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
		{"workflows alias not created yet", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, ".github"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".github", filepath.Join(root, "ci"))
		}, "ci/WORKFLOWS/x.yml", true},
		{"workflows by its real path, with .github a link", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, ".config", "gh", "workflows"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, ".config/gh", filepath.Join(root, ".github"))
		}, ".config/gh/workflows/x.yml", true},
		{"linked .github, workflows not created yet", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, "config", "gh"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, "config/gh", filepath.Join(root, ".github"))
		}, "config/gh/workflows/x.yml", true},
		{"link into a .github linked outside the root, workflows not created yet", func(t *testing.T, root string) {
			symlink(t, t.TempDir(), filepath.Join(root, ".github"))
			symlink(t, ".github", filepath.Join(root, "ci"))
		}, "ci/workflows/x.yml", true},
		{"linked .github, workflows alias not created yet", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, "config", "gh"), 0o750); err != nil {
				t.Fatal(err)
			}
			symlink(t, "config/gh", filepath.Join(root, ".github"))
		}, "config/gh/WORKFLOWS/x.yml", true},
		{"workflows alias under a .github not created yet", func(t *testing.T, root string) {
			symlink(t, ".", filepath.Join(root, "ci"))
		}, "ci/.github/WORKFLOWS/x.yml", true},
		{".github alias not created yet", func(t *testing.T, root string) {
			symlink(t, ".", filepath.Join(root, "ci"))
		}, "ci/.GITHUB/workflows/x.yml", true},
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
		{".github a regular file", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".github"))
		}, "docs/x.md", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)
			r, err := NewDestRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := r.LandsInWorkflows(tc.dest); got != tc.want || err != nil {
				t.Errorf("LandsInWorkflows(%q) = %v, %v; want %v", tc.dest, got, err, tc.want)
			}
		})
	}
}

// Given a cast root with no .github yet, spelled other than the way a link
// in it reaches the root (on macOS and Windows a case variant, a firmlink or
// an 8.3 name; a symlink to the root stands in for one here, so the test runs
// on Linux CI too)
// When a dest goes through that link into the root's .github/workflows
// Then it lands there: the mold's own .github/ agent files create .github
// before that write, and MkdirAll then creates workflows through the link;
// the same names anywhere but directly in the root do not
func TestLandsInWorkflows_RootSpelledAnotherWay(t *testing.T) {
	rootDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	symlink(t, rootDir, alias)
	symlink(t, filepath.Join(rootDir, ".github"), filepath.Join(rootDir, "x"))
	symlink(t, filepath.Join(rootDir, ".GITHUB"), filepath.Join(rootDir, "y"))
	symlink(t, rootDir, filepath.Join(rootDir, "self"))
	r, err := NewDestRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	r.path = alias // as NewDestRoot keeps a working directory typed in another case
	for _, tc := range []struct {
		dest string
		want bool
	}{
		{"x/workflows/e.yml", true},
		{"x/WORKFLOWS/e.yml", true},
		{"y/workflows/e.yml", true},
		{"self/.github/workflows/e.yml", true},
		{"x/agents/a.md", false},
		{"self/workflows/e.md", false},
		{"self/docs/.github/workflows/e.md", false},
	} {
		if got, err := r.LandsInWorkflows(tc.dest); got != tc.want || err != nil {
			t.Errorf("LandsInWorkflows(%q) = %v, %v with the root spelled another way; want %v", tc.dest, got, err, tc.want)
		}
	}
}

// The same on a filesystem that folds case: a link that climbs out of the
// project and back in through a case variant of its name.
func TestLandsInWorkflows_CaseVariantOfRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "proj")
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(parent, "PROJ")); err != nil {
		t.Skip("temp dir is case-sensitive")
	}
	symlink(t, filepath.Join("..", "PROJ", ".github"), filepath.Join(root, "x"))
	r, err := NewDestRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.LandsInWorkflows("x/workflows/e.yml"); !got || err != nil {
		t.Errorf("LandsInWorkflows(x/workflows/e.yml) = %v, %v through ../PROJ/.github; want true", got, err)
	}
}

// Given a dest that a link puts under names that fold to .github/workflows
// first under the cast root as the root is spelled, with no .github yet
// When the root's identity is not there to match (nil here, as when looking
// the root up again fails)
// Then the names alone still count: under the root's own spelling they need
// no lookup
func TestLandsInWorkflows_NamesUnderRootSpelling(t *testing.T) {
	root := t.TempDir()
	symlink(t, ".", filepath.Join(root, "ci"))
	r, err := NewDestRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	r.fi = nil
	for _, dest := range []string{"ci/.github/workflows/x.yml", "ci/.github/WORKFLOWS/x.yml", "ci/.GITHUB/workflows/x.yml"} {
		if got, err := r.LandsInWorkflows(dest); !got || err != nil {
			t.Errorf("LandsInWorkflows(%q) = %v, %v without the root's identity; want true", dest, got, err)
		}
	}
}

// Given a cast root reached through a symlink, as a working directory entered
// through a link is, and a link in it that climbs out by the root's real
// parent and back in
// When a dest goes through that link into .github/workflows
// Then it lands there: ".." in a link climbs from the root's real path, as
// the kernel's does, not from the spelling the root was reached by
func TestLandsInWorkflows_RootReachedThroughLink(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "real", "proj")
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(parent, "link")
	symlink(t, filepath.Join("real", "proj"), link)
	symlink(t, filepath.Join("..", "proj", ".github"), filepath.Join(root, "x"))
	t.Chdir(link) // also sets PWD, which os.Getwd returns
	for _, spelled := range []string{link, "."} {
		r, err := NewDestRoot(spelled)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.LandsInWorkflows("x/workflows/e.yml"); !got || err != nil {
			t.Errorf("NewDestRoot(%q).LandsInWorkflows(x/workflows/e.yml) = %v, %v with the root reached through a link; want true", spelled, got, err)
		}
	}
}

// Given a dest whose path cannot be followed: a link loop, or a name under a
// regular file; or a dest that is not a relative slash path
// When where it lands is checked
// Then the check reports true with the error, rather than calling it safe
func TestLandsInWorkflows_FailsClosed(t *testing.T) {
	none := func(*testing.T, string) {}
	for _, tc := range []struct {
		name    string
		setup   func(t *testing.T, root string)
		dest    string
		wantErr string
	}{
		{"empty dest", none, "", "not a relative slash path"},
		{"absolute dest", none, "/x/.github/workflows/x.yml", "not a relative slash path"},
		{"backslash", none, `.github\workflows\x.yml`, "not a relative slash path"},
		{"colon", none, ".github:x/workflows/x.yml", "not a relative slash path"},
		{"link loop", func(t *testing.T, root string) {
			symlink(t, "b", filepath.Join(root, "a"))
			symlink(t, "a", filepath.Join(root, "b"))
		}, "a", "too many levels of symbolic links"},
		{"name under a regular file", func(t *testing.T, root string) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows reports a name under a regular file as missing")
			}
			writeFile(t, filepath.Join(root, "notes"))
		}, "notes/x.yml", "not a directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)
			r, err := NewDestRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := r.LandsInWorkflows(tc.dest); !got || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("LandsInWorkflows(%q) = %v, %v; want true and an error saying %q", tc.dest, got, err, tc.wantErr)
			}
		})
	}
}

func unsearchable(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o750) })
}

// Given a cast root that cannot be resolved, whose .github/workflows cannot
// be looked up, or whose .github or .github/workflows is a dangling link
// When it is resolved for the workflow check
// Then NewDestRoot fails, so no write under it goes unchecked
func TestNewDestRoot_FailsClosed(t *testing.T) {
	t.Run("missing root", func(t *testing.T) {
		if _, err := NewDestRoot(filepath.Join(t.TempDir(), "missing")); err == nil {
			t.Error("NewDestRoot succeeded for a root that does not exist")
		}
	})
	t.Run("working directory under an unsearchable parent", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "p")
		root := filepath.Join(parent, "root")
		if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
			t.Fatal(err)
		}
		symlink(t, ".github", filepath.Join(root, "ci"))
		t.Chdir(root)
		unsearchable(t, parent)
		if _, err := os.Stat("ci/workflows"); err != nil {
			t.Fatalf("relative lookup failed, so the write would fail too: %v", err)
		}
		if _, err := NewDestRoot("."); err == nil {
			t.Error(`NewDestRoot(".") succeeded with the root's parent unsearchable; a cwd-relative write still lands in .github/workflows`)
		}
	})
	t.Run("unsearchable .github", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
			t.Fatal(err)
		}
		unsearchable(t, filepath.Join(root, ".github"))
		if _, err := NewDestRoot(root); err == nil {
			t.Error("NewDestRoot succeeded with .github/workflows impossible to look up")
		}
	})
	t.Run("dangling .github link", func(t *testing.T) {
		root := t.TempDir()
		symlink(t, "config/gh", filepath.Join(root, ".github"))
		if _, err := NewDestRoot(root); err == nil || !strings.Contains(err.Error(), "is a link to a path that does not exist") {
			t.Errorf("NewDestRoot with .github a link to a path that does not exist: err = %v, want it named", err)
		}
	})
	t.Run("dangling .github/workflows link", func(t *testing.T) {
		root := t.TempDir()
		symlink(t, "../wfdir", filepath.Join(root, ".github", "workflows"))
		if _, err := NewDestRoot(root); err == nil || !strings.Contains(err.Error(), "is a link to a path that does not exist") {
			t.Errorf("NewDestRoot with .github/workflows a link to a path that does not exist: err = %v, want it named", err)
		}
	})
}

// The real filesystem check, on a filesystem that folds case (macOS, Windows).
// Linux CI pins the same spellings without a filesystem through
// TestCanonicalDest and TestResolvedFile_WorkflowGated.
func TestLandsInWorkflows_CaseInsensitiveFilesystem(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "probe"))
	if _, err := os.Stat(filepath.Join(root, "PROBE")); err != nil {
		t.Skip("temp dir is case-sensitive")
	}
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	r, err := NewDestRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{".GITHUB/workflows/x.yml", ".github/WORKFLOWS/x.yml", ".Github/Workflows/x.yml"} {
		if got, err := r.LandsInWorkflows(dest); !got || err != nil {
			t.Errorf("LandsInWorkflows(%q) = %v, %v on a case-insensitive filesystem; want true", dest, got, err)
		}
	}
}
