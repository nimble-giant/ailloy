// Package projectstate locates ailloy's per-project bookkeeping.
//
// Ailloy's bookkeeping splits in two:
//
//   - Rebuildable state — install state (state.yaml) and the ores/ingots
//     ailloy downloaded for the project. Nothing is lost by deleting it, so it
//     lives outside the project tree, in the user's global ailloy directory:
//
//     ~/.ailloy/projects/<project-name>-<hash>/
//
//   - Record files — the installed manifest (installed.yaml), ailloy.lock and
//     persisted project flux. These are what makes a project reproducible for
//     teammates and CI, so they stay in the project, where they can be
//     committed: .ailloy/installed.yaml, .ailloy/flux/ and ./ailloy.lock.
//
// <hash> is derived from the project's absolute path, so each checkout gets
// its own state dir and the same checkout always maps to the same one. A
// project.yaml file inside records the project root so the dirs stay
// discoverable (`ailloy state list`).
//
// Two env vars adjust this:
//
//   - AILLOY_PROJECT_STATE_DIR overrides where out-of-tree state lives. A
//     relative value resolves against the project root, so ".ailloy" keeps
//     rebuildable state in the project too.
//   - AILLOY_PROJECT_STATE=all moves the record files out of the tree as well,
//     for users who want nothing of ailloy's in the project. Record files
//     already in the project keep being used until `ailloy state migrate`
//     relocates them, so turning this on never orphans a committed lock.
package projectstate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

const (
	// EnvDir overrides the directory out-of-tree state lives in.
	EnvDir = "AILLOY_PROJECT_STATE_DIR"
	// EnvMode selects how much bookkeeping leaves the project tree.
	EnvMode = "AILLOY_PROJECT_STATE"
	// LegacyDirName is the in-project ailloy directory. Record files still
	// live here; rebuildable state moved to the user's global ailloy
	// directory.
	LegacyDirName = ".ailloy"
	// LegacyLockFileName is the lock file name at the project root.
	LegacyLockFileName = "ailloy.lock"
	// ManifestFileName is the installed manifest's file name.
	ManifestFileName = "installed.yaml"
	// FluxDirName is the directory holding persisted flux values.
	FluxDirName = "flux"

	projectsSubdir = "projects"
	metaFileName   = "project.yaml"
)

// Mode says which of ailloy's bookkeeping leaves the project tree.
type Mode string

const (
	// ModeSplit, the default, moves only rebuildable state out of the
	// project and keeps the record files in it.
	ModeSplit Mode = "split"
	// ModeAll moves the record files out of the project tree too.
	ModeAll Mode = "all"
)

// rebuildableItems are the entries under .ailloy/ that ailloy can rebuild and
// therefore always keeps out of the project tree.
var rebuildableItems = []string{"state.yaml", "ores", "ingots"}

// recordItems are the entries under .ailloy/ that make a project
// reproducible. They stay in the project unless Mode is ModeAll.
var recordItems = []string{ManifestFileName, FluxDirName}

// CurrentMode returns the configured mode. An unset or unrecognized EnvMode
// yields ModeSplit; see InvalidMode to report a typo.
func CurrentMode() Mode {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(EnvMode)), string(ModeAll)) {
		return ModeAll
	}
	return ModeSplit
}

// InvalidMode returns the raw EnvMode value when it is set to something that
// is neither "split" nor "all", so callers can warn instead of silently
// falling back to the default.
func InvalidMode() (string, bool) {
	raw := strings.TrimSpace(os.Getenv(EnvMode))
	if raw == "" {
		return "", false
	}
	switch strings.ToLower(raw) {
	case string(ModeSplit), string(ModeAll):
		return "", false
	}
	return raw, true
}

// Dir returns the state dir for the project rooted at the current working
// directory.
func Dir() string { return DirFor(".") }

// DirFor returns the state dir for the project rooted at projectRoot. When
// the home directory cannot be resolved it falls back to the legacy
// in-project dir so ailloy keeps working.
func DirFor(projectRoot string) string {
	if v := os.Getenv(EnvDir); v != "" {
		if filepath.IsAbs(v) {
			return v
		}
		return filepath.Join(projectRoot, v)
	}
	base, err := ProjectsRoot()
	if err != nil {
		return filepath.Join(projectRoot, LegacyDirName)
	}
	return filepath.Join(base, Key(canonical(projectRoot)))
}

// ProjectsRoot returns ~/.ailloy/projects, the parent of every per-project
// state dir.
func ProjectsRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, LegacyDirName, projectsSubdir), nil
}

// Key returns the state-dir name for an absolute project root: a readable
// project name plus a short hash of the full path for uniqueness.
func Key(absRoot string) string {
	sum := sha256.Sum256([]byte(absRoot))
	return sanitize(filepath.Base(absRoot)) + "-" + hex.EncodeToString(sum[:6])
}

func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" {
		return "project"
	}
	return s
}

// canonical returns the absolute, symlink-resolved form of path so the same
// checkout always hashes to the same key.
func canonical(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// ManifestPath returns the installed-manifest path for the project rooted at
// the current working directory.
func ManifestPath() string { return ManifestPathFor(".") }

// ManifestPathFor returns the installed-manifest path for projectRoot.
func ManifestPathFor(projectRoot string) string {
	return recordPath(projectRoot, filepath.Join(projectRoot, LegacyDirName, ManifestFileName), ManifestFileName)
}

// FluxDir returns the persisted-project-flux directory for the project rooted
// at the current working directory.
func FluxDir() string { return FluxDirFor(".") }

// FluxDirFor returns the persisted-project-flux directory for projectRoot.
func FluxDirFor(projectRoot string) string {
	return recordPath(projectRoot, filepath.Join(projectRoot, LegacyDirName, FluxDirName), FluxDirName)
}

// LockPath returns the ailloy.lock path for the project rooted at the current
// working directory.
func LockPath() string { return LockPathFor(".") }

// LockPathFor returns the ailloy.lock path for projectRoot.
func LockPathFor(projectRoot string) string {
	return recordPath(projectRoot, filepath.Join(projectRoot, LegacyLockFileName), LegacyLockFileName)
}

// recordPath resolves one record file. It stays at inProject unless Mode is
// ModeAll, which puts it under the state dir as name.
//
// Under ModeAll a record that is still in the project is used where it is:
// the mode changes where new records are written, it never relocates existing
// ones. Only `ailloy state migrate` moves them, so switching the mode on
// cannot orphan a committed lock.
func recordPath(projectRoot, inProject, name string) string {
	if CurrentMode() != ModeAll {
		return inProject
	}
	managed := filepath.Join(DirFor(projectRoot), name)
	if pathExists(managed) || !pathExists(inProject) {
		return managed
	}
	return inProject
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

type meta struct {
	Root string `yaml:"root"`
}

// Record writes project.yaml (the project root) into the project's state dir
// when that dir exists. It never creates a state dir on its own.
func Record(projectRoot string) error {
	dir := DirFor(projectRoot)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	return writeMeta(dir, canonical(projectRoot))
}

func writeMeta(dir, root string) error {
	path := filepath.Join(dir, metaFileName)
	if existing, ok := readMeta(dir); ok && existing == root {
		return nil
	}
	data, err := yaml.Marshal(meta{Root: root})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644) // #nosec G306 -- non-secret bookkeeping
}

func readMeta(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, metaFileName)) // #nosec G304 -- fixed name under the state dir
	if err != nil {
		return "", false
	}
	var m meta
	if err := yaml.Unmarshal(data, &m); err != nil || m.Root == "" {
		return "", false
	}
	return m.Root, true
}

// RootFor returns the project root recorded in stateDir's project.yaml.
func RootFor(stateDir string) (string, bool) { return readMeta(stateDir) }

// Project is one known per-project state dir.
type Project struct {
	Root string // project root recorded in project.yaml ("" if unknown)
	Dir  string // the state dir
}

// List returns every per-project state dir under ProjectsRoot, sorted by root.
func List() ([]Project, error) {
	base, err := ProjectsRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []Project
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		root, _ := readMeta(dir)
		out = append(out, Project{Root: root, Dir: dir})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Root != out[j].Root {
			return out[i].Root < out[j].Root
		}
		return out[i].Dir < out[j].Dir
	})
	return out, nil
}

// MigrationResult reports what Migrate did, as project-relative paths.
type MigrationResult struct {
	Dir       string   // destination state dir
	Moved     []string // legacy paths moved into Dir
	Conflicts []string // legacy paths left in place because Dir already had them
	Skipped   []string // legacy paths the caller asked to leave alone
}

// migrationItem is one legacy path and where it would move to.
type migrationItem struct{ rel, src, dst string }

func rebuildableMigrationItems(projectRoot string) []migrationItem {
	dest := DirFor(projectRoot)
	legacyDir := filepath.Join(projectRoot, LegacyDirName)
	items := make([]migrationItem, 0, len(rebuildableItems))
	for _, name := range rebuildableItems {
		items = append(items, migrationItem{
			rel: filepath.Join(LegacyDirName, name),
			src: filepath.Join(legacyDir, name),
			dst: filepath.Join(dest, name),
		})
	}
	return items
}

func recordMigrationItems(projectRoot string) []migrationItem {
	dest := DirFor(projectRoot)
	legacyDir := filepath.Join(projectRoot, LegacyDirName)
	items := make([]migrationItem, 0, len(recordItems)+1)
	for _, name := range recordItems {
		items = append(items, migrationItem{
			rel: filepath.Join(LegacyDirName, name),
			src: filepath.Join(legacyDir, name),
			dst: filepath.Join(dest, name),
		})
	}
	return append(items, migrationItem{
		rel: LegacyLockFileName,
		src: filepath.Join(projectRoot, LegacyLockFileName),
		dst: filepath.Join(dest, LegacyLockFileName),
	})
}

// pendingItems returns the legacy entries Migrate would consider moving.
func pendingItems(projectRoot string, includeRecords bool) []migrationItem {
	if inHome(projectRoot) {
		return nil
	}
	items := rebuildableMigrationItems(projectRoot)
	if includeRecords {
		items = append(items, recordMigrationItems(projectRoot)...)
	}
	var out []migrationItem
	for _, it := range items {
		if pathExists(it.src) && canonical(it.src) != canonical(it.dst) {
			out = append(out, it)
		}
	}
	return out
}

func relsOf(items []migrationItem) []string {
	if len(items) == 0 {
		return nil
	}
	rels := make([]string, 0, len(items))
	for _, it := range items {
		rels = append(rels, it.rel)
	}
	return rels
}

// Pending returns the legacy in-project paths Migrate would move, as
// project-relative paths. Callers use it to check those paths against git
// before anything is touched — and to skip the check entirely, git subprocess
// included, when there is nothing to migrate.
func Pending(projectRoot string, includeRecords bool) []string {
	return relsOf(pendingItems(projectRoot, includeRecords))
}

// LegacyRecords returns the record files that still live in the project tree,
// as project-relative paths.
func LegacyRecords(projectRoot string) []string {
	if inHome(projectRoot) {
		return nil
	}
	var out []string
	for _, it := range recordMigrationItems(projectRoot) {
		if pathExists(it.src) && canonical(it.src) != canonical(it.dst) {
			out = append(out, it.rel)
		}
	}
	return out
}

// Migrate moves legacy in-project bookkeeping into the project's state dir.
//
// Rebuildable state (.ailloy/{state.yaml,ores,ingots}) always moves. The
// record files (.ailloy/installed.yaml, .ailloy/flux, ailloy.lock) move only
// when includeRecords is set: most projects commit them, so relocating them is
// an explicit `ailloy state migrate`, never a side effect of running some
// other command.
//
// Paths listed in skip are left where they are and reported as Skipped; the
// CLI passes the git-tracked ones so no command turns a committed file into a
// deletion on its own. Existing destination entries are never overwritten;
// those legacy entries stay put and are reported as conflicts. Anything else
// in .ailloy/ is left alone, and the dir is removed once empty. Entries
// already at their destination (AILLOY_PROJECT_STATE_DIR=.ailloy) are skipped.
func Migrate(projectRoot string, includeRecords bool, skip []string) (MigrationResult, error) {
	dest := DirFor(projectRoot)
	res := MigrationResult{Dir: dest}

	skipped := make(map[string]bool, len(skip))
	for _, rel := range skip {
		skipped[rel] = true
	}

	// pendingItems returns nothing in the home directory, where ~/.ailloy
	// and ~/ailloy.lock are the GLOBAL state, not a legacy project layout.
	for _, it := range pendingItems(projectRoot, includeRecords) {
		if skipped[it.rel] {
			res.Skipped = append(res.Skipped, it.rel)
			continue
		}
		if pathExists(it.dst) {
			res.Conflicts = append(res.Conflicts, it.rel)
			continue
		}
		if err := os.MkdirAll(dest, 0o750); err != nil { // #nosec G301
			return res, fmt.Errorf("creating state dir: %w", err)
		}
		if err := move(it.src, it.dst); err != nil {
			return res, fmt.Errorf("moving %s: %w", it.rel, err)
		}
		res.Moved = append(res.Moved, it.rel)
	}

	if len(res.Moved) > 0 {
		if err := writeMeta(dest, canonical(projectRoot)); err != nil {
			return res, fmt.Errorf("recording project root: %w", err)
		}
		_ = os.Remove(filepath.Join(projectRoot, LegacyDirName)) // only succeeds when empty
	}
	return res, nil
}

// inHome reports whether projectRoot is the user's home directory, where
// ~/.ailloy holds global rather than per-project state.
func inHome(projectRoot string) bool {
	home, err := os.UserHomeDir()
	return err == nil && canonical(home) == canonical(projectRoot)
}

// move renames src to dst, falling back to copy+remove across filesystems.
func move(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750) // #nosec G301
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- migrating ailloy's own files
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, info.Mode().Perm()) // #nosec G304
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
