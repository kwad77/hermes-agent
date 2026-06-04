#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
GO_BIN=${GO_BIN:-/home/kwad77/tools/go1.26.4/bin/go}
GUI_ROOT=${GUI_ROOT:-/home/kwad77/tools/gui-dev-root}

if [[ ! -x "$GO_BIN" ]]; then
  echo "Go not found at $GO_BIN. Install Go or set GO_BIN=/path/to/go." >&2
  exit 1
fi

export PATH="$(dirname "$GO_BIN"):$PATH"
export GOMODCACHE=${GOMODCACHE:-/home/kwad77/.cache/hermes-go-mod}
export GOPATH=${GOPATH:-/home/kwad77/.cache/hermes-go}

if [[ -d "$GUI_ROOT/usr/lib/aarch64-linux-gnu/pkgconfig" ]]; then
  export PKG_CONFIG_PATH="$GUI_ROOT/usr/lib/aarch64-linux-gnu/pkgconfig:$GUI_ROOT/usr/share/pkgconfig:${PKG_CONFIG_PATH:-}"
  export CGO_CFLAGS="-I$GUI_ROOT/usr/include -I$GUI_ROOT/usr/include/aarch64-linux-gnu ${CGO_CFLAGS:-}"
  export CGO_LDFLAGS="-L$GUI_ROOT/usr/lib/aarch64-linux-gnu ${CGO_LDFLAGS:-}"
fi

cd "$ROOT_DIR"
gofmt -w ./cmd ./internal
go test ./...
go build -o bin/hermes-desktop ./cmd/hermes-desktop
