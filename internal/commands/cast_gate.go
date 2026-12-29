package commands

import (
	"fmt"
	"path/filepath"

	"github.com/nimble-giant/ailloy/pkg/mold"
)

// castableFiles returns the resolved files a cast writes, with destPrefix
// applied. Without workflows it drops the files the workflow gate holds back,
// and it refuses a file that this filesystem would put in .github/workflows/
// although its dest is spelled elsewhere, such as through a symlink.
func castableFiles(resolved []mold.ResolvedFile, withWorkflows bool, destPrefix string) ([]mold.ResolvedFile, error) {
	root := destPrefix
	if root == "" {
		root = "."
	}
	out := make([]mold.ResolvedFile, 0, len(resolved))
	for _, rf := range resolved {
		if !withWorkflows {
			if rf.WorkflowGated() {
				continue
			}
			if mold.WorkflowsAlias(root, rf.DestPath) {
				return nil, fmt.Errorf("refusing to write %s: on this filesystem it lands in .github/workflows/; pass --with-workflows to write it", rf.DestPath)
			}
		}
		if destPrefix != "" {
			rf.DestPath = filepath.Join(destPrefix, rf.DestPath)
		}
		out = append(out, rf)
	}
	return out, nil
}
