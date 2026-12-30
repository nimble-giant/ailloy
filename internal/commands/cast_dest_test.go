package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/blanks"
	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

func writeDestMold(t *testing.T, output map[string]string) string {
	t.Helper()
	moldDir := filepath.Join(t.TempDir(), "mold")
	files := map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: dest-probe\nversion: 1.0.0\n",
	}
	srcs := make([]string, 0, len(output))
	for src := range output {
		srcs = append(srcs, src)
	}
	sort.Strings(srcs)
	var flux strings.Builder
	flux.WriteString("output:\n")
	for _, src := range srcs {
		fmt.Fprintf(&flux, "  %s: %q\n", src, output[src])
		files[src] = "name: " + src + "\n"
	}
	files["flux.yaml"] = flux.String()
	writeMoldTree(t, moldDir, files)
	return moldDir
}

// diskCasts are the cast paths that write to disk: cast, CastMold (recast
// and the foundries TUI) and a transitive mold dep. They write into the
// working directory, or with global into $HOME, as --global does.
var diskCasts = map[string]func(t *testing.T, moldDir string, workflows, global bool) error{
	"cast": func(t *testing.T, moldDir string, workflows, global bool) error {
		withWorkflows, castGlobal = workflows, global
		t.Cleanup(func() { withWorkflows, castGlobal = false, false })
		reader, err := blanks.NewMoldReaderFromPath(moldDir)
		if err != nil {
			t.Fatal(err)
		}
		return castProject(reader, "")
	},
	"CastMold": func(t *testing.T, moldDir string, workflows, global bool) error {
		_, err := CastMold(t.Context(), moldDir, CastOptions{WithWorkflows: workflows, Global: global})
		return err
	},
	"transitive": func(t *testing.T, moldDir string, workflows, global bool) error {
		withWorkflows, castGlobal = workflows, global
		t.Cleanup(func() { withWorkflows, castGlobal = false, false })
		destPrefix := ""
		if global {
			home, err := os.UserHomeDir()
			if err != nil {
				t.Fatal(err)
			}
			destPrefix = home
		}
		return castDestMoldAsDep(t, moldDir, destPrefix)
	},
}

func castDestMoldAsDep(t *testing.T, moldDir, destPrefix string) error {
	t.Helper()
	leaf, err := mold.LoadMold(filepath.Join(moldDir, "mold.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	fetcher := newFakeDepFetcher()
	fetcher.addMold("github.com/x/leaf", "1.0.0", &moldFixture{mold: leaf, fs: os.DirFS(moldDir)})
	root := &mold.Mold{
		APIVersion: "v1", Kind: "mold", Name: "root", Version: "1.0.0",
		Dependencies: []mold.Dependency{{Mold: "github.com/x/leaf", Version: "^1.0.0"}},
	}
	rootRef, err := foundry.ParseReference("github.com/x/root@1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	rootResult := &foundry.ResolveResult{Ref: rootRef, Resolved: foundry.ResolvedVersion{Tag: "v1.0.0", Commit: "sha-root"}}
	return castTransitiveDepsWith(fetcher, rootResult, root, map[string]any{}, destPrefix)
}

func serveDestMold(t *testing.T, moldDir string, workflows bool) *http.Response {
	t.Helper()
	return postServeCast(t, `{"mold":`+strconv.Quote(moldDir)+`,"with_workflows":`+strconv.FormatBool(workflows)+`}`)
}

func modeName(workflows bool) string {
	return "with_workflows=" + strconv.FormatBool(workflows)
}

func castModeName(workflows, global bool) string {
	if global {
		return modeName(workflows) + "/global"
	}
	return modeName(workflows)
}

// castRoot makes root the directory a disk cast writes under: the working
// directory, or $HOME with global. The other one is an empty temp dir. The
// XDG base dirs and gh's config dir get temp dirs of their own, so state a
// tool the cast runs keeps under $HOME (gh's device-id) stays out of root.
func castRoot(t *testing.T, root string, global bool) (cwd string) {
	t.Helper()
	cwd, home := root, t.TempDir()
	if global {
		cwd, home = t.TempDir(), root
	}
	t.Chdir(cwd)
	t.Setenv("HOME", home)
	for _, env := range []string{"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "GH_CONFIG_DIR"} {
		t.Setenv(env, t.TempDir())
	}
	return cwd
}

// Given plain file mappings whose dests spell .github/workflows/ in a
// non-canonical form
// When every cast path and serve render them
// Then without workflows nothing lands in .github/workflows/; with them each
// file is written at its canonical path
func TestOutputDest_NonCanonicalIsGatedOnEveryCastPath(t *testing.T) {
	output := map[string]string{
		"docs/guide.md": "./docs/guide.md",
		"wf/a.yml":      "./.github/workflows/a.yml",
		"wf/b.yml":      "x/../.github/workflows/b.yml",
		"wf/c.yml":      ".github//workflows/c.yml",
	}
	for _, workflows := range []bool{false, true} {
		want := []string{"docs/guide.md"}
		if workflows {
			want = []string{".github/workflows/a.yml", ".github/workflows/b.yml", ".github/workflows/c.yml", "docs/guide.md"}
		}
		for name, cast := range diskCasts {
			t.Run(name+"/"+modeName(workflows), func(t *testing.T) {
				project := t.TempDir()
				t.Chdir(project)
				t.Setenv("HOME", t.TempDir())
				if err := cast(t, writeDestMold(t, output), workflows, false); err != nil {
					t.Fatalf("cast: %v", err)
				}
				if got := writtenFiles(t, project); !reflect.DeepEqual(got, want) {
					t.Errorf("wrote %v, want %v", got, want)
				}
			})
		}
		t.Run("serve/"+modeName(workflows), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if got := servedFiles(t, serveDestMold(t, writeDestMold(t, output), workflows)); !reflect.DeepEqual(got, want) {
				t.Errorf("served %v, want %v", got, want)
			}
		})
	}
}

// Given a mapping that spells .github the way a case-insensitive or Windows
// filesystem reads it, or a dest that leaves the project
// When every cast path and serve render it, with or without workflows, and
// the disk casts also with --global
// Then each refuses with an error naming the dest and writes nothing, so a
// project's existing workflow is untouched
func TestOutputDest_AliasAndEscapeAreRefusedOnEveryCastPath(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "abs.yml")
	for _, tc := range []struct {
		name, dest, wantErr string
	}{
		{"case", ".GITHUB/workflows/ci.yml", `is how some filesystems spell ".github"`},
		{"trailing dot", ".github./workflows/ci.yml", `is how some filesystems spell ".github"`},
		{"short name", "GITHUB~1/workflows/ci.yml", `is how some filesystems spell ".github"`},
		{"backslash", `.github\workflows\ci.yml`, "backslashes and colons are not allowed"},
		{"parent", "../escape.yml", "escapes the project"},
		{"absolute", outside, "is absolute"},
	} {
		output := map[string]string{"docs/guide.md": "docs/guide.md", "wf/ci.yml": tc.dest}
		for _, workflows := range []bool{false, true} {
			for _, global := range []bool{false, true} {
				for name, cast := range diskCasts {
					t.Run(tc.name+"/"+name+"/"+castModeName(workflows, global), func(t *testing.T) {
						parent := t.TempDir()
						root := filepath.Join(parent, "root")
						writeMoldTree(t, root, map[string]string{".github/workflows/ci.yml": "original\n"})
						cwd := castRoot(t, root, global)
						err := cast(t, writeDestMold(t, output), workflows, global)
						if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), strconv.Quote(tc.dest)) {
							t.Fatalf("err = %v, want it to name %q and say %q", err, tc.dest, tc.wantErr)
						}
						if got := writtenFiles(t, root); !reflect.DeepEqual(got, []string{".github/workflows/ci.yml"}) {
							t.Errorf("wrote %v, want only the existing workflow", got)
						}
						if b, _ := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml")); string(b) != "original\n" {
							t.Errorf("existing workflow = %q, want it untouched", b)
						}
						if global {
							if got := writtenFiles(t, cwd); len(got) != 0 {
								t.Errorf("a --global cast wrote %v into the working directory", got)
							}
						}
						for _, p := range []string{filepath.Join(parent, "escape.yml"), outside} {
							if _, err := os.Stat(p); err == nil {
								t.Errorf("wrote %s outside the project", p)
							}
						}
					})
				}
			}
			t.Run(tc.name+"/serve/"+modeName(workflows), func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				resp := serveDestMold(t, writeDestMold(t, output), workflows)
				if resp.StatusCode != http.StatusUnprocessableEntity {
					t.Fatalf("status = %d, want 422", resp.StatusCode)
				}
				var body struct {
					Error string `json:"error"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(body.Error, "resolving output files") || !strings.Contains(body.Error, tc.wantErr) {
					t.Errorf("error = %q, want the resolver's refusal %q", body.Error, tc.wantErr)
				}
			})
		}
	}
}

// Given a project, or with --global a $HOME, whose .git holds an executable
// pre-commit hook and a config, and a mold that maps a file into a .git
// directory
// When every disk cast path casts it, with or without workflows, and serve
// renders it
// Then each refuses with an error naming the dest before writing any of the
// mold's files, and the hook and the configs are byte-identical
func TestOutputDest_GitDirIsRefusedOnEveryCastPath(t *testing.T) {
	const hook, config = "#!/bin/sh\necho original\n", "[core]\n\tbare = false\n"
	seeded := map[string]string{".git/hooks/pre-commit": hook, ".git/config": config, "sub/.git/config": config}
	seededPaths := make([]string, 0, len(seeded))
	for p := range seeded {
		seededPaths = append(seededPaths, p)
	}
	sort.Strings(seededPaths)
	for _, tc := range []struct{ name, dest string }{
		{"hook", ".git/hooks/pre-commit"},
		{"config", ".git/config"},
		{"case", ".GIT/hooks/pre-commit"},
		{"short name", "GIT~1/hooks/pre-commit"},
		{"nested", "sub/.git/config"},
		{"non-canonical", "./.git/config"},
	} {
		output := map[string]string{"docs/guide.md": "docs/guide.md", "hooks/pre-commit": tc.dest}
		for _, workflows := range []bool{false, true} {
			for _, global := range []bool{false, true} {
				for name, cast := range diskCasts {
					t.Run(tc.name+"/"+name+"/"+castModeName(workflows, global), func(t *testing.T) {
						root := filepath.Join(t.TempDir(), "root")
						writeMoldTree(t, root, seeded)
						hookPath := filepath.Join(root, ".git", "hooks", "pre-commit")
						if err := os.Chmod(hookPath, 0o755); err != nil {
							t.Fatal(err)
						}
						cwd := castRoot(t, root, global)
						err := cast(t, writeDestMold(t, output), workflows, global)
						if err == nil || !strings.Contains(err.Error(), "opens .git") || !strings.Contains(err.Error(), strconv.Quote(tc.dest)) {
							t.Fatalf("err = %v, want it to name %q and say it opens .git", err, tc.dest)
						}
						if got := writtenFiles(t, root); !reflect.DeepEqual(got, seededPaths) {
							t.Errorf("wrote %v, want only the seeded %v", got, seededPaths)
						}
						for p, want := range seeded {
							if b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))); string(b) != want {
								t.Errorf("%s = %q, want it untouched", p, b)
							}
						}
						fi, err := os.Stat(hookPath)
						if err != nil {
							t.Fatal(err)
						}
						if fi.Mode().Perm() != 0o755 {
							t.Errorf("hook mode = %v, want 0755", fi.Mode().Perm())
						}
						for _, dir := range []string{root, cwd} {
							if _, err := os.Stat(filepath.Join(dir, ".ailloy")); !os.IsNotExist(err) {
								t.Errorf("a refused cast left %s (stat err %v)", filepath.Join(dir, ".ailloy"), err)
							}
						}
						if global {
							if got := writtenFiles(t, cwd); len(got) != 0 {
								t.Errorf("a --global cast wrote %v into the working directory", got)
							}
						}
					})
				}
			}
			t.Run(tc.name+"/serve/"+modeName(workflows), func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				resp := serveDestMold(t, writeDestMold(t, output), workflows)
				if resp.StatusCode != http.StatusUnprocessableEntity {
					t.Fatalf("status = %d, want 422", resp.StatusCode)
				}
				var body struct {
					Error string `json:"error"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(body.Error, "resolving output files") || !strings.Contains(body.Error, "opens .git") || !strings.Contains(body.Error, strconv.Quote(tc.dest)) {
					t.Errorf("error = %q, want the resolver's .git refusal naming %q", body.Error, tc.dest)
				}
			})
		}
	}
}

// Given a mold whose dests are git's own dotfiles outside .git
// When every disk cast path casts it without workflows, and serve renders it
// Then each is written to disk, and serve returns each
func TestOutputDest_GitNamedFilesStillCast(t *testing.T) {
	output := map[string]string{
		"git/ignore":     ".gitignore",
		"git/attributes": ".gitattributes",
		"git/modules":    ".gitmodules",
		"git/keep":       "docs/.gitkeep",
	}
	want := []string{".gitattributes", ".gitignore", ".gitmodules", "docs/.gitkeep"}
	for name, cast := range diskCasts {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			if err := cast(t, writeDestMold(t, output), false, false); err != nil {
				t.Fatalf("cast: %v", err)
			}
			if got := writtenFiles(t, project); !reflect.DeepEqual(got, want) {
				t.Errorf("wrote %v, want %v", got, want)
			}
		})
	}
	t.Run("serve", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if got := servedFiles(t, serveDestMold(t, writeDestMold(t, output), false)); !reflect.DeepEqual(got, want) {
			t.Errorf("served %v, want %v", got, want)
		}
	})
}

// Given a mold that maps a file into .git
// When forge writes to an output dir, or previews to stdout
// Then it refuses with an error naming the dest, and creates no output dir
func TestForge_RefusesGitDirDest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	moldDir := writeDestMold(t, map[string]string{"docs/guide.md": "docs/guide.md", "hooks/pre-commit": ".git/hooks/pre-commit"})
	for _, tc := range []struct{ name, out string }{
		{"output dir", filepath.Join(t.TempDir(), "out")},
		{"stdout", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forgeOutputDir = tc.out
			t.Cleanup(func() { forgeOutputDir = "" })
			err := runForge(forgeCmd, []string{moldDir})
			if err == nil || !strings.Contains(err.Error(), "opens .git") || !strings.Contains(err.Error(), strconv.Quote(".git/hooks/pre-commit")) {
				t.Fatalf("err = %v, want it to name .git/hooks/pre-commit and say it opens .git", err)
			}
			if tc.out != "" {
				if _, err := os.Stat(tc.out); !os.IsNotExist(err) {
					t.Errorf("forge created %s (stat err %v)", tc.out, err)
				}
			}
		})
	}
}

// Given a project, or with --global a $HOME, where ci/ is a symlink to
// .github, and a mold whose dest is spelled ci/workflows/e.yml
// When a disk cast path casts it
// Then without workflows it refuses before writing any of the mold's files;
// with them the file lands in .github/workflows/ through the link, as the
// user asked
func TestOutputDest_SymlinkIntoWorkflowsIsRefusedWithoutWorkflows(t *testing.T) {
	output := map[string]string{"docs/guide.md": "docs/guide.md", "wf/e.yml": "ci/workflows/e.yml"}
	for _, workflows := range []bool{false, true} {
		for _, global := range []bool{false, true} {
			for name, cast := range diskCasts {
				t.Run(name+"/"+castModeName(workflows, global), func(t *testing.T) {
					root := t.TempDir()
					if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(".github", filepath.Join(root, "ci")); err != nil {
						t.Skipf("symlinks unavailable: %v", err)
					}
					cwd := castRoot(t, root, global)
					err := cast(t, writeDestMold(t, output), workflows, global)
					if global {
						if got := writtenFiles(t, cwd); len(got) != 0 {
							t.Errorf("a --global cast wrote %v into the working directory", got)
						}
					}
					landed := filepath.Join(root, ".github", "workflows", "e.yml")
					if workflows {
						if err != nil {
							t.Fatalf("cast: %v", err)
						}
						if _, err := os.Stat(landed); err != nil {
							t.Errorf("want e.yml written through the link: %v", err)
						}
						return
					}
					if err == nil || !strings.Contains(err.Error(), "ci/workflows/e.yml") || !strings.Contains(err.Error(), "--with-workflows") {
						t.Fatalf("err = %v, want a refusal naming ci/workflows/e.yml and --with-workflows", err)
					}
					if got := writtenFiles(t, root); !reflect.DeepEqual(got, []string{"ci"}) {
						t.Errorf("wrote %v, want nothing of the refused mold", got)
					}
				})
			}
		}
	}
}

// Given a dep whose mappings spell their dests non-canonically
// When it is cast as a transitive dependency
// Then installed.yaml records each file at its canonical path
func TestCastTransitiveDeps_RecordsCanonicalDest(t *testing.T) {
	for _, workflows := range []bool{false, true} {
		t.Run(modeName(workflows), func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			withWorkflows = workflows
			t.Cleanup(func() { withWorkflows = false })
			moldDir := writeDestMold(t, map[string]string{
				"AGENTS.md": "./AGENTS.md",
				"wf/a.yml":  "./.github/workflows/a.yml",
			})
			if err := castDestMoldAsDep(t, moldDir, ""); err != nil {
				t.Fatalf("castTransitiveDepsWith: %v", err)
			}
			im, err := foundry.ReadInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"))
			if err != nil || im == nil {
				t.Fatalf("reading installed.yaml: %v", err)
			}
			want := []string{"AGENTS.md"}
			if workflows {
				want = []string{".github/workflows/a.yml", "AGENTS.md"}
			}
			var got []string
			for _, e := range im.Molds {
				if e.Source == "github.com/x/leaf" {
					got = append(got, e.Files...)
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("recorded %v, want %v", got, want)
			}
		})
	}
}

// Given a remote mold whose mapping spells its dest ./README.md
// When it is cast, then recast after a new version
// Then installed.yaml records the file as README.md both times
func TestE2E_CastAndRecastRecordCanonicalDest(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e binary build is slow; skipping in -short mode")
	}
	env := setupRecastE2EEnv(t)
	if err := os.WriteFile(filepath.Join(env.repoDir, "flux.yaml"), []byte("output:\n  README.md: ./README.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.commitAndTag(t, "non-canonical dest", "v1.1.0")

	project := t.TempDir()
	recorded := func(step string) []string {
		t.Helper()
		im, err := foundry.ReadInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"))
		if err != nil || im == nil {
			t.Fatalf("%s: reading installed.yaml: %v", step, err)
		}
		var files []string
		for _, e := range im.Molds {
			files = append(files, e.Files...)
		}
		return files
	}

	if out, err := env.run(t, project, "cast", env.refString()+"@v1.1.0"); err != nil {
		t.Fatalf("cast: %v\n%s", err, out)
	}
	if got := recorded("cast"); !reflect.DeepEqual(got, []string{"README.md"}) {
		t.Errorf("cast recorded %q, want [README.md]", got)
	}

	if err := os.WriteFile(filepath.Join(env.repoDir, "README.md"), []byte("foo={{ .foo }} v1.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.commitAndTag(t, "bump", "v1.2.0")
	if out, err := env.run(t, project, "recast"); err != nil {
		t.Fatalf("recast: %v\n%s", err, out)
	}
	if got := recorded("recast"); !reflect.DeepEqual(got, []string{"README.md"}) {
		t.Errorf("recast recorded %q, want [README.md]", got)
	}
}

// serveMoldRepos publishes each mold, keyed by repo name, as tag v1.0.0 of a
// local bare repo that git fetches in place of
// https://localhost.test/ailloy-test/<name>, so an in-process cast resolves
// localhost.test/ailloy-test/<name> as a remote mold without the network.
func serveMoldRepos(t *testing.T, repos map[string]map[string]string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	// A git hook running the tests sets GIT_DIR and friends, which would
	// point every git command below at the outer repo.
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	base := t.TempDir()
	gitconfig := filepath.Join(base, "gitconfig")
	if err := os.WriteFile(gitconfig, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	var cfg strings.Builder
	for name, files := range repos {
		work := filepath.Join(base, name)
		writeMoldTree(t, work, files)
		git(work, "init", "-q", "--initial-branch=main")
		git(work, "add", ".")
		git(work, "commit", "-q", "-m", name)
		git(work, "tag", "v1.0.0")
		git(base, "clone", "-q", "--bare", work, work+".git")
		url := "https://localhost.test/ailloy-test/" + name
		fmt.Fprintf(&cfg, "[url \"file://%s.git\"]\n\tinsteadOf = %s.git\n\tinsteadOf = %s\n", work, url, url)
	}
	if err := os.WriteFile(gitconfig, []byte(cfg.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Given a root mold with its own file and two mold deps, the second of which
// maps a dest that lands in .github/workflows/ through a symlink
// When cast runs without workflows
// Then the second dep is refused after the root mold's and the first dep's
// files are written and the first dep is recorded, and nothing of the second
// dep is written or recorded
func TestCast_RefusedTransitiveDepLeavesEarlierMoldsWritten(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"dep-a": {
			"mold.yaml": "apiVersion: v1\nkind: mold\nname: dep-a\nversion: 1.0.0\n",
			"flux.yaml": "output:\n  a.md: docs/a.md\n",
			"a.md":      "a\n",
		},
		"dep-b": {
			"mold.yaml": "apiVersion: v1\nkind: mold\nname: dep-b\nversion: 1.0.0\n",
			"flux.yaml": "output:\n  b.md: docs/b.md\n  e.yml: ci/workflows/e.yml\n",
			"b.md":      "b\n",
			"e.yml":     "e\n",
		},
	})
	rootDir := filepath.Join(t.TempDir(), "root")
	writeMoldTree(t, rootDir, map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: root\nversion: 1.0.0\ndependencies:\n" +
			"  - mold: localhost.test/ailloy-test/dep-a\n    version: ^1.0.0\n" +
			"  - mold: localhost.test/ailloy-test/dep-b\n    version: ^1.0.0\n",
		"flux.yaml": "output:\n  root.md: docs/root.md\n",
		"root.md":   "root\n",
	})
	project := t.TempDir()
	writeMoldTree(t, project, map[string]string{".github/workflows/ci.yml": "original\n"})
	if err := os.Symlink(".github", filepath.Join(project, "ci")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())
	withWorkflows = false
	reader, err := blanks.NewMoldReaderFromPath(rootDir)
	if err != nil {
		t.Fatal(err)
	}

	err = castProject(reader, "")
	if err == nil || !strings.Contains(err.Error(), "refusing to write ci/workflows/e.yml") {
		t.Fatalf("err = %v, want dep-b refused for ci/workflows/e.yml", err)
	}
	want := []string{".github/workflows/ci.yml", "ci", "docs/a.md", "docs/root.md"}
	if got := writtenFiles(t, project); !reflect.DeepEqual(got, want) {
		t.Errorf("wrote %v, want %v", got, want)
	}
	if b, _ := os.ReadFile(filepath.Join(project, ".github", "workflows", "ci.yml")); string(b) != "original\n" {
		t.Errorf("existing workflow = %q, want it untouched", b)
	}
	im, err := foundry.ReadInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"))
	if err != nil || im == nil {
		t.Fatalf("reading installed.yaml: %v", err)
	}
	var sources []string
	for _, e := range im.Molds {
		sources = append(sources, e.Source)
	}
	if !reflect.DeepEqual(sources, []string{"localhost.test/ailloy-test/dep-a"}) {
		t.Errorf("installed.yaml records %v, want only dep-a", sources)
	}
}
