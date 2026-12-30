package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

// Given a project whose installed.yaml records ore status from a repo whose
// ore.yaml name has since become one that leaves .ailloy/ores/ for
// .git/hooks, and a mold that declares that ore
// When every disk cast path casts it
// Then the install step skips the recorded dep, and the cast still refuses
// its name when it resolves the deps for rendering: the error comes from
// that pass and names the dep and the name, the hook is untouched and the
// mold's file is not written
func TestDepInstallName_RecordedDepRefusedWhenResolvedForRendering(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{"ore-renamed": oreRepo(intoGitHooks)})
	const ref = "localhost.test/ailloy-test/ore-renamed"
	for name, cast := range diskCasts {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			writeMoldTree(t, project, map[string]string{".ailloy/ores/status/ore.yaml": "apiVersion: v1\nkind: ore\nname: status\nversion: 1.0.0\n"})
			im := &foundry.InstalledManifest{APIVersion: "v1", Ores: []foundry.ArtifactEntry{{Name: "status", Source: ref, Version: "1.0.0", Dependents: []string{recordedMoldKey}}}}
			if err := foundry.WriteInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"), im); err != nil {
				t.Fatal(err)
			}

			err := cast(t, writeDepNameMold(t, depYAML("ore", ref, "")), false, false)
			wantNameRefusal(t, err, ref, intoGitHooks)
			if !strings.Contains(err.Error(), "resolving ore output overlays") {
				t.Errorf("err = %v, want the refusal from resolving the deps for rendering, not from installing them", err)
			}
			assertHookUntouched(t, hook)
			if _, err := os.Stat(filepath.Join(project, "docs", "a.md")); !os.IsNotExist(err) {
				t.Errorf("the refused cast wrote docs/a.md (stat err %v)", err)
			}
		})
	}
}

// Given the same recorded ore, whose ore.yaml name has since gone bad
// When installDeclaredDeps installs a mold that declares it: the install step
// of every cast path, and the only dependency step anneal runs
// Then it skips the recorded dep without resolving it again: it returns no
// error, fetches nothing and records the mold as the ore's dependent, so
// anneal does not check the name
func TestDepInstallName_RecordedDepNotCheckedOnInstall(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{"ore-renamed": oreRepo(intoGitHooks)})
	const ref = "localhost.test/ailloy-test/ore-renamed"
	project, home := t.TempDir(), t.TempDir()
	t.Chdir(project)
	t.Setenv("HOME", home)
	writeMoldTree(t, project, map[string]string{".ailloy/ores/status/ore.yaml": "apiVersion: v1\nkind: ore\nname: status\nversion: 1.0.0\n"})
	manifestPath := filepath.Join(project, ".ailloy", "installed.yaml")
	im := &foundry.InstalledManifest{APIVersion: "v1", Ores: []foundry.ArtifactEntry{{Name: "status", Source: ref, Version: "1.0.0", Dependents: []string{recordedMoldKey}}}}
	if err := foundry.WriteInstalledManifest(manifestPath, im); err != nil {
		t.Fatal(err)
	}
	manifest := &mold.Mold{
		APIVersion: "v1", Kind: "mold", Name: "leaf", Version: "1.0.0",
		Dependencies: []mold.Dependency{{Ore: ref, Version: "^1.0.0"}},
	}

	if err := installDeclaredDeps(manifest, "github.com/x/leaf", false, true, false, true, nil); err != nil {
		t.Fatalf("installDeclaredDeps: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".ailloy")); !os.IsNotExist(err) {
		t.Errorf("installDeclaredDeps resolved the recorded dep again: %s exists (lstat err %v)", filepath.Join(home, ".ailloy"), err)
	}
	got, err := foundry.ReadInstalledManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if ore := findArtifactBySource(got, "ore", ref, "", ""); ore == nil || !containsString(ore.Dependents, "github.com/x/leaf") {
		t.Errorf("installed.yaml ores = %+v, want status recorded with dependent github.com/x/leaf", got.Ores)
	}
}
