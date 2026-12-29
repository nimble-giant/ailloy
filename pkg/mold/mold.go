package mold

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/nimble-giant/ailloy/pkg/safepath"
)

// Author represents the author of a mold or ingot.
type Author struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url,omitempty"`
}

// Requires specifies version constraints for ailloy.
type Requires struct {
	Ailloy string `yaml:"ailloy"`
}

// DiscoverSpec declares how to dynamically discover options for a flux variable.
// Discovery commands are executed lazily during `ailloy anneal` when the user
// reaches the relevant wizard section.
type DiscoverSpec struct {
	Command  string         `yaml:"command"`             // Shell command to run
	Parse    string         `yaml:"parse,omitempty"`     // Go template to extract label|value pairs from JSON output
	Prompt   string         `yaml:"prompt,omitempty"`    // "select" for dropdown, "input" for freeform (default)
	AlsoSets map[string]int `yaml:"also_sets,omitempty"` // Maps flux var names to extra pipe-segment indices (0=label, 1=value, 2+)
}

// SelectOption declares a static option for a select-type flux variable.
type SelectOption struct {
	Label string `yaml:"label"`
	Value string `yaml:"value"`
}

// FluxVar declares a template variable with type information.
type FluxVar struct {
	Name        string         `yaml:"name"`
	Description string         `yaml:"description,omitempty"`
	Type        string         `yaml:"type"`
	Required    bool           `yaml:"required"`
	Default     string         `yaml:"default,omitempty"`
	Options     []SelectOption `yaml:"options,omitempty"`  // Static options for select type
	Discover    *DiscoverSpec  `yaml:"discover,omitempty"` // Dynamic discovery specification
}

// Dependency declares a dependency on a mold, ingot, or ore. Exactly one of
// Mold, Ingot, or Ore must be set per entry; this is enforced at temper time
// via Dependency.Kind().
//
// `Mold` accepts the same reference syntax as top-level `ailloy cast` — a
// foundry-resolvable name, a git URL, or a local path. `With` carries
// Helm-style sub-chart values that seed the dep's flux at cast time.
type Dependency struct {
	Mold    string         `yaml:"mold,omitempty"`
	Ingot   string         `yaml:"ingot,omitempty"`
	Ore     string         `yaml:"ore,omitempty"`
	Version string         `yaml:"version"`
	As      string         `yaml:"as,omitempty"`   // ore namespace alias; for mold deps, alias used in --set <as>.<key>
	With    map[string]any `yaml:"with,omitempty"` // mold-only: Helm-style values passed into the dep's flux
}

// Kind returns "mold", "ingot", or "ore" based on which field is set. It is
// an error for more than one or none to be set; callers should treat that
// as a configuration problem to surface at temper or pre-cast time.
func (d Dependency) Kind() (string, error) {
	set := 0
	if d.Mold != "" {
		set++
	}
	if d.Ingot != "" {
		set++
	}
	if d.Ore != "" {
		set++
	}
	switch {
	case set > 1:
		return "", fmt.Errorf("dependency entry must set exactly one of 'mold', 'ingot', 'ore'")
	case d.Mold != "":
		return "mold", nil
	case d.Ingot != "":
		return "ingot", nil
	case d.Ore != "":
		return "ore", nil
	default:
		return "", fmt.Errorf("dependency entry has none of 'mold', 'ingot', 'ore' set")
	}
}

// Source returns the non-empty of Mold, Ingot, or Ore. When more than one is
// set (which is invalid per Kind() and should be caught by temper), the order
// is Mold, then Ingot, then Ore — callers should validate via Kind() first if
// they need to detect ambiguity. Returns "" if none is set.
func (d Dependency) Source() string {
	if d.Mold != "" {
		return d.Mold
	}
	if d.Ingot != "" {
		return d.Ingot
	}
	return d.Ore
}

// OutputTarget represents a single output directory or file mapping.
// It supports three YAML forms:
//   - Simple string: "dest/path" (process defaults to true)
//   - Expanded map: {dest: "dest/path", process: false, set: {...}, strategy: "merge"}
//   - List of either form, expanded into multiple targets (multi-destination)
type OutputTarget struct {
	Dest     string         `yaml:"dest"`
	Process  *bool          `yaml:"process,omitempty"`  // nil = true (default)
	Set      map[string]any `yaml:"set,omitempty"`      // per-destination context overrides
	Strategy string         `yaml:"strategy,omitempty"` // "" or "replace" (default) | "merge" | "append"
	// From, if non-empty, overrides the map-key source path with an explicit
	// source. Format: "ore/<namespace>/<path>" addresses a file inside an ore
	// package's blanks/ (or other) tree. Used by consumer molds to reference
	// an ore-shipped template without the ore needing to declare the
	// destination itself.
	From string `yaml:"from,omitempty"`
	// Ext, if non-empty, replaces the extension of every file written under
	// a directory mapping (e.g. ".toml" for Codex agents).
	Ext string `yaml:"ext,omitempty"`
	// Skip suppresses the source entirely. A `targets:` entry no enabled
	// harness supports expands to skip so the source is not auto-discovered.
	Skip bool `yaml:"skip,omitempty"`
	// AgentTarget marks a destination ExpandTargetOutputs expanded with the
	// caller's flux to a built-in harness surface; mold YAML cannot set it.
	AgentTarget bool `yaml:"-"`
}

// ShouldProcess returns whether files under this target should be template-processed.
func (o OutputTarget) ShouldProcess() bool {
	return o.Process == nil || *o.Process
}

// ResolvedFile represents a single file resolved from the output mapping.
type ResolvedFile struct {
	SrcPath  string         // path within SrcFS (e.g., "commands/hello.md")
	DestPath string         // output path (e.g., ".claude/commands/hello.md")
	Process  bool           // whether to apply template processing
	Set      map[string]any // context overrides applied to this render pass
	Strategy string         // "" or "replace" (default) | "merge" | "append"
	// SrcFS identifies the filesystem the source bytes should be read from.
	// nil means the mold's primary fs (the default for legacy mold-only
	// resolution). Set to the ore's fs.FS for ore-supplied output entries
	// and for consumer entries with `from: ore/<ns>/...`.
	SrcFS fs.FS `yaml:"-"`
	// Origin identifies the ore namespace this entry came from, for
	// diagnostics. Empty means the consumer mold itself.
	Origin string `yaml:"-"`
	// AgentTarget marks a built-in harness destination that a `targets:`
	// entry expanded to with the caller's flux (see ExpandTargetOutputs).
	AgentTarget bool `yaml:"-"`
}

// WorkflowGated reports whether f is written only when workflows are
// requested (cast --with-workflows, serve with_workflows). That covers every
// .github/ destination, in each spelling it folds onto .github: any case,
// trailing dots or spaces, an NTFS stream suffix, the 8.3 short name
// GITHUB~N, HFS+-ignorable code points, and \ as a separator. An AgentTarget
// file, such as Copilot's .github/agents, is gated only under
// .github/workflows/, folded the same way.
func (f ResolvedFile) WorkflowGated() bool {
	segs := strings.SplitN(path.Clean(strings.ReplaceAll(f.DestPath, `\`, "/")), "/", 3)
	if !namesGitHub(segs[0]) {
		return false
	}
	return !f.AgentTarget || (len(segs) > 1 && namesWorkflows(segs[1]))
}

// Mold represents a mold.yaml manifest.
type Mold struct {
	APIVersion   string       `yaml:"apiVersion"`
	Kind         string       `yaml:"kind"`
	Name         string       `yaml:"name"`
	Version      string       `yaml:"version"`
	Description  string       `yaml:"description,omitempty"`
	License      string       `yaml:"license,omitempty"`
	Author       Author       `yaml:"author,omitempty"`
	Requires     Requires     `yaml:"requires,omitempty"`
	Flux         []FluxVar    `yaml:"flux,omitempty"`
	Output       any          `yaml:"output,omitempty"`
	Dependencies []Dependency `yaml:"dependencies,omitempty"`
	Ignore       []string     `yaml:"ignore,omitempty"`
}

// LoadMold reads and parses a mold.yaml file from the given path.
func LoadMold(path string) (*Mold, error) {
	cleanPath, err := safepath.Clean(path)
	if err != nil {
		return nil, fmt.Errorf("reading mold manifest: %w", err)
	}
	data, err := os.ReadFile(cleanPath) // #nosec G304 -- path sanitized by safepath.Clean
	if err != nil {
		return nil, fmt.Errorf("reading mold manifest: %w", err)
	}
	return ParseMold(data)
}

// LoadMoldFromFS reads and parses a mold.yaml file from an fs.FS.
func LoadMoldFromFS(fsys fs.FS, path string) (*Mold, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("reading mold manifest from fs: %w", err)
	}
	return ParseMold(data)
}

// ApplyManifestOutputDefault sets flux["output"] from the manifest's top-level
// output: when flux doesn't already have an output mapping. This gives
// mold.yaml's output: field parity with flux.yaml's, while keeping flux.yaml,
// -f files, and --set as higher-precedence overrides.
func ApplyManifestOutputDefault(flux map[string]any, manifest *Mold) {
	if flux == nil || manifest == nil || manifest.Output == nil {
		return
	}
	if _, has := flux["output"]; has {
		return
	}
	flux["output"] = manifest.Output
}

// ParseMold parses raw YAML bytes into a Mold struct.
func ParseMold(data []byte) (*Mold, error) {
	var m Mold
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing mold manifest: %w", err)
	}
	return &m, nil
}
