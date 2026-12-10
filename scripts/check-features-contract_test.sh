#!/usr/bin/env bash
# Tests for check-features-contract.sh. Run: scripts/check-features-contract_test.sh
set -uo pipefail
script="$(dirname "$0")/check-features-contract.sh"
fails=0

expect() { # expect <exit-code> <description> <changed files...>
  local want=$1 desc=$2; shift 2
  printf '%s\n' "$@" | "$script" >/dev/null 2>&1
  local got=$?
  if [ "$got" -eq "$want" ]; then echo "ok   $desc"; else echo "FAIL $desc (exit $got, want $want)"; fails=$((fails + 1)); fi
}

expect 1 "pkg change without features.md fails"             pkg/mold/render.go
expect 1 "internal/commands change without features.md fails" internal/commands/cast.go README.md
expect 0 "pkg change with features.md passes"                pkg/mold/render.go features.md
expect 0 "test-only change passes"                           pkg/mold/render_test.go internal/commands/cast_test.go
expect 0 "other internal package is out of scope"            internal/tui/view.go
expect 0 "non-Go file under pkg passes"                      pkg/mold/testdata/mold.yaml
expect 0 "docs-only change passes"                           docs/cast.md
expect 0 "nested features.md does not count, but no Go change" docs/features.md
expect 1 "nested features.md is not the contract"            pkg/x.go docs/features.md
expect 0 "empty diff passes"                                 ""

[ "$fails" -eq 0 ] || { echo "$fails test(s) failed"; exit 1; }
