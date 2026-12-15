# Working on wentsketchy

Use mise to install Go. Bun manages contributor scripts and Git hooks. Build with `go build ./cmd/cli`, test with `go test ./...`, and run `go vet ./...` and `bun run lint`.

Register widgets in internal/wentsketchy and implement their SketchyBar batches in cmd/cli/config/items. Ordinary callbacks run in fresh processes. Keep persistent AeroSpace state in the start command’s serial event loop. Pass its cancellation context to external programs.

Routine tests and Git hooks must use fakes, without launching SketchyBar or accessing live desktop services. Never run native UI tests on the user's active desktop: separate SketchyBar processes still share that desktop. Native tests require the `nativeintegration` build tag, a dedicated macOS login session or runner, and `WENTSKETCHY_DEDICATED_TEST_SESSION=1`; use `bun run test:native` only there. The flag asserts session isolation; it does not establish it. The old `WENTSKETCHY_INTEGRATION=1` flag must never enable native tests.

In the dedicated session, CPU and sensor integration checks need macOS and the sensor helper. Exercise focus switches, window moves and closes, reloads and AeroSpace restarts. Check that one subscriber survives reconnect and that shutdown reaps it. The same rule covers `scripts/capture-screenshots.zsh`: it draws a real bar, so only the Pages workflow's hosted runner runs it. `install.zsh` changes go through `bun run test:install`, which uses fakes. During local work, compile native tests with `go test -tags nativeintegration -run '^$' ./...` without executing them.
