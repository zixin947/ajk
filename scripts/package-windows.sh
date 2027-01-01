#!/usr/bin/env bash
# Builds the portable Windows app and the command line version. It needs no
# Windows: nothing here uses cgo.
set -euo pipefail
version=${1:?version}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || exit 2
out=${2:?empty output directory}
scripts/package.sh "$version" "$out" windows
root=$PWD
out=$(cd "$out" && pwd)
number=${version#v}
number=${number%%-*}.0
trap 'rm -f "$root/rsrc_windows_amd64.syso" "$out/AJK.exe"' EXIT
# The linker takes the icon, the manifest and the version from this file.
go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/windows/winres.json --out rsrc --arch amd64 --file-version "$number" --product-version "$number"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags desktop,production -trimpath \
  -ldflags "-s -w -H windowsgui -X main.version=$version" -o "$out/AJK.exe" .
cd "$out"
if command -v zip >/dev/null; then
  zip -q AJK-windows.zip AJK.exe mcp-licenses.txt
else
  "$SYSTEMROOT/System32/tar.exe" -a -cf AJK-windows.zip AJK.exe mcp-licenses.txt
fi
sha256sum AJK-windows.zip >> SHA256SUMS
sha256sum -c SHA256SUMS
