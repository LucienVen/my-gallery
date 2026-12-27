#!/bin/sh
# 仅更新已有静态站目录的访客文件，不复制样例清单、照片或后台。
set -eu
test "$#" -eq 1 && test -d "$1" || { echo '用法: deploy-static.sh 已有静态站目录' >&2; exit 2; }
src=$(cd "$(dirname "$0")/../public" && pwd -P)
dst=$(cd "$1" && pwd -P)
test "$dst" != / && test "$dst" != "$src" || exit 2
tmp=$(mktemp "$dst/.visitor-XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
for name in gallery.js style.css index.html; do
  test ! -d "$dst/$name"
  cat "$src/$name" > "$tmp"
  chmod 644 "$tmp"
  mv -f "$tmp" "$dst/$name"
  tmp=$(mktemp "$dst/.visitor-XXXXXXXX")
done
