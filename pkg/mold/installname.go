package mold

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInstallName marks a name an ore or ingot may not be installed under.
var ErrInstallName = errors.New("not a valid install name")

// CheckInstallDir reports whether name, the directory an ore or ingot lives
// in under .ailloy/<kind>s/, is one path segment there on every filesystem a
// cast may run on: not empty, with no slash, backslash or colon (a Windows
// drive or stream), and not made only of dots and spaces, like "." and "..",
// since Windows trims trailing dots and spaces from a name.
func CheckInstallDir(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%q is %w: it is empty", name, ErrInstallName)
	case strings.ContainsAny(name, `/\:`):
		return fmt.Errorf(`%q is %w: it must be one path segment, without "/", "\" or ":"`, name, ErrInstallName)
	case strings.TrimRight(name, ". ") == "":
		return fmt.Errorf("%q is %w: a name made only of dots and spaces can name the directory itself or the one above", name, ErrInstallName)
	}
	return nil
}

// CheckInstallName reports whether a new ore or ingot may be installed under
// name. An ore's must be snake_case, as `ailloy ore add` requires. An
// ingot's must pass CheckInstallDir and must not be a name a filesystem opens
// as .git, where git keeps its hooks and config.
func CheckInstallName(kind, name string) error {
	switch kind {
	case "ore":
		if !snakeCaseRegex.MatchString(name) {
			return fmt.Errorf("%q is %w: ore install names are snake_case, lowercase letters, digits and underscores starting with a letter", name, ErrInstallName)
		}
		return nil
	case "ingot":
		if err := CheckInstallDir(name); err != nil {
			return err
		}
		if namesGit(name) {
			return fmt.Errorf("%q is %w: a filesystem opens it as .git, where git keeps its hooks and config", name, ErrInstallName)
		}
		return nil
	}
	return fmt.Errorf("%q is %w: a %q dependency is not installed under a name", name, ErrInstallName, kind)
}
