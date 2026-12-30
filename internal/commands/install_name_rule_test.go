package commands

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Given a mold whose ore dependency's as: or ore.yaml name is one path
// segment that is not snake_case, or whose ingot package's ingot.yaml name
// is one segment a filesystem opens as .git, and an ingot repo with a valid
// package and then such a package
// When the mold is cast, forged or served, or the ingot is added
// Then each refuses the name with an install-name error naming the
// dependency and installs nothing, and forge creates no output dir. These
// names are one segment, so mold.CheckInstallDir and artifactInstallDir
// pass them: only the install rule, mold.CheckInstallName, refuses them.
func TestDepInstallName_RefusesNameOnlyTheInstallRuleRefuses(t *testing.T) {
	deps := t.TempDir()
	for name, files := range map[string]map[string]string{
		"ore-good":  oreRepo("status"),
		"ore-upper": oreRepo("Status"),
		"ingot-git": ingotRepo(".GIT"),
	} {
		writeMoldTree(t, filepath.Join(deps, name), files)
	}
	dep := func(name string) string { return filepath.Join(deps, name) }
	for _, tc := range []struct{ name, deps, ref, bad string }{
		{"ore as", depYAML("ore", dep("ore-good"), ".git"), dep("ore-good"), ".git"},
		{"ore.yaml name", depYAML("ore", dep("ore-upper"), ""), dep("ore-upper"), "Status"},
		{"ingot.yaml name", depYAML("ingot", dep("ingot-git"), ""), dep("ingot-git"), ".GIT"},
	} {
		t.Run(tc.name+"/cast", func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			wantNameRefusal(t, diskCasts["cast"](t, writeDepNameMold(t, tc.deps), false, false), tc.ref, tc.bad)
			assertNoDepInstall(t, project)
		})
		t.Run(tc.name+"/forge", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Chdir(t.TempDir())
			out := filepath.Join(t.TempDir(), "out")
			forgeOutputDir = out
			t.Cleanup(func() { forgeOutputDir = "" })
			wantNameRefusal(t, runForge(forgeCmd, []string{writeDepNameMold(t, tc.deps)}), tc.ref, tc.bad)
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("forge created %s (stat err %v)", out, err)
			}
		})
		t.Run(tc.name+"/serve", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			resp := postServeCast(t, `{"mold":`+strconv.Quote(writeDepNameMold(t, tc.deps))+`}`)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", resp.StatusCode)
			}
			if msg := serveError(t, resp); !strings.Contains(msg, tc.ref) || !strings.Contains(msg, strconv.Quote(tc.bad)+" is not a valid install name") {
				t.Errorf("error = %q, want the refusal naming %s and %q", msg, tc.ref, tc.bad)
			}
		})
	}
	t.Run("ingot add", func(t *testing.T) {
		src := t.TempDir()
		writeMoldTree(t, filepath.Join(src, "ingots", "a-ok"), ingotRepo("a-ok"))
		writeMoldTree(t, filepath.Join(src, "ingots", "z-git"), ingotRepo(".GIT"))
		project := t.TempDir()
		t.Chdir(project)
		t.Setenv("HOME", t.TempDir())
		wantNameRefusal(t, runIngotAddFromLocal(src, false), "ingots/z-git/ingot.yaml", ".GIT")
		if _, err := os.Lstat(filepath.Join(project, ".ailloy")); !os.IsNotExist(err) {
			t.Errorf("a refused ingot add left %s (lstat err %v)", filepath.Join(project, ".ailloy"), err)
		}
	})
}
