#!/bin/zsh
set -e
cd -- "${0:A:h}"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
if ! command -v node >/dev/null; then
  echo '未找到 Node.js，请检查终端 PATH。'
  exit 1
fi
exec node scripts/mobile.mjs
