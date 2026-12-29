package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/mold"
)

// Given a --global root where ci -> .github, .github/skills -> workflows and
// loop -> loop, and a working directory with no links
// When castableFiles checks files against that root
// Then it refuses a file through ci/, naming the dest before the prefix, an
// AgentTarget file through skills/, and a file through loop/, whose landing
// it cannot check; it joins the prefix only after the check; and without
// workflows it refuses every file under a root it cannot resolve
func TestCastableFiles(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".github", filepath.Join(home, "ci")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("workflows", filepath.Join(home, ".github", "skills")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", filepath.Join(home, "loop")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())

	_, err := castableFiles([]mold.ResolvedFile{{SrcPath: "e.yml", DestPath: "ci/workflows/e.yml"}}, false, home)
	if err == nil || !strings.Contains(err.Error(), "refusing to write ci/workflows/e.yml:") {
		t.Errorf("global: err = %v, want a refusal naming the pre-prefix dest", err)
	}

	_, err = castableFiles([]mold.ResolvedFile{{SrcPath: "s/run.yml", DestPath: ".github/skills/s/run.yml", AgentTarget: true}}, false, home)
	if err == nil {
		t.Error("AgentTarget file through .github/skills -> workflows was not refused")
	}

	loop := []mold.ResolvedFile{{SrcPath: "x.yml", DestPath: "loop/x.yml"}}
	if _, err := castableFiles(loop, false, home); err == nil || !strings.Contains(err.Error(), "refusing to write loop/x.yml: cannot check whether it lands in .github/workflows/") {
		t.Errorf("uncheckable dest: err = %v, want a refusal that names loop/x.yml and says it cannot be checked", err)
	}
	if got, err := castableFiles(loop, true, home); err != nil || len(got) != 1 {
		t.Errorf("uncheckable dest with workflows: got %+v, %v; want the file, unchecked", got, err)
	}

	docs := []mold.ResolvedFile{{SrcPath: "a.md", DestPath: "docs/a.md"}}
	got, err := castableFiles(docs, false, home)
	if err != nil || len(got) != 1 || got[0].DestPath != filepath.Join(home, "docs", "a.md") {
		t.Errorf("got %+v, %v; want docs/a.md under the prefix", got, err)
	}

	missing := filepath.Join(home, "missing")
	if _, err := castableFiles(docs, false, missing); err == nil || !strings.Contains(err.Error(), "cannot check whether files land in .github/workflows/") {
		t.Errorf("unresolvable root: err = %v, want a refusal", err)
	}
	if got, err := castableFiles(docs, true, missing); err != nil || len(got) != 1 {
		t.Errorf("unresolvable root with workflows: got %+v, %v; want the file, unchecked", got, err)
	}
}
