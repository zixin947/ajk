#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C
# 本机 commit-msg 钩子刻意放行 t3code，因为本地 T3 检查点使用该身份。
blocked='t3code|claude|anthropic|codex|openai|chatgpt|copilot|cursor|gemini|google-labs-jules|devin-ai|aider|windsurf|codeium|\[bot\]|noreply@anthropic\.com'
trailer="^[[:space:]]*co-authored-by[[:space:]]*:.*($blocked)"
signature="^[[:space:]]*(🤖|generated[[:space:]]+(with|by|using)[[:space:]]+.*($blocked))"
failed=0

check() {
  local label=$1 author=$2 committer=$3 message=$4 line
  shopt -s nocasematch
  for line in "$author" "$committer"; do
    if [[ $line =~ $blocked ]]; then
      printf '%s: %s\n' "$label" "$line" >&2
      failed=1
    fi
  done
  while IFS= read -r line; do
    if [[ $line =~ $trailer || $line =~ $signature ]]; then
      printf '%s: %s\n' "$label" "$line" >&2
      failed=1
    fi
  done <<< "$message"
}

range=${1:?usage: check-attribution.sh BASE..HEAD}
commits=$(git rev-list --end-of-options "$range" --)
for sha in $commits; do
  author=$(git show -s --format='%an <%ae>' "$sha")
  committer=$(git show -s --format='%cn <%ce>' "$sha")
  message=$(git show -s --format=%B "$sha")
  check "$sha" "$author" "$committer" "$message"
done
exit "$failed"
