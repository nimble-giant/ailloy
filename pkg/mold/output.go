package mold

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// reservedDirs are top-level directories excluded from auto-discovery
// when output is absent or uses the string (parent) form.
var reservedDirs = map[string]bool{
	"ingots": true,
	"deps":   true, // smelt-embedded dep tree; internal to the binary, not mold content
}

// reservedRootFiles are root-level files excluded from auto-discovery
// when output is absent or uses the string (parent) form.
//
// These are mold metadata files that describe the mold itself rather than
// content to install into the target project. Files starting with "." are
// also excluded by convention (see discoverRootFiles).
//
// Any root-level file NOT in this list (e.g. AGENTS.md) will be
// auto-discovered and installed to the project root. Mold authors can
// also use the map output form to explicitly control root file mapping
// regardless of this list.
var reservedRootFiles = map[string]bool{
	"mold.yaml":         true, // mold manifest
	"flux.yaml":         true, // flux variable defaults
	"flux.schema.yaml":  true, // flux validation schema
	"ingot.yaml":        true, // ingot manifest
	"ore.yaml":          true, // ore manifest
	"README.md":         true, // mold documentation (not project readme)
	"PLUGIN_SUMMARY.md": true, // plugin summary metadata
	"LICENSE":           true, // mold license file
	".ailloyignore":     true, // ignore patterns for casting
}

// dirMapping represents a normalized directory-to-directory output mapping.
type dirMapping struct {
	src    string // source directory in the mold fs
	target OutputTarget
}

// fileMapping represents a normalized single-file output mapping.
type fileMapping struct {
	src         string // source file path in the mold fs
	dest        string // destination file path
	process     bool
	set         map[string]any
	strategy    string
	agentTarget bool
}

// resolveConfig holds configuration for ResolveFiles.
type resolveConfig struct {
	ignorePatterns []string
}

// ResolveOption configures the behavior of ResolveFiles.
type ResolveOption func(*resolveConfig)

// WithIgnorePatterns specifies glob patterns for source files to exclude
// from the resolved output. Patterns follow .ailloyignore conventions:
//   - "docs/" or "docs/**" matches a directory and everything under it
//   - "*.example" matches any file with that extension
//   - "CONTRIBUTING.md" matches a specific file
func WithIgnorePatterns(patterns []string) ResolveOption {
	return func(c *resolveConfig) {
		c.ignorePatterns = patterns
	}
}

// ResolveFiles walks the mold filesystem and resolves all files according
// to the output mapping.
//
// If output is nil, all top-level directories (excluding reserved names
// like "ingots") and root-level files (excluding metadata like mold.yaml)
// are walked with identity mapping (src path = dest path).
//
// If output is a string, it's treated as a parent directory — all top-level
// directories are mapped under it. Root-level files are mapped to the
// project root (not under the parent), since files like AGENTS.md are
// project-root conventions.
//
// If output is a map, each entry maps a source directory or file to a
// destination. Values can be strings (simple dest path) or maps with
// "dest" and optional "process" fields.
//
// Use WithIgnorePatterns to exclude specific files or directories from
// the resolved output. This is typically loaded via LoadIgnorePatterns.
//
// Every DestPath is canonical (see CanonicalDest), and a dest that
// CanonicalDest refuses fails the whole resolution.
func ResolveFiles(output any, moldFS fs.FS, opts ...ResolveOption) ([]ResolvedFile, error) {
	cfg := resolveConfig{}
	for _, opt := range opts {
		opt(&cfg)
	}

	var resolved []ResolvedFile
	var err error

	if output == nil {
		resolved, err = resolveIdentity(moldFS)
	} else {
		// Callers that render expand `targets:` entries with their flux
		// first (OutputFor, and ResolveFilesWithOreSources for ore output);
		// this pass covers callers that only need source paths and is a
		// no-op for already-expanded output.
		output, err = ExpandTargetOutputs(output, nil)
		if err != nil {
			return nil, fmt.Errorf("parsing output mapping: %w", err)
		}
		var dirs []dirMapping
		var files []fileMapping
		dirs, files, err = parseOutput(output, moldFS)
		if err != nil {
			return nil, fmt.Errorf("parsing output mapping: %w", err)
		}
		resolved, err = resolveFromMappings(dirs, files, moldFS)
	}

	if err != nil {
		return nil, err
	}

	if len(cfg.ignorePatterns) > 0 {
		resolved = filterIgnored(resolved, cfg.ignorePatterns)
	}

	for i := range resolved {
		dest, err := CanonicalDest(resolved[i].DestPath)
		if err != nil {
			return nil, fmt.Errorf("output for %q: %w", resolved[i].SrcPath, err)
		}
		resolved[i].DestPath = dest
	}

	return resolved, nil
}

// resolveIdentity walks all top-level directories and root-level files
// (excluding reserved ones) and returns files with identity mapping
// (src = dest, process = true).
func resolveIdentity(moldFS fs.FS) ([]ResolvedFile, error) {
	topDirs, err := discoverTopLevelDirs(moldFS)
	if err != nil {
		return nil, err
	}

	var dirs []dirMapping
	for _, d := range topDirs {
		dirs = append(dirs, dirMapping{
			src:    d,
			target: OutputTarget{Dest: d},
		})
	}

	rootFiles, err := discoverRootFiles(moldFS)
	if err != nil {
		return nil, err
	}
	var files []fileMapping
	for _, f := range rootFiles {
		files = append(files, fileMapping{
			src:     f,
			dest:    f,
			process: true,
		})
	}

	return resolveFromMappings(dirs, files, moldFS)
}

// discoverTopLevelDirs returns all non-reserved top-level directories in the mold.
func discoverTopLevelDirs(moldFS fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(moldFS, ".")
	if err != nil {
		return nil, fmt.Errorf("reading mold root: %w", err)
	}

	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if reservedDirs[name] || strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, name)
	}
	return dirs, nil
}

// discoverRootFiles returns all non-reserved root-level files in the mold.
// Metadata files (mold.yaml, flux.yaml, etc.) and dot-prefixed files are excluded.
func discoverRootFiles(moldFS fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(moldFS, ".")
	if err != nil {
		return nil, fmt.Errorf("reading mold root: %w", err)
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if reservedRootFiles[name] || strings.HasPrefix(name, ".") {
			continue
		}
		files = append(files, name)
	}
	return files, nil
}

// parseOutput normalizes the raw output YAML value into directory and file mappings.
func parseOutput(raw any, moldFS fs.FS) ([]dirMapping, []fileMapping, error) {
	switch v := raw.(type) {
	case string:
		return parseStringOutput(v, moldFS)
	case map[string]any:
		return parseMapOutput(v, moldFS)
	default:
		return nil, nil, fmt.Errorf("output must be a string or map, got %T", raw)
	}
}

// parseStringOutput handles `output: .claude` — all top-level dirs go under the parent.
// Root-level files are mapped to the project root (not under the parent), since files
// like AGENTS.md are project-root conventions.
func parseStringOutput(parent string, moldFS fs.FS) ([]dirMapping, []fileMapping, error) {
	topDirs, err := discoverTopLevelDirs(moldFS)
	if err != nil {
		return nil, nil, err
	}

	var dirs []dirMapping
	for _, d := range topDirs {
		dirs = append(dirs, dirMapping{
			src:    d,
			target: OutputTarget{Dest: path.Join(parent, d)},
		})
	}

	rootFiles, err := discoverRootFiles(moldFS)
	if err != nil {
		return nil, nil, err
	}
	var files []fileMapping
	for _, f := range rootFiles {
		files = append(files, fileMapping{
			src:     f,
			dest:    f,
			process: true,
		})
	}

	return dirs, files, nil
}

// parseMapOutput handles the map form of output.
func parseMapOutput(m map[string]any, moldFS fs.FS) ([]dirMapping, []fileMapping, error) {
	var dirs []dirMapping
	var files []fileMapping

	for src, val := range m {
		isDir := isDirectory(moldFS, src)

		targets, err := parseOutputValue(val)
		if err != nil {
			return nil, nil, fmt.Errorf("output key %q: %w", src, err)
		}

		for _, target := range targets {
			if target.Skip {
				continue
			}
			if isDir {
				dirs = append(dirs, dirMapping{src: src, target: target})
			} else {
				files = append(files, fileMapping{
					src:         src,
					dest:        target.Dest,
					process:     target.ShouldProcess(),
					set:         target.Set,
					strategy:    target.Strategy,
					agentTarget: target.AgentTarget,
				})
			}
		}
	}

	// Auto-discover root-level files not explicitly listed in the map.
	rootFiles, err := discoverRootFiles(moldFS)
	if err != nil {
		return nil, nil, err
	}
	mapped := make(map[string]bool, len(m))
	for k := range m {
		mapped[k] = true
	}
	for _, f := range rootFiles {
		if !mapped[f] {
			files = append(files, fileMapping{
				src:     f,
				dest:    f,
				process: true,
			})
		}
	}

	// Sort for deterministic output.
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].src < dirs[j].src })
	sort.Slice(files, func(i, j int) bool { return files[i].src < files[j].src })

	return dirs, files, nil
}

// parseOutputValue normalizes a single output value into one or more targets.
//
// Accepted forms:
//   - string: simple destination path
//   - map: expanded form with dest/process/set fields
//   - list: each entry is a string or map; expands to multiple targets so a
//     single source can fan out to multiple destinations with per-dest context
func parseOutputValue(val any) ([]OutputTarget, error) {
	switch v := val.(type) {
	case string:
		return []OutputTarget{{Dest: v}}, nil
	case map[string]any:
		t, err := parseTargetMap(v)
		if err != nil {
			return nil, err
		}
		return []OutputTarget{t}, nil
	case []any:
		if len(v) == 0 {
			return nil, fmt.Errorf("list of destinations must not be empty")
		}
		targets := make([]OutputTarget, 0, len(v))
		for i, entry := range v {
			switch e := entry.(type) {
			case string:
				targets = append(targets, OutputTarget{Dest: e})
			case map[string]any:
				t, err := parseTargetMap(e)
				if err != nil {
					return nil, fmt.Errorf("list entry %d: %w", i, err)
				}
				targets = append(targets, t)
			default:
				return nil, fmt.Errorf("list entry %d: must be a string or map, got %T", i, entry)
			}
		}
		return targets, nil
	default:
		return nil, fmt.Errorf("value must be a string, map, or list, got %T", val)
	}
}

// parseTargetMap parses the expanded map form into an OutputTarget.
func parseTargetMap(v map[string]any) (OutputTarget, error) {
	t := OutputTarget{}
	if dest, ok := v["dest"]; ok {
		d, ok := dest.(string)
		if !ok {
			return t, fmt.Errorf("dest must be a string")
		}
		t.Dest = d
	}
	if proc, ok := v["process"]; ok {
		b, ok := proc.(bool)
		if !ok {
			return t, fmt.Errorf("process must be a boolean")
		}
		t.Process = &b
	}
	if s, ok := v["set"]; ok {
		sm, ok := s.(map[string]any)
		if !ok {
			return t, fmt.Errorf("set must be a map")
		}
		t.Set = sm
	}
	if strategy, ok := v["strategy"]; ok {
		s, ok := strategy.(string)
		if !ok {
			return t, fmt.Errorf("strategy must be a string")
		}
		switch s {
		case "", "replace", "merge", "append":
			t.Strategy = s
		default:
			return t, fmt.Errorf("unknown strategy %q: must be \"replace\", \"merge\", or \"append\"", s)
		}
	}
	if ext, ok := v["ext"]; ok {
		e, ok := ext.(string)
		if !ok || !strings.HasPrefix(e, ".") {
			return t, fmt.Errorf("ext must be a string starting with \".\"")
		}
		t.Ext = e
	}
	if skip, ok := v["skip"]; ok {
		b, ok := skip.(bool)
		if !ok {
			return t, fmt.Errorf("skip must be a boolean")
		}
		t.Skip = b
	}
	if _, ok := v["targets"]; ok {
		return t, fmt.Errorf("targets entry was not expanded")
	}
	_, t.AgentTarget = v[agentTargetKey].(agentTargetTag)
	if from, ok := v["from"]; ok {
		f, ok := from.(string)
		if !ok {
			return t, fmt.Errorf("from must be a string")
		}
		t.From = f
	}
	return t, nil
}

// resolveFromMappings walks directories and applies mappings to produce resolved files.
func resolveFromMappings(dirs []dirMapping, files []fileMapping, moldFS fs.FS) ([]ResolvedFile, error) {
	// Group file overrides by src so a single file can fan out to multiple destinations.
	fileOverrides := make(map[string][]fileMapping)
	for _, f := range files {
		fileOverrides[f.src] = append(fileOverrides[f.src], f)
	}

	var resolved []ResolvedFile

	// Walk each mapped directory.
	for _, dm := range dirs {
		err := fs.WalkDir(moldFS, dm.src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}

			// Check for file-level override (one entry per destination).
			if overrides, ok := fileOverrides[p]; ok {
				for _, fo := range overrides {
					resolved = append(resolved, ResolvedFile{
						SrcPath:     p,
						DestPath:    fo.dest,
						Process:     fo.process,
						Set:         fo.set,
						Strategy:    fo.strategy,
						AgentTarget: fo.agentTarget,
					})
				}
				delete(fileOverrides, p) // consumed
				return nil
			}

			// Apply directory mapping: replace source prefix with dest prefix.
			rel := strings.TrimPrefix(p, dm.src)
			rel = strings.TrimPrefix(rel, "/")
			destPath := path.Join(dm.target.Dest, rel)
			if dm.target.Ext != "" {
				destPath = strings.TrimSuffix(destPath, path.Ext(destPath)) + dm.target.Ext
			}

			resolved = append(resolved, ResolvedFile{
				SrcPath:     p,
				DestPath:    destPath,
				Process:     dm.target.ShouldProcess(),
				Set:         dm.target.Set,
				Strategy:    dm.target.Strategy,
				AgentTarget: dm.target.AgentTarget,
			})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walking source directory %q: %w", dm.src, err)
		}
	}

	// Add remaining file-level mappings (files not inside any mapped directory).
	for src, overrides := range fileOverrides {
		// Read the file to verify it exists.
		if _, err := fs.Stat(moldFS, src); err != nil {
			return nil, fmt.Errorf("file mapping %q: %w", src, err)
		}
		for _, f := range overrides {
			resolved = append(resolved, ResolvedFile{
				SrcPath:     f.src,
				DestPath:    f.dest,
				Process:     f.process,
				Set:         f.set,
				Strategy:    f.strategy,
				AgentTarget: f.agentTarget,
			})
		}
	}

	// Sort for deterministic output.
	sort.Slice(resolved, func(i, j int) bool {
		return resolved[i].SrcPath < resolved[j].SrcPath
	})

	return resolved, nil
}

// isDirectory checks if a path is a directory in the given filesystem.
func isDirectory(moldFS fs.FS, name string) bool {
	info, err := fs.Stat(moldFS, name)
	if err != nil {
		return false
	}
	return info.IsDir()
}
