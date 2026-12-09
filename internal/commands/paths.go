package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

// projectStateDir returns the current project's state dir. It lives under
// ~/.ailloy/projects/, outside the project tree, and holds the rebuildable
// bookkeeping (installed ores/ingots, install state). Record files (manifest,
// lock, project flux) join it only with AILLOY_RECORDS_OUT_OF_TREE.
func projectStateDir() string {
	return projectstate.Dir()
}

// removeLegacyArtifact removes a project-scope ore or ingot still installed
// under the legacy in-project .ailloy/<kinds>/<name>, when that differs from
// the state dir.
func removeLegacyArtifact(kinds, name string) error {
	if filepath.Clean(projectstate.LegacyDirName) == filepath.Clean(projectStateDir()) {
		return nil
	}
	dir := filepath.Join(projectstate.LegacyDirName, kinds, name)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing %s: %w", dir, err)
	}
	return nil
}

// projectLockPath returns the current project's lock path.
func projectLockPath() string {
	return foundry.ProjectLockPath()
}

// projectManifestPath returns the current project's installed-manifest path.
func projectManifestPath() string {
	return foundry.ProjectManifestPath()
}

// globalLockPath returns the lock path under the user's home directory.
// Mirrors `cast --global`'s install location. Returns "" if the home directory
// cannot be resolved — callers treat that as "no lock," avoiding a silent fall
// back to a relative path that could accidentally read or write the project's
// lock during a global cast.
func globalLockPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, foundry.LockFileName)
}

// globalManifestPath returns the installed-manifest path under the user's home.
// Returns "" if the home directory cannot be resolved.
func globalManifestPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, foundry.InstalledManifestPath)
}

// lockPathFor returns the project or global lock path based on the global flag.
func lockPathFor(global bool) string {
	if global {
		return globalLockPath()
	}
	return projectLockPath()
}

// manifestPathFor returns the project or global manifest path based on the global flag.
func manifestPathFor(global bool) string {
	if global {
		return globalManifestPath()
	}
	return projectManifestPath()
}
