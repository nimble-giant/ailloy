package commands

import (
	"context"
	"fmt"
	"io/fs"

	"dario.cat/mergo"
	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
)

// EphemeralOreResolver resolves ore deps for a single command run without
// touching disk under .ailloy/. Used by forge and temper to preview a mold's
// merged schema/defaults without performing an install. Held overlays and
// defaults are suitable for passing into MergeFluxSchema and merging into a
// mold's own flux defaults.
type EphemeralOreResolver struct {
	overlays []mold.OverlaySchema
	defaults map[string]any
	// sources records each resolved ore's fs.FS, namespace, and any
	// ore-supplied `output:` overlay extracted from its flux.yaml. Used by
	// cast/forge to merge ore-supplied output mappings into the consumer
	// mold's output and to resolve `from:` selectors that point into an
	// ore's blanks/ tree.
	sources []mold.OreSource
	// ingots records each package discovered in declared ingot deps, in
	// declaration order. Callers that render without installing (serve)
	// mount these so {{ingot "name"}} resolves as it would after a cast.
	ingots []IngotSource
}

// IngotSource is one ingot package resolved from a declared ingot dep: its
// manifest name and an fs.FS rooted at the package (ingot.yaml at its root).
type IngotSource struct {
	Name string
	FS   fs.FS
}

// IngotSources returns the ingot packages resolved from declared ingot deps.
// Empty for nil receiver.
func (r *EphemeralOreResolver) IngotSources() []IngotSource {
	if r == nil {
		return nil
	}
	return r.ingots
}

// Overlays returns the prefixed schema overlays produced from declared ore
// deps, one per dep. Order matches manifest.Dependencies (after sort by source
// inside MergeFluxSchema).
func (r *EphemeralOreResolver) Overlays() []mold.OverlaySchema {
	if r == nil {
		return nil
	}
	return r.overlays
}

// Defaults returns the ore-namespace defaults map produced from declared ore
// deps. Shape: {"ore": {"<name>": {<flux.yaml contents>}, ...}}.
func (r *EphemeralOreResolver) Defaults() map[string]any {
	if r == nil {
		return nil
	}
	return r.defaults
}

// OreSources returns one OreSource per resolved ore dep, carrying the
// namespace, the ore's fs.FS, and any ore-supplied output overlay extracted
// from its flux.yaml. Empty for nil receiver.
func (r *EphemeralOreResolver) OreSources() []mold.OreSource {
	if r == nil {
		return nil
	}
	return r.sources
}

// ResolveDepsEphemeral walks manifest.Dependencies and resolves each ore
// without copying into .ailloy/. Ingot and mold deps are validated for
// parseability but contribute nothing to the schema/defaults merge. Returns
// an empty resolver for nil/empty deps.
//
// allowLocalDeps mirrors the security rule from installDeclaredDeps: when
// the parent mold itself was resolved from a remote source, local-path deps
// are refused to prevent exfiltration via the forge/temper preview path.
func ResolveDepsEphemeral(manifest *mold.Mold, allowLocalDeps bool) (*EphemeralOreResolver, error) {
	return ResolveDepsEphemeralContext(context.Background(), manifest, allowLocalDeps)
}

// ResolveDepsEphemeralContext is ResolveDepsEphemeral with a context: it
// stops between dependencies and cancels in-flight fetches once ctx is done.
//
// It refuses an ore or ingot whose install name cast would refuse
// (mold.CheckInstallName), so forge, temper and serve refuse the molds cast
// does; an ore's as: is checked before anything is fetched.
func ResolveDepsEphemeralContext(ctx context.Context, manifest *mold.Mold, allowLocalDeps bool) (*EphemeralOreResolver, error) {
	r := &EphemeralOreResolver{defaults: map[string]any{}}
	if manifest == nil || len(manifest.Dependencies) == 0 {
		return r, nil
	}

	for _, d := range manifest.Dependencies {
		if kind, kerr := d.Kind(); kerr == nil && kind == "ore" && d.As != "" {
			if err := checkDepName(kind, d.Source(), "as:", d.As); err != nil {
				return nil, err
			}
		}
	}

	for _, d := range manifest.Dependencies {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		kind, kerr := d.Kind()
		if kerr != nil {
			return nil, fmt.Errorf("invalid dependency: %w", kerr)
		}

		ref := d.Source()
		if !allowLocalDeps && !foundry.IsRemoteReference(ref) {
			return nil, fmt.Errorf("dependency %q is a local path, but the mold was resolved from a remote source; refusing", ref)
		}

		// Resolve into the foundry cache (or stat a local dir). Never copies.
		fsys, _, _, _, _, err := resolveDepFSContext(ctx, ref, d.Version, false)
		if err != nil {
			return nil, fmt.Errorf("resolving %s %s: %w", kind, ref, err)
		}

		if kind == "ingot" {
			// Discover packages the same way cast's installer does (a root
			// ingot.yaml, or one package per ingots/<name>/). Ingots don't
			// contribute to flux schema/defaults; they're recorded for
			// callers that resolve {{ingot}} without installing.
			pkgs, err := mold.DiscoverIngotPackages(fsys)
			if err != nil {
				return nil, fmt.Errorf("invalid ingot manifest at %s: %w", ref, err)
			}
			if len(pkgs) == 0 {
				return nil, fmt.Errorf("invalid ingot manifest at %s: no ingot.yaml found", ref)
			}
			for _, pkg := range pkgs {
				if err := checkDepName(kind, ref, ingotNameField(pkg), pkg.Name); err != nil {
					return nil, err
				}
				pkgFS := fsys
				if pkg.Root != "." {
					if pkgFS, err = fs.Sub(fsys, pkg.Root); err != nil {
						return nil, fmt.Errorf("scoping ingot %s at %s: %w", pkg.Name, ref, err)
					}
				}
				r.ingots = append(r.ingots, IngotSource{Name: pkg.Name, FS: pkgFS})
			}
			continue
		}

		if kind == "mold" {
			// Validate the mold manifest parses, but don't add anything to
			// overlays — mold-on-mold deps are resolved transitively by the
			// cast pipeline, not through the ore schema/defaults merge.
			if _, err := mold.LoadMoldFromFS(fsys, "mold.yaml"); err != nil {
				return nil, fmt.Errorf("invalid mold manifest at %s: %w", ref, err)
			}
			continue
		}

		// kind == "ore"
		ore, err := mold.LoadOreFromFS(fsys, "ore.yaml")
		if err != nil {
			return nil, fmt.Errorf("invalid ore manifest at %s: %w", ref, err)
		}
		if ore.Kind != "ore" {
			return nil, fmt.Errorf("manifest at %s has kind=%q, expected 'ore'", ref, ore.Kind)
		}
		installName, field := oreInstallName(d, ore)
		if err := checkDepName(kind, ref, field, installName); err != nil {
			return nil, err
		}

		// Namespace precedence: mold.yaml `as:` (consumer override) wins;
		// otherwise the publisher's manifest namespace (Namespace if set,
		// else Name).
		name := ore.EffectiveNamespace()
		if d.As != "" {
			name = d.As
		}

		schema, err := mold.LoadFluxSchema(fsys, "flux.schema.yaml")
		if err != nil {
			return nil, fmt.Errorf("loading ore schema at %s: %w", ref, err)
		}
		prefix := "ore." + name + "."
		prefixed := make([]mold.FluxVar, 0, len(schema))
		for _, e := range schema {
			pe := e
			pe.Name = prefix + e.Name
			prefixed = append(prefixed, pe)
		}
		r.overlays = append(r.overlays, mold.OverlaySchema{Source: "ore:" + name, Entries: prefixed})

		oreDefaults, err := mold.LoadFluxFile(fsys, "flux.yaml")
		if err != nil {
			return nil, fmt.Errorf("loading ore defaults at %s: %w", ref, err)
		}
		if oreDefaults == nil {
			oreDefaults = map[string]any{}
		}
		// Pull the optional `output:` overlay out of the ore's flux.yaml
		// BEFORE wrapping the remaining defaults under ore.<name>. — output
		// belongs in the consumer's top-level output map, not under the
		// ore namespace.
		oreOutput := mold.ExtractOreOutput(oreDefaults)
		r.sources = append(r.sources, mold.OreSource{
			Namespace: name,
			FS:        fsys,
			Output:    oreOutput,
		})
		nsMap, _ := r.defaults["ore"].(map[string]any)
		if nsMap == nil {
			nsMap = map[string]any{}
			r.defaults["ore"] = nsMap
		}
		nsMap[name] = oreDefaults
	}

	return r, nil
}

// MergeInto merges the resolver's overlays/defaults into the given base
// schema and defaults from a mold's own files, returning the merged result
// plus an OreLoadReport. Mold-wins precedence is preserved (base wins on
// collision). Safe to call on a nil receiver — returns the base values
// unchanged with an empty report.
func (r *EphemeralOreResolver) MergeInto(baseSchema []mold.FluxVar, baseDefaults map[string]any) ([]mold.FluxVar, map[string]any, mold.OreLoadReport, error) {
	if r == nil {
		return baseSchema, baseDefaults, mold.OreLoadReport{}, nil
	}
	merged, report, err := mold.MergeFluxSchema(baseSchema, r.overlays)
	if err != nil {
		return nil, nil, report, err
	}
	out := map[string]any{}
	// Mold-wins on collision via mergo.WithOverride; ores layered first.
	if err := mergo.Merge(&out, r.defaults); err != nil {
		return nil, nil, report, fmt.Errorf("merging ore defaults: %w", err)
	}
	if err := mergo.Merge(&out, baseDefaults, mergo.WithOverride); err != nil {
		return nil, nil, report, fmt.Errorf("merging mold defaults over ore defaults: %w", err)
	}
	return merged, out, report, nil
}
