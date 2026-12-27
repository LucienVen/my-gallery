#!/bin/sh
# 无需 .env，不读取真实密钥。全部远端读写由内存传输替代。
set -eu
cd "$(dirname "$0")/.."
go test -count=1 -run '^TestCloud' ./...
site=$(mktemp -d)
trap 'rm -rf "$site"' EXIT
printf '%s' '{"revision":42}' > "$site/gallery.json"
./scripts/deploy-static.sh "$site"
./scripts/deploy-static.sh "$site"
test "$(cat "$site/gallery.json")" = '{"revision":42}'
test "$(ls -A "$site" | wc -l)" -eq 4
for file in index.html style.css gallery.js; do cmp "public/$file" "$site/$file"; done
echo '静态站重复部署通过，保留原清单且仅部署三个访客文件'
