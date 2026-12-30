package mold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	githubDir    = ".github"
	workflowsDir = "workflows"
	gitDir       = ".git"
)

// maxLinkHops bounds the symlinks LandsInWorkflows follows, as the kernel does.
const maxLinkHops = 40

// CanonicalDest returns dest as the one project-relative slash path that the
// workflow gate, the writers, installed.yaml and serve all use. It refuses a
// dest without a single meaning on every filesystem a cast may run on: one
// that is absolute or leaves the project, holds a backslash or a colon
// (Windows separators, drives and streams), or spells .github, or workflows
// under it, the way only a case-insensitive or Windows filesystem reads it.
// It also refuses a dest with any segment made only of dots and spaces, which
// Windows reads as the directory itself or the one above, as CheckInstallDir
// does for install names, and any segment that a filesystem opens as .git,
// where git runs hooks and reads its config.
func CanonicalDest(dest string) (string, error) {
	if dest == "" {
		return "", errors.New("dest is empty")
	}
	if strings.ContainsAny(dest, `\:`) {
		return "", fmt.Errorf("dest %q: backslashes and colons are not allowed; use forward slashes", dest)
	}
	if strings.HasPrefix(dest, "/") {
		return "", fmt.Errorf("dest %q is absolute; output paths are relative to the project", dest)
	}
	clean := path.Clean(dest)
	if clean == "." {
		return "", fmt.Errorf("dest %q is not a file path", dest)
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("dest %q escapes the project", dest)
	}
	for seg := range strings.SplitSeq(clean, "/") {
		if onlyDotsAndSpaces(seg) {
			return "", fmt.Errorf("dest %q: %q is made only of dots and spaces, which can name the directory itself or the one above", dest, seg)
		}
		if namesGit(seg) {
			return "", fmt.Errorf("dest %q: %q opens .git, where git keeps its hooks and config; a destination may not name it", dest, seg)
		}
	}
	segs := strings.SplitN(clean, "/", 3)
	if segs[0] != githubDir && namesGitHub(segs[0]) {
		return "", aliasError(dest, segs[0], githubDir)
	}
	if segs[0] == githubDir && len(segs) > 1 && segs[1] != workflowsDir && namesWorkflows(segs[1]) {
		return "", aliasError(dest, segs[1], workflowsDir)
	}
	return clean, nil
}

func aliasError(dest, seg, name string) error {
	return fmt.Errorf("dest %q: %q is how some filesystems spell %q; write %q", dest, seg, name, name)
}

func namesGitHub(seg string) bool { return namesDir(seg, githubDir, "github~") }

func namesWorkflows(seg string) bool { return namesDir(seg, workflowsDir, "workfl~") }

func namesGit(seg string) bool { return namesDir(seg, gitDir, "git~") }

// onlyDotsAndSpaces reports whether seg is made only of dots and spaces.
// Windows trims trailing dots and spaces from a name, so such a segment can
// open "." or "..".
func onlyDotsAndSpaces(seg string) bool { return strings.TrimRight(seg, ". ") == "" }

// namesDir reports whether a path segment opens the directory name on some
// filesystem: APFS and NTFS ignore case; Windows drops trailing dots and
// spaces and an NTFS stream suffix, and accepts the 8.3 short name; HFS+
// ignores some invisible code points. Both case mappings are tried because
// neither folds every letter (ı only uppercases to I, İ only lowercases to i).
func namesDir(seg, name, shortPrefix string) bool {
	if i := strings.IndexByte(seg, ':'); i >= 0 {
		seg = seg[:i]
	}
	seg = strings.TrimRight(strings.Map(dropHFSIgnorable, seg), ". ")
	for _, s := range []string{strings.ToLower(seg), strings.ToLower(strings.ToUpper(seg))} {
		if s == name {
			return true
		}
		if n, ok := strings.CutPrefix(s, shortPrefix); ok && n != "" && strings.Trim(n, "0123456789") == "" {
			return true
		}
	}
	return false
}

// dropHFSIgnorable drops the code points HFS+ skips when comparing names, the
// same set git's is_hfs_dotgit skips for .git.
func dropHFSIgnorable(r rune) rune {
	switch {
	case r >= 0x200c && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x206a && r <= 0x206f, r == 0xfeff:
		return -1
	}
	return r
}

// DestRoot is a directory a cast writes its dests under, with the
// .github/workflows directory inside it that the workflow gate guards.
type DestRoot struct {
	path   string
	fi     os.FileInfo // path itself, which a link may reach under another spelling
	gh, wf os.FileInfo // path's .github and .github/workflows, nil when absent
}

// NewDestRoot resolves root to its real path and looks up root, its .github
// and its .github/workflows; no write under root can be checked without them.
// It fails when root cannot be resolved or looked up, when a lookup of
// .github or .github/workflows fails for a reason other than not existing, or
// when either is a link to a path that does not exist, since a write would
// create that path.
func NewDestRoot(root string) (*DestRoot, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	r := &DestRoot{path: dir, fi: fi}
	if r.gh, err = statIfExists(filepath.Join(dir, githubDir)); err != nil {
		return nil, err
	}
	if r.gh != nil && r.gh.IsDir() {
		if r.wf, err = statIfExists(filepath.Join(dir, githubDir, workflowsDir)); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func statIfExists(p string) (os.FileInfo, error) {
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		// Any entry, not only ModeSymlink: Go reports a Windows junction as ModeIrregular.
		if _, lerr := os.Lstat(p); lerr == nil {
			return nil, fmt.Errorf("%s is a link to a path that does not exist", p)
		}
		return nil, nil
	}
	return fi, err
}

// LandsInWorkflows reports whether writing dest, a CanonicalDest path, under
// r puts the file inside r's .github/workflows directory on this
// filesystem, whatever dest's spelling: through a symlink anywhere on the
// path, the file itself included (writes follow even a dangling one), or a
// spelling some filesystem reads as .github or workflows. A path it cannot
// follow counts as landing there: when a lookup on the way fails for a
// reason other than a missing name, a link cannot be read, or a chain of
// links is too long to follow, it reports true with that error. So does a
// dest that is not a relative slash path: empty, absolute, or holding a
// backslash or a colon.
func (r *DestRoot) LandsInWorkflows(dest string) (bool, error) {
	if dest == "" || strings.HasPrefix(dest, "/") || strings.ContainsAny(dest, `\:`) {
		return true, fmt.Errorf("dest %q is not a relative slash path", dest)
	}
	target, err := landing(r.path, strings.Split(dest, "/"))
	if err != nil {
		return true, err
	}
	return r.inWorkflows(filepath.Dir(target)), nil
}

// landing returns the path that writing names under dir, a real directory,
// creates or opens. It follows symlinks as the kernel does, the last one
// included, applying ".." after each link to the directory it resolved to,
// and keeps the names from the first one that does not exist, which
// MkdirAll and the write create. It fails on any other lookup error, on a
// link it cannot read, and on a chain of links too long to follow.
func landing(dir string, names []string) (string, error) {
	hops := 0
	for len(names) > 0 {
		name := names[0]
		names = names[1:]
		switch name {
		case ".":
			continue
		case "..":
			dir = filepath.Dir(dir)
			continue
		}
		next := filepath.Join(dir, name)
		fi, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(append([]string{next}, names...)...), nil
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			dir = next
			continue
		}
		if hops++; hops > maxLinkHops {
			return "", fmt.Errorf("%s: too many levels of symbolic links", next)
		}
		link, err := os.Readlink(next)
		if err != nil {
			return "", err
		}
		if v := filepath.VolumeName(link); v != "" || (link != "" && os.IsPathSeparator(link[0])) {
			dir, link = v+string(filepath.Separator), link[len(v):]
		}
		names = append(strings.FieldsFunc(link, isSeparator), names...)
	}
	return dir, nil
}

func isSeparator(r rune) bool { return r >= 0 && r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) }

// inWorkflows reports whether dir, a real path, is the .github/workflows of
// r's root or inside it. Matching by file identity catches every path this
// filesystem resolves to it, junctions and mounts included. Names cover a
// workflows directory that does not exist yet, a name that folds to workflows
// directly in:
//   - a directory that is .github by identity, as through a linked .github;
//   - a directory whose name folds to .github, directly in the root by
//     identity, however a link or the working directory spells the root (a
//     case variant, a firmlink, an 8.3 name, a bind mount);
//   - a directory whose name folds to .github, directly in the root as r
//     spells it. This needs no lookup, so it still holds when the root cannot
//     be looked up again.
func (r *DestRoot) inWorkflows(dir string) bool {
	for a := dir; ; a = filepath.Dir(a) {
		if sameFile(a, r.wf) {
			return true
		}
		p := filepath.Dir(a)
		if p == a {
			break
		}
		if namesWorkflows(filepath.Base(a)) {
			if sameFile(p, r.gh) {
				return true
			}
			if namesGitHub(filepath.Base(p)) && sameFile(filepath.Dir(p), r.fi) {
				return true
			}
		}
	}
	rel, err := filepath.Rel(r.path, dir)
	if err != nil {
		return false
	}
	segs := strings.SplitN(filepath.ToSlash(rel), "/", 3)
	if len(segs) < 2 || segs[0] == ".." {
		return false
	}
	return namesGitHub(segs[0]) && namesWorkflows(segs[1])
}

func sameFile(p string, want os.FileInfo) bool {
	if want == nil {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && os.SameFile(fi, want)
}
