# what is wentsketchy?

It provides a repo with building blocks for all the plugins to build complex setups.
It supports handling between complex programs, such as aerospace, and yabai.

demo:
<video src="https://github.com/user-attachments/assets/185e16bf-2dc2-411b-b78c-1147ddfd5474" controls width="600">
  Your browser does not support the video tag. You can watch the video here: 
    https://github.com/user-attachments/assets/185e16bf-2dc2-411b-b78c-1147ddfd5474542
</video>

today, it supports:

- aerospace (still couple of bugs)
- front-app
- sensors (temperatures to be refined), and need stats to be installed
- cpu (rewrite of the helper from FelixKratz) in go
- battery (one battery)
- calendar
- media
- wifi
- bluetooth

## faq

- why go?
because I like and enjoy it, I find it a good compromise of stability and performance for low-level
- why not sbarlua?
I'm a fan of lua, but I don't like dynamic languages for long-term maintenance, and I needed parallelism
thus, I neded a "queue" for aerospace commands


## minimal setup to test it

```shell
bun install
```

build the project and copy the bin to  ~/bin/ (remember to have ~/bin in the $PATH)

```
bun run build
bun run cp
```

then use this .sketchybarrc to test

```shell
#!/bin/bash
pkill wentsketchy
export PATH=/opt/homebrew/bin:/usr/local/bin:$PATH

sketchybar --add item loading_indicator left \
           --set loading_indicator label="loading bar..." 

#Don't start the wentsketchy until System Events is ready
until osascript -e 'tell application "System Events" to return true' &>/dev/null; do
  sleep 1
done

#Extra 2 seconds of sleep just in case
sleep 2

sketchybar --remove loading_indicator

"$HOME/bin/wentsketchy" start
```

and this in .aerospace.toml to test

```shell
exec-on-workspace-change = [
  '/bin/bash',
  '-c',
  'echo "aerospace_workspace_change { \"focused\": \"$AEROSPACE_FOCUSED_WORKSPACE\", \"prev\": \"$AEROSPACE_PREV_WORKSPACE\" } ¬" > /tmp/wentsketchy',
]
```

and put in ~/.config/sketchybar/config.yaml the wentsketchy configuration

```yaml
---
left:
  - aerospace
  - front_app

right:
  - bluetooth
  - volume
  - wifi
  - battery
  - calendar
```

Please note that starting wentsketchy from `.sketchybarrc` will not work on startup (something to do with terminal enviroments I think?) and will sporadically stall/quit. Follow the steps below to allow wentsketchy to run persistently.
## To make the wentsketchy process run persistently:

Change `YOUR_USERNAME` in `com.user.wentsketchy.plist` to your username:
```shell
<string>/Users/YOUR_USERNAME/bin/wentsketchy</string>
```
Then run:
```
cp com.user.wentsketchy.plist ~/Library/LaunchAgents/
launchctl load com.user.wentsketchy.plist
```
Macos may prompt you to allow the process to have access to bluetooth, if it does, allow it, or the bluetooth item will not work.

This should allow wentsketchy to run persistently.

## Event-Driven Integration (Hammerspoon)

To minimize CPU usage and achieve instant updates, you can use Hammerspoon to notify `wentsketchy` about system changes instead of relying on periodic polling.

Add the following to your `~/.hammerspoon/init.lua`:

```lua
-- Watch for WiFi status changes
local wifiWatcher = hs.wifi.watcher.new(function()
    hs.execute('echo "update args: {\\"name\\":\\"wifi\\", \\"event\\":\\"wifi_change\\"} info: {} ¬" > /tmp/wentsketchy')
end):start()

-- Watch for Bluetooth status changes
local bluetoothWatcher = hs.bluetooth.watcher.new(function()
    hs.execute('echo "update args: {\\"name\\":\\"bluetooth\\", \\"event\\":\\"bluetooth_change\\"} info: {} ¬" > /tmp/wentsketchy')
end):start()

-- Watch for Battery percentage and state changes
local batteryWatcher = hs.battery.watcher.new(function()
    hs.execute('echo "update args: {\\"name\\":\\"battery\\", \\"event\\":\\"power_source_change\\"} info: {} ¬" > /tmp/wentsketchy')
end):start()
```

This ensures `wentsketchy` only processes updates when an actual change occurs.

## My Personal Changes

Requires a few different fonts to render correctly:
 - [SF Symbols](https://developer.apple.com/sf-symbols/)
 - A nerd font
 - sketchybar-app-font

### architecture

how it works?

wentsketchy is a simple go application to run by cli
it uses a fifo (named pipe) to handle communications between aerospace and sketchybar
it caches some aerospace data to keep it fast, and renews it every minute
sketchybar items will emit `update + sketchybar args`
aerospace items will emit specific events, such as `aerospace-workspace-change + sketchybar args`


### TODO
- how to get rid of echo commands not dieing
- get aerospace mode (layout, tabbed, etc)
- get aerospace fullscreen
- when workspace collapsed, show number of windows
- wifi item
- wifi https://github.com/FelixKratz/SketchyBar/discussions/12#discussioncomment-8908932
- vpn https://github.com/FelixKratz/SketchyBar/discussions/12#discussioncomment-1216869
- down & up speeds https://github.com/FelixKratz/SketchyBar/discussions/12#discussioncomment-8107907
- tests aerospace mocking it

# # Known limitations

- order of windows 
 there's no way to have a correct order of windows from aerospace
- highlight single window
  we have a front-app event from sketchybar, but no front-window events from anyone
  we can get the focused window, but no event to react to
- click on window
  we cannot select a window from aerospace
