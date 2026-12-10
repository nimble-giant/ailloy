package commands

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// gitInit makes dir a git repo and stages the given project-relative paths.
func gitInit(t *testing.T, dir string, add ...string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q"}, append([]string{"add"}, add...)} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// Given a project with legacy in-tree bookkeeping, When an ailloy command
// starts, Then only rebuildable state is moved. installed.yaml and
// ailloy.lock are what users commit; a command must never turn them into git
// deletions behind the user's back.
func TestMigrateProjectState_NeverMovesRecordFiles(t *testing.T) {
	dir := stateTestProject(t)
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, ".ailloy", "flux", "m.yaml"), "a: 1\n")
	writeFile(t, filepath.Join(dir, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")

	var errOut bytes.Buffer
	migrateProjectState(&errOut)

	for _, rel := range []string{".ailloy/installed.yaml", ".ailloy/flux/m.yaml", "ailloy.lock"} {
		if !pathExists(filepath.Join(dir, rel)) {
			t.Errorf("record file %s was moved out of the project", rel)
		}
	}
	if !pathExists(filepath.Join(projectStateDir(), "ores", "o", "ore.yaml")) {
		t.Error("rebuildable ores/ should have moved into the state dir")
	}
	if pathExists(filepath.Join(dir, ".ailloy", "ores")) {
		t.Error("legacy .ailloy/ores/ should be gone")
	}
	if !strings.Contains(errOut.String(), projectStateDir()) {
		t.Errorf("notice should name the new location; got %q", errOut.String())
	}

	// The record files resolve to their in-project locations.
	if got, want := projectManifestPath(), filepath.Join(".ailloy", "installed.yaml"); got != want {
		t.Errorf("manifest path = %q, want %q", got, want)
	}
	if got, want := projectLockPath(), "ailloy.lock"; got != want {
		t.Errorf("lock path = %q, want %q", got, want)
	}

	// Second run is silent.
	errOut.Reset()
	migrateProjectState(&errOut)
	if errOut.Len() != 0 {
		t.Errorf("second migration should be silent; got %q", errOut.String())
	}
}

// Given the default mode and record files in the project, When `ailloy state
// migrate` runs, Then they stay put and the output says how to opt in.
func TestRunStateMigrate_KeepsRecordsInProjectByDefault(t *testing.T) {
	dir := stateTestProject(t)
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")

	var out bytes.Buffer
	runStateMigrate(&out)

	if !pathExists(filepath.Join(dir, "ailloy.lock")) {
		t.Error("ailloy.lock should stay in the project")
	}
	if !strings.Contains(out.String(), projectstate.EnvMode) {
		t.Errorf("output should name the opt-in env var; got %q", out.String())
	}
}

// Given AILLOY_PROJECT_STATE=all, When `ailloy state migrate` runs on a git
// repo whose record files are tracked, Then they move and the output warns
// that git will see deletions.
func TestRunStateMigrate_AllModeWarnsOnGitTrackedRecords(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := stateTestProject(t)
	t.Setenv(projectstate.EnvMode, "all")
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")
	gitInit(t, dir, filepath.Join(".ailloy", "installed.yaml"), "ailloy.lock")

	var out bytes.Buffer
	runStateMigrate(&out)

	if pathExists(filepath.Join(dir, "ailloy.lock")) {
		t.Error("an explicit migration in all mode should move ailloy.lock")
	}
	if !pathExists(filepath.Join(projectStateDir(), "ailloy.lock")) {
		t.Error("ailloy.lock should land in the state dir")
	}
	got := out.String()
	if !strings.Contains(got, "git tracks") {
		t.Errorf("output should warn about git-tracked files; got %q", got)
	}
	for _, rel := range []string{"ailloy.lock", filepath.Join(".ailloy", "installed.yaml")} {
		if !strings.Contains(got, rel) {
			t.Errorf("warning should name %q; got %q", rel, got)
		}
	}
}

// Given an untracked record file in all mode, Then there is no git warning.
func TestRunStateMigrate_AllModeQuietWhenUntracked(t *testing.T) {
	dir := stateTestProject(t)
	t.Setenv(projectstate.EnvMode, "all")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")

	var out bytes.Buffer
	runStateMigrate(&out)

	if strings.Contains(out.String(), "git tracks") {
		t.Errorf("untracked file should not warn; got %q", out.String())
	}
	if !pathExists(filepath.Join(projectStateDir(), "ailloy.lock")) {
		t.Error("ailloy.lock should land in the state dir")
	}
}

// Given a bogus AILLOY_PROJECT_STATE, Then the CLI warns instead of silently
// using the default.
func TestWarnInvalidStateMode(t *testing.T) {
	stateTestProject(t)
	var out bytes.Buffer
	t.Setenv(projectstate.EnvMode, "")
	warnInvalidStateMode(&out)
	if out.Len() != 0 {
		t.Errorf("unset mode should be silent; got %q", out.String())
	}
	t.Setenv(projectstate.EnvMode, "everything")
	warnInvalidStateMode(&out)
	if !strings.Contains(out.String(), "everything") {
		t.Errorf("warning should quote the bad value; got %q", out.String())
	}
}

// Given legacy rebuildable state that git tracks, When an ailloy command
// starts, Then it is left in place with a pointer to `state migrate`. No
// command turns a committed file into a deletion on its own.
func TestMigrateProjectState_LeavesGitTrackedStateInPlace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := stateTestProject(t)
	writeFile(t, filepath.Join(dir, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	writeFile(t, filepath.Join(dir, ".ailloy", "state.yaml"), "blankDirs: []\n")
	gitInit(t, dir, filepath.Join(".ailloy", "ores", "o", "ore.yaml"))

	var errOut bytes.Buffer
	migrateProjectState(&errOut)

	if !pathExists(filepath.Join(dir, ".ailloy", "ores", "o", "ore.yaml")) {
		t.Error("a git-tracked ore was moved out of the project")
	}
	if !pathExists(filepath.Join(projectStateDir(), "state.yaml")) {
		t.Error("untracked state.yaml should still migrate")
	}
	if got := errOut.String(); !strings.Contains(got, "ailloy state migrate") {
		t.Errorf("notice should point at `ailloy state migrate`; got %q", got)
	}

	// The explicit command moves it.
	var out bytes.Buffer
	runStateMigrate(&out)
	if pathExists(filepath.Join(dir, ".ailloy", "ores")) {
		t.Error("explicit migrate should move the tracked ore")
	}
	if !strings.Contains(out.String(), "git tracks") {
		t.Errorf("explicit migrate should warn about git; got %q", out.String())
	}
}

// Given a clean project, Then startup migration consults nothing and prints
// nothing.
func TestMigrateProjectState_NoopWhenClean(t *testing.T) {
	stateTestProject(t)
	var errOut bytes.Buffer
	migrateProjectState(&errOut)
	if errOut.Len() != 0 {
		t.Errorf("clean project should be silent; got %q", errOut.String())
	}
}
