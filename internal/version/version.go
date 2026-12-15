// Package version holds the build's release version, stamped by the release
// pipeline with -ldflags "-X github.com/lucax88x/wentsketchy/internal/version.Version=vX.Y.Z".
package version

//nolint:gochecknoglobals // set by the linker
var Version = "dev"
