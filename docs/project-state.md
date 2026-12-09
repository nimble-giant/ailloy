# Project State

Ailloy tracks two kinds of per-project bookkeeping, and keeps them in
different places by default.

**Record files stay in the project.** They make casts reproducible, so commit
them:

```
<project>/
├── .ailloy/installed.yaml   # installed manifest: provenance for recast, quench, uninstall
├── .ailloy/flux/            # persisted project-scoped flux values (anneal / TUI)
└── ailloy.lock              # opt-in lock (created by `ailloy quench`)
```

**Rebuildable files live outside the project**, in a per-project **state
directory** under your home directory:

```
~/.ailloy/projects/<project-name>-<hash>/
├── state.yaml       # where blanks/workflows were installed
├── ores/            # ores installed for this project
├── ingots/          # ingots installed for this project
└── project.yaml     # the project root this directory belongs to
```

`<hash>` comes from the project's absolute path, so every checkout gets its own
state directory and the same checkout always maps to the same one.

## Finding it

```bash
ailloy state path      # print this project's state directory
ailloy state list      # every project with ailloy state, and where it lives
```

## Opting in: keep everything out of the project

```bash
export AILLOY_RECORDS_OUT_OF_TREE=1
```

moves the record files into the state directory too (`installed.yaml`,
`flux/` and `ailloy.lock` sit next to `ores/`), so only a mold's rendered
output lands in the project. Use it when nobody needs the record files in the
repo, for example a personal checkout or a project that does not commit them.
Teammates and CI then cannot reproduce your casts or run
`ailloy quench --verify` from the repo.

Turning the opt-in on does not move existing record files. Ailloy warns on
every command until you run `ailloy state migrate`.

## Migrating existing projects

Projects cast with an older ailloy have `.ailloy/ores/`, `.ailloy/ingots/` and
`.ailloy/state.yaml` in the project tree. Every ailloy command moves those into
the state directory and prints one line saying so, unless git tracks them.

Startup never moves record files or anything git tracks. Those move only when
you run:

```bash
ailloy state migrate         # lists git-tracked files and stops
ailloy state migrate --yes   # moves them anyway
```

`state migrate` moves the rebuildable files, plus the record files when
`AILLOY_RECORDS_OUT_OF_TREE` is set. If git tracks any of them it warns and
moves nothing; `--yes` moves them, and they then show up as deletions in git.

Ores and ingots that stay in `.ailloy/` (for example because they are
committed) are still found: `.ailloy/ores/` and `.ailloy/ingots/` remain
search paths after the state directory.

Migration never overwrites: if the state directory already has a file, the
legacy copy is left in place with a warning. Unknown files in `.ailloy/` are
left alone, and the directory is removed only once empty. Nothing is migrated
when ailloy runs in your home directory, where `~/.ailloy/` and `~/ailloy.lock`
are the global state.

## Moving the state directory

Set `AILLOY_PROJECT_STATE_DIR` to choose the state directory's location. A
relative value resolves against the project root, so `.ailloy` keeps ores,
ingots and `state.yaml` in the project as older versions did.

## Global scope is unchanged

`--global` operations still use `~/.ailloy/installed.yaml`, `~/ailloy.lock`,
`~/.ailloy/ores/`, `~/.ailloy/ingots/` and `~/.ailloy/flux/`.
