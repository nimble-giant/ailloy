package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

func stateTestProject(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(projectstate.EnvDir, "")
	t.Setenv(projectstate.EnvMode, "")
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
