package commands

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nimble-giant/ailloy/pkg/blanks"
	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

// TestCastMold_TargetsFanOut is the acceptance test for agent-target
// fan-out:
//
//	Given a mold whose flux maps agents/ and AGENTS.md with `targets:`
//	  and an ingot that branches on agent.format
//	When it is cast with agent.targets=[claude,codex,opencode]
//	Then each harness gets its native layout from the built-in registry,
//	  Codex agents are written as .toml with TOML content,
//	  and AGENTS.md (shared by Codex and OpenCode) is written once.
func TestCastMold_TargetsFanOut(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	moldDir := filepath.Join(projectDir, "mold")
	files := map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: fanout\nversion: 0.1.0\n",
		"flux.yaml": `output:
  agents:
    targets: agents
  INSTRUCTIONS.md:
    targets: instructions
`,
		"ingots/agent-header.md": `{{- if eq .agent.format "codex-toml" -}}
name = "reviewer"
description = "Reviews code"
developer_instructions = """
{{- else -}}
---
name: reviewer
description: Reviews code
---
{{- end }}`,
		"agents/reviewer.md": `{{ ingot "agent-header" }}
Review the diff for {{ .agent.current_target }}.
{{ if eq .agent.format "codex-toml" }}"""{{ end }}
`,
		"INSTRUCTIONS.md": "# Instructions for {{ .agent.current_targets }}\n",
	}
	for name, body := range files {
		p := filepath.Join(moldDir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := CastMold(t.Context(), moldDir, CastOptions{
		SetOverrides: []string{"agent.targets=[claude,codex,opencode]"},
	}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}

	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(projectDir, rel))
		if err != nil {
			t.Fatalf("expected %s: %v", rel, err)
		}
		return string(b)
	}

	if got := read(".claude/agents/reviewer.md"); !strings.HasPrefix(got, "---\nname: reviewer") {
		t.Errorf("claude agent not YAML frontmatter:\n%s", got)
	}
	if got := read(".codex/agents/reviewer.toml"); !strings.HasPrefix(got, `name = "reviewer"`) || !strings.Contains(got, "for codex") {
		t.Errorf("codex agent not TOML:\n%s", got)
	}
	if got := read(".opencode/agents/reviewer.md"); !strings.Contains(got, "for opencode") {
		t.Errorf("opencode agent wrong:\n%s", got)
	}
	if got := read("CLAUDE.md"); !strings.Contains(got, "[claude]") {
		t.Errorf("CLAUDE.md = %q", got)
	}
	if got := read("AGENTS.md"); !strings.Contains(got, "[codex opencode]") {
		t.Errorf("AGENTS.md should be shared by codex and opencode, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(projectDir, "INSTRUCTIONS.md")); err == nil {
		t.Error("INSTRUCTIONS.md source must not be installed at its identity path")
	}
}

// writeMoldTree writes files, keyed by slash-separated path, under dir.
func writeMoldTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func fileExistsIn(root string) func(rel string) bool {
	return func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil
	}
}

// treeFiles lists the files under root as slash-separated paths, skipping
// ailloy's own .ailloy/ state.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".ailloy" {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// copilotMold sends agents/ and INSTRUCTIONS.md to Copilot, whose native
// paths are under .github/, next to an ordinary .github/workflows mapping.
var copilotMold = map[string]string{
	"mold.yaml": "apiVersion: v1\nkind: mold\nname: copilot-demo\nversion: 0.1.0\n",
	"flux.yaml": `agent:
  targets: [copilot]
output:
  agents:
    targets: agents
  INSTRUCTIONS.md:
    targets: instructions
  workflows: .github/workflows
`,
	"agents/reviewer.md": "Review for {{ .agent.current_target }}.\n",
	"INSTRUCTIONS.md":    "# Instructions\n",
	"workflows/ci.yml":   "name: ci\n",
}

// assertCopilotWithoutWorkflows checks a copilotMold render made without
// workflows enabled: Copilot's harness files are there, the workflow is not.
func assertCopilotWithoutWorkflows(t *testing.T, exists func(rel string) bool) {
	t.Helper()
	for _, rel := range []string{".github/agents/reviewer.agent.md", ".github/copilot-instructions.md"} {
		if !exists(rel) {
			t.Errorf("%s missing without workflows enabled", rel)
		}
	}
	if exists(".github/workflows/ci.yml") {
		t.Error(".github/workflows/ci.yml written without workflows enabled")
	}
}

// Copilot reads its agents and instructions from .github/. Those are agent
// files the user picked with agent.targets, not workflows, so they install
// without --with-workflows while the mold's workflows are still held back.
func TestCastMold_CopilotTargetsPassWorkflowGate(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, copilotMold)

	if _, err := CastMold(t.Context(), moldDir, CastOptions{}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}
	assertCopilotWithoutWorkflows(t, fileExistsIn(projectDir))
}

func TestCastProject_CopilotTargetsPassWorkflowGate(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, copilotMold)
	reader, err := blanks.NewMoldReaderFromPath(moldDir)
	if err != nil {
		t.Fatal(err)
	}
	withWorkflows = false

	if err := castProject(reader, ""); err != nil {
		t.Fatalf("castProject: %v", err)
	}
	assertCopilotWithoutWorkflows(t, fileExistsIn(projectDir))
}

func TestCastTransitiveDeps_CopilotTargetsPassWorkflowGate(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())
	withWorkflows = false

	leafFS := fstest.MapFS{}
	for name, body := range copilotMold {
		leafFS[name] = &fstest.MapFile{Data: []byte(body)}
	}
	fetcher := newFakeDepFetcher()
	fetcher.addMold("github.com/x/leaf", "1.0.0", &moldFixture{
		mold: &mold.Mold{APIVersion: "v1", Kind: "mold", Name: "copilot-demo", Version: "1.0.0"},
		fs:   leafFS,
	})
	root := &mold.Mold{
		APIVersion: "v1", Kind: "mold", Name: "root", Version: "1.0.0",
		Dependencies: []mold.Dependency{{Mold: "github.com/x/leaf", Version: "^1.0.0"}},
	}
	rootRef, err := foundry.ParseReference("github.com/x/root@1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	rootResult := &foundry.ResolveResult{Ref: rootRef, Resolved: foundry.ResolvedVersion{Tag: "v1.0.0", Commit: "sha-root"}}

	if err := castTransitiveDepsWith(fetcher, rootResult, root, map[string]any{}, ""); err != nil {
		t.Fatalf("castTransitiveDepsWith: %v", err)
	}
	assertCopilotWithoutWorkflows(t, fileExistsIn(projectDir))
}

// forge has no workflow gate, so its preview is what cast --with-workflows
// writes.
func TestForgeAndCast_AgreeOnCopilotTargets(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, copilotMold)

	forgeDir := t.TempDir()
	t.Chdir(t.TempDir())
	forgeOutputDir = forgeDir
	t.Cleanup(func() { forgeOutputDir = "" })
	if err := runForge(forgeCmd, []string{moldDir}); err != nil {
		t.Fatalf("runForge: %v", err)
	}

	castDir := t.TempDir()
	t.Chdir(castDir)
	if _, err := CastMold(t.Context(), moldDir, CastOptions{WithWorkflows: true}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}

	if forged, cast := treeFiles(t, forgeDir), treeFiles(t, castDir); !reflect.DeepEqual(forged, cast) {
		t.Errorf("forge previews %v, cast --with-workflows wrote %v", forged, cast)
	}
}
