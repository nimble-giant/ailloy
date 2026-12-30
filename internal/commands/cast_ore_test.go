package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

// writeOreFiles drops a minimal ore (ore.yaml + flux.schema.yaml + flux.yaml)
// at the given directory.
func writeOreFiles(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0750); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"ore.yaml":         "apiVersion: v1\nkind: ore\nname: " + name + "\nversion: 1.0.0\n",
		"flux.schema.yaml": "- name: enabled\n  type: bool\n  default: \"false\"\n",
		"flux.yaml":        "enabled: false\n",
	}
	for fn, body := range files {
		if err := os.WriteFile(filepath.Join(dir, fn), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestInstallDeclaredDeps_InstallsMissingOre exercises the dep-walker's
// local-path branch (the e2e fake-foundry helper lands in Phase 12). It
// builds a synthetic ore on disk, declares it as a dependency, and verifies
// the installer copies files into .ailloy/ores/<name>/ and records the mold
// as a dependent in installed.yaml.
func TestInstallDeclaredDeps_InstallsMissingOre(t *testing.T) {
	tmp := t.TempDir()

	remoteOre := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, remoteOre, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "test-mold",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: remoteOre, Version: "1.0.0"},
		},
	}

	if err := installDeclaredDeps(manifest, "g/test-mold", false, true, false, false, nil); err != nil {
		t.Fatalf("installDeclaredDeps: %v", err)
	}

	if _, err := os.Stat(filepath.Join(moldDir, ".ailloy", "ores", "status", "ore.yaml")); err != nil {
		t.Errorf("ore not installed: %v", err)
	}

	m, err := foundry.ReadInstalledManifest(filepath.Join(moldDir, ".ailloy", "installed.yaml"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if m == nil {
		t.Fatal("installed manifest missing")
	}
	entry := m.FindArtifact("ore", "status")
	if entry == nil {
		t.Fatalf("expected status ore in manifest; got %+v", m.Ores)
	}
	if len(entry.Dependents) != 1 || entry.Dependents[0] != "g/test-mold" {
		t.Errorf("dependents = %+v, want [g/test-mold]", entry.Dependents)
	}
}

// TestInstallDeclaredDeps_AppendsDependent verifies that a second mold
// declaring the same ore appends to the Dependents list rather than
// reinstalling.
func TestInstallDeclaredDeps_AppendsDependent(t *testing.T) {
	tmp := t.TempDir()

	remoteOre := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, remoteOre, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "first",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: remoteOre, Version: "1.0.0"},
		},
	}
	if err := installDeclaredDeps(manifest, "g/first", false, true, false, false, nil); err != nil {
		t.Fatalf("first install: %v", err)
	}
	if err := installDeclaredDeps(manifest, "g/second", false, true, false, false, nil); err != nil {
		t.Fatalf("second install: %v", err)
	}

	m, _ := foundry.ReadInstalledManifest(filepath.Join(moldDir, ".ailloy", "installed.yaml"))
	if m == nil {
		t.Fatal("manifest missing")
	}
	entry := m.FindArtifact("ore", "status")
	if entry == nil {
		t.Fatal("status ore missing")
	}
	if len(entry.Dependents) != 2 {
		t.Errorf("expected 2 dependents, got %v", entry.Dependents)
	}
}

// TestInstallDeclaredDeps_AliasCollisionPreCheck verifies the pre-resolution
// alias collision detection — two ore deps with the same `as:` alias must
// fail before any download.
func TestInstallDeclaredDeps_AliasCollisionPreCheck(t *testing.T) {
	tmp := t.TempDir()

	oreA := filepath.Join(tmp, "ore-a")
	writeOreFiles(t, oreA, "alpha")
	oreB := filepath.Join(tmp, "ore-b")
	writeOreFiles(t, oreB, "beta")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "m",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: oreA, Version: "1.0.0", As: "shared"},
			{Ore: oreB, Version: "1.0.0", As: "shared"},
		},
	}
	err := installDeclaredDeps(manifest, "g/m", false, true, false, false, nil)
	if err == nil {
		t.Fatal("expected alias collision error, got nil")
	}
}

// TestCast_AutoInstallsOreFromMoldYAML covers the cast→install→merge pipeline:
// install an ore from manifest.Dependencies, then load merged schema/defaults
// via LoadMoldFluxWithOres and confirm the ore's namespace is present.
func TestCast_AutoInstallsOreFromMoldYAML(t *testing.T) {
	tmp := t.TempDir()

	remoteOre := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, remoteOre, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	// Write a mold.yaml without flux entries — schema comes entirely from
	// the ore overlay.
	moldYAML := []byte("apiVersion: v1\nkind: Mold\nname: m\nversion: 0.1.0\n")
	if err := os.WriteFile("mold.yaml", moldYAML, 0644); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "m",
		Version: "0.1.0",
		Dependencies: []mold.Dependency{
			{Ore: remoteOre, Version: "1.0.0"},
		},
	}

	if err := installDeclaredDeps(manifest, "g/m", false, true, false, false, nil); err != nil {
		t.Fatalf("installDeclaredDeps: %v", err)
	}
	if _, err := os.Stat(filepath.Join(".ailloy", "ores", "status", "ore.yaml")); err != nil {
		t.Fatalf("ore not installed: %v", err)
	}

	moldFS := os.DirFS(".")
	paths := mold.BuildDefaultOreSearchPaths(moldFS, false)

	schema, defaults, _, err := mold.LoadMoldFluxWithOres(moldFS, paths)
	if err != nil {
		t.Fatalf("LoadMoldFluxWithOres: %v", err)
	}

	// Ore namespace should be present in the merged schema.
	foundEnabled := false
	for _, fv := range schema {
		if fv.Name == "ore.status.enabled" {
			foundEnabled = true
			break
		}
	}
	if !foundEnabled {
		t.Errorf("merged schema missing ore.status.enabled; got %+v", schema)
	}

	// Defaults should expose the ore namespace under "ore".
	oreNS, ok := defaults["ore"].(map[string]any)
	if !ok {
		t.Fatalf("expected defaults[\"ore\"] to be a map, got %T", defaults["ore"])
	}
	statusNS, ok := oreNS["status"].(map[string]any)
	if !ok {
		t.Fatalf("expected defaults[\"ore\"][\"status\"] to be a map, got %T", oreNS["status"])
	}
	if statusNS["enabled"] != false {
		t.Errorf("expected ore.status.enabled = false, got %v", statusNS["enabled"])
	}
}

// TestInstallDeclaredDeps_DistinctSubpathsCoexist verifies the (Source,
// Subpath, Alias) identity tuple — two ores at distinct local paths must
// produce two manifest entries rather than collapsing under the same Source.
// (Hosting two ores at distinct subpaths within the same remote foundry
// would exercise the same code path; the local-path branch suffices to
// prove the manifest doesn't collide.)
func TestInstallDeclaredDeps_DistinctSubpathsCoexist(t *testing.T) {
	tmp := t.TempDir()

	oreA := filepath.Join(tmp, "ore-a")
	writeOreFiles(t, oreA, "status_a")
	oreB := filepath.Join(tmp, "ore-b")
	writeOreFiles(t, oreB, "status_b")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "test-mold",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: oreA, Version: "1.0.0"},
			{Ore: oreB, Version: "1.0.0"},
		},
	}

	if err := installDeclaredDeps(manifest, "g/test-mold", false, true, false, false, nil); err != nil {
		t.Fatalf("installDeclaredDeps: %v", err)
	}

	im, _ := foundry.ReadInstalledManifest(filepath.Join(moldDir, ".ailloy", "installed.yaml"))
	if im == nil {
		t.Fatal("manifest missing")
	}
	if len(im.Ores) != 2 {
		t.Errorf("expected 2 distinct ore entries, got %d: %+v", len(im.Ores), im.Ores)
	}
}

// TestInstallDeclaredDeps_RejectsLocalDepFromRemoteMold verifies the local-
// dep sandbox: when the parent mold was resolved from a remote source,
// declaring a local-path dep (absolute path, file:// ref) must be refused
// before any files are copied.
func TestInstallDeclaredDeps_RejectsLocalDepFromRemoteMold(t *testing.T) {
	tmp := t.TempDir()

	oreDir := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, oreDir, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "remote-mold",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: oreDir, Version: "1.0.0"},
		},
	}

	// Simulate a remote-resolved mold by passing allowLocalDeps=false.
	err := installDeclaredDeps(manifest, "g/remote-mold", false, false, false, false, nil)
	if err == nil {
		t.Fatal("expected error for local-path dep in remote mold")
	}
	if !strings.Contains(err.Error(), "local path") {
		t.Errorf("error should mention 'local path': %v", err)
	}
}

// Given a mold resolved from a remote source whose first dependency is a
// valid remote ore and whose second is a local path
// When its deps are installed
// Then the local path is refused before either is installed: the remote ore
// is not installed and nothing is recorded
func TestInstallDeclaredDeps_LocalDepRefusedBeforeAnyDepInstalls(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its ore from a local git repo; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{"ore-good": oreRepo("status")})
	tmp := t.TempDir()
	localOre := filepath.Join(tmp, "local-ore")
	writeOreFiles(t, localOre, "other")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	t.Chdir(moldDir)
	t.Setenv("HOME", t.TempDir())

	manifest := &mold.Mold{Name: "remote-mold", Version: "1.0.0", Dependencies: []mold.Dependency{
		{Ore: "localhost.test/ailloy-test/ore-good", Version: "^1.0.0"},
		{Ore: localOre, Version: "1.0.0"},
	}}
	err := installDeclaredDeps(manifest, "g/remote-mold", false, false, false, false, nil)
	if err == nil || !strings.Contains(err.Error(), localOre) || !strings.Contains(err.Error(), "is a local path") {
		t.Fatalf("err = %v, want the local path %s refused", err, localOre)
	}
	assertNoDepInstall(t, moldDir)
}

// TestInstallDeclaredDeps_FrozenErrorsOnMissing verifies the --frozen gate:
// a declared dep that isn't installed triggers a clear error referencing the
// dep, instead of being silently fetched.
func TestInstallDeclaredDeps_FrozenErrorsOnMissing(t *testing.T) {
	tmp := t.TempDir()

	remoteOre := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, remoteOre, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "test-mold",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: remoteOre, Version: "1.0.0"},
		},
	}

	err := installDeclaredDeps(manifest, "g/test-mold", false, true, true, false, nil)
	if err == nil {
		t.Fatal("expected error from --frozen on missing dep, got nil")
	}
	if !strings.Contains(err.Error(), remoteOre) {
		t.Errorf("error should name the missing dep ref: %v", err)
	}
	if !strings.Contains(err.Error(), "frozen") {
		t.Errorf("error should mention frozen: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(moldDir, ".ailloy", "ores", "status")); statErr == nil {
		t.Error("frozen install should not have created the install dir")
	}
}

// Given an installed.yaml that records ore status for one mold, and a
// second mold that declares that ore and then an ore that is not installed
// When the second mold's deps are installed with --frozen
// Then --frozen refuses the missing ore and nothing is written:
// installed.yaml is unchanged, so status does not gain the second mold as a
// dependent, and the missing ore is not installed
func TestInstallDeclaredDeps_FrozenRefusalWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	recordedOre, missingOre := filepath.Join(tmp, "recorded-ore"), filepath.Join(tmp, "missing-ore")
	writeOreFiles(t, recordedOre, "status")
	writeOreFiles(t, missingOre, "other")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	t.Chdir(moldDir)

	first := &mold.Mold{Name: "first", Version: "1.0.0", Dependencies: []mold.Dependency{{Ore: recordedOre, Version: "1.0.0"}}}
	if err := installDeclaredDeps(first, "g/first", false, true, false, false, nil); err != nil {
		t.Fatalf("seed install: %v", err)
	}
	manifestPath := filepath.Join(moldDir, ".ailloy", "installed.yaml")
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	second := &mold.Mold{Name: "second", Version: "1.0.0", Dependencies: []mold.Dependency{
		{Ore: recordedOre, Version: "1.0.0"},
		{Ore: missingOre, Version: "1.0.0"},
	}}
	err = installDeclaredDeps(second, "g/second", false, true, true, false, nil)
	if err == nil || !strings.Contains(err.Error(), missingOre) || !strings.Contains(err.Error(), "--frozen blocks auto-install") {
		t.Fatalf("err = %v, want --frozen to refuse %s", err, missingOre)
	}
	if after, _ := os.ReadFile(manifestPath); string(after) != string(before) {
		t.Errorf("installed.yaml changed although --frozen refused a dep:\n%s", after)
	}
	if _, err := os.Lstat(filepath.Join(moldDir, ".ailloy", "ores", "other")); !os.IsNotExist(err) {
		t.Errorf("--frozen installed the missing ore (lstat err %v)", err)
	}
}

// TestInstallDeclaredDeps_FrozenNoOpWhenAlreadyInstalled verifies that
// --frozen is a no-op when every declared dep is already satisfied.
func TestInstallDeclaredDeps_FrozenNoOpWhenAlreadyInstalled(t *testing.T) {
	tmp := t.TempDir()

	remoteOre := filepath.Join(tmp, "remote-ore")
	writeOreFiles(t, remoteOre, "status")

	moldDir := filepath.Join(tmp, "mold")
	if err := os.MkdirAll(moldDir, 0750); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(moldDir); err != nil {
		t.Fatal(err)
	}

	manifest := &mold.Mold{
		Name:    "test-mold",
		Version: "1.0.0",
		Dependencies: []mold.Dependency{
			{Ore: remoteOre, Version: "1.0.0"},
		},
	}

	// First, install normally.
	if err := installDeclaredDeps(manifest, "g/test-mold", false, true, false, false, nil); err != nil {
		t.Fatalf("seed install: %v", err)
	}

	// Now run again with --frozen — should succeed without re-fetching.
	if err := installDeclaredDeps(manifest, "g/test-mold", false, true, true, false, nil); err != nil {
		t.Errorf("frozen with already-installed deps should be a no-op, got: %v", err)
	}
}
