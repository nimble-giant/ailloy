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

func stateTestProject(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(projectstate.EnvDir, "")
	t.Setenv(projectstate.EnvRecordsOutOfTree, "")
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

// Given a project, When `ailloy state path` runs, Then it prints the hidden
// state dir so users can find the bookkeeping.
func TestStatePath_PrintsProjectStateDir(t *testing.T) {
	stateTestProject(t)
	var out bytes.Buffer
	if err := runStatePath(&out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != projectStateDir() {
		t.Errorf("state path = %q, want %q", got, projectStateDir())
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitStage(t *testing.T, dir string, rels ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	for _, args := range [][]string{{"init", "-q"}, append([]string{"add", "--"}, rels...)} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// Given a project with legacy in-tree bookkeeping, When any ailloy command
// starts, Then only the untracked rebuildable files move (with a one-line
// notice); the manifest and lock stay where the docs say to commit them.
func TestMigrateProjectState_MovesOnlyRebuildable(t *testing.T) {
	dir := stateTestProject(t)
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")

	var errOut bytes.Buffer
	migrateProjectState(&errOut)

	if projectManifestPath() != filepath.Join(".ailloy", "installed.yaml") || projectLockPath() != "ailloy.lock" {
		t.Fatalf("record paths moved by default: %s, %s", projectManifestPath(), projectLockPath())
	}
	for _, p := range []string{projectManifestPath(), projectLockPath()} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("record file %s must stay in the project: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(projectStateDir(), "ores", "o", "ore.yaml")); err != nil {
		t.Errorf("ores not moved: %v", err)
	}
	if !strings.Contains(errOut.String(), projectStateDir()) {
		t.Errorf("notice should name the new location; got %q", errOut.String())
	}

	// Second run is silent.
	errOut.Reset()
	migrateProjectState(&errOut)
	if errOut.Len() != 0 {
		t.Errorf("second migration should be silent; got %q", errOut.String())
	}
}

// Given a committed lock and manifest and the out-of-tree opt-in, When any
// command starts (the reported repro was "ailloy assay"), Then nothing
// moves, and the user is pointed at "ailloy state migrate".
func TestMigrateProjectState_NeverMovesRecordsOnStartup(t *testing.T) {
	dir := stateTestProject(t)
	t.Setenv(projectstate.EnvRecordsOutOfTree, "1")
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, ".ailloy", "ingots", "i", "ingot.yaml"), "name: i\n")
	gitStage(t, dir, "ailloy.lock", ".ailloy")

	var errOut bytes.Buffer
	migrateProjectState(&errOut)

	for _, rel := range []string{"ailloy.lock", ".ailloy/installed.yaml", ".ailloy/ingots/i/ingot.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("%s moved on startup: %v", rel, err)
		}
	}
	if !strings.Contains(errOut.String(), "ailloy state migrate") {
		t.Errorf("startup should point at ailloy state migrate; got %q", errOut.String())
	}
}

// Given git-tracked record files and the opt-in, When "ailloy state migrate"
// runs without --yes, Then it warns, moves nothing and fails; with --yes it
// moves them.
func TestStateMigrate_WarnsBeforeMovingTrackedFiles(t *testing.T) {
	dir := stateTestProject(t)
	t.Setenv(projectstate.EnvRecordsOutOfTree, "1")
	writeFile(t, filepath.Join(dir, ".ailloy", "installed.yaml"), "apiVersion: v1\n")
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")
	gitStage(t, dir, "ailloy.lock", ".ailloy/installed.yaml")

	var out bytes.Buffer
	if err := runStateMigrate(&out, false); err == nil {
		t.Fatal("expected an error without --yes")
	}
	if !strings.Contains(out.String(), "ailloy.lock") || !strings.Contains(out.String(), "git") {
		t.Errorf("warning should name the tracked files; got %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "ailloy.lock")); err != nil {
		t.Fatalf("lock moved without --yes: %v", err)
	}

	out.Reset()
	if err := runStateMigrate(&out, true); err != nil {
		t.Fatalf("migrate --yes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ailloy.lock")); !os.IsNotExist(err) {
		t.Error("lock should be moved with --yes")
	}
	for _, p := range []string{projectManifestPath(), projectLockPath()} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s missing after migrate: %v", p, err)
		}
	}
}

// Given no opt-in, When "ailloy state migrate" runs, Then record files stay
// and the output says how to move them.
func TestStateMigrate_DefaultKeepsRecords(t *testing.T) {
	dir := stateTestProject(t)
	writeFile(t, filepath.Join(dir, "ailloy.lock"), "apiVersion: v1\n")
	var out bytes.Buffer
	if err := runStateMigrate(&out, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ailloy.lock")); err != nil {
		t.Errorf("lock moved without opt-in: %v", err)
	}
	if !strings.Contains(out.String(), projectstate.EnvRecordsOutOfTree) {
		t.Errorf("output should mention the opt-in; got %q", out.String())
	}
}

// Given state for this project, When `ailloy state list` runs, Then it shows
// the project root next to its state dir.
func TestStateList_ShowsRecordedProjects(t *testing.T) {
	dir := stateTestProject(t)
	if err := os.MkdirAll(projectStateDir(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := projectstate.Record("."); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runStateList(&out); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(dir)
	if !strings.Contains(out.String(), real) || !strings.Contains(out.String(), projectStateDir()) {
		t.Errorf("state list missing project %q / dir %q:\n%s", real, projectStateDir(), out.String())
	}
}

func TestSkipsStateHooks(t *testing.T) {
	for name, want := range map[string]bool{"help": true, "completion": true, "__complete": true, "cast": false} {
		if got := skipsStateHooks(name); got != want {
			t.Errorf("skipsStateHooks(%q) = %v, want %v", name, got, want)
		}
	}
}
