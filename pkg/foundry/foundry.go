package foundry

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

// InstalledFile carries the metadata recorded for one cast file.
type InstalledFile struct {
	RelPath string // path relative to the manifest dir, forward-slash separated
	SHA256  string // hex-encoded sha256 of file content at install time
}

// RecordInstalledFiles backfills the Files list and FileHashes map on the
// installed-manifest entry whose (source, subpath) matches. Hashes are sha256
// hex of the file content at install time, used by UninstallMold to detect
// user modifications. Provenance lives on the manifest (always written by
// cast) rather than the lock so uninstall stays available when the user has
// not opted into ailloy.lock.
func RecordInstalledFiles(manifestPath, source, subpath string, files []InstalledFile) error {
	m, err := ReadInstalledManifest(manifestPath)
	if err != nil {
		return fmt.Errorf("reading installed manifest: %w", err)
	}
	if m == nil {
		return fmt.Errorf("installed manifest %s does not exist", manifestPath)
	}

	entry := m.FindBySource(source, subpath)
	if entry == nil {
		return fmt.Errorf("no installed manifest entry for source %q (subpath %q)", source, subpath)
	}

	seen := make(map[string]struct{}, len(files))
	paths := make([]string, 0, len(files))
	hashes := make(map[string]string, len(files))
	for _, f := range files {
		s := filepath.ToSlash(f.RelPath)
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		paths = append(paths, s)
		if f.SHA256 != "" {
			hashes[s] = f.SHA256
		}
	}
	sort.Strings(paths)
	entry.Files = paths
	if len(hashes) > 0 {
		entry.FileHashes = hashes
	} else {
		entry.FileHashes = nil
	}

	return WriteInstalledManifest(manifestPath, m)
}

// ResolveOption configures optional behaviour for Resolve.
type ResolveOption func(*resolveConfig)

type resolveConfig struct {
	// lockPath is the path to the lock file. The lock is *only* used (read &
	// updated) when a file already exists at this path. Resolve never creates
	// the lock — that is the job of `ailloy quench`.
	lockPath string
	// logger is used for non-fatal warnings (lock-file read/write failures,
	// "using locked version" notices). Defaults to log.Default(). Callers
	// running inside a TUI should pass a logger writing to io.Discard.
	logger *log.Logger
	// offline disables all network operations. Tag resolution and bare-clone
	// fetches are served from the local cache; the cast fails if the cache is
	// cold. Enabled by --offline on the cast command.
	offline bool
	// ctx, when set, cancels git commands and cache-lock waits. Set by
	// WithContext; nil means run to completion.
	ctx context.Context
}

// applyResolveDefaults sets the default lockPath. Exposed for tests.
func applyResolveDefaults(c *resolveConfig) {
	if c.lockPath == "" {
		c.lockPath = ProjectLockPath()
	}
	if c.logger == nil {
		c.logger = log.Default()
	}
}

// WithLockPath overrides the lock file path used by Resolve. Use this for
// global installs (which use a path under ~/) or in tests.
func WithLockPath(path string) ResolveOption {
	return func(c *resolveConfig) {
		c.lockPath = path
	}
}

// WithLogger overrides the logger used for non-fatal resolve warnings. Pass a
// logger writing to io.Discard to silence warnings — useful when Resolve runs
// inside a Bubble Tea TUI where stray writes corrupt the alt-screen.
func WithLogger(logger *log.Logger) ResolveOption {
	return func(c *resolveConfig) {
		c.logger = logger
	}
}

// WithOffline disables all network operations during resolution. Tag listing
// and bare-clone fetches are served from the local cache; resolution fails
// with an actionable error if the cache is cold. Use for air-gapped or
// no-egress builds once the cache has been warmed by a prior online cast.
func WithOffline() ResolveOption {
	return func(c *resolveConfig) {
		c.offline = true
	}
}

// WithContext makes resolution stop when ctx is done: running git commands
// are killed and waits on the foundry cache lock give up. Used by
// `ailloy serve` so a disconnected client frees its slot.
func WithContext(ctx context.Context) ResolveOption {
	return func(c *resolveConfig) {
		c.ctx = ctx
	}
}

// gitRunnerFor returns the default git runner, bound to the context from
// opts when one is set.
func gitRunnerFor(opts []ResolveOption) GitRunner {
	var cfg resolveConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.ctx != nil {
		return ContextGitRunner(cfg.ctx)
	}
	return DefaultGitRunner()
}

// shouldUseLock returns true when a lock file exists at the configured path.
// Lock reads/writes are gated on file presence — opt-in via `ailloy quench`.
func shouldUseLock(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// Resolve is the main entry point for SCM-native mold resolution.
// It parses a raw reference, optionally consults an existing ailloy.lock,
// resolves the version from remote tags when not locked, fetches/caches the
// mold, updates the lock if one already exists, and returns an fs.FS rooted
// at the mold directory.
func Resolve(rawRef string, opts ...ResolveOption) (fs.FS, error) {
	fsys, _, err := ResolveWithRoot(rawRef, opts...)
	return fsys, err
}

// ResolveWithRoot is like Resolve but also returns the on-disk root path of
// the resolved mold. The root path is needed by callers that resolve sibling
// directories (e.g., bundled ingots) during template rendering.
func ResolveWithRoot(rawRef string, opts ...ResolveOption) (fs.FS, string, error) {
	ref, err := ParseReference(rawRef)
	if err != nil {
		return nil, "", fmt.Errorf("parsing reference: %w", err)
	}
	git := gitRunnerFor(opts)
	return ResolveWith(ref, git, opts...)
}

// ResolveWith resolves a parsed reference using the given GitRunner.
func ResolveWith(ref *Reference, git GitRunner, opts ...ResolveOption) (fs.FS, string, error) {
	fsys, result, err := resolveWithMeta(ref, git, opts...)
	if err != nil {
		return nil, "", err
	}
	return fsys, result.Root, nil
}

// ResolveResult captures resolution outputs callers need to record provenance.
type ResolveResult struct {
	Ref      *Reference
	Resolved ResolvedVersion
	Root     string
}

// ResolveWithMetadata is like Resolve but returns provenance details for the
// caller to record in the installed manifest. On error, the returned
// *ResolveResult is always nil.
func ResolveWithMetadata(rawRef string, opts ...ResolveOption) (fs.FS, *ResolveResult, error) {
	ref, err := ParseReference(rawRef)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing reference: %w", err)
	}
	git := gitRunnerFor(opts)
	fsys, result, err := resolveWithMeta(ref, git, opts...)
	if err != nil {
		return nil, nil, err
	}
	return fsys, result, nil
}

// ResolveReferenceWithMetadata is like ResolveWithMetadata but takes an
// already-parsed *Reference. Use this when the caller has set Type explicitly
// (e.g. pinning an exact tag): round-tripping through a raw string would
// re-run classifyVersion and could misclassify a monorepo-prefixed tag name
// such as `launch-v0.7.1` as a branch.
func ResolveReferenceWithMetadata(ref *Reference, opts ...ResolveOption) (fs.FS, *ResolveResult, error) {
	git := gitRunnerFor(opts)
	fsys, result, err := resolveWithMeta(ref, git, opts...)
	if err != nil {
		return nil, nil, err
	}
	return fsys, result, nil
}

// resolveWithMeta is the internal implementation; mirrors ResolveWith but also
// returns the ResolvedVersion alongside the fs.FS.
func resolveWithMeta(ref *Reference, git GitRunner, opts ...ResolveOption) (fs.FS, *ResolveResult, error) {
	var cfg resolveConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	applyResolveDefaults(&cfg)

	useLock := shouldUseLock(cfg.lockPath)

	var resolved *ResolvedVersion
	if useLock {
		lock, err := ReadLockFile(cfg.lockPath)
		if err != nil {
			cfg.logger.Printf("warning: reading lock file: %v", err)
		}
		if entry := lock.FindEntry(ref.CacheKey(), ref.Subpath); entry != nil && ref.Type != Branch && ref.Type != SHA {
			if lockedSatisfies(ref, entry) {
				resolved = &ResolvedVersion{Tag: entry.Version, Commit: entry.Commit}
				cfg.logger.Printf("using locked version %s@%s", ref.CacheKey(), entry.Version)
			}
		}
	}

	if cfg.offline {
		cacheDir, cErr := CacheDir()
		if cErr != nil {
			return nil, nil, fmt.Errorf("offline mode: %w", cErr)
		}
		git = NewOfflineGitRunner(git, cacheDir)
	}

	fetcher, err := NewFetcher(git)
	if err != nil {
		return nil, nil, fmt.Errorf("creating fetcher: %w", err)
	}
	fetcher.ctx = cfg.ctx

	if resolved == nil {
		// Rank candidate tags by the dependency mold's declared mold.yaml
		// version (release-train monorepos tag every mold with a shared
		// train version). The reader is backed by the same bare clone the
		// fetch below uses, so this adds no extra network round-trip.
		reader, rerr := fetcher.MoldVersionReaderFor(ref)
		if rerr != nil {
			return nil, nil, fmt.Errorf("resolving version: %w", rerr)
		}
		v, resolveErr := ResolveVersionWithMoldReader(ref, git, reader)
		if resolveErr != nil {
			return nil, nil, fmt.Errorf("resolving version: %w", resolveErr)
		}
		resolved = v
	}

	fsys, root, err := fetcher.Fetch(ref, resolved)
	if err != nil {
		return nil, nil, fmt.Errorf("fetching mold: %w", err)
	}

	if useLock {
		if err := updateLockAt(cfg.lockPath, ref, resolved); err != nil {
			cfg.logger.Printf("warning: updating lock file: %v", err)
		}
	}

	return fsys, &ResolveResult{Ref: ref, Resolved: *resolved, Root: root}, nil
}

func lockedSatisfies(ref *Reference, entry *LockEntry) bool {
	switch ref.Type {
	case Latest:
		// "latest" must always re-resolve so newly published tags are picked up.
		// Otherwise the lock would pin "latest" to whatever was first resolved.
		return false
	case Constraint:
		c, err := semver.NewConstraint(ref.Version)
		if err != nil {
			return false
		}
		v := lockEntryVersion(entry)
		if v == nil {
			return false
		}
		return c.Check(v)
	case Exact:
		// On a release-train monorepo the exact version is the mold's own
		// version; match it against the recorded mold version when present.
		if entry.MoldVersion != "" {
			want, e1 := semver.NewVersion(strings.TrimPrefix(ref.Version, "v"))
			got, e2 := semver.NewVersion(entry.MoldVersion)
			if e1 == nil && e2 == nil {
				return want.Equal(got)
			}
		}
		return entry.Version == ref.Version || entry.Version == "v"+ref.Version
	default:
		return false
	}
}

// lockEntryVersion returns the semver a constraint should be checked against:
// the recorded mold.yaml version when present (release-train monorepos), else
// the tag-embedded version. Returns nil when neither parses (old locks with a
// prefixed tag and no mold version simply re-resolve once).
func lockEntryVersion(entry *LockEntry) *semver.Version {
	if entry.MoldVersion != "" {
		if v, err := semver.NewVersion(entry.MoldVersion); err == nil {
			return v
		}
	}
	if v, err := semver.NewVersion(entry.Version); err == nil {
		return v
	}
	return nil
}

// updateLockAt reads, upserts, and writes the lock at the given path.
func updateLockAt(path string, ref *Reference, resolved *ResolvedVersion) error {
	lock, err := ReadLockFile(path)
	if err != nil {
		lock = nil
	}
	if lock == nil {
		lock = &LockFile{APIVersion: "v1"}
	}
	lock.UpsertEntry(LockEntry{
		Name:        ref.Repo,
		Source:      ref.CacheKey(),
		Version:     resolved.Tag,
		Commit:      resolved.Commit,
		MoldVersion: resolved.MoldVersion,
		Subpath:     ref.Subpath,
		Timestamp:   time.Now().UTC(),
	})
	return WriteLockFile(path, lock)
}
