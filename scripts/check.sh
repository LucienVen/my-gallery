#!/bin/sh
# 在项目根目录或其他目录运行。使用临时测试数据，不启动服务或连接 OSS。
set -eu
cd "$(dirname "$0")/.."
go test -count=1 ./...
go vet ./...
pnpm --dir admin build
for file in public/*.js scripts/*.mjs; do node --check "$file"; done
node <<'JS'
const fs = require('node:fs')
const assert = require('node:assert/strict')
const data = JSON.parse(fs.readFileSync('public/gallery.json', 'utf8'))
assert.equal(new Set(data.works.map(w=>w.id)).size, data.works.length)
for (const w of data.works) {
  assert.ok(w.id && data.categories.includes(w.category), w.id)
  for (const file of [w.file, w.thumb].filter(Boolean)) {
    assert.match(file, /^[^/]+\.jpg$/)
    assert.ok(fs.statSync('public/images/'+file).size, file)
  }
}
for (const name of ['admin-prototype.html','series-notes.html']) {
  const html = fs.readFileSync(name,'utf8')
  const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)]
  assert.ok(scripts.length, name)
  for (const [, source] of scripts) new Function(source) // 只编译，不执行
}
console.log('检查通过：'+data.categories.length+' 个示例系列，'+data.works.length+' 张作品，两个原型的内联脚本语法正常。')
JS
