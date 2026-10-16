package commands

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/blanks"
	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/foundry/depgraph"
	"github.com/nimble-giant/ailloy/pkg/mold"
	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

// TestCastMold_CleansEmptyMultiDestDirs reproduces issue #195: when a
// multi-destination output mapping has per-dest `set` context and the
// template renders to empty for one destination, the foundry-TUI install
// path (CastMold) eagerly created the destination dir but never cleaned
// it up after the empty render was skipped. The CLI cast path already
// cleans up via cleanupEmptyDirs (#145); CastMold needs the same.
func TestCastMold_CleansEmptyMultiDestDirs(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	moldDir := filepath.Join(projectDir, "mold")
	if err := os.MkdirAll(filepath.Join(moldDir, "agents"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"),
		[]byte("apiVersion: v1\nkind: Mold\nname: launch\nversion: 0.1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moldDir, "flux.yaml"), []byte(`agent:
  targets:
    - opencode

output:
  agents:
    - dest: .claude/agents
      set:
        agent.current_target: claude
    - dest: .opencode/agents
      set:
        agent.current_target: opencode
`), 0o600); err != nil {
		t.Fatal(err)
	}
	template := `{{- if and (eq .agent.current_target "claude") (has "claude" .agent.targets) -}}
---
name: coding-agent
---
claude body
{{- else if and (eq .agent.current_target "opencode") (has "opencode" .agent.targets) -}}
---
description: opencode
---
opencode body
{{- end -}}`
	if err := os.WriteFile(filepath.Join(moldDir, "agents", "coding-agent.md"), []byte(template), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := CastMold(t.Context(), moldDir, CastOptions{}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}

	if _, err := os.Stat(filepath.Join(projectDir, ".opencode", "agents", "coding-agent.md")); err != nil {
		t.Fatalf("expected .opencode/agents/coding-agent.md to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectDir, ".claude", "agents")); err == nil {
		t.Errorf("regression #195: .claude/agents/ leftover after CastMold (template rendered empty for inactive target)")
	}
}

// TestCastMold_MoldYamlOutputMapping verifies that a top-level output: in
// mold.yaml is honored as a fallback when no flux.yaml exists. Embedded flux
// in mold.yaml has parity with a standalone flux.yaml's output: key.
func TestCastMold_MoldYamlOutputMapping(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	moldDir := filepath.Join(projectDir, "mold")
	if err := os.MkdirAll(filepath.Join(moldDir, "commands"), 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`apiVersion: v1
kind: Mold
name: parity
version: 0.1.0
output:
  commands: .claude/commands
`)
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moldDir, "commands", "hello.md"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := CastMold(t.Context(), moldDir, CastOptions{}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}

	expected := filepath.Join(projectDir, ".claude", "commands", "hello.md")
	if _, err := os.Stat(expected); err != nil {
		t.Fatalf("expected %s to exist (mold.yaml output mapping should be honored): %v", expected, err)
	}
}

// TestCastMold_FluxYamlOverridesMoldYamlOutput verifies that flux.yaml's
// output: still wins over mold.yaml's output: when both are present.
func TestCastMold_FluxYamlOverridesMoldYamlOutput(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	moldDir := filepath.Join(projectDir, "mold")
	if err := os.MkdirAll(filepath.Join(moldDir, "commands"), 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`apiVersion: v1
kind: Mold
name: parity
version: 0.1.0
output:
  commands: .claude/commands
`)
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	flux := []byte("output:\n  commands: .cursor/rules\n")
	if err := os.WriteFile(filepath.Join(moldDir, "flux.yaml"), flux, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moldDir, "commands", "hello.md"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := CastMold(t.Context(), moldDir, CastOptions{}); err != nil {
		t.Fatalf("CastMold: %v", err)
	}

	if _, err := os.Stat(filepath.Join(projectDir, ".cursor", "rules", "hello.md")); err != nil {
		t.Fatalf("expected flux.yaml output (.cursor/rules) to win: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectDir, ".claude", "commands", "hello.md")); err == nil {
		t.Errorf("mold.yaml output should have been overridden by flux.yaml")
	}
}

// TestCastMold_ConcurrentRunsStaySilent guards against the regression where
// CastMold used a process-global `castSilent` toggle plus a global
// log.SetOutput() to suppress per-file "✅ Created" lines. When the foundries
// TUI dispatched multiple casts via tea.Batch, the first goroutine to finish
// flipped the toggle back on while the others were still inside
// copyResolvedFiles — leaking `fmt.Println` output into the Bubble Tea
// alt-screen and producing the "jumbled output" symptom.
//
// The fix plumbs silencing through per-call opts (no globals). This test
// captures stdout while running many CastMolds concurrently and asserts no
// bytes are written.
func TestCastMold_ConcurrentRunsStaySilent(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	// Build several local mold dirs, each with several files, so
	// copyResolvedFiles iterates many times per cast — maximising the
	// chance of catching any concurrent stdout write.
	const moldCount = 4
	const filesPerMold = 6
	moldDirs := make([]string, 0, moldCount)
	for i := 0; i < moldCount; i++ {
		dir := filepath.Join(projectDir, "molds", "m"+string(rune('a'+i)))
		if err := os.MkdirAll(filepath.Join(dir, "blanks"), 0o750); err != nil {
			t.Fatal(err)
		}
		manifest := []byte("apiVersion: v1\nkind: Mold\nname: m" + string(rune('a'+i)) + "\nversion: 0.1.0\n")
		if err := os.WriteFile(filepath.Join(dir, "mold.yaml"), manifest, 0o600); err != nil {
			t.Fatal(err)
		}
		flux := []byte("output:\n  blanks:\n    - dest: out/m" + string(rune('a'+i)) + "\n")
		if err := os.WriteFile(filepath.Join(dir, "flux.yaml"), flux, 0o600); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < filesPerMold; j++ {
			fname := filepath.Join(dir, "blanks", "f"+string(rune('0'+j))+".md")
			if err := os.WriteFile(fname, []byte("hello\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		moldDirs = append(moldDirs, dir)
	}

	// Redirect stdout into a pipe so we can observe anything the cast path
	// leaks. The race-prone scenario this guards against is multiple
	// CastMolds racing on global silencing state.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origStdout := os.Stdout
	os.Stdout = w

	var captured []byte
	captureDone := make(chan struct{})
	go func() {
		captured, _ = io.ReadAll(r)
		close(captureDone)
	}()

	var wg sync.WaitGroup
	errs := make(chan error, moldCount)
	for _, dir := range moldDirs {
		wg.Add(1)
		go func(d string) {
			defer wg.Done()
			if _, err := CastMold(t.Context(), d, CastOptions{}); err != nil {
				errs <- err
			}
		}(dir)
	}
	wg.Wait()
	close(errs)

	os.Stdout = origStdout
	_ = w.Close()
	<-captureDone

	for err := range errs {
		t.Errorf("CastMold: %v", err)
	}
	if len(captured) > 0 {
		t.Fatalf("CastMold leaked %d bytes to stdout: %q", len(captured), string(captured))
	}
}

// TestRecordCastedFiles_SubpathMold reproduces the bug where monorepo-foundry
// molds (those with a non-empty Subpath) installed via the foundries TUI's
// batch install end up with `Files == nil` in the installed manifest, which
// makes the TUI label them "legacy" and `UninstallMold` refuse to remove
// them.
//
// Cause: cast.go and cast_core.go each open-coded the manifest write
// (recordInstalled, keyed by Ref.CacheKey()) and the Files backfill
// (RecordInstalledFiles, called with Ref.OverrideKey() as the lookup source).
// For subpath molds CacheKey != OverrideKey, FindBySource returned nil, and
// the error was silently swallowed (cast_core.go) or only logged into a
// discard sink (CastMold runs with log output redirected). Net effect:
// entry.Files stays nil.
//
// recordCastedFiles centralizes both writes so the source key cannot drift
// between them. This test pins the contract.
func TestRecordCastedFiles_SubpathMold(t *testing.T) {
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", t.TempDir())

	result := &foundry.ResolveResult{
		Ref: &foundry.Reference{
			Host:    "github.com",
			Owner:   "replicated-collab",
			Repo:    "foundry",
			Subpath: "molds/shortcut",
			Version: "v0.1.0",
		},
		Resolved: foundry.ResolvedVersion{Tag: "v0.1.0", Commit: "abc1234"},
	}
	files := []foundry.InstalledFile{
		{RelPath: ".claude/agents/shortcut.md", SHA256: "deadbeef"},
	}

	if err := recordCastedFiles(result, files, false, nil, nil); err != nil {
		t.Fatalf("recordCastedFiles: %v", err)
	}

	m, err := foundry.ReadInstalledManifest(manifestPathFor(false))
	if err != nil {
		t.Fatalf("ReadInstalledManifest: %v", err)
	}
	entry := m.FindBySource(result.Ref.CacheKey(), result.Ref.Subpath)
	if entry == nil {
		t.Fatalf("entry not found in manifest at (CacheKey=%q, Subpath=%q)", result.Ref.CacheKey(), result.Ref.Subpath)
	}
	if entry.Files == nil {
		t.Fatalf("entry.Files is nil — Files backfill silently dropped (legacy bug); manifest=%+v", entry)
	}
	if len(entry.Files) != 1 || entry.Files[0] != ".claude/agents/shortcut.md" {
		t.Fatalf("unexpected Files: %+v", entry.Files)
	}
}

// TestLayerFluxForCore_AutoLoadsPersistedFluxFiles asserts that
// ./.ailloy/flux/<slug>.yaml and ~/.ailloy/flux/<slug>.yaml are layered into
// the cast pipeline between mold defaults and explicit -f files. This is the
// fix for the bug where the foundries TUI's project/global save wrote files
// that nothing read.
func TestLayerFluxForCore_AutoLoadsPersistedFluxFiles(t *testing.T) {
	homeDir := t.TempDir()
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", homeDir)

	// Build a minimal mold dir on disk so MoldReader can load it.
	moldDir := filepath.Join(projectDir, "mold")
	if err := os.MkdirAll(moldDir, 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`name: launch
flux:
  - name: target
    type: string
    default: claude
`)
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}

	reader, err := blanks.NewMoldReaderFromPath(moldDir)
	if err != nil {
		t.Fatalf("MoldReaderFromPath: %v", err)
	}

	source := "github.com/kris/replicated-foundry/molds/launch"
	slug := mold.FluxFileSlug(source)

	// Without any persisted file: target == default.
	flux, _, err := layerFluxForCore(reader, source, nil, nil, false)
	if err != nil {
		t.Fatalf("layerFluxForCore: %v", err)
	}
	if got := flux["target"]; got != "claude" {
		t.Fatalf("expected default target=claude; got %v", got)
	}

	// Write project-scoped persisted file with target: opencode.
	projectFlux := filepath.Join(projectStateDir(), "flux", slug+".yaml")
	if err := os.MkdirAll(filepath.Dir(projectFlux), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectFlux, []byte("target: opencode\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	flux, _, err = layerFluxForCore(reader, source, nil, nil, false)
	if err != nil {
		t.Fatalf("layerFluxForCore: %v", err)
	}
	if got := flux["target"]; got != "opencode" {
		t.Fatalf("expected project-saved target=opencode; got %v", got)
	}

	// Explicit --set still wins over persisted file (Helm-style precedence).
	flux, _, err = layerFluxForCore(reader, source, nil, []string{"target=zed"}, false)
	if err != nil {
		t.Fatalf("layerFluxForCore: %v", err)
	}
	if got := flux["target"]; got != "zed" {
		t.Fatalf("expected --set to win over persisted; got %v", got)
	}

	// Empty source skips persisted-file lookup (local mold dirs).
	flux, _, err = layerFluxForCore(reader, "", nil, nil, false)
	if err != nil {
		t.Fatalf("layerFluxForCore: %v", err)
	}
	if got := flux["target"]; got != "claude" {
		t.Fatalf("expected default when source empty; got %v", got)
	}
}

// TestLayerFluxForCore_SubpathOverridesAreFound is the regression test for
// issue #196: when a foundry hosts multiple molds at distinct subpaths, the
// saved override file must be picked up during the cast. Previously the load
// side keyed lookups on Reference.CacheKey() (host/owner/repo only) while the
// fluxpicker saved keyed on the full mold source (with subpath), so the two
// disagreed and per-mold customization silently no-op'd.
func TestLayerFluxForCore_SubpathOverridesAreFound(t *testing.T) {
	homeDir := t.TempDir()
	projectDir := t.TempDir()
	t.Chdir(projectDir)
	t.Setenv("HOME", homeDir)

	moldDir := filepath.Join(projectDir, "mold")
	if err := os.MkdirAll(moldDir, 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`name: launch
flux:
  - name: target
    type: string
    default: claude
`)
	if err := os.WriteFile(filepath.Join(moldDir, "mold.yaml"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := blanks.NewMoldReaderFromPath(moldDir)
	if err != nil {
		t.Fatalf("MoldReaderFromPath: %v", err)
	}

	// Mirror the foundries TUI's save path: the picker slugs the raw mold
	// source string (no Reference parsing) and writes to .ailloy/flux/.
	rawSource := "github.com/replicated-collab/foundry//molds/launch"
	saveSlug := mold.FluxFileSlug(rawSource)
	projectFlux := filepath.Join(projectStateDir(), "flux", saveSlug+".yaml")
	if err := os.MkdirAll(filepath.Dir(projectFlux), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectFlux, []byte("target: opencode\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Mirror the cast pipeline: parse the same ref and pass OverrideKey() in
	// as `source`. The lookup must find the file that was saved above.
	ref, err := foundry.ParseReference(rawSource)
	if err != nil {
		t.Fatalf("ParseReference: %v", err)
	}
	flux, _, err := layerFluxForCore(reader, ref.OverrideKey(), nil, nil, false)
	if err != nil {
		t.Fatalf("layerFluxForCore: %v", err)
	}
	if got := flux["target"]; got != "opencode" {
		t.Fatalf("expected subpath override target=opencode; got %v (slug saved=%q lookup-key=%q)",
			got, saveSlug, ref.OverrideKey())
	}

	// CacheKey() — the old, buggy lookup — must NOT find the override.
	// Pinning this prevents a future refactor from silently regressing.
	flux, _, err = layerFluxForCore(reader, ref.CacheKey(), nil, nil, false)
	if err != nil {
		t.Fatalf("layerFluxForCore (cache key): %v", err)
	}
	if got := flux["target"]; got != "claude" {
		t.Fatalf("CacheKey() lookup unexpectedly matched; subpath molds in the same repo would collide. got=%v", got)
	}
}

// writeInlineFluxMold writes a mold that declares a required `foo` inline in
// mold.yaml, plus extra files, and installs an ore `fanout` in the project's
// state dir with oreSchema as its flux.schema.yaml. It chdirs into the project.
func writeInlineFluxMold(t *testing.T, oreSchema string, extra map[string]string) (*blanks.MoldReader, *mold.Mold) {
	t.Helper()
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())
	writeMoldTree(t, filepath.Join(projectstate.DirFor(project), "ores", "fanout"), map[string]string{
		"ore.yaml":         "apiVersion: v1\nkind: ore\nname: fanout\nversion: 1.0.0\n",
		"flux.schema.yaml": oreSchema,
		"flux.yaml":        "enabled: false\n",
	})
	files := map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: inline\nversion: 0.1.0\nflux:\n  - name: foo\n    type: string\n    required: true\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, files)
	reader, err := blanks.NewMoldReaderFromPath(moldDir)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := reader.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	return reader, manifest
}

// fluxLoaders returns root cast's, CastMold's and a transitive dep's flux
// loaders for one mold.
func fluxLoaders(reader *blanks.MoldReader, manifest *mold.Mold) map[string]func() (map[string]any, []mold.FluxVar, error) {
	return map[string]func() (map[string]any, []mold.FluxVar, error){
		"loadCastFlux":     func() (map[string]any, []mold.FluxVar, error) { return loadCastFlux(reader, "") },
		"layerFluxForCore": func() (map[string]any, []mold.FluxVar, error) { return layerFluxForCore(reader, "", nil, nil, false) },
		"loadDepFlux": func() (map[string]any, []mold.FluxVar, error) {
			return loadDepFlux(reader, manifest, &depgraph.Node{}, nil)
		},
	}
}

func schemaNames(schema []mold.FluxVar) map[string]bool {
	names := map[string]bool{}
	for _, v := range schema {
		names[v.Name] = true
	}
	return names
}

// Given a mold that declares a required var inline in mold.yaml and has no
// flux.schema.yaml, and an installed ore with a schema of its own
// When root cast, CastMold and a transitive dep each load the mold's flux
// Then every schema holds both the inline var and the ore's, so validation
// still reports the missing inline var
func TestFluxLoaders_KeepInlineSchemaWithOresInstalled(t *testing.T) {
	reader, manifest := writeInlineFluxMold(t, "- name: enabled\n  type: bool\n", nil)

	for name, load := range fluxLoaders(reader, manifest) {
		t.Run(name, func(t *testing.T) {
			flux, schema, err := load()
			if err != nil {
				t.Fatal(err)
			}
			names := schemaNames(schema)
			for _, want := range []string{"foo", "ore.fanout.enabled"} {
				if !names[want] {
					t.Errorf("schema has %v, want it to include %q", names, want)
				}
			}
			if err := mold.ValidateFlux(schema, flux); err == nil || !strings.Contains(err.Error(), `flux "foo" is required but not provided`) {
				t.Errorf("ValidateFlux = %v, want the missing inline foo reported", err)
			}
		})
	}
}

// Given the same mold with a flux.schema.yaml of its own
// Then that file, not the inline vars, joins the ore's schema
func TestFluxLoaders_SchemaFileOutranksInlineWithOresInstalled(t *testing.T) {
	reader, manifest := writeInlineFluxMold(t, "- name: enabled\n  type: bool\n", map[string]string{
		"flux.schema.yaml": "- name: bar\n  type: string\n",
	})

	for name, load := range fluxLoaders(reader, manifest) {
		t.Run(name, func(t *testing.T) {
			_, schema, err := load()
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{"bar": true, "ore.fanout.enabled": true}
			if got := schemaNames(schema); !reflect.DeepEqual(got, want) {
				t.Errorf("schema has %v, want %v", got, want)
			}
		})
	}
}

// Given the same mold and an installed ore whose schema does not parse
// When each loader loads the mold's flux
// Then it falls back to the mold's own flux, and AILLOY_DEBUG logs why
func TestFluxLoaders_FallBackWhenOresFailToLoad(t *testing.T) {
	reader, manifest := writeInlineFluxMold(t, "- name: [unclosed\n", nil)
	var logs strings.Builder
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	t.Setenv("AILLOY_DEBUG", "1")
	for name, load := range fluxLoaders(reader, manifest) {
		t.Run(name, func(t *testing.T) {
			logs.Reset()
			_, schema, err := load()
			if err != nil {
				t.Fatal(err)
			}
			if want := map[string]bool{"foo": true}; !reflect.DeepEqual(schemaNames(schema), want) {
				t.Errorf("schema has %v, want %v", schemaNames(schema), want)
			}
			if !strings.Contains(logs.String(), "debug: loading installed ores' flux") {
				t.Errorf("log = %q, want the ore load failure", logs.String())
			}
		})
	}

	t.Setenv("AILLOY_DEBUG", "")
	logs.Reset()
	if _, _, err := loadCastFlux(reader, ""); err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Errorf("without AILLOY_DEBUG the fallback logged %q", logs.String())
	}
}
