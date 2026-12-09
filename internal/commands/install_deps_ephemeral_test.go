package commands

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/mold"
)

func TestEphemeralOreResolver_ExposesOreOutputAndFS(t *testing.T) {
	tmp := t.TempDir()
	oreDir := filepath.Join(tmp, "ore")
	if err := os.MkdirAll(filepath.Join(oreDir, "blanks"), 0750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	files := map[string]string{
		filepath.Join(oreDir, "ore.yaml"):         "apiVersion: v1\nkind: ore\nname: at\nversion: 0.1.0\n",
		filepath.Join(oreDir, "flux.schema.yaml"): "- name: enabled\n  type: bool\n  default: \"false\"\n",
		filepath.Join(oreDir, "flux.yaml"):        "enabled: false\noutput:\n  blanks/AGENTS.md: AGENTS.md\n",
		filepath.Join(oreDir, "blanks/AGENTS.md"): "# at agents\n",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	moldDir := filepath.Join(tmp, "consumer")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatalf("mkdir mold: %v", err)
	}
	moldYAML := "apiVersion: v1\nkind: Mold\nname: c\nversion: 0.1.0\ndependencies:\n  - ore: " + oreDir + "\n    version: 0.1.0\n"
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), []byte(moldYAML), 0644); err != nil {
		t.Fatalf("write mold.yaml: %v", err)
	}

	manifest, err := mold.LoadMold(filepath.Join(moldDir, "mold.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	r, err := ResolveDepsEphemeral(manifest, true)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	sources := r.OreSources()
	if len(sources) != 1 {
		t.Fatalf("expected 1 ore source, got %d", len(sources))
	}
	s := sources[0]
	if s.Namespace != "at" {
		t.Errorf("namespace = %q, want %q", s.Namespace, "at")
	}
	if s.FS == nil {
		t.Fatal("FS is nil")
	}
	if _, ok := s.Output["blanks/AGENTS.md"]; !ok {
		t.Errorf("Output missing blanks/AGENTS.md: %+v", s.Output)
	}
}

func TestEphemeralOreResolver_BackwardCompat_NoOutputBlock(t *testing.T) {
	tmp := t.TempDir()
	oreDir := filepath.Join(tmp, "ore")
	if err := os.MkdirAll(oreDir, 0750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	files := map[string]string{
		filepath.Join(oreDir, "ore.yaml"):         "apiVersion: v1\nkind: ore\nname: legacy\nversion: 0.1.0\n",
		filepath.Join(oreDir, "flux.schema.yaml"): "- name: enabled\n  type: bool\n  default: \"false\"\n",
		filepath.Join(oreDir, "flux.yaml"):        "enabled: false\n",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	moldDir := filepath.Join(tmp, "consumer")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatalf("mkdir mold: %v", err)
	}
	moldYAML := "apiVersion: v1\nkind: Mold\nname: c\nversion: 0.1.0\ndependencies:\n  - ore: " + oreDir + "\n    version: 0.1.0\n"
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), []byte(moldYAML), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	manifest, err := mold.LoadMold(filepath.Join(moldDir, "mold.yaml"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	r, err := ResolveDepsEphemeral(manifest, true)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	sources := r.OreSources()
	if len(sources) != 1 {
		t.Fatalf("expected 1 ore source, got %d", len(sources))
	}
	if sources[0].Output != nil {
		t.Errorf("legacy ore should have nil Output, got %+v", sources[0].Output)
	}
	// Schema overlay should still work — Defaults should not contain
	// 'output' under ore.legacy.
	defaults := r.Defaults()
	if ore, ok := defaults["ore"].(map[string]any); ok {
		if leg, ok := ore["legacy"].(map[string]any); ok {
			if _, hasOutput := leg["output"]; hasOutput {
				t.Errorf("output key leaked into namespaced defaults: %+v", leg)
			}
		}
	}
}

// A multi-package ingot repo (ingots/<name>/ingot.yaml, no root manifest) is
// valid for cast's installer, so ephemeral resolution must accept it too and
// expose every package.
func TestResolveDepsEphemeral_MultiPackageIngotDep(t *testing.T) {
	multi := t.TempDir()
	writeMultiIngotFixture(t, multi, "alpha", "beta")
	m := &mold.Mold{Dependencies: []mold.Dependency{{Ingot: multi, Version: "1.0.0"}}}

	r, err := ResolveDepsEphemeral(m, true)
	if err != nil {
		t.Fatalf("ResolveDepsEphemeral: %v", err)
	}
	var names []string
	for _, in := range r.IngotSources() {
		names = append(names, in.Name)
		if _, err := fs.Stat(in.FS, "ingot.yaml"); err != nil {
			t.Fatalf("ingot %s FS not rooted at its package: %v", in.Name, err)
		}
	}
	if strings.Join(names, ",") != "alpha,beta" {
		t.Fatalf("ingot sources = %v", names)
	}
}

// An unparseable ingot manifest must fail ephemeral resolution rather than
// reach {{ingot}} rendering as a valid source.
func TestResolveDepsEphemeral_RejectsUnparseableIngotManifest(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
		dir      string
	}{
		{"root", "apiVersion: v1\nkind: ingot\nname: [unclosed\n  :::\n", "."},
		{"multi-package", "kind: ingot\nname: broken\n\tversion: 1.0.0\n", "ingots/broken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			dir := filepath.Join(repo, filepath.FromSlash(tc.dir))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", dir, err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ingot.yaml"), []byte(tc.manifest), 0o644); err != nil {
				t.Fatalf("write ingot.yaml: %v", err)
			}
			m := &mold.Mold{Dependencies: []mold.Dependency{{Ingot: repo, Version: "1.0.0"}}}

			r, err := ResolveDepsEphemeral(m, true)
			if err == nil {
				t.Fatalf("expected error, got %d ingot source(s)", len(r.IngotSources()))
			}
			if !strings.Contains(err.Error(), "parsing ingot manifest") {
				t.Fatalf("parse failure not surfaced: %v", err)
			}
		})
	}
}

// Ingot manifests that omit kind/apiVersion still resolve for the on-disk
// {{ingot}} resolver, so ephemeral resolution must accept them too —
// parseability, not manifest completeness, gates this path.
func TestResolveDepsEphemeral_AcceptsIngotManifestWithoutKind(t *testing.T) {
	repo := t.TempDir()
	manifest := "name: pr-format\nversion: 1.0.0\nfiles: [header.md]\n"
	if err := os.WriteFile(filepath.Join(repo, "ingot.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write ingot.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "header.md"), []byte("# Header\n"), 0o644); err != nil {
		t.Fatalf("write header.md: %v", err)
	}
	m := &mold.Mold{Dependencies: []mold.Dependency{{Ingot: repo, Version: "1.0.0"}}}

	r, err := ResolveDepsEphemeral(m, true)
	if err != nil {
		t.Fatalf("ResolveDepsEphemeral: %v", err)
	}
	srcs := r.IngotSources()
	if len(srcs) != 1 || srcs[0].Name != "pr-format" {
		t.Fatalf("ingot sources = %+v", srcs)
	}
}
