package server

import (
	"regexp"
	"strings"
)

// Server-side failures (5xx) often wrap errors from git and the filesystem:
// "git clone --bare https://tok@host/x /home/srv/.ailloy/cache/...: exit
// status 128\nfatal: ...". The reason is useful to the client; the server's
// paths and the URLs it fetched from (which can carry credentials) are not.
var (
	// scheme://anything up to whitespace or a quote, e.g. https://, ssh://, file://
	redactURL = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s'"]+`)
	// scp-style git remotes: user@host.tld:path. Must start a word (not
	// follow "/"), so a ref like "github.com/acme/molds@v1.2.0:" is kept.
	redactSCP = regexp.MustCompile(`(^|[\s'"(=])[\w.-]+@[\w-]+(\.[\w-]+)+:[^\s'"]*`)
	// Absolute Unix paths (two or more segments) and Windows drive paths.
	redactUnixPath = regexp.MustCompile(`(^|[\s'"(=])/[^\s'"():]+(/[^\s'"():]*)+`)
	redactWinPath  = regexp.MustCompile(`\b[A-Za-z]:\\[^\s'"]*`)
)

// maxErrorBytes caps a 5xx message so long git output can't bloat a response.
const maxErrorBytes = 1024

// redactServerDetail strips server-local paths and remote URLs from a 5xx
// message while keeping the rest of the reason ("no semver tags found",
// "repository not found", ...).
func redactServerDetail(msg string) string {
	msg = redactURL.ReplaceAllStringFunc(msg, func(u string) string {
		// Keep trailing punctuation that belongs to the sentence ("…git: exit").
		trimmed := strings.TrimRight(u, ":,.;)")
		return "<url>" + u[len(trimmed):]
	})
	msg = redactSCP.ReplaceAllString(msg, "${1}<url>")
	msg = redactWinPath.ReplaceAllString(msg, "<path>")
	msg = redactUnixPath.ReplaceAllString(msg, "${1}<path>")
	msg = strings.TrimSpace(msg)
	if len(msg) > maxErrorBytes {
		msg = msg[:maxErrorBytes] + "…"
	}
	return msg
}
