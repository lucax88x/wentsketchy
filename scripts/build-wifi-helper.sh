#!/bin/sh
set -eu

if [ "$(uname -s)" != Darwin ]; then
  printf '%s\n' 'The Wi-Fi name helper requires macOS.' >&2
  exit 1
fi
wifi_install=0
wifi_universal=0
for wifi_arg in "$@"; do
  case $wifi_arg in
    --install) wifi_install=1 ;;
    # Release builds run on any Mac: compile arm64 and x86_64 and merge them.
    --universal) wifi_universal=1 ;;
    *)
      printf '%s\n' 'Usage: build-wifi-helper.sh [--install] [--universal]' >&2
      exit 64
      ;;
  esac
done

wifi_repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
wifi_bundle="$wifi_repo_root/bin/Wentsketchy Wi-Fi.app"
mkdir -p "$wifi_bundle/Contents/MacOS"
cp "$wifi_repo_root/helpers/wifi/Info.plist" "$wifi_bundle/Contents/Info.plist"
wifi_source="$wifi_repo_root/helpers/wifi/main.swift"
wifi_executable="$wifi_bundle/Contents/MacOS/wentsketchy-wifi"
if [ "$wifi_universal" = 1 ]; then
  for wifi_arch in arm64 x86_64; do
    xcrun swiftc -O -target "$wifi_arch-apple-macos13" "$wifi_source" \
      -o "$wifi_executable-$wifi_arch" -framework Cocoa -framework CoreLocation -framework CoreWLAN
  done
  lipo -create "$wifi_executable-arm64" "$wifi_executable-x86_64" -output "$wifi_executable"
  rm -f "$wifi_executable-arm64" "$wifi_executable-x86_64"
else
  xcrun swiftc -O "$wifi_source" -o "$wifi_executable" -framework Cocoa -framework CoreLocation -framework CoreWLAN
fi
codesign --force --sign - "$wifi_bundle"
printf 'Built %s\n' "$wifi_bundle"

if [ "$wifi_install" = 1 ]; then
  wifi_destination="$HOME/Applications/Wentsketchy Wi-Fi.app"
  mkdir -p "$HOME/Applications"
  ditto "$wifi_bundle" "$wifi_destination"
  printf 'Installed %s\nOpen this app once and allow Location access to display your connected network name.\n' "$wifi_destination"
fi
