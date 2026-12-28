#!/usr/bin/env bash
# Enforce the AGENTS.md rule that features.md changes alongside behavior changes.
# Reads changed paths (one per line) on stdin, e.g.:
#   git diff --name-only "$BASE...$HEAD" | scripts/check-features-contract.sh
# Exits 1 when non-test Go files under pkg/ or internal/commands/ changed but
# features.md did not. CI skips this check on PRs labeled no-features-change.
set -euo pipefail

changed=$(cat)
behavior=$(printf '%s\n' "$changed" | grep -E '^(pkg|internal/commands)/.+\.go$' | grep -v '_test\.go$' || true)

if [ -z "$behavior" ]; then
  echo "No non-test Go changes under pkg/ or internal/commands/."
  exit 0
fi
if printf '%s\n' "$changed" | grep -qx 'features.md'; then
  echo "features.md changed alongside behavior-bearing Go files."
  exit 0
fi

echo "These files can change user-facing behavior, but features.md did not change:" >&2
printf '%s\n' "$behavior" | sed 's/^/  /' >&2
echo "Update features.md in this PR (see AGENTS.md), or add the no-features-change" >&2
echo "label if the change is a refactor or internal-only." >&2
exit 1
