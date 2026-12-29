package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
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

// diskCasts are the cast paths that write into the working directory:
// cast, CastMold (recast and the foundries TUI) and a transitive mold dep.
var diskCasts = map[string]func(t *testing.T, moldDir string, workflows bool) error{
	"cast": func(t *testing.T, moldDir string, workflows bool) error {
		withWorkflows = workflows
		t.Cleanup(func() { withWorkflows = false })
		reader, err := blanks.NewMoldReaderFromPath(moldDir)
		if err != nil {
			t.Fatal(err)
		}
		return castProject(reader, "")
	},
	"CastMold": func(t *testing.T, moldDir string, workflows bool) error {
		_, err := CastMold(t.Context(), moldDir, CastOptions{WithWorkflows: workflows})
		return err
	},
	"transitive": func(t *testing.T, moldDir string, workflows bool) error {
		withWorkflows = workflows
		t.Cleanup(func() { withWorkflows = false })
		return castDestMoldAsDep(t, moldDir)
	},
}

func castDestMoldAsDep(t *testing.T, moldDir string) error {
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
	return castTransitiveDepsWith(fetcher, rootResult, root, map[string]any{}, "")
}

func serveDestMold(t *testing.T, moldDir string, workflows bool) *http.Response {
	t.Helper()
	return postServeCast(t, `{"mold":`+strconv.Quote(moldDir)+`,"with_workflows":`+strconv.FormatBool(workflows)+`}`)
}

func modeName(workflows bool) string {
	return "with_workflows=" + strconv.FormatBool(workflows)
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
				if err := cast(t, writeDestMold(t, output), workflows); err != nil {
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
// When every cast path and serve render it, with or without workflows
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
			for name, cast := range diskCasts {
				t.Run(tc.name+"/"+name+"/"+modeName(workflows), func(t *testing.T) {
					parent := t.TempDir()
					project := filepath.Join(parent, "project")
					writeMoldTree(t, project, map[string]string{".github/workflows/ci.yml": "original\n"})
					t.Chdir(project)
					t.Setenv("HOME", t.TempDir())
					err := cast(t, writeDestMold(t, output), workflows)
					if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), strconv.Quote(tc.dest)) {
						t.Fatalf("err = %v, want it to name %q and say %q", err, tc.dest, tc.wantErr)
					}
					if got := writtenFiles(t, project); !reflect.DeepEqual(got, []string{".github/workflows/ci.yml"}) {
						t.Errorf("wrote %v, want only the existing workflow", got)
					}
					if b, _ := os.ReadFile(filepath.Join(project, ".github", "workflows", "ci.yml")); string(b) != "original\n" {
						t.Errorf("existing workflow = %q, want it untouched", b)
					}
					for _, p := range []string{filepath.Join(parent, "escape.yml"), outside} {
						if _, err := os.Stat(p); err == nil {
							t.Errorf("wrote %s outside the project", p)
						}
					}
				})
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

// Given a project where ci/ is a symlink to .github, and a mold whose dest
// is spelled ci/workflows/e.yml
// When a disk cast path casts it
// Then without workflows it refuses before writing; with them the file lands
// in .github/workflows/ through the link, as the user asked
func TestOutputDest_SymlinkIntoWorkflowsIsRefusedWithoutWorkflows(t *testing.T) {
	output := map[string]string{"docs/guide.md": "docs/guide.md", "wf/e.yml": "ci/workflows/e.yml"}
	for _, workflows := range []bool{false, true} {
		for name, cast := range diskCasts {
			t.Run(name+"/"+modeName(workflows), func(t *testing.T) {
				project := t.TempDir()
				if err := os.MkdirAll(filepath.Join(project, ".github", "workflows"), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(".github", filepath.Join(project, "ci")); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
				t.Chdir(project)
				t.Setenv("HOME", t.TempDir())
				err := cast(t, writeDestMold(t, output), workflows)
				landed := filepath.Join(project, ".github", "workflows", "e.yml")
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
				if _, err := os.Stat(landed); err == nil {
					t.Error("e.yml was written into .github/workflows/")
				}
			})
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
			if err := castDestMoldAsDep(t, moldDir); err != nil {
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
