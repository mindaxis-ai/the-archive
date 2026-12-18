#!/bin/sh
set -eu
cd "$(dirname "$0")"
npm run check
npm run build
go test -tags sqlite_fts5 ./...
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || true)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-X main.appCommit=$COMMIT -X main.appBuildDate=$BUILD_DATE"
if [ -n "${VERSION:-}" ]; then
  LDFLAGS="$LDFLAGS -X main.appVersion=$VERSION"
fi
"${WAILS:-$HOME/go/bin/wails}" build -s -tags sqlite_fts5 -ldflags "$LDFLAGS"
