#!/bin/sh
set -eu

if [ "$(uname -s)" != Darwin ]; then
  printf '%s\n' 'The Wi-Fi name helper requires macOS.' >&2
  exit 1
fi
if [ "$#" -gt 1 ] || { [ "$#" -eq 1 ] && [ "$1" != --install ]; }; then
  printf '%s\n' 'Usage: build-wifi-helper.sh [--install]' >&2
  exit 64
fi

wifi_repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
wifi_bundle="$wifi_repo_root/bin/Wentsketchy Wi-Fi.app"
mkdir -p "$wifi_bundle/Contents/MacOS"
cp "$wifi_repo_root/helpers/wifi/Info.plist" "$wifi_bundle/Contents/Info.plist"
xcrun swiftc -O "$wifi_repo_root/helpers/wifi/main.swift" \
  -o "$wifi_bundle/Contents/MacOS/wentsketchy-wifi" \
  -framework Cocoa -framework CoreLocation -framework CoreWLAN
codesign --force --sign - "$wifi_bundle"
printf 'Built %s\n' "$wifi_bundle"

if [ "${1-}" = --install ]; then
  wifi_destination="$HOME/Applications/Wentsketchy Wi-Fi.app"
  mkdir -p "$HOME/Applications"
  ditto "$wifi_bundle" "$wifi_destination"
  printf 'Installed %s\nOpen this app once and allow Location access to display your connected network name.\n' "$wifi_destination"
fi
