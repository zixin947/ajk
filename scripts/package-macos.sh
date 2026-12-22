#!/usr/bin/env bash
# Builds the universal AJK.app and zips it. Runs on macOS only.
set -euo pipefail
version=${1:?version}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || exit 2
out=${2:?empty output directory}
mkdir "$out"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export MACOSX_DEPLOYMENT_TARGET=12.0 CGO_ENABLED=1
for arch in arm64 amd64; do
  clang=arm64
  if [[ $arch == amd64 ]]; then clang=x86_64; fi
  GOARCH=$arch CGO_CFLAGS="-arch $clang -mmacosx-version-min=12.0" CGO_LDFLAGS="-arch $clang -mmacosx-version-min=12.0" \
    go build -tags desktop,production -trimpath -ldflags "-s -w -X main.version=$version" -o "$tmp/ajk-$arch" .
done
app="$tmp/AJK.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
lipo -create "$tmp/ajk-arm64" "$tmp/ajk-amd64" -output "$app/MacOS/ajk"
cp -R packaging/macos/ajk.icns packaging/macos/en.lproj packaging/macos/zh-Hans.lproj "$app/Resources/"
number=${version#v}
sed "s/@VERSION@/${number%%-*}/g" packaging/macos/Info.plist > "$app/Info.plist"
plutil -lint "$app/Info.plist"
codesign --force --sign - "$tmp/AJK.app"
codesign --verify --strict "$tmp/AJK.app"
[[ $("$app/MacOS/ajk" version) == "$version" ]]
lipo "$app/MacOS/ajk" -verify_arch arm64 x86_64
ditto -c -k --keepParent "$tmp/AJK.app" "$out/AJK-macos.zip"
