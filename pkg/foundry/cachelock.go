package foundry

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// repoLockFileName is the lock file kept next to a repo's bare clone and
// version snapshots (<cache>/<host>/<owner>/<repo>/.lock).
const repoLockFileName = ".lock"

// repoLockPoll is how often a blocked lock attempt retries the file lock.
var repoLockPoll = 25 * time.Millisecond

// repoMutexes serializes cache mutations for one repo inside this process.
// Each entry is a one-slot channel so a waiter can give up when its context
// is cancelled, which sync.Mutex can't do.
var repoMutexes sync.Map // map[string]chan struct{}

// lockRepo takes an exclusive lock on one repo's cache directory: first an
// in-process lock, then an OS file lock on <repoDir>/.lock so another ailloy
// process sharing ~/.ailloy/cache (a CLI cast next to `ailloy serve`) waits
// too. It blocks until both are held or ctx is done. The OS releases the file
// lock if the process dies, so a crash never leaves a stale lock behind.
func lockRepo(ctx context.Context, repoDir string) (unlock func(), err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	key := filepath.Clean(repoDir)
	v, _ := repoMutexes.LoadOrStore(key, make(chan struct{}, 1))
	sem := v.(chan struct{})
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	release := func() { <-sem }

	if err := os.MkdirAll(key, 0750); err != nil {
		release()
		return nil, fmt.Errorf("creating cache directory: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(key, repoLockFileName), os.O_CREATE|os.O_RDWR, 0600) // #nosec G304 -- path is under the ailloy cache
	if err != nil {
		release()
		return nil, fmt.Errorf("opening cache lock: %w", err)
	}
	for {
		ok, lerr := tryLockFile(f)
		if lerr != nil {
			_ = f.Close()
			release()
			return nil, fmt.Errorf("locking cache: %w", lerr)
		}
		if ok {
			break
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			release()
			return nil, ctx.Err()
		case <-time.After(repoLockPoll):
		}
	}
	return func() {
		_ = unlockFile(f)
		_ = f.Close()
		release()
	}, nil
}
