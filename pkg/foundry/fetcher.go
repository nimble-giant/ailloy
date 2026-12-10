package foundry

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/goccy/go-yaml"
)

// Fetcher clones and checks out mold versions from git repositories.
type Fetcher struct {
	git      GitRunner
	cacheDir string
	// ctx bounds waits on the repo cache lock. Nil means wait indefinitely.
	ctx context.Context
}

// NewFetcher creates a Fetcher that caches into the default cache directory.
func NewFetcher(git GitRunner) (*Fetcher, error) {
	dir, err := CacheDir()
	if err != nil {
		return nil, err
	}
	return &Fetcher{git: git, cacheDir: dir}, nil
}

// NewFetcherWithCacheDir creates a Fetcher with a specific cache directory
// (useful for testing).
func NewFetcherWithCacheDir(git GitRunner, cacheDir string) *Fetcher {
	return &Fetcher{git: git, cacheDir: cacheDir}
}

// Fetch resolves and extracts a mold version, returning an fs.FS rooted at
// the (possibly subpath-navigated) mold directory along with its on-disk root.
//
// Cache writes for one repo are serialized across goroutines and processes
// (see lockRepo), and a version snapshot only appears once it is complete.
func (f *Fetcher) Fetch(ref *Reference, resolved *ResolvedVersion) (fs.FS, string, error) {
	unlock, err := lockRepo(f.ctx, RepoCacheDir(f.cacheDir, ref))
	if err != nil {
		return nil, "", fmt.Errorf("locking foundry cache: %w", err)
	}
	defer unlock()

	if err := f.ensureBareClone(ref); err != nil {
		return nil, "", fmt.Errorf("ensuring bare clone: %w", err)
	}

	vDir := VersionDir(f.cacheDir, ref, resolved.Tag)
	if !hasMoldManifestInDir(vDir, ref.Subpath) {
		if err := f.checkoutVersion(ref, resolved); err != nil {
			return nil, "", fmt.Errorf("checking out version: %w", err)
		}
	}

	return f.navigateSubpath(ref, resolved)
}

// MoldVersionReaderFor returns a MoldVersionReader that reads the `version:`
// field of the reference's package manifest at any given git tag. It ensures
// the bare clone exists once, then serves each lookup with `git show <tag>:<path>`
// against the local clone — cheap and offline. Results are memoised per tag.
//
// The package manifest may be a mold (`mold.yaml`), an ingot (`ingot.yaml`), or
// an ore (`ore.yaml`) — all three declare a top-level `version:`. Ingot/ore
// dependencies live at their own subpaths and must be ranked the same way as
// mold deps; probing only `mold.yaml` would report found=false for every tag
// of an ingot/ore subpath, excluding all candidates. See ailloy#263.
//
// The reader reports found=false when no package manifest exists at a tag (the
// caller excludes that candidate), and found=true with an empty version when
// the manifest exists but declares no version (the caller falls back to the
// tag-embedded semver).
func (f *Fetcher) MoldVersionReaderFor(ref *Reference) (MoldVersionReader, error) {
	unlock, err := lockRepo(f.ctx, RepoCacheDir(f.cacheDir, ref))
	if err != nil {
		return nil, fmt.Errorf("locking foundry cache: %w", err)
	}
	err = f.ensureBareClone(ref)
	unlock()
	if err != nil {
		return nil, fmt.Errorf("ensuring bare clone: %w", err)
	}
	bareDir := BareCloneDir(f.cacheDir, ref)

	// Candidate manifest filenames, in precedence order. Git object paths are
	// always forward-slash and prefixed with the subpath when present.
	dir := strings.Trim(ref.Subpath, "/")
	manifestPaths := make([]string, 0, 3)
	for _, name := range []string{"mold.yaml", "ingot.yaml", "ore.yaml"} {
		if dir != "" {
			manifestPaths = append(manifestPaths, dir+"/"+name)
		} else {
			manifestPaths = append(manifestPaths, name)
		}
	}

	type result struct {
		version string
		found   bool
	}
	var mu sync.Mutex
	cache := map[string]result{}

	prefetched := false

	return func(tag string) (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		if r, ok := cache[tag]; ok {
			return r.version, r.found
		}
		if !prefetched {
			// The resolver probes every candidate tag; in a partial clone
			// each probe would otherwise lazily fetch one blob per tag.
			prefetched = true
			f.prefetchManifests(bareDir, ref.ReleasePrefix(), manifestPaths)
		}
		var r result
		for _, manifestPath := range manifestPaths {
			out, err := f.git("-C", bareDir, "show", tag+":"+manifestPath)
			if err != nil {
				continue
			}
			r.found = true
			var m struct {
				Version string `yaml:"version"`
			}
			if yaml.Unmarshal(out, &m) == nil {
				r.version = m.Version
			}
			break
		}
		cache[tag] = r
		return r.version, r.found
	}, nil
}

// ensureBareClone creates or updates the bare clone for the reference. The
// caller must hold the repo lock.
func (f *Fetcher) ensureBareClone(ref *Reference) error {
	bareDir := BareCloneDir(f.cacheDir, ref)

	if _, err := os.Stat(filepath.Join(bareDir, "HEAD")); err == nil {
		// Bare clone exists — fetch updates including new tags.
		// --tags is required so tags published after the initial clone
		// (e.g. v0.4.0 of nimble-mold) become resolvable. Without it,
		// `git archive <new-tag>` fails with "not a valid object name".
		out, err := f.git("-C", bareDir, "fetch", "--all", "--tags", "--force")
		if err != nil {
			return fmt.Errorf("git fetch --all --tags: %w\n%s", err, out)
		}
		return nil
	}

	// Clone into a temp dir and rename it into place, so an interrupted
	// clone never leaves a half-made bare repo that blocks the next one.
	repoDir := filepath.Dir(bareDir)
	if err := os.MkdirAll(repoDir, 0750); err != nil {
		return fmt.Errorf("creating cache directory: %w", err)
	}
	tmp, err := os.MkdirTemp(repoDir, tmpSnapshotPrefix+"git-")
	if err != nil {
		return fmt.Errorf("creating temp clone directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	// Partial (blobless) clone: fetch every commit and tree but no file
	// contents. Casting one mold from a foundry of thousands then downloads
	// only that mold's blobs (see prefetchTree), not the whole repo's.
	// Servers without filter support ignore the flag and send a full clone.
	out, err := f.git("clone", "--bare", "--filter=blob:none", ref.CloneURL(), tmp)
	if err != nil {
		return fmt.Errorf("git clone --bare %s: %w\n%s", ref.CloneURL(), err, out)
	}
	// A leftover bareDir without HEAD is debris from an older, non-atomic
	// clone; clear it so the rename can land.
	if err := os.RemoveAll(bareDir); err != nil {
		return fmt.Errorf("clearing stale clone: %w", err)
	}
	if err := os.Rename(tmp, bareDir); err != nil {
		return fmt.Errorf("installing bare clone: %w", err)
	}
	return nil
}

// tmpSnapshotPrefix marks in-progress clone and snapshot directories. They
// live next to the finished ones (same filesystem, so the final rename is
// atomic) and are skipped by ListCachedMolds.
const tmpSnapshotPrefix = ".tmp-"

// checkoutVersion extracts a specific version from the bare clone into a
// version directory using git archive. It extracts into a temp dir and
// renames it into place, so readers never see a half-written snapshot. The
// caller must hold the repo lock.
func (f *Fetcher) checkoutVersion(ref *Reference, resolved *ResolvedVersion) error {
	bareDir := BareCloneDir(f.cacheDir, ref)
	vDir := VersionDir(f.cacheDir, ref, resolved.Tag)

	// Archive only the subpath's tree (kept under its own path via --prefix),
	// so a partial clone never needs blobs from the rest of the foundry.
	sub, err := cleanSubpath(ref.Subpath)
	if err != nil {
		return err
	}
	treeish := resolved.Tag
	args := []string{"-C", bareDir, "archive", "--format=tar"}
	if sub != "" {
		treeish = resolved.Tag + ":" + sub
		args = append(args, "--prefix="+sub+"/")
	}
	args = append(args, treeish)

	// Fetch the tree's missing blobs in one round trip up front. Left to
	// itself git fetches them lazily, and its stderr would land in the
	// combined output we parse as a tar stream.
	f.prefetchTree(bareDir, treeish)

	// Use git archive to extract files without a working tree.
	out, err := f.git(args...)
	if err != nil {
		if sub != "" {
			if _, verr := f.git("-C", bareDir, "rev-parse", "--verify", "--quiet", treeish+"^{tree}"); verr != nil {
				return fmt.Errorf("subpath %q does not exist in %s@%s", ref.Subpath, ref.CacheKey(), resolved.Tag)
			}
		}
		return fmt.Errorf("git archive %s: %w\n%s", treeish, err, out)
	}

	// An existing snapshot without the manifest we need is either a complete
	// snapshot fetched for a different subpath or debris from an older,
	// non-atomic ailloy. Other readers may hold it open, so never remove it:
	// re-extract over it in place (tag content is identical).
	if _, err := os.Stat(vDir); err == nil {
		if err := extractTar(out, vDir); err != nil {
			return fmt.Errorf("extracting archive: %w", err)
		}
		return nil
	}

	// Branch names can contain slashes, so the snapshot may sit below the
	// repo dir; stage the temp dir in its real parent.
	parent := filepath.Dir(vDir)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return fmt.Errorf("creating version directory: %w", err)
	}
	tmp, err := os.MkdirTemp(parent, tmpSnapshotPrefix+"snap-")
	if err != nil {
		return fmt.Errorf("creating temp version directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if err := extractTar(out, tmp); err != nil {
		return fmt.Errorf("extracting archive: %w", err)
	}
	if err := os.Rename(tmp, vDir); err != nil {
		return fmt.Errorf("installing version directory: %w", err)
	}
	return nil
}

// navigateSubpath applies the //subpath and validates the mold manifest exists.
// It returns the resulting fs.FS and the on-disk root path.
func (f *Fetcher) navigateSubpath(ref *Reference, resolved *ResolvedVersion) (fs.FS, string, error) {
	vDir := VersionDir(f.cacheDir, ref, resolved.Tag)
	root := vDir

	if ref.Subpath != "" {
		// Safety: ensure subpath doesn't escape the version directory.
		absVersion, err := filepath.Abs(vDir)
		if err != nil {
			return nil, "", fmt.Errorf("resolving version path: %w", err)
		}
		absTarget, err := filepath.Abs(filepath.Join(vDir, ref.Subpath))
		if err != nil {
			return nil, "", fmt.Errorf("resolving subpath: %w", err)
		}
		if !strings.HasPrefix(absTarget, absVersion+string(filepath.Separator)) {
			return nil, "", fmt.Errorf("subpath %q escapes version directory", ref.Subpath)
		}
		root = absTarget
	}

	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil, "", fmt.Errorf("subpath %q does not exist in %s@%s", ref.Subpath, ref.CacheKey(), resolved.Tag)
	}

	if !hasMoldManifest(root) {
		return nil, "", fmt.Errorf("no mold.yaml or ingot.yaml found at %s@%s//%s", ref.CacheKey(), resolved.Tag, ref.Subpath)
	}

	return os.DirFS(root), root, nil
}

// hasMoldManifestInDir checks the version dir (with optional subpath) for a manifest.
func hasMoldManifestInDir(vDir, subpath string) bool {
	root := vDir
	if subpath != "" {
		root = filepath.Join(vDir, subpath)
	}
	return hasMoldManifest(root)
}

// cleanSubpath normalises a reference subpath to a slash-separated path
// relative to the repo root ("" for none), refusing one that leaves it.
func cleanSubpath(subpath string) (string, error) {
	s := strings.Trim(strings.ReplaceAll(subpath, "\\", "/"), "/")
	if s == "" {
		return "", nil
	}
	s = path.Clean(s)
	if s == "." {
		return "", nil
	}
	if s == ".." || strings.HasPrefix(s, "../") {
		return "", fmt.Errorf("subpath %q escapes version directory", subpath)
	}
	return s, nil
}

// prefetchBatch caps how many object IDs go on one fetch command line.
const prefetchBatch = 500

// isPartialClone reports whether bareDir is a partial clone whose missing
// blobs are fetched on demand from origin. Clones made before ailloy used
// --filter are full clones and need no prefetching.
func (f *Fetcher) isPartialClone(bareDir string) bool {
	out, err := f.git("-C", bareDir, "config", "--get", "remote.origin.promisor")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// prefetchTree fetches every blob under treeish that a partial clone lacks,
// in batched round trips. It is best effort: on failure git falls back to
// fetching objects lazily when they are read.
func (f *Fetcher) prefetchTree(bareDir, treeish string) {
	if !f.isPartialClone(bareDir) {
		return
	}
	// --missing=print lists absent objects as "?<oid>" without fetching them.
	out, err := f.git("-C", bareDir, "rev-list", "--objects", "--missing=print", treeish)
	if err != nil {
		return
	}
	var missing []string
	for _, line := range strings.Split(string(out), "\n") {
		if oid, ok := strings.CutPrefix(strings.TrimSpace(line), "?"); ok && oid != "" {
			missing = append(missing, oid)
		}
	}
	f.fetchObjects(bareDir, missing)
}

// prefetchManifests fetches, in batched round trips, the package manifests
// at every local tag the resolver will rank for releasePrefix, so the
// per-tag `git show` probes read local objects. Best effort, like
// prefetchTree.
func (f *Fetcher) prefetchManifests(bareDir, releasePrefix string, manifestPaths []string) {
	if !f.isPartialClone(bareDir) {
		return
	}
	out, err := f.git("-C", bareDir, "for-each-ref", "refs/tags", "--format=%(refname:short)")
	if err != nil {
		return
	}
	local := map[string]string{}
	for _, tag := range strings.Fields(string(out)) {
		local[tag] = ""
	}

	seen := map[string]bool{}
	var oids []string
	for tag := range selectTagsForPrefix(local, releasePrefix) {
		// ls-tree reads trees only, which a blobless clone always has.
		args := append([]string{"-C", bareDir, "ls-tree", tag, "--"}, manifestPaths...)
		lsOut, lsErr := f.git(args...)
		if lsErr != nil {
			continue
		}
		for _, line := range strings.Split(string(lsOut), "\n") {
			// "<mode> blob <oid>\t<path>"
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[1] == "blob" && !seen[fields[2]] {
				seen[fields[2]] = true
				oids = append(oids, fields[2])
			}
		}
	}
	if len(oids) == 0 {
		return
	}
	// rev-list fails on an absent object without fetching it, so a clean
	// exit means every manifest is already local and we skip the network.
	check := append([]string{"-C", bareDir, "rev-list", "--objects", "--no-walk"}, oids...)
	if _, err := f.git(check...); err == nil {
		return
	}
	f.fetchObjects(bareDir, oids)
}

// fetchObjects fetches the given object IDs from origin into a partial clone,
// mirroring the command git itself runs for a lazy fetch.
func (f *Fetcher) fetchObjects(bareDir string, oids []string) {
	for start := 0; start < len(oids); start += prefetchBatch {
		end := min(start+prefetchBatch, len(oids))
		args := []string{"-C", bareDir, "-c", "fetch.negotiationAlgorithm=noop", "fetch",
			"--no-tags", "--no-write-fetch-head", "--recurse-submodules=no",
			"--filter=blob:none", "origin"}
		_, _ = f.git(append(args, oids[start:end]...)...)
	}
}
