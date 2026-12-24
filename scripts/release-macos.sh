#!/usr/bin/env bash
# Publishes a version. Packages and signs the app on this Mac, leaves it in a draft
# release, then pushes the tag. The Release workflow adds the rest and publishes.
# The certificate is read from AJK_SIGN_DIR, by default ~/.config/ajk-signing.
set -euo pipefail
version=${1:?version}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
cd "$(dirname "$0")/.."
fail() { echo "$1" >&2; exit 1; }
[[ -z $(git status --porcelain) ]] || fail "there are uncommitted changes"
git fetch -q origin main
commit=$(git rev-parse HEAD)
[[ $commit == $(git rev-parse origin/main) ]] || fail "not the tip of origin/main"
[[ -z $(git ls-remote origin "refs/tags/$version") ]] || fail "$version is already tagged"
[[ -s docs/releases/$version.md ]] || fail "docs/releases/$version.md is missing"
keys=${AJK_SIGN_DIR:-$HOME/.config/ajk-signing}
AJK_SIGN_P12=$(base64 < "$keys/ajk.p12")
AJK_SIGN_PASSWORD=$(<"$keys/password.txt")
# Go 1.27 needs macOS 13. AJK still runs on macOS 12.
export AJK_SIGN_P12 AJK_SIGN_PASSWORD AJK_SIGN_REQUIRED=1 GOTOOLCHAIN=${GOTOOLCHAIN:-go1.26.12}
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
scripts/package-macos.sh "$version" "$tmp/dist"
repo=zixin947/ajk
gh release create "$version" --repo "$repo" --draft --target "$commit" --title "AJK $version" \
  --notes-file "docs/releases/$version.md" "$tmp/dist/AJK-macos.zip"
git tag "$version" "$commit"
git push origin "refs/tags/$version"
echo "$version is being published: https://github.com/$repo/actions/workflows/release.yml"
