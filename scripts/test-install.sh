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
