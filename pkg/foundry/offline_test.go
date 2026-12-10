package foundry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineGitRunner_InterceptsNetworkCommands(t *testing.T) {
	cacheDir := t.TempDir()
	bareDir := filepath.Join(cacheDir, "github.com", "owner", "repo", "git")
	if err := os.MkdirAll(bareDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bareDir, "HEAD"), []byte("ref: refs/heads/main"), 0600); err != nil {
		t.Fatal(err)
	}
	var passed [][]string
	inner := func(args ...string) ([]byte, error) {
		passed = append(passed, args)
		return nil, nil
	}
	git := NewOfflineGitRunner(inner, cacheDir)

	// Both the update fetch and a partial clone's blob prefetch (which puts
	// -c options before the subcommand) must stay off the network.
	for _, args := range [][]string{
		{"-C", bareDir, "fetch", "--all", "--tags", "--force"},
		{"-C", bareDir, "-c", "fetch.negotiationAlgorithm=noop", "fetch", "origin", "abc"},
	} {
		if _, err := git(args...); err != nil {
			t.Errorf("git %v: %v", args, err)
		}
	}
	if len(passed) != 0 {
		t.Errorf("network fetches reached git: %v", passed)
	}

	_, err := git("clone", "--bare", "--filter=blob:none", "https://github.com/owner/other.git", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), `"https://github.com/owner/other.git"`) {
		t.Errorf("clone err = %v, want offline error naming the url", err)
	}
}
