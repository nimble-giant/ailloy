package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

// Given a mold whose first dependency is a valid ingot and whose second is
// an ore whose ore.yaml name leaves .ailloy/ores/ for .git/hooks, or whose
// one ingot dependency has a valid package and then a package whose
// ingot.yaml name does
// When it is cast
// Then the cast refuses before installing anything: no ingot is installed
// or recorded and the hook is untouched
func TestDepInstallName_RefusedBeforeAnyIngotInstalls(t *testing.T) {
	deps := t.TempDir()
	ingot, ore, kit := filepath.Join(deps, "ingot"), filepath.Join(deps, "ore"), filepath.Join(deps, "kit")
	writeMoldTree(t, ingot, ingotRepo("team-preamble"))
	writeMoldTree(t, ore, oreRepo(intoGitHooks))
	writeMoldTree(t, filepath.Join(kit, "ingots", "a-ok"), ingotRepo("a-ok"))
	writeMoldTree(t, filepath.Join(kit, "ingots", "z-evil"), ingotRepo(intoGitHooks))
	for _, tc := range []struct{ name, deps, ref string }{
		{"valid ingot then bad ore", depYAML("ingot", ingot, "") + depYAML("ore", ore, ""), ore},
		{"valid package then bad package", depYAML("ingot", kit, ""), kit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())

			wantNameRefusal(t, diskCasts["cast"](t, writeDepNameMold(t, tc.deps), false, false), tc.ref, intoGitHooks)
			assertHookUntouched(t, hook)
			assertNoDepInstall(t, project)
		})
	}
}

// Given a project whose installed.yaml records a valid ore, and a mold cast
// as a transitive dep, so it has a mold key, that declares that ore and then
// an ingot whose ingot.yaml name leaves .ailloy/ingots/ for .git/hooks
// When it is cast
// Then the refusal leaves installed.yaml as it was, so the mold is not
// recorded as the ore's dependent; with a valid ingot the same cast records
// it
func TestDepInstallName_RefusalRecordsNoDependent(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"ore-good":   oreRepo("status"),
		"ingot-good": ingotRepo("team-preamble"),
		"ingot-evil": ingotRepo(intoGitHooks),
	})
	const repo = "localhost.test/ailloy-test/"
	for _, tc := range []struct{ name, ingot string }{{"refused", "ingot-evil"}, {"valid", "ingot-good"}} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			manifestPath := filepath.Join(project, ".ailloy", "installed.yaml")
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
				t.Fatal(err)
			}
			im := &foundry.InstalledManifest{APIVersion: "v1", Ores: []foundry.ArtifactEntry{{Name: "status", Source: repo + "ore-good", Version: "1.0.0", Dependents: []string{recordedMoldKey}}}}
			if err := foundry.WriteInstalledManifest(manifestPath, im); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}

			err = diskCasts["transitive"](t, writeDepNameMold(t, depYAML("ore", repo+"ore-good", "")+depYAML("ingot", repo+tc.ingot, "")), false, false)
			after, _ := os.ReadFile(manifestPath)
			if tc.ingot == "ingot-good" {
				if err != nil {
					t.Fatalf("cast: %v", err)
				}
				if !strings.Contains(string(after), "github.com/x/leaf") {
					t.Errorf("installed.yaml = %q, want the mold recorded as the ore's dependent", after)
				}
				return
			}
			wantNameRefusal(t, err, repo+tc.ingot, intoGitHooks)
			assertHookUntouched(t, hook)
			if string(after) != string(before) {
				t.Errorf("installed.yaml = %q, want it unchanged %q", after, before)
			}
		})
	}
}

// Given a mold dependency whose as: is not snake_case, a flux key prefix
// such as alias-one
// When the cast installer and the ephemeral resolver read the mold's deps
// Then neither checks it as an install name
func TestDepInstallName_MoldDepAliasNotChecked(t *testing.T) {
	leaf := filepath.Join(t.TempDir(), "leaf")
	writeMoldTree(t, leaf, map[string]string{"mold.yaml": "apiVersion: v1\nkind: mold\nname: leaf\nversion: 1.0.0\n"})
	manifest := &mold.Mold{
		APIVersion: "v1", Kind: "mold", Name: "root", Version: "1.0.0",
		Dependencies: []mold.Dependency{{Mold: leaf, Version: "^1.0.0", As: "alias-one"}},
	}
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if err := installDeclaredDeps(manifest, "", false, true, false, true, nil); err != nil {
		t.Errorf("installDeclaredDeps: %v", err)
	}
	if _, err := ResolveDepsEphemeral(manifest, true); err != nil {
		t.Errorf("ResolveDepsEphemeral: %v", err)
	}
}

// Given an ore whose ore.yaml name leaves .ailloy/ores/ for .git/hooks, and
// a valid ore given an --as that does, or an --as in one path segment that
// is not snake_case
// When ore add installs it
// Then it refuses with an install-name error quoting the name and writes
// nothing; the valid ore without --as installs at .ailloy/ores/status/
func TestOreAdd_RefusesBadInstallName(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its ore from a local git repo; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"ore-good": oreRepo("status"),
		"ore-evil": oreRepo(intoGitHooks),
	})
	const repo = "localhost.test/ailloy-test/"
	for _, tc := range []struct{ name, ref, as, refused string }{
		{"ore.yaml name", repo + "ore-evil", "", intoGitHooks},
		{"--as", repo + "ore-good", intoGitHooks, intoGitHooks},
		{"--as not snake_case", repo + "ore-good", "status-ore", "status-ore"},
		{"valid", repo + "ore-good", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			oreAddAlias = tc.as
			t.Cleanup(func() { oreAddAlias = "" })

			err := runOreAdd(nil, []string{tc.ref})
			assertHookUntouched(t, hook)
			if tc.refused == "" {
				if err != nil {
					t.Fatalf("ore add: %v", err)
				}
				if _, err := os.Stat(filepath.Join(project, ".ailloy", "ores", "status", "ore.yaml")); err != nil {
					t.Errorf("ore add did not install .ailloy/ores/status: %v", err)
				}
				return
			}
			if !errors.Is(err, mold.ErrInstallName) || !strings.Contains(err.Error(), strconv.Quote(tc.refused)) {
				t.Fatalf("err = %v, want an install-name refusal quoting %q", err, tc.refused)
			}
			if _, err := os.Lstat(filepath.Join(project, ".ailloy")); !os.IsNotExist(err) {
				t.Errorf("a refused ore add left %s (lstat err %v)", filepath.Join(project, ".ailloy"), err)
			}
		})
	}
}

// Given install names that are not one path segment, and a legacy name that
// is
// When artifactInstallDir builds an ingot's or ore's directory from them, in
// project and in global scope
// Then it refuses each of the first with an install-name error and no path,
// so a caller that skips its own check still cannot reach outside
// .ailloy/<kind>s/, and returns the legacy name's directory there
func TestArtifactInstallDir_RefusesNameOutsideInstallDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, kind := range []string{"ingot", "ore"} {
		for _, global := range []bool{false, true} {
			root := filepath.Join(".ailloy", kind+"s")
			if global {
				root = filepath.Join(home, root)
			}
			for _, name := range []string{"", ".", "..", intoGit, intoGitHooks, `a\b`, "C:x"} {
				if dir, err := artifactInstallDir(kind, name, global); !errors.Is(err, mold.ErrInstallName) || dir != "" {
					t.Errorf("artifactInstallDir(%q, %q, %v) = %q, %v; want an install-name error", kind, name, global, dir, err)
				}
			}
			want := filepath.Join(root, "My-Status")
			if dir, err := artifactInstallDir(kind, "My-Status", global); err != nil || dir != want {
				t.Errorf("artifactInstallDir(%q, %q, %v) = %q, %v; want %q", kind, "My-Status", global, dir, err, want)
			}
		}
	}
}
