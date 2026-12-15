#!/usr/bin/env zsh
# Captures the gallery for GitHub Pages: the bar in every theme × style, each
# widget on its own, and the widget menus. It draws a real SketchyBar, so it runs
# only in a dedicated, disposable macOS session (the Pages workflow's hosted
# runner), never on a personal desktop.
#
#   WENTSKETCHY_DEDICATED_TEST_SESSION=1 WENTSKETCHY_BIN=/path/to/wentsketchy \
#     zsh scripts/capture-screenshots.zsh OUTPUT_DIR
#
# Output: OUTPUT_DIR/screenshots/{bar,widgets,menus}/*.png and manifest.json.
# The menus need Wentsketchy Menu.app in ~/Applications (build-menu-helper.sh --install).
# AeroSpace is replaced by a stub with fixed workspaces and windows, so the
# images do not depend on the runner. File names must match install.zsh's
# bar_shot_url/widget_shot_url and site/gallery.js.
setopt err_exit no_unset pipe_fail

if [[ ${WENTSKETCHY_DEDICATED_TEST_SESSION-} != 1 ]]; then
  print -u2 'Screenshots draw a real bar: run them only in a dedicated macOS session with WENTSKETCHY_DEDICATED_TEST_SESSION=1.'
  exit 1
fi
[[ $(uname -s) == Darwin ]] || { print -u2 'Screenshots require macOS.'; exit 1; }
(( $# == 1 )) || { print -u2 'Usage: capture-screenshots.zsh OUTPUT_DIR'; exit 64; }
for tool in sketchybar jq screencapture osascript; do
  command -v $tool >/dev/null || { print -u2 "missing $tool"; exit 1; }
done

repo=${0:A:h:h}
out=${1:A}
bin=${WENTSKETCHY_BIN:-}
work=$(mktemp -d "${TMPDIR:-/tmp}/wentsketchy-shots.XXXXXX")
if [[ -z $bin ]]; then
  (cd "$repo" && go build -o "$work/wentsketchy" ./cmd/cli)
  bin=$work/wentsketchy
fi
mkdir -p "$out/screenshots/bar" "$out/screenshots/widgets" "$out/screenshots/menus"
[[ -x "$HOME/Applications/Wentsketchy Menu.app/Contents/MacOS/wentsketchy-menu" ]] ||
  { print -u2 'missing the menu helper: run scripts/build-menu-helper.sh --install first'; exit 1; }

# `sketchybar --query` can exit 0 with no server, so look for the process.
if pgrep -qx sketchybar; then
  print -u2 'A SketchyBar is already running in this session; refusing to draw over it.'
  pgrep -lx sketchybar >&2
  exit 1
fi

# ── AeroSpace stub: fixed monitors, workspaces and windows ──────────────────
mkdir -p "$work/stubs"
cat >"$work/stubs/aerospace" <<'STUB'
#!/bin/zsh
# monitor-id display-id name
monitors=('1¬1¬Built-in Retina Display')
# workspace monitor
workspaces=('1¬1' '2¬1' '3¬1' '4¬1' '5¬1')
focused_workspace=2
# window-id app workspace monitor
windows=('101¬Safari¬1¬1' '102¬Ghostty¬2¬1' '103¬Zed¬2¬1' '104¬Slack¬3¬1' '105¬Spotify¬4¬1' '106¬Finder¬5¬1')
focused_window=102

command=${1-}; shift || true
format='' monitor='' workspace='' focused=0
while (( $# )); do
  case $1 in
    --format) format=$2; shift ;;
    --monitor) monitor=$2; shift ;;
    --workspace) workspace=$2; shift ;;
    --focused) focused=1 ;;
  esac
  shift
done
emit() { # values: window-id app workspace monitor display monitor-name
  local line=$format
  line=${line//\%\{window-id\}/$1}; line=${line//\%\{app-name\}/$2}
  line=${line//\%\{workspace\}/$3}; line=${line//\%\{monitor-id\}/$4}
  line=${line//\%\{monitor-appkit-nsscreen-screens-id\}/$5}; line=${line//\%\{monitor-name\}/$6}
  line=${line//\%\{newline\}/$'\n'}; line=${line//\%\{right-padding\}/}
  print -r -- "$line"
}
case $command in
  --version) print 'aerospace CLI client version: 0.21.0-Beta stub'; print 'AeroSpace.app server version: 0.21.0-Beta stub' ;;
  subscribe) exec sleep 2147483647 ;;
  config) print '{"main":{"binding":{"alt-h":"focus left","alt-l":"focus right","alt-1":"workspace 1","alt-2":"workspace 2","alt-shift-1":"move-node-to-workspace 1","alt-slash":"layout tiles horizontal vertical"}}}' ;;
  list-monitors)
    for m in $monitors; do f=("${(@s:¬:)m}"); emit '' '' '' $f[1] $f[2] $f[3]; done ;;
  list-workspaces)
    for w in $workspaces; do
      f=("${(@s:¬:)w}")
      (( focused )) && [[ $f[1] != $focused_workspace ]] && continue
      emit '' '' $f[1] $f[2] 1 'Built-in Retina Display'
    done ;;
  list-windows)
    for w in $windows; do
      f=("${(@s:¬:)w}")
      (( focused )) && [[ $f[1] != $focused_window ]] && continue
      [[ -n $workspace && $workspace != all && $f[3] != $workspace ]] && continue
      emit $f[1] $f[2] $f[3] $f[4] 1 'Built-in Retina Display'
    done ;;
  *) ;;
esac
STUB
chmod +x "$work/stubs/aerospace"
export PATH="$work/stubs:$PATH"
export CONFIG_DIR=$work/config
export NO_COLOR=1
mkdir -p "$CONFIG_DIR"

# The runner shows the macOS menu bar; hide it so the bar is captured alone.
# Apps read _HIHideMenuBar at launch, so Finder (the front app) must restart;
# System Events' autohide flips it live where Automation is allowed.
if [[ ${CI-} == true ]]; then
  defaults write NSGlobalDomain _HIHideMenuBar -bool true || true
  osascript -e 'tell application "System Events" to tell dock preferences to set autohide menu bar to true' \
    >/dev/null 2>&1 &
  hide_pid=$!
  for _ in {1..20}; do
    kill -0 $hide_pid 2>/dev/null || break
    sleep 0.5
  done
  kill $hide_pid 2>/dev/null || true
  killall Finder SystemUIServer 2>/dev/null || true
  sleep 3
fi

print -r -- "#!/bin/sh
exec \"$bin\" start" >"$CONFIG_DIR/sketchybarrc"
chmod +x "$CONFIG_DIR/sketchybarrc"

sketchybar_pid=''
cleanup() {
  [[ -n $sketchybar_pid ]] && kill "$sketchybar_pid" 2>/dev/null && wait "$sketchybar_pid" 2>/dev/null
  rm -rf "$work"
}
trap cleanup EXIT

screen_width=$(osascript -l JavaScript -e 'ObjC.import("AppKit"); $.NSScreen.mainScreen.frame.size.width')
screen_width=${screen_width%.*}

# write_config THEME STYLE LEFT RIGHT [CENTER]
write_config() {
  local name
  {
    print -r -- 'bar:'
    print -r -- '  topmost: "on"'
    print -r -- "theme: $1"
    print -r -- "style: $2"
    print -r -- 'aerospace:'
    print -r -- '  help: true'
    local position list
    for position list in left "$3" right "$4" center "${5-}"; do
      [[ -n $list ]] || continue
      print -r -- "$position:"
      for name in ${=list}; do print -r -- "  - $name"; done
    done
  } >"$CONFIG_DIR/config.yaml"
  rm -f "$CONFIG_DIR/.wentsketchy-theme" "$CONFIG_DIR/.wentsketchy-style"
}

# Waits until the bar has items, then for the entrance animation and first readings.
wait_ready() {
  local i
  for i in {1..60}; do
    if (( $(sketchybar --query bar 2>/dev/null | jq '.items | length' 2>/dev/null || print 0) > 0 )); then
      sleep 6
      return 0
    fi
    sleep 0.5
  done
  print -u2 'SketchyBar did not draw any item within 30 seconds'
  return 1
}

# render THEME: starts the bar the first time, then reloads through wentsketchy
# itself, which stops the running start and waits for its lock.
render() {
  if [[ -z $sketchybar_pid ]]; then
    sketchybar --config "$CONFIG_DIR/sketchybarrc" >"$work/sketchybar.log" 2>&1 &
    sketchybar_pid=$!
  else
    "$bin" theme "$1" >/dev/null
    sleep 2
    # The menu choice would outrank config.yaml's style on later renders.
    rm -f "$CONFIG_DIR/.wentsketchy-theme"
  fi
  wait_ready
}

capture_bar() {
  local height
  height=$(sketchybar --query bar | jq '.height + .y_offset + .margin + 6')
  screencapture -x -R"0,0,$screen_width,$height" "$1"
}

# Crops to the union of every drawn item, so it works without knowing item names.
capture_items() {
  local rect
  rect=$(sketchybar --query bar | jq -r '.items[]' | while IFS= read -r item; do
    sketchybar --query "$item" 2>/dev/null || true
  done | jq -rs '
    [ .[] | (.bounding_rects // {}) | to_entries[] | .value
      | select(.size[0] > 0 and .size[1] > 1 and .origin[0] != -9999) ]
    | if length == 0 then empty else
        { x: (map(.origin[0]) | min), y: (map(.origin[1]) | min),
          x2: (map(.origin[0] + .size[0]) | max), y2: (map(.origin[1] + .size[1]) | max) }
        | "\((.x - 8) | floor),\((.y - 6) | floor),\((.x2 - .x + 16) | ceil),\((.y2 - .y + 12) | ceil)"
      end')
  [[ -n $rect ]] || return 1
  screencapture -x -R"$rect" "$1"
}

catalog=$("$bin" catalog --format tsv)
themes=(${(f)"$(print -r -- $catalog | awk -F'\t' '$1 == "theme" { print $2 }')"})
styles=(${(f)"$(print -r -- $catalog | awk -F'\t' '$1 == "style" { print $2 }')"})
widget_names=(${(f)"$(print -r -- $catalog | awk -F'\t' '$1 == "widget" { print $2 }')"})
demo_left='main_icon aerospace'
demo_right='cpu controls battery date'
# Rows of tab-separated fields, turned into manifest.json at the end.
: >"$work/bar.tsv" >"$work/widgets.tsv" >"$work/menus.tsv"

# ── every theme × style ─────────────────────────────────────────────────────
for theme in $themes; do
  for style in $styles; do
    write_config $theme $style "$demo_left" "$demo_right"
    render $theme
    file=screenshots/bar/$theme--$style.png
    capture_bar "$out/$file"
    print -r -- "$theme"$'\t'"$style"$'\t'"$file" >>"$work/bar.tsv"
    print -r -- "captured $file"
  done
done

# ── each widget alone, in the default look ──────────────────────────────────
look_theme=catppuccin-mocha look_style=outlined
for widget in $widget_names; do
  # Herdr needs a running Herdr Core; its gallery entry stays text-only.
  [[ $widget == herdr ]] && continue
  write_config $look_theme $look_style '' '' $widget
  render $look_theme
  file=screenshots/widgets/$widget.png
  if capture_items "$out/$file"; then
    print -r -- "$widget"$'\t'"$file" >>"$work/widgets.tsv"
    print -r -- "captured $file"
  else
    print -r -- "skipped $widget: nothing drawn on this runner"
  fi
done

# ── widget menus ────────────────────────────────────────────────────────────
# Menus are native macOS menus drawn by the helper below the bar, so they are
# found in the window list rather than in SketchyBar's item bounds.
cat >"$work/menu-rect.js" <<'JXA'
ObjC.import('CoreGraphics');
// argv: PID. Prints the union of the process's on-screen menu windows as x,y,x2,y2.
function run(argv) {
  const pid = Number(argv[0]);
  const list = ObjC.deepUnwrap(ObjC.castRefToObject(
    $.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly, 0)));
  const rects = list
    .filter(w => w.kCGWindowOwnerPID === pid && w.kCGWindowLayer > 0)
    .map(w => w.kCGWindowBounds)
    .filter(b => b.Width > 4 && b.Height > 4);
  if (!rects.length) return '';
  const x = Math.min(...rects.map(b => b.X)), y = Math.min(...rects.map(b => b.Y));
  const x2 = Math.max(...rects.map(b => b.X + b.Width)), y2 = Math.max(...rects.map(b => b.Y + b.Height));
  return [x, y, x2, y2].map(Math.round).join(',');
}
JXA

cat >"$work/windows.js" <<'JXA'
ObjC.import('CoreGraphics');
// Lists on-screen windows above the desktop: owner, pid, layer and bounds.
function run() {
  return ObjC.deepUnwrap(ObjC.castRefToObject(
    $.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly, 0)))
    .filter(w => w.kCGWindowLayer > 0)
    .map(w => `${w.kCGWindowOwnerName} pid=${w.kCGWindowOwnerPID} layer=${w.kCGWindowLayer} ` +
      `${JSON.stringify(w.kCGWindowBounds)}`).join('\n');
}
JXA

# When a menu does not show, keeps what explains it: the command's output, the
# windows on screen, the helper's log lines and a full screenshot.
debug=${WENTSKETCHY_SHOTS_DEBUG:-$work/debug}
mkdir -p "$debug"
menu_failed() {
  local name=$1 reason=$2
  print -r -- "skipped menu $name: $reason"
  {
    print -r -- "== $name: $reason"
    print -r -- "-- command output"; cat "$work/menu.out" 2>/dev/null
    print -r -- "-- helper: $(pgrep -lx wentsketchy-menu || print 'not running')"
    print -r -- "-- windows above the desktop"; osascript -l JavaScript "$work/windows.js" 2>&1
    print -r -- "-- menu log"
    grep -h 'native_menu\|menu_helper\|menu helper' "$HOME/Library/Logs/wentsketchy/"*.jsonl 2>/dev/null | tail -15
  } | tee -a "$debug/menus.txt"
  screencapture -x "$debug/$name.png" || true
}

# Prints the open menu's bounds as x,y,x2,y2, or nothing.
menu_rect() {
  local pid
  pid=$(pgrep -x wentsketchy-menu | head -1) || return 0
  osascript -l JavaScript "$work/menu-rect.js" "$pid" 2>/dev/null || true
}

# Closes any open menu. On a desktop the click itself dismisses the menu.
# Here, if a second toggle leaves it open, the helper is killed: while a menu
# is open its main thread waits in the menu, so SIGTERM would wait too. start
# relaunches it within a second or two.
close_menu() {
  local name=$1 command=$2 i
  "$bin" $command toggle >/dev/null 2>&1 || true
  for i in {1..8}; do [[ -z $(menu_rect) ]] && return 0; sleep 0.25; done
  pkill -KILL -x wentsketchy-menu || true
  for i in {1..40}; do
    [[ -z $(menu_rect) ]] && pgrep -qx wentsketchy-menu && return 0
    sleep 0.25
  done
  menu_failed $name 'did not close'
  return 1
}

write_config $look_theme $look_style "$demo_left" "$demo_right"
render $look_theme
for i in {1..20}; do pgrep -qx wentsketchy-menu && break; sleep 0.5; done
pgrep -qx wentsketchy-menu || { print -u2 'the menu helper did not start'; exit 1; }
typeset -A menu_sums
# name command; every menu command takes toggle, and a second toggle closes it.
# Wi-Fi details is left out: the runner has no Wi-Fi, so it shows only N/A.
for name command in theme theme-menu calendar date-calendar cpu-processes cpu-processes \
  aerospace-help aerospace-help; do
  [[ -z $(menu_rect) ]] || { menu_failed $name 'a previous menu is still open'; break; }
  "$bin" $command toggle >"$work/menu.out" 2>&1 || { menu_failed $name 'toggle failed'; continue; }
  rect=''
  for i in {1..20}; do rect=$(menu_rect); [[ -n $rect ]] && break; sleep 0.25; done
  if [[ -z $rect ]]; then
    menu_failed $name 'no menu window appeared'
    continue
  fi
  sleep 1.5 # let live menus fill in
  rect=$(menu_rect)
  [[ -n $rect ]] || { menu_failed $name 'the menu closed early'; continue; }
  # The menu plus the strip of bar above it, so the widget it belongs to shows.
  mx=${rect%%,*} rest=${rect#*,}; rest=${rest#*,}; mx2=${rest%%,*}; my2=${rest#*,}
  file=screenshots/menus/$name.png
  screencapture -x -R"$(( mx - 12 )),0,$(( mx2 - mx + 24 )),$(( my2 + 12 ))" "$out/$file"
  # An image identical to an earlier one means that menu was still open.
  sum=$(shasum "$out/$file" | cut -d' ' -f1)
  if [[ -n ${menu_sums[$sum]-} ]]; then
    rm -f "$out/$file"
    menu_failed $name "showed the ${menu_sums[$sum]} menu instead"
  else
    menu_sums[$sum]=$name
    print -r -- "$name"$'\t'"$file" >>"$work/menus.tsv"
    print -r -- "captured $file"
  fi
  close_menu $name $command || break
  sleep 0.5
done

# ── manifest ────────────────────────────────────────────────────────────────
jq -n \
  --arg generated "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --arg version "$("$bin" version)" \
  --rawfile bar "$work/bar.tsv" --rawfile widgets "$work/widgets.tsv" --rawfile menus "$work/menus.tsv" '
  def rows: split("\n") | map(select(length > 0) | split("\t"));
  { generated: $generated, version: $version,
    bar: ($bar | rows | map({ theme: .[0], style: .[1], file: .[2] })),
    widgets: ($widgets | rows | map({ name: .[0], file: .[1] })),
    menus: ($menus | rows | map({ name: .[0], file: .[1] })) }' >"$out/manifest.json"
print -r -- "wrote $out/manifest.json: $(jq -r '"\(.bar | length) bar, \(.widgets | length) widget, \(.menus | length) menu screenshots"' "$out/manifest.json")"
