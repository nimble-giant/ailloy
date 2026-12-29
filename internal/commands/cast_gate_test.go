package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/mold"
)

// Given a --global root where ci -> .github and .github/skills -> workflows,
// and a working directory with no links
// When castableFiles checks files against that root
// Then it refuses a file through ci/, naming the dest before the prefix, and
// an AgentTarget file through skills/; it joins the prefix only after the
// check; and without workflows it refuses every file under a root it cannot
// resolve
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
	t.Chdir(t.TempDir())

	_, err := castableFiles([]mold.ResolvedFile{{SrcPath: "e.yml", DestPath: "ci/workflows/e.yml"}}, false, home)
	if err == nil || !strings.Contains(err.Error(), "refusing to write ci/workflows/e.yml:") {
		t.Errorf("global: err = %v, want a refusal naming the pre-prefix dest", err)
	}

	_, err = castableFiles([]mold.ResolvedFile{{SrcPath: "s/run.yml", DestPath: ".github/skills/s/run.yml", AgentTarget: true}}, false, home)
	if err == nil {
		t.Error("AgentTarget file through .github/skills -> workflows was not refused")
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
