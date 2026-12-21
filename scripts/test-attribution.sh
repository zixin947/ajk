#!/usr/bin/env bash
set -euo pipefail

checker="$(cd "$(dirname "$0")" && pwd)/check-attribution.sh"
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Tester GIT_COMMITTER_NAME=Tester
export GIT_AUTHOR_EMAIL=test@example.org GIT_COMMITTER_EMAIL=test@example.org
git init -q
git commit -q --allow-empty -m clean
git commit -q --allow-empty -m trailer -m 'Co-authored-by: Claude <test@example.org>'
GIT_AUTHOR_EMAIL=openai@example.org git commit -q --allow-empty -m identity

expect_block() {
  local output
  if output=$("$checker" "$1" 2>&1); then
    echo "unexpected pass: $1" >&2
    exit 1
  fi
  shift
  for match in "$@"; do
    grep -F -- "$match" <<< "$output"
  done
}

"$checker" HEAD~2
echo 'PASS clean'
expect_block HEAD~2..HEAD~1 'Co-authored-by: Claude'
expect_block HEAD~1..HEAD 'openai@example.org'
expect_block HEAD~2..HEAD 'Co-authored-by: Claude' 'openai@example.org'
echo 'PASS trailer, author email and combined range'
