#!/bin/sh
set -eu

if [ "$(uname -s)" != Darwin ]; then
  printf '%s\n' 'The native menu helper requires macOS.' >&2
  exit 1
fi
if [ "$#" -gt 1 ] || { [ "$#" -eq 1 ] && [ "$1" != --install ]; }; then
  printf '%s\n' 'Usage: build-menu-helper.sh [--install]' >&2
  exit 64
fi

menu_repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
menu_bundle="$menu_repo_root/bin/Wentsketchy Menu.app"
mkdir -p "$menu_bundle/Contents/MacOS"
cp "$menu_repo_root/helpers/menu/Info.plist" "$menu_bundle/Contents/Info.plist"
xcrun swiftc -O "$menu_repo_root/helpers/menu/main.swift" \
  -o "$menu_bundle/Contents/MacOS/wentsketchy-menu" \
  -framework Cocoa
codesign --force --sign - "$menu_bundle"
printf 'Built %s\n' "$menu_bundle"

if [ "${1-}" = --install ]; then
  menu_destination="$HOME/Applications/Wentsketchy Menu.app"
  mkdir -p "$HOME/Applications"
  ditto "$menu_bundle" "$menu_destination"
  printf 'Installed %s\n' "$menu_destination"
  # wentsketchy start relaunches its helper when it exits, so stopping the
  # running one swaps in the new build.
  if pkill -TERM -x -U "$(id -u)" wentsketchy-menu; then
    printf '%s\n' 'Stopped the running helper; wentsketchy start relaunches the new build.'
  else
    printf '%s\n' 'No helper was running. Native menus need popups.native: true in config.yaml and wentsketchy start.'
  fi
fi
