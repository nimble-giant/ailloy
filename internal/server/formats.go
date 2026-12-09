package server

import (
	"archive/tar"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Response formats. tar.gz is for unpacking into a project (`| tar xz`);
// JSON is for programs that want the files and provenance in one document.
const (
	FormatTar  = "tar"
	FormatJSON = "json"
)

// paxStrategyKey records a file's output strategy on its tar header so a
// client that cares can apply merge/append itself. Ordinary `tar` ignores it.
const paxStrategyKey = "AILLOY.strategy"

var formatAliases = map[string]string{
	"tar": FormatTar, "tgz": FormatTar, "tar.gz": FormatTar, "gzip": FormatTar,
	"json": FormatJSON,
}

var acceptTypes = map[string]string{
	"application/gzip":   FormatTar,
	"application/x-gzip": FormatTar,
	"application/x-tar":  FormatTar,
	"application/json":   FormatJSON,
}

// negotiateFormat picks the response format: an explicit format wins, then
// the first recognised Accept media type, then tar.
func negotiateFormat(explicit, accept string) (string, error) {
	if explicit != "" {
		if f, ok := formatAliases[strings.ToLower(explicit)]; ok {
			return f, nil
		}
		return "", fmt.Errorf("unknown format %q (supported: tar, json)", explicit)
	}
	for _, part := range strings.Split(accept, ",") {
		mt, _, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}
		if f, ok := acceptTypes[mt]; ok {
			return f, nil
		}
	}
	return FormatTar, nil
}

var unsafeFilename = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func setProvenanceHeaders(w http.ResponseWriter, res *CastResult) {
	h := w.Header()
	if res.Mold != "" {
		h.Set("X-Ailloy-Mold", res.Mold)
	}
	if res.Version != "" {
		h.Set("X-Ailloy-Mold-Version", res.Version)
	}
	if res.Commit != "" {
		h.Set("X-Ailloy-Mold-Commit", res.Commit)
	}
	h.Set("X-Ailloy-File-Count", fmt.Sprint(len(res.Files)))
}

func attachment(w http.ResponseWriter, res *CastResult, ext string) {
	name := unsafeFilename.ReplaceAllString(res.Mold, "-")
	if name == "" {
		name = "mold"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "-cast" + ext}))
}

func writeResult(w http.ResponseWriter, format string, res *CastResult) error {
	setProvenanceHeaders(w, res)
	switch format {
	case FormatJSON:
		return writeJSONResult(w, res)
	default:
		return writeTarGz(w, res)
	}
}

func writeTarGz(w http.ResponseWriter, res *CastResult) error {
	w.Header().Set("Content-Type", "application/gzip")
	attachment(w, res, ".tar.gz")
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	now := time.Now().UTC()
	for _, f := range res.Files {
		hdr := &tar.Header{
			Name:    f.Path,
			Mode:    0o644,
			Size:    int64(len(f.Content)),
			ModTime: now,
			Format:  tar.FormatPAX,
		}
		if f.Strategy != "" {
			hdr.PAXRecords = map[string]string{paxStrategyKey: f.Strategy}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(f.Content); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

type jsonFile struct {
	Path     string `json:"path"`
	Strategy string `json:"strategy,omitempty"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

func encodeFile(f File) jsonFile {
	ev := jsonFile{Path: f.Path, Strategy: f.Strategy}
	if utf8.Valid(f.Content) {
		ev.Encoding = "utf-8"
		ev.Content = string(f.Content)
	} else {
		ev.Encoding = "base64"
		ev.Content = base64.StdEncoding.EncodeToString(f.Content)
	}
	return ev
}

func writeJSONResult(w http.ResponseWriter, res *CastResult) error {
	files := make([]jsonFile, 0, len(res.Files))
	for _, f := range res.Files {
		files = append(files, encodeFile(f))
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]any{
		"mold":  map[string]string{"name": res.Mold, "version": res.Version, "commit": res.Commit},
		"files": files,
	})
}
