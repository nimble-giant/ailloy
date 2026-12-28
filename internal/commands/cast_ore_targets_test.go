package commands

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/internal/server"
	"github.com/nimble-giant/ailloy/pkg/blanks"
)

// writeTargetsOreMold writes a consumer mold whose only content comes from a
// local ore that maps blanks/agents with `targets: agents`, and returns the
// mold's directory.
func writeTargetsOreMold(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	oreDir := filepath.Join(root, "ore")
	moldDir := filepath.Join(root, "mold")
	files := map[string]string{
		filepath.Join(oreDir, "ore.yaml"):                        "apiVersion: v1\nkind: ore\nname: fanout\nversion: 1.0.0\n",
		filepath.Join(oreDir, "flux.schema.yaml"):                "- name: enabled\n  type: bool\n",
		filepath.Join(oreDir, "flux.yaml"):                       "enabled: true\noutput:\n  blanks/agents:\n    targets: agents\n",
		filepath.Join(oreDir, "blanks", "agents", "reviewer.md"): "agent for {{ .agent.current_target }}\n",
		filepath.Join(moldDir, "mold.yaml"):                      "apiVersion: v1\nkind: mold\nname: fanout-consumer\nversion: 0.1.0\ndependencies:\n  - ore: " + oreDir + "\n    version: 1.0.0\n",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return moldDir
}

// writtenFiles lists every file under dir except ailloy's own .ailloy/ state.
func writtenFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == ".ailloy" {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// Given a mold whose ore maps blanks/agents with `targets: agents`
// When `ailloy cast` runs with --set agent.targets=[codex]
// Then the only file the ore writes is codex's agent
func TestCastProject_OreTargetsHonorRequestedHarnesses(t *testing.T) {
	moldDir := writeTargetsOreMold(t)
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())
	castSetFlags = []string{"agent.targets=[codex]"}
	t.Cleanup(func() { castSetFlags = nil })

	reader, err := blanks.NewMoldReaderFromPath(moldDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := castProject(reader, ""); err != nil {
		t.Fatalf("castProject: %v", err)
	}

	if got, want := writtenFiles(t, projectDir), []string{".codex/agents/reviewer.toml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cast wrote %v, want %v", got, want)
	}
}

// Given the same mold
// When `ailloy forge --output <dir>` runs with --set agent.targets=[codex]
// Then the preview holds only codex's agent from the ore
func TestForge_OreTargetsHonorRequestedHarnesses(t *testing.T) {
	moldDir := writeTargetsOreMold(t)
	outDir := t.TempDir()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	forgeSetValues = []string{"agent.targets=[codex]"}
	forgeOutputDir = outDir
	t.Cleanup(func() {
		forgeSetValues = nil
		forgeOutputDir = ""
	})

	if err := runForge(forgeCmd, []string{moldDir}); err != nil {
		t.Fatalf("runForge: %v", err)
	}

	if got, want := writtenFiles(t, outDir), []string{".codex/agents/reviewer.toml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("forge wrote %v, want %v", got, want)
	}
}

// Given the same mold
// When it is cast through CastMold, the core of `ailloy recast` and the TUI
// Then the ore's files are written for the requested harnesses, or for the
// default harness when none are requested, exactly as CLI cast writes them
func TestCastMold_OreTargetsHonorRequestedHarnesses(t *testing.T) {
	cases := map[string]struct {
		set  []string
		want []string
	}{
		"agent.targets=[codex]": {set: []string{"agent.targets=[codex]"}, want: []string{".codex/agents/reviewer.toml"}},
		"no agent.targets":      {want: []string{".claude/agents/reviewer.md"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			moldDir := writeTargetsOreMold(t)
			projectDir := t.TempDir()
			t.Chdir(projectDir)
			t.Setenv("HOME", t.TempDir())

			if _, err := CastMold(t.Context(), moldDir, CastOptions{SetOverrides: tc.set}); err != nil {
				t.Fatalf("CastMold: %v", err)
			}

			if got := writtenFiles(t, projectDir); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("CastMold wrote %v, want %v", got, tc.want)
			}
		})
	}
}

// postServeCast sends body to a serve handler that accepts local molds and
// returns the response, closed when the test ends.
func postServeCast(t *testing.T, body string) *http.Response {
	t.Helper()
	h, err := server.New(server.Config{
		Renderer: &serveRenderer{allowLocal: true, logger: log.New(io.Discard, "", 0)},
		Tokens:   []string{"tok"},
		Logger:   log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/cast", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// servedFiles checks that a serve response is 200 and returns the sorted
// names in its tar.gz body.
func servedFiles(t *testing.T, resp *http.Response) []string {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d: %s", resp.StatusCode, b)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var got []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, hdr.Name)
	}
	sort.Strings(got)
	return got
}

// Given the same mold
// When `ailloy serve` renders it for a request with targets: [codex]
// Then the response holds only codex's agent from the ore
func TestServe_OreTargetsHonorRequestTargets(t *testing.T) {
	moldDir := writeTargetsOreMold(t)
	t.Setenv("HOME", t.TempDir())

	resp := postServeCast(t, `{"mold":"`+moldDir+`","targets":["codex"]}`)
	if got, want := servedFiles(t, resp), []string{".codex/agents/reviewer.toml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("serve returned %v, want %v", got, want)
	}
}

// Given the same mold
// When `ailloy serve` renders it for a request naming an unknown target
// Then the request fails with 422 and an error naming the ore and the target
func TestServe_OreTargetsUnknownTargetIs422(t *testing.T) {
	moldDir := writeTargetsOreMold(t)
	t.Setenv("HOME", t.TempDir())

	resp := postServeCast(t, `{"mold":"`+moldDir+`","targets":["nope"]}`)
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", resp.StatusCode, raw)
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decoding %s: %v", raw, err)
	}
	for _, want := range []string{"resolving output files", `ore "fanout" output:`, `unknown agent target "nope"`} {
		if !strings.Contains(body.Error, want) {
			t.Errorf("error = %q, want it to contain %q", body.Error, want)
		}
	}
}

// gatedOreFlux selects Copilot plus a "ci" harness that puts commands under
// .github/workflows. The registry it sets replaces the built-in one, so it
// restates Copilot's built-in agents surface.
const gatedOreFlux = `agent:
  targets: [copilot, ci]
ore:
  agent_targets:
    harnesses:
      copilot:
        agents: {dest: .github/agents, ext: .agent.md}
      ci:
        commands: .github/workflows
`

// gatedOreFiles is an ore that maps blanks/agents and blanks/commands with
// `targets:`; under gatedOreFlux they land in .github/agents and
// .github/workflows.
var gatedOreFiles = map[string]string{
	"ore.yaml":                   "apiVersion: v1\nkind: ore\nname: fanout\nversion: 1.0.0\n",
	"flux.schema.yaml":           "- name: enabled\n  type: bool\n",
	"flux.yaml":                  "enabled: true\noutput:\n  blanks/agents:\n    targets: agents\n  blanks/commands:\n    targets: commands\n",
	"blanks/agents/reviewer.md":  "agent for {{ .agent.current_target }}\n",
	"blanks/commands/deploy.yml": "name: deploy\n",
}

// writeGatedOreMold writes a consumer mold with gatedOreFlux whose only
// content comes from a local gatedOreFiles ore, and returns its directory.
func writeGatedOreMold(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	oreDir := filepath.Join(root, "ore")
	writeMoldTree(t, oreDir, gatedOreFiles)
	moldDir := filepath.Join(root, "mold")
	writeMoldTree(t, moldDir, map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: gated-consumer\nversion: 0.1.0\ndependencies:\n  - ore: " + oreDir + "\n    version: 1.0.0\n",
		"flux.yaml": gatedOreFlux,
	})
	return moldDir
}

// Given a mold whose ore maps agents and commands with `targets:`, for
// Copilot and a harness the mold adds with commands under .github/workflows
// When cast, CastMold and serve render it
// Then without workflows enabled only the ore's Copilot agent is written, as
// for the mold's own `targets:` files; with them enabled its workflow is too
func TestOreTargets_FollowWorkflowGateOnEveryCastPath(t *testing.T) {
	agent, workflow := ".github/agents/reviewer.agent.md", ".github/workflows/deploy.yml"
	renders := map[string]func(t *testing.T, moldDir string, workflows bool) []string{
		"cast": func(t *testing.T, moldDir string, workflows bool) []string {
			projectDir := t.TempDir()
			t.Chdir(projectDir)
			withWorkflows = workflows
			t.Cleanup(func() { withWorkflows = false })
			reader, err := blanks.NewMoldReaderFromPath(moldDir)
			if err != nil {
				t.Fatal(err)
			}
			if err := castProject(reader, ""); err != nil {
				t.Fatalf("castProject: %v", err)
			}
			return writtenFiles(t, projectDir)
		},
		"CastMold": func(t *testing.T, moldDir string, workflows bool) []string {
			projectDir := t.TempDir()
			t.Chdir(projectDir)
			if _, err := CastMold(t.Context(), moldDir, CastOptions{WithWorkflows: workflows}); err != nil {
				t.Fatalf("CastMold: %v", err)
			}
			return writtenFiles(t, projectDir)
		},
		"serve": func(t *testing.T, moldDir string, workflows bool) []string {
			body := `{"mold":"` + moldDir + `"}`
			if workflows {
				body = `{"mold":"` + moldDir + `","with_workflows":true}`
			}
			return servedFiles(t, postServeCast(t, body))
		},
	}
	for name, render := range renders {
		for _, workflows := range []bool{false, true} {
			t.Run(name+"/with_workflows="+strconv.FormatBool(workflows), func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				want := []string{agent}
				if workflows {
					want = []string{agent, workflow}
				}
				if got := render(t, writeGatedOreMold(t), workflows); !reflect.DeepEqual(got, want) {
					t.Errorf("wrote %v, want %v", got, want)
				}
			})
		}
	}
}
