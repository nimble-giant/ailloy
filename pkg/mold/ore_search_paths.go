package mold

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nimble-giant/ailloy/pkg/projectstate"
)

// BuildDefaultOreSearchPaths returns the canonical ore-search-path order used
// by the cast pipeline (and any other consumer that wants to mirror it):
//
//  1. mold-local — ores under the mold's own filesystem at "ores/".
//     Highest priority; keys here shadow project/global ores of the same
//     namespace.
//  2. project — ores installed for the current project under
//     "<project state dir>/ores" (~/.ailloy/projects/<project>/ores).
//     Honored even when the caller is doing a global cast, because users
//     may have project-installed ores they want to layer in.
//     Legacy in-project ores under "./.ailloy/ores" follow as
//     "project-legacy", for ores that were not moved to the state dir.
//  3. global — ores installed into the user's home directory under
//     ".ailloy/ores". Lowest priority; only contributes namespaces not
//     already provided by mold-local or project. Skipped if the home dir
//     cannot be determined.
//
// Lower-priority entries only contribute ore namespaces not already seen,
// mirroring how flux defaults are layered.
//
// The global flag is currently unused — it does not change the search-path
// order. It is kept on the signature so callers can express intent and so a
// future change (e.g. global cast skips project ores for strict isolation)
// can land without re-threading every call site.
func BuildDefaultOreSearchPaths(moldFS fs.FS, global bool) []OreSearchPath {
	paths := []OreSearchPath{
		{Name: "mold-local", FS: moldFS, Root: "ores"},
	}
	if stateDir := projectstate.Dir(); stateDir != "" {
		paths = append(paths, OreSearchPath{
			Name: "project",
			FS:   os.DirFS(stateDir),
			Root: "ores",
		})
	}
	// Legacy in-project ores (./.ailloy/ores) that were not moved to the
	// state dir, e.g. because git tracks them.
	if cwd, err := os.Getwd(); err == nil {
		legacy := filepath.Join(cwd, projectstate.LegacyDirName)
		if filepath.Clean(legacy) != filepath.Clean(absPath(projectstate.Dir())) {
			paths = append(paths, OreSearchPath{
				Name: "project-legacy",
				FS:   os.DirFS(cwd),
				Root: projectstate.LegacyDirName + "/ores",
			})
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, OreSearchPath{
			Name: "global",
			FS:   os.DirFS(home),
			Root: ".ailloy/ores",
		})
	}
	_ = global // currently only affects install-dir, not search-path order
	return paths
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}
