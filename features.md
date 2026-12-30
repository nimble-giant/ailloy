# Ailloy — Feature Behavioral Contract

Terse, code-backed reference of ailloy's user-facing behaviors. **Regression-prevention contract** and seed for test coverage: do not change these behaviors without updating this file and its tests.

Every entry states behavior + expectation. Deeper docs: `docs/`. Do not duplicate `docs/` or `README.md` here — this is the contract, not a tutorial.

## Core concepts

| Concept | What it is | Composition |
| --- | --- | --- |
| **mold** | A template package: `mold.yaml` manifest + auto-discovered blank templates + optional `ingots/`, `ores/`, `flux.yaml`/`flux.schema.yaml`, output mappings. | Cast into a target project. May declare mold/ingot/ore dependencies in `mold.yaml`. |
| **ingot** | A reusable template fragment (partial), either a bare `ingots/name.md` or a manifest dir (`ingot.yaml` + `files:`). | Embedded into blanks via the `{{ingot "name"}}` template function; rendered with the same flux context; nested ingot calls allowed; circular refs error. |
| **ore** | A versioned behavior package: flux-schema fragment + defaults + optional `output:` mappings + optional `blanks/`. | Overlays a consuming mold: schema/defaults are namespaced under `ore.<namespace>.*`; gated by `{{if .ore.<ns>.enabled}}` (default `enabled: false`). |
| **blank** | A markdown template file inside a mold, auto-discovered from the mold tree (reserved dirs/files excluded). | Rendered by Go `text/template`; supports flux vars, conditionals, ranges, `{{ingot}}`. |

- Reserved files (never installed as blanks): `mold.yaml`, `flux.yaml`, `flux.schema.yaml`, `ingot.yaml`, `ore.yaml`, `README.md`, `LICENSE`, `.ailloyignore`, etc.
- `.ailloyignore` (or `mold.yaml` `ignore:`) excludes files from `cast`/`forge` (not `smelt`).

## cast (`install`)

Renders a mold's blanks with resolved flux and writes them to destination paths in the target project.

- **Flux precedence** (low→high): `mold.yaml` inline `flux:`/`output:` defaults → `flux.yaml` defaults + ore overlays → persisted `~/.ailloy/flux/<slug>.yaml` then `./.ailloy/flux/<slug>.yaml` → `-f`/`--values` files (layered left→right) → `--set key=value` (highest).
- `--set` uses dotted paths (`project.organization=acme`); YAML-structured values parse; plain scalars stay strings.
- Flux validation runs during cast (required non-empty, type conformance); violations warn, not fatal.
- Declared ore and ingot deps are installed before rendering, into `.ailloy/ores/<name>/` and `.ailloy/ingots/<name>/` (under `~/` with `--global`). The **install name** is an ore's `as:`, else its `ore.yaml` `name:`, and each ingot package's `ingot.yaml` `name:`.
  - **Rule** (`mold.CheckInstallName`): an ore's is snake_case, the rule `ore add` applies to its `--as` or name. An ingot's is one path segment that no filesystem opens as `.git`: not empty, no `/`, `\` or `:`, not made only of dots and spaces (`.`, `..`, `...`, `. `), and not `.git` in any spelling `namesGit` folds.
  - **When:** cast, `CastMold` (recast, foundries TUI), transitive deps and anneal resolve and check each of a mold's declared deps that `installed.yaml` does not already record, before installing any of them. A bad name fails that mold with an error naming the dep and the name: none of its deps is installed or recorded in `installed.yaml` or `ailloy.lock`, and none of its files is written. Recast skips such a mold as failed; anneal logs the refusal as a warning. Resolving may still fill the foundry cache. An ore's `as:` is checked before anything is fetched.
  - **Already recorded:** that check skips a dep `installed.yaml` records under the dep's own source and subpath (and `as:`), without resolving it. If its manifest name has gone bad since, cast, `CastMold` and transitive deps refuse it when they resolve the deps for rendering, after the mold's other new deps are installed; anneal does not check it. An ingot dep with no `//subpath` whose packages sit under `ingots/<name>/` records each package under its own subpath, so it never matches: every install resolves it again and checks each package's name.
  - **Other commands:** forge, temper and serve refuse the same molds. `ingot add` checks every package of an ingot before installing any. A mold dep's `as:` is a flux key prefix, never a path, and is not checked.
- `.github/` destinations are cast only with `--with-workflows` (CLI, foundries TUI, recast, transitive deps). The exception is files a `targets:` entry expands to, with the cast's flux, at a `dest`+`ext` a built-in harness declares for that surface (e.g. Copilot's `.github/agents`, `.github/copilot-instructions.md`): they are always cast, except under `.github/workflows/`. The rule is the same for the mold's own entries and an ore's own `output:` entries, on every path listed above and in serve. Paths that only a harness added or overridden in flux (`ore.agent_targets.harnesses`) declares stay gated, as does a plain mapping, even to a built-in harness's path. Expansion tags the exempt files (`ResolvedFile.AgentTarget`, which mold YAML cannot set) and every gate uses `ResolvedFile.WorkflowGated`, which also reads a dest as `.github` (or `workflows` under it) in these spellings, which filesystems open as that directory: any case, trailing dots or spaces, an NTFS stream suffix, the 8.3 short name (`GITHUB~1`), HFS+-ignorable code points, `\` as a separator.
- Without `--with-workflows`, cast, `CastMold` (recast, foundries TUI) and transitive deps refuse with an error, before writing any of that mold's files, a file whose dest is spelled outside `.github/workflows/` but lands there on this filesystem (`mold.DestRoot.LandsInWorkflows`, via `castableFiles`):
  - through an existing symlink anywhere on its path, followed as the kernel does (`..` after a link included), the file itself included (dangling too);
  - into a directory that is `.github/workflows/` by file identity (a junction, a mount, a linked `.github`), also before `workflows/` exists, as a `workflows` name in a directory that is `.github` by identity;
  - or under names `WorkflowGated` folds onto `.github/workflows` in the cast root, also before `.github` exists, however a link or the working directory spells the root's path (a case variant, a firmlink, an 8.3 name, a bind mount).
- Without `--with-workflows`, they also refuse when they cannot check where a file lands (with it, nothing is checked):
  - the cast root (the working directory, or `$HOME` with `--global`) does not resolve;
  - its `.github` or `.github/workflows` is a link to a path that does not exist;
  - a lookup of its `.github`, its `.github/workflows` or a name on the dest's path fails for a reason other than not existing;
  - a link cannot be read;
  - or a link chain is too long to follow.
- Symlinks into `.github/` outside `workflows/` (e.g. `AGENTS.md -> .github/copilot-instructions.md`) are written as before. As for any other dep error, a refused transitive dep fails the cast after the root mold and any earlier deps are cast, and each mold's declared ore and ingot deps are installed before its files resolve, so a mold refused for a dest leaves them installed.
- Writes `.ailloy/installed.yaml` (provenance: source, version, commit, file SHA-256s for uninstall drift). Updates `ailloy.lock` only if it already exists.
- `--claude-plugin` packages rendered output as a Claude Code plugin instead of loose files. It pins `agent.targets=[claude]` and `agent.current_target=claude` and applies per-destination `set:`, so target-gated blanks render into the plugin.

### Output mapping (source → destination)

- Forms: string (`output: .claude` — dirs nested under it, root files at project root); map (`{commands: .claude/commands}`); expanded (`{key: {dest, process, set, strategy}}`).
- **Destinations are canonical** (`mold.CanonicalDest`, applied by `ResolveFiles` and to `from:` entries): every resolved `DestPath` (mold, ore `output:`, `from:`) is cleaned to one project-relative slash path, which the workflow gate, the writers, `installed.yaml` and serve all use (`./AGENTS.md` and `x/../AGENTS.md` are `AGENTS.md`; spellings of one path dedupe, consumer first). Resolution fails, so cast, recast, forge, temper, smelt and the plugin paths error and serve answers `422`, for a dest that is empty, absolute, leaves the project after cleaning, contains `\` or `:`, has a segment made only of dots and spaces (`...`, `. `, `.. `, the rule `mold.CheckInstallDir` applies to install names), or spells the project's `.github` (or `workflows` directly under it) other than exactly that, such as `.GITHUB/`, `.github./` or `GITHUB~1/`. Nested dirs (`docs/.GITHUB/`) are not checked.
- **Never inside `.git`** (`mold.CanonicalDest`, via `namesGit`):
  - **Where and when:** resolution also fails on those same paths, with or without `--with-workflows` or `--global`. Forge writes nothing, and serve answers `422`.
  - **What is refused:** a dest with any segment, after cleaning, that a filesystem opens as `.git`. That covers any case, trailing dots or spaces, HFS+-ignorable code points and the 8.3 name `GIT~N`. Examples: `.git/hooks/pre-commit`, `.git/config`, `sub/.git/config`, `.GIT/config`, and a `.git` file.
  - **Not refused:** `.gitignore`, `.gitattributes`, `.gitmodules`, `.gitkeep` and `.github/`. `a/.git/../b.md` cleans to `a/b.md`.
  - **Limit:** the check is lexical. It does not follow a symlink already in the project that leads into `.git`.
- **One source → many destinations**: a source may list multiple targets, each with its own `dest`, `strategy`, and `set:` render context. Example: `AGENTS.md` written to both `AGENTS.md` and `CLAUDE.md`, each rendered with per-destination `set:` overrides. Resolver emits one file per `(src, dest, set)` tuple; `(dest, set)` tuples are deduped.
- **Strategies** (per target, on existing destination):
  - `replace` (default): whole-file overwrite.
  - `merge`: deep-merge JSON/YAML/TOML by extension (`.json`, `.yaml`/`.yml`, `.toml`; maps/tables merge, arrays and arrays-of-tables concat+dedup, ints preserved; TOML keeps float/datetime types). Errors on unparseable destination unless `--force-replace-on-parse-error`. Comments are not preserved.
  - `append`: markdown only. Wraps content in an idempotent HTML-comment sentinel keyed by mold name (`<!-- ailloy:mold=<name>:start -->…:end -->`); re-cast replaces that block in place, preserving foreign content and other molds' blocks.
- **Agent targets** (`targets: <surface>`): an entry like `agents: {targets: agents}` expands to one destination per enabled harness that declares that surface (`instructions`, `agents`, `skills`, `commands`, `rules`, `mcp`) in the `agent_targets` ore registry (`ores/agent_targets/flux.yaml`, embedded as the built-in default; overridable via `ore.agent_targets.harnesses`). Targets come from `agent.targets`, else `ore.agent_targets.targets` (default `[claude]`). Each pass sets `agent.current_target`, `agent.current_targets`, `agent.format`, `agent.targets`; entry `set`/`strategy`/`process` override. Harnesses sharing a destination are written once; a surface `ext` renames files under a directory (e.g. Codex `.toml`); no matching harness → `skip: true` (source not installed at its identity path); unknown target id or disabled ore errors. An ore's own `targets:` entries expand against the same targets, registry and default as the consumer's: `ResolveFilesWithOreSources` takes the selection as a required `mold.Targets` (`TargetsFor(flux)`, nil flux = the default chain), and the zero `Targets` rejects a `targets:` entry instead of expanding it against every harness. Callers without flux (temper, smelt) expand against every built-in harness. See `docs/agent-targets.md`.
- `ext` (string starting with `.`) and `skip` (bool) are valid in expanded output targets.
- Ingots render with the calling blank's flux, so they see per-destination `set:` context.
- Ore-supplied `output:` entries merge into the consumer's; consumer key wins on collision; two ores claiming the same key (unresolved by consumer) error. Consumer may pull ore blanks via `from: ore/<namespace>/<path>`. Cast, forge, recast (and the foundries TUI cast, both via `CastMold`) and serve apply them. Cast also applies each transitive mold dep's own declared ores: their output expands against the dep's flux, which layers installed ores' defaults under the dep's own, as `CastMold` does. The plugin packaging paths (`cast --claude-plugin`, `CastMold`'s plugin branch, `ailloy plugin`) apply no ore output.

## flux

- Schema sources (precedence): `flux.schema.yaml` > `mold.yaml` inline `flux:` > `mold.yaml` `output:`. Cast, recast and transitive deps merge installed ores' schema entries onto whichever source applies, so an inline `flux:` var is still validated with an ore installed; a mold var wins a name clash. If the installed ores fail to load, those three use the mold's `flux.yaml` and inline `flux:` alone, and `AILLOY_DEBUG=1` logs why.
- `flux.yaml` = defaults + output mapping only (no validation). `flux.schema.yaml` = types + validation, drives the anneal wizard.
- Var fields: `name` (dotted path), `type` (string|bool|int|list|select), `required`, `default`, `options` (for select), `discover` (dynamic population during anneal).
- Ore schema/defaults are authored **unprefixed**; the loader prefixes schema with `ore.<namespace>.` and wraps defaults under `ore.<namespace>:` at merge time. Mold-local values always override installed-ore values on collision.

## anneal (`configure`)

- Interactive wizard that fills flux values per `flux.schema.yaml` and persists them (project/global flux files) for later casts.

## forge (`template`, `blank`)

- Dry-run preview: renders all blanks with resolved flux ("what cast would produce"). Analogous to `helm template`.
- **Ephemeral**: resolves ore deps without writing `.ailloy/ores/`; no `installed.yaml`, no lock update, no provenance recording.
- Default: prints each blank to stdout prefixed `--- <dest> ---` (no trailing ceremony stamp, pipe-safe). `--output <dir>` writes files (respecting strategy). `--debug` prints resolved mapping with origin (mold vs `ore:<ns>`).

## temper (`validate`)

- Auto-detects `mold.yaml` / `ingot.yaml` / `ore.yaml` at root and validates: manifest parse, required fields, semver, `requires.ailloy` constraint, flux types/select options/discover, dependency shape (exactly one of ingot/ore/mold per dep) and install names (as cast checks them, by resolving the deps), output dir existence, template syntax, ingot `files:` existence.
- Ore checks: `kind: ore`, snake_case name, unprefixed schema/defaults, `enabled: bool` required. Ephemerally resolves ore deps and reports overlay collisions / shadowed keys / orphan defaults.
- Non-zero exit on errors; exit 0 on warnings-only.
- `--assay` (alias `--lint`): also renders blanks to a temp dir and runs the assay linter on output (molds only). Supports `--set`, `-f`, `--format`, `--fail-on`, `--max-lines`.

## assay (`lint`)

- Lints rendered AI-instruction output against best-practice rules (severity: error/warning/suggestion). Consumed by `temper --assay`.
- `@path` imports are only recognized outside fenced code blocks (``` or ~~~), matching Claude Code: decorators, annotations and scoped package names in code examples are never flagged by `import-validation` or counted by `context-usage`.

## smelt (`package`)

Packages a mold for distribution. Two output modes via `-o` (`--output-format`); `--output` sets the target directory.

| Mode | Flag | Artifact | Contents |
| --- | --- | --- | --- |
| Tarball (default) | `-o tar` | `<name>-<version>.tar.gz` | mold.yaml, flux.yaml/schema, output-mapped files, full `ingots/` tree. No transitive deps — offline cast needs a warm cache. |
| Binary | `-o binary` | `<name>-<version>` (executable) | Everything in the tarball **plus** the full transitive dep tree (`deps/{molds,ores,ingots}` + `deps/manifest.json`) embedded via stuffbin. Self-contained: casts offline end-to-end. |

- Stuffbin embeds files under archive paths (`disk-path:/archive-path`); the binary unstuffs its own embedded `fs.FS` (`UnstuffFS`) to cast without network or cache.

### Ingot resolution (disk + embedded)

- **Expectation (regression-critical):** `{{ingot "name"}}` MUST resolve when casting a smelted (`-o binary`) mold fully offline — for **both** the mold's own embedded `ingots/` **and** its embedded dependencies' `ingots/`. Do not break offline embedded-ingot resolution for either case. (A prior regression left the mold's own root-level ingots unresolvable in a smelted binary — pin both cases.)
- For on-disk casts, `{{ingot "name"}}` resolves against disk search paths in order: **mold source root → cwd → `.ailloy/` → `~/.ailloy/`** (`buildIngotResolver`). First match wins; manifest ingots concatenate `files:` in order.
- For a smelted-binary cast, embedded ingots are made resolvable regardless of on-disk presence (see `internal/commands/cast_deps.go` / the ingot resolver). The expectation above is the contract; the mechanism (e.g. staging embedded ingots to disk vs. an `fs.FS`-native resolver) is an implementation detail and may change.
- Offline casts prefer the embedded dep store over the network.

## foundry (dependency resolution & versioning)

- A foundry is an **SCM-native registry**: a git repo of molds/ingots/ores. Versions are git tags; no central index required.
- Version refs: `latest`/none (highest semver, always re-resolves), exact (`@v1.2.3`), constraint (`@^1.0.0`, `@~1.2`, `@>=1.0`), branch (`@main`, mutable — warns), SHA (`@abc1234`).
- Resolution uses `git ls-remote --tags` (no clone to pick a version). Monorepo subpaths prefer `<subpath>-v*` tags, falling back to plain tags.
- **`ailloy.lock`** (opt-in via `quench`): pins each dep to an exact commit SHA. On resolve, a locked non-`latest`/branch/SHA ref that still satisfies its constraint skips remote resolution; `latest` always re-resolves.
- **`.ailloy/installed.yaml`**: always written by cast; records source/version/commit/timestamp/file hashes and `InstalledAs` (direct|transitive) for cascade-uninstall.
- Cache: `~/.ailloy/cache/<host>/<owner>/<repo>/` (shared bare clone + per-version snapshots).
- **First clone is partial (regression-critical for large foundries)**: the bare clone is `git clone --bare --filter=blob:none` (commits + trees, no file contents). A cast extracts only `<tag>:<subpath>` (`git archive --prefix=<subpath>/`) after fetching that subtree's missing blobs in one batched round trip; version ranking prefetches the candidate tags' manifests the same way. Casting one mold never downloads or extracts the rest of the foundry. Pre-existing full clones are used as-is. Foundry index clones are blobless too and fetch only `foundry.yaml`.
- **Cache concurrency (regression-critical)**: every cache write for a repo (clone, fetch, snapshot) holds a per-repo lock, in-process plus an OS file lock on `<repo>/.lock` (`flock`/`LockFileEx`), so concurrent casts and `ailloy serve` requests sharing the cache never race; the OS drops the lock if the holder dies. Bare clones and version snapshots are built in a `.tmp-*` sibling and renamed into place, so a half-written one is never read; `.`-prefixed dirs are not listed as versions.

## serve (foundry API)

HTTP server that renders casts just in time for clients without the CLI. Code: `internal/server/` (HTTP surface), `internal/commands/serve*.go` (command + renderer).

- `POST /v1/cast` (JSON) and `GET /v1/cast` (query) take `mold`, `set`, `values`, `targets`, `with_workflows`, `format`; `GET /healthz` is unauthenticated.
- **Auth**: bearer tokens from `--token-file` / `AILLOY_SERVE_TOKENS`, compared in constant time. Refuses to start with neither tokens nor `--public`; tokens and `--public` together error.
- **Source policy**: refuses to start unless given `--allow-source` (non-blank) or `--allow-any-source`; both together error. A renderer with an empty allowlist and no allow-any admits nothing (`403`).
- **Formats**: only `tar` (gzip, default) and `json`. Explicit `format` beats `Accept`; any other named format (`zip`, `ndjson`, `multipart`, …) is `400`; an unrecognised `Accept` falls back to `tar`. Non-UTF-8 content is base64 in json.
- **Cancellation**: a disconnected client cancels its cast: the renderer checks the request context between stages, git commands run under it (`foundry.WithContext`), and the handler writes nothing and frees the slot.
- **Rendering** matches forge/cast output: flux = ore defaults < `flux.yaml` < `mold.yaml` defaults < `values` (top-level replace, like `-f`) < `set` < `targets` (as `agent.targets=[...]`); `targets:` output entries expand for those harnesses only, and an unknown target id is `422`. Empty renders skipped; `.github/` excluded unless `with_workflows`, in any spelling `ResolvedFile.WorkflowGated` folds, with cast's exception for built-in harness files outside `.github/workflows/`. Serve cannot see the client's filesystem, so it applies no symlink check. Merge/append files are returned as the rendered fragment with their strategy reported, never merged server-side.
- **Isolation (security-critical)**: only remote refs (`400` for local paths); `--allow-source` entries match whole path segments, case-insensitive (`403` otherwise); ingots resolve from the requested mold's FS plus its declared ingot deps (mounted in memory at `ingots/<name>/`, mold's own ingots win on collision), never the server's cwd/`.ailloy/`/`~/.ailloy/`; no persisted flux, no `ailloy.lock`; process runs in a fresh temp workdir unless `--workdir` is given. Output paths that are absolute, escape the root, or contain `\` or `:` (Windows drive/stream forms) are refused (`422`): first by the resolver (`resolving output files: …`, which also refuses `.github` alias spellings and any `.git` segment), then again by `safeArchivePath`. A dependency whose install name cast refuses is `422` (`resolving mold dependencies: …`); any other dependency error, such as one that cannot be fetched, stays `502`. Renderer errors that aren't a `server.Error` return a generic `500 internal error`; details go only to the server log. Other 5xx bodies (e.g. `502`) keep the reason but have absolute paths and URLs (incl. scp-style `user@host:path`) replaced with `<path>`/`<url>` and are capped at 1 KiB.
- `--max-concurrent` caps in-flight casts; overflow returns `503` + `Retry-After`.

## Other commands (behavior summaries)

- **recast** (`upgrade`): re-resolve installed molds to newer versions and re-render, ore-supplied `output:` entries included, as cast does; refreshes `installed.yaml` and (if present) `ailloy.lock`. Layers `--set`/`-f`/`--with-workflows` on top of the original cast's recorded options.
- **quench**: opt into `ailloy.lock` by pinning everything in `installed.yaml`; `--verify` is a CI drift check.
- **uninstall**: removes a cast mold's recorded files, then cascade-removes the ingots and ores it orphans. Uninstall, recast's prune of deps a mold no longer declares, `ore remove` and `ingot remove` remove nothing while an artifact they would remove is recorded under an install name (alias, else name) that is not one path segment (`mold.CheckInstallDir`), and the error names the artifact and the name. Legacy names in one segment that a new install would refuse still remove. Uninstall checks before it deletes any of the mold's files, also with `--dry-run`; recast logs its prune refusal as a warning.
- **evolve** (`reinstall`): self-upgrade the ailloy binary from the latest GitHub release; refuses on Homebrew installs.
- **cache clear**: clear on-disk cache under `~/.ailloy/cache/` (`--molds`, `--indexes`, `--dry-run`, `--yes`).
- **mold new/list/show**: scaffold / list / display molds.
