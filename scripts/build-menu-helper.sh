#!/bin/sh
set -eu

if [ "$(uname -s)" != Darwin ]; then
  printf '%s\n' 'The native menu helper requires macOS.' >&2
  exit 1
fi
menu_install=0
menu_universal=0
for menu_arg in "$@"; do
  case $menu_arg in
    --install) menu_install=1 ;;
    # Release builds run on any Mac: compile arm64 and x86_64 and merge them.
    --universal) menu_universal=1 ;;
    *)
      printf '%s\n' 'Usage: build-menu-helper.sh [--install] [--universal]' >&2
      exit 64
      ;;
  esac
done

menu_repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
menu_bundle="$menu_repo_root/bin/Wentsketchy Menu.app"
mkdir -p "$menu_bundle/Contents/MacOS"
cp "$menu_repo_root/helpers/menu/Info.plist" "$menu_bundle/Contents/Info.plist"
menu_source="$menu_repo_root/helpers/menu/main.swift"
menu_executable="$menu_bundle/Contents/MacOS/wentsketchy-menu"
if [ "$menu_universal" = 1 ]; then
  for menu_arch in arm64 x86_64; do
    xcrun swiftc -O -target "$menu_arch-apple-macos13" "$menu_source" \
      -o "$menu_executable-$menu_arch" -framework Cocoa
  done
  lipo -create "$menu_executable-arm64" "$menu_executable-x86_64" -output "$menu_executable"
  rm -f "$menu_executable-arm64" "$menu_executable-x86_64"
else
  xcrun swiftc -O "$menu_source" -o "$menu_executable" -framework Cocoa
fi
codesign --force --sign - "$menu_bundle"
printf 'Built %s\n' "$menu_bundle"

if [ "$menu_install" = 1 ]; then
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
