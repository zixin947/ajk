#!/usr/bin/env bash
set -euo pipefail
version=${1:?version}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || exit 2
out=${2:?empty output directory}
shift 2
if (( $# == 0 )); then set -- darwin; fi
mkdir "$out"
for os in "$@"; do
  case "$os" in darwin|linux|windows) ;; *) exit 2 ;; esac
  if [[ $os == windows ]]; then
    cp packaging/windows/mcp-licenses.txt "$out/"
  fi
  for arch in amd64 arm64; do
    name=ajk
    if [[ $os == windows ]]; then name=ajk.exe; fi
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -tags nogui -ldflags "-s -w -X main.version=$version" -o "$out/$name" .
    if [[ $os == windows ]]; then
      tar -czf "$out/ajk-$os-$arch.tar.gz" -C "$out" "$name" mcp-licenses.txt
    else
      tar -czf "$out/ajk-$os-$arch.tar.gz" -C "$out" "$name"
    fi
    rm "$out/$name"
  done
done
cd "$out"
if command -v sha256sum >/dev/null; then
  sha256sum *.tar.gz >SHA256SUMS
  sha256sum -c SHA256SUMS
else
  shasum -a 256 *.tar.gz >SHA256SUMS
  shasum -a 256 -c SHA256SUMS
fi
