package commands

import (
	"archive/tar"
	"compress/gzip"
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

// Given the same mold
// When `ailloy serve` renders it for a request with targets: [codex]
// Then the response holds only codex's agent from the ore
func TestServe_OreTargetsHonorRequestTargets(t *testing.T) {
	moldDir := writeTargetsOreMold(t)
	t.Setenv("HOME", t.TempDir())
	h, err := server.New(server.Config{
		Renderer: &serveRenderer{allowLocal: true, logger: log.New(io.Discard, "", 0)},
		Tokens:   []string{"tok"},
		Logger:   log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(h)
	defer ts.Close()

	body := `{"mold":"` + moldDir + `","targets":["codex"]}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/cast", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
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

	if want := []string{".codex/agents/reviewer.toml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("serve returned %v, want %v", got, want)
	}
}
