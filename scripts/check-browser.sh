#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
pnpm --dir admin build
GALLERY_BROWSER_TEST=1 go test -count=1 -run '^TestAdminBrowser$' -v .
