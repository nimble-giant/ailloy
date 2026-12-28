package mold

import (
	"path"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func agentsOreSource() OreSource {
	return OreSource{
		Namespace: "fanout",
		FS: fstest.MapFS{
			"ore.yaml":                  &fstest.MapFile{Data: []byte("kind: ore\nname: fanout\n")},
			"blanks/agents/reviewer.md": &fstest.MapFile{Data: []byte("agent for {{ .agent.current_target }}\n")},
		},
		Output: map[string]any{
			"blanks/agents": map[string]any{"targets": "agents"},
		},
	}
}

func destsFrom(resolved []ResolvedFile, origin string) []string {
	var out []string
	for _, r := range resolved {
		if r.Origin == origin {
			out = append(out, r.DestPath)
		}
	}
	sort.Strings(out)
	return out
}

func dirsFrom(resolved []ResolvedFile, origin string) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range destsFrom(resolved, origin) {
		if dir := path.Dir(d); !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return out
}

// Given a mold that depends on an ore whose output maps blanks/agents with
// `targets: agents`
// When its files resolve for agent.targets=[codex]
// Then the only destination the ore contributes is codex's
func TestResolveFilesWithOreSources_OreTargetsHonorRequestedHarnesses(t *testing.T) {
	moldFS := fstest.MapFS{
		"mold.yaml": &fstest.MapFile{Data: []byte("name: c\n")},
		"README.md": &fstest.MapFile{Data: []byte("# c\n")},
	}
	flux := map[string]any{"agent": map[string]any{"targets": []any{"codex"}}}

	cases := map[string]any{
		"auto-discovered consumer": nil,
		"explicit consumer output": map[string]any{"README.md": "docs/README.md"},
	}
	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			resolved, err := ResolveFilesWithOreSources(output, moldFS, []OreSource{agentsOreSource()}, TargetsFor(flux))
			if err != nil {
				t.Fatalf("ResolveFilesWithOreSources: %v", err)
			}
			got := destsFrom(resolved, "fanout")
			want := []string{".codex/agents/reviewer.toml"}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("ore destinations = %v, want %v", got, want)
			}
			for _, r := range resolved {
				if r.Origin == "fanout" && r.Set["agent.current_target"] != "codex" {
					t.Errorf("%s: agent.current_target = %v, want codex", r.DestPath, r.Set["agent.current_target"])
				}
			}
		})
	}
}

// Given a mold and its ore that both map agents with `targets: agents`
// When its files resolve without agent.targets
// Then the ore expands to exactly the harnesses the mold's own entry does
func TestResolveFilesWithOreSources_OreTargetsShareConsumerDefault(t *testing.T) {
	moldFS := fstest.MapFS{
		"mold.yaml":        &fstest.MapFile{Data: []byte("name: c\n")},
		"agents/helper.md": &fstest.MapFile{Data: []byte("helper\n")},
	}
	output := map[string]any{"agents": map[string]any{"targets": "agents"}}

	cases := map[string]struct {
		flux map[string]any
		want []string
	}{
		"built-in default":          {flux: map[string]any{}, want: []string{".claude/agents"}},
		"ore.agent_targets.targets": {flux: testRegistryFlux("claude", "opencode"), want: []string{".claude/agents", ".opencode/agents"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resolved, err := ResolveFilesWithOreSources(output, moldFS, []OreSource{agentsOreSource()}, TargetsFor(tc.flux))
			if err != nil {
				t.Fatalf("ResolveFilesWithOreSources: %v", err)
			}
			if got := dirsFrom(resolved, ""); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("mold's own agents dirs = %v, want %v", got, tc.want)
			}
			if got := dirsFrom(resolved, "fanout"); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ore agents dirs = %v, want %v", got, tc.want)
			}
		})
	}
}

// Given a resolver call whose harness selection was never resolved
// When the mold or one of its ores maps an entry with `targets:`
// Then resolution fails instead of fanning out to every harness
func TestResolveFilesWithOreSources_UnresolvedTargetsRejectTargetsEntry(t *testing.T) {
	moldFS := fstest.MapFS{
		"mold.yaml":        &fstest.MapFile{Data: []byte("name: c\n")},
		"agents/helper.md": &fstest.MapFile{Data: []byte("helper\n")},
	}

	_, err := ResolveFilesWithOreSources(nil, moldFS, []OreSource{agentsOreSource()}, Targets{})
	if err == nil || !strings.Contains(err.Error(), `"fanout"`) || !strings.Contains(err.Error(), "targets") {
		t.Fatalf("ore targets entry with unresolved Targets: err = %v, want an error naming the ore and targets", err)
	}

	output := map[string]any{"agents": map[string]any{"targets": "agents"}}
	if _, err := ResolveFilesWithOreSources(output, moldFS, nil, Targets{}); err == nil || !strings.Contains(err.Error(), "targets") {
		t.Fatalf("mold targets entry with unresolved Targets: err = %v, want an error naming targets", err)
	}
}

func TestResolveFilesWithOreSources_UnresolvedTargetsAllowPlainEntries(t *testing.T) {
	moldFS := fstest.MapFS{"mold.yaml": &fstest.MapFile{Data: []byte("name: c\n")}}
	src := agentsOreSource()
	src.Output = map[string]any{"blanks/agents": ".claude/agents"}

	resolved, err := ResolveFilesWithOreSources(nil, moldFS, []OreSource{src}, Targets{})
	if err != nil {
		t.Fatalf("ResolveFilesWithOreSources: %v", err)
	}
	if got, want := destsFrom(resolved, "fanout"), []string{".claude/agents/reviewer.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ore destinations = %v, want %v", got, want)
	}
}

func TestTargetsFor_NilFluxUsesDefault(t *testing.T) {
	moldFS := fstest.MapFS{"mold.yaml": &fstest.MapFile{Data: []byte("name: c\n")}}

	resolved, err := ResolveFilesWithOreSources(nil, moldFS, []OreSource{agentsOreSource()}, TargetsFor(nil))
	if err != nil {
		t.Fatalf("ResolveFilesWithOreSources: %v", err)
	}
	if got, want := destsFrom(resolved, "fanout"), []string{".claude/agents/reviewer.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ore destinations = %v, want %v", got, want)
	}
}
