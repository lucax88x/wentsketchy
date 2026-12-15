# Development

Run `mise install` for Go, then `bun install` for contributor tools. See AGENTS.md for build and verification commands.

## Adding a widget

Register it in `internal/wentsketchy` and describe it in `cmd/cli/config/catalog.go`
(summary and requirements). A unit test fails if the two disagree; the installer and the
Pages gallery read the catalog through `wentsketchy catalog`.

## Installer

`install.zsh` is plain zsh. `bun run test:install` runs it end to end against fakes (a
temporary HOME, a `file://` release and stubbed `brew`, `sketchybar`, `aerospace`), so it
never touches your desktop. Try it interactively with `zsh install.zsh --dry-run`.

## Releasing

Push a version tag:

```sh
git tag v1.2.3 && git push origin v1.2.3
```

`.github/workflows/release.yml` runs the tests and `scripts/build-release.sh`, which builds a
universal binary and helpers for macOS 13+. It then publishes a GitHub Release with
`wentsketchy_darwin_universal.tar.gz`, `Wentsketchy-Menu.app.zip`, `Wentsketchy-WiFi.app.zip`,
`install.zsh` and `checksums.txt`. Asset names carry no version, so the installer can use
`releases/latest/download/`. Tags with a hyphen (`v1.2.3-rc1`) become pre-releases. To
build the same assets locally, run `sh scripts/build-release.sh v0.0.0-local dist`.

## Screenshots and GitHub Pages

`.github/workflows/pages.yml` runs `scripts/capture-screenshots.zsh` on a disposable macOS
runner. That run draws the bar for every theme × style, each widget and the widget menus, with
AeroSpace replaced by a stub. It then publishes the images, `manifest.json`,
`catalog.json`, `install.zsh` and `site/` to GitHub Pages. The workflow runs on every
published release, on changes to `site/` or the installer, and on demand:

```sh
gh workflow run pages.yml
```

New themes, styles and widgets appear automatically because the script reads the catalog.
Enable Pages once in Settings → Pages → Source: GitHub Actions. Never run the capture
script on your own desktop; it refuses unless `WENTSKETCHY_DEDICATED_TEST_SESSION=1`.
