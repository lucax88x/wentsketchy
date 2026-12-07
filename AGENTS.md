# Working on wentsketchy

Use mise to install Go. Bun manages contributor scripts and Git hooks. Build with `go build ./cmd/cli`, test with `go test ./...`, and run `go vet ./...` and `bun run lint`.

Register widgets in internal/wentsketchy and implement their SketchyBar batches in cmd/cli/config/items. Ordinary callbacks run in fresh processes. Keep persistent AeroSpace state in the start command’s serial event loop. Pass its cancellation context to external programs.

CPU and sensor integration checks need macOS and the sensor helper. On macOS exercise focus switches, window moves and closes, reloads and AeroSpace restarts. Check that one subscriber survives reconnect and that shutdown reaps it.
