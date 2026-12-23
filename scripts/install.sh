#!/usr/bin/env bash
set -euo pipefail
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "请手动安装对应平台的压缩包" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) exit 1 ;;
esac
base=https://github.com/zixin947/ajk/releases/latest/download
name="ajk-$os-$arch.tar.gz"
dest="${HOME:?}/.local/bin"
mkdir -p "$dest"
if [[ -L "$dest/ajk" || -e "$dest/ajk" && ! -f "$dest/ajk.install" ]]; then
  echo "拒绝覆盖其他渠道安装的程序" >&2
  exit 1
fi
tmp=$(mktemp -d "$dest/.ajk-install.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
fetch() {
  local f=$1
  curl -fsSL --proto '=https' --proto-redir '=https' --max-time 120 "$base/$f" -o "$tmp/$f"
}
fetch SHA256SUMS
expected=$(awk -v n="$name" '$2==n {print $1}' "$tmp/SHA256SUMS")
if [[ -z "$expected" ]]; then
  echo "最新版本没有这个平台的安装包" >&2
  exit 1
fi
fetch "$name"
if command -v sha256sum >/dev/null; then
  actual=$(sha256sum "$tmp/$name")
else
  actual=$(shasum -a 256 "$tmp/$name")
fi
[[ "$expected" == "${actual%% *}" ]] || { echo "SHA256 校验失败" >&2; exit 1; }
tar -xOzf "$tmp/$name" ajk > "$tmp/ajk"
test -s "$tmp/ajk"
chmod 755 "$tmp/ajk"
printf 'ajk-local-v1\n' > "$tmp/ajk.install"
mv -f "$tmp/ajk" "$dest/ajk"
mv -f "$tmp/ajk.install" "$dest/ajk.install"
echo "已安装到 $dest/ajk"
