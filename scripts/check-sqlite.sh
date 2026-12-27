#!/bin/sh
# 在独立临时模块验证驱动，不改变画廊服务依赖或访问运行库。
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"
export CGO_ENABLED=0 GOWORK=off
cat > go.mod <<'MOD'
module galleryprobe

go 1.25.0

require modernc.org/sqlite v1.34.4
MOD
cat > main.go <<'GO'
package main

import (
	"database/sql"
	_ "modernc.org/sqlite"
)

func main() {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		panic(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT 1").Scan(&n); err != nil || n != 1 {
		panic("SQLite query failed")
	}
}
GO
go run -mod=mod .
GOOS=linux go build -mod=readonly -o probe .
echo "SQLite 本机查询、Linux 同架构编译通过"
if [ "${1:-}" = "--docker" ]; then
  docker run --rm -i --network none --read-only --tmpfs /tmp:exec --user 10001:10001 alpine:3.23 \
    sh -ec 'cat >/tmp/probe && chmod +x /tmp/probe && /tmp/probe' < probe
  echo "SQLite 容器查询通过"
fi
