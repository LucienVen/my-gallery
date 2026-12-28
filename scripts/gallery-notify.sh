#!/bin/sh
# 管理员安装为只读强制命令。忽略客户端标准输入，不解释原始命令。
set -eu
case "${SSH_ORIGINAL_COMMAND:-}" in
    visitor-*) ;;
    *) exit 64 ;;
esac
printf '%s' "$SSH_ORIGINAL_COMMAND" | /usr/bin/sudo -n -u gallery-deploy -- /usr/local/lib/gallery/deploy
