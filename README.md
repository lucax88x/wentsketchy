# what is wentsketchy?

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
- calendar

## Setup

Install Go with `mise install`. Run `bun install` for contributor tools and `bun run cp` to build and copy the executable to an existing `~/bin` directory. Copy config.example.yaml to ~/.config/sketchybar/config.yaml. Install SketchyBar and, for the aerospace widget, AeroSpace v0.21.0-Beta or later.

When upgrading, remove the old FIFO-writing workspace hook from .aerospace.toml and reload AeroSpace first. Then reload SketchyBar with this sketchybarrc:

```sh
#!/bin/sh
exec "$HOME/bin/wentsketchy" start
```

SketchyBar invokes the compiled update command with the widget event in its environment. With the aerospace widget enabled, start owns one subscription and reconciles the window list every minute.
