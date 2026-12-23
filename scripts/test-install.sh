#!/usr/bin/env bash
set -euo pipefail
export FIXTURE="$(cd "$1" && pwd)"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export HOME="$tmp" PATH="$tmp:$PATH"
cat > "$tmp/curl" <<'MOCK'
#!/usr/bin/env bash
set -eu
while [[ "$1" != "-o" ]]; do shift; done
if [[ -n "${MISSING:-}" ]]; then
  [[ "$2" == */SHA256SUMS ]] || exit 1
  echo "abc  AJK-macos.zip" > "$2"
  exit 0
fi
cp "$FIXTURE/$(basename "$2")" "$2"
if [[ -n "${CORRUPT:-}" && "$2" == *.gz ]]; then echo broken >> "$2"; fi
MOCK
chmod +x "$tmp/curl"
if CORRUPT=1 scripts/install.sh; then exit 1; fi
test ! -e "$HOME/.local/bin/ajk"
scripts/install.sh
"$HOME/.local/bin/ajk" version
if CORRUPT=1 scripts/install.sh; then exit 1; fi
"$HOME/.local/bin/ajk" version
cp "$HOME/.local/bin/ajk" "$tmp/original"
if MISSING=1 scripts/install.sh 2>"$tmp/error"; then exit 1; fi
grep -F '最新版本没有这个平台的安装包' "$tmp/error"
cmp "$tmp/original" "$HOME/.local/bin/ajk"
test -z "$(find "$HOME/.local/bin" -name '.ajk-install.*')"
scripts/install.sh
"$HOME/.local/bin/ajk" version
