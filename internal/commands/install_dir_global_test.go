package commands

import (
	"os"
	"path/filepath"
	"testing"
)

// Given a valid ore and a valid ingot
// When ore add and ingot add install them with --global
// Then each installs under $HOME/.ailloy/<kind>s/<name>/ and nothing under
// the working directory's .ailloy/
func TestAdd_GlobalInstallsUnderHome(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its ore from a local git repo; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{"ore-good": oreRepo("status")})
	src := t.TempDir()
	writeMoldTree(t, src, ingotRepo("team-preamble"))
	for _, tc := range []struct {
		name, installed string
		add             func(t *testing.T) error
	}{
		{"ore add", ".ailloy/ores/status/ore.yaml", func(t *testing.T) error {
			oreAddGlobal = true
			t.Cleanup(func() { oreAddGlobal = false })
			return runOreAdd(nil, []string{"localhost.test/ailloy-test/ore-good"})
		}},
		{"ingot add", ".ailloy/ingots/team-preamble/ingot.yaml", func(*testing.T) error { return runIngotAddFromLocal(src, true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, home := t.TempDir(), t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", home)

			if err := tc.add(t); err != nil {
				t.Fatalf("%s --global: %v", tc.name, err)
			}
			if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(tc.installed))); err != nil {
				t.Errorf("%s --global did not install ~/%s: %v", tc.name, tc.installed, err)
			}
			if _, err := os.Lstat(filepath.Join(project, ".ailloy")); !os.IsNotExist(err) {
				t.Errorf("%s --global wrote %s (lstat err %v)", tc.name, filepath.Join(project, ".ailloy"), err)
			}
		})
	}
}
