package foundry

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// partialCloneRemote builds a real git "foundry" with two molds, tags it
// v1.0.0, and returns a GitRunner that serves https://github.com/owner/repo
// from it over file:// (with partial-clone support enabled, like GitHub).
func partialCloneRemote(t *testing.T) GitRunner {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	work := filepath.Join(root, "work")
	remote := filepath.Join(root, "remote.git")

	env := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+filepath.Join(root, "gitconfig"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	)
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	files := map[string]string{
		"molds/alpha/mold.yaml":        "apiVersion: v1\nkind: mold\nname: alpha\nversion: 1.2.3\n",
		"molds/alpha/skills/SKILL.md":  "alpha skill\n",
		"molds/beta/mold.yaml":         "apiVersion: v1\nkind: mold\nname: beta\nversion: 0.1.0\n",
		"molds/beta/references/big.md": strings.Repeat("beta reference\n", 2000),
	}
	for p, c := range files {
		full := filepath.Join(work, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run(root, "init", "-q", "--initial-branch=main", work)
	run(work, "add", ".")
	run(work, "commit", "-q", "-m", "molds")
	run(work, "tag", "v1.0.0")
	run(root, "clone", "-q", "--bare", work, remote)
	run(remote, "config", "uploadpack.allowFilter", "true")
	run(remote, "config", "uploadpack.allowAnySHA1InWant", "true")

	// -c settings reach the lazy-fetch subprocesses git spawns itself.
	return func(args ...string) ([]byte, error) {
		full := append([]string{
			"-c", "url.file://" + filepath.ToSlash(remote) + ".insteadOf=https://github.com/owner/repo.git",
			"-c", "protocol.file.allow=always",
		}, args...)
		cmd := exec.Command("git", full...) // #nosec G204 -- test helper
		cmd.Env = env
		return cmd.CombinedOutput()
	}
}

func missingBlobs(t *testing.T, git GitRunner, bareDir, treeish string) int {
	t.Helper()
	out, err := git("-C", bareDir, "rev-list", "--objects", "--missing=print", treeish)
	if err != nil {
		t.Fatalf("rev-list %s: %v\n%s", treeish, err, out)
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "?") {
			n++
		}
	}
	return n
}

func TestFetcher_PartialClone_FetchesOnlyTheCastMold(t *testing.T) {
	git := partialCloneRemote(t)
	cacheDir := t.TempDir()
	f := NewFetcherWithCacheDir(git, cacheDir)
	alpha := &Reference{Host: "github.com", Owner: "owner", Repo: "repo", Subpath: "molds/alpha"}

	reader, err := f.MoldVersionReaderFor(alpha)
	if err != nil {
		t.Fatalf("MoldVersionReaderFor: %v", err)
	}
	if v, found := reader("v1.0.0"); !found || v != "1.2.3" {
		t.Fatalf("reader(v1.0.0) = %q, %v; want 1.2.3, true", v, found)
	}

	bareDir := BareCloneDir(cacheDir, alpha)
	if !f.isPartialClone(bareDir) {
		t.Fatal("first clone should be a partial (blobless) clone")
	}

	fsys, root, err := f.Fetch(alpha, &ResolvedVersion{Tag: "v1.0.0"})
	if err != nil {
		t.Fatalf("Fetch alpha: %v", err)
	}
	if b, err := fs.ReadFile(fsys, "skills/SKILL.md"); err != nil || string(b) != "alpha skill\n" {
		t.Fatalf("alpha SKILL.md = %q, %v", b, err)
	}
	if !strings.HasSuffix(filepath.ToSlash(root), "molds/alpha") {
		t.Errorf("root = %s, want it under molds/alpha", root)
	}

	// Nothing from the other mold was downloaded or extracted.
	if n := missingBlobs(t, git, bareDir, "v1.0.0:molds/beta"); n != 2 {
		t.Errorf("beta has %d missing blobs, want 2 (never fetched)", n)
	}
	if n := missingBlobs(t, git, bareDir, "v1.0.0:molds/alpha"); n != 0 {
		t.Errorf("alpha has %d missing blobs after cast, want 0", n)
	}
	vDir := VersionDir(cacheDir, alpha, "v1.0.0")
	if _, err := os.Stat(filepath.Join(vDir, "molds", "beta")); !os.IsNotExist(err) {
		t.Errorf("beta was extracted into the snapshot: %v", err)
	}

	// A second mold from the same tag fills in the same snapshot.
	beta := &Reference{Host: "github.com", Owner: "owner", Repo: "repo", Subpath: "molds/beta"}
	if _, _, err := f.Fetch(beta, &ResolvedVersion{Tag: "v1.0.0"}); err != nil {
		t.Fatalf("Fetch beta: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vDir, "molds", "alpha", "mold.yaml")); err != nil {
		t.Errorf("alpha snapshot lost after fetching beta: %v", err)
	}

	missing := &Reference{Host: "github.com", Owner: "owner", Repo: "repo", Subpath: "molds/gamma"}
	_, _, err = f.Fetch(missing, &ResolvedVersion{Tag: "v1.0.0"})
	if err == nil || !strings.Contains(err.Error(), `subpath "molds/gamma" does not exist`) {
		t.Errorf("Fetch gamma err = %v, want subpath does not exist", err)
	}
}

func TestCleanSubpath(t *testing.T) {
	for in, want := range map[string]string{"": "", "/": "", "molds/a/": "molds/a", "/molds//a": "molds/a", `molds\a`: "molds/a", "./x/../y": "y"} {
		if got, err := cleanSubpath(in); err != nil || got != want {
			t.Errorf("cleanSubpath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"..", "../x", "molds/../../x"} {
		if _, err := cleanSubpath(in); err == nil {
			t.Errorf("cleanSubpath(%q) should refuse an escaping path", in)
		}
	}
}
