#!/bin/sh
set -eu
cd "$(dirname "$0")"
npm run check
npm run build
go test -tags sqlite_fts5 ./...
"${WAILS:-$HOME/go/bin/wails}" build -s -tags sqlite_fts5
