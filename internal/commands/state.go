package commands

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
	"github.com/nimble-giant/ailloy/pkg/styles"
	"github.com/spf13/cobra"
)

var stateMigrateYes bool

var stateCmd = &cobra.Command{
	Use:   "state",
	Short: "Locate ailloy's per-project bookkeeping",
	Long: `Locate ailloy's per-project bookkeeping.

Ailloy keeps rebuildable bookkeeping (installed ores and ingots, install
state) outside the project tree, under ~/.ailloy/projects/<project>-<hash>/.

Record files stay in the project by default, because teams commit them for
reproducible casts: .ailloy/installed.yaml, ailloy.lock and .ailloy/flux/.
Set AILLOY_RECORDS_OUT_OF_TREE=1 to keep those in the state directory too, so
only a mold's rendered output lands in your project.

Set AILLOY_PROJECT_STATE_DIR to move the state directory; a relative value
resolves against the project root.

Available subcommands:
  path       Print this project's state directory
  list       List every project with ailloy state
  migrate    Move in-project bookkeeping into the state directory`,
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
	Short: "Move in-project bookkeeping into the state directory",
	Long: `Move in-project bookkeeping into the state directory.

Moves .ailloy/{state.yaml,ores,ingots} out of the project. With
AILLOY_RECORDS_OUT_OF_TREE=1 it also moves the record files
(.ailloy/installed.yaml, .ailloy/flux and ailloy.lock).

Every ailloy command already moves rebuildable files that git does not track.
This command is the only thing that moves record files or git-tracked files.
When any of them are tracked by git it lists them and stops; re-run with --yes
to move them anyway (they then show up as deletions in git). Files already
present in the state directory are never overwritten.`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runStateMigrate(cmd.OutOrStdout(), stateMigrateYes)
	},
}

func init() {
	rootCmd.AddCommand(stateCmd)
	stateCmd.AddCommand(statePathCmd, stateListCmd, stateMigrateCmd)
	stateMigrateCmd.Flags().BoolVarP(&stateMigrateYes, "yes", "y", false, "move files even when git tracks them")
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

// runStateMigrate is `ailloy state migrate`. Git-tracked files are moved only
// with yes; without it they are listed and the command fails before moving
// anything.
func runStateMigrate(w io.Writer, yes bool) error {
	opts := projectstate.MigrateOptions{Records: projectstate.RecordsOutOfTree()}
	if !yes {
		dry := opts
		dry.DryRun = true
		plan, err := projectstate.MigrateLegacy(".", dry)
		if err != nil {
			return err
		}
		if len(plan.Tracked) > 0 {
			_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+
				"git tracks "+strings.Join(plan.Tracked, ", ")+
				"; moving them out of the project shows them as deletions in git, and teammates and CI lose them.")
			return fmt.Errorf("nothing moved; re-run with --yes to move git-tracked files")
		}
	}
	opts.IncludeTracked = yes
	res, err := projectstate.MigrateLegacy(".", opts)
	if len(res.Tracked) > 0 {
		_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+
			"moving git-tracked "+strings.Join(res.Tracked, ", ")+"; commit their removal or restore them with git.")
	}
	reportMigration(w, res, err)
	if len(res.Moved) == 0 && len(res.Conflicts) == 0 && err == nil {
		_, _ = fmt.Fprintln(w, "Nothing to migrate.")
	}
	if !opts.Records {
		if recs := inProjectRecords(); len(recs) > 0 {
			_, _ = fmt.Fprintln(w, "Kept record files in the project: "+strings.Join(recs, ", ")+
				" (set "+projectstate.EnvRecordsOutOfTree+"=1 to move them too).")
		}
	}
	return err
}

// migrateProjectState runs on every command's startup. It moves rebuildable
// bookkeeping (.ailloy/{state.yaml,ores,ingots}) that git does not track into
// the state dir, and never moves record files or tracked files. When records
// are opted out of the tree but still sit in the project, it points at
// `ailloy state migrate`. Failures are reported, never fatal.
func migrateProjectState(w io.Writer) {
	res, err := projectstate.MigrateLegacy(".", projectstate.MigrateOptions{})
	reportMigration(w, res, err)
	if projectstate.RecordsOutOfTree() {
		if recs := projectstate.LegacyRecords("."); len(recs) > 0 {
			_, _ = fmt.Fprintln(w, styles.WarningStyle.Render("warning: ")+
				projectstate.EnvRecordsOutOfTree+" is set but "+strings.Join(recs, ", ")+
				" still live in the project and are ignored; run "+styles.CodeStyle.Render("ailloy state migrate")+" to move them.")
		}
	}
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

// inProjectRecords lists the record files present in the project tree.
func inProjectRecords() []string {
	var out []string
	for _, rel := range []string{filepath.Join(projectstate.LegacyDirName, "installed.yaml"), filepath.Join(projectstate.LegacyDirName, "flux"), projectstate.LegacyLockFileName} {
		if _, err := os.Lstat(rel); err == nil {
			out = append(out, rel)
		}
	}
	return out
}
