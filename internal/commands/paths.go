package commands

import (
	"os"
	"path/filepath"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

// projectStateDir returns the current project's out-of-tree state dir. It
// lives under ~/.ailloy/projects/ and holds the bookkeeping ailloy can
// rebuild: install state and installed ores/ingots.
func projectStateDir() string {
	return projectstate.Dir()
}

// projectFluxDir returns the directory holding the current project's
// persisted flux values.
func projectFluxDir() string {
	return projectstate.FluxDir()
}

// projectLockPath returns the current project's lock path (in its state dir).
func projectLockPath() string {
	return foundry.ProjectLockPath()
}

// projectManifestPath returns the current project's installed-manifest path
// (in its state dir).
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
