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
)

// maxLinkHops bounds the symlinks WorkflowsAlias follows, as the kernel does.
const maxLinkHops = 40

// CanonicalDest returns dest as the one project-relative slash path that the
// workflow gate, the writers, installed.yaml and serve all use. It refuses a
// dest without a single meaning on every filesystem a cast may run on: one
// that is absolute or leaves the project, holds a backslash or a colon
// (Windows separators, drives and streams), or spells .github, or workflows
// under it, the way only a case-insensitive or Windows filesystem reads it.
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

// WorkflowsAlias reports whether writing dest, a CanonicalDest path, under
// root puts the file inside root's .github/workflows directory on this
// filesystem, whatever dest's spelling: through a symlink anywhere on the
// path, the file itself included (writes follow even a dangling one), or a
// spelling some filesystem reads as .github or workflows. A path it cannot
// follow counts as landing there.
func WorkflowsAlias(root, dest string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	realRoot, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return false
	}
	target, ok := landing(realRoot, strings.Split(dest, "/"))
	if !ok {
		return true
	}
	gh, _ := os.Stat(filepath.Join(realRoot, githubDir))
	wf, _ := os.Stat(filepath.Join(realRoot, githubDir, workflowsDir))
	return inWorkflows(realRoot, filepath.Dir(target), gh, wf)
}

// landing returns the path that writing names under dir, a real directory,
// creates or opens. It follows symlinks as the kernel does, the last one
// included, applying ".." after each link to the directory it resolved to,
// and keeps the names from the first one that cannot be looked up, which
// MkdirAll and the write create. It reports false for a chain of links too
// long to follow.
func landing(dir string, names []string) (string, bool) {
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
		if err != nil {
			return filepath.Join(append([]string{next}, names...)...), true
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			dir = next
			continue
		}
		hops++
		link, err := os.Readlink(next)
		if err != nil || hops > maxLinkHops {
			return "", false
		}
		if v := filepath.VolumeName(link); v != "" || (link != "" && os.IsPathSeparator(link[0])) {
			dir, link = v+string(filepath.Separator), link[len(v):]
		}
		names = append(strings.FieldsFunc(link, isSeparator), names...)
	}
	return dir, true
}

func isSeparator(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) }

// inWorkflows reports whether dir, a real path, is root's .github/workflows
// or inside it. gh and wf are root's own .github and .github/workflows, nil
// when absent. Matching by file identity catches every path this filesystem
// resolves to them, junctions and mounts included; the names cover a
// workflows directory that does not exist yet.
func inWorkflows(root, dir string, gh, wf os.FileInfo) bool {
	for a := dir; ; a = filepath.Dir(a) {
		if sameFile(a, wf) {
			return true
		}
		if filepath.Dir(a) == a {
			break
		}
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	segs := strings.SplitN(filepath.ToSlash(rel), "/", 3)
	if len(segs) < 2 || segs[0] == ".." {
		return false
	}
	return (sameFile(filepath.Join(root, segs[0]), gh) || namesGitHub(segs[0])) && namesWorkflows(segs[1])
}

func sameFile(p string, want os.FileInfo) bool {
	if want == nil {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && os.SameFile(fi, want)
}
