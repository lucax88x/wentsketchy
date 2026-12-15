#!/usr/bin/env zsh
# Exercises install.zsh end to end against fakes: a temporary HOME, a file://
# release, and PATH stubs for brew, sketchybar, aerospace, open and pkill.
# It never launches SketchyBar or touches the real home directory.
setopt err_exit no_unset pipe_fail

repo=${0:A:h:h}
T=$(mktemp -d "${TMPDIR:-/tmp}/wentsketchy-install-test.XXXXXX")
trap '[[ -n ${KEEP-} ]] || rm -rf "$T"' EXIT
failures=0

pass() { print -r -- "ok   $*"; }
fail() { print -r -- "FAIL $*" >&2; (( failures++ )) || true; }
check() { local label=$1; shift; if "$@"; then pass "$label"; else fail "$label"; fi; }

# ── fake release ──────────────────────────────────────────────────────────────
release=$T/release/latest/download
mkdir -p "$release" "$T/build"
print 'building the CLI...'
(cd "$repo" && go build -ldflags "-X github.com/lucax88x/wentsketchy/internal/version.Version=v9.9.9-test" \
  -o "$T/build/wentsketchy" ./cmd/cli)
tar -czf "$release/wentsketchy_darwin_universal.tar.gz" -C "$T/build" wentsketchy
for bundle in 'Wentsketchy Menu' 'Wentsketchy Wi-Fi'; do
  mkdir -p "$T/build/$bundle.app/Contents"
  print -r -- '<plist/>' >"$T/build/$bundle.app/Contents/Info.plist"
done
ditto -c -k --keepParent "$T/build/Wentsketchy Menu.app" "$release/Wentsketchy-Menu.app.zip"
ditto -c -k --keepParent "$T/build/Wentsketchy Wi-Fi.app" "$release/Wentsketchy-WiFi.app.zip"
(cd "$release" && shasum -a 256 *.tar.gz *.zip >checksums.txt)
print -r -- 'fake font' >"$T/font.ttf"

# ── stubs ─────────────────────────────────────────────────────────────────────
stubs=$T/stubs calls=$T/calls.log
mkdir -p "$stubs"
for tool in brew open pkill; do
  print -r -- "#!/bin/sh
echo \"$tool \$*\" >>'$calls'" >"$stubs/$tool"
done
print -r -- "#!/bin/sh
echo \"sketchybar \$*\" >>'$calls'
case \"\$*\" in
  --version) echo sketchybar-v2.22.0 ;;
  '--query bar') echo '{}' ;; # like the real one: succeeds with no bar running
  '--query default_menu_items') echo '[ \"Maccy,Item-0\" ]' ;;
esac" >"$stubs/sketchybar"
print -r -- "#!/bin/sh
# Only SketchyBar is looked up; it is running while \$T/running exists.
case \"\$*\" in
  *sketchybar*) [ -f '$T/running' ] ;;
  *) exit 1 ;;
esac" >"$stubs/pgrep"
print -r -- "#!/bin/sh
echo 'aerospace CLI client version: 0.21.0-Beta abc'
echo 'AeroSpace.app server version: 0.20.0-Beta def'" >"$stubs/aerospace"
chmod +x $stubs/*

home=$T/home
mkdir -p "$home"
print -r -- "exec-on-workspace-change = ['/bin/bash', '-c', 'echo x > /tmp/sketchybar.fifo']" >"$home/.aerospace.toml"

installer() {
  env -i HOME="$home" PATH="$stubs:/usr/bin:/bin:/usr/sbin:/sbin" TMPDIR="$T" NO_COLOR=1 \
    WENTSKETCHY_DOWNLOAD_BASE="file://$T/release" WENTSKETCHY_APP_FONT_URL="file://$T/font.ttf" \
    WENTSKETCHY_RELEASES_API="${WENTSKETCHY_RELEASES_API:-file://$T/no-releases-api.json}" \
    WENTSKETCHY_FONT_DIRS="$home/Library/Fonts" WENTSKETCHY_INSTALL_STAMP="${STAMP:-stamp1}" \
    zsh "$repo/install.zsh" --release --yes --no-images "$@" </dev/null
}
validate() { env -i HOME="$home" CONFIG_DIR="$home/.config/sketchybar" NO_COLOR=1 "$home/bin/wentsketchy" config check >/dev/null 2>&1; }
cfg=$home/.config/sketchybar/config.yaml
rc=$home/.config/sketchybar/sketchybarrc

# ── 1. fresh install ──────────────────────────────────────────────────────────
cat >"$T/answers1" <<'A'
theme=nord
style=blocks
layout_preset=custom
layout_left=main_icon aerospace
layout_left_notch=-
layout_center=-
layout_right_notch=-
layout_right=cpu controls 4
topmost=window
aerospace_help=false
wifi_helper=y
aliases=y
alias_1_name=maccy
alias_1_item=Maccy
alias_2_name=
A
sed -i '' 's/^aerospace_help=false/aerospace_help=n/' "$T/answers1"
installer --answers "$T/answers1" >"$T/out1" 2>&1 || { cat "$T/out1"; fail 'fresh install exits 0'; }
check 'binary installed with release version' [ "$("$home/bin/wentsketchy" version)" = v9.9.9-test ]
check 'config.yaml validates' validate
check 'theme and style written' grep -q '^theme: nord$' "$cfg"
check 'style written' grep -q '^style: blocks$' "$cfg"
check 'numbers map to widgets' grep -q '^  - date$' "$cfg"
check 'topmost written' grep -q 'topmost: "window"' "$cfg"
check 'aerospace help disabled' grep -q 'help: false' "$cfg"
check 'no popups option written' test -z "$(grep 'popups:' "$cfg")"
check 'alias written and placed' grep -q '^  maccy: "Maccy"$' "$cfg"
check 'sketchybarrc execs wentsketchy' grep -q "^exec \"$home/bin/wentsketchy\" start\$" "$rc"
check 'sketchybarrc executable' [ -x "$rc" ]
check 'app font downloaded' [ -f "$home/Library/Fonts/sketchybar-app-font.ttf" ]
check 'brew installs missing fonts' grep -q 'brew install --cask font-hack-nerd-font' "$calls"
check 'helpers installed' [ -d "$home/Applications/Wentsketchy Menu.app" -a -d "$home/Applications/Wentsketchy Wi-Fi.app" ]
check 'Wi-Fi helper opened for Location' grep -q "open $home/Applications/Wentsketchy Wi-Fi.app" "$calls"
check 'SketchyBar started as a service' grep -q 'brew services start sketchybar' "$calls"
check 'old AeroSpace hook reported' grep -q 'old workspace-change hook' "$T/out1"
check 'AeroSpace app/CLI mismatch reported' grep -q 'differ' "$T/out1"
check 'permissions listed' grep -q 'Screen Recording' "$T/out1"

# ── 1b. a commented-out hook is not reported ────────────────────────────────
cp "$home/.aerospace.toml" "$T/aerospace.toml.active"
cat >"$home/.aerospace.toml" <<'TOML'
# exec-on-workspace-change = [
#   '/bin/bash',
#   '-c',
#   'echo "aerospace_workspace_change" > /tmp/wentsketchy',
# ]
TOML
print -r -- 'config_action=keep' >"$T/answers1b"
STAMP=stamp1b installer --dry-run --answers "$T/answers1b" >"$T/out1b" 2>&1 || { cat "$T/out1b"; fail 'commented hook run exits 0'; }
check 'AeroSpace checked with the kept config' grep -q 'AeroSpace CLI' "$T/out1b"
check 'commented-out hook not reported' test -z "$(grep 'old workspace-change hook' "$T/out1b")"
cp "$T/aerospace.toml.active" "$home/.aerospace.toml"

# ── 2. reconfigure: backup, saved theme cleared ──────────────────────────────
print dracula >"$home/.config/sketchybar/.wentsketchy-theme"
touch "$T/running"
rm -rf "$home/Applications/Wentsketchy Menu.app"
cat >"$T/answers2" <<'A'
config_action=new
theme=gruvbox
style=outlined
layout_preset=minimal
A
STAMP=stamp2 installer --answers "$T/answers2" >"$T/out2" 2>&1 || { cat "$T/out2"; fail 'reconfigure exits 0'; }
check 'old config backed up' grep -q '^theme: nord$' "$cfg.bak.stamp2"
check 'new config written' grep -q '^theme: gruvbox$' "$cfg"
check 'menu-picked theme cleared' [ ! -e "$home/.config/sketchybar/.wentsketchy-theme" ]
check 'running bar reloaded' grep -q 'sketchybar --reload' "$calls"
check 'unchanged sketchybarrc not backed up' [ ! -e "$rc.bak.stamp2" ]
check 'menu helper installed without asking' [ -d "$home/Applications/Wentsketchy Menu.app" ]

# ── 3. upgrade keeps config ──────────────────────────────────────────────────
before=$(shasum "$cfg")
STAMP=stamp3 installer --upgrade >"$T/out3" 2>&1 || { cat "$T/out3"; fail 'upgrade exits 0'; }
check 'upgrade leaves config untouched' [ "$(shasum "$cfg")" = "$before" ]
check 'upgrade stops the old menu helper' grep -q 'pkill -TERM -x' "$calls"

# ── 4. dry run changes nothing ───────────────────────────────────────────────
# The binary appends to its own diagnostics log; that is not user state.
snapshot() { (cd "$home" && find . -type f -not -path "./Library/Logs/*" -exec shasum {} + | sort); }
before=$(snapshot)
STAMP=stamp4 installer --dry-run --answers "$T/answers2" >"$T/out4" 2>&1 || { cat "$T/out4"; fail 'dry run exits 0'; }
check 'dry run leaves home untouched' [ "$(snapshot)" = "$before" ]
check 'dry run reports actions' grep -q 'would run:' "$T/out4"

# ── 5. invalid layout and bad checksum abort ─────────────────────────────────
printf 'config_action=new\nlayout_preset=custom\nlayout_left=controls wifi\n' >"$T/answers5"
if installer --answers "$T/answers5" >"$T/out5" 2>&1; then fail 'controls + wifi rejected'; else pass 'controls + wifi rejected'; fi
# ── 6. only pre-releases published: "latest" 404s, so fall back to the newest tag
mkdir -p "$T/release/download"
mv "$release" "$T/release/download/v9.9.9-test"
print -r -- '[
  {
    "url": "https://api.github.com/repos/lucax88x/wentsketchy/releases/1",
    "tag_name": "v9.9.9-test",
    "prerelease": true
  }
]' >"$T/releases.json"
WENTSKETCHY_RELEASES_API="file://$T/releases.json" installer --upgrade >"$T/out7" 2>&1 \
  && pass 'pre-release used when there is no stable release' || fail 'pre-release used when there is no stable release'
check 'pre-release fallback explained' grep -q 'using the newest pre-release, v9.9.9-test' "$T/out7"
print -r -- '[]' >"$T/releases.json"
if WENTSKETCHY_RELEASES_API="file://$T/releases.json" installer --upgrade >"$T/out8" 2>&1; then
  fail 'no release at all aborts'
else
  pass 'no release at all aborts'
fi
check 'no release suggests --from-source' grep -q 'from-source' "$T/out8"
mv "$T/release/download/v9.9.9-test" "$release"

before=$(shasum "$home/bin/wentsketchy")
print -r -- "$(printf '0%.0s' {1..64})  wentsketchy_darwin_universal.tar.gz" >"$release/checksums.txt"
if installer --upgrade >"$T/out6" 2>&1; then fail 'checksum mismatch aborts'; else pass 'checksum mismatch aborts'; fi
check 'checksum mismatch reported' grep -q 'checksum mismatch' "$T/out6"
check 'binary untouched after mismatch' [ "$(shasum "$home/bin/wentsketchy")" = "$before" ]

if (( failures )); then
  print -r -- "$failures check(s) failed; installer output is in the logs above" >&2
  exit 1
fi
print -r -- 'all installer checks passed'
