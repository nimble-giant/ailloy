# Serving Casts over HTTP with `ailloy serve`

`ailloy serve` runs the **foundry API**: an HTTP server that resolves a mold from a foundry, renders it just in time, and returns the cast. Teams can host it once and let everyone else fetch casts with `curl`, a CI step, or an editor integration, with no ailloy CLI installed.

```bash
# On the host
echo "$(openssl rand -hex 32)" > tokens.txt
ailloy serve --addr :8080 --token-file tokens.txt --allow-source github.com/acme

# Anywhere else
curl -fsS -H "Authorization: Bearer $TOKEN" \
  "https://ailloy.acme.dev/v1/cast?mold=github.com/acme/molds@^1&set=project.organization=acme" \
  | tar xz
```

The response is exactly what `ailloy cast` would write into the project, rendered on the server.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--addr` | `127.0.0.1:8080` | Listen address. Use `:8080` to listen on all interfaces. |
| `--token-file` | none | Accepted bearer tokens, one per line (`#` comments allowed). |
| `--public` | `false` | Serve casts with no authentication. |
| `--allow-source` | none | Only cast molds from this `host/owner[/repo]`. Matches whole path segments, case-insensitively: `github.com/acme` admits `github.com/acme/molds` but not `github.com/acme-evil/molds`. Repeatable. This or `--allow-any-source` is required. |
| `--allow-any-source` | `false` | Cast molds from any git host the server can reach. Mutually exclusive with `--allow-source`. |
| `--max-concurrent` | `8` | Casts rendered at once. Extra requests get `503` with `Retry-After`. |
| `--workdir` | temp dir | Working directory for the server process. |

Tokens can also come from `AILLOY_SERVE_TOKENS` (comma-separated). The server refuses to start without at least one token unless `--public` is passed, so it is never open by accident.

It also refuses to start without a source policy. A server with no allowlist would fetch from any git host its credentials and network can reach, internal hosts included, so you either name the foundries with `--allow-source` or opt in to that with `--allow-any-source`.

## Public or private

- **Private**: give the server git credentials for your private foundries (an SSH key or a credential helper, exactly as for `ailloy cast`) and hand out bearer tokens. Only token holders can read those molds through the API.
- `--allow-source` gates the requested mold. Its declared dependencies are fetched from wherever the mold says.
- **Public**: pass `--public` with `--allow-source` naming the foundries you intend to share.

## `POST /v1/cast`

```json
{
  "mold": "github.com/acme/molds@^1.0",
  "set": ["project.organization=acme"],
  "values": {"project": {"board": "Engineering"}},
  "targets": ["claude", "codex"],
  "with_workflows": false,
  "format": "json"
}
```

| Field | Same as | Notes |
| --- | --- | --- |
| `mold` | `cast <ref>` | Required. Remote foundry references only. |
| `set` | `--set` | `key=value` strings, applied in order. |
| `values` | `-f`/`--values` | Inline flux values, layered below `set`. |
| `targets` | `--set agent.targets=[...]` | Agent harnesses to cast for. Applied last. |
| `with_workflows` | `--with-workflows` | Include `.github/` blanks. |
| `format` | | `tar` (tar.gz, the default) or `json`. |

## `GET /v1/cast`

The same request as query parameters, handy for `curl` and download links: `mold`, `set` (repeatable), `target` (repeatable or comma-separated), `with_workflows=true`, `format`.

## Response formats

The `format` field wins; otherwise the `Accept` header picks one, and anything else gets `tar`.

| Format | Accept | Body |
| --- | --- | --- |
| `tar` | `application/gzip` | `.tar.gz` of the cast, paths relative to the project root. For unpacking into a project. |
| `json` | `application/json` | `{"mold": {...}, "files": [...]}` in one document. For programs. |

Every response carries `X-Ailloy-Mold`, `X-Ailloy-Mold-Version`, `X-Ailloy-Mold-Commit` and `X-Ailloy-File-Count`.

Each entry in `json`'s `files` looks like this. Content that is not valid UTF-8 is sent as base64.

```json
{"path":"CLAUDE.md","strategy":"append","encoding":"utf-8","content":"..."}
```

### Merge and append destinations

The server has no copy of your project, so it cannot merge into an existing `settings.json` or append into an existing `CLAUDE.md`. Those files are delivered as the rendered fragment, and their strategy is reported (`strategy` in JSON, an `AILLOY.strategy` PAX record in tar) so a client can apply it. Extracting the archive over a project replaces those files.

## Errors

Errors are JSON: `{"error": "..."}`.

| Status | When |
| --- | --- |
| `400` | Bad body, unknown format, a local path as `mold`, bad `set` or target. |
| `401` | Missing or wrong bearer token. |
| `403` | `mold` is outside `--allow-source`. |
| `422` | The mold failed to render (template error, missing ingot, `requires.ailloy` unmet). |
| `500` | Unexpected server failure. The body says only `internal error`; details are in the server log. |
| `502` | The foundry or a dependency could not be resolved. The reason is kept; server paths and fetched URLs are shown as `<path>` and `<url>`. |
| `503` | `--max-concurrent` casts already running. |

If the client disconnects mid-cast, the server stops the cast at the next step, kills any git command it is running, and frees the slot.

## `GET /healthz`

Unauthenticated liveness check: `{"status":"ok","version":"..."}`.

## What the server will not do

- Read local paths. `mold` must be a foundry reference, so a request can never read the server's own files.
- Resolve ingots from its own `.ailloy/`, `~/.ailloy/` or working directory. Ingots come from the requested mold's `ingots/` and the ingots it declares as dependencies, which are resolved in memory and never installed. The mold's own ingots win on a name clash.
- Use persisted flux (`~/.ailloy/flux/`) or an `ailloy.lock`. Each request carries its own flux.
- Write anything except the shared foundry cache (`~/.ailloy/cache/`). Writes to that cache take a per-repo lock (`<repo>/.lock`) that the CLI honors too, and new clones and version snapshots appear only once complete, so concurrent requests and a CLI cast on the same host never collide.
