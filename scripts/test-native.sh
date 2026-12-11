#!/bin/sh
set -eu

if [ "${WENTSKETCHY_DEDICATED_TEST_SESSION-}" != 1 ]; then
  echo 'Native tests require a dedicated macOS session and WENTSKETCHY_DEDICATED_TEST_SESSION=1.' >&2
  exit 1
fi
if [ "$(uname -s)" != Darwin ]; then
  echo 'Native tests require macOS.' >&2
  exit 1
fi

test_dir=$(mktemp -d "${TMPDIR:-/tmp}/wentsketchy-native.XXXXXX")
trap 'rm -rf "$test_dir"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

go build -o "$test_dir/wentsketchy" ./cmd/cli
WENTSKETCHY_TEST_CLI="$test_dir/wentsketchy" \
  go test -tags nativeintegration -p 1 -count=1 -v -run Integration ./...
