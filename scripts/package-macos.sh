#!/usr/bin/env bash
# Builds the universal AJK.app and zips it. Runs on macOS only.
# With AJK_SIGN_P12 (base64) and AJK_SIGN_PASSWORD it signs with the project's own
# certificate, so macOS knows the next version as the same app. Without them the
# signature is ad-hoc, which AJK_SIGN_REQUIRED=1 refuses.
set -euo pipefail
version=${1:?version}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || exit 2
out=${2:?empty output directory}
mkdir "$out"
# SHA-1 of the certificate, the form a code requirement names it in. It is public.
signer=72bb2205331b706a4fa85ba0df793b28666eedc6
if [[ -z ${AJK_SIGN_P12:-} && ${AJK_SIGN_REQUIRED:-} == 1 ]]; then
  echo "a release needs the signing certificate" >&2
  exit 1
fi
tmp=$(mktemp -d)
chain="$tmp/sign.keychain-db"
trap '[[ ! -e $chain ]] || security delete-keychain "$chain"; rm -rf -- "$tmp"' EXIT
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
cp -R packaging/licenses.txt packaging/macos/ajk.icns packaging/macos/en.lproj packaging/macos/zh-Hans.lproj "$app/Resources/"
number=${version#v}
sed "s/@VERSION@/${number%%-*}/g" packaging/macos/Info.plist > "$app/Info.plist"
plutil -lint "$app/Info.plist"
if [[ -n ${AJK_SIGN_P12:-} ]]; then
  # A keychain of its own. Up to macOS 26 codesign only finds it on the search
  # list; deleting it takes it off again.
  pass=$(uuidgen)
  security create-keychain -p "$pass" "$chain"
  security unlock-keychain -p "$pass" "$chain"
  (umask 077 && base64 -D <<< "$AJK_SIGN_P12" > "$tmp/sign.p12")
  security import "$tmp/sign.p12" -k "$chain" -P "${AJK_SIGN_PASSWORD:?}" -T /usr/bin/codesign > /dev/null
  security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$pass" "$chain" > /dev/null
  list=()
  while IFS= read -r line; do
    line=${line#*\"}
    list+=("${line%\"}")
  done < <(security list-keychains -d user)
  security list-keychains -d user -s "$chain" ${list[@]+"${list[@]}"}
  codesign --force --timestamp=none --keychain "$chain" --sign "$signer" "$tmp/AJK.app"
  security delete-keychain "$chain"
  codesign --verify --strict -R="identifier \"io.github.zixin947.ajk\" and certificate leaf = H\"$signer\"" "$tmp/AJK.app"
else
  codesign --force --sign - "$tmp/AJK.app"
fi
codesign --verify --strict "$tmp/AJK.app"
[[ $("$app/MacOS/ajk" version) == "$version" ]]
lipo "$app/MacOS/ajk" -verify_arch arm64 x86_64
ditto -c -k --keepParent "$tmp/AJK.app" "$out/AJK-macos.zip"
