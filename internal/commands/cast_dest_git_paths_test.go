package commands

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/blanks"
	"github.com/nimble-giant/ailloy/pkg/mold"
	"github.com/nimble-giant/ailloy/pkg/plugin"
	"github.com/nimble-giant/ailloy/pkg/smelt"
)

// Given a mold that maps a file into .git
// When temper, smelt (tar and binary), the plugin generator and the plugin
// casts process it
// Then each fails with the resolver's refusal naming the dest, and the ones
// that package leave nothing behind
func TestGitDirDest_IsRefusedByTemperSmeltAndPluginPaths(t *testing.T) {
	const dest = ".git/hooks/pre-commit"
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	moldDir := writeDestMold(t, map[string]string{"docs/guide.md": "docs/guide.md", "hooks/pre-commit": dest})
	refused := func(t *testing.T, msg string) {
		t.Helper()
		if !strings.Contains(msg, "opens .git") || !strings.Contains(msg, strconv.Quote(dest)) {
			t.Fatalf("got %q, want the resolver's refusal naming %q", msg, dest)
		}
	}
	errText := func(err error) string {
		if err == nil {
			return "<nil>"
		}
		return err.Error()
	}
	absentOrEmpty := func(t *testing.T, dir string) {
		t.Helper()
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return
		}
		if got := writtenFiles(t, dir); len(got) != 0 {
			t.Errorf("left %v in %s", got, dir)
		}
	}
	reader := func(t *testing.T) *blanks.MoldReader {
		t.Helper()
		r, err := blanks.NewMoldReaderFromPath(moldDir)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	t.Run("temper", func(t *testing.T) {
		var errs []string
		for _, d := range mold.Temper(os.DirFS(moldDir)).Diagnostics {
			if d.Severity == mold.SeverityError {
				errs = append(errs, d.Message)
			}
		}
		refused(t, strings.Join(errs, "\n"))
		if err := runTemper(temperCmd, []string{moldDir}); err == nil {
			t.Error("runTemper = nil, want an error")
		}
	})
	t.Run("temper --assay render", func(t *testing.T) {
		refused(t, errText(runTemperLint(moldDir)))
	})
	t.Run("smelt tar", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "out")
		_, _, err := smelt.PackageTarball(moldDir, out)
		refused(t, errText(err))
		absentOrEmpty(t, out)
	})
	t.Run("smelt binary", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "out")
		_, _, err := smelt.PackageBinary(moldDir, out)
		refused(t, errText(err))
		absentOrEmpty(t, out)
	})
	t.Run("plugin generate", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "plugin")
		g := plugin.NewGenerator(out, reader(t))
		g.Config = &plugin.Config{Name: "dest-probe", Version: "1.0.0"}
		refused(t, errText(g.Generate()))
		absentOrEmpty(t, out)
	})
	t.Run("cast --claude-plugin", func(t *testing.T) {
		resetCastFlags()
		castClaudePluginFlag = true
		t.Cleanup(resetCastFlags)
		project := t.TempDir()
		t.Chdir(project)
		refused(t, errText(castClaudePlugin(reader(t), "")))
		absentOrEmpty(t, filepath.Join(project, ".claude"))
	})
	t.Run("CastMold plugin branch", func(t *testing.T) {
		project := t.TempDir()
		t.Chdir(project)
		_, err := CastMold(t.Context(), moldDir, CastOptions{ClaudePlugin: true})
		refused(t, errText(err))
		absentOrEmpty(t, filepath.Join(project, ".claude"))
	})
}
