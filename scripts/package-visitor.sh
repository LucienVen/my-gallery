#!/bin/sh
# 仅接受全新输出目录，禁止混入已有清单、照片和后台文件。
set -eu
test "$#" -eq 1 || exit 2
dest=$1
case "$dest" in /*) ;; *) echo '请指定全新的绝对目录' >&2; exit 2 ;; esac
cd "$(dirname "$0")/.."
for name in index.html style.css gallery.js; do
  test -f "public/$name" && test -s "public/$name" && test ! -L "public/$name" || exit 1
done
node --check public/gallery.js
grep -Fq 'href="style.css"' public/index.html
grep -Fq 'src="gallery.js"' public/index.html
mkdir "$dest"
./scripts/deploy-static.sh "$dest"
cd "$dest"
shasum -a 256 index.html style.css gallery.js > SHA256SUMS
shasum -a 256 -c SHA256SUMS
