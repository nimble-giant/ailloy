package commands

import (
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
	"github.com/nimble-giant/ailloy/pkg/styles"
	"github.com/spf13/cobra"
)

var stateCmd = &cobra.Command{
	Use:   "state",
	Short: "Locate ailloy's per-project bookkeeping",
	Long: `Locate ailloy's per-project bookkeeping.

Ailloy splits what it tracks for a project in two:

  records       installed.yaml, ailloy.lock and persisted project flux. These
                make a project reproducible for teammates and CI, so they stay
                in the project (.ailloy/installed.yaml, .ailloy/flux/,
                ./ailloy.lock) where you can commit them.
  rebuildable   install state (state.yaml) and the ores/ingots ailloy
                downloaded. Ailloy can rebuild these, so they live outside the
                project tree, under ~/.ailloy/projects/<project>-<hash>/.

Only a mold's rendered output is ever written to the project otherwise.

Set AILLOY_PROJECT_STATE=all to move the records out of the project tree too.
Existing records keep being used where they are until you run
'ailloy state migrate'.

Set AILLOY_PROJECT_STATE_DIR to override where out-of-tree state lives; a
relative value resolves against the project root.

Available subcommands:
  path       Print this project's out-of-tree state directory
  list       List every project with ailloy state
  migrate    Move legacy in-project bookkeeping into the state directory`,
}

var statePathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print this project's state directory",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, _ []string) error { return runStatePath(cmd.OutOrStdout()) },
}

var stateListCmd = &cobra.Command{
	Use:   "list",
	Short: "List every project with ailloy state",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, _ []string) error { return runStateList(cmd.OutOrStdout()) },
}

var stateMigrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Move legacy in-project bookkeeping into the state directory",
	Long: `Move legacy in-project bookkeeping into the state directory.

Moves .ailloy/{state.yaml,ores,ingots} out of the project. Every ailloy
command already does this on startup, except for files git tracks: those are
left alone until you run this command, so nothing turns a committed file into
a deletion on its own.

With AILLOY_PROJECT_STATE=all it also moves the record files
(.ailloy/installed.yaml, .ailloy/flux and ailloy.lock). No other command ever
moves them.

Either way it warns first about anything git tracks, and files already present
in the state directory are never overwritten.`,
	Args: cobra.NoArgs,
	Run:  func(cmd *cobra.Command, _ []string) { runStateMigrate(cmd.OutOrStdout()) },
}

func init() {
	rootCmd.AddCommand(stateCmd)
	stateCmd.AddCommand(statePathCmd, stateListCmd, stateMigrateCmd)
}

func runStatePath(w io.Writer) error {
	dir, err := filepath.Abs(projectStateDir())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, dir)
	return err
}

func runStateList(w io.Writer) error {
	projects, err := projectstate.List()
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		_, err := fmt.Fprintln(w, "No project state recorded yet.")
		return err
	}
	for _, p := range projects {
		root := p.Root
		if root == "" {
			root = "(unknown project)"
		}
		if _, err := fmt.Fprintf(w, "%s\n  %s\n", root, p.Dir); err != nil {
			return err
		}
	}
	return nil
}

// skipsStateHooks reports whether a command should run without touching
// project state (shell completion and help).
func skipsStateHooks(name string) bool {
	switch name {
	case "help", "completion", "__complete", "__completeNoDesc":
		return true
	}
	return false
}

// migrateProjectState moves legacy rebuildable state out of the project tree
// and prints a short notice to w. Failures are reported, never fatal.
//
// Two things it will not move. Record files, which are usually committed:
// relocating those is an explicit `ailloy state migrate`. And anything git
// tracks, so no command turns a file someone committed into a deletion in
// their working tree on its own.
func migrateProjectState(w io.Writer) {
	pending := projectstate.Pending(".", false)
	if len(pending) == 0 {
		return
	}
	res, err := projectstate.Migrate(".", false, gitTracked(".", pending))
	reportMigration(w, res, err)
	if len(res.Skipped) > 0 {
		it, deletion := plural(len(res.Skipped))
		_, _ = fmt.Fprintln(w, "Left "+strings.Join(res.Skipped, ", ")+
			" in place: git tracks "+it+", so moving "+it+" would show up as "+deletion+". Run "+
			styles.CodeStyle.Render("ailloy state migrate")+" to move "+it+" anyway.")
	}
}

// runStateMigrate performs the explicit migration. It moves git-tracked files
// too — that is what makes it explicit — and also relocates the record files
// when the user opted into AILLOY_PROJECT_STATE=all.
func runStateMigrate(w io.Writer) {
	includeRecords := projectstate.CurrentMode() == projectstate.ModeAll
	records := projectstate.LegacyRecords(".")
	if tracked := gitTracked(".", projectstate.Pending(".", includeRecords)); len(tracked) > 0 {
		it, deletion := plural(len(tracked))
		_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+
			"git tracks "+strings.Join(tracked, ", ")+"; moving "+it+
			" out of the project will show up as "+deletion)
	}
	res, err := projectstate.Migrate(".", includeRecords, nil)
	reportMigration(w, res, err)
	if !includeRecords && len(records) > 0 {
		_, _ = fmt.Fprintln(w, "Kept "+strings.Join(records, ", ")+
			" in the project so they can be committed; set "+
			styles.CodeStyle.Render(projectstate.EnvMode+"=all")+" to move them out too.")
	}
}

// plural returns the pronoun and "deletion" noun to use for n paths.
func plural(n int) (string, string) {
	if n > 1 {
		return "them", "deletions"
	}
	return "it", "a deletion"
}

func reportMigration(w io.Writer, res projectstate.MigrationResult, err error) {
	if len(res.Moved) > 0 {
		_, _ = fmt.Fprintln(w, styles.InfoStyle.Render("Moved ailloy bookkeeping out of this project: ")+
			strings.Join(res.Moved, ", ")+" → "+styles.CodeStyle.Render(res.Dir))
	}
	if len(res.Conflicts) > 0 {
		_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+
			"left legacy "+strings.Join(res.Conflicts, ", ")+" in place; "+res.Dir+" already has them")
	}
	if err != nil {
		_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+"migrating ailloy state: "+err.Error())
	}
}

// warnInvalidStateMode reports an AILLOY_PROJECT_STATE value ailloy does not
// understand, so a typo does not silently fall back to the default layout.
func warnInvalidStateMode(w io.Writer) {
	raw, bad := projectstate.InvalidMode()
	if !bad {
		return
	}
	_, _ = fmt.Fprintf(w, "%s%s=%q is not a known mode (split, all); using split\n",
		styles.WarningStyle.Render("warning: "), projectstate.EnvMode, raw)
}

// gitTracked returns the subset of project-relative paths that git tracks.
// Returns nil when git is unavailable or the project is not a repository.
func gitTracked(projectRoot string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"-C", projectRoot, "ls-files", "-z", "--"}, paths...)
	out, err := exec.Command("git", args...).Output() // #nosec G204 -- fixed subcommand, paths come from ailloy's own layout
	if err != nil {
		return nil
	}
	var tracked []string
	for _, p := range paths {
		for _, listed := range strings.Split(string(out), "\x00") {
			if listed == "" {
				continue
			}
			listed = filepath.FromSlash(listed)
			if listed == p || strings.HasPrefix(listed, p+string(filepath.Separator)) {
				tracked = append(tracked, p)
				break
			}
		}
	}
	return tracked
}
