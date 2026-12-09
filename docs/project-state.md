# Project State

Ailloy splits what it tracks for a project in two, so the files worth
committing stay in the repo and the rest stays out of your way.

## Records — in the project

These make a project reproducible for teammates and CI, so ailloy keeps them
in the project tree, where you can commit them:

```
.ailloy/installed.yaml   # installed manifest: provenance for recast, quench, uninstall
.ailloy/flux/            # persisted project-scoped flux values (anneal / TUI)
ailloy.lock              # opt-in lock (created by `ailloy quench`)
```

Nothing moves these out of the project unless you ask (see
[Moving everything out of the project](#moving-everything-out-of-the-project)).

## Rebuildable state — outside the project

Ailloy can reconstruct these from the records above, so they live in a
per-project **state directory** under your home directory instead of cluttering
the repo:

```
~/.ailloy/projects/<project-name>-<hash>/
├── state.yaml       # where blanks/workflows were installed
├── ores/            # ores installed for this project
├── ingots/          # ingots installed for this project
└── project.yaml     # the project root this directory belongs to
```

`<hash>` comes from the project's absolute path, so every checkout gets its own
state directory and the same checkout always maps to the same one.

```bash
ailloy state path      # print this project's state directory
ailloy state list      # every project with ailloy state, and where it lives
```

Set `AILLOY_PROJECT_STATE_DIR` to put it somewhere else. A relative value
resolves against the project root, so `AILLOY_PROJECT_STATE_DIR=.ailloy` keeps
the rebuildable state in the repo too — the pre-split layout.

## Migrating existing projects

Projects cast with an older ailloy have everything under `.ailloy/`. The first
ailloy command you run moves `.ailloy/{state.yaml,ores,ingots}` into the state
directory and prints one line saying so. `ailloy state migrate` does the same
on demand.

The record files are never moved by this. They are tracked by git in most
projects, and a command that quietly turned them into deletions in your
working tree would cost you more than a tidy `.ailloy/`.

Migration never overwrites: if the state directory already has a file, the
legacy copy is left in place with a warning. Unknown files in `.ailloy/` are
left alone, and the directory is removed only once it is empty. Nothing is
migrated when ailloy runs in your home directory, where `~/.ailloy/` and
`~/ailloy.lock` are the global state.

## Moving everything out of the project

If you want nothing of ailloy's in the repo, opt in:

```bash
export AILLOY_PROJECT_STATE=all
```

Now the records resolve in the state directory alongside the rebuildable
state. Records that are still in the project keep being used where they are —
turning the mode on cannot orphan a committed lock. Move them when you mean
to:

```bash
ailloy state migrate
```

That is the only thing that relocates them, and it warns first about any file
git tracks, since moving it will show up as a deletion.

## Global scope is unchanged

`--global` operations still use `~/.ailloy/installed.yaml`, `~/ailloy.lock`,
`~/.ailloy/ores/`, `~/.ailloy/ingots/` and `~/.ailloy/flux/`.
