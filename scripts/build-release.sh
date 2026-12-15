#!/bin/sh
# Builds the release assets into a directory: a universal (arm64 + x86_64)
# wentsketchy binary, both helper apps, install.zsh and checksums.txt.
# Asset names carry no version so install.zsh can use releases/latest/download.
#
#   sh scripts/build-release.sh v1.2.3 dist
set -eu

if [ "$(uname -s)" != Darwin ]; then
  printf '%s\n' 'Release builds require macOS (cgo and Swift helpers).' >&2
  exit 1
fi
if [ "$#" -ne 2 ]; then
  printf '%s\n' 'Usage: build-release.sh <version> <output-dir>' >&2
  exit 64
fi

release_version=$1
release_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p "$2"
release_out=$(CDPATH='' cd -- "$2" && pwd)
release_work=$(mktemp -d "${TMPDIR:-/tmp}/wentsketchy-release.XXXXXX")
trap 'rm -rf "$release_work"' EXIT

# Matches the helpers, whose Swift runtime needs no back-deployment libraries from macOS 13.
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_ENABLED=1
cd "$release_root"
for release_arch in arm64 amd64; do
  GOOS=darwin GOARCH=$release_arch go build -trimpath \
    -ldflags "-s -w -X github.com/lucax88x/wentsketchy/internal/version.Version=$release_version" \
    -o "$release_work/wentsketchy-$release_arch" ./cmd/cli
done
mkdir -p "$release_work/pkg"
lipo -create "$release_work/wentsketchy-arm64" "$release_work/wentsketchy-amd64" \
  -output "$release_work/pkg/wentsketchy"
codesign --force --sign - "$release_work/pkg/wentsketchy"
cp README.md config.example.yaml "$release_work/pkg/"
tar -czf "$release_out/wentsketchy_darwin_universal.tar.gz" -C "$release_work/pkg" \
  wentsketchy README.md config.example.yaml

sh scripts/build-menu-helper.sh --universal
sh scripts/build-wifi-helper.sh --universal
ditto -c -k --keepParent "bin/Wentsketchy Menu.app" "$release_out/Wentsketchy-Menu.app.zip"
ditto -c -k --keepParent "bin/Wentsketchy Wi-Fi.app" "$release_out/Wentsketchy-WiFi.app.zip"

cp install.zsh "$release_out/install.zsh"
cd "$release_out"
shasum -a 256 wentsketchy_darwin_universal.tar.gz Wentsketchy-Menu.app.zip Wentsketchy-WiFi.app.zip \
  install.zsh >checksums.txt
printf 'Built %s release assets in %s\n' "$release_version" "$release_out"
lipo -info "$release_work/pkg/wentsketchy"
