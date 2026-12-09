package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRedactServerDetail(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			"resolving github.com/acme/molds@v1.2.0: resolving version: no semver tags found",
			"resolving github.com/acme/molds@v1.2.0: resolving version: no semver tags found",
		},
		{
			"resolving github.com/acme/molds@v9: resolving version: no semver tags found",
			"resolving github.com/acme/molds@v9: resolving version: no semver tags found",
		},
		{
			"resolving github.com/acme/x: fetching mold: ensuring bare clone: git clone --bare https://tok@github.com/acme/x.git /home/srv/.ailloy/cache/github.com/acme/x/.tmp-git-123: exit status 128\nfatal: repository 'https://github.com/acme/x.git/' not found",
			"resolving github.com/acme/x: fetching mold: ensuring bare clone: git clone --bare <url> <path>: exit status 128\nfatal: repository '<url>' not found",
		},
		{
			"resolving mold dependencies: creating cache directory: mkdir /home/srv/.ailloy/cache/github.com: permission denied",
			"resolving mold dependencies: creating cache directory: mkdir <path>: permission denied",
		},
		{"git clone --bare https://github.com/acme/x.git: exit status 128", "git clone --bare <url>: exit status 128"},
		{"git ls-remote git@github.com:acme/x.git: exit status 128", "git ls-remote <url> exit status 128"},
		{`open C:\Users\srv\.ailloy\cache\x: access denied`, "open <path> access denied"},
	}
	for _, c := range cases {
		if got := redactServerDetail(c.in); got != c.want {
			t.Errorf("redactServerDetail(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	if got := redactServerDetail(strings.Repeat("x", 5000)); len(got) > maxErrorBytes+len("…") {
		t.Errorf("long message not capped: %d bytes", len(got))
	}
}

func TestCast_BadGatewayKeepsReasonWithoutServerDetail(t *testing.T) {
	fr := &fakeRenderer{err: Errorf(http.StatusBadGateway,
		"resolving %s: git clone --bare %s %s: exit status 128\nfatal: repository not found",
		"github.com/acme/x", "https://tok@github.com/acme/x.git", "/home/srv/.ailloy/cache/github.com/acme/x/git")}
	ts := newTestServer(t, fr, Config{Public: true})
	resp := postCast(t, ts, `{"mold":"github.com/acme/x"}`, nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	msg := body["error"]
	for _, leak := range []string{"tok@", "/home/srv", "https://"} {
		if strings.Contains(msg, leak) {
			t.Errorf("502 body leaks %q: %s", leak, msg)
		}
	}
	for _, keep := range []string{"github.com/acme/x", "repository not found"} {
		if !strings.Contains(msg, keep) {
			t.Errorf("502 body lost %q: %s", keep, msg)
		}
	}
}
