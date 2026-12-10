package foundry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// racyGit mimics the parts of git that broke under concurrency: clone
// refuses a non-empty target and takes a while, and archive is slow enough
// for a reader to catch a half-written snapshot.
func racyGit(t *testing.T, tarData []byte, clones, archives *atomic.Int32) GitRunner {
	t.Helper()
	return func(args ...string) ([]byte, error) {
		switch {
		case len(args) >= 4 && args[0] == "clone" && args[1] == "--bare":
			clones.Add(1)
			dest := args[len(args)-1]
			if entries, err := os.ReadDir(dest); err == nil && len(entries) > 0 {
				return nil, fmt.Errorf("fatal: destination path '%s' already exists and is not an empty directory", dest)
			}
			if err := os.MkdirAll(dest, 0750); err != nil {
				return nil, err
			}
			time.Sleep(20 * time.Millisecond)
			return nil, os.WriteFile(filepath.Join(dest, "HEAD"), []byte("ref: refs/heads/main"), 0600)
		case len(args) >= 3 && args[2] == "fetch":
			return nil, nil
		case len(args) >= 3 && args[2] == "archive":
			archives.Add(1)
			time.Sleep(10 * time.Millisecond)
			return tarData, nil
		}
		return nil, fmt.Errorf("unexpected git call: %v", args)
	}
}

func TestFetcher_Fetch_ConcurrentColdCache(t *testing.T) {
	cacheDir := t.TempDir()
	tarData := makeTarball(t, map[string]string{
		"mold.yaml":     "name: test-mold\nversion: 1.0.0",
		"commands/a.md": "command a",
	})
	var clones, archives atomic.Int32
	git := racyGit(t, tarData, &clones, &archives)
	ref := &Reference{Host: "github.com", Owner: "owner", Repo: "repo"}
	resolved := &ResolvedVersion{Tag: "v1.0.0", Commit: "abc123"}

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A separate Fetcher per goroutine, as separate requests get.
			fsys, _, err := NewFetcherWithCacheDir(git, cacheDir).Fetch(ref, resolved)
			if err != nil {
				errs <- err
				return
			}
			if _, err := fsys.Open("commands/a.md"); err != nil {
				errs <- fmt.Errorf("snapshot incomplete: %w", err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := clones.Load(); got != 1 {
		t.Errorf("git clone ran %d times, want 1", got)
	}
	if got := archives.Load(); got != 1 {
		t.Errorf("git archive ran %d times, want 1", got)
	}

	// No temp dirs are left behind, and they never show up as versions.
	entries, err := os.ReadDir(RepoCacheDir(cacheDir, ref))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpSnapshotPrefix) {
			t.Errorf("leftover temp dir %s", e.Name())
		}
	}
	cached, err := ListCachedMolds(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 1 || len(cached[0].Versions) != 1 || cached[0].Versions[0] != "v1.0.0" {
		t.Errorf("ListCachedMolds = %+v, want one entry with [v1.0.0]", cached)
	}
}

func TestFetcher_Fetch_FailedCloneLeavesNoDebris(t *testing.T) {
	cacheDir := t.TempDir()
	ref := &Reference{Host: "github.com", Owner: "owner", Repo: "repo"}
	calls := 0
	git := func(args ...string) ([]byte, error) {
		if args[0] == "clone" {
			calls++
			if calls == 1 {
				// Half-written clone, then failure (e.g. network drop).
				_ = os.WriteFile(filepath.Join(args[len(args)-1], "config"), nil, 0600)
				return nil, errors.New("connection reset")
			}
			return nil, os.WriteFile(filepath.Join(args[len(args)-1], "HEAD"), []byte("x"), 0600)
		}
		if len(args) >= 3 && args[2] == "archive" {
			return makeTarball(t, map[string]string{"mold.yaml": "name: m"}), nil
		}
		return nil, nil
	}
	f := NewFetcherWithCacheDir(git, cacheDir)
	resolved := &ResolvedVersion{Tag: "v1.0.0"}
	if _, _, err := f.Fetch(ref, resolved); err == nil {
		t.Fatal("first Fetch should fail")
	}
	if _, err := os.Stat(BareCloneDir(cacheDir, ref)); !os.IsNotExist(err) {
		t.Fatalf("failed clone left %s behind (err=%v)", BareCloneDir(cacheDir, ref), err)
	}
	if _, _, err := f.Fetch(ref, resolved); err != nil {
		t.Fatalf("retry after failed clone: %v", err)
	}
}

func TestLockRepo_BlocksOtherOpenersAndHonorsContext(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockRepo(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	// Another process sees the file lock held. A second open file handle
	// stands in for it: flock and LockFileEx conflict across handles.
	f, err := os.OpenFile(filepath.Join(dir, repoLockFileName), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if ok, err := tryLockFile(f); err != nil || ok {
		t.Fatalf("tryLockFile while held = %v, %v; want false, nil", ok, err)
	}

	// A waiter in this process gives up when its context ends.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := lockRepo(ctx, dir); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lockRepo while held = %v, want DeadlineExceeded", err)
	}

	unlock()
	if ok, err := tryLockFile(f); err != nil || !ok {
		t.Fatalf("tryLockFile after unlock = %v, %v; want true, nil", ok, err)
	}
	_ = unlockFile(f)

	unlock2, err := lockRepo(context.Background(), dir)
	if err != nil {
		t.Fatalf("relock: %v", err)
	}
	unlock2()
}

func TestContextGitRunner_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ContextGitRunner(ctx)("--version"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
