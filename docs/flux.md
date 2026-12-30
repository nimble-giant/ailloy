# Flux Variables

Flux is Ailloy's configuration system for templating blanks with project-specific values. It works like Helm's values — define defaults in your mold, override them at install time, and reference them in blanks with Go template syntax.

## File Layout

A mold can define flux variables in up to three places:

| File | Purpose | Required |
|------|---------|----------|
| `flux.yaml` | Default values and output mappings | Optional |
| `flux.schema.yaml` | Type validation and wizard prompts | Optional |
| `mold.yaml` `flux:` section | Inline variable declarations (fallback) | Optional |

### `flux.yaml`

Default values for your mold's template variables, plus the `output:` mapping that controls where files are installed. This is the primary configuration file:

```yaml
output:
  commands: .claude/commands
  skills: .claude/skills
  workflows:
    dest: .github/workflows
    process: false

project:
  organization: my-org
  board: Engineering

scm:
  provider: GitHub
  cli: gh
  base_url: https://github.com
```

### `flux.schema.yaml`

Type information and validation rules for flux variables. When present, it drives the interactive wizard during `ailloy anneal` and enables validation during `cast` and `forge`:

```yaml
- name: project.organization
  type: string
  required: true
  description: "GitHub org name"
- name: project.board
  type: string
  description: "Default project board"
- name: scm.provider
  type: select
  description: "Source control provider"
  options:
    - label: GitHub
      value: github
    - label: GitLab
      value: gitlab
```

### `mold.yaml` `flux:` section

An alternative to `flux.schema.yaml` — declare variables inline in the manifest. If both exist, `flux.schema.yaml` takes precedence at runtime:

```yaml
apiVersion: v1
kind: mold
name: my-mold
version: 1.0.0
flux:
  - name: project.organization
    type: string
    required: true
```

### `mold.yaml` `output:` field

`mold.yaml` may also declare a top-level `output:` mapping with the same syntax as `flux.yaml`'s `output:`. It acts as a fallback that's overridden by `flux.yaml`, `-f` value files, and `--set`. Useful for molds that ship sensible default destinations without requiring a separate `flux.yaml`:

```yaml
apiVersion: v1
kind: mold
name: my-mold
version: 1.0.0
output:
  commands: .claude/commands
  skills: .claude/skills
```

## Value Precedence

When blanks are rendered with `forge` or `cast`, flux values are resolved in this order (lowest to highest priority):

1. **`mold.yaml` `flux:` schema defaults and `output:` field** — Default values from inline declarations
2. **`flux.yaml` defaults** — Values shipped with the mold
3. **`-f, --values` files** — Override files passed at install time (left to right, later files win)
4. **`--set` flags** — Highest priority, set individual values from the command line

```bash
# Layer 3: -f file overrides
ailloy cast ./my-mold -f team-values.yaml -f env-overrides.yaml

# Layer 4: --set overrides (highest priority)
ailloy cast ./my-mold --set project.organization=my-org --set scm.provider=GitLab

# Combined
ailloy cast ./my-mold -f team-values.yaml --set project.organization=my-org
```

### Setting values from the TUI

The `ailloy foundries` TUI also has a flux value picker — press `f` from
Discover or Installed to set values for the highlighted mold without typing
`--set` flags by hand. The picker can write to a project flux file, a global
flux file, or thread the overrides into the next cast as session-only
`--set` values. See [Interactive TUI → Flux value picker](foundry.md#flux-value-picker).

## Nested Values and Dotted Paths

Flux values use standard YAML nesting. In blanks, reference them with dotted paths:

```yaml
# flux.yaml
project:
  organization: my-org
  board: Engineering
scm:
  provider: GitHub
```

```markdown
# In a blank
Organization: {{ project.organization }}
Board: {{ project.board }}
Provider: {{ scm.provider }}
```

The `--set` flag also uses dotted paths to set nested values:

```bash
ailloy cast ./my-mold --set project.organization=my-org
# Creates: project: { organization: my-org }
```

## Schema Types

The `type` field in `flux.schema.yaml` (or `mold.yaml` `flux:`) controls validation and wizard prompts:

| Type | Description | Wizard Prompt | Validation |
|------|-------------|---------------|------------|
| `string` | Any text value | Text input | Any non-empty string |
| `bool` | Boolean flag | Toggle | Must be `true` or `false` |
| `int` | Integer number | Numeric input | Must parse as integer |
| `list` | Comma-separated values | Text input | Non-empty string |
| `select` | Fixed set of choices | Dropdown | Any value (runtime check) |

### Select type

Use `type: select` with static options for variables that have a fixed set of choices:

```yaml
- name: scm.provider
  type: select
  description: "Source control provider"
  options:
    - label: GitHub
      value: github
    - label: GitLab
      value: gitlab
    - label: Bitbucket
      value: bitbucket
```

### Schema discovery

Flux variables can declare a `discover` block to dynamically populate options from external commands during `ailloy anneal`:

```yaml
- name: project.id
  type: string
  description: "Default project board"
  discover:
    command: "gh api graphql -f query='...' -f org='{{.project.organization}}'"
    parse: |
      {{- range .data.organization.projectsV2.nodes -}}
      {{ .title }}|{{ .id }}|{{ .title }}|{{ .number }}
      {{ end -}}
    also_sets:
      project.board: 0
      project.number: 1
    prompt: select
```

| Field | Required | Description |
|-------|----------|-------------|
| `command` | Yes | Shell command to execute. Supports `{{.variable}}` template expansion against current flux values. |
| `parse` | No | Go template applied to JSON output. Each line should be `label\|value` or just `value`. Extra segments beyond `label\|value` are available to `also_sets`. If omitted, each line of stdout becomes an option. |
| `prompt` | No | `"select"` for a dropdown, `"input"` for freeform text (default). |
| `also_sets` | No | Maps flux variable names to extra segment indices (0-based). A single selection can populate multiple variables. |

Discovery commands run lazily during `ailloy anneal` when the user reaches the relevant wizard section. If a command's template dependencies (e.g., `{{.project.organization}}`) are not yet populated, the wizard shows a waiting placeholder until the user fills them in. If a command fails, the wizard falls back to manual input with a warning.

## Output Mapping

The `output:` key in `flux.yaml` defines where each source directory in your mold maps to in the target project. It supports three forms:

### Map output (recommended)

Each key maps a source directory to a destination path:

```yaml
output:
  commands: .claude/commands
  skills: .claude/skills
```

### Expanded map

Per-directory options like disabling template processing:

```yaml
output:
  commands: .claude/commands
  workflows:
    dest: .github/workflows
    process: false          # skip Go template processing
```

### `strategy` — merge or replace output files

Each output entry accepts an optional `strategy` field controlling how `cast`
writes the destination when a file already exists:

| value     | behavior                                                                                                       |
| --------- | -------------------------------------------------------------------------------------------------------------- |
| (omitted) | Same as `replace`.                                                                                             |
| `replace` | Whole-file overwrite. Default.                                                                                 |
| `merge`   | Deep-merge with the existing file (JSON/YAML/TOML only).                                                       |
| `append`  | Idempotent text append for markdown files. Each mold's content goes into a sentinel block keyed by mold name.  |

**Use `strategy: merge` when multiple molds need to contribute to a shared
config file.** The motivating example: several molds each declare MCP server
entries in `opencode.json`, and the user expects them to combine instead of
the last cast clobbering the first.

```yaml
output:
  mcp:
    - dest: opencode.json
      strategy: merge
      set:
        agent.current_target: opencode
```

#### Merge semantics

- Detected by extension (`.json`, `.yaml`, `.yml`, `.toml`). Other extensions silently fall back to replace.
- **Maps**: deep-merge. Existing keys keep their position; new keys are appended.
- **Arrays**: concat with deep-equality dedupe (base entries first, then overlay-only).
- **Type mismatch** (e.g., scalar replaced by a map): overlay wins.
- **Non-existent destination**: the new content is written verbatim.
- **JSON output**: 2-space indented, key insertion order preserved, integers preserved as integers (no float coercion).
- **YAML output**: 2-space indented, key insertion order preserved. Comments and anchors are *not guaranteed* to survive round-tripping.
- **TOML output**: key order preserved within each table, except that a table's plain `key = value` pairs are written before its sub-tables (TOML requires it). Arrays of tables (`[[name]]`) concat with dedupe like any array, so a mold can add its own `[[github.pr_monitor]]` entry without touching the user's. Integers, floats (`1.0` stays a float), and offset/local date-times keep their types. Inline tables are rewritten as standard `[table]` sections, dotted keys as nested tables, and comments are dropped.

#### Malformed existing files

If the destination is hand-edited and no longer parses as JSON/YAML/TOML, `cast`
errors out by default to avoid clobbering the user's work. Re-run with
`--force-replace-on-parse-error` to overwrite:

```bash
ailloy cast ./my-mold --force-replace-on-parse-error
```

The same `strategy: merge` behavior applies to `ailloy forge --output <dir>`, so iterative previews against an existing output directory merge instead of clobbering. `forge` (without `--output`) prints rendered content to stdout and is unaffected — there is no destination file to merge against.

#### `strategy: append` (markdown only)

When multiple molds each contribute a section to a shared markdown file (e.g., a project `AGENTS.md`), declare `strategy: append`:

```yaml
output:
  AGENTS.md:
    dest: AGENTS.md
    strategy: append
```

The cast pipeline wraps each mold's rendered content in a sentinel block keyed by the mold's name:

```markdown
<!-- ailloy:mold=wiki:start -->
... wiki's content ...
<!-- ailloy:mold=wiki:end -->
```

Re-casting the same mold updates only its block in place — no duplicates. Foreign content (hand-edited intros, prose between blocks) is preserved across re-casts. Casting two different molds into the same file produces two distinct blocks in cast order.

**Limitations:**

- v1 supports only `.md` and `.markdown` extensions. Other extensions return an error so authors get explicit feedback.
- The sentinel format uses HTML comments (`<!-- ... -->`), which renders invisibly in markdown viewers but is syntactically a comment.

### String output

All top-level directories go under a single parent:

```yaml
output: .claude
# commands/ → .claude/commands/
# skills/ → .claude/skills/
```

### No output key

Files are placed at their source paths (identity mapping):

```yaml
# omitting output: means commands/my-cmd.md → commands/my-cmd.md
```

Since `output:` lives in flux, consumers can override destination paths using `-f` value files or `--set` flags. This makes the same mold portable across different AI coding tools:

```yaml
# team-claude.yaml — for Claude Code users
output:
  commands: .claude/commands
  skills: .claude/skills

# team-cursor.yaml — for Cursor users
output:
  rules: .cursor/rules

# team-windsurf.yaml — for Windsurf users
output:
  rules: .windsurf/rules
```

```bash
# Install for Claude Code (default)
ailloy cast ./my-mold

# Install for Cursor
ailloy cast ./my-mold -f team-cursor.yaml
```

For more multi-tool targeting patterns, see [Targeting Different AI Tools](blanks.md#targeting-different-ai-tools).

The `ingots/` directory and hidden directories (starting with `.`) are always excluded from output resolution.

### Destination paths

A destination is a path relative to the project root, written with forward slashes. Ailloy cleans it before use, so `./AGENTS.md` and `docs/../AGENTS.md` both install, and are recorded, as `AGENTS.md`. Resolution stops with an error, in `cast`, `forge`, `temper`, `smelt` and `serve`, for a destination that:

- is absolute, or climbs out of the project (`../shared/x.md`);
- contains a backslash or a colon;
- has a segment made only of dots and spaces, such as `...` or `.. `, which Windows can read as `.` or `..`;
- spells `.github` (or `workflows` inside it) any way other than exactly that, for example `.GITHUB/workflows`, `.github./workflows` or `GITHUB~1/workflows`. A case-insensitive or Windows filesystem reads those as the project's `.github/`.
- has a segment, anywhere in the path, that a filesystem opens as `.git`:
  - `.git` itself, or a spelling such as `.GIT`, `.git.` or `GIT~1`;
  - for example `.git/hooks/pre-commit` or `vendor/lib/.git/config`.

  Git runs hooks and reads its config from there, so no destination may point into it, whatever flags you pass. `.gitignore`, `.gitattributes` and `.gitmodules` are fine.

Workflows still install only with `ailloy cast --with-workflows`. Without the flag, cast also refuses to write a file that would land in `.github/workflows/` through a symlink in your project, and stops when it cannot check where a file would land.

## Validation

When a `flux.schema.yaml` (or `mold.yaml` `flux:` section) is present, Ailloy validates flux values during `cast` and `forge`:

- **Required fields** — Variables marked `required: true` must be present and non-empty
- **Type checking** — Values must match their declared type (e.g., bools must be `true`/`false`, ints must parse as integers)
- **Select type** — Select variables must have `options` or a `discover` block
- **Discovery** — Discovery blocks must have a `command` field; `prompt` must be `"select"` or `"input"`

Validation errors are logged as warnings during rendering. Use `ailloy temper` to run full validation before distributing your mold. See the [Validation guide](temper.md) for details.

## Examples

### Minimal flux.yaml

```yaml
output:
  commands: .claude/commands
```

### Full flux.yaml

```yaml
output:
  commands: .claude/commands
  skills: .claude/skills
  workflows:
    dest: .github/workflows
    process: false

project:
  organization: my-org
  board: Engineering
  number: "42"

scm:
  provider: GitHub
  cli: gh
  base_url: https://github.com

api:
  post_review: |-
    gh api repos/:owner/:repo/pulls/<pr-number>/reviews \
      --method POST \
      --field body="<summary>"
```

### Override file (team-values.yaml)

```yaml
project:
  organization: acme-corp
  board: Platform Team

scm:
  provider: GitLab
  cli: glab
  base_url: https://gitlab.com
```

```bash
ailloy cast ./my-mold -f team-values.yaml
```
