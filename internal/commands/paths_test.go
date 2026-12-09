package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

// Given the default layout, Then the record files — the installed manifest
// and the lock — resolve inside the project, where they can be committed,
// while rebuildable state resolves out of the tree.
func TestProjectPaths(t *testing.T) {
	stateTestProject(t)

	if got, want := projectLockPath(), "ailloy.lock"; got != want {
		t.Errorf("projectLockPath() = %q, want %q", got, want)
	}
	if got, want := projectManifestPath(), filepath.Join(".ailloy", "installed.yaml"); got != want {
		t.Errorf("projectManifestPath() = %q, want %q", got, want)
	}
	if got, want := projectFluxDir(), filepath.Join(".ailloy", "flux"); got != want {
		t.Errorf("projectFluxDir() = %q, want %q", got, want)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home dir: %v", err)
	}
	stateRoot := filepath.Join(home, ".ailloy", "projects") + string(filepath.Separator)
	if got := projectStateDir(); !strings.HasPrefix(got, stateRoot) {
		t.Errorf("projectStateDir() = %q, want under %q", got, stateRoot)
	}
}

// Given AILLOY_PROJECT_STATE=all, Then the record files move into the state
// dir with everything else.
func TestProjectPaths_AllMode(t *testing.T) {
	stateTestProject(t)
	t.Setenv(projectstate.EnvMode, "all")

	for _, tc := range []struct{ name, got, want string }{
		{"lock", projectLockPath(), filepath.Join(projectStateDir(), "ailloy.lock")},
		{"manifest", projectManifestPath(), filepath.Join(projectStateDir(), "installed.yaml")},
		{"flux", projectFluxDir(), filepath.Join(projectStateDir(), "flux")},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestGlobalPaths(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home dir: %v", err)
	}
	wantLock := filepath.Join(home, "ailloy.lock")
	gotLock := globalLockPath()
	if gotLock != wantLock {
		t.Errorf("globalLockPath() = %q, want %q", gotLock, wantLock)
	}
	if !strings.HasPrefix(gotLock, home) {
		t.Errorf("globalLockPath() = %q should be under home %q", gotLock, home)
	}
	wantManifest := filepath.Join(home, ".ailloy", "installed.yaml")
	if got := globalManifestPath(); got != wantManifest {
		t.Errorf("globalManifestPath() = %q, want %q", got, wantManifest)
	}
}

func TestLockAndManifestPathsByGlobalFlag(t *testing.T) {
	if got := lockPathFor(false); got != projectLockPath() {
		t.Errorf("lockPathFor(false) = %q", got)
	}
	if got := manifestPathFor(false); got != projectManifestPath() {
		t.Errorf("manifestPathFor(false) = %q", got)
	}
	if _, err := os.UserHomeDir(); err != nil {
		t.Skipf("no home dir, skipping global-flag assertions: %v", err)
	}
	if got := lockPathFor(true); !filepath.IsAbs(got) {
		t.Errorf("lockPathFor(true) = %q, want absolute path", got)
	}
	if got := manifestPathFor(true); !filepath.IsAbs(got) {
		t.Errorf("manifestPathFor(true) = %q, want absolute path", got)
	}
}
