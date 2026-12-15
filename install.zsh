#!/usr/bin/env zsh
# wentsketchy installer for macOS.
#
#   curl -fsSL https://lucax88x.github.io/wentsketchy/install.zsh | zsh
#   zsh install.zsh --help
#
# It checks prerequisites, installs the wentsketchy binary (from a GitHub
# Release or built from this clone), walks you through config.yaml and writes
# sketchybarrc. Nothing is installed or overwritten without asking; replaced
# files are kept as timestamped backups.

setopt err_exit no_unset pipe_fail extended_glob no_nomatch

typeset -gr WS_REPO=lucax88x/wentsketchy
typeset -gr WS_PAGES_URL=${WENTSKETCHY_PAGES_URL:-https://lucax88x.github.io/wentsketchy}
typeset -gr WS_DOWNLOAD_BASE=${WENTSKETCHY_DOWNLOAD_BASE:-https://github.com/$WS_REPO/releases}
typeset -gr WS_RELEASES_API=${WENTSKETCHY_RELEASES_API:-https://api.github.com/repos/$WS_REPO/releases?per_page=1}
typeset -gr WS_APP_FONT_VERSION=v3.0.42
typeset -gr WS_APP_FONT_URL=${WENTSKETCHY_APP_FONT_URL:-https://github.com/kvndrsslr/sketchybar-app-font/releases/download/$WS_APP_FONT_VERSION/sketchybar-app-font.ttf}
typeset -gr WS_BINARY_ASSET=wentsketchy_darwin_universal.tar.gz
typeset -gr WS_MENU_ASSET=Wentsketchy-Menu.app.zip
typeset -gr WS_WIFI_ASSET=Wentsketchy-WiFi.app.zip
typeset -gr WS_AEROSPACE_MIN=0.21.0

# Options
typeset -g OPT_SOURCE=auto OPT_VERSION=latest OPT_YES=0 OPT_DRY_RUN=0 OPT_UPGRADE=0 OPT_IMAGES=1
typeset -g OPT_ANSWERS='' BIN_DIR=${WENTSKETCHY_BIN_DIR:-$HOME/bin}
typeset -g CONFIG_DIR=${CONFIG_DIR:-$HOME/.config/sketchybar}
# SketchyBar reads its rc from XDG_CONFIG_HOME, which may differ from wentsketchy's config dir.
typeset -g RC_DIR=${XDG_CONFIG_HOME:-$HOME/.config}/sketchybar
typeset -g APPS_DIR=$HOME/Applications
typeset -ga FONT_DIRS=(${=WENTSKETCHY_FONT_DIRS:-$HOME/Library/Fonts /Library/Fonts /System/Library/Fonts})
typeset -g SOURCE_DIR='' WORK='' WS_BIN='' STAMP=${WENTSKETCHY_INSTALL_STAMP:-$(date +%Y%m%d-%H%M%S)}
typeset -gA ANSWERS

# Catalog, filled from `wentsketchy catalog --format tsv`
typeset -ga POSITIONS THEMES STYLES WIDGETS
typeset -gA THEME_DESC THEME_BG THEME_SURFACE THEME_BORDER THEME_FG THEME_ACCENT THEME_FLOATING
typeset -gA STYLE_DESC WIDGET_SUMMARY WIDGET_REQ

# Choices
typeset -g CHOICE_THEME='' CHOICE_STYLE='' CHOICE_TOPMOST=off CHOICE_HELP=true
typeset -g CHOICE_HERDR_COMMAND=hc CHOICE_HERDR_MAX=6 CHOICE_VPN='' CHOICE_NATIVE=false CHOICE_WIFI_HELPER=false
typeset -gA LAYOUT ALIASES
typeset -ga NOTES PERMISSIONS

# ── output ──────────────────────────────────────────────────────────────────

if [[ -t 1 && -z ${NO_COLOR-} ]]; then
  typeset -gr C_BOLD=$'\e[1m' C_DIM=$'\e[2m' C_RED=$'\e[31m' C_GREEN=$'\e[32m' C_YELLOW=$'\e[33m' C_BLUE=$'\e[34m' C_RESET=$'\e[0m'
else
  typeset -gr C_BOLD='' C_DIM='' C_RED='' C_GREEN='' C_YELLOW='' C_BLUE='' C_RESET=''
fi

say()     { print -r -- "$*"; }
step()    { print -r -- ""; print -r -- "${C_BOLD}${C_BLUE}==>${C_RESET} ${C_BOLD}$*${C_RESET}"; }
info()    { print -r -- "    $*"; }
ok()      { print -r -- "  ${C_GREEN}✓${C_RESET} $*"; }
missing() { print -r -- "  ${C_RED}✗${C_RESET} $*"; }
warn()    { print -r -- "  ${C_YELLOW}!${C_RESET} $*" >&2; }
die()     { print -r -- "${C_RED}error:${C_RESET} $*" >&2; exit 1; }
note()    { NOTES+=("$*"); }

usage() {
  cat <<EOF
Usage: install.zsh [options]

  --from-source       build from this clone instead of downloading a release
  --release           download a release even when run inside a clone
  --version vX.Y.Z    install a specific release (default: latest)
  --bin-dir DIR       where to install the binary (default: \$HOME/bin)
  --upgrade           only update the binary and installed helpers; keep config
  --yes               accept every default without asking
  --answers FILE      read answers from key=value lines (see scripts/test-install.zsh)
  --dry-run           show what would change without changing anything
  --no-images         do not show screenshots in the terminal
  -h, --help          show this help

Environment: CONFIG_DIR (default ~/.config/sketchybar), NO_COLOR.
EOF
}

# ── actions (dry-run aware) ─────────────────────────────────────────────────

run() {
  if (( OPT_DRY_RUN )); then
    print -r -- "    ${C_DIM}would run:${C_RESET} ${(q-)@}"
    return 0
  fi
  "$@"
}

# put_file SRC DEST MODE: installs SRC at DEST, backing up a different DEST first.
put_file() {
  local src=$1 dest=$2 mode=$3
  if [[ -e $dest ]] && cmp -s "$src" "$dest"; then
    info "$dest is unchanged"
    return 0
  fi
  if [[ -e $dest ]]; then
    run cp -p "$dest" "$dest.bak.$STAMP"
    (( OPT_DRY_RUN )) || info "backed up $dest → ${dest:t}.bak.$STAMP"
  fi
  run mkdir -p "${dest:h}"
  run install -m "$mode" "$src" "$dest"
  (( OPT_DRY_RUN )) || ok "wrote $dest"
}

# ── prompts ─────────────────────────────────────────────────────────────────

can_prompt() { [[ -r /dev/tty ]] && { : </dev/tty; } 2>/dev/null; }

# ask KEY PROMPT DEFAULT → REPLY
ask() {
  local key=$1 prompt=$2 default=${3-}
  if (( ${+ANSWERS[$key]} )); then
    REPLY=${ANSWERS[$key]}
    info "$prompt ${C_DIM}[$key]${C_RESET} → ${REPLY:-<empty>}"
    return 0
  fi
  if (( OPT_YES )); then
    REPLY=$default
    return 0
  fi
  can_prompt || die "no terminal to ask '$prompt'; rerun with --yes or --answers FILE"
  local shown=''
  [[ -n $default ]] && shown=" ${C_DIM}[$default]${C_RESET}"
  print -n -r -- "  ${C_BOLD}?${C_RESET} $prompt$shown " >/dev/tty
  REPLY=''
  read -r REPLY </dev/tty || true
  [[ -z $REPLY ]] && REPLY=$default
  return 0
}

# confirm KEY PROMPT DEFAULT(y|n): succeeds on yes.
confirm() {
  local key=$1 prompt=$2 default=${3:-n} hint
  [[ $default == y ]] && hint='Y/n' || hint='y/N'
  while true; do
    ask "$key" "$prompt ($hint)" "$default"
    case ${REPLY:l} in
      y|yes) return 0 ;;
      n|no) return 1 ;;
    esac
    (( ${+ANSWERS[$key]} )) && die "answer '$key' must be y or n, got '$REPLY'"
    warn 'please answer y or n'
  done
}

# choose KEY PROMPT DEFAULT OPTION...: accepts a number or a name → REPLY
choose() {
  local key=$1 prompt=$2 default=$3
  shift 3
  local -a options=("$@")
  while true; do
    ask "$key" "$prompt" "$default"
    if [[ $REPLY == <-> ]] && (( REPLY >= 1 && REPLY <= $#options )); then
      REPLY=${options[REPLY]}
      return 0
    fi
    if (( ${options[(Ie)$REPLY]} )); then
      return 0
    fi
    (( ${+ANSWERS[$key]} || OPT_YES )) && die "'$REPLY' is not one of: ${options[*]}"
    warn "choose one of: ${options[*]}"
  done
}

load_answers() {
  local file=$1 line
  [[ -r $file ]] || die "cannot read answers file $file"
  while IFS= read -r line || [[ -n $line ]]; do
    [[ -z ${line// } || $line == \#* ]] && continue
    [[ $line == *=* ]] || die "answers: expected key=value, got '$line'"
    ANSWERS[${line%%=*}]=${line#*=}
  done <"$file"
}

# ── terminal previews ───────────────────────────────────────────────────────

truecolor() {
  [[ -t 1 && -z ${NO_COLOR-} ]] || return 1
  [[ ${COLORTERM-} == (truecolor|24bit) || ${TERM_PROGRAM-} == (iTerm.app|WezTerm|ghostty|vscode) || ${TERM-} == xterm-(kitty|ghostty) ]]
}

# swatch 0xAARRGGBB → two colored cells
swatch() {
  local argb=${1#0x}
  local r=$(( 16#${argb[3,4]} )) g=$(( 16#${argb[5,6]} )) b=$(( 16#${argb[7,8]} ))
  print -n -- $'\e[48;2;'"$r;$g;$b"$'m  \e[0m'
}

theme_swatches() {
  local name=$1
  truecolor || return 0
  swatch ${THEME_BG[$name]}; swatch ${THEME_SURFACE[$name]}; swatch ${THEME_BORDER[$name]}
  swatch ${THEME_FG[$name]}; swatch ${THEME_ACCENT[$name]}
  print -n -- ' '
}

bar_shot_url()    { print -r -- "$WS_PAGES_URL/screenshots/bar/$1--$2.png"; }
widget_shot_url() { print -r -- "$WS_PAGES_URL/screenshots/widgets/$1.png"; }

# show_image URL: inline in iTerm2/WezTerm/kitty/Ghostty, otherwise print the link.
show_image() {
  local url=$1
  if (( OPT_IMAGES )) && [[ -t 1 ]] && (( ! ${#ANSWERS} && ! OPT_YES )); then
    local file=$WORK/preview.png
    if curl -fsSL --max-time 8 -o "$file" "$url" 2>/dev/null; then
      if [[ ${TERM_PROGRAM-} == (iTerm.app|WezTerm) ]]; then
        printf '\e]1337;File=inline=1;width=100%%;preserveAspectRatio=1:%s\a\n' "$(base64 <"$file" | tr -d '\n')"
        return 0
      fi
      if [[ ${TERM-} == xterm-(kitty|ghostty) ]] && command -v kitten >/dev/null; then
        kitten icat --align left "$file" && return 0
      fi
    fi
  fi
  info "${C_DIM}preview:${C_RESET} $url"
}

# ── environment ─────────────────────────────────────────────────────────────

have() { command -v "$1" >/dev/null 2>&1; }

detect_source_dir() {
  local script=${${(%):-%x}:A} dir
  # Piped into zsh (curl … | zsh) there is no script file, so never build from the current directory.
  [[ -f $script && ${script:t} == install.zsh ]] || return 0
  dir=${script:h}
  if [[ -f $dir/go.mod ]] && grep -q "^module github.com/$WS_REPO\$" "$dir/go.mod"; then
    SOURCE_DIR=$dir
  fi
}

font_installed() {
  local pattern=$1 dir
  for dir in $FONT_DIRS; do
    local -a found=($dir/${~pattern}(N))
    (( $#found )) && return 0
  done
  return 1
}

sketchybar_running() { have sketchybar && sketchybar --query bar >/dev/null 2>&1; }

brew_install() {
  local key=$1 label=$2
  shift 2
  if ! have brew; then
    warn "$label is missing and Homebrew is not installed; install it with: brew install $*"
    note "Install $label: brew install $*"
    return 0
  fi
  if confirm "$key" "Install $label with 'brew install $*'?" y; then
    info "installing $label…"
    run brew install "$@" && ok "installed $label"
  else
    note "Install $label later: brew install $*"
  fi
}

# ── steps ───────────────────────────────────────────────────────────────────

preflight() {
  step 'Checking this Mac'
  [[ $(uname -s) == Darwin ]] || die 'wentsketchy runs only on macOS (SketchyBar is macOS-only).'
  local macos=$(sw_vers -productVersion 2>/dev/null || print unknown)
  ok "macOS $macos on $(uname -m)"
  autoload -Uz is-at-least
  if [[ $macos != unknown ]] && ! is-at-least 13.0 "$macos"; then
    warn 'release builds need macOS 13 or later; use --from-source on older versions'
  fi
  if (( OPT_DRY_RUN )); then
    info "${C_YELLOW}dry run: nothing will be changed${C_RESET}"
  fi
}

check_base_prerequisites() {
  step 'Checking prerequisites'
  if have brew; then ok 'Homebrew'; else missing 'Homebrew (https://brew.sh) — needed to install missing tools'; fi

  if have sketchybar; then
    ok "SketchyBar ($(sketchybar --version 2>/dev/null || print unknown))"
  else
    missing 'SketchyBar'
    brew_install install_sketchybar SketchyBar FelixKratz/formulae/sketchybar
  fi

  if font_installed 'HackNerdFont*' || font_installed 'Hack*Nerd*'; then
    ok 'Hack Nerd Font (icons)'
  else
    missing 'Hack Nerd Font (icons)'
    brew_install install_font_hack 'Hack Nerd Font' --cask font-hack-nerd-font
  fi

  if font_installed 'SF-Pro*' || font_installed 'SFPro*'; then
    ok 'SF Pro (labels)'
  else
    missing 'SF Pro (labels)'
    brew_install install_font_sf_pro 'SF Pro' --cask font-sf-pro
  fi

  if font_installed 'sketchybar-app-font*'; then
    ok 'sketchybar-app-font (app icons)'
  else
    missing "sketchybar-app-font $WS_APP_FONT_VERSION (app icons)"
    if confirm install_font_app "Download sketchybar-app-font $WS_APP_FONT_VERSION into ~/Library/Fonts?" y; then
      run mkdir -p "$HOME/Library/Fonts"
      run curl -fsSL -o "$HOME/Library/Fonts/sketchybar-app-font.ttf" "$WS_APP_FONT_URL" && ok 'installed sketchybar-app-font'
    else
      note "Install sketchybar-app-font $WS_APP_FONT_VERSION into ~/Library/Fonts: $WS_APP_FONT_URL"
    fi
  fi
}

# sha256_check FILE ASSET CHECKSUMS
sha256_check() {
  local file=$1 asset=$2 sums=$3 expected actual
  expected=$(awk -v name="$asset" '$2 == name || $2 == "*" name { print $1 }' "$sums")
  [[ -n $expected ]] || die "checksums.txt has no entry for $asset"
  actual=$(shasum -a 256 "$file" | awk '{ print $1 }')
  [[ $expected == "$actual" ]] || die "checksum mismatch for $asset (expected $expected, got $actual)"
}

release_url() {
  if [[ $OPT_VERSION == latest ]]; then
    print -r -- "$WS_DOWNLOAD_BASE/latest/download/$1"
  else
    print -r -- "$WS_DOWNLOAD_BASE/download/$OPT_VERSION/$1"
  fi
}

# newest_release_tag: the most recent release, pre-releases included. GitHub's
# "latest" skips pre-releases, so this is the fallback before a stable release.
newest_release_tag() {
  curl -fsSL "$WS_RELEASES_API" 2>/dev/null \
    | sed -n '/"tag_name"/{s/.*"tag_name": *"\([^"]*\)".*/\1/p;q;}' || true
}

fetch_checksums() {
  [[ -f $WORK/checksums.txt ]] && return 0
  curl -fsSL -o "$WORK/checksums.txt" "$(release_url checksums.txt)" 2>/dev/null && return 0
  if [[ $OPT_VERSION == latest ]]; then
    local tag
    tag=$(newest_release_tag)
    [[ -n $tag ]] || die "no wentsketchy release is published yet; build it from a clone with: zsh install.zsh --from-source"
    warn "no stable release yet; using the newest pre-release, $tag"
    OPT_VERSION=$tag
    curl -fsSL -o "$WORK/checksums.txt" "$(release_url checksums.txt)" && return 0
  fi
  die "could not download checksums.txt for release $OPT_VERSION; check the tag at https://github.com/$WS_REPO/releases"
}

# fetch_asset NAME: downloads and verifies a release asset into $WORK.
fetch_asset() {
  local name=$1
  fetch_checksums
  curl -fsSL -o "$WORK/$name" "$(release_url "$name")" || die "could not download $name"
  sha256_check "$WORK/$name" "$name" "$WORK/checksums.txt"
}

obtain_binary() {
  if [[ $OPT_SOURCE == yes ]]; then
    step "Building wentsketchy from $SOURCE_DIR"
    [[ -n $SOURCE_DIR ]] || die '--from-source must run from a wentsketchy clone'
    xcode-select -p >/dev/null 2>&1 || die 'Apple Command Line Tools are required: xcode-select --install'
    local -a go=(go)
    if have mise; then
      (cd "$SOURCE_DIR" && mise install -q) || die 'mise install failed'
      go=(mise exec -- go)
    elif ! have go; then
      die 'Go is required to build from source; install mise (https://mise.jdx.dev) or Go'
    fi
    local version
    version=$(git -C "$SOURCE_DIR" describe --tags --always --dirty 2>/dev/null || print dev)
    (cd "$SOURCE_DIR" && CGO_ENABLED=1 $go build -trimpath \
      -ldflags "-s -w -X github.com/$WS_REPO/internal/version.Version=$version" \
      -o "$WORK/wentsketchy" ./cmd/cli) || die 'go build failed'
    ok "built $version"
  else
    step "Downloading wentsketchy ($OPT_VERSION release)"
    fetch_asset $WS_BINARY_ASSET
    tar -xzf "$WORK/$WS_BINARY_ASSET" -C "$WORK" || die "could not unpack $WS_BINARY_ASSET"
    [[ -x $WORK/wentsketchy ]] || die "$WS_BINARY_ASSET does not contain the wentsketchy binary"
    ok "downloaded $("$WORK/wentsketchy" version 2>/dev/null || print unknown)"
  fi
  WS_BIN=$WORK/wentsketchy
}

install_binary() {
  step "Installing the binary into $BIN_DIR"
  local dest=$BIN_DIR/wentsketchy new old=''
  new=$("$WS_BIN" version 2>/dev/null || print unknown)
  if [[ -x $dest ]]; then
    old=$("$dest" version 2>/dev/null || print 'unknown (pre-version build)')
    info "installed: $old → new: $new"
  fi
  run mkdir -p "$BIN_DIR"
  run install -m 755 "$WS_BIN" "$dest"
  (( OPT_DRY_RUN )) || ok "installed $dest ($new)"
  if [[ :$PATH: != *:$BIN_DIR:* ]]; then
    note "$BIN_DIR is not on your PATH. sketchybarrc uses the full path, but to run 'wentsketchy theme' from a shell add: export PATH=\"$BIN_DIR:\$PATH\""
  fi
}

load_catalog() {
  local line
  local -a f
  while IFS= read -r line; do
    f=("${(@ps:\t:)line}")
    case $f[1] in
      position) POSITIONS+=($f[2]) ;;
      theme)
        THEMES+=($f[2]); THEME_DESC[$f[2]]=$f[3]; THEME_BG[$f[2]]=$f[4]; THEME_SURFACE[$f[2]]=$f[5]
        THEME_BORDER[$f[2]]=$f[6]; THEME_FG[$f[2]]=$f[7]; THEME_ACCENT[$f[2]]=$f[8]; THEME_FLOATING[$f[2]]=$f[9] ;;
      style) STYLES+=($f[2]); STYLE_DESC[$f[2]]=$f[3] ;;
      widget) WIDGETS+=($f[2]); WIDGET_SUMMARY[$f[2]]=$f[3]; WIDGET_REQ[$f[2]]=${f[4]-} ;;
    esac
  done < <("$WS_BIN" catalog --format tsv)
  (( $#THEMES && $#WIDGETS )) || die 'could not read the widget catalog from the binary'
}

# ── configuration ───────────────────────────────────────────────────────────

pick_appearance() {
  step 'Theme'
  local i=1 name
  for name in $THEMES; do
    print -r -- "    $(printf '%2d' $i)) $(theme_swatches $name)${C_BOLD}$name${C_RESET} — ${THEME_DESC[$name]}"
    (( i++ ))
  done
  info "${C_DIM}all theme × style combinations: $WS_PAGES_URL/#gallery${C_RESET}"
  choose theme 'Theme (number or name)?' catppuccin-mocha $THEMES
  CHOICE_THEME=$REPLY

  step 'Style'
  i=1
  for name in $STYLES; do
    print -r -- "    $(printf '%2d' $i)) ${C_BOLD}$name${C_RESET} — ${STYLE_DESC[$name]}"
    (( i++ ))
  done
  choose style 'Style (number or name)?' outlined $STYLES
  CHOICE_STYLE=$REPLY

  show_image "$(bar_shot_url $CHOICE_THEME $CHOICE_STYLE)"
  if ! confirm appearance_ok "Keep $CHOICE_THEME with $CHOICE_STYLE?" y; then
    pick_appearance
  fi
}

print_widgets() {
  local i=1 name req
  for name in $WIDGETS; do
    req=${WIDGET_REQ[$name]}
    local -a needs=()
    [[ $req == *cmd:aerospace* ]] && needs+=(AeroSpace)
    [[ $req == *app:Stats* ]] && needs+=(Stats)
    [[ $req == *cmd:hc* ]] && needs+=(hc)
    print -r -- "    $(printf '%2d' $i)) ${C_BOLD}$(printf '%-10s' $name)${C_RESET} ${WIDGET_SUMMARY[$name]}${needs:+ ${C_DIM}(needs ${(j:, :)needs})${C_RESET}}"
    (( i++ ))
  done
}

preset_layout() {
  LAYOUT=()
  case $1 in
    minimal)   LAYOUT[left]='main_icon front_app'; LAYOUT[right]='battery date' ;;
    aerospace) LAYOUT[left]='main_icon aerospace'; LAYOUT[right]='cpu controls battery date' ;;
    everything)
      LAYOUT[left]='main_icon aerospace'; LAYOUT[left_notch]='herdr'
      LAYOUT[right]='cpu sensors vpn controls battery date' ;;
  esac
}

# validate_layout: prints a problem and fails, or succeeds.
validate_layout() {
  local position name
  local -A seen
  for position in $POSITIONS; do
    for name in ${=LAYOUT[$position]-}; do
      if (( ! ${WIDGETS[(Ie)$name]} && ! ${+ALIASES[$name]} )); then
        warn "unknown widget '$name' in $position"; return 1
      fi
      if (( ${+seen[$name]} )); then
        warn "'$name' is listed twice (${seen[$name]} and $position)"; return 1
      fi
      seen[$name]=$position
    done
  done
  if (( ${+seen[controls]} )); then
    for name in wifi bluetooth audio; do
      if (( ${+seen[$name]} )); then
        warn "'$name' is already inside 'controls'; list one or the other"; return 1
      fi
    done
  fi
  (( $#seen )) || { warn 'choose at least one widget'; return 1; }
  return 0
}

# normalize_list "1 date,cpu" → "main_icon date cpu"
normalize_list() {
  local item out=()
  for item in ${(s: :)${1//,/ }}; do
    if [[ $item == <-> ]] && (( item >= 1 && item <= $#WIDGETS )); then
      out+=(${WIDGETS[item]})
    else
      out+=($item)
    fi
  done
  print -r -- "${out[*]}"
}

print_layout() {
  local position
  for position in $POSITIONS; do
    [[ -n ${LAYOUT[$position]-} ]] && info "$(printf '%-12s' $position) ${LAYOUT[$position]}"
  done
  return 0
}

selected() {
  local position
  for position in $POSITIONS; do
    (( ${${=LAYOUT[$position]-}[(Ie)$1]} )) && return 0
  done
  return 1
}

pick_widgets() {
  step 'Widgets'
  print_widgets
  info "${C_DIM}widget screenshots: $WS_PAGES_URL/#widgets${C_RESET}"
  say ''
  info 'Presets:'
  info "  minimal     left: main_icon front_app             right: battery date"
  info "  aerospace   left: main_icon aerospace             right: cpu controls battery date"
  info "  everything  left: main_icon aerospace, herdr by the notch, right: cpu sensors vpn controls battery date"
  info "  custom      choose widgets for each position"
  choose layout_preset 'Layout?' aerospace minimal aerospace everything custom
  local preset=$REPLY position
  if [[ $preset == custom ]]; then
    preset_layout aerospace
    info 'Lists read left to right. Use names or numbers, separated by spaces; "-" leaves a position empty.'
    for position in $POSITIONS; do
      ask "layout_$position" "$position:" "${LAYOUT[$position]:--}"
      [[ $REPLY == - ]] && REPLY=''
      LAYOUT[$position]=$(normalize_list "$REPLY")
    done
  else
    preset_layout $preset
    for position in $POSITIONS; do
      if (( ${+ANSWERS[layout_$position]} )); then
        LAYOUT[$position]=$(normalize_list "${ANSWERS[layout_$position]/#-/}")
      fi
    done
  fi
  if ! validate_layout; then
    (( ${#ANSWERS} || OPT_YES )) && die 'the widget layout is invalid'
    pick_widgets
    return
  fi
  print_layout
  if ! confirm layout_ok 'Use this layout?' y; then
    pick_widgets
  fi
}

pick_options() {
  step 'Options'
  choose topmost 'Bar window level: off (default), on (above everything), window (above windows)?' off off on window
  CHOICE_TOPMOST=$REPLY

  if selected aerospace; then
    if confirm aerospace_help 'Show the AeroSpace shortcut help icon?' y; then CHOICE_HELP=true; else CHOICE_HELP=false; fi
  fi
  if selected herdr; then
    ask herdr_command 'Herdr Core CLI (name or absolute path)?' hc
    CHOICE_HERDR_COMMAND=$REPLY
    while true; do
      ask herdr_max_visible 'How many individual Herdr agents to show?' 6
      [[ $REPLY == <1-> ]] && break
      (( ${+ANSWERS[herdr_max_visible]} || OPT_YES )) && die 'herdr_max_visible must be a positive number'
      warn 'enter a positive number'
    done
    CHOICE_HERDR_MAX=$REPLY
  fi
  if selected vpn; then
    choose vpn_providers 'VPN clients to show?' both both globalprotect forti
    [[ $REPLY == both ]] && CHOICE_VPN='' || CHOICE_VPN=$REPLY
  fi
  if confirm native_popups 'Use native macOS menus for popups (experimental, installs a small helper)?' n; then
    CHOICE_NATIVE=true
  fi
  if selected wifi || selected controls; then
    info 'macOS hides the Wi-Fi network name from command-line tools. An optional helper app reads it'
    info 'with your permission (Location Services); it does not scan networks or send data anywhere.'
    if confirm wifi_helper 'Install the Wi-Fi name helper?' y; then CHOICE_WIFI_HELPER=true; fi
  fi
  pick_aliases
}

pick_aliases() {
  if ! confirm aliases 'Mirror native menu bar items (e.g. Maccy) as aliases?' n; then
    return 0
  fi
  if sketchybar_running; then
    info 'Native menu bar items (owner,name):'
    sketchybar --query default_menu_items 2>/dev/null | tr -d '[]"' | tr ',' '\n' | sed 's/ *([0-9]*)$//' |
      paste - - | sed 's/\t/,/; s/^ */      /' || true
  else
    info 'Start SketchyBar and run: sketchybar --query default_menu_items  to list menu bar items.'
  fi
  local n=1 name item
  while true; do
    ask "alias_${n}_name" 'Alias name (empty to finish)?' ''
    name=$REPLY
    [[ -z $name ]] && break
    if (( ${WIDGETS[(Ie)$name]} )); then
      warn "'$name' is a built-in widget name"; (( ${#ANSWERS} )) && die 'invalid alias'; continue
    fi
    ask "alias_${n}_item" "Menu item for $name (owner or owner,name)?" ''
    item=$REPLY
    [[ -n $item ]] || { warn 'the menu item must not be empty'; continue; }
    ALIASES[$name]=$item
    LAYOUT[right]="$name${LAYOUT[right]:+ ${LAYOUT[right]}}"
    (( n++ ))
  done
  (( $#ALIASES )) && info "aliases were added at the start of 'right'; move them in config.yaml if you like"
  PERMISSIONS+=('Screen Recording for SketchyBar (native menu bar aliases)')
  return 0
}

write_config() {
  local file=$1 position name
  {
    print -r -- "# Generated by wentsketchy install.zsh on $(date '+%Y-%m-%d %H:%M')."
    print -r -- '# All options: https://github.com/lucax88x/wentsketchy#readme and config.example.yaml'
    print -r -- '---'
    print -r -- '# Window level: "off" (default), "on" (above everything), or "window" (above windows).'
    print -r -- 'bar:'
    print -r -- "  topmost: \"$CHOICE_TOPMOST\""
    print -r -- ''
    print -r -- "# Starting theme and style; pick others from the Apple icon's menu or 'wentsketchy theme|style'."
    print -r -- "theme: $CHOICE_THEME"
    print -r -- "style: $CHOICE_STYLE"
    print -r -- ''
    print -r -- '# Widgets per position, read left to right.'
    for position in $POSITIONS; do
      [[ -n ${LAYOUT[$position]-} ]] || continue
      print -r -- "$position:"
      for name in ${=LAYOUT[$position]}; do print -r -- "  - $name"; done
    done
    if selected aerospace; then
      print -r -- ''
      print -r -- '# Show the AeroSpace shortcut popup icon.'
      print -r -- 'aerospace:'
      print -r -- "  help: $CHOICE_HELP"
    fi
    if selected herdr; then
      print -r -- ''
      print -r -- 'herdr:'
      print -r -- "  command: \"$CHOICE_HERDR_COMMAND\""
      print -r -- "  max_visible: $CHOICE_HERDR_MAX"
    fi
    if [[ -n $CHOICE_VPN ]]; then
      print -r -- ''
      print -r -- 'vpn:'
      print -r -- "  providers: [$CHOICE_VPN]"
    fi
    print -r -- ''
    print -r -- '# Native macOS menus for popups (experimental; needs Wentsketchy Menu.app).'
    print -r -- 'popups:'
    print -r -- "  native: $CHOICE_NATIVE"
    if (( $#ALIASES )); then
      print -r -- ''
      print -r -- '# Native menu bar items mirrored by SketchyBar (needs Screen Recording).'
      print -r -- 'aliases:'
      for name in ${(ok)ALIASES}; do print -r -- "  $name: \"${ALIASES[$name]//\"/\\\"}\""; done
    fi
    print -r -- ''
    print -r -- '# Optional overrides, applied on top of the theme:'
    print -r -- '# border:'
    print -r -- '#   width: 1'
    print -r -- '#   radius: 9'
    print -r -- '# colors:'
    print -r -- '#   background: "0xff1e1e2e"'
    print -r -- '#   unfocused_workspace_background: "0xff313244"'
    print -r -- '#   muted_foreground: "0xffb8c0e0"'
  } >"$file"
}

configure() {
  local target=$CONFIG_DIR/config.yaml
  if [[ -f $target ]]; then
    step "Configuration ($target exists)"
    choose config_action 'Keep your config.yaml or create a new one (the old one is backed up)?' keep keep new
    if [[ $REPLY == keep ]]; then
      CONFIG_DIR=$CONFIG_DIR "$WS_BIN" config check >/dev/null 2>&1 \
        && ok 'config.yaml is valid for this version' \
        || warn "config.yaml does not validate: run 'CONFIG_DIR=$CONFIG_DIR $BIN_DIR/wentsketchy config check'"
      load_existing_layout "$target"
      return 0
    fi
  fi

  pick_appearance
  pick_widgets
  pick_options

  step 'Writing config.yaml'
  local candidate=$WORK/config
  mkdir -p "$candidate"
  write_config "$candidate/config.yaml"
  local result
  if ! result=$(CONFIG_DIR=$candidate NO_COLOR=1 "$WS_BIN" config check 2>&1); then
    say "$result" >&2
    die "the generated config does not validate; it is kept at $candidate/config.yaml"
  fi
  ok 'generated config validates'
  if [[ -f $target ]] && ! cmp -s "$candidate/config.yaml" "$target"; then
    info 'Changes:'
    diff -u "$target" "$candidate/config.yaml" | sed 's/^/      /' || true
    confirm replace_config "Replace $target?" y || { info "kept $target; the new one is at $candidate/config.yaml"; return 0; }
  fi
  put_file "$candidate/config.yaml" "$target" 644
  clear_saved_appearance
}

# A theme or style picked from the menu outranks config.yaml.
clear_saved_appearance() {
  local file saved
  for file in .wentsketchy-theme .wentsketchy-style; do
    [[ -f $CONFIG_DIR/$file ]] || continue
    saved=$(<"$CONFIG_DIR/$file")
    [[ $saved == ($CHOICE_THEME|$CHOICE_STYLE) ]] && continue
    if confirm clear_saved_appearance "'$saved' was picked from the menu and overrides config.yaml. Clear it?" y; then
      run rm -f "$CONFIG_DIR/$file"
    fi
  done
  return 0
}

# Reads widget names and theme from a kept config so prerequisite checks still apply.
load_existing_layout() {
  local file=$1 line current=''
  while IFS= read -r line; do
    if [[ $line == (#b)(left|left_notch|center|right_notch|right):* ]]; then
      current=$match[1]; LAYOUT[$current]=''
    elif [[ -n $current && $line == (#b)[[:space:]]##-[[:space:]]##([a-z_]##)* ]]; then
      LAYOUT[$current]="${LAYOUT[$current]:+${LAYOUT[$current]} }$match[1]"
    elif [[ $line == (#b)theme:[[:space:]]#([a-z-]##)* ]]; then
      CHOICE_THEME=$match[1]; current=''
    elif [[ $line == [^[:space:]#-]* ]]; then
      current=''
    fi
    [[ $line == (#b)[[:space:]]##native:[[:space:]]#true* ]] && CHOICE_NATIVE=true
  done <"$file"
  return 0
}

# ── widget prerequisites ────────────────────────────────────────────────────

check_widget_prerequisites() {
  step 'Checking what your widgets need'
  local any=0 req name
  for name in $WIDGETS; do
    selected $name || continue
    for req in ${(s:,:)WIDGET_REQ[$name]}; do
      case $req in
        perm:Accessibility) PERMISSIONS+=('Accessibility and System Events Automation for your terminal/SketchyBar (native menus on click)') ;;
      esac
    done
  done

  if selected aerospace; then
    any=1
    check_aerospace
  fi
  if selected sensors; then
    any=1
    if [[ -d /Applications/Stats.app || -d $APPS_DIR/Stats.app ]]; then
      ok 'Stats.app (sensor readings)'
    else
      missing 'Stats.app (sensor readings)'
      brew_install install_stats Stats --cask stats
    fi
  fi
  if selected herdr; then
    any=1
    if have "$CHOICE_HERDR_COMMAND" || [[ -x $CHOICE_HERDR_COMMAND ]]; then
      ok "Herdr Core CLI ($CHOICE_HERDR_COMMAND)"
    else
      missing "Herdr Core CLI ($CHOICE_HERDR_COMMAND)"
      note "Install the Herdr desktop app and make '$CHOICE_HERDR_COMMAND' reachable from SketchyBar's PATH, or set herdr.command to an absolute path."
    fi
  fi
  (( any )) || ok 'no extra tools needed'
  PERMISSIONS=(${(u)PERMISSIONS})
}

check_aerospace() {
  if ! have aerospace; then
    missing "AeroSpace $WS_AEROSPACE_MIN-Beta or later"
    brew_install install_aerospace AeroSpace --cask nikitabobko/tap/aerospace
    return 0
  fi
  local output cli='' server=''
  output=$(aerospace --version 2>&1 || true)
  cli=${${(M)${(f)output}:#*CLI*version*}##*: }
  server=${${(M)${(f)output}:#*server*version*}##*: }
  cli=${cli%% *}; server=${server%% *}
  autoload -Uz is-at-least
  if [[ -n $cli ]] && is-at-least $WS_AEROSPACE_MIN "${cli%%-*}"; then
    ok "AeroSpace CLI $cli"
  else
    missing "AeroSpace CLI ${cli:-unknown} (needs $WS_AEROSPACE_MIN-Beta or later)"
    note "Update AeroSpace: brew upgrade --cask aerospace"
  fi
  if [[ -n $server && -n $cli && $server != "$cli" ]]; then
    warn "the AeroSpace app ($server) and CLI ($cli) differ; update both so they match"
  fi
  local config
  for config in "$HOME/.aerospace.toml" "$HOME/.config/aerospace/aerospace.toml"; do
    [[ -f $config ]] || continue
    if grep -Eq 'exec-on-workspace-change.*(sketchybar|fifo|wentsketchy)' "$config" \
      || grep -A3 'exec-on-workspace-change' "$config" | grep -Eqi 'sketchybar|fifo|wentsketchy'; then
      warn "$config still runs the old workspace-change hook; remove it and reload AeroSpace"
      note "Remove the old exec-on-workspace-change hook from $config, then: aerospace reload-config"
    fi
  done
  if [[ -n $CHOICE_THEME && ${THEME_FLOATING[$CHOICE_THEME]-false} == true ]]; then
    note "The $CHOICE_THEME theme floats the bar 4 points lower: raise AeroSpace's gap, e.g. outer.top = [{ monitor.\"Built-in\" = 4 }, 43]"
  fi
}

# ── helpers ─────────────────────────────────────────────────────────────────

# install_helper_app ASSET BUNDLE SCRIPT
install_helper_app() {
  local asset=$1 bundle=$2 script=$3
  if [[ $OPT_SOURCE == yes ]]; then
    run sh "$SOURCE_DIR/scripts/$script" --install
    return 0
  fi
  fetch_asset $asset
  rm -rf "$WORK/helper" && mkdir -p "$WORK/helper"
  ditto -x -k "$WORK/$asset" "$WORK/helper" || die "could not unpack $asset"
  [[ -d $WORK/helper/$bundle ]] || die "$asset does not contain $bundle"
  run mkdir -p "$APPS_DIR"
  run rm -rf "$APPS_DIR/$bundle"
  run ditto "$WORK/helper/$bundle" "$APPS_DIR/$bundle"
  run xattr -dr com.apple.quarantine "$APPS_DIR/$bundle" 2>/dev/null || true
  (( OPT_DRY_RUN )) || ok "installed $APPS_DIR/$bundle"
}

install_helpers() {
  local want_menu=0 want_wifi=0
  if (( OPT_UPGRADE )); then
    [[ -d "$APPS_DIR/Wentsketchy Menu.app" ]] && want_menu=1
    [[ -d "$APPS_DIR/Wentsketchy Wi-Fi.app" ]] && want_wifi=1
  else
    [[ $CHOICE_NATIVE == true ]] && want_menu=1
    [[ $CHOICE_WIFI_HELPER == true ]] && want_wifi=1
  fi
  (( want_menu || want_wifi )) || return 0
  step 'Installing helper apps'
  if (( want_menu )); then
    install_helper_app $WS_MENU_ASSET 'Wentsketchy Menu.app' build-menu-helper.sh
    # wentsketchy start relaunches the helper, so stopping it swaps in the new build.
    [[ $OPT_SOURCE == yes ]] || run pkill -TERM -x -U "$(id -u)" wentsketchy-menu 2>/dev/null || true
  fi
  if (( want_wifi )); then
    install_helper_app $WS_WIFI_ASSET 'Wentsketchy Wi-Fi.app' build-wifi-helper.sh
    PERMISSIONS+=('Location Services for Wentsketchy Wi-Fi (shows the network name)')
    if (( ! OPT_UPGRADE )) && confirm open_wifi_helper 'Open the Wi-Fi helper now to grant Location access?' y; then
      run open "$APPS_DIR/Wentsketchy Wi-Fi.app"
    elif (( OPT_UPGRADE )); then
      note "Release builds are ad-hoc signed, so macOS may ask for Location access again: open \"$APPS_DIR/Wentsketchy Wi-Fi.app\""
    fi
  fi
}

# ── sketchybar ──────────────────────────────────────────────────────────────

write_sketchybarrc() {
  step 'sketchybarrc'
  local rc=$RC_DIR/sketchybarrc candidate=$WORK/sketchybarrc
  {
    print -r -- '#!/bin/sh'
    print -r -- '# Generated by wentsketchy install.zsh: SketchyBar runs this at startup and on reload.'
    [[ ${CONFIG_DIR:A} == ${RC_DIR:A} ]] || print -r -- "export CONFIG_DIR=\"$CONFIG_DIR\""
    print -r -- "exec \"$BIN_DIR/wentsketchy\" start"
  } >"$candidate"
  if [[ -f $rc ]] && ! cmp -s "$candidate" "$rc"; then
    if ! grep -q 'wentsketchy' "$rc"; then
      warn "$rc is not a wentsketchy launcher; it will be replaced (a backup is kept)"
    fi
    confirm replace_sketchybarrc "Replace $rc?" y || { note "Point $rc at: exec \"$BIN_DIR/wentsketchy\" start"; return 0; }
  fi
  put_file "$candidate" "$rc" 755
}

restart_sketchybar() {
  step 'Starting SketchyBar'
  if sketchybar_running; then
    if confirm reload 'Reload SketchyBar now?' y; then
      run sketchybar --reload && { (( OPT_DRY_RUN )) || ok 'reloaded SketchyBar'; }
    else
      note 'Reload SketchyBar to apply: sketchybar --reload'
    fi
  elif have brew && have sketchybar; then
    if confirm start_service 'Start SketchyBar as a login service (brew services start sketchybar)?' y; then
      run brew services start sketchybar && { (( OPT_DRY_RUN )) || ok 'started SketchyBar'; }
    else
      note 'Start SketchyBar: brew services start sketchybar'
    fi
  else
    note 'Start SketchyBar once it is installed: brew services start sketchybar'
  fi
}

finish() {
  step 'Done'
  ok "binary:       $BIN_DIR/wentsketchy"
  (( OPT_UPGRADE )) || ok "config:       $CONFIG_DIR/config.yaml"
  ok "logs:         ~/Library/Logs/wentsketchy/wentsketchy.jsonl"
  ok "gallery:      $WS_PAGES_URL"
  PERMISSIONS=(${(u)PERMISSIONS})
  if (( $#PERMISSIONS )); then
    say ''
    info "${C_BOLD}macOS may ask for these permissions (System Settings → Privacy & Security):${C_RESET}"
    local p; for p in $PERMISSIONS; do info "  • $p"; done
  fi
  if (( $#NOTES )); then
    say ''
    info "${C_BOLD}Next steps:${C_RESET}"
    local n; for n in $NOTES; do info "  • $n"; done
  fi
  say ''
  info "Switch looks any time: wentsketchy theme <name>, wentsketchy style <name>, or click the Apple icon."
}

# ── main ────────────────────────────────────────────────────────────────────

parse_args() {
  while (( $# )); do
    case $1 in
      --from-source) OPT_SOURCE=yes ;;
      --release) OPT_SOURCE=no ;;
      --version) (( $# >= 2 )) || die '--version needs a tag'; OPT_VERSION=$2; shift ;;
      --bin-dir) (( $# >= 2 )) || die '--bin-dir needs a directory'; BIN_DIR=${2:A}; shift ;;
      --upgrade) OPT_UPGRADE=1 ;;
      --yes|-y) OPT_YES=1 ;;
      --answers) (( $# >= 2 )) || die '--answers needs a file'; OPT_ANSWERS=$2; shift ;;
      --dry-run) OPT_DRY_RUN=1 ;;
      --no-images) OPT_IMAGES=0 ;;
      -h|--help) usage; exit 0 ;;
      *) usage >&2; die "unknown option $1" ;;
    esac
    shift
  done
  [[ $OPT_VERSION == latest || $OPT_VERSION == v* ]] || OPT_VERSION=v$OPT_VERSION
}

main() {
  parse_args "$@"
  [[ -n $OPT_ANSWERS ]] && load_answers "$OPT_ANSWERS"
  detect_source_dir
  if [[ $OPT_SOURCE == auto ]]; then
    [[ -n $SOURCE_DIR ]] && OPT_SOURCE=yes || OPT_SOURCE=no
  fi
  WORK=$(mktemp -d "${TMPDIR:-/tmp}/wentsketchy-install.XXXXXX")
  trap 'rm -rf "$WORK"' EXIT
  trap 'print; exit 130' INT

  say "${C_BOLD}wentsketchy installer${C_RESET} — SketchyBar widgets for AeroSpace and friends"
  preflight
  (( OPT_UPGRADE )) || check_base_prerequisites
  obtain_binary
  load_catalog
  install_binary
  if (( ! OPT_UPGRADE )); then
    configure
    check_widget_prerequisites
  fi
  install_helpers
  if (( ! OPT_UPGRADE )); then
    write_sketchybarrc
    restart_sketchybar
  elif sketchybar_running && confirm reload 'Reload SketchyBar to use the new binary?' y; then
    run sketchybar --reload
  fi
  finish
}

# Everything above only defines functions, so a truncated download runs nothing.
main "$@"
