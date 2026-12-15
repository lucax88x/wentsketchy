# what is wentsketchy?

![wentsketchy in the Catppuccin Mocha theme](https://lucax88x.github.io/wentsketchy/screenshots/bar/catppuccin-mocha--outlined.png)

**[Gallery of every theme, style and widget →](https://lucax88x.github.io/wentsketchy)**

It provides a repo with building blocks for all the plugins to build complex setups.
It supports handling between complex programs, such as aerospace, and yabai.

demo:
https://github.com/user-attachments/assets/4a238f9f-dd4a-4e7b-9a6f-e458564acca7

today, it supports:

- aerospace (still couple of bugs)
- front-app
- sensors (temperatures to be refined), and need stats to be installed
- cpu (rewrite of the helper from FelixKratz) in go
- battery (one battery)
- wifi (connection status, native network chooser, and connection details)
- bluetooth (connected device and native Bluetooth menu)
- audio (output volume and native Sound menu)
- controls (Wi-Fi, Bluetooth and audio in one card)
- date (weekday, date, and time with a month calendar popup)
- herdr (desktop app / Herdr Core agents, including connected machines)

## Install

```sh
curl -fsSL https://lucax88x.github.io/wentsketchy/install.zsh | zsh
```

The installer runs on macOS only. It:

1. checks for Homebrew, SketchyBar, and the fonts (Hack Nerd Font, SF Pro,
   sketchybar-app-font v3.0.42), and offers to install what is missing;
2. downloads the latest [release](https://github.com/lucax88x/wentsketchy/releases)
   (a universal binary, verified against `checksums.txt`) into `~/bin`;
3. asks for a theme, a style (with a screenshot preview in iTerm2, WezTerm, kitty or Ghostty),
   your widgets per position, and their options;
4. writes `~/.config/sketchybar/config.yaml` after validating it with
   `wentsketchy config check`, and shows a diff before replacing an existing one;
5. checks what your widgets need (AeroSpace ≥ 0.21.0-Beta and a matching app/CLI, Stats,
   `hc`), installs the optional Wi-Fi and native-menu helpers, writes `sketchybarrc`, and
   starts or reloads SketchyBar.

Nothing is installed without asking. Replaced files are kept as `*.bak.<timestamp>`.

| Option | Effect |
| --- | --- |
| `--dry-run` | Show every change without making it |
| `--upgrade` | Update the binary and installed helpers; keep the configuration |
| `--version v1.2.3` | Install a specific release |
| `--bin-dir DIR` | Install somewhere other than `~/bin` |
| `--from-source` | Build from a clone (automatic when run as `zsh install.zsh` inside one) |
| `--yes` | Accept every default |
| `--answers FILE` | Read answers from `key=value` lines, for scripted setups |

Pass options through the pipe with `zsh -s --`, for example
`curl -fsSL https://lucax88x.github.io/wentsketchy/install.zsh | zsh -s -- --upgrade`.

Release binaries and helpers are ad-hoc signed, not notarized. The installer removes the
download quarantine from the helper apps. macOS may ask again for the Wi-Fi helper's
Location access after an upgrade.

To uninstall, run `brew services stop sketchybar`, then remove `~/bin/wentsketchy`,
`~/Applications/Wentsketchy *.app` and `~/.config/sketchybar`.

`wentsketchy version` prints the installed release. `wentsketchy catalog` lists the themes,
styles and widgets `config.yaml` accepts.

## Manual setup (from source)

Install Go with `mise install`. Run `bun install` for contributor tools and `bun run cp` to build and copy the executable to an existing `~/bin` directory. Copy config.example.yaml to ~/.config/sketchybar/config.yaml. Install SketchyBar and, for the aerospace widget, AeroSpace v0.21.0-Beta or later.

When upgrading, remove the old FIFO-writing workspace hook from .aerospace.toml and reload AeroSpace first. Then reload SketchyBar with this sketchybarrc:

```sh
#!/bin/sh
exec "$HOME/bin/wentsketchy" start
```

SketchyBar invokes the compiled update command with the widget event in its environment. With the aerospace widget enabled, start owns one subscription and reconciles the window list every minute.

Popup content is created on first open instead of at startup. Wi-Fi, Date, CPU Processes,
AeroSpace help, and Herdr popups reuse their rows across callback processes.
Startup readiness queries use bounded exponential backoff while native drawing
is busy.

Diagnostics use readable, colored text on stderr and JSON lines in
`~/Library/Logs/wentsketchy/wentsketchy.jsonl`. Set `NO_COLOR=1` to disable console
colors. Files always capture Debug detail;
the console defaults to Info. Use `wentsketchy --debug start` for detailed console
output too. Successful callbacks and external-command timings are Debug records,
with the command, widget/event or popup action, duration, and outcome. Every
invocation has its own `invocation_id` and PID so records from callback processes
can be distinguished from the persistent `start` process. Command results remain
on stdout.

The shared file rotates before exceeding 10 MiB, retaining five archives
(`.1` is newest). A single unusually large record is kept intact. Rotation and
appends use an interprocess lock; do not remove the `.lock` file while callbacks
are running. Log files are created with user-only permissions. If file logging
fails, diagnostics fall back to stderr without stopping widgets.

To inspect lifecycle events and errors, or one callback invocation:

```sh
jq 'select(.level == "WARN" or .level == "ERROR" or .component == "start")' \
  ~/Library/Logs/wentsketchy/wentsketchy.jsonl
jq 'select(.invocation_id == "ID_FROM_A_RECORD")' \
  ~/Library/Logs/wentsketchy/wentsketchy.jsonl
```

AeroSpace records include subscriber startup/PID, individual events at Debug,
reconnect delay, captured stderr, event counts, and child cleanup. `start stopped`
records distinguish cancellation, a missing session marker, a verification
timeout, and startup failure. Panics at application and worker boundaries save
a stack trace before retaining Go's fatal behavior. Sensor warnings include
rejected values: for example, `raw_value: "-1.0"` with `unit: "RPM"` is an invalid
fan reading from the helper, not a measured zero speed.

With Wi-Fi, Date, CPU, AeroSpace, or Herdr enabled, only one `wentsketchy start` may run at a time.
A duplicate exits before initializing the bar and reports the existing process's
PID (or the lock path for older versions). The running process checks its hidden
session marker before subscriber updates and once per second while idle. If
SketchyBar returns a valid inventory missing that marker, it exits with a
session-ended error, cancels and reaps its subscribers, and releases the lock.
Each session check retries failed queries for up to three seconds. A runtime
verification timeout pauses widget and popup updates and keeps the existing
subscribers alive. The start loop retries verification for thirty seconds. If
that window expires, it waits one minute before trying for another thirty
seconds. Successful verification resumes updates and reconciles AeroSpace and
Herdr. The logs record the pause, retry, and recovery. A valid response with a
missing marker stops the old listener immediately. If the second window
expires, start shuts down and releases its lock. Initial verification
allows thirty seconds for native widget creation, drawing, and the entrance
animation before starting subscribers. If a restart races with the old process's
shutdown and reports a duplicate, retry after the old process exits.
Do not delete `~/Library/Caches/wentsketchy/start.lock` to bypass a running owner.

AeroSpace queries time out after five seconds so an unresponsive CLI cannot block startup or the event loop indefinitely. If startup reports a deadline exceeded, try `aerospace list-workspaces --monitor all` directly. Check that the CLI found by `command -v aerospace` and the running AeroSpace app are the same version; updating the app separately can leave Homebrew's CLI pointing to an older release.

## Date and time

Widgets can be placed in `left`, `left_notch`, `center`, `right_notch`, or `right`.
The notch positions anchor beside the display notch; the edge positions anchor at
the screen edges. Each group lays out independently, so wide groups can overlap.
Keep adjacent widgets in the same position list to let them flow together.
All widgets use a single 6-point gap between their visible frames, including
AeroSpace workspace groups and Herdr agent pills. Text and icon padding stays
inside each frame; hidden groups leave no extra gaps.

When the active display changes, the clock, CPU, fans and temperature, Wi-Fi,
and battery widgets each take a fresh reading for the new screen.

![date widget](https://lucax88x.github.io/wentsketchy/screenshots/widgets/date.png)

The `date` widget shows the weekday, date, and 24-hour local time in one frame,
using compact 10-point text and a 12-point calendar icon, for example `Thu 10 Dec · 11:16`:

```yaml
right:
  - date
```

The legacy `calendar` name also selects this combined widget. If either name
appears more than once, only the first occurrence is kept, scanning `left`,
`left_notch`, `center`, `right`, then `right_notch` before reversing right-side
layout. Existing configurations listing both names need no changes.

Click the date/time widget to open a Monday-first month calendar. The heading shows the month
and year, with today's full weekday and date below it. Today is marked with
brackets in the grid. Use the chevrons to browse months and the calendar button
to return to the current month. Click the date again, use Close, or move the
pointer away to dismiss it. Each opening starts at the current month. Dates use
the local timezone; the widget refreshes every 30 seconds and on wake.

## Battery

The `battery` widget shows a 10-point percentage centered above a 13-point battery
icon in a narrow 40-point frame. The icon changes with the charge level and keeps
its charge-level color. It refreshes every two minutes, on power-source changes,
and on wake. Unavailable readings show `N/A` above a neutral battery icon.

## Wi-Fi

Add `wifi` to any position list in `config.yaml` and reload SketchyBar:

```yaml
right:
  - wifi
  - date
```

The card shows the Wi-Fi icon beside the network name when connected, sizing its
single text line to the visible name. IP addresses appear only in the details popup.
It discovers the Wi-Fi interface instead of assuming `en0`, refreshes every 30 seconds, and updates
on Wi-Fi changes and wake. macOS may redact the network name; the card then shows the connected
icon alone. Association is independent of obtaining an IP address and does not
indicate internet reachability. When Wi-Fi is off, disconnected, or cannot be read,
the card shows a muted disconnected icon alone until recovery.

Left-click opens the native macOS Wi-Fi chooser, where macOS handles network
selection and passwords. Enable the native Wi-Fi item in the macOS menu bar and
grant Accessibility and System Events Automation permissions to the launcher if
macOS requests them. The opener locates the Wi-Fi Accessibility identifier inside
`MenuBarAgent` on newer macOS versions, with `ControlCenter` and `SystemUIServer`
as compatibility candidates. It times out after eight seconds and reports failures.

Right-click opens connection details: status, network name, interface, IP, subnet
mask, router, and hostname. Refresh collects a new snapshot; Close or moving the
pointer outside dismisses the popup. Network names hidden by macOS are shown as
`Hidden by macOS`. Callbacks
run in fresh processes and reuse popup rows rather than retaining process-local
state. `wentsketchy wifi-menu` and `wentsketchy wifi-details toggle` also invoke
the respective actions when the widget is enabled.

To show a network name redacted by macOS, build and install the optional native
helper with Apple Command Line Tools installed:

```sh
bun run wifi:install
open "$HOME/Applications/Wentsketchy Wi-Fi.app"
```

Allow Location access when macOS asks. The helper uses CoreWLAN to read the current
SSID; it does not request coordinates, scan nearby networks, or send data anywhere.
The card picks up the name on its next refresh. Routine callbacks launch a hidden,
short-lived app session so the query retains the app's Location authorization;
private temporary files carry the response back to the callback. These queries
never show permission prompts. If permission is denied or
the helper is absent, connection status still works. Reopen the app or review
System Settings → Privacy & Security → Location Services to manage authorization.

## Bluetooth

Add `bluetooth` to any position list in `config.yaml` and reload SketchyBar.
The card shows only the Bluetooth icon when nothing is connected, a muted
crossed-out icon when Bluetooth is off or cannot be read, and the icon plus the
device name on one line when a device is connected. Audio devices such as
headphones take precedence over keyboards and pointers and show a headphones icon.

Readings come from `system_profiler SPBluetoothDataType`, which needs no extra
tools or permissions. The card refreshes every 10 seconds and on wake.

Clicking opens the native macOS Bluetooth menu, where macOS handles connecting
and pairing. As with Wi-Fi, show Bluetooth in the macOS menu bar (System Settings →
Control Center) and grant Accessibility and System Events Automation permissions
to the launcher if macOS requests them. `wentsketchy bluetooth-menu` opens the
same menu when the widget is enabled.

## Audio

Add `audio` to any position list in `config.yaml` and reload SketchyBar.
The card shows a speaker icon that follows the volume level, with the volume
percentage beside it. A muted output shows only the muted speaker icon. Outputs without a
software volume, such as HDMI or some USB interfaces, show the speaker icon alone. A dimmed,
crossed-out speaker means the volume could not be read.

Readings come from AppleScript's `get volume settings` through `osascript`, which needs no
extra tools or permissions. The card updates on SketchyBar's `volume_change` event, on wake,
and every 30 seconds.

Clicking opens the native macOS Sound menu, where macOS handles the volume slider and the
output device. Show Sound in the macOS menu bar (System Settings → Control Center) and grant
Accessibility and System Events Automation permissions to the launcher if macOS requests
them. `wentsketchy audio-menu` opens the same menu when the widget is enabled.

## Controls

![controls widget](https://lucax88x.github.io/wentsketchy/screenshots/widgets/controls.png)

`controls` puts the `wifi`, `bluetooth` and `audio` widgets in one shared card, in that
order. Each keeps its own icon, label, refresh, click menu and, for Wi-Fi, the
right-click details popup; only the frame is shared. List `controls` instead of the three
widgets, since a widget cannot appear both on its own and inside `controls`:

```yaml
right:
  - controls
```

## VPN

`vpn` shows one app icon per installed VPN client, GlobalProtect and FortiClient, in a single
card. A green dot marks a connected tunnel; a dimmed dot marks a disconnected one. A client
that is not installed is hidden. The widget refreshes every five seconds and on wake.

To show only some clients, list them under `vpn.providers`, in the order they should appear.
Leaving the list out shows both. Clients left out are neither shown nor probed:

```yaml
vpn:
  providers: [globalprotect] # globalprotect, forti
```

GlobalProtect is connected while it publishes its `gpd.pan` service in the system
configuration store. FortiClient's state comes from its VPN service in `scutil --nc list`.
Neither check needs extra permissions.

Clicking an icon presses that client's menu bar icon. Where macOS hides third-party menu bar
icons from Accessibility, it opens the client instead, which shows its own status window.

## Battery, CPU, and sensors

Battery charge comes from `pmset -g batt`, matching macOS's reported percentage.
It refreshes every 120 seconds and immediately after power-source changes or wake.

![cpu widget](https://lucax88x.github.io/wentsketchy/screenshots/widgets/cpu.png)

The three metrics share a 28-point rounded card, a centered icon, and aligned
primary/secondary text. Its fill adapts to the configured foreground for contrast
on light and dark backdrops. Fixed text columns keep their widths stable as readings
change. CPU user/system histories occupy two small tracks beside the text.

Click anywhere on the CPU card to open **Processes**, a read-only list of all
processes, sorted by CPU usage (descending) with PID, CPU %, memory %, and process
name. Idle processes are included, and a process can exceed 100% CPU across cores.
Use the chevrons to browse 15 processes per page, the refresh icon to update the current
page, and the close icon or CPU card to dismiss. Opening, paging, and refreshing each
collect a fresh snapshot; the popup does not poll in the background. If processes
exit and the page count shrinks, navigation clamps to the last available page.

Popups open with a lightweight skeleton before discovering processes or querying
bindings and agents. The result replaces the skeleton when ready. Close and Back
remain responsive during loading; paging and refresh controls return with the result.

CPU and sensors refresh every four seconds. The native macOS CPU collector uses
Mach counters sampled over 200 ms; the top-process query runs during that window.
Building it requires Apple Command Line Tools (`xcode-select --install`) and cgo
(enabled by default on macOS). Builds with `CGO_ENABLED=0` use a slower, finite
`top` snapshot instead. A process can use more than 100% CPU across multiple cores;
the aggregate percentage and graphs are normalized across all cores.

Sensors use the `smc` helper bundled with Stats. The widget checks
`~/Applications/Stats.app` first and falls back to `/Applications/Stats.app`.
The temperature
line shows the highest valid sensor reading followed by the average of `[TC…]`
sensors. Fan RPM is the highest speed across all fans; stopped fans show `Fans Off`
and an explicit zero-fan report shows `No Fans`.

Clicking the sensors card presses TG Pro's menu bar icon, which opens its popup. Grant
Accessibility and System Events Automation permissions to the launcher if macOS requests
them. Where macOS hides the icon from Accessibility, the click opens TG Pro instead.
`wentsketchy sensors-menu` does the same when the widget is enabled.

Collection has a three-second deadline. Unavailable readings show `N/A`, and valid
readings restore the labels automatically. Fan and temperature readings, and CPU
aggregate and process readings, recover independently. All three widgets refresh
after wake. No background sampler is started.

Ordinary `go test ./...`, Bun test commands, and Git hooks use fakes and do not
launch SketchyBar or access live desktop services. The legacy
`WENTSKETCHY_INTEGRATION=1` flag does not enable native tests.

Run native UI and hardware checks **only in a dedicated macOS login session or
runner**, with SketchyBar and the required helpers installed. These tests can
display bars, popups, and the optional native Wi-Fi menu. A separately named
SketchyBar process shares the desktop; it is not a separate GUI session.

```sh
WENTSKETCHY_DEDICATED_TEST_SESSION=1 bun run test:native
```

The native command builds its CLI in a temporary directory and uses the
`nativeintegration` build tag. Every native fixture checks the session flag and
refuses to run if the default SketchyBar lock is held or its read-only query responds.
The flag is an operator assertion, not proof of session isolation. It must never
be set just to run these tests on a personal desktop.

Fixtures use unique instance names, private config/home/cache directories, and
validated callback routing inherited by descendant processes. Missing or stale
routing fails instead of falling back to the default bar. Test processes are
cancelled and reaped during cleanup. No installed CLI or user configuration is changed.

To compile native tests locally without executing any test functions:

```sh
go test -tags nativeintegration -run '^$' ./...
```

## Native menu bar aliases

An alias mirrors a native macOS menu bar item: SketchyBar draws a live copy of it and
forwards clicks, so the app's own menu opens. SketchyBar needs Screen Recording permission.
Where macOS draws third-party icons through MenuBarAgent, an app's menu bar window may be a
hidden popover or login panel rather than its icon; check the window's size before using it.

Add aliases under `aliases`, naming the item as `owner,name` or just `owner`. List the
candidates with `sketchybar --query default_menu_items` and drop the trailing `(N)` counter:

```yaml
aliases:
  maccy: "Maccy"
right:
  - maccy
```

An alias cannot reuse a built-in widget name. The native item stays in the macOS menu bar,
so the app must keep its menu bar icon enabled.

## Bar window level

Set `bar.topmost` in `~/.config/sketchybar/config.yaml` and reload SketchyBar:

```yaml
bar:
  topmost: "on"
```

The enum supports SketchyBar's three window levels: `"off"` (the default),
`"on"` (above everything, at the status bar window level), and `"window"`
(above application windows). Invalid values are rejected when loading the config.
Use these canonical modes rather than SketchyBar's boolean aliases or runtime
`toggle` operation so reloading always applies the same level.
See [SketchyBar's bar properties](https://felixkratz.github.io/SketchyBar/config/bar).

## Talking to SketchyBar

Wentsketchy sends commands straight to SketchyBar's Mach port, the same channel
its `sketchybar` CLI uses, without starting a process for each message. It waits
for SketchyBar's reply instead of the CLI's 100 ms, so queries don't come back
empty while the bar is busy, for example right after the Mac wakes.

To go back to running the CLI, set the variable in the environment SketchyBar
starts from, for example at the top of `sketchybarrc`:

```sh
export WENTSKETCHY_SKETCHYBAR_TRANSPORT=cli   # or mach, the default
```

Builds without cgo and native test fixtures always use the CLI.

## Themes

Themes are presets for the bar's colors, widget frames and geometry. Click the
Apple icon (`main_icon`) to open the theme menu. The current theme is marked with ●;
click another row to switch. You can also switch from a terminal:

```sh
wentsketchy theme             # list themes, * marks the active one
wentsketchy theme tokyo-night # switch
```

Preview every theme with every style in the [gallery](https://lucax88x.github.io/wentsketchy/#gallery).

| Theme | Style |
| --- | --- |
| `default` | Translucent light glass (the original look) |
| `catppuccin-mocha` | Catppuccin Mocha, solid and soft |
| `catppuccin-latte` | Catppuccin Latte, light |
| `tokyo-night` | Tokyo Night, floating |
| `nord` | Nord, arctic and calm |
| `gruvbox` | Gruvbox dark, warm and square |
| `dracula` | Dracula, vivid |
| `rose-pine` | Rosé Pine, floating |
| `glass` | Dark glass, blurred and borderless, floating |

Floating themes inset the bar 8 points from the screen edges, lower it by 4 points
and round its corners. The bar's bottom edge then sits at 39 points (35 + 4)
instead of 35, so raise AeroSpace's `outer.top` gap to keep windows clear of it,
for example `outer.top = [{ monitor."Built-in" = 4 }, 43]`.

Switching saves the choice in `.wentsketchy-theme` beside `config.yaml`, stops the
running `wentsketchy start`, waits for it to release its lock, and reloads
SketchyBar so every widget is recreated in the new style. A saved choice takes
precedence over the `theme` key in `config.yaml`, which sets the theme used until
one is picked from the menu:

```yaml
theme: nord
```

### Styles

A style sets how widgets are framed, separately from the theme's colors, so any
style works with any theme. Pick one from the Style section of the same Apple menu,
or run `wentsketchy style` to list styles and `wentsketchy style <name>` to switch:

| Style | Look |
| --- | --- |
| `outlined` | Rounded cards with outlines (the original look) |
| `borderless` | Rounded filled cards, no outlines |
| `underline` | No cards; a thin line under each widget, an accent line under the focused workspace |
| `blocks` | Square tiles; CPU, sensors, Wi-Fi, Bluetooth and date icons sit on colored blocks |
| `merged` | A transparent bar with one rounded strip per position; the focused workspace is underlined |

In `merged`, the theme's bar color fills the strips. Each strip covers the items a
position creates at startup, so items added later between them stay inside it.
Popups keep their rounded, outlined frame in every style. The choice is saved in
`.wentsketchy-style`. `style:` in `config.yaml` sets the style used until one is picked:

```yaml
style: merged
```

The `colors` and `border` settings below tune the theme and style named in
`config.yaml` (or `default` and `outlined` when omitted). A different combination
picked from the menu is shown as designed, without them; picking the configured
pair again restores them.

## Colors

Active AeroSpace app icons use peach (`#f5a97f`) by default. Multiple windows of the focused app share this accent; workspace pills and outlines keep their existing colors.

Add optional color overrides to `~/.config/sketchybar/config.yaml` and reload SketchyBar. Use quoted `0xAARRGGBB` values, with `ff` for full opacity. This palette uses a dark bar, subtle unfocused workspace fills, and light unfocused icons:

```yaml
colors:
  background: "0xff1e1e2e"
  unfocused_workspace_background: "0xff313244"
  muted_foreground: "0xffb8c0e0"
```

`background` controls the entire bar's fill. `unfocused_workspace_background` controls only the unfocused AeroSpace workspace pills; the focused workspace keeps its existing highlight. Optional `border` controls widget and workspace bracket outlines. `foreground` controls normal text and icons; `muted_foreground` and `focused_foreground` control the corresponding AeroSpace workspace and window icons. Other item backgrounds and status/graph colors retain their existing values. Omit any key to keep its built-in default. Overrides apply to both startup and event callbacks.

## Borders

Widget and popup outer frames share border thickness and corner radius. Add this to
`~/.config/sketchybar/config.yaml` and reload SketchyBar:

```yaml
border:
  width: 1
  radius: 9
```

Each omitted field uses the default shown above. Values must be non-negative integers:
`width: 0` hides outlines and `radius: 0` gives square corners. These defaults replace
the thicker pill-shaped borders previously used by some widgets. Frame heights and
spacing stay widget-specific; popup rows, bodies, and graphs remain borderless.
The AeroSpace help control uses a plain question mark with no border or background.
Use `colors.border` for the outline color; popups keep their reduced border opacity.
Settings apply at startup and in event callbacks.

## App icons

The app-name map is generated from [sketchybar-app-font v3.0.42](https://github.com/kvndrsslr/sketchybar-app-font/releases/tag/v3.0.42). Install that release's `sketchybar-app-font.ttf` in `~/Library/Fonts/` and reload SketchyBar. Refresh the map and font together; no network access is required at runtime. Exact app names take precedence over upstream prefix matches, with longer prefixes checked first. Herdr and the lowercase `herdr` alias use `:herdr:`.

## AeroSpace shortcut help

The aerospace widget includes a bordered question-circle help icon that toggles
a SketchyBar popup listing shortcuts, their modes, and their commands. Use the chevrons to browse 15
bindings at a time, and the help icon or close control to dismiss it. Long command labels
scroll automatically. Rows are a reference and never execute bindings.

Each opening or page change reads `aerospace config --get mode --json`, so the
popup reflects the configuration loaded by AeroSpace, including all binding modes.
Reload AeroSpace after editing its config to see changes. Comments and disabled
bindings are excluded. The popup uses SketchyBar controls only; it has no text
search or keyboard interaction. No additional helper is required.

The help icon is enabled by default. To hide it while keeping the workspace widget,
set this in `~/.config/sketchybar/config.yaml` and reload SketchyBar:

```yaml
aerospace:
  help: false
```

Set `help: true` to enable it again.

## Herdr agents

Add `herdr` to any position list in `~/.config/sketchybar/config.yaml` and reload
SketchyBar. The widget uses the desktop app's Herdr Core CLI (`hc`), including
agents on connected machines such as SSH hosts. The older Herdr TUI has its own
server and is not included. Install `hc` and Hack Nerd Font before enabling it.

```yaml
left:
  - aerospace
left_notch:
  - herdr
herdr:
  max_visible: 6
  command: hc # Or an absolute path if hc is outside SketchyBar's PATH.
```

Working (blue) and Waiting (amber) agents get separate compact bot icons with no
status labels. Ready, Finished (green), and Error (red) agents each collapse into
one bot icon with a numeric count. Unknown states remain separate. Click a
counted icon to browse that status's agents. Groups expand and collapse using
the same eased width animation as AeroSpace. Status text appears in the popup.
The visible left-to-right order is Working, Waiting, Unknown, Finished (`done`),
Error, Ready (`idle`), then overflow. Individual agents are ordered by address
within each status. With `left_notch`, Herdr sits immediately left of the notch,
after AeroSpace in `left`; a gap between them is expected. The same visible order
is preserved at every supported position. Ordinary shells are excluded. Finished
means the program reported `done`; it stays visible until the next reported status.
An agent disappears when it exits or returns to a shell. The widget never changes
Herdr's acknowledgment state or drives an agent.

Click a bot for its address, machine, workspace/tab, directory, status, and any
reported title, message, progress, or blocking reason. Click `+N` to browse
remaining agents ten at a time, then click a row for details. Popups refresh on
opening and page changes; the close icon dismisses them. The back arrow returns from details to the agent list.

`max_visible` limits individual Working, Waiting, and Unknown icons and defaults
to six when omitted or zero; Working agents get first access to that limit.
Counted Ready, Finished, and Error groups do not consume that limit; `+N` contains
only additional individual agents.
`command` is an executable name or path, without shell arguments. `start`
owns one `hc events --json` subscriber, coalesces changes for 100 ms, and checks
the list every minute as a recovery measure. Core's CLI may start Core if it is
stopped. Missing or unreachable Core shows a red bot and retries with backoff;
an empty connected Core shows a muted bot. Shutdown cancels and reaps the subscriber.

## Native menus (experimental)

Popups drawn by SketchyBar create and order one native window per row each time
they open. Native macOS menus open instantly instead, with keyboard navigation,
type-to-select, and dismissal on a click outside or Esc. They follow the system
appearance rather than the bar theme. Supported so far:

- the theme menu (Apple icon);
- the calendar, shown as the system month view with its own month arrows;
- CPU processes: the 40 busiest, refreshed every 2 seconds while the menu is open;
- AeroSpace help: every binding in one scrollable menu, grouped by mode;
- Herdr: agent details, and the overflow and status-group lists, whose rows open
  submenus with each agent's details.

Wi-Fi details still use a SketchyBar popup. Build and install the helper with
Apple Command Line Tools:

```sh
bun run menu:install
```

Then enable it in `config.yaml` and restart wentsketchy:

```yaml
popups:
  native: true
```

To update the helper, run `bun run menu:install` again: it stops the running
helper, and `wentsketchy start` relaunches the new build within a few seconds.

`wentsketchy start` runs the helper for its session, restarts it if it exits, and
stops it on shutdown; the helper also exits when its parent does. Clicks still run
in fresh processes: each sends the rows and row commands to the helper over a
socket private to the user and the SketchyBar instance. The helper runs a row's
command with `/bin/sh -c`, as SketchyBar runs click scripts. A live menu names a
refresh command, such as `wentsketchy cpu-processes items`, which prints the rows
as JSON; the helper reruns it while the menu is open. Without the helper,
or if it does not answer, the SketchyBar popup opens instead.

## Reusing popup presentation

Date, CPU Processes, AeroSpace help, and Herdr details/overflow share the renderer in
`cmd/cli/config/items/popup.go`. It owns the frame, theme-aware fill, fonts,
column widths, row spacing, text cleanup, title/header, and paging controls.
Widgets supply their data and callback scripts rather than styling each row.

Popups use compact 24-point rows, consistent insets, semibold titles, and muted
column headings and detail keys. CPU numeric columns keep their monospaced font.
Empty/error messages appear below the title and clear stale content.
Controls sit together in one centered horizontal footer, using the configured
icon font and separate 32-point click targets: `` previous page, `` next page, `` refresh,
`` close, and `` back to the agent list. Page counts remain in list titles;
unavailable navigation controls are hidden.

The shared renderer uses one outer frame around transparent vertical content and
a horizontal footer. Both sections share the same width and a single border.
`view.load` displays the skeleton, collects outside the UI lock, and commits the
result only if that load is still current. UI changes use `contents`, `layout`,
and `present` under the existing lock. Closing hides both parts together.

Shared popups close when the pointer leaves their widget and popup area, including
when clicking elsewhere. Moving from a widget into its popup, or between popup
rows and controls, keeps it open. Close buttons and click-to-toggle remain available.
SketchyBar's `mouse.exited.global` event provides immediate dismissal. While a
popup is open, the existing start loop also checks pointer position every 100 ms
to cover missed native exit events. This needs no input-monitoring permission,
separate helper process, or widget data collection.

After creating a popup host item, use `newPopup(host, popupPageSize).init(batches)`
to configure its frame and dismissal listener. Content rows and footer controls are created lazily on
first open and reused by subsequent callbacks. Supply `popupPage` with a title, optional header,
`[]popupEntry`, page index, and an action builder to render a list. `view.row` and
`view.reset` handle detail views using the same styles; `view.control` renders icon actions.
Key/value widths and popup
alignment can be adjusted per view. Empty/error messages clear stale rows and
retain Refresh and Close controls for paged views.

Use `view.load` for callbacks that discover data. Its Close callback and optional
Back callback remain usable while loading. Each load gets a generation stored as
a harmless no-op script on the non-polling body item; this coordinates fresh
callback processes without caching widget data. Closing or removing a popup, or
starting a newer load, invalidates older results. The generation is cleared when
the result is applied. `view.apply` remains available for prepared presentation batches.

`init` also registers a hidden dismissal listener with no polling interval.
`view.page` enables it using the page's Close callback; detail views use
`view.open(batches, closeScript)`. Use `view.close` whenever hiding a popup so its
listener is disabled and its script cleared in the same batch. The listener runs
the Close callback only for `mouse.exited.global`; forced updates and unrelated
events do not dismiss the popup or collect widget data.

After presenting a popup, the shared renderer sends its native bounds over a
private local socket to the start loop. The pointer fallback does no native
queries while the pointer remains inside, except on a mouse press. Before hiding
anything, it rechecks current bounds and visibility under the existing UI lock.
It invalidates pending loads through the same shared close helper. The socket is
removed when start shuts down; standalone callbacks retain native exit handling.

`newPagedPopupCmd` supplies the `toggle|close|page [index]` callback command for
paged widgets. CPU and help serialize UI changes with `withPopupLock`; Herdr keeps
its existing UI lock shared with agent reconciliation. Data collection runs outside
these locks so dismissal and reconciliation do not wait for it. Visibility stays in
SketchyBar, and each callback reads fresh data. Display text never becomes a row
click command unless the widget explicitly supplies a trusted action.
